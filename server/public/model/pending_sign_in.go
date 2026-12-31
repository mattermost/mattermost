// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"time"
)

const (
	// PendingSignInCookie holds the raw token of a pending sign-in in the
	// browser that started it. Only its digest is stored.
	PendingSignInCookie = "MMPENDINGSIGNIN"

	// PendingSignInPagePath is the web app page that asks for the second step.
	PendingSignInPagePath = "/login/second_step"

	PendingSignInLifetime    = 5 * time.Minute
	PendingSignInMaxAttempts = 5

	PendingSignInTokenBytes = 32
)

const (
	// PendingSignInPurposeSecondStep owes an authenticator app code.
	PendingSignInPurposeSecondStep = "second_step"
	// PendingSignInPurposeSetup owes the set-up of an authenticator app,
	// since the account has no method that counts.
	PendingSignInPurposeSetup = "setup"
)

// Where a completed pending sign-in goes, as the first step would have gone.
const (
	PendingSignInFlowWeb         = "web"
	PendingSignInFlowDesktop     = "desktop"
	PendingSignInFlowMobile      = "mobile"
	PendingSignInFlowMobileCode  = "mobile_code"
	pendingSignInResumeMaxLength = 8192
)

// PendingSignIn is a sign-in that passed its first step and still owes a
// second step or a set-up. It is never a session, so nothing signs in with it
// until it is consumed.
type PendingSignIn struct {
	// Id is the digest of the raw token in the browser's cookie.
	Id           string       `json:"id"`
	UserId       string       `json:"user_id"`
	SignInRecord SignInRecord `json:"sign_in_record"`
	// Binding is the digest of the desktop app's client token when the
	// desktop app started the sign-in, and empty otherwise.
	Binding   string              `json:"-"`
	Purpose   string              `json:"purpose"`
	Resume    PendingSignInResume `json:"resume"`
	CreateAt  int64               `json:"create_at"`
	ExpiresAt int64               `json:"expires_at"`
	Attempts  int                 `json:"attempts"`
}

// PendingSignInResume is what the first step would have done had nothing been
// owed. The desktop client token is not kept: completing supplies it again.
type PendingSignInResume struct {
	Flow        string `json:"flow"`
	RedirectURL string `json:"redirect_url,omitempty"`
	// DesktopRedirectTo is the redirect_to the desktop app asked for, passed
	// on to /login/desktop unchanged.
	DesktopRedirectTo   string `json:"desktop_redirect_to,omitempty"`
	IsDesktopDev        bool   `json:"is_desktop_dev,omitempty"`
	IsMobile            bool   `json:"is_mobile,omitempty"`
	IsSaml              bool   `json:"is_saml,omitempty"`
	IsOAuthUser         bool   `json:"is_oauth_user,omitempty"`
	State               string `json:"state,omitempty"`
	CodeChallenge       string `json:"code_challenge,omitempty"`
	CodeChallengeMethod string `json:"code_challenge_method,omitempty"`
}

// PendingSignInStatus is what the second-step page may know about a pending
// sign-in.
type PendingSignInStatus struct {
	Purpose   string `json:"purpose"`
	Desktop   bool   `json:"desktop"`
	ExpiresAt int64  `json:"expires_at"`
}

// PendingSignInCompletion is the second step the browser sends.
type PendingSignInCompletion struct {
	Code        string `json:"code"`
	ClientToken string `json:"client_token,omitempty"`
}

// PendingSignInResult says where the browser goes once the sign-in is complete.
type PendingSignInResult struct {
	RedirectURL string `json:"redirect_url"`
	UserId      string `json:"-"`
}

// PendingSignInDigest is the stored form of a pending sign-in token or of a
// desktop client token. Empty stays empty.
func PendingSignInDigest(value string) string {
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func IsPendingSignInPurpose(purpose string) bool {
	return purpose == PendingSignInPurposeSecondStep || purpose == PendingSignInPurposeSetup
}

func (p *PendingSignIn) IsValid() *AppError {
	if len(p.Id) != sha256.Size*2 {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.id.app_error", nil, "", http.StatusBadRequest)
	}
	if !IsValidId(p.UserId) {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.user_id.app_error", nil, "", http.StatusBadRequest)
	}
	if p.Binding != "" && len(p.Binding) != sha256.Size*2 {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.binding.app_error", nil, "", http.StatusBadRequest)
	}
	if !IsPendingSignInPurpose(p.Purpose) {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.purpose.app_error", nil, "purpose="+p.Purpose, http.StatusBadRequest)
	}
	if p.SignInRecord.ProviderId == "" {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.sign_in_record.app_error", nil, "", http.StatusBadRequest)
	}
	switch p.Resume.Flow {
	case PendingSignInFlowWeb, PendingSignInFlowDesktop, PendingSignInFlowMobile, PendingSignInFlowMobileCode:
	default:
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.flow.app_error", nil, "flow="+p.Resume.Flow, http.StatusBadRequest)
	}
	if (p.Resume.Flow == PendingSignInFlowDesktop) != (p.Binding != "") {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.binding.app_error", nil, "", http.StatusBadRequest)
	}
	if len(p.Resume.RedirectURL)+len(p.Resume.DesktopRedirectTo)+len(p.Resume.State)+len(p.Resume.CodeChallenge) > pendingSignInResumeMaxLength {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.resume.app_error", nil, "", http.StatusBadRequest)
	}
	if p.CreateAt == 0 || p.ExpiresAt <= p.CreateAt {
		return NewAppError("PendingSignIn.IsValid", "model.pending_sign_in.is_valid.expires_at.app_error", nil, "", http.StatusBadRequest)
	}
	return nil
}

func (p *PendingSignIn) Status() *PendingSignInStatus {
	return &PendingSignInStatus{
		Purpose:   p.Purpose,
		Desktop:   p.Resume.Flow == PendingSignInFlowDesktop,
		ExpiresAt: p.ExpiresAt,
	}
}
