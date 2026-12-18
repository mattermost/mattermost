// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package api4

import (
	"crypto/hmac"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/gorilla/mux"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/channels/app/workloadidentity/trust"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/einterfaces"
)

const wiStaticSourceBotToken = "bot_token"

type workloadOwnerView struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Active      bool   `json:"active"`
}

type workloadMethodView struct {
	*model.WorkloadAuthMethod
	IssuerID      string                          `json:"issuer_id,omitempty"`
	IssuerName    string                          `json:"issuer_name,omitempty"`
	Template      model.WorkloadIssuerTemplate    `json:"template,omitempty"`
	Subject       string                          `json:"subject,omitempty"`
	Audience      string                          `json:"audience,omitempty"`
	Audiences     []string                        `json:"audiences,omitempty"`
	AudienceMatch model.WorkloadAudienceMatchType `json:"audience_match,omitempty"`
}

type workloadIssuedCredential struct {
	MethodID     string `json:"method_id"`
	Type         string `json:"type"`
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	Token        string `json:"token,omitempty"`
	TokenID      string `json:"token_id,omitempty"`
}

type workloadIdentityView struct {
	*model.WorkloadIdentity
	BotUsername         string                         `json:"bot_username,omitempty"`
	UseWorkloadIdentity bool                           `json:"use_workload_identity,omitempty"`
	Owners              []workloadOwnerView            `json:"owners"`
	Methods             []workloadMethodView           `json:"methods"`
	Bindings            []*model.WorkloadTargetBinding `json:"bindings"`
	IssuedCredential    *workloadIssuedCredential      `json:"issued_credential,omitempty"`
}

type workloadBotTokenView struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	CreateAt    int64  `json:"create_at"`
	ExpiresAt   int64  `json:"expires_at"`
	LastUsedAt  int64  `json:"last_used_at"`
	Adopted     bool   `json:"adopted"`
}

type workloadUnmanagedBot struct {
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Description string `json:"description"`
	Adoptable   bool   `json:"adoptable"`
	Reason      string `json:"reason,omitempty"`
}

// workloadUnmanagedWebhook carries an HMAC-keyed opaque ref instead of the raw webhook ID.
type workloadUnmanagedWebhook struct {
	Ref         string `json:"ref"`
	DisplayName string `json:"display_name"`
	ChannelID   string `json:"channel_id"`
	TeamID      string `json:"team_id"`
}

func buildWorkloadIdentityView(c *Context, identity *model.WorkloadIdentity) (*workloadIdentityView, error) {
	ws := c.App.Srv().Store().WorkloadIdentity()
	view := &workloadIdentityView{
		WorkloadIdentity: identity,
		Owners:           []workloadOwnerView{},
		Methods:          []workloadMethodView{},
	}

	if identity.BotUserID != "" {
		if botUser, appErr := c.App.GetUser(c.AppContext, identity.BotUserID); appErr == nil {
			view.BotUsername = botUser.Username
		}
		if bot, bErr := c.App.Srv().Store().Bot().Get(identity.BotUserID, true); bErr == nil && bot != nil {
			view.UseWorkloadIdentity = bot.UseWorkloadIdentity
		}
	}

	owners, err := ws.ListOwners(c.AppContext, identity.ID)
	if err != nil {
		return nil, err
	}
	for _, o := range owners {
		ov := workloadOwnerView{UserID: o.UserID}
		if u, appErr := c.App.GetUser(c.AppContext, o.UserID); appErr == nil {
			ov.Username = u.Username
			ov.DisplayName = u.GetDisplayName(model.ShowUsername)
			ov.Active = u.DeleteAt == 0
		}
		view.Owners = append(view.Owners, ov)
	}

	methods, err := ws.ListMethodsByIdentity(c.AppContext, identity.ID)
	if err != nil {
		return nil, err
	}
	issuers := map[string]*model.WorkloadIssuer{}
	var staticTokenIDs []string
	for _, m := range methods {
		mv := workloadMethodView{WorkloadAuthMethod: m}
		if m.OIDCConfig != nil {
			mv.IssuerID = m.OIDCConfig.IssuerID
			mv.Subject = m.OIDCConfig.SubjectValue
			mv.Audience = m.OIDCConfig.Audience
			issuer, ok := issuers[mv.IssuerID]
			if !ok {
				if issuer, err = ws.GetIssuer(c.AppContext, mv.IssuerID); err == nil {
					issuers[mv.IssuerID] = issuer
				}
			}
			if issuer != nil {
				mv.IssuerName = issuer.Name
				mv.Template = issuer.Template
			}
		}
		if m.StaticConfig != nil && m.StaticConfig.TokenID != "" {
			staticTokenIDs = append(staticTokenIDs, m.StaticConfig.TokenID)
		}
		view.Methods = append(view.Methods, mv)
	}
	_ = staticTokenIDs

	bindings, err := ws.ListBindingsByIdentity(c.AppContext, identity.ID)
	if err != nil {
		return nil, err
	}
	view.Bindings = c.App.WorkloadIdentity().PopulateBindingViews(bindings)
	return view, nil
}

func loadManagedWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) *model.WorkloadIdentity {
	identity, err := c.App.Srv().Store().WorkloadIdentity().GetIdentity(c.AppContext, mux.Vars(r)["identity_id"])
	if err != nil {
		writeWIStoreErr(w, err, "identity not found")
		return nil
	}
	if !wiCanManageIdentity(c, identity) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return nil
	}
	return identity
}

func writeWorkloadIdentityView(c *Context, w http.ResponseWriter, identity *model.WorkloadIdentity, status int) {
	view, err := buildWorkloadIdentityView(c, identity)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeWIJSON(w, status, view)
}

func listWorkloadIdentities(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	identities, err := c.App.Srv().Store().WorkloadIdentity().ListIdentities(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]*workloadIdentityView, 0, len(identities))
	for _, ident := range identities {
		if !wiCanManageIdentity(c, ident) {
			continue
		}
		v, vErr := buildWorkloadIdentityView(c, ident)
		if vErr != nil {
			writeWIErr(w, http.StatusInternalServerError, vErr.Error())
			return
		}
		out = append(out, v)
	}
	writeWIJSON(w, http.StatusOK, out)
}

func createWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		BotUserID   string `json:"bot_user_id"`
		CreateBot   *struct {
			Username     string `json:"username"`
			DisplayName  string `json:"display_name"`
			Description  string `json:"description"`
			Role         string `json:"role"`
			PostAll      bool   `json:"post_all"`
			PostChannels bool   `json:"post_channels"`
		} `json:"create_bot"`
		CreateWebhooks []struct {
			ChannelID         string   `json:"channel_id"`
			DisplayName       string   `json:"display_name"`
			Description       string   `json:"description"`
			Username          string   `json:"username"`
			IconURL           string   `json:"icon_url"`
			ChannelLocked     bool     `json:"channel_locked"`
			AllowedChannelIDs []string `json:"allowed_channel_ids"`
			LegacySecretURL   bool     `json:"legacy_secret_url"`
			ActAsBot          bool     `json:"act_as_bot"`
		} `json:"create_webhooks"`
		InitialMethod *struct {
			Name           string                          `json:"name"`
			Type           model.WorkloadAuthMethodType    `json:"type"`
			ExpiresAt      int64                           `json:"expires_at"`
			IssuerID       string                          `json:"issuer_id"`
			TemplateParams map[string]string               `json:"template_params"`
			Audience       string                          `json:"audience"`
			Audiences      []string                        `json:"audiences"`
			AudienceMatch  model.WorkloadAudienceMatchType `json:"audience_match"`
			OIDCConfig     *model.WorkloadOIDCMethodConfig `json:"oidc_config"`
			CreateToken    bool                            `json:"create_token"`
		} `json:"initial_method"`
		Labels         []string `json:"labels"`
		OwnerIDs       []string `json:"owner_ids"`
		OwnerUsernames []string `json:"owner_usernames"`
		ExpiresAt      int64    `json:"expires_at"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeWIErr(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.CreateBot != nil && req.BotUserID != "" {
		writeWIErr(w, http.StatusBadRequest, "specify either create_bot or bot_user_id, not both")
		return
	}

	actor := c.AppContext.Session().UserId
	sess := *c.AppContext.Session()
	ws := c.App.Srv().Store().WorkloadIdentity()

	explicitOwnerIDs := len(req.OwnerIDs) > 0
	for _, username := range req.OwnerUsernames {
		user, appErr := c.App.GetUserByUsername(strings.TrimPrefix(strings.TrimSpace(username), "@"))
		if appErr != nil || user.IsBot || user.DeleteAt != 0 {
			writeWIErr(w, http.StatusBadRequest, "owner not found or not an active person: "+username)
			return
		}
		req.OwnerIDs = append(req.OwnerIDs, user.Id)
	}

	if req.InitialMethod != nil && req.InitialMethod.Type == model.WorkloadAuthMethodOIDCFederation {
		issuerID := req.InitialMethod.IssuerID
		if req.InitialMethod.OIDCConfig != nil {
			issuerID = req.InitialMethod.OIDCConfig.IssuerID
		}
		issuer, err := ws.GetIssuer(c.AppContext, issuerID)
		if err != nil {
			writeWIErr(w, http.StatusBadRequest, "issuer not found")
			return
		}
		cfg := req.InitialMethod.OIDCConfig
		if cfg == nil {
			audRule, _ := wiAudienceRuleFor(c, issuer, req.InitialMethod.Audience, req.InitialMethod.Audiences, req.InitialMethod.AudienceMatch)
			built, bErr := trust.BuildWithAudienceRule(issuer.Template, issuer.ID, req.InitialMethod.TemplateParams, audRule)
			if bErr != nil {
				writeWIFieldErr(w, http.StatusBadRequest, bErr)
				return
			}
			cfg = built.Config
		}
		if err := trust.ValidateOIDCConfig(cfg); err != nil {
			writeWIErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	var botUsername string
	createdBotUserID := ""
	if req.CreateBot != nil {
		if !*c.App.Config().ServiceSettings.EnableBotAccountCreation {
			writeWIErr(w, http.StatusForbidden, "bot account creation is disabled")
			return
		}
		if !wiHasAdminPerm(c) && !c.App.SessionHasPermissionTo(sess, model.PermissionCreateBot) {
			c.SetPermissionError(model.PermissionCreateBot)
			return
		}
		if strings.TrimSpace(req.CreateBot.Username) == "" {
			writeWIErr(w, http.StatusBadRequest, "bot username is required")
			return
		}
		if model.IsProtectedBotUsername(strings.TrimSpace(req.CreateBot.Username)) {
			writeWIErr(w, http.StatusBadRequest, "bot username is reserved for a built-in system bot")
			return
		}
		bot, appErr := c.App.WorkloadIdentity().InlineCreateBot(
			c.AppContext,
			actor,
			strings.TrimSpace(req.CreateBot.Username),
			strings.TrimSpace(req.CreateBot.DisplayName),
			strings.TrimSpace(req.CreateBot.Description),
		)
		if appErr != nil {
			writeWIErr(w, appErr.StatusCode, appErr.Message)
			return
		}
		req.BotUserID = bot.UserId
		createdBotUserID = bot.UserId
		botUsername = bot.Username
		if req.CreateBot.Role != "" || req.CreateBot.PostAll || req.CreateBot.PostChannels {
			if c.App.SessionHasPermissionTo(sess, model.PermissionManageRoles) {
				roles := []string{model.SystemUserRoleId}
				if req.CreateBot.Role == model.SystemAdminRoleId {
					roles = append(roles, model.SystemAdminRoleId)
				}
				if req.CreateBot.PostAll {
					roles = append(roles, model.SystemPostAllRoleId)
				}
				if req.CreateBot.PostChannels {
					roles = append(roles, model.SystemPostAllPublicRoleId)
				}
				_, _ = c.App.UpdateUserRoles(c.AppContext, bot.UserId, strings.Join(roles, " "), false)
			}
		}
	} else if req.BotUserID != "" {
		if !wiHasAdminPerm(c) {
			if permErr := c.App.SessionHasPermissionToManageBot(c.AppContext, sess, req.BotUserID); permErr != nil {
				c.Err = permErr
				return
			}
		}
		botUser, appErr := c.App.GetUser(c.AppContext, req.BotUserID)
		if appErr != nil || !botUser.IsBot {
			writeWIErr(w, http.StatusBadRequest, "bot account not found")
			return
		}
		if model.IsProtectedBotUsername(botUser.Username) {
			writeWIErr(w, http.StatusBadRequest, "built-in system bots cannot be adopted")
			return
		}
		if botRec, bErr := c.App.Srv().Store().Bot().Get(req.BotUserID, false); bErr == nil && wiBotOwnedByPlugin(c, botRec) {
			writeWIErr(w, http.StatusBadRequest, "plugin-owned bots cannot be adopted")
			return
		}
		if _, err := ws.GetIdentityByBotUserID(c.AppContext, req.BotUserID); err == nil {
			writeWIErr(w, http.StatusConflict, "this bot account is already bound to an identity")
			return
		}
		botUsername = botUser.Username
	}

	ownerSet := make(map[string]struct{}, len(req.OwnerIDs)+1)
	owners := make([]string, 0, len(req.OwnerIDs)+1)
	if (!explicitOwnerIDs || len(req.OwnerIDs) == 0) && actor != "" {
		ownerSet[actor] = struct{}{}
		owners = append(owners, actor)
	}
	var createdHookIDs []string
	var createdIdentityID string
	rollback := func() {
		for _, hid := range createdHookIDs {
			_ = c.App.DeleteIncomingWebhook(hid)
		}
		if createdIdentityID != "" {
			_ = ws.DeleteIdentity(c.AppContext, createdIdentityID)
		}
		if createdBotUserID != "" {
			_, _ = c.App.UpdateBotActive(c.AppContext, createdBotUserID, false)
		}
	}

	if len(strings.TrimSpace(req.Name)) > 255 {
		rollback()
		writeWIErr(w, http.StatusBadRequest, "name must be 255 characters or fewer")
		return
	}
	if len(req.Labels) > 0 && !wiHasAdminPerm(c) {
		rollback()
		writeWIErr(w, http.StatusForbidden, "only administrators can assign labels")
		return
	}
	for _, uid := range req.OwnerIDs {
		uid = strings.TrimSpace(uid)
		if uid == "" {
			continue
		}
		if uid != actor {
			u, uErr := c.App.GetUser(c.AppContext, uid)
			if uErr != nil || u == nil {
				rollback()
				writeWIErr(w, http.StatusBadRequest, "owner user not found")
				return
			}
			if u.IsBot {
				rollback()
				writeWIErr(w, http.StatusBadRequest, "owners must be people, not bot accounts")
				return
			}
			if u.DeleteAt != 0 {
				rollback()
				writeWIErr(w, http.StatusBadRequest, "owners must be active users")
				return
			}
		}
		if _, exists := ownerSet[uid]; !exists {
			ownerSet[uid] = struct{}{}
			owners = append(owners, uid)
		}
	}

	_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)

	now := model.GetMillis()
	labels := req.Labels
	if labels == nil {
		labels = []string{}
	}
	identity := &model.WorkloadIdentity{
		ID:          model.NewId(),
		Name:        strings.TrimSpace(req.Name),
		Description: req.Description,
		Status:      model.WorkloadIdentityStatusActive,
		BotUserID:   req.BotUserID,
		Labels:      labels,
		ExpiresAt:   req.ExpiresAt,
		CreatedBy:   actor,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if err := ws.CreateIdentity(c.AppContext, identity); err != nil {
		rollback()
		writeWIErr(w, http.StatusInternalServerError, "failed to create workload identity")
		return
	}
	createdIdentityID = identity.ID
	for _, uid := range owners {
		if err := ws.AddOwner(c.AppContext, &model.WorkloadOwner{
			IdentityID: identity.ID,
			UserID:     uid,
			AddedBy:    actor,
			AddedAt:    now,
		}); err != nil {
			rollback()
			writeWIErr(w, http.StatusInternalServerError, "failed to assign workload identity owner")
			return
		}
	}
	if policies, pErr := ws.ListPolicies(c.AppContext); pErr == nil {
		target := model.TargetKindBotLogin
		if req.BotUserID == "" && len(req.CreateWebhooks) > 0 {
			target = model.TargetKindIncomingWebhook
		}
		if pol, dErr := c.App.WorkloadIdentity().DecidingPolicy(c.AppContext, policies, identity, target); dErr == nil && pol != nil {
			if pol.Mode == model.WorkloadPolicyModeEnforce && pol.OwnerRules.MinOwners > 1 && len(owners) < pol.OwnerRules.MinOwners {
				rollback()
				writeWIErr(w, http.StatusBadRequest, fmt.Sprintf("policy %q requires at least %d owners", pol.Name, pol.OwnerRules.MinOwners))
				return
			}
		}
	}
	if req.BotUserID != "" {
		if err := ws.CreateBinding(c.AppContext, &model.WorkloadTargetBinding{
			ID:          model.NewId(),
			IdentityID:  identity.ID,
			Kind:        model.TargetKindBotLogin,
			TargetRef:   botUsername,
			DisplayName: "Act as " + botUsername,
			Enabled:     true,
			CreatedBy:   actor,
			CreatedAt:   now,
			UpdatedAt:   now,
		}); err != nil {
			rollback()
			writeWIErr(w, http.StatusInternalServerError, "failed to create bot binding")
			return
		}
	}
	for _, wh := range req.CreateWebhooks {
		ch, chErr := c.App.GetChannel(c.AppContext, wh.ChannelID)
		if chErr != nil {
			rollback()
			writeWIErr(w, http.StatusBadRequest, "channel not found")
			return
		}
		if !wiHasAdminPerm(c) && !c.App.SessionHasPermissionToTeam(sess, ch.TeamId, model.PermissionManageOwnIncomingWebhooks) {
			rollback()
			c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
			return
		}
		if ok, _ := c.App.SessionHasPermissionToReadChannelRBACOnly(c.AppContext, sess, ch); !ok {
			rollback()
			c.SetPermissionError(model.PermissionReadChannelContent)
			return
		}
		// Workload-identity webhooks are always channel-locked to their default channel plus any approved allowed_channel_ids.
		allowedChannelIDs := []string{ch.Id}
		for _, extraID := range wh.AllowedChannelIDs {
			extraID = strings.TrimSpace(extraID)
			if extraID == "" || slices.Contains(allowedChannelIDs, extraID) {
				continue
			}
			extraCh, extraErr := c.App.GetChannel(c.AppContext, extraID)
			if extraErr != nil || extraCh == nil {
				rollback()
				writeWIErr(w, http.StatusBadRequest, "approved channel not found")
				return
			}
			if !wiHasAdminPerm(c) && !c.App.SessionHasPermissionToTeam(sess, extraCh.TeamId, model.PermissionManageOwnIncomingWebhooks) {
				rollback()
				c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
				return
			}
			if ok, _ := c.App.SessionHasPermissionToReadChannelRBACOnly(c.AppContext, sess, extraCh); !ok {
				rollback()
				c.SetPermissionError(model.PermissionReadChannelContent)
				return
			}
			allowedChannelIDs = append(allowedChannelIDs, extraCh.Id)
		}
		hook, hErr := c.App.WorkloadIdentity().InlineCreateWebhook(c.AppContext, actor, einterfaces.WorkloadIdentityWebhookOptions{
			ChannelID:       ch.Id,
			DisplayName:     wh.DisplayName,
			Description:     wh.Description,
			Username:        wh.Username,
			IconURL:         wh.IconURL,
			ChannelLocked:   true,
			LegacySecretURL: wh.LegacySecretURL,
		})
		if hErr != nil {
			rollback()
			writeWIErr(w, hErr.StatusCode, hErr.Message)
			return
		}
		createdHookIDs = append(createdHookIDs, hook.Id)
		b := &model.WorkloadTargetBinding{
			ID:          model.NewId(),
			IdentityID:  identity.ID,
			Kind:        model.TargetKindIncomingWebhook,
			TargetRef:   hook.Id,
			DisplayName: hook.DisplayName,
			Enabled:     true,
			Constraints: model.WorkloadTargetConstraints{
				ActAsBot:          wh.ActAsBot,
				AllowedChannelIDs: allowedChannelIDs,
			},
			CreatedBy: actor,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := ws.CreateBinding(c.AppContext, b); err != nil {
			rollback()
			writeWIErr(w, http.StatusInternalServerError, "failed to create webhook binding")
			return
		}
		if wh.LegacySecretURL {
			_ = wiCreateWebhookSecretMethod(c, ws, identity.ID, actor, hook, now)
		}
	}

	var issuedCred *workloadIssuedCredential
	if req.InitialMethod != nil && req.InitialMethod.Type != "" {
		cred, status, errMsg := wiCreateMethodForIdentity(c, identity, wiMethodCreateInput{
			Name:           req.InitialMethod.Name,
			Type:           req.InitialMethod.Type,
			Enabled:        true,
			ExpiresAt:      req.InitialMethod.ExpiresAt,
			IssuerID:       req.InitialMethod.IssuerID,
			TemplateParams: req.InitialMethod.TemplateParams,
			Audience:       req.InitialMethod.Audience,
			Audiences:      req.InitialMethod.Audiences,
			AudienceMatch:  req.InitialMethod.AudienceMatch,
			OIDCConfig:     req.InitialMethod.OIDCConfig,
			CreateToken:    req.InitialMethod.CreateToken,
		})
		if errMsg != "" {
			rollback()
			writeWIErr(w, status, errMsg)
			return
		}
		issuedCred = cred
	}

	if err := c.App.WorkloadIdentity().ReconcileIdentity(c.AppContext, identity); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityCreate, actor, map[string]any{
		"identity_id": identity.ID,
	})
	view, vErr := buildWorkloadIdentityView(c, identity)
	if vErr != nil {
		writeWIErr(w, http.StatusInternalServerError, vErr.Error())
		return
	}
	view.IssuedCredential = issuedCred
	writeWIJSON(w, http.StatusCreated, view)
}

func getWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	writeWorkloadIdentityView(c, w, identity, http.StatusOK)
}

func updateWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Labels      []string `json:"labels"`
		ExpiresAt   *int64   `json:"expires_at"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		writeWIErr(w, http.StatusBadRequest, "name is required")
		return
	}
	isAdmin := wiHasAdminPerm(c)
	if req.Labels != nil && !slices.Equal(req.Labels, identity.Labels) {
		if !isAdmin {
			writeWIErr(w, http.StatusForbidden, "only an administrator can change identity labels")
			return
		}
		identity.Labels = req.Labels
	}
	if identity.Labels == nil {
		identity.Labels = []string{}
	}
	if req.ExpiresAt != nil && *req.ExpiresAt != identity.ExpiresAt {
		// Non-admin owners may tighten an expiry, but cannot extend or remove an existing one.
		if !isAdmin && (*req.ExpiresAt == 0 || (identity.ExpiresAt > 0 && *req.ExpiresAt > identity.ExpiresAt)) {
			writeWIErr(w, http.StatusForbidden, "only an administrator can extend or remove identity expiration")
			return
		}
		identity.ExpiresAt = *req.ExpiresAt
	}
	identity.Name = strings.TrimSpace(req.Name)
	identity.Description = req.Description
	identity.UpdatedAt = model.GetMillis()
	if err := c.App.Srv().Store().WorkloadIdentity().UpdateIdentity(c.AppContext, identity); err != nil {
		writeWIStoreErr(w, err, "identity not found")
		return
	}
	c.App.WorkloadIdentity().InvalidateSessionPolicyCache(identity.ID)
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityUpdate, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
	})
	writeWorkloadIdentityView(c, w, identity, http.StatusOK)
}

func deleteWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	if appErr := c.App.WorkloadIdentity().RevokeAllTokens(c.AppContext, identity.ID); appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	// Release governed bot (tokens already revoked above) and delete workload-only webhooks
	// so deleting an identity neither bricks objects nor silently reopens unauthenticated URLs.
	if identity.BotUserID != "" {
		if bot, bErr := c.App.Srv().Store().Bot().Get(identity.BotUserID, true); bErr == nil && bot != nil && bot.UseWorkloadIdentity {
			bot.UseWorkloadIdentity = false
			_, _ = c.App.Srv().Store().Bot().Update(bot)
		}
	}
	if bindings, bErr := ws.ListBindingsByIdentity(c.AppContext, identity.ID); bErr == nil {
		for _, b := range bindings {
			if b.Kind == model.TargetKindIncomingWebhook && b.TargetRef != "" {
				if hook, hErr := c.App.GetIncomingWebhook(b.TargetRef); hErr == nil && hook != nil && hook.UseWorkloadIdentity {
					_ = c.App.DeleteIncomingWebhook(hook.Id)
				}
			}
		}
	}
	if err := ws.DeleteIdentity(c.AppContext, identity.ID); err != nil {
		writeWIStoreErr(w, err, "identity not found")
		return
	}
	c.App.WorkloadIdentity().InvalidateSessionPolicyCache(identity.ID)
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityDelete, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
	})
	w.WriteHeader(http.StatusNoContent)
}

func addWorkloadIdentityOwner(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		Username string `json:"username"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	user, appErr := c.App.GetUserByUsername(strings.TrimPrefix(strings.TrimSpace(req.Username), "@"))
	if appErr != nil {
		writeWIErr(w, http.StatusNotFound, "user not found")
		return
	}
	if user.IsBot {
		writeWIErr(w, http.StatusBadRequest, "owners must be people, not bot accounts")
		return
	}
	if user.DeleteAt != 0 {
		writeWIErr(w, http.StatusBadRequest, "owners must be active users")
		return
	}
	if err := c.App.Srv().Store().WorkloadIdentity().AddOwner(c.AppContext, &model.WorkloadOwner{
		IdentityID: identity.ID,
		UserID:     user.Id,
		AddedBy:    c.AppContext.Session().UserId,
		AddedAt:    model.GetMillis(),
	}); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := c.App.WorkloadIdentity().ReconcileIdentity(c.AppContext, identity); err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	c.App.WorkloadIdentity().InvalidateSessionPolicyCache(identity.ID)
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityUpdate, c.AppContext.Session().UserId, map[string]any{
		"action":        "add_owner",
		"identity_id":   identity.ID,
		"owner_user_id": user.Id,
	})
	writeWorkloadIdentityView(c, w, identity, http.StatusOK)
}

func removeWorkloadIdentityOwner(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	removedUID := mux.Vars(r)["user_id"]
	if err := c.App.Srv().Store().WorkloadIdentity().RemoveOwner(c.AppContext, identity.ID, removedUID); err != nil {
		writeWIErr(w, http.StatusInternalServerError, "failed to remove owner")
		return
	}
	if err := c.App.WorkloadIdentity().ReconcileIdentity(c.AppContext, identity); err != nil {
		writeWIErr(w, http.StatusInternalServerError, "failed to reconcile identity")
		return
	}
	c.App.WorkloadIdentity().InvalidateSessionPolicyCache(identity.ID)
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityUpdate, c.AppContext.Session().UserId, map[string]any{
		"action":        "remove_owner",
		"identity_id":   identity.ID,
		"owner_user_id": removedUID,
	})
	writeWorkloadIdentityView(c, w, identity, http.StatusOK)
}

func suspendWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	byAdmin := wiHasAdminPerm(c)
	updated, appErr := c.App.WorkloadIdentity().Suspend(c.AppContext, identity.ID, byAdmin)
	if appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentitySuspend, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
		"by_admin":    byAdmin,
	})
	writeWorkloadIdentityView(c, w, updated, http.StatusOK)
}

func resumeWorkloadIdentity(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	updated, appErr := c.App.WorkloadIdentity().Resume(c.AppContext, identity.ID, wiHasAdminPerm(c))
	if appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityResume, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
	})
	writeWorkloadIdentityView(c, w, updated, http.StatusOK)
}

func endWorkloadIdentityTokens(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	if appErr := c.App.WorkloadIdentity().RevokeAllTokens(c.AppContext, identity.ID); appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityRevokeAll, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
	})
	reloaded, err := c.App.Srv().Store().WorkloadIdentity().GetIdentity(c.AppContext, identity.ID)
	if err != nil {
		writeWIStoreErr(w, err, "identity not found")
		return
	}
	writeWorkloadIdentityView(c, w, reloaded, http.StatusOK)
}

type wiMethodCreateInput struct {
	Name           string
	Type           model.WorkloadAuthMethodType
	Enabled        bool
	ExpiresAt      int64
	IssuerID       string
	TemplateParams map[string]string
	Audience       string
	Audiences      []string
	AudienceMatch  model.WorkloadAudienceMatchType
	OIDCConfig     *model.WorkloadOIDCMethodConfig
	TokenID        string
	CreateToken    bool
}

type workloadMethodCreateResponse struct {
	workloadMethodView
	ClientID     string `json:"client_id,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
	Token        string `json:"token,omitempty"`
	TokenID      string `json:"token_id,omitempty"`
}

func wiCreateMethodForIdentity(c *Context, identity *model.WorkloadIdentity, in wiMethodCreateInput) (*workloadIssuedCredential, int, string) {
	ws := c.App.Srv().Store().WorkloadIdentity()
	now := model.GetMillis()
	actor := c.AppContext.Session().UserId

	switch in.Type {
	case model.WorkloadAuthMethodClientCredentials:
		secret, prefix, hash, err := app.WorkloadIdentityGenerateClientSecret()
		if err != nil {
			return nil, http.StatusInternalServerError, "failed to generate client secret"
		}
		clientID := "wi_" + model.NewId()
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = "Client credentials"
		}
		method := &model.WorkloadAuthMethod{
			ID:         model.NewId(),
			IdentityID: identity.ID,
			Type:       model.WorkloadAuthMethodClientCredentials,
			Name:       name,
			Enabled:    in.Enabled,
			ExpiresAt:  in.ExpiresAt,
			CreatedBy:  actor,
			CreatedAt:  now,
			UpdatedAt:  now,
			ClientCredentialsConfig: &model.WorkloadClientCredentialsConfig{
				ClientID:     clientID,
				SecretPrefix: prefix,
				SecretHash:   hash,
			},
		}
		_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)
		_, enforced, reason, evalErr := c.App.WorkloadIdentity().EvaluateStaticTokenCompliance(c.AppContext, identity, method, true)
		if evalErr != nil {
			return nil, http.StatusInternalServerError, "failed to evaluate policy"
		}
		if enforced {
			return nil, http.StatusBadRequest, reason
		}
		if err := ws.CreateMethod(c.AppContext, method); err != nil {
			return nil, http.StatusInternalServerError, err.Error()
		}
		c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodCreate, actor, map[string]any{
			"identity_id": identity.ID,
			"method_id":   method.ID,
			"kind":        "client_credentials",
		})
		return &workloadIssuedCredential{
			MethodID:     method.ID,
			Type:         string(model.WorkloadAuthMethodClientCredentials),
			ClientID:     clientID,
			ClientSecret: secret,
		}, http.StatusCreated, ""

	case model.WorkloadAuthMethodStaticToken:
		if identity.BotUserID == "" {
			return nil, http.StatusBadRequest, "identity has no bot"
		}
		var tok *model.UserAccessToken
		var oneTimeToken string
		if in.CreateToken {
			desc := strings.TrimSpace(in.Name)
			if desc == "" {
				desc = "Workload static key"
			}
			// Check policy BEFORE minting the token.
			probe := &model.WorkloadAuthMethod{
				ID:         model.NewId(),
				IdentityID: identity.ID,
				Type:       model.WorkloadAuthMethodStaticToken,
				Name:       desc,
				Enabled:    in.Enabled,
				ExpiresAt:  in.ExpiresAt,
				CreatedBy:  actor,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)
			_, enforced, reason, evalErr := c.App.WorkloadIdentity().EvaluateStaticTokenCompliance(c.AppContext, identity, probe, true)
			if evalErr != nil {
				return nil, http.StatusInternalServerError, "failed to evaluate policy"
			}
			if enforced {
				return nil, http.StatusBadRequest, reason
			}
			candidate := &model.UserAccessToken{
				Token:       model.NewId(),
				UserId:      identity.BotUserID,
				Description: desc,
				CreateAt:    now,
				ExpiresAt:   in.ExpiresAt,
			}
			if expErr := c.App.WorkloadIdentity().EnforceBotTokenExpiryPolicy(c.AppContext, identity.BotUserID, candidate); expErr != nil {
				return nil, expErr.StatusCode, expErr.Message
			}
			saved, sErr := c.App.Srv().Store().UserAccessToken().Save(candidate)
			if sErr != nil {
				return nil, http.StatusInternalServerError, sErr.Error()
			}
			tok = saved
			oneTimeToken = saved.Token
		} else {
			var tErr error
			tok, tErr = c.App.Srv().Store().UserAccessToken().Get(in.TokenID)
			if tErr != nil || tok.UserId != identity.BotUserID || !tok.IsActive {
				return nil, http.StatusBadRequest, "bot token not found for this identity's bot"
			}
			if tok.WorkloadIdentityId != "" {
				return nil, http.StatusBadRequest, "exchange-issued tokens cannot be adopted as static methods"
			}
		}

		methods, err := ws.ListMethodsByIdentity(c.AppContext, identity.ID)
		if err != nil {
			return nil, http.StatusInternalServerError, err.Error()
		}
		for _, m := range methods {
			if m.StaticConfig != nil && m.StaticConfig.TokenID == tok.Id {
				return nil, http.StatusConflict, "this token is already adopted"
			}
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = tok.Description
		}
		method := &model.WorkloadAuthMethod{
			ID:         model.NewId(),
			IdentityID: identity.ID,
			Type:       model.WorkloadAuthMethodStaticToken,
			Name:       name,
			Enabled:    in.Enabled,
			ExpiresAt:  tok.ExpiresAt,
			CreatedBy:  actor,
			CreatedAt:  now,
			UpdatedAt:  now,
			StaticConfig: &model.WorkloadStaticTokenConfig{
				SourceKind: wiStaticSourceBotToken,
				Reference:  tok.Id,
				TokenID:    tok.Id,
			},
		}
		if !in.CreateToken {
			_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)
			_, enforced, reason, evalErr := c.App.WorkloadIdentity().EvaluateStaticTokenCompliance(c.AppContext, identity, method, true)
			if evalErr != nil {
				return nil, http.StatusInternalServerError, "failed to evaluate policy"
			}
			if enforced {
				return nil, http.StatusBadRequest, reason
			}
		}
		if err := ws.CreateMethod(c.AppContext, method); err != nil {
			if oneTimeToken != "" {
				_ = c.App.RevokeUserAccessToken(c.AppContext, tok)
			}
			return nil, http.StatusInternalServerError, err.Error()
		}
		c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodCreate, actor, map[string]any{
			"identity_id": identity.ID,
			"token_id":    tok.Id,
			"kind":        "static_token",
		})
		if oneTimeToken != "" {
			return &workloadIssuedCredential{
				MethodID: method.ID,
				Type:     string(model.WorkloadAuthMethodStaticToken),
				Token:    oneTimeToken,
				TokenID:  tok.Id,
			}, http.StatusCreated, ""
		}
		return &workloadIssuedCredential{
			MethodID: method.ID,
			Type:     string(model.WorkloadAuthMethodStaticToken),
			TokenID:  tok.Id,
		}, http.StatusCreated, ""

	case model.WorkloadAuthMethodOIDCFederation:
		issuerID := in.IssuerID
		if in.OIDCConfig != nil {
			issuerID = in.OIDCConfig.IssuerID
		}
		issuer, err := ws.GetIssuer(c.AppContext, issuerID)
		if err != nil {
			return nil, http.StatusBadRequest, "issuer not found"
		}
		cfg := in.OIDCConfig
		if cfg == nil {
			audRule, _ := wiAudienceRuleFor(c, issuer, in.Audience, in.Audiences, in.AudienceMatch)
			built, bErr := trust.BuildWithAudienceRule(issuer.Template, issuer.ID, in.TemplateParams, audRule)
			if bErr != nil {
				return nil, http.StatusBadRequest, bErr.Error()
			}
			cfg = built.Config
		}
		if err := trust.ValidateOIDCConfig(cfg); err != nil {
			return nil, http.StatusBadRequest, err.Error()
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = issuer.Name
		}
		method := &model.WorkloadAuthMethod{
			ID:         model.NewId(),
			IdentityID: identity.ID,
			Type:       model.WorkloadAuthMethodOIDCFederation,
			Name:       name,
			Enabled:    in.Enabled,
			ExpiresAt:  in.ExpiresAt,
			CreatedBy:  actor,
			CreatedAt:  now,
			UpdatedAt:  now,
			OIDCConfig: cfg,
		}
		if err := ws.CreateMethod(c.AppContext, method); err != nil {
			return nil, http.StatusInternalServerError, "failed to create authentication method"
		}
		c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodCreate, actor, map[string]any{
			"identity_id": identity.ID,
			"method_id":   method.ID,
			"type":        string(model.WorkloadAuthMethodOIDCFederation),
		})
		return &workloadIssuedCredential{
			MethodID: method.ID,
			Type:     string(model.WorkloadAuthMethodOIDCFederation),
		}, http.StatusCreated, ""

	default:
		return nil, http.StatusBadRequest, "unsupported method type"
	}
}

func createWorkloadIdentityMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		Name           string                          `json:"name"`
		Type           model.WorkloadAuthMethodType    `json:"type"`
		Enabled        *bool                           `json:"enabled"`
		ExpiresAt      int64                           `json:"expires_at"`
		IssuerID       string                          `json:"issuer_id"`
		TemplateParams map[string]string               `json:"template_params"`
		Audience       string                          `json:"audience"`
		Audiences      []string                        `json:"audiences"`
		AudienceMatch  model.WorkloadAudienceMatchType `json:"audience_match"`
		OIDCConfig     *model.WorkloadOIDCMethodConfig `json:"oidc_config"`
		TokenID        string                          `json:"token_id"`
		CreateToken    bool                            `json:"create_token"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	enabled := req.Enabled == nil || *req.Enabled
	cred, status, errMsg := wiCreateMethodForIdentity(c, identity, wiMethodCreateInput{
		Name:           req.Name,
		Type:           req.Type,
		Enabled:        enabled,
		ExpiresAt:      req.ExpiresAt,
		IssuerID:       req.IssuerID,
		TemplateParams: req.TemplateParams,
		Audience:       req.Audience,
		Audiences:      req.Audiences,
		AudienceMatch:  req.AudienceMatch,
		OIDCConfig:     req.OIDCConfig,
		TokenID:        req.TokenID,
		CreateToken:    req.CreateToken,
	})
	if errMsg != "" {
		writeWIErr(w, status, errMsg)
		return
	}
	method, err := c.App.Srv().Store().WorkloadIdentity().GetMethod(c.AppContext, cred.MethodID)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := workloadMethodCreateResponse{
		workloadMethodView: workloadMethodView{WorkloadAuthMethod: method},
		ClientID:           cred.ClientID,
		ClientSecret:       cred.ClientSecret,
		Token:              cred.Token,
		TokenID:            cred.TokenID,
	}
	if method.OIDCConfig != nil {
		resp.IssuerID = method.OIDCConfig.IssuerID
		resp.Subject = method.OIDCConfig.SubjectValue
		resp.Audience = method.OIDCConfig.Audience
	}
	writeWIJSON(w, http.StatusCreated, resp)
}

func updateWorkloadIdentityMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	method, err := ws.GetMethod(c.AppContext, mux.Vars(r)["method_id"])
	if err != nil || method.IdentityID != identity.ID {
		writeWIErr(w, http.StatusNotFound, "method not found")
		return
	}
	var req struct {
		Name       *string                         `json:"name"`
		Enabled    *bool                           `json:"enabled"`
		ExpiresAt  *int64                          `json:"expires_at"`
		OIDCConfig *model.WorkloadOIDCMethodConfig `json:"oidc_config"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		method.Name = strings.TrimSpace(*req.Name)
	}
	if req.Enabled != nil {
		method.Enabled = *req.Enabled
	}
	if req.ExpiresAt != nil {
		method.ExpiresAt = *req.ExpiresAt
	}
	if req.OIDCConfig != nil && method.Type == model.WorkloadAuthMethodOIDCFederation {
		if err := trust.ValidateOIDCConfig(req.OIDCConfig); err != nil {
			writeWIErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := trust.ValidateClaimConditions(req.OIDCConfig.ClaimConditions); err != nil {
			writeWIErr(w, http.StatusBadRequest, err.Error())
			return
		}
		if method.OIDCConfig != nil && len(req.OIDCConfig.PinnedIDs) == 0 && len(method.OIDCConfig.PinnedIDs) > 0 {
			req.OIDCConfig.PinnedIDs = method.OIDCConfig.PinnedIDs
		}
		method.OIDCConfig = req.OIDCConfig
	}
	if method.Type == model.WorkloadAuthMethodWebhookSecret && req.Enabled != nil && method.StaticConfig != nil && method.StaticConfig.Reference != "" {
		if hook, hErr := c.App.GetIncomingWebhook(method.StaticConfig.Reference); hErr == nil && hook != nil {
			if !wiCanManageWebhook(c, hook) {
				c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
				return
			}
			if *req.Enabled && !wiHasAdminPerm(c) {
				writeWIErr(w, http.StatusForbidden, "only administrators can disable webhook enforcement")
				return
			}
		}
	}
	method.UpdatedAt = model.GetMillis()
	if err := ws.UpdateMethod(c.AppContext, method); err != nil {
		writeWIStoreErr(w, err, "method not found")
		return
	}
	if req.Enabled != nil && method.Type == model.WorkloadAuthMethodWebhookSecret {
		wiSyncWebhookSecretEnforcement(c, method, !method.Enabled)
	}
	if method.Type == model.WorkloadAuthMethodStaticToken && (req.Enabled != nil || req.ExpiresAt != nil) {
		c.App.WorkloadIdentity().InvalidateBotSessions(c.AppContext, identity.ID)
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodUpdate, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
		"method_id":   method.ID,
	})
	writeWIJSON(w, http.StatusOK, workloadMethodView{WorkloadAuthMethod: method})
}

func rotateWorkloadIdentityMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	method, err := ws.GetMethod(c.AppContext, mux.Vars(r)["method_id"])
	if err != nil || method.IdentityID != identity.ID {
		writeWIErr(w, http.StatusNotFound, "method not found")
		return
	}
	if method.Type != model.WorkloadAuthMethodClientCredentials || method.ClientCredentialsConfig == nil {
		writeWIErr(w, http.StatusBadRequest, "only client_credentials methods support secret rotation")
		return
	}
	var req struct {
		OverlapHours *int `json:"overlap_hours"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, wiMaxAdminBodyBytes)).Decode(&req)
	overlapHours := 24
	if req.OverlapHours != nil {
		overlapHours = *req.OverlapHours
	}
	if overlapHours < 0 {
		overlapHours = 0
	}
	if overlapHours > 168 {
		overlapHours = 168
	}

	secret, prefix, hash, err := app.WorkloadIdentityGenerateClientSecret()
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, "failed to generate client secret")
		return
	}
	now := model.GetMillis()
	if overlapHours > 0 {
		method.ClientCredentialsConfig.PreviousSecretHash = method.ClientCredentialsConfig.SecretHash
		method.ClientCredentialsConfig.PreviousSecretExpiresAt = now + int64(overlapHours)*3600*1000
	} else {
		method.ClientCredentialsConfig.PreviousSecretHash = ""
		method.ClientCredentialsConfig.PreviousSecretExpiresAt = 0
	}
	method.ClientCredentialsConfig.SecretHash = hash
	method.ClientCredentialsConfig.SecretPrefix = prefix
	method.UpdatedAt = now
	if err := ws.UpdateMethod(c.AppContext, method); err != nil {
		writeWIStoreErr(w, err, "method not found")
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodUpdate, c.AppContext.Session().UserId, map[string]any{
		"action":        "rotate_client_secret",
		"identity_id":   identity.ID,
		"method_id":     method.ID,
		"overlap_hours": overlapHours,
	})
	writeWIJSON(w, http.StatusOK, workloadMethodCreateResponse{
		workloadMethodView: workloadMethodView{WorkloadAuthMethod: method},
		ClientID:           method.ClientCredentialsConfig.ClientID,
		ClientSecret:       secret,
	})
}

func setWorkloadIdentityBindingEnforcement(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		UseWorkloadIdentity bool `json:"use_workload_identity"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if !req.UseWorkloadIdentity && !wiHasAdminPerm(c) {
		writeWIErr(w, http.StatusForbidden, "only administrators can disable webhook enforcement")
		return
	}
	bindingID := mux.Vars(r)["binding_id"]
	if binding, bErr := c.App.Srv().Store().WorkloadIdentity().GetBinding(c.AppContext, bindingID); bErr == nil && binding.IdentityID == identity.ID && binding.Kind == model.TargetKindIncomingWebhook {
		if hook, hErr := c.App.GetIncomingWebhook(binding.TargetRef); hErr == nil && hook != nil && !wiCanManageWebhook(c, hook) {
			c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
			return
		}
	}
	updated, appErr := c.App.WorkloadIdentity().SetWebhookEnforcement(c.AppContext, identity.ID, bindingID, req.UseWorkloadIdentity)
	if appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityUpdate, c.AppContext.Session().UserId, map[string]any{
		"action":                "set_webhook_enforcement",
		"identity_id":           identity.ID,
		"binding_id":            updated.ID,
		"use_workload_identity": req.UseWorkloadIdentity,
	})
	writeWIJSON(w, http.StatusOK, updated)
}

func deleteWorkloadIdentityMethod(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	method, err := ws.GetMethod(c.AppContext, mux.Vars(r)["method_id"])
	if err != nil || method.IdentityID != identity.ID {
		writeWIErr(w, http.StatusNotFound, "method not found")
		return
	}
	if method.Type == model.WorkloadAuthMethodWebhookSecret && method.StaticConfig != nil && method.StaticConfig.Reference != "" {
		if hook, hErr := c.App.GetIncomingWebhook(method.StaticConfig.Reference); hErr == nil && hook != nil && !wiCanManageWebhook(c, hook) {
			c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
			return
		}
	}
	if err := ws.DeleteMethod(c.AppContext, method.ID); err != nil {
		writeWIStoreErr(w, err, "method not found")
		return
	}
	if method.Type == model.WorkloadAuthMethodWebhookSecret {
		wiSyncWebhookSecretEnforcement(c, method, true)
	}
	if method.Type == model.WorkloadAuthMethodStaticToken {
		c.App.WorkloadIdentity().InvalidateBotSessions(c.AppContext, identity.ID)
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadMethodDelete, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
		"method_id":   method.ID,
	})
	w.WriteHeader(http.StatusNoContent)
}

func wiCreateWebhookSecretMethod(c *Context, ws store.WorkloadIdentityStore, identityID, actor string, hook *model.IncomingWebhook, now int64) error {
	name := strings.TrimSpace(hook.DisplayName)
	if name == "" {
		name = "Incoming webhook"
	}
	return ws.CreateMethod(c.AppContext, &model.WorkloadAuthMethod{
		ID:         model.NewId(),
		IdentityID: identityID,
		Type:       model.WorkloadAuthMethodWebhookSecret,
		Name:       name + " legacy webhook URL",
		Enabled:    true,
		CreatedBy:  actor,
		CreatedAt:  now,
		UpdatedAt:  now,
		StaticConfig: &model.WorkloadStaticTokenConfig{
			SourceKind: "webhook",
			Reference:  hook.Id,
		},
	})
}

func wiSyncWebhookSecretEnforcement(c *Context, method *model.WorkloadAuthMethod, enforce bool) {
	if method == nil || method.StaticConfig == nil || method.StaticConfig.Reference == "" {
		return
	}
	hook, err := c.App.GetIncomingWebhook(method.StaticConfig.Reference)
	if err != nil || hook == nil || hook.UseWorkloadIdentity == enforce {
		return
	}
	_, _ = c.App.SetIncomingWebhookWorkloadIdentity(hook, enforce)
}

func listWorkloadIdentityBotTokens(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	if identity.BotUserID == "" {
		writeWIJSON(w, http.StatusOK, []workloadBotTokenView{})
		return
	}
	toks, err := c.App.Srv().Store().UserAccessToken().GetByUser(identity.BotUserID, 0, 500)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	methods, err := ws.ListMethodsByIdentity(c.AppContext, identity.ID)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	adopted := map[string]bool{}
	for _, m := range methods {
		if m.StaticConfig != nil {
			adopted[m.StaticConfig.TokenID] = true
		}
	}
	var ids []string
	var active []*model.UserAccessToken
	for _, t := range toks {
		if !t.IsActive || t.WorkloadIdentityId != "" {
			continue
		}
		active = append(active, t)
		ids = append(ids, t.Id)
	}
	used, err := ws.LastUsedByToken(c.AppContext, ids)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]workloadBotTokenView, 0, len(active))
	for _, t := range active {
		out = append(out, workloadBotTokenView{
			ID:          t.Id,
			Description: t.Description,
			CreateAt:    t.CreateAt,
			ExpiresAt:   t.ExpiresAt,
			LastUsedAt:  used[t.Id],
			Adopted:     adopted[t.Id],
		})
	}
	writeWIJSON(w, http.StatusOK, out)
}

func createWorkloadIdentityBinding(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		Kind          model.TargetKind                `json:"kind"`
		TargetRef     string                          `json:"target_ref"`
		DisplayName   string                          `json:"display_name"`
		Enabled       *bool                           `json:"enabled"`
		Constraints   model.WorkloadTargetConstraints `json:"constraints"`
		CreateWebhook *struct {
			ChannelID       string `json:"channel_id"`
			DisplayName     string `json:"display_name"`
			Description     string `json:"description"`
			Username        string `json:"username"`
			IconURL         string `json:"icon_url"`
			ChannelLocked   bool   `json:"channel_locked"`
			LegacySecretURL bool   `json:"legacy_secret_url"`
		} `json:"create_webhook"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if !req.Kind.Valid() {
		writeWIErr(w, http.StatusBadRequest, "unsupported target kind")
		return
	}

	actor := c.AppContext.Session().UserId
	targetRef := req.TargetRef
	displayName := req.DisplayName
	var createdHookID string
	if req.Kind == model.TargetKindIncomingWebhook {
		if req.CreateWebhook != nil {
			ch, appErr := c.App.GetChannel(c.AppContext, req.CreateWebhook.ChannelID)
			if appErr != nil {
				writeWIErr(w, http.StatusBadRequest, "channel not found")
				return
			}
			sess := *c.AppContext.Session()
			if !wiHasAdminPerm(c) && !c.App.SessionHasPermissionToTeam(sess, ch.TeamId, model.PermissionManageOwnIncomingWebhooks) {
				c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
				return
			}
			if ok, _ := c.App.SessionHasPermissionToReadChannelRBACOnly(c.AppContext, sess, ch); !ok {
				c.SetPermissionError(model.PermissionReadChannelContent)
				return
			}
			// Workload-identity webhooks are always channel-locked to their default channel plus any approved allowed_channel_ids.
			hook, hErr := c.App.WorkloadIdentity().InlineCreateWebhook(c.AppContext, actor, einterfaces.WorkloadIdentityWebhookOptions{
				ChannelID:       ch.Id,
				DisplayName:     req.CreateWebhook.DisplayName,
				Description:     req.CreateWebhook.Description,
				Username:        req.CreateWebhook.Username,
				IconURL:         req.CreateWebhook.IconURL,
				ChannelLocked:   true,
				LegacySecretURL: req.CreateWebhook.LegacySecretURL,
			})
			if hErr != nil {
				writeWIErr(w, hErr.StatusCode, hErr.Message)
				return
			}
			createdHookID = hook.Id
			targetRef = hook.Id
			if displayName == "" {
				displayName = hook.DisplayName
			}
		} else {
			hook, appErr := c.App.GetIncomingWebhook(targetRef)
			if appErr != nil {
				writeWIErr(w, http.StatusBadRequest, "incoming webhook not found")
				return
			}
			if !wiCanManageWebhook(c, hook) {
				c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
				return
			}
			if displayName == "" {
				displayName = hook.DisplayName
			}
		}
	}

	now := model.GetMillis()
	enabled := req.Enabled == nil || *req.Enabled
	b := &model.WorkloadTargetBinding{
		ID:          model.NewId(),
		IdentityID:  identity.ID,
		Kind:        req.Kind,
		TargetRef:   targetRef,
		DisplayName: displayName,
		Enabled:     enabled,
		Constraints: req.Constraints,
		CreatedBy:   actor,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := c.App.Srv().Store().WorkloadIdentity().CreateBinding(c.AppContext, b); err != nil {
		if createdHookID != "" {
			_ = c.App.DeleteIncomingWebhook(createdHookID)
		}
		if _, ok := errors.AsType[*store.ErrConflict](err); ok {
			writeWIErr(w, http.StatusConflict, "this webhook is already bound to an identity")
			return
		}
		writeWIErr(w, http.StatusInternalServerError, "failed to create target binding")
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadTargetCreate, actor, map[string]any{
		"identity_id": identity.ID,
		"binding_id":  b.ID,
	})
	writeWIJSON(w, http.StatusCreated, c.App.WorkloadIdentity().PopulateBindingView(b))
}

func deleteWorkloadIdentityBinding(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	binding, err := ws.GetBinding(c.AppContext, mux.Vars(r)["binding_id"])
	if err != nil || binding.IdentityID != identity.ID {
		writeWIErr(w, http.StatusNotFound, "binding not found")
		return
	}
	deleteHook := r.URL.Query().Get("delete_webhook") == "true"
	if binding.Kind == model.TargetKindIncomingWebhook && binding.TargetRef != "" {
		if hook, hErr := c.App.GetIncomingWebhook(binding.TargetRef); hErr == nil && hook != nil && hook.UseWorkloadIdentity {
			if !deleteHook {
				writeWIErr(w, http.StatusConflict, "cannot unlink an enforced webhook without deleting it; pass delete_webhook=true or disable enforcement first")
				return
			}
			if !wiCanManageWebhook(c, hook) {
				c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
				return
			}
			_ = c.App.DeleteIncomingWebhook(hook.Id)
		}
	}
	if err := ws.DeleteBinding(c.AppContext, binding.ID); err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); !ok {
			writeWIErr(w, http.StatusInternalServerError, "failed to delete target binding")
			return
		}
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadTargetDelete, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
		"binding_id":  binding.ID,
	})
	w.WriteHeader(http.StatusNoContent)
}

func rotateWorkloadIdentityBinding(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	binding, err := ws.GetBinding(c.AppContext, mux.Vars(r)["binding_id"])
	if err != nil || binding.IdentityID != identity.ID || binding.Kind != model.TargetKindIncomingWebhook {
		writeWIErr(w, http.StatusNotFound, "webhook binding not found")
		return
	}
	if oldHook, hErr := c.App.GetIncomingWebhook(binding.TargetRef); hErr == nil && !wiCanManageWebhook(c, oldHook) {
		c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
		return
	}
	updated, appErr := c.App.WorkloadIdentity().RotateWebhookBinding(c.AppContext, c.AppContext.Session().UserId, identity.ID, binding.ID)
	if appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadTargetRotate, c.AppContext.Session().UserId, map[string]any{
		"identity_id": identity.ID,
		"binding_id":  binding.ID,
	})
	writeWIJSON(w, http.StatusOK, c.App.WorkloadIdentity().PopulateBindingView(updated))
}

func getWorkloadIdentityPolicy(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)
	policies, err := c.App.Srv().Store().WorkloadIdentity().ListPolicies(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	target := model.TargetKind(r.URL.Query().Get("target_kind"))
	if !target.Valid() {
		target = c.App.WorkloadIdentity().PrimaryTargetKind(c.AppContext, identity)
	}
	pol, err := c.App.WorkloadIdentity().DecidingPolicy(c.AppContext, policies, identity, target)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if pol == nil {
		writeWIJSON(w, http.StatusOK, map[string]any{})
		return
	}
	writeWIJSON(w, http.StatusOK, pol)
}

func setWorkloadIdentityBotEnforcement(c *Context, w http.ResponseWriter, r *http.Request) {
	identity := loadManagedWorkloadIdentity(c, w, r)
	if identity == nil {
		return
	}
	var req struct {
		UseWorkloadIdentity bool `json:"use_workload_identity"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	if !req.UseWorkloadIdentity && !wiHasAdminPerm(c) {
		writeWIErr(w, http.StatusForbidden, "only administrators can disable bot enforcement")
		return
	}
	if _, appErr := c.App.WorkloadIdentity().SetBotEnforcement(c.AppContext, identity.ID, req.UseWorkloadIdentity); appErr != nil {
		writeWIErr(w, appErr.StatusCode, appErr.Message)
		return
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadIdentityUpdate, c.AppContext.Session().UserId, map[string]any{
		"action":                "set_bot_enforcement",
		"identity_id":           identity.ID,
		"use_workload_identity": req.UseWorkloadIdentity,
	})
	writeWorkloadIdentityView(c, w, identity, http.StatusOK)
}

func wiBotOwnedByPlugin(c *Context, b *model.Bot) bool {
	if b.OwnerId == "" {
		return false
	}
	_, appErr := c.App.GetUser(c.AppContext, b.OwnerId)
	return appErr != nil
}

func wiIsManagedBot(c *Context, botUserID string) (bool, error) {
	_, err := c.App.Srv().Store().WorkloadIdentity().GetIdentityByBotUserID(c.AppContext, botUserID)
	if err == nil {
		return true, nil
	}
	if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
		return false, nil
	}
	return false, err
}

func wiUnboundWebhooks(c *Context) ([]*model.IncomingWebhook, error) {
	hooks, appErr := c.App.GetIncomingWebhooksPage(0, 500)
	if appErr != nil {
		return nil, appErr
	}
	bindings, err := c.App.Srv().Store().WorkloadIdentity().ListBindingsByKind(c.AppContext, model.TargetKindIncomingWebhook)
	if err != nil {
		return nil, err
	}
	bound := make(map[string]bool, len(bindings))
	for _, b := range bindings {
		bound[b.TargetRef] = true
	}
	out := make([]*model.IncomingWebhook, 0, len(hooks))
	for _, h := range hooks {
		if h.DeleteAt != 0 || bound[h.Id] {
			continue
		}
		if !wiCanManageWebhook(c, h) {
			continue
		}
		out = append(out, h)
	}
	return out, nil
}

func listUnmanagedWorkloadObjects(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	bots, appErr := c.App.GetBots(c.AppContext, &model.BotGetOptions{PerPage: 200})
	if appErr != nil {
		writeWIErr(w, http.StatusInternalServerError, appErr.Message)
		return
	}
	sess := *c.AppContext.Session()
	unmanagedBots := make([]workloadUnmanagedBot, 0, len(bots))
	for _, b := range bots {
		if b.DeleteAt != 0 {
			continue
		}
		if !wiHasAdminPerm(c) && c.App.SessionHasPermissionToManageBot(c.AppContext, sess, b.UserId) != nil {
			continue
		}
		managed, err := wiIsManagedBot(c, b.UserId)
		if err != nil {
			writeWIErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		if managed {
			continue
		}
		systemBot := b.IsSystemOwned()
		pluginOwned := wiBotOwnedByPlugin(c, b)
		ub := workloadUnmanagedBot{
			UserID:      b.UserId,
			Username:    b.Username,
			DisplayName: b.DisplayName,
			Description: b.Description,
			Adoptable:   !systemBot && !pluginOwned,
		}
		if systemBot {
			ub.Reason = "Built-in system bot"
		} else if pluginOwned {
			ub.Reason = "Owned by a plugin"
		}
		unmanagedBots = append(unmanagedBots, ub)
	}

	hooks, err := wiUnboundWebhooks(c)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	webhooks := make([]workloadUnmanagedWebhook, 0, len(hooks))
	for _, h := range hooks {
		ref, rErr := c.App.WorkloadIdentity().WebhookHMACRef(h.Id)
		if rErr != nil {
			writeWIErr(w, http.StatusInternalServerError, "failed to compute webhook reference")
			return
		}
		webhooks = append(webhooks, workloadUnmanagedWebhook{
			Ref:         ref,
			DisplayName: h.DisplayName,
			ChannelID:   h.ChannelId,
			TeamID:      h.TeamId,
		})
	}
	minOwners := 1
	_ = c.App.WorkloadIdentity().EnsureDefaultPolicy(c.AppContext)
	if policies, pErr := c.App.Srv().Store().WorkloadIdentity().ListPolicies(c.AppContext); pErr == nil {
		for _, p := range policies {
			if p.BuiltIn && p.Mode == model.WorkloadPolicyModeEnforce && p.OwnerRules.MinOwners > minOwners {
				minOwners = p.OwnerRules.MinOwners
			}
		}
	}
	writeWIJSON(w, http.StatusOK, map[string]any{"bots": unmanagedBots, "webhooks": webhooks, "min_owners": minOwners})
}

func adoptUnmanagedWebhook(c *Context, w http.ResponseWriter, r *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageOwnIncomingWebhooks)
		return
	}
	var req struct {
		IdentityID string `json:"identity_id"`
	}
	if !decodeWIJSON(w, r, &req) {
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	identity, err := ws.GetIdentity(c.AppContext, req.IdentityID)
	if err != nil {
		writeWIErr(w, http.StatusBadRequest, "identity not found")
		return
	}
	if !wiCanManageIdentity(c, identity) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}

	hooks, err := wiUnboundWebhooks(c)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	ref := mux.Vars(r)["ref"]
	var matched *model.IncomingWebhook
	for _, h := range hooks {
		hRef, rErr := c.App.WorkloadIdentity().WebhookHMACRef(h.Id)
		if rErr != nil {
			writeWIErr(w, http.StatusInternalServerError, "failed to compute webhook reference")
			return
		}
		if hmac.Equal([]byte(hRef), []byte(ref)) {
			matched = h
			break
		}
	}
	if matched == nil {
		writeWIErr(w, http.StatusNotFound, "webhook not found or already managed")
		return
	}

	// Adopt intentionally does NOT set UseWorkloadIdentity so the legacy /hooks/{id} URL keeps working until rotation.
	now := model.GetMillis()
	b := &model.WorkloadTargetBinding{
		ID:          model.NewId(),
		IdentityID:  identity.ID,
		Kind:        model.TargetKindIncomingWebhook,
		TargetRef:   matched.Id,
		DisplayName: matched.DisplayName,
		Enabled:     true,
		CreatedBy:   c.AppContext.Session().UserId,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := ws.CreateBinding(c.AppContext, b); err != nil {
		if _, ok := errors.AsType[*store.ErrConflict](err); ok {
			writeWIErr(w, http.StatusConflict, "this webhook is already bound to an identity")
			return
		}
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !matched.UseWorkloadIdentity {
		_ = wiCreateWebhookSecretMethod(c, ws, identity.ID, c.AppContext.Session().UserId, matched, now)
	}
	c.App.WorkloadIdentity().Audit(c.AppContext, model.AuditEventWorkloadTargetCreate, c.AppContext.Session().UserId, map[string]any{
		"action":      "adopt_webhook",
		"identity_id": identity.ID,
		"binding_id":  b.ID,
	})
	writeWIJSON(w, http.StatusCreated, c.App.WorkloadIdentity().PopulateBindingView(b))
}

func listManagedWorkloadObjects(c *Context, w http.ResponseWriter, _ *http.Request) {
	if !wiHasAnyIntegrationsPerm(c) {
		c.SetPermissionError(model.PermissionManageWorkloadIdentities)
		return
	}
	ws := c.App.Srv().Store().WorkloadIdentity()
	identities, err := ws.ListIdentities(c.AppContext)
	if err != nil {
		writeWIErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	type managedBotInfo struct {
		IdentityID          string `json:"identity_id"`
		IdentityName        string `json:"identity_name"`
		UseWorkloadIdentity bool   `json:"use_workload_identity"`
	}
	bots := map[string]managedBotInfo{}
	for _, ident := range identities {
		if ident.BotUserID == "" || !wiCanManageIdentity(c, ident) {
			continue
		}
		var enforced bool
		if bot, bErr := c.App.Srv().Store().Bot().Get(ident.BotUserID, true); bErr == nil && bot != nil {
			enforced = bot.UseWorkloadIdentity
		}
		bots[ident.BotUserID] = managedBotInfo{
			IdentityID:          ident.ID,
			IdentityName:        ident.Name,
			UseWorkloadIdentity: enforced,
		}
	}
	writeWIJSON(w, http.StatusOK, map[string]any{"bots": bots})
}
