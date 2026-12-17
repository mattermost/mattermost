// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package owners

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/mattermost/mattermost/server/public/model"
)

func TestEvaluate(t *testing.T) {
	const now = int64(1_000_000_000_000)
	rules := model.WorkloadOwnerRules{MinOwners: 2, GracePeriodDays: 14}
	day := millisPerDay

	tests := []struct {
		name       string
		in         Input
		wantStatus model.WorkloadIdentityStatus
		wantSince  int64
	}{
		{"enough owners is active", Input{ActiveOwners: 2, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusActive, 0},
		{"one of two owners degrades", Input{ActiveOwners: 1, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusDegraded, now},
		{"degraded keeps its start", Input{ActiveOwners: 1, DegradedSince: now - day, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusDegraded, now - day},
		{"degraded past grace suspends", Input{ActiveOwners: 1, DegradedSince: now - 15*day, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusSuspended, now - 15*day},
		{"no active owner suspends at once", Input{ActiveOwners: 0, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusSuspended, 0},
		{"admin suspension holds", Input{ActiveOwners: 2, SuspendedByAdmin: true, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusSuspended, 0},
		{"owner suspension holds", Input{Status: model.WorkloadIdentityStatusSuspended, StatusReason: "Suspended by an owner", ActiveOwners: 2, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusSuspended, 0},
		{"warning state does not stamp degraded_since", Input{ActiveOwners: 2, TotalOwners: 3, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusDegraded, 0},
		{"owners restored clears degraded", Input{Status: model.WorkloadIdentityStatusDegraded, ActiveOwners: 2, DegradedSince: now - day, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusActive, 0},
		{"disabled is left alone", Input{Status: model.WorkloadIdentityStatusDisabled, ActiveOwners: 0, Rules: rules, NowMillis: now}, model.WorkloadIdentityStatusDisabled, 0},
		{"zero grace suspends straight away when short", Input{ActiveOwners: 1, Rules: model.WorkloadOwnerRules{MinOwners: 2}, NowMillis: now}, model.WorkloadIdentityStatusSuspended, now},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Evaluate(tc.in)
			assert.Equal(t, tc.wantStatus, got.Status)
			assert.Equal(t, tc.wantSince, got.DegradedSince)
		})
	}
}
