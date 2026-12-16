// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
	"github.com/mattermost/mattermost/server/v8/channels/utils"
)

const (
	// maxPluginHandoffTargetPathLength leaves headroom for the JSON envelope inside
	// Tokens.Extra (VARCHAR(2048)).
	maxPluginHandoffTargetPathLength = 1800
	maxPathUnescapeRounds            = 3
)

// PluginAuthHandoffTokenExtra is serialized into model.Token.Extra for
// TokenTypePluginAuthHandoff tokens.
type PluginAuthHandoffTokenExtra struct {
	UserID     string `json:"user_id"`
	TargetPath string `json:"target_path"`
}

func containsControlChar(s string) bool {
	for i := range len(s) {
		if s[i] <= 0x1f || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func containsForbiddenPathEscapes(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "%2f") ||
		strings.Contains(lower, "%5c") ||
		strings.Contains(lower, "%2e") ||
		strings.Contains(lower, "%00") ||
		strings.Contains(lower, "%0a") ||
		strings.Contains(lower, "%0d") ||
		strings.Contains(lower, "%09")
}

// ValidateAndNormalizePluginHandoffTargetPath verifies that targetPath is a
// safe relative path under <subpath>/plugins/ and returns its normalized form.
// It acts as an open-redirect boundary: schemes, hosts, leading //, backslashes,
// dot-dot traversal, control characters, and percent-encoded variants in the
// path are all rejected.
func ValidateAndNormalizePluginHandoffTargetPath(config *model.Config, targetPath string) (string, *model.AppError) {
	invalidErr := func(detail string) *model.AppError {
		return model.NewAppError("ValidateAndNormalizePluginHandoffTargetPath", "app.plugin_auth_handoff.invalid_target_path.app_error", nil, detail, http.StatusBadRequest)
	}

	if targetPath == "" {
		return "", invalidErr("empty target_path")
	}
	if strings.TrimSpace(targetPath) != targetPath {
		return "", invalidErr("leading or trailing whitespace")
	}
	if len(targetPath) > maxPluginHandoffTargetPathLength {
		return "", invalidErr("target_path exceeds maximum length")
	}
	if config != nil && config.ServiceSettings.MaximumURLLength != nil && *config.ServiceSettings.MaximumURLLength > 0 && len(targetPath) > *config.ServiceSettings.MaximumURLLength {
		return "", invalidErr("target_path exceeds configured MaximumURLLength")
	}
	if containsControlChar(targetPath) {
		return "", invalidErr("control character in target_path")
	}
	if strings.Contains(targetPath, "\\") {
		return "", invalidErr("backslash in target_path")
	}
	if !strings.HasPrefix(targetPath, "/") || strings.HasPrefix(targetPath, "//") {
		return "", invalidErr("target_path must start with a single slash")
	}

	parsed, err := url.Parse(targetPath)
	if err != nil {
		return "", invalidErr("malformed URL")
	}
	if parsed.Scheme != "" || parsed.Host != "" || parsed.Opaque != "" || parsed.User != nil {
		return "", invalidErr("absolute URL not allowed")
	}

	beforeFrag, rawFragment, hasFrag := strings.Cut(targetPath, "#")
	rawPath, rawQuery, hasQuery := strings.Cut(beforeFrag, "?")

	if !strings.HasPrefix(rawPath, "/") || strings.HasPrefix(rawPath, "//") {
		return "", invalidErr("invalid path prefix")
	}

	cur := rawPath
	for range maxPathUnescapeRounds {
		if containsForbiddenPathEscapes(cur) {
			return "", invalidErr("forbidden percent-encoded sequence in path")
		}
		if strings.Contains(cur, "\\") || strings.Contains(cur, "..") || containsControlChar(cur) {
			return "", invalidErr("forbidden path sequence")
		}
		if !strings.HasPrefix(cur, "/") || strings.HasPrefix(cur, "//") {
			return "", invalidErr("invalid path prefix")
		}
		if stageURL, parseErr := url.Parse(cur); parseErr != nil || stageURL.Scheme != "" || stageURL.Host != "" || stageURL.Opaque != "" || stageURL.User != nil {
			return "", invalidErr("path resolved to non-relative URL")
		}

		next, unescapeErr := url.PathUnescape(cur)
		if unescapeErr != nil {
			return "", invalidErr("malformed percent-encoding in path")
		}
		if next == cur {
			break
		}
		cur = next
	}

	// Re-check final decoded state after the last unescape step.
	if containsForbiddenPathEscapes(cur) || strings.Contains(cur, "\\") || strings.Contains(cur, "..") || containsControlChar(cur) {
		return "", invalidErr("forbidden decoded path sequence")
	}
	if !strings.HasPrefix(cur, "/") || strings.HasPrefix(cur, "//") {
		return "", invalidErr("invalid decoded path prefix")
	}

	cleaned := path.Clean(cur)
	if strings.HasSuffix(cur, "/") && !strings.HasSuffix(cleaned, "/") {
		cleaned += "/"
	}

	subpath, subpathErr := utils.GetSubpathFromConfig(config)
	if subpathErr != nil {
		return "", model.NewAppError("ValidateAndNormalizePluginHandoffTargetPath", "app.plugin_auth_handoff.subpath.app_error", nil, "", http.StatusInternalServerError).Wrap(subpathErr)
	}

	pluginPrefix := path.Join(subpath, "plugins") + "/"
	if !strings.HasPrefix(cleaned, pluginPrefix) || len(cleaned) <= len(pluginPrefix) {
		return "", invalidErr("target_path must be under <subpath>/plugins/")
	}

	pluginRest := strings.TrimPrefix(cleaned, pluginPrefix)
	pluginID, _, _ := strings.Cut(pluginRest, "/")
	if pluginID == "" || pluginID == "." || pluginID == ".." {
		return "", invalidErr("missing plugin identifier in target_path")
	}

	normalized := (&url.URL{Path: cleaned}).EscapedPath()
	if hasQuery && rawQuery != "" {
		normalized += "?" + rawQuery
	}
	if hasFrag && rawFragment != "" {
		normalized += "#" + rawFragment
	}

	finalURL, err := url.Parse(normalized)
	if err != nil || finalURL.Scheme != "" || finalURL.Host != "" || finalURL.Opaque != "" || finalURL.User != nil || strings.HasPrefix(normalized, "//") || !strings.HasPrefix(finalURL.Path, pluginPrefix) {
		return "", invalidErr("normalized target_path failed final validation")
	}

	return normalized, nil
}

// CheckPluginAuthHandoffUser verifies that user is active and permitted to sign in
// via plugin auth handoff.
//
// Policy on MFA and login methods:
//   - All interactive login methods (email/password, LDAP, SAML, OAuth/OIDC) are
//     allowed because any Desktop user may initiate plugin OAuth flows.
//   - Users with MFA active are allowed: minting requires an already-authenticated,
//     MFA-satisfied real user session (enforced by APISessionRequired's RequireMfa),
//     and consumption requires explicit confirmation on a CSRF-protected interstitial
//     within the 60s single-use token TTL.
//   - If MFA is enforced for the user's account type and the user has not yet
//     enrolled (MfaActive == false), handoff is blocked to match MFARequired.
func (a *App) CheckPluginAuthHandoffUser(rctx request.CTX, user *model.User) *model.AppError {
	if authErr := a.CheckUserAllAuthenticationCriteria(rctx, user, ""); authErr != nil {
		return model.AsAppError(authErr)
	}

	license := a.Channels().License()
	if license != nil &&
		*license.Features.MFA &&
		*a.Config().ServiceSettings.EnableMultifactorAuthentication &&
		*a.Config().ServiceSettings.EnforceMultifactorAuthentication {
		isEmailOrLDAP := user.AuthService == "" ||
			user.AuthService == model.UserAuthServiceEmail ||
			user.AuthService == model.UserAuthServiceLdap
		guestExempt := user.IsGuest() && !*a.Config().GuestAccountsSettings.EnforceMultifactorAuthentication
		if isEmailOrLDAP && !guestExempt && !user.MfaActive {
			return model.NewAppError("CheckPluginAuthHandoffUser", "api.context.mfa_required.app_error", nil, "", http.StatusForbidden)
		}
	}

	return nil
}

func (a *App) CreatePluginAuthHandoffToken(rctx request.CTX, user *model.User, targetPath string) (*model.Token, string, *model.AppError) {
	if appErr := a.CheckPluginAuthHandoffUser(rctx, user); appErr != nil {
		return nil, "", appErr
	}

	normalizedPath, appErr := ValidateAndNormalizePluginHandoffTargetPath(a.Config(), targetPath)
	if appErr != nil {
		return nil, "", appErr
	}

	extraBytes, err := json.Marshal(PluginAuthHandoffTokenExtra{
		UserID:     user.Id,
		TargetPath: normalizedPath,
	})
	if err != nil {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.create_token.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if len(extraBytes) > model.TokenExtraMaxLength {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_target_path.app_error", nil, "encoded token extra exceeds maximum size", http.StatusBadRequest)
	}

	token := model.NewToken(model.TokenTypePluginAuthHandoff, string(extraBytes))
	if err := a.Srv().Store().Token().Save(token); err != nil {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.create_token.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	return token, normalizedPath, nil
}

func (a *App) parseAndValidatePluginAuthHandoffToken(token *model.Token) (*PluginAuthHandoffTokenExtra, *model.AppError) {
	if token == nil || token.Type != model.TokenTypePluginAuthHandoff {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}
	if token.IsExpired() {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.expired_token.app_error", nil, "", http.StatusUnauthorized)
	}

	var extra PluginAuthHandoffTokenExtra
	if err := json.Unmarshal([]byte(token.Extra), &extra); err != nil {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}
	if !model.IsValidId(extra.UserID) {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	normalizedPath, appErr := ValidateAndNormalizePluginHandoffTargetPath(a.Config(), extra.TargetPath)
	if appErr != nil {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}
	extra.TargetPath = normalizedPath

	return &extra, nil
}

// GetPluginAuthHandoffToken validates a handoff token without consuming it.
// Used by GET /auth/plugin_handoff to render the confirmation interstitial.
func (a *App) GetPluginAuthHandoffToken(rctx request.CTX, tokenStr string) (*model.Token, *PluginAuthHandoffTokenExtra, *model.AppError) {
	if len(tokenStr) != model.TokenSize {
		return nil, nil, model.NewAppError("GetPluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	token, err := a.Srv().Store().Token().GetByToken(tokenStr)
	if err != nil {
		if _, ok := err.(*store.ErrNotFound); ok {
			return nil, nil, model.NewAppError("GetPluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
		}
		return nil, nil, model.NewAppError("GetPluginAuthHandoffToken", "app.plugin_auth_handoff.get_token.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}

	extra, appErr := a.parseAndValidatePluginAuthHandoffToken(token)
	if appErr != nil {
		if token.Type == model.TokenTypePluginAuthHandoff && token.IsExpired() {
			if delErr := a.Srv().Store().Token().Delete(token.Token); delErr != nil {
				rctx.Logger().Warn("Failed to delete expired plugin auth handoff token", mlog.Err(delErr))
			}
		}
		return nil, nil, appErr
	}

	return token, extra, nil
}

// ConsumePluginAuthHandoffToken atomically deletes and validates a single-use
// plugin auth handoff token.
func (a *App) ConsumePluginAuthHandoffToken(tokenStr string) (*model.Token, *PluginAuthHandoffTokenExtra, *model.AppError) {
	if len(tokenStr) != model.TokenSize {
		return nil, nil, model.NewAppError("ConsumePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}

	token, appErr := a.ConsumeTokenOnce(model.TokenTypePluginAuthHandoff, tokenStr)
	if appErr != nil {
		if appErr.StatusCode == http.StatusNotFound {
			return nil, nil, model.NewAppError("ConsumePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
		}
		return nil, nil, appErr
	}

	extra, appErr := a.parseAndValidatePluginAuthHandoffToken(token)
	if appErr != nil {
		return nil, nil, appErr
	}

	return token, extra, nil
}
