// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"github.com/mattermost/mattermost/server/public/model"
)

type AuthenticationPolicyInterface interface {
	// CheckPolicy returns an error when an expression of policy does not
	// compile, or reads what license does not provide, which is
	// model.ErrAuthenticationPolicyTier.
	CheckPolicy(policy *model.AuthenticationPolicy, license *model.License) error

	// Evaluate returns the verdict of the first of policies, in order, that
	// applies to the sign-in. The license is read only for the Default
	// policy's MFA, as today: saved policies apply whatever the license. Any
	// error means the sign-in must be refused.
	Evaluate(policies []*model.AuthenticationPolicy, request model.AuthenticationPolicyRequest, license *model.License) (*model.AuthenticationPolicyVerdict, error)

	// Simulate returns the verdict of policies for each of users, with counts
	// and warnings. Without signIn, extra conditions are not checked.
	Simulate(policies []*model.AuthenticationPolicy, users []model.AuthenticationPolicySimulationUser, signIn *model.AuthenticationPolicySignIn, license *model.License) (*model.AuthenticationPolicySimulation, error)
}
