// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package authprovider

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type stub struct{ id string }

func (s stub) ID() string                             { return s.id }
func (s stub) Type() Type                             { return TypeOpenID }
func (s stub) Validate() error                        { return nil }
func (s stub) TestConnection(_ context.Context) error { return nil }
func (s stub) Certificates() ([]Certificate, error)   { return nil, nil }

func TestValidID(t *testing.T) {
	for id, want := range map[string]bool{
		"saml":                       true,
		"office365":                  true,
		"magic_link":                 true,
		"7xk3m9q2c1f8hdpw4z6tyrb5ne": true,
		"":                           false,
		"_saml":                      false,
		"contract_a":                 false,
		"intune":                     false,
		"SAML":                       false,
		"saml provider":              false,
		"saml-2":                     false,
		strings.Repeat("a", 32):      true,
		strings.Repeat("a", 33):      false,
	} {
		assert.Equal(t, want, ValidID(id), id)
	}
}

func TestResultCheck(t *testing.T) {
	p := stub{id: "openid"}
	valid := func() Result {
		return Result{ProviderID: "openid", Subject: "sub-1", Email: "a@example.com", MFAMethod: MFAMethodNone, SignedInAt: time.Unix(1, 0)}
	}

	for name, tc := range map[string]struct {
		change  func(*Result)
		wantErr string
	}{
		"valid":                  {change: func(*Result) {}},
		"valid with MFA":         {change: func(r *Result) { r.MFAUsed, r.MFAMethod = true, MFAMethodTOTP }},
		"another provider":       {change: func(r *Result) { r.ProviderID = "saml" }, wantErr: "another provider"},
		"empty subject":          {change: func(r *Result) { r.Subject = "" }, wantErr: "subject"},
		"padded subject":         {change: func(r *Result) { r.Subject = " sub-1" }, wantErr: "subject"},
		"email not normalized":   {change: func(r *Result) { r.Email = "A@example.com" }, wantErr: "email"},
		"no time":                {change: func(r *Result) { r.SignedInAt = time.Time{} }, wantErr: "time"},
		"MFA used, method none":  {change: func(r *Result) { r.MFAUsed = true }, wantErr: "method none"},
		"method set, MFA unused": {change: func(r *Result) { r.MFAMethod = MFAMethodProvider }, wantErr: "not used"},
		"unknown method":         {change: func(r *Result) { r.MFAMethod = "sms" }, wantErr: "unknown"},
		"empty attribute name":   {change: func(r *Result) { r.Attributes = map[string][]string{"": {"x"}} }, wantErr: "attribute"},
	} {
		t.Run(name, func(t *testing.T) {
			r := valid()
			tc.change(&r)
			err := r.Check(p)
			if tc.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}
