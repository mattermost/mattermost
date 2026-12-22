// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

const (
	SessionCookieToken                    = "MMAUTHTOKEN"
	SessionCookieUser                     = "MMUSERID"
	SessionCookieLoginMethod              = "MMLOGINMETHOD"
	SessionCookieCsrf                     = "MMCSRF"
	SessionCookieCloudUrl                 = "MMCLOUDURL"
	SessionCacheSize                      = 35000
	SessionPropPlatform                   = "platform"
	SessionPropOs                         = "os"
	SessionPropBrowser                    = "browser"
	SessionPropType                       = "type"
	SessionPropUserAccessTokenId          = "user_access_token_id"
	SessionPropIsBot                      = "is_bot"
	SessionPropIsBotValue                 = "true"
	SessionPropOAuthAppID                 = "oauth_app_id"
	SessionPropMattermostAppID            = "mattermost_app_id"
	SessionPropLastRemovedDeviceId        = "last_removed_device_id"
	SessionPropLastRemovedVoIPDeviceId    = "last_removed_voip_device_id"
	SessionPropDeviceNotificationDisabled = "device_notification_disabled"
	SessionPropMobileVersion              = "mobile_version"
	SessionTypeUserAccessToken            = "UserAccessToken"
	SessionTypeCloudKey                   = "CloudKey"
	SessionTypeRemoteclusterToken         = "RemoteClusterToken"
	SessionPropIsGuest                    = "is_guest"
	SessionActivityTimeout                = 1000 * 60 * 5  // 5 minutes
	SessionUserAccessTokenExpiryHours     = 100 * 365 * 24 // 100 years
)

const (
	// SessionPropLoginMethod records how an interactive sign-in started the session.
	// Sessions not created by an interactive sign-in (access tokens, OAuth apps,
	// plugins) don't carry it.
	SessionPropLoginMethod = "login_method"
	// SessionLoginMethodStandard marks a session started by any interactive sign-in
	// other than a passkey: password, LDAP, SAML, OAuth/OpenID, magic link, SSO hand-offs.
	SessionLoginMethodStandard = "standard"
	SessionLoginMethodPasskey  = "passkey"
	// SessionPropPasskeyId records which passkey started a passkey session, so
	// deleting that passkey can end the session.
	SessionPropPasskeyId = "passkey_id"
)

// SessionPropMfaSetUpOwed marks a session whose authentication policy requires
// MFA the account has not set up. The session is restricted until it is.
const SessionPropMfaSetUpOwed = "mfa_set_up_owed"

// SessionPropEmergencyAccess marks a session the Emergency access policy
// admitted. Its length is fixed and no session policy applies to it.
const SessionPropEmergencyAccess = "emergency_access"

// The sign-in facts an authentication policy's extra conditions read, kept on
// the session it decided so re-evaluating the session reads the same ones.
// Only the server sets them.
const (
	SessionPropSignInIPAddress = "sign_in_ip_address"
	SessionPropSignInClient    = "sign_in_client"
	SessionPropSignInBrowser   = "sign_in_browser"
)

//msgp:tuple StringMap
type StringMap map[string]string

type MobileSessionMetadata struct {
	Version              string
	Platform             string
	Count                float64
	NotificationDisabled string
}

// LoginOptions carries optional inputs to App.DoLogin. It's a struct rather
// than a positional argument list so future additions don't keep changing
// the DoLogin signature and rippling through every caller.
type LoginOptions struct {
	DeviceId     string
	VoIPDeviceId string
	IsMobile     bool
	IsOAuthUser  bool
	IsSaml       bool
	IsPasskey    bool
	PasskeyId    string
	// SignIn is how the person signed in, as the server verified it. It is
	// stamped on the session only while the MultiAuthPolicy flag is on.
	SignIn *SignInRecord `msg:"-"`
	// EmergencyAccess is a sign-in at the emergency access link, which the
	// Emergency access policy must decide.
	EmergencyAccess bool
}

// Session contains the user session details.
// This struct's serializer methods are auto-generated. If a new field is added/removed,
// please run make gen-serialized.
//
//msgp:tuple Session
type Session struct {
	Id             string        `json:"id"`
	Token          string        `json:"token"`
	CreateAt       int64         `json:"create_at"`
	ExpiresAt      int64         `json:"expires_at"`
	LastActivityAt int64         `json:"last_activity_at"`
	UserId         string        `json:"user_id"`
	DeviceId       string        `json:"device_id"`
	VoIPDeviceId   string        `json:"voip_device_id"`
	Roles          string        `json:"roles"`
	IsOAuth        bool          `json:"is_oauth"`
	ExpiredNotify  bool          `json:"expired_notify"`
	Props          StringMap     `json:"props"`
	TeamMembers    []*TeamMember `json:"team_members" db:"-"`
	Local          bool          `json:"local" db:"-"`

	// The sign-in record: how the session signed in. Empty for a session
	// created before Release 1A or while the MultiAuthPolicy flag is off.
	IdentityId     string `json:"identity_id,omitempty"`
	ProviderId     string `json:"provider_id,omitempty"`
	MfaMethod      string `json:"mfa_method,omitempty"`
	SignedInAt     int64  `json:"signed_in_at,omitempty"`
	CredentialType string `json:"credential_type,omitempty"`
	IdTokenCheck   string `json:"id_token_check,omitempty"`
	// The policies that admitted the session, and when it last confirmed
	// who it is.
	AuthPolicyId    string `json:"auth_policy_id,omitempty"`
	SessionPolicyId string `json:"session_policy_id,omitempty"`
	ConfirmedAt     int64  `json:"confirmed_at,omitempty"`
	// ProviderSessionId is the provider's own session reference, such as a
	// SAML SessionIndex, kept for signing out at the provider.
	ProviderSessionId string `json:"-"`
}

func (s *Session) Auditable() map[string]any {
	return map[string]any{
		"id":               s.Id,
		"create_at":        s.CreateAt,
		"expires_at":       s.ExpiresAt,
		"last_activity_at": s.LastActivityAt,
		"user_id":          s.UserId,
		"device_id":        s.DeviceId,
		"voip_device_id":   s.VoIPDeviceId,
		"roles":            s.Roles,
		"is_oauth":         s.IsOAuth,
		"expired_notify":   s.ExpiredNotify,
		"local":            s.Local,
	}
}

// IsUnrestricted returns true if the session is unrestricted, which should grant it
// with all permissions. This is used for local mode sessions. A scoped session
// is never unrestricted.
func (s *Session) IsUnrestricted() bool {
	return s.Local && !s.IsScoped()
}

func (s *Session) DeepCopy() *Session {
	copySession := *s

	if s.Props != nil {
		copySession.Props = CopyStringMap(s.Props)
	}

	if s.TeamMembers != nil {
		copySession.TeamMembers = make([]*TeamMember, len(s.TeamMembers))
		for index, tm := range s.TeamMembers {
			copySession.TeamMembers[index] = new(TeamMember)
			*copySession.TeamMembers[index] = *tm
		}
	}

	return &copySession
}

func (s *Session) IsValid() *AppError {
	if !IsValidId(s.Id) {
		return NewAppError("Session.IsValid", "model.session.is_valid.id.app_error", nil, "", http.StatusBadRequest)
	}

	if !IsValidId(s.UserId) {
		return NewAppError("Session.IsValid", "model.session.is_valid.user_id.app_error", nil, "", http.StatusBadRequest)
	}

	if s.CreateAt == 0 {
		return NewAppError("Session.IsValid", "model.session.is_valid.create_at.app_error", nil, "", http.StatusBadRequest)
	}

	if len(s.Roles) > UserRolesMaxLength {
		return NewAppError("Session.IsValid", "model.session.is_valid.roles_limit.app_error",
			map[string]any{"Limit": UserRolesMaxLength}, "session_id="+s.Id, http.StatusBadRequest)
	}

	if err := s.isValidSignInRecord(); err != nil {
		return err
	}

	return nil
}

const (
	sessionSignInValueMaxLength     = 32
	sessionProviderSessionMaxLength = 512
)

func (s *Session) isValidSignInRecord() *AppError {
	for _, id := range []string{s.IdentityId, s.AuthPolicyId, s.SessionPolicyId} {
		if id != "" && !IsValidId(id) {
			return NewAppError("Session.IsValid", "model.session.is_valid.sign_in_record.app_error", nil, "session_id="+s.Id, http.StatusBadRequest)
		}
	}
	for _, v := range []string{s.ProviderId, s.MfaMethod, s.CredentialType, s.IdTokenCheck} {
		if len(v) > sessionSignInValueMaxLength {
			return NewAppError("Session.IsValid", "model.session.is_valid.sign_in_record.app_error", nil, "session_id="+s.Id, http.StatusBadRequest)
		}
	}
	if len(s.ProviderSessionId) > sessionProviderSessionMaxLength || s.SignedInAt < 0 || s.ConfirmedAt < 0 {
		return NewAppError("Session.IsValid", "model.session.is_valid.sign_in_record.app_error", nil, "session_id="+s.Id, http.StatusBadRequest)
	}
	return nil
}

func (s *Session) PreSave() {
	if s.Id == "" {
		s.Id = NewId()
	}

	if s.Token == "" {
		s.Token = NewId()
	}

	s.CreateAt = GetMillis()
	s.LastActivityAt = s.CreateAt

	if s.Props == nil {
		s.Props = make(map[string]string)
	}
}

func (s *Session) Sanitize() {
	s.Token = ""
}

func (s *Session) IsExpired() bool {
	if s.ExpiresAt <= 0 {
		return false
	}

	if GetMillis() > s.ExpiresAt {
		return true
	}

	return false
}

func (s *Session) AddProp(key string, value string) {
	if s.Props == nil {
		s.Props = make(map[string]string)
	}

	s.Props[key] = value
}

func (s *Session) GetTeamByTeamId(teamId string) *TeamMember {
	for _, tm := range s.TeamMembers {
		if tm.TeamId == teamId {
			return tm
		}
	}

	return nil
}

func (s *Session) IsMobileApp() bool {
	return s.DeviceId != "" || s.IsMobile()
}

func (s *Session) IsMobile() bool {
	val, ok := s.Props[UserAuthServiceIsMobile]
	if !ok {
		return false
	}
	isMobile, err := strconv.ParseBool(val)
	if err != nil {
		mlog.Debug("Error parsing boolean property from Session", mlog.Err(err))
		return false
	}
	return isMobile
}

func (s *Session) IsSaml() bool {
	val, ok := s.Props[UserAuthServiceIsSaml]
	if !ok {
		return false
	}
	isSaml, err := strconv.ParseBool(val)
	if err != nil {
		mlog.Debug("Error parsing boolean property from Session", mlog.Err(err))
		return false
	}
	return isSaml
}

func (s *Session) IsOAuthUser() bool {
	val, ok := s.Props[UserAuthServiceIsOAuth]
	if !ok {
		return false
	}
	isOAuthUser, err := strconv.ParseBool(val)
	if err != nil {
		mlog.Debug("Error parsing boolean property from Session", mlog.Err(err))
		return false
	}
	return isOAuthUser
}

func (s *Session) IsBotUser() bool {
	val, ok := s.Props[SessionPropIsBot]
	if !ok {
		return false
	}
	if val == SessionPropIsBotValue {
		return true
	}
	return false
}

func (s *Session) IsUserAccessToken() bool {
	val, ok := s.Props[SessionPropType]
	if !ok {
		return false
	}
	if val == SessionTypeUserAccessToken {
		return true
	}
	return false
}

// Returns true when session is authenticated as a bot, by personal access token, or is an OAuth app.
// Does not indicate other forms of integrations e.g. webhooks, slash commands, etc.
func (s *Session) IsIntegration() bool {
	return s.IsBotUser() || s.IsUserAccessToken() || s.IsOAuth
}

func (s *Session) IsSSOLogin() bool {
	return s.IsOAuthUser() || s.IsSaml()
}

func (s *Session) IsGuest() bool {
	val, ok := s.Props[SessionPropIsGuest]
	if !ok {
		return false
	}
	return val == "true"
}

func (s *Session) GetUserRoles() []string {
	return strings.Fields(s.Roles)
}

func (s *Session) GenerateCSRF() string {
	token := NewId()
	s.AddProp("csrf", token)
	return token
}

func (s *Session) GetCSRF() string {
	if s.Props == nil {
		return ""
	}

	return s.Props["csrf"]
}

func (s *Session) CreateAt_() float64 {
	return float64(s.CreateAt)
}

func (s *Session) ExpiresAt_() float64 {
	return float64(s.ExpiresAt)
}

func (s *Session) LastActivityAt_() float64 {
	return float64(s.LastActivityAt)
}

// standardDevicePlatforms is the allowlist for DeviceId.
var standardDevicePlatforms = []string{
	PushNotifyAppleReactNative,
	PushNotifyAppleReactNative + "beta",
	PushNotifyAndroidReactNative,
	PushNotifyAppleOxide,
	PushNotifyAndroidOxide,
}

// voIPDevicePlatforms is the allowlist for VoIPDeviceId. Android has no VoIP token: its calls ring from the standard push.
var voIPDevicePlatforms = []string{
	PushNotifyAppleReactNative,
	PushNotifyAppleReactNative + "beta",
	PushNotifyAppleOxide,
}

// IsValidDeviceId checks that deviceId has the "<platform>[-v<N>]:<token>"
// shape and <platform> is in the allowlist. The "-v<N>" suffix is only
// stripped when it's terminal and N is a non-negative integer.
func IsValidDeviceId(deviceId string, allowed []string) bool {
	platform, token, ok := strings.Cut(deviceId, ":")
	if !ok || token == "" {
		return false
	}
	if idx := strings.LastIndex(platform, "-v"); idx != -1 {
		if v, err := strconv.Atoi(platform[idx+2:]); err == nil && v >= 0 {
			platform = platform[:idx]
		}
	}
	return slices.Contains(allowed, platform)
}

func IsValidStandardDeviceId(deviceId string) bool {
	return IsValidDeviceId(deviceId, standardDevicePlatforms)
}

func IsValidVoIPDeviceId(deviceId string) bool {
	return IsValidDeviceId(deviceId, voIPDevicePlatforms)
}

// RedactDeviceId returns "<platform>:<first-16>…" for safe inclusion in logs.
// Returns "" for empty input and the original prefix for malformed input.
func RedactDeviceId(deviceId string) string {
	if deviceId == "" {
		return ""
	}
	platform, token, ok := strings.Cut(deviceId, ":")
	if !ok || token == "" {
		return platform
	}
	if len(token) <= 16 {
		return platform + ":" + token
	}
	return platform + ":" + token[:16] + "…"
}
