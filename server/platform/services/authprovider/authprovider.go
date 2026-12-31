// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Package authprovider holds what every sign-in provider has in common: an
// ID, a settings check, a connection test, its certificates, and one result
// shape for a completed sign-in.
package authprovider

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

type Type string

const (
	TypeEmail     Type = "email"
	TypeLDAP      Type = "ldap"
	TypeSAML      Type = "saml"
	TypeOpenID    Type = "openid"
	TypeGitLab    Type = "gitlab"
	TypeGoogle    Type = "google"
	TypeOffice365 Type = "office365"
	TypeMagicLink Type = "magic_link"
)

const (
	MFAMethodNone     = "none"
	MFAMethodTOTP     = "totp"
	MFAMethodProvider = "provider"
)

// Provider is one configured sign-in provider. An instance is built from its
// own settings and never reads global config, so two instances of one type
// share no state.
type Provider interface {
	ID() string
	Type() Type
	// Validate checks the instance's settings without any network call.
	Validate() error
	TestConnection(ctx context.Context) error
	Certificates() ([]Certificate, error)
}

type Certificate struct {
	Name     string
	NotAfter time.Time
}

// Result is what every provider type returns for a completed sign-in.
type Result struct {
	ProviderID string
	// Subject is the provider's identifier for the person.
	Subject    string
	Email      string
	Attributes map[string][]string
	MFAUsed    bool
	MFAMethod  string
	SignedInAt time.Time
}

var (
	ErrRefused     = errors.New("authprovider: sign-in refused")
	ErrUnavailable = errors.New("authprovider: provider unavailable")
)

func ValidID(id string) bool {
	return model.IsValidAuthProviderId(id)
}

// Check reports why a result breaks the shape every provider must return.
func (r *Result) Check(p Provider) error {
	switch {
	case r.ProviderID != p.ID():
		return errors.New("result names another provider")
	case r.Subject == "" || strings.TrimSpace(r.Subject) != r.Subject:
		return errors.New("subject is empty or padded")
	case r.Email != strings.ToLower(strings.TrimSpace(r.Email)):
		return errors.New("email is not normalized")
	case r.SignedInAt.IsZero():
		return errors.New("signed-in time is missing")
	}
	switch r.MFAMethod {
	case MFAMethodNone:
		if r.MFAUsed {
			return errors.New("MFA used with method none")
		}
	case MFAMethodTOTP, MFAMethodProvider:
		if !r.MFAUsed {
			return errors.New("MFA method set but MFA not used")
		}
	default:
		return errors.New("unknown MFA method")
	}
	for k := range r.Attributes {
		if k == "" {
			return errors.New("attribute with an empty name")
		}
	}
	return nil
}
