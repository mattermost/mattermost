// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"io"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// OAuthProvider reads users from an SSO service's responses. One provider
// can serve several services: the OpenID Connect provider also serves GitLab,
// Google and Office 365 when their scope includes openid, so every call names
// the service.
type OAuthProvider interface {
	GetUserFromJSON(rctx request.CTX, service string, data io.Reader, tokenUser *model.User, settings *model.SSOSettings) (*model.User, error)
	GetSSOSettings(rctx request.CTX, config *model.Config, service string) (*model.SSOSettings, error)
	GetUserFromIdToken(rctx request.CTX, service string, idToken string) (*model.User, error)
	IsSameUser(rctx request.CTX, dbUser, oAuthUser *model.User) bool
}

// OAuthClaimsInput is what an OAuth sign-in received from the identity
// provider about the user.
type OAuthClaimsInput struct {
	// Service is the SSO service the user signed in with.
	Service string
	// UserInfo is the raw response of the provider's user info endpoint.
	UserInfo []byte
	// IDToken is the raw ID token, or "" when the token endpoint returned none.
	IDToken string
	// Config is the server configuration the sign-in ran under, from which the
	// provider resolves the service's settings and discovery document.
	Config *model.Config
}

// OAuthClaimsProvider is implemented by OAuth providers whose sign-ins carry
// claims that user attributes can be synced from.
type OAuthClaimsProvider interface {
	// GetClaimValues returns the values of the given claim paths, read from the
	// verified ID token merged with the user info response, the latter winning
	// on conflict. A claim path that resolves to no value is left out of the
	// result, so the attributes linked to it are cleared. An error means the
	// claims cannot be trusted, and nothing may be synced from them.
	GetClaimValues(rctx request.CTX, in OAuthClaimsInput, claimPaths []string) (map[string][]string, error)
}

// OAuthIDTokenInput is an ID token a sign-in received from the provider's
// token endpoint.
type OAuthIDTokenInput struct {
	Service string
	IDToken string
	// Nonce is the value sent with the authorization request, or "" when none
	// was sent, in which case the token's nonce is not checked.
	Nonce string
	// Config is the server configuration the sign-in ran under.
	Config *model.Config
}

// OAuthIDTokenResult is the outcome of checking an ID token at sign-in.
type OAuthIDTokenResult struct {
	// Check is model.IdTokenCheckVerified, IdTokenCheckUnverifiable or
	// IdTokenCheckFailed.
	Check string
	// Reason says why a token was not verified. It never carries token
	// content.
	Reason string
	// Acr and Amr are the token's claims, read only from a verified token.
	Acr string
	Amr []string
}

// OAuthIDTokenVerifier is implemented by OAuth providers that can check the
// ID token of a sign-in: its signature against the provider's published keys,
// issuer, audience, expiry and nonce.
type OAuthIDTokenVerifier interface {
	CheckIDToken(rctx request.CTX, in OAuthIDTokenInput) OAuthIDTokenResult
}

var oauthProviders = make(map[string]OAuthProvider)

func RegisterOAuthProvider(name string, newProvider OAuthProvider) {
	oauthProviders[name] = newProvider
}

func GetOAuthProvider(name string) OAuthProvider {
	provider, ok := oauthProviders[name]
	if ok {
		return provider
	}
	return nil
}
