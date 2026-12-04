// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// ChildFieldsWithParentRule returns the fields one object type below field, on field's template,
// whose parent rule reads field's values.
func (ps *PropertyService) ChildFieldsWithParentRule(rctx request.CTX, field *model.PropertyField) ([]*model.PropertyField, error) {
	return ps.childFieldsWithParentRule(rctx, field)
}

// FieldBoundsBreaches lists the stored values that saving the field proposed.ID with proposed's
// bounds and mutability would leave out of bounds: how many in all, and the ones from offset to
// limit that the caller on rctx may read, masked as a value read masks them. They are what the save
// is refused for, found by the same checks (a parent rule the field gains, then a lock over values
// naming a deleted option), so the list and the refusal agree. Nil bounds and an empty mutability
// keep the stored ones, as on update. The values are listed under any license, so the list holds
// during a lapse, when the save isn't refused.
func (ps *PropertyService) FieldBoundsBreaches(rctx request.CTX, groupID string, proposed *model.PropertyField, offset, limit int) (int64, []*model.PropertyValue, error) {
	existing, err := ps.getPropertyField(store.RequestContextWithMaster(rctx), groupID, proposed.ID)
	if err != nil {
		return 0, nil, fmt.Errorf("FieldBoundsBreaches: %w", err)
	}
	if existing.IsPSAv1() {
		return 0, []*model.PropertyValue{}, nil
	}

	field := *existing
	if proposed.Bounds != nil {
		field.Bounds = proposed.Bounds
	}
	if proposed.Mutability != "" {
		field.Mutability = proposed.Mutability
	}
	if err = field.IsValid(); err != nil {
		return 0, nil, err
	}
	if err = ps.enforceParentField(rctx, "FieldBoundsBreaches", &field); err != nil {
		return 0, nil, err
	}

	page, _, _, err := ps.fieldSaveBreaches(rctx, &field, existing, map[string]*model.PropertyField{field.ID: &field}, false, offset, limit)
	if errors.Is(err, errBoundsCheckFailed) {
		return 0, nil, model.NewAppError("FieldBoundsBreaches", "app.property_field.bounds_check_failed.app_error", nil, err.Error(), http.StatusConflict).Wrap(err)
	}
	if err != nil {
		return 0, nil, err
	}
	visible, err := ps.FilterPropertyValuesForRead(rctx, page.Values)
	if err != nil {
		return 0, nil, fmt.Errorf("FieldBoundsBreaches: %w", err)
	}
	return page.Total, visible, nil
}

// ValueBoundsBreaches lists the stored values beneath value's target that writing value would leave
// out of bounds: how many in all, and the ones from offset to limit that the caller on rctx may read,
// masked as a value read masks them. They are what the write is refused for, found by the same
// checks, so the list and the refusal agree: none for a clear, a write of the stored value or a field
// that holds no container's value. They are listed under any license.
func (ps *PropertyService) ValueBoundsBreaches(rctx request.CTX, groupID string, value *model.PropertyValue, offset, limit int) (int64, []*model.PropertyValue, error) {
	field, err := ps.getPropertyField(store.RequestContextWithMaster(rctx), groupID, value.FieldID)
	if err != nil {
		return 0, nil, fmt.Errorf("ValueBoundsBreaches: %w", err)
	}
	children, _, err := ps.containedValueChildren(rctx, field, value, nil)
	if err != nil || len(children) == 0 {
		return 0, []*model.PropertyValue{}, err
	}
	queries, ranks, err := ps.containedValueQueries(rctx, field, value, children)
	if err != nil {
		return 0, nil, boundsRefusal(err)
	}
	page, err := ps.listBreaches(queries, ranks, offset, limit)
	if err != nil {
		return 0, nil, fmt.Errorf("ValueBoundsBreaches: field %s: %w", field.ID, err)
	}
	visible, err := ps.FilterPropertyValuesForRead(rctx, page.Values)
	if err != nil {
		return 0, nil, fmt.Errorf("ValueBoundsBreaches: %w", err)
	}
	return page.Total, visible, nil
}
