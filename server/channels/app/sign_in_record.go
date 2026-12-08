// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	saml2 "github.com/mattermost/gosaml2"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

const (
	providerMfaMappingKeyPrefix = "AuthProviderMfaMapping:"

	// HandoffSignInRecordKey holds the sign-in record in the server-written
	// extra data of a mobile code exchange token.
	HandoffSignInRecordKey = "sign_in_record"
)

// MultiAuthPolicyEnabled reports whether this server runs Release 1A. The
// value is fixed at start.
func (a *App) MultiAuthPolicyEnabled() bool {
	return a.Srv().Platform().MultiAuthPolicyEnabled()
}

// PasswordSignInRecord is the record of a username-and-password or AD/LDAP
// sign-in that authenticateUser accepted, which checked the authenticator
// app code whenever the account has one and MFA is on.
func (a *App) PasswordSignInRecord(user *model.User) *model.SignInRecord {
	provider := model.SignInProviderEmail
	if user.AuthService == model.UserAuthServiceLdap {
		provider = model.SignInProviderLdap
	}
	mfa := model.SignInMfaNone
	if user.MfaActive && *a.Config().ServiceSettings.EnableMultifactorAuthentication {
		mfa = model.SignInMfaTOTP
	}
	return &model.SignInRecord{ProviderId: provider, CredentialType: model.SignInCredentialPassword, MfaMethod: mfa}
}

func MagicLinkSignInRecord() *model.SignInRecord {
	return &model.SignInRecord{ProviderId: model.SignInProviderMagicLink, CredentialType: model.SignInCredentialMagicLink, MfaMethod: model.SignInMfaNone}
}

func CloudSignInRecord() *model.SignInRecord {
	return &model.SignInRecord{ProviderId: model.SignInProviderCloud, CredentialType: model.SignInCredentialCloudToken, MfaMethod: model.SignInMfaNone}
}

func IntuneSignInRecord() *model.SignInRecord {
	return &model.SignInRecord{ProviderId: model.SignInProviderIntune, CredentialType: model.SignInCredentialIntune, MfaMethod: model.SignInMfaNone}
}

// OAuthSignInRecord is the record of a GitLab, Google, Office 365 or OpenID
// Connect sign-in. It reports no MFA until the ID token check can vouch for
// the provider's acr and amr claims.
func OAuthSignInRecord(service string) *model.SignInRecord {
	return &model.SignInRecord{ProviderId: service, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}
}

// SamlSignInRecord is the record of a SAML sign-in. MFA counts only when an
// authentication context the provider reported is in the admin's mapping.
// It is nil with the flag off, which spares the mapping read.
func (a *App) SamlSignInRecord(rctx request.CTX, assertion *saml2.AssertionInfo) *model.SignInRecord {
	if !a.MultiAuthPolicyEnabled() {
		return nil
	}
	rec := &model.SignInRecord{ProviderId: model.SignInProviderSaml, CredentialType: model.SignInCredentialSSO, MfaMethod: model.SignInMfaNone}
	if assertion == nil {
		return rec
	}
	rec.ProviderSessionId = assertion.SessionIndex

	var contexts []string
	for _, as := range assertion.Assertions {
		if s := as.AuthnStatement; s != nil && s.AuthnContext != nil && s.AuthnContext.AuthnContextClassRef != nil {
			contexts = append(contexts, s.AuthnContext.AuthnContextClassRef.Value)
		}
	}
	if len(contexts) == 0 {
		return rec
	}

	mapping, err := a.GetProviderMfaMapping(model.SignInProviderSaml)
	if err != nil {
		// Reporting no MFA can only refuse more, never admit more.
		rctx.Logger().Error("Could not read the SAML MFA mapping; the sign-in reports no MFA", mlog.Err(err))
		return rec
	}
	if slices.ContainsFunc(contexts, func(c string) bool { return slices.Contains(mapping.AuthnContext, c) }) {
		rec.MfaMethod = model.SignInMfaProvider
	}
	return rec
}

// GetProviderMfaMapping returns which values a built-in provider reports when
// the person did MFA there. Nothing mapped means no MFA is ever reported.
func (a *App) GetProviderMfaMapping(providerID string) (*model.ProviderMfaMapping, error) {
	sys, err := a.Srv().Store().System().GetByName(providerMfaMappingKeyPrefix + providerID)
	if err != nil {
		if _, ok := errors.AsType[*store.ErrNotFound](err); ok {
			return &model.ProviderMfaMapping{}, nil
		}
		return nil, err
	}
	var mapping model.ProviderMfaMapping
	if err := json.Unmarshal([]byte(sys.Value), &mapping); err != nil {
		return nil, err
	}
	return &mapping, nil
}

func (a *App) SaveProviderMfaMapping(providerID string, mapping *model.ProviderMfaMapping) error {
	if !model.IsSsoProviderId(providerID) {
		return model.NewAppError("SaveProviderMfaMapping", "app.sign_in.mfa_mapping.provider.app_error", nil, "provider_id="+providerID, http.StatusBadRequest)
	}
	b, err := json.Marshal(mapping)
	if err != nil {
		return model.NewAppError("SaveProviderMfaMapping", "app.sign_in.mfa_mapping.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	if err := a.Srv().Store().System().SaveOrUpdate(&model.System{Name: providerMfaMappingKeyPrefix + providerID, Value: string(b)}); err != nil {
		return model.NewAppError("SaveProviderMfaMapping", "app.sign_in.mfa_mapping.save.app_error", nil, "", http.StatusInternalServerError).Wrap(err)
	}
	return nil
}

// stampSignInRecord writes the record on a session about to be created. With
// the flag off it leaves the session as it always was.
func (a *App) stampSignInRecord(rctx request.CTX, session *model.Session, rec *model.SignInRecord) {
	session.ClearSignInRecord()
	if !a.MultiAuthPolicyEnabled() {
		return
	}
	if rec == nil {
		rctx.Logger().Warn("A session was created without a sign-in record; it is checked as before Release 1A", mlog.String("user_id", session.UserId))
		return
	}
	r := *rec
	if r.SignedInAt == 0 {
		r.SignedInAt = model.GetMillis()
	}
	session.SetSignInRecord(r)
}

// handoffSignInRecord is the record to keep with a token that becomes a
// session later, timed now. It is nil with the flag off, so a token issued
// then carries nothing.
func (a *App) handoffSignInRecord(signIn *model.SignInRecord) *model.SignInRecord {
	if signIn == nil || !a.MultiAuthPolicyEnabled() {
		return nil
	}
	r := *signIn
	if r.SignedInAt == 0 {
		r.SignedInAt = model.GetMillis()
	}
	return &r
}

// EncodeHandoffSignInRecord is the value to keep under HandoffSignInRecordKey,
// or empty when there is none to keep.
func (a *App) EncodeHandoffSignInRecord(signIn *model.SignInRecord) string {
	rec := a.handoffSignInRecord(signIn)
	if rec == nil {
		return ""
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return ""
	}
	return string(b)
}

// DecodeHandoffSignInRecord reads a value EncodeHandoffSignInRecord wrote. A
// value that does not read leaves the session without a record, which is
// checked as before Release 1A.
func DecodeHandoffSignInRecord(rctx request.CTX, value string) *model.SignInRecord {
	if value == "" {
		return nil
	}
	var rec model.SignInRecord
	if err := json.Unmarshal([]byte(value), &rec); err != nil || rec.ProviderId == "" {
		rctx.Logger().Warn("Could not read the sign-in record of a mobile code exchange", mlog.Err(err))
		return nil
	}
	return &rec
}
