// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"github.com/gorilla/schema"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

func (w *Web) InitWebhooks() {
	w.MainRouter.Handle("/hooks/commands/{id:[A-Za-z0-9]+}", w.APIHandlerTrustRequester(commandWebhook)).Methods(http.MethodPost)
	w.MainRouter.Handle("/hooks/{id:[A-Za-z0-9]+}", w.APIHandlerTrustRequester(incomingWebhook)).Methods(http.MethodPost)
}

func incomingWebhook(c *Context, w http.ResponseWriter, r *http.Request) {
	params := mux.Vars(r)
	id := params["id"]
	errCtx := map[string]any{"hook_id": id}
	contentType := r.Header.Get("Content-Type")
	var incomingWebhookPayload *model.IncomingWebhookRequest

	defer func() {
		if *c.App.Config().LogSettings.EnableWebhookDebugging && c.Err != nil {
			fields := []mlog.Field{
				mlog.String("webhook_id", id),
				mlog.String("content_type", contentType),
				mlog.Int("payload_size", r.ContentLength),
				mlog.Err(c.Err),
			}
			if incomingWebhookPayload != nil {
				payload, err := json.Marshal(incomingWebhookPayload)
				if err != nil {
					fields = append(fields, mlog.NamedErr("encoding_err", err))
				} else {
					fields = append(fields, mlog.String("payload", payload))
				}
			}

			c.Logger.Debug("Incoming webhook received", fields...)
		}
	}()

	// Checked before the body is read, so a disabled or unknown hook costs no parsing.
	// HandleIncomingWebhook looks the hook up again, which the store's cache answers.
	if _, appErr := c.App.GetIncomingWebhook(id); appErr != nil {
		if appErr.StatusCode != http.StatusNotImplemented {
			appErr = model.NewAppError("incomingWebhook", "web.incoming_webhook.invalid.app_error", nil, "", http.StatusBadRequest).Wrap(appErr)
		}
		c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.general.app_error", errCtx, "", appErr.StatusCode).Wrap(appErr)
		return
	}

	err := r.ParseForm()
	if err != nil {
		c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.parse_form.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
		return
	}

	var appErr *model.AppError
	var mediaType string
	// Content-Type header is optional so could be empty
	if contentType != "" {
		var mimeErr error
		mediaType, _, mimeErr = mime.ParseMediaType(contentType)
		if mimeErr != nil && mimeErr != mime.ErrInvalidMediaParameter {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.media_type.app_error", errCtx, "", http.StatusBadRequest).Wrap(mimeErr)
			return
		}
	}

	errCtx["media_type"] = mediaType
	if mediaType == "application/x-www-form-urlencoded" {
		payload := strings.NewReader(r.FormValue("payload"))

		incomingWebhookPayload, appErr = decodePayload(payload)
		if appErr != nil {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.decode.app_error", errCtx, "", http.StatusBadRequest).Wrap(appErr)
			return
		}
	} else if mediaType == "multipart/form-data" {
		if err := r.ParseMultipartForm(0); err != nil {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.parse_multipart.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
			return
		}

		if err := checkWebhookForm(r.PostForm); err != nil {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.decode.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
			return
		}

		incomingWebhookPayload = &model.IncomingWebhookRequest{}
		decoder := schema.NewDecoder()
		err := decoder.Decode(incomingWebhookPayload, r.PostForm)

		if err != nil {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.decode.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
			return
		}
	} else {
		incomingWebhookPayload, appErr = decodePayload(r.Body)
		if appErr != nil {
			c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.decode.app_error", errCtx, "", appErr.StatusCode).Wrap(appErr)
			return
		}
	}

	appErr = c.App.HandleIncomingWebhook(c.AppContext, id, incomingWebhookPayload)
	if appErr != nil {
		c.Err = model.NewAppError("incomingWebhook", "web.incoming_webhook.general.app_error", errCtx, "", appErr.StatusCode).Wrap(appErr)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	if _, err := w.Write([]byte("ok")); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
		return
	}
}

func commandWebhook(c *Context, w http.ResponseWriter, r *http.Request) {
	params := mux.Vars(r)
	id := params["id"]
	errCtx := map[string]any{"hook_id": id}

	contentType := r.Header.Get("Content-Type")
	var body io.Reader = r.Body
	// Must match the test model.CommandResponseFromHTTPBody uses to pick JSON, so plain-text responses are never checked.
	if strings.TrimSpace(strings.Split(contentType, ";")[0]) == "application/json" {
		data, err := utils.ReadJSONBody(r.Body)
		if err != nil {
			c.Err = model.NewAppError("commandWebhook", "web.command_webhook.parse.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
			return
		}
		body = bytes.NewReader(data)
	}

	response, err := model.CommandResponseFromHTTPBody(contentType, body)
	if err != nil {
		c.Err = model.NewAppError("commandWebhook", "web.command_webhook.parse.app_error", errCtx, "", http.StatusBadRequest).Wrap(err)
		return
	}

	if response != nil {
		if vErr := response.IsValid(); vErr != nil {
			c.Logger.Warn("Command response is not valid. Please update your integration to be compliant.", mlog.Err(vErr))
		}
	}

	appErr := c.App.HandleCommandWebhook(c.AppContext, id, response)
	if appErr != nil {
		c.Err = model.NewAppError("commandWebhook", "web.command_webhook.general.app_error", errCtx, "", appErr.StatusCode).Wrap(appErr)
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	if _, err := w.Write([]byte("ok")); err != nil {
		c.Logger.Warn("Error while writing response", mlog.Err(err))
		return
	}
}

func decodePayload(payload io.Reader) (*model.IncomingWebhookRequest, *model.AppError) {
	// A read error is ignored on purpose: the truncated body then fails to decode with the usual parse error.
	data, _ := io.ReadAll(payload)
	if err := utils.CheckJSONValues(data); err != nil {
		return nil, model.NewAppError("decodePayload", "model.incoming_hook.parse_data.app_error", nil, "", http.StatusBadRequest).Wrap(err)
	}

	incomingWebhookPayload, decodeError := model.IncomingWebhookRequestFromJSON(bytes.NewReader(data))

	if decodeError != nil {
		return nil, decodeError
	}

	return incomingWebhookPayload, nil
}

// Bounds on a multipart webhook form, checked before it is decoded. The form decoder sizes each
// list by the largest index a key names, so these bound what a form can make it allocate: at
// these limits a decoded form stays under 1 MiB (the worst case measured holds about 0.65 MiB
// and allocates about 1 MiB). Legitimate multipart webhooks send a handful of fields.
const (
	maxWebhookFormKeys      = 500
	maxWebhookFormListIndex = 100
)

// checkWebhookForm returns an error wrapping utils.ErrJSONTooComplex if form has more than
// maxWebhookFormKeys keys, or a key names a list index outside 0 to maxWebhookFormListIndex.
func checkWebhookForm(form url.Values) error {
	if len(form) > maxWebhookFormKeys {
		return fmt.Errorf("webhook form has more than %d keys: %w", maxWebhookFormKeys, utils.ErrJSONTooComplex)
	}
	for key := range form {
		// Struct field names are never numeric, so every numeric part of a key is a list index.
		for part := range strings.SplitSeq(key, ".") {
			if i, err := strconv.Atoi(part); err == nil && (i < 0 || i > maxWebhookFormListIndex) {
				return fmt.Errorf("webhook form key %q names a list index outside 0 to %d: %w", key, maxWebhookFormListIndex, utils.ErrJSONTooComplex)
			}
		}
	}
	return nil
}
