// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package owners

import (
	"fmt"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const millisPerDay = int64(24 * time.Hour / time.Millisecond)

// Input is the state the owner state machine reads.
type Input struct {
	Status           model.WorkloadIdentityStatus
	StatusReason     string
	SuspendedByAdmin bool
	DegradedSince    int64
	ActiveOwners     int
	TotalOwners      int
	Rules            model.WorkloadOwnerRules
	NowMillis        int64
}

// Result is the status the identity should have now.
type Result struct {
	Status        model.WorkloadIdentityStatus
	Reason        string
	DegradedSince int64
}

// Evaluate applies the owner liveness rules:
//   - an administrator's suspension holds until an administrator resumes it;
//   - no active owner suspends at once;
//   - fewer active owners than the minimum degrades the identity for the grace period, then suspends it;
//   - otherwise the identity is active.
func Evaluate(in Input) Result {
	if in.Status == model.WorkloadIdentityStatusDisabled {
		return Result{Status: in.Status, Reason: in.StatusReason}
	}
	if in.SuspendedByAdmin {
		return Result{Status: model.WorkloadIdentityStatusSuspended, Reason: "Suspended by an administrator"}
	}
	if in.Status == model.WorkloadIdentityStatusSuspended && in.StatusReason == "Suspended by an owner" {
		return Result{Status: model.WorkloadIdentityStatusSuspended, Reason: in.StatusReason}
	}
	if in.ActiveOwners <= 0 {
		return Result{Status: model.WorkloadIdentityStatusSuspended, Reason: "No active owner"}
	}
	minOwners := max(in.Rules.MinOwners, 1)
	if in.ActiveOwners >= minOwners {
		if in.TotalOwners > in.ActiveOwners {
			return Result{
				Status:        model.WorkloadIdentityStatusDegraded,
				Reason:        fmt.Sprintf("%d of %d owners active (owner deactivated)", in.ActiveOwners, in.TotalOwners),
				DegradedSince: 0,
			}
		}
		return Result{Status: model.WorkloadIdentityStatusActive}
	}

	since := in.DegradedSince
	if since == 0 {
		since = in.NowMillis
	}
	grace := int64(in.Rules.GracePeriodDays * float64(millisPerDay))
	if in.NowMillis >= since+grace {
		return Result{
			Status:        model.WorkloadIdentityStatusSuspended,
			Reason:        "Owners below the minimum for longer than the grace period",
			DegradedSince: since,
		}
	}
	return Result{
		Status:        model.WorkloadIdentityStatusDegraded,
		Reason:        fmt.Sprintf("%d of %d owners active", in.ActiveOwners, minOwners),
		DegradedSince: since,
	}
}
