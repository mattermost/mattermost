// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/app/entities"
)

func (a *App) GetEntityCard(rctx request.CTX, typeID, value string) (*model.EntityCard, error) {
	if !a.entitiesEnabled() {
		return nil, model.NewAppError("GetEntityCard", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}

	// A provider is asked even when there is no post, and it is told who is
	// asking. The plugin allows or refuses. The answer is not cached.
	// A value that is only a glossary term is not asked: the term has no
	// hook, and an unknown value gets the same refusal, so the route is not
	// a dictionary. An unscoped matcher that accepts the whole value does
	// ask the plugin. A matcher limited to a team or channel does not: this
	// route has no channel to check, and the refusal matches an unknown value.
	// mm:time is the exception. A scoped matcher, a missing caller, or a plugin
	// that returns nothing leaves the built-in clock to answer.
	card, remote, err := entities.Prepare(rctx.Context(), typeID, value, 0)
	if remote != nil && err == nil && entities.UnscopedPatternCovers(typeID, value) && rctx.Session().UserId != "" {
		if got := a.lookupEntityProvider(rctx, remote, typeID, value, "", 0); got != nil {
			return got, nil
		}
		if typeID != entities.CoreTimeTypeID {
			return nil, model.NewAppError("GetEntityCard", "api.context.permissions.app_error", nil, "", http.StatusForbidden)
		}
		card, err = entities.CoreLookup(rctx.Context(), typeID, value, 0)
	} else if remote != nil && typeID == entities.CoreTimeTypeID {
		card, err = entities.CoreLookup(rctx.Context(), typeID, value, 0)
	} else if remote != nil {
		return nil, model.NewAppError("GetEntityCard", "api.context.permissions.app_error", nil, "", http.StatusForbidden)
	}
	if typeID != entities.CoreTimeTypeID {
		return nil, model.NewAppError("GetEntityCard", "api.context.permissions.app_error", nil, "", http.StatusForbidden)
	}
	if err != nil {
		return nil, model.NewAppError("GetEntityCard", "api.context.invalid_url_param.app_error", map[string]any{"Name": "value"}, err.Error(), http.StatusBadRequest)
	}
	localizeEntityCard(rctx, card)
	return card, nil
}

func (a *App) GetEntityCardFromPost(rctx request.CTX, postID, typeID, value string) (*model.EntityCard, error) {
	if !a.entitiesEnabled() {
		return nil, model.NewAppError("GetEntityCardFromPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	post, err := a.readableEntityPost(rctx, postID)
	if err != nil {
		return nil, err
	}
	a.hydratePostEntities(rctx, post)
	inEntities := postContainsEntity(post, typeID, value)
	inMapEmbed := postContainsMapPreviewEntity(post, typeID, value)
	if !inEntities && !inMapEmbed {
		return nil, model.NewAppError("GetEntityCardFromPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	rev := postRevision(post)
	if !inEntities {
		// A spatial embed may name a provider type with no text matcher, so the
		// provider is asked directly, and only a post that carries the embed can reach it.
		remote := entities.LookupRemote(typeID)
		if remote != nil {
			if got := a.lookupEntityProviderWithRevision(rctx, remote, typeID, value, post.Id, post.CreateAt, rev); got != nil {
				return got, nil
			}
		}
		return nil, model.NewAppError("GetEntityCardFromPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	card, remote, prepErr := entities.Prepare(rctx.Context(), typeID, value, post.CreateAt)
	if prepErr != nil {
		return nil, model.NewAppError("GetEntityCardFromPost", "api.context.invalid_url_param.app_error", map[string]any{"Name": "value"}, prepErr.Error(), http.StatusBadRequest)
	}
	if remote != nil {
		if got := a.lookupEntityProviderWithRevision(rctx, remote, typeID, value, post.Id, post.CreateAt, rev); got != nil {
			return got, nil
		}
	}
	if term, ok := entities.TermCard(typeID, value); ok {
		return term, nil
	}
	if card != nil {
		localizeEntityCard(rctx, card)
		return card, nil
	}
	return entityCardFallback(typeID, value), nil
}

func postContainsMapPreviewEntity(post *model.Post, typeID, value string) bool {
	if post == nil {
		return false
	}
	for _, preview := range model.ParsePostEntityMapPreviews(post.GetProp(model.PostPropsEntityMapPreviews), post.Id) {
		if preview.EntityTypeID == typeID && preview.EntityValue == value {
			return true
		}
	}
	return false
}

func postRevision(post *model.Post) string {
	if post == nil {
		return ""
	}
	return fmt.Sprintf("%d:%s", post.EditAt, strings.Join(post.FileIds, ","))
}

func (a *App) readableEntityPost(rctx request.CTX, postID string) (*model.Post, error) {
	session := rctx.Session()
	if session == nil {
		return nil, model.NewAppError("GetEntityCardForPost", "api.context.session_expired.app_error", nil, "", http.StatusUnauthorized)
	}
	post, appErr, _ := a.GetPostIfAuthorized(rctx, postID, session, false)
	if appErr != nil {
		return nil, appErr
	}
	return post, nil
}

func postContainsEntity(post *model.Post, typeID, value string) bool {
	if post == nil || post.Metadata == nil {
		return false
	}
	for _, entity := range post.Metadata.Entities {
		if entity == nil || entity.Value != value {
			continue
		}
		if slices.Contains(entity.TypeIDs, typeID) {
			return true
		}
	}
	return false
}

func (a *App) GetEntityCardForPost(rctx request.CTX, postID, occurrence, preferredTypeID string) (*model.EntityCard, error) {
	if !a.entitiesEnabled() {
		return nil, model.NewAppError("GetEntityCardForPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	post, err := a.readableEntityPost(rctx, postID)
	if err != nil {
		return nil, err
	}
	a.hydratePostEntities(rctx, post)
	if post.Metadata == nil {
		return nil, model.NewAppError("GetEntityCardForPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	var entity *model.PostEntity
	for _, candidate := range post.Metadata.Entities {
		if candidate != nil && candidate.ID == occurrence {
			entity = candidate
			break
		}
	}
	if entity == nil || len(entity.TypeIDs) == 0 {
		return nil, model.NewAppError("GetEntityCardForPost", "api.context.404.app_error", nil, "", http.StatusNotFound)
	}
	typeIDs := entity.TypeIDs
	if preferredTypeID != "" {
		ordered := make([]string, 0, len(typeIDs))
		for _, typeID := range typeIDs {
			if typeID == preferredTypeID {
				ordered = append(ordered, typeID)
			}
		}
		for _, typeID := range typeIDs {
			if typeID != preferredTypeID {
				ordered = append(ordered, typeID)
			}
		}
		if len(ordered) > 0 && ordered[0] == preferredTypeID {
			typeIDs = ordered
		}
	}
	var thin *model.EntityCard
	rev := postRevision(post)
	for _, typeID := range typeIDs {
		card, remote, err := entities.Prepare(rctx.Context(), typeID, entity.Value, post.CreateAt)
		if err != nil {
			continue
		}
		if remote != nil {
			if got := a.lookupEntityProviderWithRevision(rctx, remote, typeID, entity.Value, post.Id, post.CreateAt, rev); got != nil {
				return got, nil
			}
		}
		if term, ok := entities.TermCard(typeID, entity.Value); ok {
			return term, nil
		}
		if card != nil {
			model.NormalizeEntityCard(card)
			localizeEntityCard(rctx, card)
			if model.EntityCardHasBody(card) || card.Instant != 0 {
				return card, nil
			}
			if thin == nil {
				thin = card
			}
		}
	}
	if thin != nil {
		return thin, nil
	}
	return entityCardFallback(entity.TypeIDs[0], entity.Value), nil
}

func entityCardFallback(typeID, value string) *model.EntityCard {
	return &model.EntityCard{TypeID: typeID, Value: value, Title: value}
}

func localizeEntityCard(rctx request.CTX, card *model.EntityCard) {
	if card == nil || rctx.GetT() == nil || card.TypeID != entities.CoreTimeTypeID {
		return
	}
	card.Title = rctx.T("app.entities.core.timestamp_title")
	if card.Instant == 0 {
		return
	}
	utc := time.UnixMilli(card.Instant).UTC()
	blocks, err := json.Marshal([]map[string]any{
		{
			"type": "text",
			"text": rctx.T("app.entities.core.timestamp_utc", map[string]any{"Time": utc.Format("15:04 MST")}),
		},
		{
			"type":      "text",
			"text":      rctx.T("app.entities.core.timestamp_as_written", map[string]any{"Value": card.Value}),
			"is_subtle": true,
		},
	})
	if err != nil {
		return
	}
	card.Blocks = blocks
}

func (a *App) lookupEntityProvider(rctx request.CTX, remote *entities.Remote, typeID, value, postID string, createAt int64) *model.EntityCard {
	return a.lookupEntityProviderWithRevision(rctx, remote, typeID, value, postID, createAt, "")
}

func (a *App) lookupEntityProviderWithRevision(rctx request.CTX, remote *entities.Remote, typeID, value, postID string, createAt int64, postRev string) *model.EntityCard {
	env := a.GetPluginsEnvironment()
	if env == nil || remote == nil {
		return nil
	}
	hooks, err := env.HooksForPlugin(remote.Provider.Owner)
	if err != nil {
		return nil
	}
	userID := rctx.Session().UserId
	// The caller is always named. When postID is set, read access was already
	// checked. When it is empty, the plugin allows or refuses, and the answer
	// is not stored. A shared card stored for a post is one value for every
	// reader, so that stored card must not depend on the caller.
	key, cacheable := "", false
	if postID != "" {
		key, cacheable = entities.CardCacheKeyWithRevision(remote.Provider.String(), remote.Cache, typeID, value, userID, postID, createAt, postRev)
	}
	cardCache := a.Srv().entityCardCache
	if cacheable && cardCache != nil {
		var cached model.EntityCard
		if cacheErr := cardCache.Get(key, &cached); cacheErr == nil {
			cached.TypeID = typeID
			cached.Value = value
			return &cached
		}
	}
	slot, _ := providerLookupSlot.LoadOrStore(remote.Provider.String(), make(chan struct{}, entityProviderLookupCap))
	slots := slot.(chan struct{})
	select {
	case slots <- struct{}{}:
	default:
		return nil
	}
	type lookupResult struct {
		card *model.EntityCard
		err  error
	}
	done := make(chan lookupResult, 1)
	go func() {
		defer func() { <-slots }()
		card, lookupErr := hooks.EntityLookup(&plugin.Context{}, &model.EntityLookupRequest{
			Provider: remote.Provider.Name,
			Type:     entities.LocalRef(remote.Provider.Owner, typeID),
			Value:    value,
			UserID:   userID,
			PostID:   postID,
			CreateAt: createAt,
		})
		done <- lookupResult{card: card, err: lookupErr}
	}()
	var card *model.EntityCard
	select {
	case <-rctx.Context().Done():
		return nil
	case <-time.After(entityProviderBudget):
		return nil
	case result := <-done:
		card, err = result.card, result.err
	}
	if err != nil || card == nil {
		return nil
	}
	card.TypeID = typeID
	card.Value = value
	model.NormalizeEntityCard(card)
	qualifyEntityCardLinks(remote.Provider.Owner, card)
	if cacheable && cardCache != nil {
		if err := cardCache.SetWithExpiry(key, card, remote.CacheTTL); err != nil {
			rctx.Logger().Warn("Failed to cache entity card", mlog.String("type_id", typeID), mlog.Err(err))
		}
	}
	return card
}

// qualifyEntityCardLinks writes each related type as a wire id. A provider
// may name one of its own types by its bare name. A related term that arrived
// without a URL takes the link stored for that term. The caller can already
// read the card this link is attached to.
func qualifyEntityCardLinks(owner string, card *model.EntityCard) {
	for i := range card.Related {
		if card.Related[i].TypeID != "" {
			ref, ok := entities.ResolveRef(owner, card.Related[i].TypeID)
			if !ok {
				card.Related[i].TypeID = ""
			} else {
				card.Related[i].TypeID = ref.String()
			}
		}
		if card.Related[i].URL != "" || card.Related[i].TypeID == "" || card.Related[i].Text == "" {
			continue
		}
		term, ok := entities.TermCard(card.Related[i].TypeID, card.Related[i].Text)
		if !ok {
			continue
		}
		card.Related[i].URL = term.URL
		card.Related[i].Label = cmp.Or(card.Related[i].Label, term.Title)
	}
	for i := range card.Rows {
		if card.Rows[i].TypeID == "" {
			continue
		}
		ref, ok := entities.ResolveRef(owner, card.Rows[i].TypeID)
		if !ok {
			card.Rows[i].TypeID = ""
			continue
		}
		card.Rows[i].TypeID = ref.String()
	}
	card.Blocks = model.WalkEntityCardBlocks(card.Blocks, func(typeID string) string {
		ref, ok := entities.ResolveRef(owner, typeID)
		if !ok {
			return ""
		}
		return ref.String()
	})
}

func (a *App) RegisterPluginEntityType(pluginID string, t *model.EntityType) error {
	if !a.entitiesEnabled() {
		return model.NewAppError("RegisterPluginEntityType", model.EntitiesDisabledError, nil, "", http.StatusNotImplemented)
	}
	if err := entities.AddType(pluginID, t); err != nil {
		return model.NewAppError("RegisterPluginEntityType", "api.context.invalid_body_param.app_error", map[string]any{"Name": "type"}, err.Error(), http.StatusBadRequest)
	}
	return nil
}

func (a *App) RegisterPluginEntityMatcher(pluginID string, m *model.EntityMatcher) error {
	if !a.entitiesEnabled() {
		return model.NewAppError("RegisterPluginEntityMatcher", model.EntitiesDisabledError, nil, "", http.StatusNotImplemented)
	}
	if err := entities.AddMatcher(pluginID, m); err != nil {
		return model.NewAppError("RegisterPluginEntityMatcher", "api.context.invalid_body_param.app_error", map[string]any{"Name": "matcher"}, err.Error(), http.StatusBadRequest)
	}
	return nil
}

func (a *App) UnregisterPluginEntityMatcher(pluginID, name string) error {
	if !a.entitiesEnabled() {
		return model.NewAppError("UnregisterPluginEntityMatcher", model.EntitiesDisabledError, nil, "", http.StatusNotImplemented)
	}
	if err := entities.UnregisterMatcher(pluginID, name); err != nil {
		return model.NewAppError("UnregisterPluginEntityMatcher", "api.context.invalid_body_param.app_error", map[string]any{"Name": "matcher"}, err.Error(), http.StatusBadRequest)
	}
	return nil
}

func (a *App) RegisterPluginEntityTerms(pluginID, typeName string, terms []model.EntityTerm) error {
	if !a.entitiesEnabled() {
		return model.NewAppError("RegisterPluginEntityTerms", model.EntitiesDisabledError, nil, "", http.StatusNotImplemented)
	}
	if _, _, err := entities.ReplaceTerms(pluginID, typeName, terms); err != nil {
		return model.NewAppError("RegisterPluginEntityTerms", "api.context.invalid_body_param.app_error", map[string]any{"Name": "terms"}, err.Error(), http.StatusBadRequest)
	}
	return nil
}

func (a *App) RegisterPluginEntityProvider(pluginID string, p *model.EntityProvider) error {
	if !a.entitiesEnabled() {
		return model.NewAppError("RegisterPluginEntityProvider", model.EntitiesDisabledError, nil, "", http.StatusNotImplemented)
	}
	if err := entities.AddProvider(pluginID, p); err != nil {
		return model.NewAppError("RegisterPluginEntityProvider", "api.context.invalid_body_param.app_error", map[string]any{"Name": "provider"}, err.Error(), http.StatusBadRequest)
	}
	return nil
}
