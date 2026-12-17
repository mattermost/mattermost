// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package trust

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestMatchOIDCMethod(t *testing.T) {
	tests := []struct {
		name       string
		cfg        *model.WorkloadOIDCMethodConfig
		sub        string
		claims     map[string]any
		wantMatch  bool
		wantReason string
		wantPins   map[string]string
	}{
		{
			name: "exact subject match",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchExact,
				SubjectValue: "repo:org/app:ref:refs/heads/main",
				Audience:     "https://mm.example.com",
			},
			sub:       "repo:org/app:ref:refs/heads/main",
			wantMatch: true,
		},
		{
			name: "exact subject mismatch",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchExact,
				SubjectValue: "repo:org/app:ref:refs/heads/main",
				Audience:     "https://mm.example.com",
			},
			sub:        "repo:org/other:ref:refs/heads/main",
			wantMatch:  false,
			wantReason: "Subject does not match",
		},
		{
			name: "pattern subject match",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchPattern,
				SubjectValue: "repo:org/app:ref:refs/tags/v*",
				Audience:     "https://mm.example.com",
			},
			sub:       "repo:org/app:ref:refs/tags/v1.2.3",
			wantMatch: true,
		},
		{
			name: "claim condition equals and in",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchExact,
				SubjectValue: "sub-1",
				Audience:     "https://mm.example.com",
				ClaimConditions: []model.WorkloadClaimCondition{
					{Claim: "environment", Operator: model.WorkloadClaimOpEquals, Values: []string{"production"}},
					{Claim: "actor", Operator: model.WorkloadClaimOpIn, Values: []string{"alice", "bob"}},
				},
			},
			sub:       "sub-1",
			claims:    map[string]any{"environment": "production", "actor": "bob"},
			wantMatch: true,
		},
		{
			name: "pins immutable IDs on first use",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchExact,
				SubjectValue: "repo:org/app:environment:prod",
				Audience:     "https://mm.example.com",
				PinClaims:    []string{"repository_id", "repository_owner_id"},
			},
			sub:       "repo:org/app:environment:prod",
			claims:    map[string]any{"repository_id": "12345", "repository_owner_id": "67890"},
			wantMatch: true,
			wantPins:  map[string]string{"repository_id": "12345", "repository_owner_id": "67890"},
		},
		{
			name: "refuses when pinned ID changes",
			cfg: &model.WorkloadOIDCMethodConfig{
				IssuerID:     "iss-1",
				SubjectMatch: model.WorkloadSubjectMatchExact,
				SubjectValue: "repo:org/app:environment:prod",
				Audience:     "https://mm.example.com",
				PinClaims:    []string{"repository_id"},
				PinnedIDs:    map[string]string{"repository_id": "12345"},
			},
			sub:        "repo:org/app:environment:prod",
			claims:     map[string]any{"repository_id": "99999"},
			wantMatch:  false,
			wantReason: "Pinned claim",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := MatchOIDCMethod(tc.cfg, tc.sub, tc.claims)
			assert.Equal(t, tc.wantMatch, res.Matched)
			if !tc.wantMatch {
				assert.Contains(t, res.Reason, tc.wantReason)
			}
			if tc.wantPins != nil {
				assert.Equal(t, tc.wantPins, res.NewPinnedIDs)
			}
		})
	}
}

func TestValidationAndArrayClaims(t *testing.T) {
	// Bare wildcard subject pattern is rejected.
	err := ValidateOIDCConfig(&model.WorkloadOIDCMethodConfig{
		IssuerID:     "iss-1",
		SubjectMatch: model.WorkloadSubjectMatchPattern,
		SubjectValue: "*",
		Audience:     "https://mm.example.com",
	})
	assert.Error(t, err)

	// Multi-value equals constraint is rejected.
	err = ValidateClaimConditions([]model.WorkloadClaimCondition{
		{Claim: "env", Operator: model.WorkloadClaimOpEquals, Values: []string{"prod", "staging"}},
	})
	assert.Error(t, err)

	// Array claims (e.g. Entra roles/groups) match equals, in, and matches.
	claims := map[string]any{
		"roles":  []any{"reader", "deployer"},
		"groups": []string{"eng-core", "sec-ops"},
	}
	ok, reason := MatchClaimConditions([]model.WorkloadClaimCondition{
		{Claim: "roles", Operator: model.WorkloadClaimOpEquals, Values: []string{"deployer"}},
		{Claim: "groups", Operator: model.WorkloadClaimOpMatches, Values: []string{"sec-*"}},
	}, claims)
	assert.True(t, ok, reason)
}
