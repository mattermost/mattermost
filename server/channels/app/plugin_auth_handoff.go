// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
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
	Code       string `json:"code"`
}

// newPluginAuthHandoffCode returns the short numeric code the user copies from
// Desktop into the browser confirmation page.
func newPluginAuthHandoffCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// PluginAuthHandoffTokenCode returns the confirmation code stored with a handoff token.
func PluginAuthHandoffTokenCode(token *model.Token) string {
	if token == nil {
		return ""
	}
	var extra PluginAuthHandoffTokenExtra
	if err := json.Unmarshal([]byte(token.Extra), &extra); err != nil {
		return ""
	}
	return extra.Code
}

func containsControlChar(s string) bool {
	for i := range len(s) {
		if s[i] <= 0x1f || s[i] == 0x7f {
			return true
		}
	}
	return false
}

func hasSingleLeadingSlash(s string) bool {
	return len(s) > 1 && s[0] == '/' && s[1] != '/' && s[1] != '\\'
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

// PluginHandoffAuditTargetPath strips any query string and fragment from a
// target path so sensitive query parameters are never written to audit records.
func PluginHandoffAuditTargetPath(targetPath string) string {
	beforeFrag, _, _ := strings.Cut(targetPath, "#")
	pathOnly, _, _ := strings.Cut(beforeFrag, "?")
	return pathOnly
}

func exceedsPluginHandoffTargetLength(config *model.Config, s string) bool {
	if len(s) > maxPluginHandoffTargetPathLength {
		return true
	}
	if config != nil && config.ServiceSettings.MaximumURLLength != nil && *config.ServiceSettings.MaximumURLLength > 0 && len(s) > *config.ServiceSettings.MaximumURLLength {
		return true
	}
	return false
}

// ValidateAndNormalizePluginHandoffTargetPath verifies that targetPath is a
// safe relative path under <subpath>/plugins/ and returns its normalized form.
// It acts as an open-redirect boundary: schemes, hosts, leading //, backslashes,
// dot-dot traversal, control characters, and percent-encoded variants in the
// path are all rejected.
func ValidateAndNormalizePluginHandoffTargetPath(config *model.Config, targetPath string) (string, error) {
	invalidErr := func(detail string) error {
		return model.NewAppError("ValidateAndNormalizePluginHandoffTargetPath", "app.plugin_auth_handoff.invalid_target_path.app_error", nil, detail, http.StatusBadRequest)
	}

	if targetPath == "" {
		return "", invalidErr("empty target_path")
	}
	if strings.TrimSpace(targetPath) != targetPath {
		return "", invalidErr("leading or trailing whitespace")
	}
	if exceedsPluginHandoffTargetLength(config, targetPath) {
		return "", invalidErr("target_path exceeds maximum length")
	}
	if containsControlChar(targetPath) {
		return "", invalidErr("control character in target_path")
	}
	if strings.Contains(targetPath, "\\") {
		return "", invalidErr("backslash in target_path")
	}
	if !hasSingleLeadingSlash(targetPath) {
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

	if !hasSingleLeadingSlash(rawPath) {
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
		if !hasSingleLeadingSlash(cur) {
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
	if !hasSingleLeadingSlash(cur) {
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

	if exceedsPluginHandoffTargetLength(config, normalized) {
		return "", invalidErr("normalized target_path exceeds maximum length")
	}

	finalURL, err := url.Parse(normalized)
	if err != nil || finalURL.Scheme != "" || finalURL.Host != "" || finalURL.Opaque != "" || finalURL.User != nil || !hasSingleLeadingSlash(normalized) || !strings.HasPrefix(finalURL.Path, pluginPrefix) {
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
func (a *App) CheckPluginAuthHandoffUser(rctx request.CTX, user *model.User) error {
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

func (a *App) CreatePluginAuthHandoffToken(rctx request.CTX, user *model.User, targetPath string) (*model.Token, string, error) {
	if err := a.CheckPluginAuthHandoffUser(rctx, user); err != nil {
		return nil, "", err
	}

	normalizedPath, err := ValidateAndNormalizePluginHandoffTargetPath(a.Config(), targetPath)
	if err != nil {
		return nil, "", err
	}

	code, codeErr := newPluginAuthHandoffCode()
	if codeErr != nil {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.create_token.app_error", nil, "", http.StatusInternalServerError).Wrap(codeErr)
	}

	extraBytes, marshalErr := json.Marshal(PluginAuthHandoffTokenExtra{
		UserID:     user.Id,
		TargetPath: normalizedPath,
		Code:       code,
	})
	if marshalErr != nil {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.create_token.app_error", nil, "", http.StatusInternalServerError).Wrap(marshalErr)
	}
	if len(extraBytes) > model.TokenExtraMaxLength {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_target_path.app_error", nil, "encoded token extra exceeds maximum size", http.StatusBadRequest)
	}

	token := model.NewToken(model.TokenTypePluginAuthHandoff, string(extraBytes))
	if saveErr := a.Srv().Store().Token().Save(token); saveErr != nil {
		return nil, "", model.NewAppError("CreatePluginAuthHandoffToken", "app.plugin_auth_handoff.create_token.app_error", nil, "", http.StatusInternalServerError).Wrap(saveErr)
	}

	return token, normalizedPath, nil
}

func (a *App) parseAndValidatePluginAuthHandoffToken(token *model.Token) (*PluginAuthHandoffTokenExtra, error) {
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

	normalizedPath, err := ValidateAndNormalizePluginHandoffTargetPath(a.Config(), extra.TargetPath)
	if err != nil {
		return nil, model.NewAppError("parseAndValidatePluginAuthHandoffToken", "app.plugin_auth_handoff.invalid_token.app_error", nil, "", http.StatusUnauthorized)
	}
	extra.TargetPath = normalizedPath

	return &extra, nil
}

// GetPluginAuthHandoffToken validates a handoff token without consuming it.
// Used by GET /auth/plugin_handoff to render the confirmation interstitial.
func (a *App) GetPluginAuthHandoffToken(rctx request.CTX, tokenStr string) (*model.Token, *PluginAuthHandoffTokenExtra, error) {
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

	extra, validateErr := a.parseAndValidatePluginAuthHandoffToken(token)
	if validateErr != nil {
		if token.Type == model.TokenTypePluginAuthHandoff && token.IsExpired() {
			if delErr := a.Srv().Store().Token().Delete(token.Token); delErr != nil {
				rctx.Logger().Warn("Failed to delete expired plugin auth handoff token", mlog.Err(delErr))
			}
		}
		return nil, nil, validateErr
	}

	return token, extra, nil
}

// ConsumePluginAuthHandoffToken atomically deletes and validates a single-use
// plugin auth handoff token.
func (a *App) ConsumePluginAuthHandoffToken(tokenStr string) (*model.Token, *PluginAuthHandoffTokenExtra, error) {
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

	extra, validateErr := a.parseAndValidatePluginAuthHandoffToken(token)
	if validateErr != nil {
		return nil, nil, validateErr
	}

	return token, extra, nil
}
