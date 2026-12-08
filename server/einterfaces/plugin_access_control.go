// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// PluginAccessControlEngineInterface is the enterprise plugin policy engine
// surface. Enterprise Edition binaries implement it on the same Service that
// implements AccessControlServiceInterface. The plugin access control layer
// uses it when the enterprise binary is present, regardless of license or
// ABAC configuration — structural rules (user.id, user.groups, true/false,
// boolean ops) work on all tiers; attribute conditions (user.attributes.*)
// require Enterprise Advanced + ABAC and fail closed otherwise.
type PluginAccessControlEngineInterface interface {
	// PluginReady reports whether the plugin policy engine can serve
	// requests. Returns true when the CEL env and policy cache are
	// initialized. Unlike the full ABAC isReady, this does NOT require an
	// Enterprise Advanced license or ABAC configuration.
	PluginReady(rctx request.CTX) bool

	// PluginAccessEvaluation evaluates a plugin-owned resource policy.
	// Structural rules always evaluate; attribute conditions fail closed
	// when the EA license or ABAC configuration is not available.
	PluginAccessEvaluation(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, error)

	// PluginSavePolicy saves a plugin-owned policy. Structural rules are
	// always accepted; rules containing attribute conditions are accepted
	// only when conditions are available, and fail closed otherwise.
	PluginSavePolicy(rctx request.CTX, policy *model.AccessControlPolicy) (*model.AccessControlPolicy, *model.AppError)

	// PluginGetPolicy returns the plugin policy stored under id.
	PluginGetPolicy(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError)

	// PluginDeletePolicy deletes a plugin policy by id.
	PluginDeletePolicy(rctx request.CTX, id string) *model.AppError

	// PluginCheckExpression compiles and lints a CEL expression for a
	// plugin policy; an empty slice means valid.
	PluginCheckExpression(rctx request.CTX, expression string) ([]model.CELExpressionError, *model.AppError)

	// PluginCheckExpressionForSearch runs PluginCheckExpression plus
	// the search-lane constraint (expression must be SQL-translatable).
	PluginCheckExpressionForSearch(rctx request.CTX, expression string) ([]model.CELExpressionError, *model.AppError)

	// PluginQueryUsersForExpression returns users matching the expression.
	PluginQueryUsersForExpression(rctx request.CTX, expression string, opts model.SubjectSearchOptions) ([]*model.User, int64, *model.AppError)

	// PluginExpressionToVisualAST converts a CEL expression to the visual
	// (table) AST for plugin policy editors.
	PluginExpressionToVisualAST(rctx request.CTX, expression string) (*model.VisualExpression, *model.AppError)

	// GetPluginAccessControlCapabilities reports which capabilities the
	// plugin policy engine offers on this server.
	GetPluginAccessControlCapabilities() *model.PluginAccessControlCapabilities
}
