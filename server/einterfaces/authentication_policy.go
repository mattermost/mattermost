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
}
