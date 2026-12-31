// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// PolicyDecisionPointInterface is the service that evaluates access requests
// using the OpenID Auth API spec. It determines whether a subject can perform
// an action on a resource based on the resource policy.
type PolicyDecisionPointInterface interface {
	AccessEvaluation(rctx request.CTX, accessRequest model.AccessRequest) (model.AccessDecision, *model.AppError)
	ActionHasPermissionPolicy(rctx request.CTX, action string) (bool, *model.AppError)
	ResourcePolicyGovernsAction(rctx request.CTX, resourceID string, action string) (bool, *model.AppError)
	RoleHasSystemSettingPolicies(rctx request.CTX, role string, isBot bool) (bool, *model.AppError)
	EvaluateSystemSettingPolicies(rctx request.CTX, subject model.Subject) (map[string]string, *model.AppError)
	SystemSettingPolicyRolesForFields(rctx request.CTX, fieldIDs []string) ([]string, *model.AppError)
	HasSystemSettingPolicyForSessionAttributes(rctx request.CTX, attrNames []string) (bool, *model.AppError)
}
