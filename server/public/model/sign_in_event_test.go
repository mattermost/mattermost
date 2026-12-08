// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignInEventPreSave(t *testing.T) {
	t.Run("fills the defaults", func(t *testing.T) {
		e := &SignInEvent{}
		e.PreSave()
		assert.True(t, IsValidId(e.Id))
		assert.NotZero(t, e.CreateAt)
		assert.Equal(t, e.CreateAt, e.LastAt)
		assert.Equal(t, 1, e.Count)
	})

	t.Run("keeps what is set", func(t *testing.T) {
		e := &SignInEvent{Id: NewId(), CreateAt: 10, LastAt: 20, Count: 3}
		before := *e
		e.PreSave()
		assert.Equal(t, before, *e)
	})

	t.Run("cuts long client values to the column widths", func(t *testing.T) {
		e := &SignInEvent{
			UserAgent: strings.Repeat("ü", signInEventUserAgentMaxLength+5),
			IpAddress: strings.Repeat("1", signInEventIpAddressMaxLength+5),
			Reason:    strings.Repeat("r", signInEventReasonMaxLength+5),
		}
		e.PreSave()
		assert.Equal(t, strings.Repeat("ü", signInEventUserAgentMaxLength), e.UserAgent)
		assert.Len(t, e.IpAddress, signInEventIpAddressMaxLength)
		assert.Len(t, e.Reason, signInEventReasonMaxLength)
	})
}

func TestSignInEventIsValid(t *testing.T) {
	valid := func() *SignInEvent {
		e := &SignInEvent{EventType: SignInEventTypeSignIn, Result: SignInResultSuccess, UserId: NewId(), SessionId: NewId(), PolicyId: NewId()}
		e.PreSave()
		return e
	}
	require.Nil(t, valid().IsValid())

	unknown := valid()
	unknown.UserId = SignInEventUnknownAccount
	assert.Nil(t, unknown.IsValid(), "an unknown account is valid")

	long := strings.Repeat("x", signInEventShortMaxLength+1)
	for name, tc := range map[string]struct {
		change func(e *SignInEvent)
		id     string
	}{
		"id":          {func(e *SignInEvent) { e.Id = "bad" }, "model.sign_in_event.is_valid.id.app_error"},
		"user id":     {func(e *SignInEvent) { e.UserId = "bad" }, "model.sign_in_event.is_valid.user_id.app_error"},
		"no type":     {func(e *SignInEvent) { e.EventType = "" }, "model.sign_in_event.is_valid.type.app_error"},
		"no result":   {func(e *SignInEvent) { e.Result = "" }, "model.sign_in_event.is_valid.type.app_error"},
		"long type":   {func(e *SignInEvent) { e.EventType = long }, "model.sign_in_event.is_valid.type.app_error"},
		"long result": {func(e *SignInEvent) { e.Result = long }, "model.sign_in_event.is_valid.type.app_error"},
		"provider":    {func(e *SignInEvent) { e.ProviderId = long }, "model.sign_in_event.is_valid.field.app_error"},
		"client":      {func(e *SignInEvent) { e.ClientType = long }, "model.sign_in_event.is_valid.field.app_error"},
		"session id":  {func(e *SignInEvent) { e.SessionId = "bad" }, "model.sign_in_event.is_valid.field.app_error"},
		"policy id":   {func(e *SignInEvent) { e.PolicyId = "bad" }, "model.sign_in_event.is_valid.field.app_error"},
	} {
		t.Run(name, func(t *testing.T) {
			e := valid()
			tc.change(e)
			err := e.IsValid()
			require.NotNil(t, err)
			assert.Equal(t, tc.id, err.Id)
		})
	}
}

func TestSignInEventReportOnlyJSON(t *testing.T) {
	assert.Empty(t, (&SignInEvent{}).ReportOnlyJSON())

	e := &SignInEvent{ReportOnly: []SignInReportOnlyEntry{{PolicyId: "p", Result: SignInResultRefused, Reason: "r"}}}
	assert.JSONEq(t, `[{"policy_id":"p","result":"refused","reason":"r"}]`, e.ReportOnlyJSON())
}

func TestSignInEventAuditable(t *testing.T) {
	e := &SignInEvent{Id: NewId(), UserId: NewId(), Result: SignInResultRefused, Reason: "r", IpAddress: "192.0.2.1"}
	a := e.Auditable()
	assert.Equal(t, e.Id, a["id"])
	assert.Equal(t, e.UserId, a["user_id"])
	assert.Equal(t, "r", a["reason"])
	assert.Equal(t, "192.0.2.1", a["ip_address"])
}
