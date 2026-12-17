// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package exchange

import (
	"context"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

type Clock interface {
	Now() time.Time
}

type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }

type IssuerStore interface {
	GetIssuerByURL(ctx context.Context, issuerURL string) (*model.WorkloadIssuer, error)
}

type IdentityStore interface {
	GetIdentity(ctx context.Context, id string) (*model.WorkloadIdentity, error)
	ListIdentities(ctx context.Context) ([]*model.WorkloadIdentity, error)
	UpdateIdentity(ctx context.Context, identity *model.WorkloadIdentity) error
}

// identityPartialUpdater is an optional narrow interface implemented by SQL stores to avoid
// overwriting concurrent Suspend or RevokeAllTokens changes with stale full-row snapshots.
type identityPartialUpdater interface {
	RecordIdentityAuthenticated(ctx context.Context, id string, authenticatedAt int64) error
	UpdateIdentityStatus(ctx context.Context, id string, status model.WorkloadIdentityStatus, reason string, degradedSince, updatedAt int64) error
	UpdateIdentityRevokedBefore(ctx context.Context, id string, revokedBefore, updatedAt int64) error
}

type MethodStore interface {
	GetMethodByClientID(ctx context.Context, clientID string) (*model.WorkloadAuthMethod, error)
	ListMethodsByIdentity(ctx context.Context, identityID string) ([]*model.WorkloadAuthMethod, error)
	UpdateMethod(ctx context.Context, method *model.WorkloadAuthMethod) error
	RecordMethodUse(ctx context.Context, id string, usedAt int64, address string) error
	RecordMethodError(ctx context.Context, id string, errMsg string) error
}

type BindingStore interface {
	GetBinding(ctx context.Context, id string) (*model.WorkloadTargetBinding, error)
	ListBindingsByIdentity(ctx context.Context, identityID string) ([]*model.WorkloadTargetBinding, error)
}

type PolicyStore interface {
	ListPolicies(ctx context.Context) ([]*model.WorkloadPolicy, error)
}

type IssuedTokenStore interface {
	CreateIssuedToken(ctx context.Context, tok *model.WorkloadIssuedToken) error
	ListActiveTokensByIdentity(ctx context.Context, identityID string, nowMillis int64) ([]*model.WorkloadIssuedToken, error)
	MarkAllIdentityTokensRevoked(ctx context.Context, identityID string, revokedAt int64) error
}

type ActivityStore interface {
	RecordActivity(ctx context.Context, event *model.WorkloadActivityEvent) error
	RecordActivityGrouped(ctx context.Context, event *model.WorkloadActivityEvent, window time.Duration) error
}

type ReplayStore interface {
	// Claim returns true if (issuerID, tokenID) was not seen before and has now been claimed until ttl.
	Claim(ctx context.Context, issuerID, tokenID string, ttl time.Duration) (bool, error)
}
