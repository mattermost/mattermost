// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package sqlstore

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	sq "github.com/mattermost/squirrel"
	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

// listingTable is a table reference in the listing query. It is the only value
// the predicates below put into SQL text; everything else is a bound
// parameter. Only the two constants exist, and name rejects any other value.
type listingTable int

const (
	// listingRowTable is the listing row itself.
	listingRowTable listingTable = iota
	// listingChildTable is a field linked to a template row, aliased lf.
	listingChildTable
)

func (t listingTable) name() string {
	switch t {
	case listingRowTable:
		return "PropertyFields"
	case listingChildTable:
		return "lf"
	}
	panic(fmt.Sprintf("unknown listing table %d", int(t)))
}

// The predicates below read a field's stored Attrs, mirroring the webapp's
// getSourceKind, getPropertyFieldSyncSources and getFieldOwners. Each ends in
// IS TRUE so a missing or mistyped key reads as false rather than NULL, which
// would otherwise drop the row from a negated filter.

func attrIsNonEmptyString(table listingTable, key string) sq.Sqlizer {
	attrs := table.name() + ".Attrs"
	return sq.Expr("(jsonb_typeof("+attrs+"->?) = 'string' AND "+attrs+"->>? <> '') IS TRUE", key, key)
}

func ownersIsNonEmpty(table listingTable) sq.Sqlizer {
	attrs := table.name() + ".Attrs"
	return sq.Expr("(jsonb_typeof("+attrs+"->?) = 'array' AND "+attrs+"->? <> '[]'::jsonb) IS TRUE",
		model.PropertyAttrsOwners, model.PropertyAttrsOwners)
}

func ownersHasPlugin(table listingTable) sq.Sqlizer {
	return sq.Expr("("+table.name()+".Attrs->? @> ?::jsonb) IS TRUE",
		model.PropertyAttrsOwners, `[{"type":"`+model.PropertyOwnerTypePlugin+`"}]`)
}

// liveLinkedChild matches a template with a live linked field of the given
// object type, optionally also satisfying extra predicates on that field (lf).
func liveLinkedChild(objectType string, extra ...sq.Sqlizer) sq.Sqlizer {
	cond := sq.And{
		sq.Expr("lf.LinkedFieldID = PropertyFields.ID"),
		sq.Expr("lf.GroupID = PropertyFields.GroupID"),
		sq.Eq{"lf.DeleteAt": 0, "lf.ObjectType": objectType},
	}
	return sq.Expr("EXISTS (SELECT 1 FROM PropertyFields lf WHERE ?)", append(cond, extra...))
}

// rowOwners applies an owners predicate to the field that carries a row's
// owners: a user field's own Attrs, or for a template the live user field
// linked to it. Rows of any other object type have no owners.
func rowOwners(predicate func(table listingTable) sq.Sqlizer) sq.Sqlizer {
	return sq.Or{
		sq.And{sq.Eq{"ObjectType": model.PropertyFieldObjectTypeUser}, predicate(listingRowTable)},
		sq.And{sq.Eq{"ObjectType": model.PropertyFieldObjectTypeTemplate}, liveLinkedChild(model.PropertyFieldObjectTypeUser, predicate(listingChildTable))},
	}
}

func listingSourceCondition(source string) sq.Sqlizer {
	pluginSource := sq.And{
		attrIsNonEmptyString(listingRowTable, model.PropertyAttrsSourcePluginID),
		sq.Expr("(Attrs->? = 'true'::jsonb) IS TRUE", model.PropertyAttrsProtected),
	}

	switch source {
	case model.GlobalAttributeSourcePlugin:
		return sq.Or{pluginSource, rowOwners(ownersHasPlugin)}
	case model.GlobalAttributeSourceManaged:
		// Any owner already covers a plugin owner.
		managed := sq.And{
			sq.Expr("NOT (?)", pluginSource),
			sq.Expr("NOT (?)", rowOwners(ownersIsNonEmpty)),
		}
		for _, syncSource := range model.PropertySyncSources() {
			managed = append(managed, sq.Expr("NOT (?)", attrIsNonEmptyString(listingRowTable, model.PropertySyncSourceAttr(syncSource))))
		}
		return managed
	default:
		return attrIsNonEmptyString(listingRowTable, model.PropertySyncSourceAttr(source))
	}
}

func listingWhere(opts model.GlobalAttributeListingOpts) sq.Sqlizer {
	where := sq.And{
		sq.Eq{"GroupID": opts.GroupID},
		sq.Eq{"DeleteAt": 0},
		sq.Eq{"TargetType": string(model.PropertyFieldTargetLevelSystem)},
		sq.Or{
			sq.Eq{"ObjectType": model.PropertyFieldObjectTypeTemplate},
			sq.And{
				sq.Eq{"ObjectType": opts.AllowedResourceTypes},
				sq.Or{sq.Eq{"LinkedFieldID": nil}, sq.Eq{"LinkedFieldID": ""}},
			},
		},
	}

	if len(opts.ExcludeIDs) > 0 {
		where = append(where, sq.NotEq{"ID": opts.ExcludeIDs})
	}

	if opts.Term != "" {
		pattern := "%" + sanitizeSearchTerm(opts.Term, "*") + "%"
		where = append(where, sq.Or{
			sq.Expr("LOWER(Attrs->>?) LIKE LOWER(?) ESCAPE '*'", model.PropertyFieldAttrDisplayName, pattern),
			sq.Expr("LOWER(Name) LIKE LOWER(?) ESCAPE '*'", pattern),
		})
	}

	if opts.ResourceType != "" {
		// A template is a resource type through its live linked fields, anything
		// else through its own object type.
		where = append(where, sq.Or{
			sq.Eq{"ObjectType": opts.ResourceType},
			sq.And{sq.Eq{"ObjectType": model.PropertyFieldObjectTypeTemplate}, liveLinkedChild(opts.ResourceType)},
		})
	}

	if opts.Source != "" {
		where = append(where, listingSourceCondition(opts.Source))
	}

	return where
}

// listingOrderByClause is the canonical SQL ORDER BY for the Global Attributes
// listing: numeric sort_order ascending (NULLs last), then display name or
// Name case-insensitively, then ID as a stable tie-breaker.
//
// Squirrel treats every '?' as a placeholder; the regex is written without one.
// Callers must pass three args: PropertyFieldAttrSortOrder (twice) and
// PropertyFieldAttrDisplayName.
const listingOrderByClause = "CASE WHEN (Attrs->>?::text) ~ '^(-|)[0-9]+([.][0-9]+){0,1}$' THEN CAST(Attrs->>?::text AS double precision) ELSE NULL END ASC NULLS LAST, LOWER(COALESCE(NULLIF(Attrs->>?, ''), Name)) ASC, ID ASC"

// SearchGlobalAttributeListing returns the Global Attributes listing rows
// matching the filters: every live system-level template in the group plus the
// live system-level fields of an allowed resource type that link to no template.
func (s *SqlPropertyFieldStore) SearchGlobalAttributeListing(rctx request.CTX, opts model.GlobalAttributeListingOpts) ([]*model.PropertyField, error) {
	if err := opts.IsValid(); err != nil {
		return nil, fmt.Errorf("opts is invalid: %w", err)
	}

	// A resource type the caller is not allowed never lists, however the field
	// comes to carry it.
	if opts.ResourceType != "" && !slices.Contains(opts.AllowedResourceTypes, opts.ResourceType) {
		return []*model.PropertyField{}, nil
	}

	db := s.DBXFromContext(rctx.Context())
	builder := s.tableSelectQuery.
		Where(listingWhere(opts)).
		OrderByClause(
			listingOrderByClause,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrDisplayName,
		)

	fields := []*model.PropertyField{}
	if err := db.SelectBuilder(&fields, builder); err != nil {
		return nil, errors.Wrap(err, "property_field_search_global_attribute_listing_query")
	}

	if err := s.hydratePropertyFieldOptions(db, fields); err != nil {
		return nil, errors.Wrap(err, "property_field_search_global_attribute_listing_hydrate_options")
	}

	return fields, nil
}

// GetLiveLinkedFieldsByObjectTypes returns the live fields in the group of the
// given object types that link to any of the given fields. Unlike GetLinkedFields it reads
// the replica and leaves option sets unhydrated, since a read-only listing needs
// only each linked field's object type and Attrs.
func (s *SqlPropertyFieldStore) GetLiveLinkedFieldsByObjectTypes(groupID string, fieldIDs, objectTypes []string) ([]*model.PropertyField, error) {
	if len(fieldIDs) == 0 || len(objectTypes) == 0 {
		return []*model.PropertyField{}, nil
	}

	builder := s.tableSelectQuery.
		Where(sq.Eq{"GroupID": groupID}).
		Where(sq.Eq{"LinkedFieldID": fieldIDs}).
		Where(sq.Eq{"ObjectType": objectTypes}).
		Where(sq.Eq{"DeleteAt": 0})

	fields := []*model.PropertyField{}
	if err := s.GetReplica().SelectBuilder(&fields, builder); err != nil {
		return nil, errors.Wrap(err, "property_field_get_live_linked_fields_by_object_types")
	}
	return fields, nil
}

// GetLiveUserFieldsByNames returns the live system-level user fields in the
// group whose name matches one of the given names, ignoring case.
func (s *SqlPropertyFieldStore) GetLiveUserFieldsByNames(groupID string, names []string) ([]*model.PropertyField, error) {
	if len(names) == 0 {
		return []*model.PropertyField{}, nil
	}

	lowered := make([]string, len(names))
	for i, name := range names {
		lowered[i] = strings.ToLower(name)
	}

	builder := s.tableSelectQuery.
		Where(sq.Eq{"GroupID": groupID}).
		Where(sq.Eq{"ObjectType": model.PropertyFieldObjectTypeUser}).
		Where(sq.Eq{"TargetType": string(model.PropertyFieldTargetLevelSystem)}).
		Where(sq.Eq{"DeleteAt": 0}).
		Where(sq.Eq{"LOWER(Name)": lowered})

	db := s.GetReplica()
	fields := []*model.PropertyField{}
	if err := db.SelectBuilder(&fields, builder); err != nil {
		return nil, errors.Wrap(err, "property_field_get_live_user_fields_by_names")
	}
	if err := s.hydratePropertyFieldOptions(db, fields); err != nil {
		return nil, errors.Wrap(err, "property_field_get_live_user_fields_by_names_hydrate_options")
	}
	return fields, nil
}

// SetGlobalAttributeSortOrders persists listing order as attrs.sort_order.
// See PropertyFieldStore.SetGlobalAttributeSortOrders.
func (s *SqlPropertyFieldStore) SetGlobalAttributeSortOrders(groupID string, orderedIDs []string, opts model.GlobalAttributeListingOpts) (err error) {
	if len(orderedIDs) == 0 {
		return nil
	}

	transaction, err := s.GetMaster().Begin()
	if err != nil {
		return errors.Wrap(err, "property_field_set_global_attribute_sort_orders_begin")
	}
	defer finalizeTransactionX(transaction, &err)

	if err = s.setGlobalAttributeSortOrdersTx(transaction, groupID, orderedIDs, opts); err != nil {
		return err
	}

	if err = transaction.Commit(); err != nil {
		return errors.Wrap(err, "property_field_set_global_attribute_sort_orders_commit")
	}
	return nil
}

func (s *SqlPropertyFieldStore) setGlobalAttributeSortOrdersTx(tx *sqlxTxWrapper, groupID string, orderedIDs []string, opts model.GlobalAttributeListingOpts) error {
	// Serialize with concurrent creates in the same group by locking the group
	// row first. Both paths take this lock before the row-level locks, so the
	// two cannot deadlock.
	if err := s.lockPropertyGroupTx(tx, groupID); err != nil {
		return err
	}

	// Verify the permutation inside the transaction so a row created between
	// the caller's pre-check and this lock is caught as a 409 instead of
	// silently landing outside the saved order.
	var currentIDs []string
	if err := tx.SelectBuilder(&currentIDs, s.getQueryBuilder().
		Select("ID").
		From("PropertyFields").
		Where(listingWhere(opts)).
		OrderBy("ID ASC")); err != nil {
		return errors.Wrap(err, "property_field_reorder_listing_permutation_check")
	}
	if !listingIDsArePermutation(currentIDs, orderedIDs) {
		return store.ErrGlobalAttributeListingChanged
	}

	// Lock the rows in ID order so a concurrent reorder cannot deadlock with a
	// concurrent delete that also takes row locks.
	if err := s.lockPropertyFieldIDsTx(tx, groupID, orderedIDs); err != nil {
		return err
	}
	for i, id := range orderedIDs {
		if err := s.setOneGlobalAttributeSortOrderTx(tx, groupID, id, float64(i)); err != nil {
			return err
		}
	}

	// Keep hidden rows (outside opts but within the full listing universe) dense
	// and after the submitted order so they don't collide with visible rows when
	// a flag or licence makes them visible again.
	hiddenFilter := sq.Sqlizer(listingWhere(model.GlobalAttributeListingOpts{
		GroupID:              groupID,
		AllowedResourceTypes: listingCreateResourceTypes,
	}))
	if len(orderedIDs) > 0 {
		hiddenFilter = sq.And{hiddenFilter, sq.NotEq{"ID": orderedIDs}}
	}
	var hiddenIDs []string
	if err := tx.SelectBuilder(&hiddenIDs, s.getQueryBuilder().
		Select("ID").
		From("PropertyFields").
		Where(hiddenFilter).
		OrderByClause(
			listingOrderByClause,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrDisplayName,
		)); err != nil {
		return errors.Wrap(err, "property_field_reorder_listing_hidden_rows")
	}
	for i, id := range hiddenIDs {
		if err := s.setOneGlobalAttributeSortOrderTx(tx, groupID, id, float64(len(orderedIDs)+i)); err != nil {
			if !errors.Is(err, store.ErrGlobalAttributeListingChanged) {
				return err
			}
			// Hidden row was deleted concurrently; skip it.
		}
	}
	return nil
}

// listingIDsArePermutation reports whether current and submitted contain
// exactly the same IDs (order-independent, no duplicates).
func listingIDsArePermutation(current, submitted []string) bool {
	if len(current) != len(submitted) {
		return false
	}
	have := make(map[string]struct{}, len(current))
	for _, id := range current {
		have[id] = struct{}{}
	}
	for _, id := range submitted {
		if _, ok := have[id]; !ok {
			return false
		}
		delete(have, id)
	}
	return len(have) == 0
}

// lockPropertyGroupTx takes a row-level lock on the PropertyGroups row for
// groupID, serializing all callers that need a consistent view of the listing
// for that group (create + reorder). ErrNoRows means the group does not exist;
// callers that need it to exist must check separately.
func (s *SqlPropertyFieldStore) lockPropertyGroupTx(tx *sqlxTxWrapper, groupID string) error {
	var id string
	err := tx.GetBuilder(&id, s.getQueryBuilder().
		Select("ID").
		From("PropertyGroups").
		Where(sq.Eq{"ID": groupID}).
		Suffix("FOR UPDATE"))
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return errors.Wrap(err, "property_field_lock_group_for_update")
	}
	return nil
}

func (s *SqlPropertyFieldStore) lockPropertyFieldIDsTx(tx *sqlxTxWrapper, groupID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var locked []string
	builder := s.getQueryBuilder().
		Select("ID").
		From("PropertyFields").
		Where(sq.Eq{"GroupID": groupID, "ID": ids, "DeleteAt": 0}).
		OrderBy("ID ASC").
		Suffix("FOR UPDATE")
	if err := tx.SelectBuilder(&locked, builder); err != nil {
		return errors.Wrap(err, "property_field_lock_ids_for_update")
	}
	return nil
}

func (s *SqlPropertyFieldStore) setOneGlobalAttributeSortOrderTx(tx *sqlxTxWrapper, groupID, id string, value float64) error {
	now := model.GetMillis()
	builder := s.getQueryBuilder().
		Update("PropertyFields").
		// Attrs can be SQL NULL or a JSON scalar. jsonb_set only accepts an object.
		Set("Attrs", sq.Expr("jsonb_set(CASE WHEN jsonb_typeof(Attrs) = 'object' THEN Attrs ELSE '{}'::jsonb END, '{sort_order}', to_jsonb(?::numeric), true)", value)).
		Set("UpdateAt", sq.Expr("GREATEST(?::bigint, UpdateAt + 1)", now)).
		Where(sq.Eq{"GroupID": groupID, "id": id, "DeleteAt": 0})
	result, execErr := tx.ExecBuilder(builder)
	if execErr != nil {
		return errors.Wrap(execErr, "property_field_set_global_attribute_sort_orders_update")
	}
	affected, affErr := result.RowsAffected()
	if affErr != nil {
		return errors.Wrap(affErr, "property_field_set_global_attribute_sort_orders_rows")
	}
	if affected != 1 {
		return store.ErrGlobalAttributeListingChanged
	}
	return nil
}

// listingCreateResourceTypes is the densify universe for a create: every
// resource type the listing can ever include. Feature-flag gating belongs to
// search, not to the write that keeps sort_order dense.
var listingCreateResourceTypes = []string{
	model.PropertyFieldObjectTypeUser,
	model.PropertyFieldObjectTypeChannel,
	model.PropertyFieldObjectTypePost,
}

func isGlobalAttributeListingCreate(field *model.PropertyField) bool {
	if field.TargetType != string(model.PropertyFieldTargetLevelSystem) {
		return false
	}
	switch field.ObjectType {
	case model.PropertyFieldObjectTypeTemplate:
		return true
	case model.PropertyFieldObjectTypeUser, model.PropertyFieldObjectTypeChannel, model.PropertyFieldObjectTypePost:
		return field.LinkedFieldID == nil || *field.LinkedFieldID == ""
	default:
		return false
	}
}

func listingSortOrderValue(attrs model.StringInterface) (float64, bool) {
	if attrs == nil {
		return 0, false
	}
	raw, ok := attrs[model.PropertyFieldAttrSortOrder]
	if !ok || raw == nil {
		return 0, false
	}
	switch v := raw.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// assignListingSortOrderOnCreate densifies any missing listing sort_order values
// from the current server order (under row locks) and sets field.Attrs.sort_order
// to the next append index. Runs inside the create transaction so a failed
// create rolls the densify back and concurrent reorders serialize on the locks.
func (s *SqlPropertyFieldStore) assignListingSortOrderOnCreate(tx *sqlxTxWrapper, field *model.PropertyField) error {
	if !isGlobalAttributeListingCreate(field) {
		return nil
	}

	var groupName string
	if err := tx.GetBuilder(&groupName, s.getQueryBuilder().
		Select("Name").
		From("PropertyGroups").
		Where(sq.Eq{"ID": field.GroupID})); err != nil {
		// Listing fixtures and non-group callers use opaque IDs; only the
		// access_control group gets listing sort_order on create.
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return errors.Wrap(err, "property_field_create_listing_sort_order_group")
	}
	if groupName != model.AccessControlPropertyGroupName {
		return nil
	}

	// Serialize with concurrent creates and reorders by locking the group row
	// first. Both paths take this lock before any row-level locks.
	if err := s.lockPropertyGroupTx(tx, field.GroupID); err != nil {
		return err
	}

	opts := model.GlobalAttributeListingOpts{
		GroupID:              field.GroupID,
		AllowedResourceTypes: listingCreateResourceTypes,
	}
	// Lock existing listing rows in ID order — canonical for both create and
	// reorder, preventing deadlock with concurrent deletes.
	var ids []string
	if err := tx.SelectBuilder(&ids, s.getQueryBuilder().
		Select("ID").
		From("PropertyFields").
		Where(listingWhere(opts)).
		OrderBy("ID ASC").
		Suffix("FOR UPDATE")); err != nil {
		return errors.Wrap(err, "property_field_create_listing_sort_order_lock")
	}

	// Re-select the same (now locked) rows in listing SQL order so gap-filling
	// uses the DB collation, not Go byte order. This matches the order admins
	// see and prevents a spurious reshuffle on first create after upgrade.
	var fields []*model.PropertyField
	if err := tx.SelectBuilder(&fields, s.tableSelectQuery.
		Where(listingWhere(opts)).
		OrderByClause(
			listingOrderByClause,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrSortOrder,
			model.PropertyFieldAttrDisplayName,
		)); err != nil {
		return errors.Wrap(err, "property_field_create_listing_sort_order_order")
	}

	max := float64(-1)
	for _, existing := range fields {
		if v, ok := listingSortOrderValue(existing.Attrs); ok && v > max {
			max = v
		}
	}

	// Fill only rows that still lack sort_order, in current listing order, so a
	// concurrent admin reorder of numbered rows is not rewritten from a create.
	next := max + 1
	for _, existing := range fields {
		if _, ok := listingSortOrderValue(existing.Attrs); ok {
			continue
		}
		if err := s.setOneGlobalAttributeSortOrderTx(tx, field.GroupID, existing.ID, next); err != nil {
			return err
		}
		next++
	}

	// Only assign when the caller did not provide a numeric sort_order. This
	// preserves an explicit position from the CPA create path and from any
	// caller that fills sort_order itself.
	if _, ok := listingSortOrderValue(field.Attrs); !ok {
		if field.Attrs == nil {
			field.Attrs = model.StringInterface{}
		}
		field.Attrs[model.PropertyFieldAttrSortOrder] = next
	}
	return nil
}
