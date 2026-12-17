// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/mux"
	"github.com/gorilla/schema"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/exchange"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/oidc"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	wiMaxAdminBodyBytes = 1 << 20 // 1 MiB
	wiMaxTokenBodyBytes = 16 << 10
	wiMaxHookBodyBytes  = 1 << 20 // 1 MiB
)

func (api *API) InitWorkloadIdentities() {
	r := api.BaseRoutes.WorkloadIdentities
	r.Use(api.requireWorkloadIdentitiesFlag)

	// Unauthenticated external caller endpoints (rate-limited, body-limited, opaque refusals).
	r.Handle("/token", api.APIHandlerTrustRequester(workloadIdentityTokenExchange)).Methods(http.MethodPost)
	r.Handle("/hooks/{binding_id:[A-Za-z0-9]+}", api.APIHandlerTrustRequester(workloadIdentityWebhookPresent)).Methods(http.MethodPost)

	// Discovery, templates, preview, test, and activity.
	r.Handle("/templates", api.APISessionRequired(listWorkloadTemplates)).Methods(http.MethodGet)
	r.Handle("/method-preview", api.APISessionRequired(previewWorkloadMethod)).Methods(http.MethodPost)
	r.Handle("/method-test", api.APISessionRequired(testWorkloadMethod)).Methods(http.MethodPost)
	r.Handle("/activity", api.APISessionRequired(listWorkloadActivity)).Methods(http.MethodGet)
	r.Handle("/managed", api.APISessionRequired(listManagedWorkloadObjects)).Methods(http.MethodGet)

	// Trusted issuers (System Console > Workload Identities).
	r.Handle("/issuers", api.APISessionRequired(listWorkloadIssuers)).Methods(http.MethodGet)
	r.Handle("/issuers", api.APISessionRequired(createWorkloadIssuer)).Methods(http.MethodPost)
	r.Handle("/issuers/test", api.APISessionRequired(testWorkloadIssuerConfig)).Methods(http.MethodPost)
	r.Handle("/issuers/{issuer_id:[A-Za-z0-9]+}", api.APISessionRequired(getWorkloadIssuer)).Methods(http.MethodGet)
	r.Handle("/issuers/{issuer_id:[A-Za-z0-9]+}", api.APISessionRequired(updateWorkloadIssuer)).Methods(http.MethodPut)
	r.Handle("/issuers/{issuer_id:[A-Za-z0-9]+}", api.APISessionRequired(deleteWorkloadIssuer)).Methods(http.MethodDelete)
	r.Handle("/issuers/{issuer_id:[A-Za-z0-9]+}/test", api.APISessionRequired(testWorkloadIssuer)).Methods(http.MethodPost)

	// Workload policies (System Console > Workload Identities).
	r.Handle("/policies", api.APISessionRequired(listWorkloadPolicies)).Methods(http.MethodGet)
	r.Handle("/policies", api.APISessionRequired(createWorkloadPolicy)).Methods(http.MethodPost)
	r.Handle("/policies/test", api.APISessionRequired(testWorkloadPolicies)).Methods(http.MethodPost)
	r.Handle("/policies/{policy_id:[A-Za-z0-9_-]+}", api.APISessionRequired(getWorkloadPolicy)).Methods(http.MethodGet)
	r.Handle("/policies/{policy_id:[A-Za-z0-9_-]+}", api.APISessionRequired(updateWorkloadPolicy)).Methods(http.MethodPut)
	r.Handle("/policies/{policy_id:[A-Za-z0-9_-]+}", api.APISessionRequired(deleteWorkloadPolicy)).Methods(http.MethodDelete)

	// Identities, methods, bindings, owners, lifecycle (Integrations > Workload Identities).
	r.Handle("/identities", api.APISessionRequired(listWorkloadIdentities)).Methods(http.MethodGet)
	r.Handle("/identities", api.APISessionRequired(createWorkloadIdentity)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}", api.APISessionRequired(getWorkloadIdentity)).Methods(http.MethodGet)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}", api.APISessionRequired(updateWorkloadIdentity)).Methods(http.MethodPut)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}", api.APISessionRequired(deleteWorkloadIdentity)).Methods(http.MethodDelete)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/owners", api.APISessionRequired(addWorkloadIdentityOwner)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/owners/{user_id:[A-Za-z0-9]+}", api.APISessionRequired(removeWorkloadIdentityOwner)).Methods(http.MethodDelete)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/suspend", api.APISessionRequired(suspendWorkloadIdentity)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/resume", api.APISessionRequired(resumeWorkloadIdentity)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/end-tokens", api.APISessionRequired(endWorkloadIdentityTokens)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/methods", api.APISessionRequired(createWorkloadIdentityMethod)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/methods/{method_id:[A-Za-z0-9]+}", api.APISessionRequired(updateWorkloadIdentityMethod)).Methods(http.MethodPut)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/methods/{method_id:[A-Za-z0-9]+}/rotate", api.APISessionRequired(rotateWorkloadIdentityMethod)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/methods/{method_id:[A-Za-z0-9]+}", api.APISessionRequired(deleteWorkloadIdentityMethod)).Methods(http.MethodDelete)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bindings", api.APISessionRequired(createWorkloadIdentityBinding)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bindings/{binding_id:[A-Za-z0-9]+}", api.APISessionRequired(deleteWorkloadIdentityBinding)).Methods(http.MethodDelete)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bindings/{binding_id:[A-Za-z0-9]+}/rotate", api.APISessionRequired(rotateWorkloadIdentityBinding)).Methods(http.MethodPost)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bindings/{binding_id:[A-Za-z0-9]+}/enforcement", api.APISessionRequired(setWorkloadIdentityBindingEnforcement)).Methods(http.MethodPut)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/policy", api.APISessionRequired(getWorkloadIdentityPolicy)).Methods(http.MethodGet)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bot-tokens", api.APISessionRequired(listWorkloadIdentityBotTokens)).Methods(http.MethodGet)
	r.Handle("/identities/{identity_id:[A-Za-z0-9]+}/bot-enforcement", api.APISessionRequired(setWorkloadIdentityBotEnforcement)).Methods(http.MethodPut)

	// Unmanaged objects & adoption.
	r.Handle("/unmanaged", api.APISessionRequired(listUnmanagedWorkloadObjects)).Methods(http.MethodGet)
	r.Handle("/unmanaged/webhooks/{ref:[A-Za-z0-9_-]+}/adopt", api.APISessionRequired(adoptUnmanagedWebhook)).Methods(http.MethodPost)
}

func (api *API) requireWorkloadIdentitiesFlag(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !api.srv.Config().FeatureFlags.IsWorkloadIdentitiesEnabled() {
			api.Handle404(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func wiHasAdminPerm(c *Context) bool {
	return c.App.SessionHasPermissionTo(*c.AppContext.Session(), model.PermissionManageWorkloadIdentities)
}

func wiRequireAdmin(c *Context) bool {
	if !wiHasAdminPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return false
	}
	return true
}

func wiHasAnyIntegrationsPerm(c *Context) bool {
	sess := *c.AppContext.Session()
	if c.App.SessionHasPermissionToAny(sess, []*model.Permission{
		model.PermissionManageWorkloadIdentities,
		model.PermissionManageBots,
		model.PermissionCreateBot,
		model.PermissionManageOthersBots,
		model.PermissionManageOwnIncomingWebhooks,
		model.PermissionManageOthersIncomingWebhooks,
	}) {
		return true
	}
	teams, appErr := c.App.GetTeamsForUser(sess.UserId)
	if appErr != nil {
		return false
	}
	for _, tm := range teams {
		if c.App.SessionHasPermissionToTeam(sess, tm.Id, model.PermissionManageOwnIncomingWebhooks) ||
			c.App.SessionHasPermissionToTeam(sess, tm.Id, model.PermissionManageOthersIncomingWebhooks) {
			return true
		}
	}
	return false
}

func wiCanManageWebhook(c *Context, hook *model.IncomingWebhook) bool {
	if wiHasAdminPerm(c) {
		return true
	}
	sess := *c.AppContext.Session()
	if !c.App.SessionHasPermissionToTeam(sess, hook.TeamId, model.PermissionManageOwnIncomingWebhooks) {
		return false
	}
	if hook.UserId == sess.UserId {
		return true
	}
	return c.App.SessionHasPermissionToTeam(sess, hook.TeamId, model.PermissionManageOthersIncomingWebhooks)
}

func wiCanManageIdentity(c *Context, identity *model.WorkloadIdentity) bool {
	if wiHasAdminPerm(c) {
		return true
	}
	sess := *c.AppContext.Session()
	owners, err := c.App.Srv().Store().WorkloadIdentity().ListOwners(c.AppContext, identity.ID)
	if err == nil {
		for _, o := range owners {
			if o.UserID == sess.UserId {
				return true
			}
		}
	}
	if identity.BotUserID != "" {
		return c.App.SessionHasPermissionToManageBot(c.AppContext, sess, identity.BotUserID) == nil
	}
	return c.App.SessionHasPermissionTo(sess, model.PermissionManageOthersIncomingWebhooks)
}

func wiSiteURL(c *Context) string {
	if cfg := c.App.Config(); cfg != nil && cfg.ServiceSettings.SiteURL != nil {
		return strings.TrimRight(*cfg.ServiceSettings.SiteURL, "/")
	}
	return ""
}

func wiAudienceRuleFor(c *Context, issuer *model.WorkloadIssuer, requested string, requestedList []string, match model.WorkloadAudienceMatchType) (trust.AudienceRule, string) {
	if match == "" {
		match = model.WorkloadAudienceMatchExact
	}
	if len(requestedList) > 0 {
		return trust.NormalizeAudienceRule(trust.AudienceRule{Match: match, Values: requestedList}), "custom"
	}
	if strings.TrimSpace(requested) != "" {
		return trust.NormalizeAudienceRule(trust.AudienceRule{Match: match, Values: []string{requested}}), "custom"
	}
	if issuer.DefaultAudience != "" {
		return trust.AudienceRule{Match: model.WorkloadAudienceMatchExact, Values: []string{issuer.DefaultAudience}}, "issuer_default"
	}
	return trust.AudienceRule{Match: model.WorkloadAudienceMatchExact, Values: []string{wiSiteURL(c)}}, "site_url"
}

func writeWIFieldErr(w http.ResponseWriter, status int, err error) {
	if fe, ok := errors.AsType[*trust.FieldError](err); ok {
		writeWIJSON(w, status, map[string]string{"error": fe.Message, "field": fe.Field})
		return
	}
	writeWIErr(w, status, err.Error())
}

func decodeWIJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, wiMaxAdminBodyBytes)).Decode(dst); err != nil {
		writeWIJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request body"})
		return false
	}
	return true
}

func writeWIJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeWIErr(w http.ResponseWriter, status int, msg string) {
	writeWIJSON(w, status, map[string]string{"error": msg})
}

func writeWIStoreErr(w http.ResponseWriter, err error, notFound string) {
	if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
		writeWIErr(w, http.StatusNotFound, notFound)
		return
	}
	if _, ok := errors.AsType[*store.ErrConflict](err); ok {
		writeWIErr(w, http.StatusConflict, "resource already exists")
		return
	}
	writeWIErr(w, http.StatusInternalServerError, "internal server error")
}

func writeOpaqueInvalidGrant(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	writeWIJSON(w, http.StatusBadRequest, map[string]string{
		"error":             "invalid_grant",
		"error_description": "The provided credential could not be verified.",
	})
}

func writeOpaqueUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
	writeWIJSON(w, http.StatusUnauthorized, map[string]string{
		"error":             "invalid_token",
		"error_description": "The provided credential could not be verified.",
	})
}

func wiBearerToken(r *http.Request) string {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

// workloadIdentityTokenExchange implements RFC 8693 token exchange at POST /api/v4/workload_identities/token.
// Every refusal returns the exact same HTTP 400 status and opaque invalid_grant JSON body.
func workloadIdentityTokenExchange(c *Context, w http.ResponseWriter, r *http.Request) {
	if !c.App.CheckWorkloadIdentityRateLimit(r) {
		writeOpaqueInvalidGrant(w)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, wiMaxTokenBodyBytes)
	if err := r.ParseForm(); err != nil {
		writeOpaqueInvalidGrant(w)
		return
	}

	clientID := r.PostForm.Get("client_id")
	clientSecret := r.PostForm.Get("client_secret")
	if basicID, basicSecret, ok := r.BasicAuth(); ok {
		if clientID == "" {
			clientID = basicID
		}
		if clientSecret == "" {
			clientSecret = basicSecret
		}
	}

	if !c.App.CheckWorkloadIdentityTargetRateLimit(r, clientID) {
		writeOpaqueInvalidGrant(w)
		return
	}

	resp, err := c.App.WorkloadIdentityExchange(c.AppContext, exchange.Request{
		GrantType:        r.PostForm.Get("grant_type"),
		SubjectToken:     r.PostForm.Get("subject_token"),
		SubjectTokenType: r.PostForm.Get("subject_token_type"),
		ClientID:         clientID,
		ClientSecret:     clientSecret,
		RemoteAddress:    c.AppContext.IPAddress(),
	})
	if err != nil {
		writeOpaqueInvalidGrant(w)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	writeWIJSON(w, http.StatusOK, resp)
}

// workloadIdentityWebhookPresent accepts a federated bearer token on the Caller URL
// (POST /api/v4/workload_identities/hooks/{binding_id}) and dispatches in-process to the bound incoming webhook.
// The raw webhook ID never leaves the server, and every auth refusal returns an identical opaque 401.
func workloadIdentityWebhookPresent(c *Context, w http.ResponseWriter, r *http.Request) {
	bindingID := mux.Vars(r)["binding_id"]
	if !c.App.CheckWorkloadIdentityRateLimitForTarget(r, bindingID) {
		writeOpaqueUnauthorized(w)
		return
	}

	var binding *model.WorkloadTargetBinding
	var err error
	if clientID, clientSecret, ok := r.BasicAuth(); ok {
		binding, err = c.App.WorkloadIdentityPresentWebhookClientCredentials(c.AppContext, bindingID, clientID, clientSecret, c.AppContext.IPAddress())
	} else {
		binding, err = c.App.WorkloadIdentityPresentWebhook(c.AppContext, bindingID, wiBearerToken(r), c.AppContext.IPAddress())
	}
	if err != nil {
		writeOpaqueUnauthorized(w)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, wiMaxHookBodyBytes)
	payload, status, parseErr := decodeWorkloadWebhookPayload(r)
	if parseErr != nil {
		writeWIErr(w, status, parseErr.Error())
		return
	}

	if appErr := c.App.WorkloadIdentityHandleVerifiedWebhook(c.AppContext, binding, payload); appErr != nil {
		statusCode := appErr.StatusCode
		if statusCode == 0 {
			statusCode = http.StatusBadRequest
		}
		writeWIErr(w, statusCode, "webhook delivery failed")
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func decodeWorkloadWebhookPayload(r *http.Request) (*model.IncomingWebhookRequest, int, error) {
	contentType := r.Header.Get("Content-Type")
	var mediaType string
	if contentType != "" {
		var mimeErr error
		mediaType, _, mimeErr = mime.ParseMediaType(contentType)
		if mimeErr != nil && !errors.Is(mimeErr, mime.ErrInvalidMediaParameter) {
			return nil, http.StatusBadRequest, errors.New("invalid content type")
		}
	}

	var maxBytesErr *http.MaxBytesError
	switch mediaType {
	case "application/x-www-form-urlencoded":
		if err := r.ParseForm(); err != nil {
			if errors.As(err, &maxBytesErr) {
				return nil, http.StatusRequestEntityTooLarge, errors.New("request body too large")
			}
			return nil, http.StatusBadRequest, errors.New("invalid form payload")
		}
		payload, appErr := model.IncomingWebhookRequestFromJSON(strings.NewReader(r.FormValue("payload")))
		if appErr != nil {
			return nil, http.StatusBadRequest, errors.New("invalid webhook payload")
		}
		return payload, http.StatusOK, nil
	case "multipart/form-data":
		if err := r.ParseMultipartForm(wiMaxHookBodyBytes); err != nil {
			if errors.As(err, &maxBytesErr) {
				return nil, http.StatusRequestEntityTooLarge, errors.New("request body too large")
			}
			return nil, http.StatusBadRequest, errors.New("invalid multipart payload")
		}
		payload := &model.IncomingWebhookRequest{}
		if err := schema.NewDecoder().Decode(payload, r.PostForm); err != nil {
			return nil, http.StatusBadRequest, errors.New("invalid webhook payload")
		}
		return payload, http.StatusOK, nil
	default:
		body, err := io.ReadAll(r.Body)
		if err != nil {
			if errors.As(err, &maxBytesErr) {
				return nil, http.StatusRequestEntityTooLarge, errors.New("request body too large")
			}
			return nil, http.StatusBadRequest, errors.New("unable to read request body")
		}
		payload, appErr := model.IncomingWebhookRequestFromJSON(strings.NewReader(string(body)))
		if appErr != nil {
			return nil, http.StatusBadRequest, errors.New("invalid webhook payload")
		}
		return payload, http.StatusOK, nil
	}
}

func listWorkloadTemplates(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	writeWIJSON(w, http.StatusOK, trust.Templates())
}

func previewWorkloadMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	var req struct {
		IssuerID       string                          `json:"issuer_id"`
		TemplateParams map[string]string               `json:"template_params"`
		Audience       string                          `json:"audience"`
		Audiences      []string                        `json:"audiences"`
		AudienceMatch  model.WorkloadAudienceMatchType `json:"audience_match"`
		IdentityID     string                          `json:"identity_id"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	issuer, err := c.App.Srv().Store().WorkloadIdentity().GetIssuer(c.AppContext, req.IssuerID)
	if err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	audRule, source := wiAudienceRuleFor(c, issuer, req.Audience, req.Audiences, req.AudienceMatch)
	built, err := trust.BuildWithAudienceRule(issuer.Template, issuer.ID, req.TemplateParams, audRule)
	if err != nil {
		writeWIFieldErr(w, http.StatusBadRequest, err)
		return
	}
	identityRef := req.IdentityID
	if identityRef == "" {
		identityRef = "<identity-id>"
	}
	writeWIJSON(w, http.StatusOK, map[string]any{
		"config": built.Config,
		"rules":  built.Rules,
		"audience": map[string]any{
			"values": audRule.Values,
			"match":  audRule.Match,
			"source": source,
		},
		"snippet": trust.CallerSnippet(issuer.Template, wiSiteURL(c), identityRef, audRule.SnippetAudience()),
	})
}

func testWorkloadMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	var req struct {
		IssuerID       string                          `json:"issuer_id"`
		TemplateParams map[string]string               `json:"template_params"`
		Audience       string                          `json:"audience"`
		Audiences      []string                        `json:"audiences"`
		AudienceMatch  model.WorkloadAudienceMatchType `json:"audience_match"`
		Token          string                          `json:"token"`
		Claims         map[string]any                  `json:"claims"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	hasToken := strings.TrimSpace(req.Token) != ""
	hasClaims := len(req.Claims) > 0
	if !hasToken && !hasClaims {
		writeWIErr(w, http.StatusBadRequest, "token or claims is required")
		return
	}
	issuer, err := c.App.Srv().Store().WorkloadIdentity().GetIssuer(c.AppContext, req.IssuerID)
	if err != nil {
		writeWIStoreErr(w, err, "issuer not found")
		return
	}
	audRule, _ := wiAudienceRuleFor(c, issuer, req.Audience, req.Audiences, req.AudienceMatch)
	built, err := trust.BuildWithAudienceRule(issuer.Template, issuer.ID, req.TemplateParams, audRule)
	if err != nil {
		writeWIFieldErr(w, http.StatusBadRequest, err)
		return
	}
	if hasToken {
		checks := c.App.WorkloadIdentityVerifier().DiagnoseWithAudienceRule(r.Context(), req.Token, issuer, audRule, built.Config)
		writeWIJSON(w, http.StatusOK, map[string]any{
			"mode":   "token",
			"checks": checks,
			"passed": oidc.ChecksPassed(checks),
		})
		return
	}
	checks := oidc.DiagnoseClaims(built.Config, audRule, req.Claims)
	writeWIJSON(w, http.StatusOK, map[string]any{
		"mode":   "claims",
		"checks": checks,
		"passed": oidc.ChecksPassed(checks),
	})
}

func listWorkloadActivity(c *Context, w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	identityID := q.Get("identity_id")
	if !wiHasAdminPerm(c) {
		if identityID == "" {
			c.SetPermissionError(model.PermissionManageWorkloadIdentities)
			return
		}
		identity, err := c.App.Srv().Store().WorkloadIdentity().GetIdentity(c.AppContext, identityID)
		if err != nil {
			writeWIStoreErr(w, err, "identity not found")
			return
		}
		if !wiCanManageIdentity(c, identity) {
			c.SetPermissionError(model.PermissionManageWorkloadIdentities)
			return
		}
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	events, err := c.App.Srv().Store().WorkloadIdentity().ListActivity(c.AppContext, model.WorkloadActivityFilter{
		IdentityID: identityID,
		IssuerID:   q.Get("issuer_id"),
		Result:     model.WorkloadActivityResult(q.Get("result")),
		ReportOnly: q.Get("report_only") == "true",
		Limit:      limit,
		Offset:     offset,
	})
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeWIJSON(w, http.StatusOK, events)
}
