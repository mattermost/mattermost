// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"context"

	"github.com/mattermost/mattermost/server/public/shared/request"
)

// listingSortOrderContextKey is unexported so the marker can only be set
// through WithListingSortOrderWrite.
type listingSortOrderContextKey struct{}

// WithListingSortOrderWrite returns a copy of rctx marking its field updates as
// the Global Attributes listing reorder for the group. Only the reorder
// endpoint, after checking manage_system, may set it: it lets a sort_order-only
// change by a human caller skip field.write.
func WithListingSortOrderWrite(rctx request.CTX, groupID string) request.CTX {
	return rctx.WithContext(context.WithValue(rctx.Context(), listingSortOrderContextKey{}, groupID))
}

// listingSortOrderWriteGroup returns the group rctx is marked as reordering,
// or "" when it carries no marker.
func listingSortOrderWriteGroup(rctx request.CTX) string {
	groupID, _ := rctx.Context().Value(listingSortOrderContextKey{}).(string)
	return groupID
}
