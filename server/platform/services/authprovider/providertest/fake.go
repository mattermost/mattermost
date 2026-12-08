// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package providertest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jonboulle/clockwork"

	"github.com/mattermost/mattermost/server/v8/platform/services/authprovider"
)

type FakeUser struct {
	Secret     string
	Email      string
	Attributes map[string][]string
	MFAMethod  string
}

type FakeSettings struct {
	ID    string
	Users map[string]FakeUser
	Certs []authprovider.Certificate
	// Err, when set, is returned by every sign-in and connection test.
	Err error
}

// FakeInput is a sign-in answer. Audience names the instance it was issued
// for, as a SAML audience or an ID token's aud would.
type FakeInput struct {
	Audience string
	Subject  string
	Secret   string
}

// FakeAuthProvider is a credential provider that signs in the users in its
// settings, for testing the code after a provider without one.
type FakeAuthProvider struct {
	settings FakeSettings
	clock    clockwork.Clock
}

func NewFakeAuthProvider(s FakeSettings, clock clockwork.Clock) (*FakeAuthProvider, error) {
	if !authprovider.ValidID(s.ID) {
		return nil, fmt.Errorf("invalid provider ID %q", s.ID)
	}
	users := make(map[string]FakeUser, len(s.Users))
	for k, u := range s.Users {
		u.Attributes = maps.Clone(u.Attributes)
		users[k] = u
	}
	s.Users = users
	s.Certs = slices.Clone(s.Certs)
	return &FakeAuthProvider{settings: s, clock: clock}, nil
}

func (f *FakeAuthProvider) ID() string              { return f.settings.ID }
func (f *FakeAuthProvider) Type() authprovider.Type { return "fake" }
func (f *FakeAuthProvider) Validate() error         { return nil }

func (f *FakeAuthProvider) TestConnection(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.settings.Err
}

func (f *FakeAuthProvider) Certificates() ([]authprovider.Certificate, error) {
	return slices.Clone(f.settings.Certs), nil
}

func (f *FakeAuthProvider) SignIn(ctx context.Context, in FakeInput) (*authprovider.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f.settings.Err != nil {
		return nil, f.settings.Err
	}
	if in.Audience != f.settings.ID {
		return nil, fmt.Errorf("%w: answer issued for another provider", authprovider.ErrRefused)
	}
	u, ok := f.settings.Users[in.Subject]
	if !ok || u.Secret == "" || u.Secret != in.Secret {
		return nil, authprovider.ErrRefused
	}
	method := u.MFAMethod
	if method == "" {
		method = authprovider.MFAMethodNone
	}
	return &authprovider.Result{
		ProviderID: f.settings.ID,
		Subject:    in.Subject,
		Email:      strings.ToLower(strings.TrimSpace(u.Email)),
		Attributes: maps.Clone(u.Attributes),
		MFAUsed:    method != authprovider.MFAMethodNone,
		MFAMethod:  method,
		SignedInAt: f.clock.Now(),
	}, nil
}

// FakeHarness runs the contract suite against FakeAuthProvider.
func FakeHarness() Harness {
	return Harness{
		Settings: func(id string) any {
			return &FakeSettings{
				ID: id,
				Users: map[string]FakeUser{
					"alice": {Secret: "pw", Email: " Alice@Example.com ", Attributes: map[string][]string{"groups": {"eng"}}},
					"bob":   {Secret: "pw2", Email: "bob@example.com", MFAMethod: authprovider.MFAMethodProvider},
				},
				Certs: []authprovider.Certificate{{Name: "idp", NotAfter: Epoch.AddDate(1, 0, 0)}},
			}
		},
		Mutate: func(settings any) {
			s := settings.(*FakeSettings)
			s.ID = "mutated"
			s.Users["alice"] = FakeUser{Secret: "changed"}
			s.Certs[0].Name = ""
		},
		New: func(settings any, clock clockwork.Clock) (authprovider.Provider, error) {
			p, err := NewFakeAuthProvider(*settings.(*FakeSettings), clock)
			if err != nil {
				return nil, err
			}
			return p, nil
		},
		SignIn: func(ctx context.Context, p authprovider.Provider, input any) (*authprovider.Result, error) {
			fake, ok := p.(*FakeAuthProvider)
			if !ok {
				return nil, errors.New("not a fake provider")
			}
			return fake.SignIn(ctx, input.(FakeInput))
		},
		ValidInput: func(p authprovider.Provider) any {
			return FakeInput{Audience: p.ID(), Subject: "alice", Secret: "pw"}
		},
		InvalidInputs: func(p authprovider.Provider) map[string]any {
			return map[string]any{
				"wrong secret":   FakeInput{Audience: p.ID(), Subject: "alice", Secret: "nope"},
				"unknown user":   FakeInput{Audience: p.ID(), Subject: "mallory", Secret: "pw"},
				"empty secret":   FakeInput{Audience: p.ID(), Subject: "alice"},
				"other audience": FakeInput{Audience: "elsewhere", Subject: "alice", Secret: "pw"},
			}
		},
	}
}
