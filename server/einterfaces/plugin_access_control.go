// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package einterfaces

import (
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// PluginAccessControlEngineInterface is the enterprise plugin policy engine
// surface. Enterprise Edition binaries implement it on the same Service that
// implements AccessControlServiceInterface. It serves only plugin policy types.
//
// Without Enterprise Advanced and ABAC enabled, plugin policies are limited to
// user-ID rules: true, false, user.id == "<id>", user.id in ["<id>", ...], and
// the !, && and || operators. Every method rejects anything else in that case,
// including stored rules saved while the server had Enterprise Advanced.
type PluginAccessControlEngineInterface interface {
	// PluginReady reports whether the plugin policy engine can serve
	// requests. Returns true when the CEL env and policy cache are
	// initialized. Unlike the full ABAC isReady, this does NOT require an
	// Enterprise Advanced license or ABAC configuration.
	PluginReady(rctx request.CTX) bool

	// PluginAccessEvaluation evaluates a plugin-owned resource policy. It
	// returns an error, which callers must treat as a deny, when the rule that
	// would decide the request is not a user-ID rule and conditions are
	// unavailable.
	PluginAccessEvaluation(rctx request.CTX, req model.AccessRequest) (model.AccessDecision, error)

	// PluginSavePolicy validates and saves a plugin-owned policy. Rules that
	// are not user-ID rules are rejected when conditions are unavailable.
	//
	// When userIDRulesOnly is true, the engine must reject every import and
	// every rule outside the user-ID-only subset regardless of license, because
	// the caller skipped attribute-value validation on the basis that
	// conditions were unavailable when it decided.
	PluginSavePolicy(rctx request.CTX, policy *model.AccessControlPolicy, userIDRulesOnly bool) (*model.AccessControlPolicy, *model.AppError)

	// PluginGetPolicy returns the plugin policy stored under id. Any other
	// policy type reads as not found.
	PluginGetPolicy(rctx request.CTX, id string) (*model.AccessControlPolicy, *model.AppError)

	// PluginDeletePolicy deletes the plugin policy stored under id. Any other
	// policy type reads as not found and is left in place.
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
	GetPluginAccessControlCapabilities(rctx request.CTX) *model.PluginAccessControlCapabilities
}
