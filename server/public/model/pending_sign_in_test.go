// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validPendingSignIn() *PendingSignIn {
	return &PendingSignIn{
		Id:           PendingSignInDigest("token"),
		UserId:       NewId(),
		SignInRecord: SignInRecord{ProviderId: SignInProviderSaml, CredentialType: SignInCredentialSSO},
		Purpose:      PendingSignInPurposeSecondStep,
		Resume:       PendingSignInResume{Flow: PendingSignInFlowWeb},
		CreateAt:     1,
		ExpiresAt:    2,
	}
}

func TestPendingSignInDigest(t *testing.T) {
	assert.Empty(t, PendingSignInDigest(""))
	assert.Len(t, PendingSignInDigest("token"), 64)
	assert.Equal(t, PendingSignInDigest("token"), PendingSignInDigest("token"))
	assert.NotEqual(t, PendingSignInDigest("token"), PendingSignInDigest("other"))
}

func TestPendingSignInIsValid(t *testing.T) {
	require.Nil(t, validPendingSignIn().IsValid())

	for _, flow := range []string{PendingSignInFlowMobile, PendingSignInFlowMobileCode} {
		p := validPendingSignIn()
		p.Resume.Flow = flow
		assert.Nil(t, p.IsValid(), flow)
	}
	desktop := validPendingSignIn()
	desktop.Resume.Flow = PendingSignInFlowDesktop
	desktop.Binding = PendingSignInDigest("client-token")
	assert.Nil(t, desktop.IsValid())

	for name, tc := range map[string]struct {
		change func(*PendingSignIn)
		id     string
	}{
		"id":             {func(p *PendingSignIn) { p.Id = "token" }, "id"},
		"user id":        {func(p *PendingSignIn) { p.UserId = "" }, "user_id"},
		"raw binding":    {func(p *PendingSignIn) { p.Binding = "client-token" }, "binding"},
		"stray binding":  {func(p *PendingSignIn) { p.Binding = PendingSignInDigest("client-token") }, "binding"},
		"purpose":        {func(p *PendingSignIn) { p.Purpose = "" }, "purpose"},
		"sign-in record": {func(p *PendingSignIn) { p.SignInRecord = SignInRecord{} }, "sign_in_record"},
		"flow":           {func(p *PendingSignIn) { p.Resume.Flow = "" }, "flow"},
		"resume":         {func(p *PendingSignIn) { p.Resume.RedirectURL = strings.Repeat("a", pendingSignInResumeMaxLength+1) }, "resume"},
		"no create time": {func(p *PendingSignIn) { p.CreateAt = 0 }, "expires_at"},
		"expires early":  {func(p *PendingSignIn) { p.ExpiresAt = p.CreateAt }, "expires_at"},
	} {
		t.Run(name, func(t *testing.T) {
			p := validPendingSignIn()
			tc.change(p)
			appErr := p.IsValid()
			require.NotNil(t, appErr)
			assert.Equal(t, "model.pending_sign_in.is_valid."+tc.id+".app_error", appErr.Id)
		})
	}
}

func TestPendingSignInStatus(t *testing.T) {
	p := validPendingSignIn()
	assert.Equal(t, &PendingSignInStatus{Purpose: PendingSignInPurposeSecondStep, ExpiresAt: 2}, p.Status())

	p.Resume.Flow = PendingSignInFlowDesktop
	p.Purpose = PendingSignInPurposeSetup
	assert.Equal(t, &PendingSignInStatus{Purpose: PendingSignInPurposeSetup, Desktop: true, ExpiresAt: 2}, p.Status())

	assert.True(t, IsPendingSignInPurpose(PendingSignInPurposeSecondStep))
	assert.True(t, IsPendingSignInPurpose(PendingSignInPurposeSetup))
	assert.False(t, IsPendingSignInPurpose("step_up"))
}
