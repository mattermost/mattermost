// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"
)

const (
	SignInEventTypeSignIn = "sign_in"
	// SignInEventTypeSessionEvicted is a session ended to make room for a new
	// sign-in when a concurrent session limit is reached.
	SignInEventTypeSessionEvicted = "session_evicted"
	// The life of an emergency setup link. UserId is the account it is for.
	SignInEventTypeEmergencySetupIssued    = "emergency_setup_issued"
	SignInEventTypeEmergencySetupRedeemed  = "emergency_setup_redeemed"
	SignInEventTypeEmergencySetupCompleted = "emergency_setup_completed"

	SignInResultSuccess = "success"
	SignInResultRefused = "refused"
	// SignInResultError is a report-only policy that could not be evaluated.
	SignInResultError = "error"

	SignInClientWeb     = "web"
	SignInClientDesktop = "desktop"
	SignInClientMobile  = "mobile"

	// SignInEventUnknownAccount is the user of a refusal whose sign-in name
	// matches no account; the log shows "unknown account". The name itself
	// is never stored, because people type passwords into that field.
	SignInEventUnknownAccount = ""

	// SignInEventRetentionDays is how long rows are kept by default.
	SignInEventRetentionDays = 90

	SignInEventsPerPageMax = 200

	signInEventEventTypeMaxLength = 32
	signInEventReasonMaxLength    = 64
	signInEventShortMaxLength     = 32
	signInEventUserAgentMaxLength = 256
	signInEventIpAddressMaxLength = 64
)

// SignInEvent is a row of the Sign-in Log: a sign-in, a refusal, or, for
// repeated refusals from one address for one reason, Count of them from
// CreateAt to LastAt.
type SignInEvent struct {
	Id             string                  `json:"id"`
	CreateAt       int64                   `json:"create_at"`
	LastAt         int64                   `json:"last_at"`
	Count          int                     `json:"count"`
	EventType      string                  `json:"event_type"`
	Result         string                  `json:"result"`
	Reason         string                  `json:"reason,omitempty"`
	UserId         string                  `json:"user_id"`
	SessionId      string                  `json:"session_id,omitempty"`
	ProviderId     string                  `json:"provider_id,omitempty"`
	MfaMethod      string                  `json:"mfa_method,omitempty"`
	CredentialType string                  `json:"credential_type,omitempty"`
	IdTokenCheck   string                  `json:"id_token_check,omitempty"`
	ClientType     string                  `json:"client_type,omitempty"`
	UserAgent      string                  `json:"user_agent,omitempty"`
	IpAddress      string                  `json:"ip_address,omitempty"`
	PolicyId       string                  `json:"policy_id,omitempty"`
	ReportOnly     []SignInReportOnlyEntry `json:"report_only,omitempty"`
}

// SignInReportOnlyEntry is what a report-only policy would have done.
type SignInReportOnlyEntry struct {
	PolicyId string `json:"policy_id"`
	Result   string `json:"result"`
	Reason   string `json:"reason,omitempty"`
}

// SignInEventFilter selects Sign-in Log rows, newest first. Since and Until
// bound CreateAt in milliseconds; zero leaves a bound open.
type SignInEventFilter struct {
	UserId       string
	EventType    string
	Result       string
	PolicyId     string
	ProviderId   string
	IdTokenCheck string
	Since        int64
	Until        int64
	Page         int
	PerPage      int
}

func (e *SignInEvent) PreSave() {
	if e.Id == "" {
		e.Id = NewId()
	}
	if e.CreateAt == 0 {
		e.CreateAt = GetMillis()
	}
	if e.LastAt < e.CreateAt {
		e.LastAt = e.CreateAt
	}
	if e.Count < 1 {
		e.Count = 1
	}
	e.UserAgent = truncateRunes(e.UserAgent, signInEventUserAgentMaxLength)
	e.IpAddress = truncateRunes(e.IpAddress, signInEventIpAddressMaxLength)
	e.Reason = truncateRunes(e.Reason, signInEventReasonMaxLength)
}

func (e *SignInEvent) IsValid() *AppError {
	if !IsValidId(e.Id) {
		return NewAppError("SignInEvent.IsValid", "model.sign_in_event.is_valid.id.app_error", nil, "", http.StatusBadRequest)
	}
	if e.UserId != SignInEventUnknownAccount && !IsValidId(e.UserId) {
		return NewAppError("SignInEvent.IsValid", "model.sign_in_event.is_valid.user_id.app_error", nil, "id="+e.Id, http.StatusBadRequest)
	}
	if e.EventType == "" || e.Result == "" || utf8.RuneCountInString(e.EventType) > signInEventEventTypeMaxLength || utf8.RuneCountInString(e.Result) > signInEventShortMaxLength {
		return NewAppError("SignInEvent.IsValid", "model.sign_in_event.is_valid.type.app_error", nil, "id="+e.Id, http.StatusBadRequest)
	}
	for _, v := range []string{e.ProviderId, e.MfaMethod, e.CredentialType, e.IdTokenCheck, e.ClientType} {
		if utf8.RuneCountInString(v) > signInEventShortMaxLength {
			return NewAppError("SignInEvent.IsValid", "model.sign_in_event.is_valid.field.app_error", nil, "id="+e.Id, http.StatusBadRequest)
		}
	}
	if (e.SessionId != "" && !IsValidId(e.SessionId)) || (e.PolicyId != "" && !IsValidId(e.PolicyId)) {
		return NewAppError("SignInEvent.IsValid", "model.sign_in_event.is_valid.field.app_error", nil, "id="+e.Id, http.StatusBadRequest)
	}
	return nil
}

func (e *SignInEvent) Auditable() map[string]any {
	return map[string]any{
		"id":              e.Id,
		"create_at":       e.CreateAt,
		"event_type":      e.EventType,
		"result":          e.Result,
		"reason":          e.Reason,
		"user_id":         e.UserId,
		"session_id":      e.SessionId,
		"provider_id":     e.ProviderId,
		"mfa_method":      e.MfaMethod,
		"credential_type": e.CredentialType,
		"id_token_check":  e.IdTokenCheck,
		"client_type":     e.ClientType,
		"user_agent":      e.UserAgent,
		"ip_address":      e.IpAddress,
		"policy_id":       e.PolicyId,
		"report_only":     e.ReportOnly,
	}
}

// ReportOnlyJSON is the stored form of ReportOnly, empty when there is none.
func (e *SignInEvent) ReportOnlyJSON() string {
	if len(e.ReportOnly) == 0 {
		return ""
	}
	// Entries hold only strings, which always marshal.
	b, _ := json.Marshal(e.ReportOnly)
	return string(b)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
