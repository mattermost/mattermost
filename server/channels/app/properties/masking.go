// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/pkg/errors"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
)

// A field is masked when it carries a permissions.masking object at all --
// even an empty one. What masking applies to a field, and where the caller's
// holdings are read from, is resolved here; matching a caller against it is
// elsewhere in this package, and filtering a read on the answer is elsewhere
// still.
//
// Masking is declared where the scheme lives, not on every field that shares
// it: only a template or a field with no LinkedFieldID may carry a masking
// object. A field linked to a template inherits the template's object whole
// -- including its except list -- and any masking of its own is ignored
// rather than merged, so a stray one (from a direct store write, or a data
// migration that has not caught up) can never widen what a linked field's own
// masking would have narrowed. The resolution is therefore flat: a linked
// field's masking is its template's, and any other field's is its own.
//
// Holdings resolve the same way: a template's own mask_by_field_id, if it
// sets one, names the field a caller's holdings live on; if it sets none, the
// holdings live on the field being read itself -- not on the template that
// was consulted for the masking object, when the two differ.

// fieldMasking is the resolved masking answer for one field: the masking
// object that applies (nil when the field is not masked) and the ID of the
// field the caller's holdings are read from.
//
// holdingsListDiffers is set for a masked rank or graph field whose holdings
// field reads a different option list than the field does: ranks are
// comparable only within one list, and option IDs repeat across fields (an
// unlinked copy keeps its template's IDs), so matching IDs proves nothing.
// Such a field shows its caller no options and no values.
type fieldMasking struct {
	masking             *model.Masking
	holdingsFieldID     string
	holdingsListDiffers bool
}

// maskingContext memoizes, within one hook call that reads or writes several
// values on one field, what the masking filters need more than once: the
// fieldMasking resolution above and the caller's holdings on whatever field
// mask_by_field_id names. A batch read or write of 50 values on one field
// must not load the template or search the caller's holdings 50 times.
// A resolution that failed is remembered as well, so a batch on a field whose
// template cannot be read does not retry the read once per value.
//
// existingValues holds a row a delete path already loaded and handed in via
// primeStoredValue, so the visibility check does not read it a second time.
//
// templateSyncs holds lateLinkedSyncAllows's answer to whether a template is
// synced from a sync caller's source, which it would otherwise read from the
// template once per value: a sync run reads every user's values on the fields
// it maps.
type maskingContext struct {
	fieldMasking      map[string]fieldMasking
	fieldMaskingErrs  map[string]error
	holdingsValues    map[string][]*model.PropertyValue
	holdingsOptionIDs map[string]map[string]struct{}
	optionRanks       map[string]map[string]*int64
	existingValues    map[[2]string]*model.PropertyValue
	templateSyncs     map[[2]string]bool
}

// newMaskingContext returns an empty maskingContext, built once per hook call
// that reads values or options through the masking filter, or writes to a
// field masking may refuse.
func newMaskingContext() maskingContext {
	return maskingContext{
		fieldMasking:      make(map[string]fieldMasking),
		fieldMaskingErrs:  make(map[string]error),
		holdingsValues:    make(map[string][]*model.PropertyValue),
		holdingsOptionIDs: make(map[string]map[string]struct{}),
		optionRanks:       make(map[string]map[string]*int64),
		existingValues:    make(map[[2]string]*model.PropertyValue),
		templateSyncs:     make(map[[2]string]bool),
	}
}

// maskingContextKey is the request-context key a maskingContext travels
// under. Unexported so nothing outside this file can plant or read one.
type maskingContextKey struct{}

// withMaskingContext returns rctx carrying c, so every hook call made through
// it -- however many, across however many pages of a listing -- shares the
// one resolution rather than each building its own. The one caller of this is
// GetFieldOptions, which is the one read path where a single logical read
// invokes the hook more than once.
func withMaskingContext(rctx request.CTX, c maskingContext) request.CTX {
	return rctx.WithContext(context.WithValue(rctx.Context(), maskingContextKey{}, c))
}

// maskingContextFromRequest returns the maskingContext carried on rctx, or a
// fresh standalone one when none is attached. Every hook call outside
// GetFieldOptions's listing loop takes this fallback, and behaves exactly as
// it would if this mechanism did not exist.
func maskingContextFromRequest(rctx request.CTX) maskingContext {
	if c, ok := rctx.Context().Value(maskingContextKey{}).(maskingContext); ok {
		return c
	}
	return newMaskingContext()
}

// resolve returns the masking that applies to field and where its holdings
// live, computing it once per field ID for the lifetime of the
// maskingContext. A failure is computed once too, and returned again for
// every later call on the same field.
func (c maskingContext) resolve(h *AccessControlHook, rctx request.CTX, field *model.PropertyField) (fieldMasking, error) {
	if fm, ok := c.fieldMasking[field.ID]; ok {
		return fm, nil
	}
	if err, ok := c.fieldMaskingErrs[field.ID]; ok {
		return fieldMasking{}, err
	}
	fm, err := h.resolveFieldMasking(rctx, field)
	if err != nil {
		c.fieldMaskingErrs[field.ID] = err
		return fieldMasking{}, err
	}
	c.fieldMasking[field.ID] = fm
	return fm, nil
}

// isDefinitionSync is PropertyService.isDefinitionSync, reading a linked
// field's template once per template and sync source for the lifetime of this
// maskingContext. A field synced itself, or not linked, needs no template, so
// it is answered directly.
func (c maskingContext) isDefinitionSync(rctx request.CTX, ps *PropertyService, field *model.PropertyField, callerID string) bool {
	if model.IsPropertyFieldSynced(field) || field.LinkSourceID() == "" {
		return ps.isDefinitionSync(rctx, field, callerID)
	}
	key := [2]string{field.LinkSourceID(), model.PropertySyncSourceForCallerID(callerID)}
	if synced, ok := c.templateSyncs[key]; ok {
		return synced
	}
	synced := ps.isDefinitionSync(rctx, field, callerID)
	c.templateSyncs[key] = synced
	return synced
}

// callerValuesForHoldings returns the caller's raw values on holdingsFieldID,
// searching the store once per holdings field ID for the lifetime of this
// maskingContext -- every field masked against the same holdings field shares
// one search rather than issuing its own.
func (c maskingContext) callerValuesForHoldings(rctx request.CTX, h *AccessControlHook, groupID, holdingsFieldID, callerID string) ([]*model.PropertyValue, error) {
	if values, ok := c.holdingsValues[holdingsFieldID]; ok {
		return values, nil
	}
	values, err := h.getCallerValuesForField(rctx, groupID, holdingsFieldID, callerID)
	if err != nil {
		return nil, err
	}
	c.holdingsValues[holdingsFieldID] = values
	return values, nil
}

// callerOptionIDsForHoldings returns the option IDs the caller holds on
// holdingsFieldID, parsed with fieldType -- the type of the field being read,
// which the holdings field is guaranteed to share with it. Memoized
// separately from callerValuesForHoldings, per holdings field ID.
func (c maskingContext) callerOptionIDsForHoldings(rctx request.CTX, h *AccessControlHook, groupID, holdingsFieldID, callerID string, fieldType model.PropertyFieldType) (map[string]struct{}, error) {
	if ids, ok := c.holdingsOptionIDs[holdingsFieldID]; ok {
		return ids, nil
	}
	ids, err := h.getCallerOptionIDsForField(rctx, groupID, holdingsFieldID, callerID, fieldType)
	if err != nil {
		return nil, err
	}
	c.holdingsOptionIDs[holdingsFieldID] = ids
	return ids, nil
}

// ranksFor returns the rank of each of ids that field's option list ranks,
// asking the store only about IDs not asked about before on this field. An ID
// the store left out (unranked, deleted, not on the list) is remembered as
// having no rank, so a batch of values holding one does not query again. A
// failed read caches nothing.
func (c maskingContext) ranksFor(h *AccessControlHook, field *model.PropertyField, ids []string) (map[string]int64, error) {
	known := c.optionRanks[field.ID]
	if known == nil {
		known = make(map[string]*int64)
		c.optionRanks[field.ID] = known
	}
	var missing []string
	for _, id := range ids {
		if _, ok := known[id]; !ok && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		fetched, err := h.propertyService.fieldStore.GetOptionRanks(field, missing)
		if err != nil {
			return nil, errors.Wrap(err, "failed to read the ranks of a rank property field's options")
		}
		for _, id := range missing {
			if rank, ok := fetched[id]; ok {
				known[id] = &rank
			} else {
				known[id] = nil
			}
		}
	}

	ranks := make(map[string]int64, len(ids))
	for _, id := range ids {
		if rank := known[id]; rank != nil {
			ranks[id] = *rank
		}
	}
	return ranks, nil
}

// resolveFieldMasking answers what masks field and where the caller's
// holdings for it are read from. An unmasked field resolves to a zero
// fieldMasking (masking is nil).
func (h *AccessControlHook) resolveFieldMasking(rctx request.CTX, field *model.PropertyField) (fieldMasking, error) {
	target := field
	if field.LinkedFieldID != nil && *field.LinkedFieldID != "" {
		template, err := h.propertyService.getPropertyField(rctx, field.GroupID, *field.LinkedFieldID)
		if err != nil {
			return fieldMasking{}, errors.Wrapf(err, "failed to resolve masking template %q for field %q", *field.LinkedFieldID, field.ID)
		}
		// The field's own masking, if it has one, was rejected on save and is
		// ignored here rather than merged -- only the template's applies.
		target = template
	}

	if target.Permissions == nil || target.Permissions.Masking == nil {
		return fieldMasking{}, nil
	}

	masking := target.Permissions.Masking
	fm := fieldMasking{masking: masking, holdingsFieldID: holdingsFieldIDFor(field, masking)}

	if (field.Type == model.PropertyFieldTypeRank || field.Type == model.PropertyFieldTypeGraph) && fm.holdingsFieldID != field.ID {
		holdings, err := h.propertyService.getPropertyField(rctx, field.GroupID, fm.holdingsFieldID)
		if err != nil {
			return fieldMasking{}, errors.Wrapf(err, "failed to resolve holdings field %q for field %q", fm.holdingsFieldID, field.ID)
		}
		fm.holdingsListDiffers = !ReadsOptionList(holdings, target.ID)
	}
	return fm, nil
}

// MasksValues reports whether masking narrows what the caller on rctx is shown of field's values:
// the masking that applies to field (its template's, for a linked field) exists and doesn't exempt
// the caller. It answers as applyValueReadAccessControl filters: a field with no Permissions, or in a
// group the hook doesn't enforce, is shown whole. An error means it couldn't be established.
func (h *AccessControlHook) MasksValues(rctx request.CTX, field *model.PropertyField) (bool, error) {
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil || !enforced || field.Permissions == nil {
		return false, err
	}
	fm, err := h.resolveFieldMasking(rctx, field)
	if err != nil {
		return false, err
	}
	return fm.masking != nil && !h.exempt(rctx, fm.masking.Except, h.extractCallerID(rctx)), nil
}

// ReadsOptionList reports whether holdings is live and reads the option list
// owned by listOwnerID: it is that field, or linked to it (a linked field reads
// its template's list, any other field its own). A deleted holdings field, or one
// unlinked from the template, does not read its list. The service refuses both
// while the masking names the field, but the store does not re-check the masking
// when the holdings field changes.
func ReadsOptionList(holdings *model.PropertyField, listOwnerID string) bool {
	return holdings.DeleteAt == 0 && (holdings.ID == listOwnerID || holdings.LinkSourceID() == listOwnerID)
}

// holdingsFieldIDFor returns the field ID whose values masking treats as the
// caller's holdings: the field masking.MaskByFieldID names when set, else field
// itself -- an unset mask_by_field_id means holdings live on the field being read,
// never on the template consulted for the masking object. Shared by
// resolveFieldMasking (the read filter) and refuseSelfWritableHoldings (the write
// gate) so the two cannot drift.
func holdingsFieldIDFor(field *model.PropertyField, masking *model.Masking) string {
	if masking.MaskByFieldID != "" {
		return masking.MaskByFieldID
	}
	return field.ID
}

// exempt reports whether callerID is named in except. Exemption is explicit
// -- holding a grant confers none -- so this only ever matches an identity
// except actually lists, and skips the masking filter alone: the permission
// gate still runs regardless of the answer. It is also scope-blind: an
// except entry (model.Identity) names an identity and nothing else, so
// there is no scope to compare it against.
//
// A machine caller matches the identity callerOwnerIdentity reports for it,
// mirroring how permissionsGrantAllows resolves a machine's identity. A human
// caller matches a user entry naming their ID, or a role entry naming a role
// they hold -- asking the injected roleLister only when except actually
// carries a role entry, the same guard propertyGrantForHuman uses so an
// ordinary masked field pays no store read. A nil roleLister, or one that
// resolves no roles, matches no role entry.
//
// An empty callerID is never exempt. model.CallerIDLocalAdmin is not a
// machine and not a real user ID, so it is only exempt when except names it
// explicitly as a user entry -- masking does not inherit the ladder's
// local-admin bypass.
func (h *AccessControlHook) exempt(rctx request.CTX, except []model.Identity, callerID string) bool {
	if callerID == "" || len(except) == 0 {
		return false
	}

	if isMachineCaller(h.pluginChecker, callerID) {
		ownerID, ownerType, _ := callerOwnerIdentity(callerID, "")
		for _, id := range except {
			if id.Type == ownerType && id.ID == ownerID {
				return true
			}
		}
		return false
	}

	for _, id := range except {
		if id.Type == model.PropertyOwnerTypeUser && id.ID == callerID {
			return true
		}
	}

	hasRoleEntry := false
	for _, id := range except {
		if id.Type == model.PropertyOwnerTypeRole {
			hasRoleEntry = true
			break
		}
	}
	if !hasRoleEntry || h.roleLister == nil {
		return false
	}
	for _, role := range h.roleLister(rctx, callerID) {
		for _, id := range except {
			if id.Type == model.PropertyOwnerTypeRole && id.ID == role {
				return true
			}
		}
	}
	return false
}

// maskValue returns what callerID may see of value, given the masking fm
// already resolved for the field it belongs to: the value as stored when it
// overlaps what the caller holds, nil when it does not, and an error when
// what the caller may see could not be established at all -- a nil value and
// a nil error both mean "the caller holds none of this", so a caller of
// maskValue must not treat a non-nil error the same way. One rule per field
// type, and never a clamp, approximation or placeholder -- callers get part
// of the truth or none of it.
//
// This runs only on the branch permissionsAllows already admitted; a caller
// the gate refused never reaches it, and masking can only narrow that answer
// further, never grant a read the gate denied.
func (h *AccessControlHook) maskValue(rctx request.CTX, c maskingContext, field *model.PropertyField, fm fieldMasking, value *model.PropertyValue, callerID string) (*model.PropertyValue, error) {
	switch field.Type {
	case model.PropertyFieldTypeSelect, model.PropertyFieldTypeMultiselect, model.PropertyFieldTypeRank, model.PropertyFieldTypeGraph:
		return h.maskOptionValue(rctx, c, field, fm, value, callerID)
	default:
		return h.maskScalarValue(rctx, c, field, fm, value, callerID)
	}
}

// logMaskingFailure records that a masking filter could not establish what a
// caller may see of value, so the nil it returns is read in the log as "we
// don't know" rather than as the ordinary, expected "the caller holds
// nothing" -- the two look identical to the caller but must not look
// identical to whoever reads the log. Never logs the value itself or the
// caller's holdings; that is exactly what masking exists to withhold. Called
// only from the read path that hides the value on this error
// (applyValueReadAccessControl), whether the field's masking could not be
// resolved or the value's filter failed; the write path that refuses on this
// error reports it as a failure instead, so it has no log line of its own.
func logMaskingFailure(rctx request.CTX, field *model.PropertyField, value *model.PropertyValue, err error) {
	rctx.Logger().Error(
		"Hiding a masked property value because what the caller may see of it could not be established",
		mlog.String("field_id", field.ID),
		mlog.String("value_id", value.ID),
		mlog.Err(err),
	)
}

// maskOptionValue answers select, multiselect, rank and graph alike: the
// value the caller may see is the value's own option IDs narrowed to the
// ones visibleOptionIDs reports true for -- the same rule the two option-list
// filters (maskFieldOptions, filterMaskedOptionPage) use. A rank value is
// returned whole or not at all, never replaced by a lower option.
// select and rank hold at most one option, so the narrowed set has at most
// one element; multiselect's and graph's may have several. A caller holding
// nothing, or a narrowed set of none, sees nothing -- reported as (nil, nil),
// the same as a genuine empty overlap; an error return means visibility could
// not be established at all, which the caller must not treat the same way.
func (h *AccessControlHook) maskOptionValue(rctx request.CTX, c maskingContext, field *model.PropertyField, fm fieldMasking, value *model.PropertyValue, callerID string) (*model.PropertyValue, error) {
	targetOptionIDs, err := extractOptionIDsFromValue(field.Type, value.Value)
	if err != nil {
		return nil, err
	}
	if len(targetOptionIDs) == 0 {
		return nil, nil
	}

	candidateIDs := slices.Collect(maps.Keys(targetOptionIDs))
	visible, err := c.visibleOptionIDs(h, rctx, field, fm, candidateIDs, callerID)
	if err != nil {
		return nil, err
	}

	intersection := make([]string, 0, len(candidateIDs))
	for _, id := range candidateIDs {
		if visible[id] {
			intersection = append(intersection, id)
		}
	}
	if len(intersection) == 0 {
		return nil, nil
	}
	// Sorted so a multiselect or graph value's options come back in the same
	// order on every read -- they are built by ranging over a map, which
	// promises none.
	slices.Sort(intersection)

	// select and rank are select-shaped: exactly one option, so intersection
	// has at most one element and it is marshaled bare; multiselect's and
	// graph's may have several and are marshaled as the list.
	toMarshal := any(intersection[0])
	if field.Type == model.PropertyFieldTypeMultiselect || field.Type == model.PropertyFieldTypeGraph {
		toMarshal = intersection
	}

	jsonValue, marshalErr := json.Marshal(toMarshal)
	if marshalErr != nil {
		return nil, marshalErr
	}
	filtered := *value
	filtered.Value = jsonValue
	return &filtered, nil
}

// visibleOptionIDs answers, for a field already known to carry masking, which
// of candidateOptionIDs callerID may see: those OptionsCoveredBy reports
// covered by the options the caller holds on the holdings field (rank order for
// rank, ancestry for graph, exact membership for select and multiselect). A
// caller holding nothing sees nothing, without asking.
func (c maskingContext) visibleOptionIDs(h *AccessControlHook, rctx request.CTX, field *model.PropertyField, fm fieldMasking, candidateOptionIDs []string, callerID string) (map[string]bool, error) {
	if fm.holdingsListDiffers {
		return map[string]bool{}, nil
	}
	callerOptionIDs, err := c.callerOptionIDsForHoldings(rctx, h, field.GroupID, fm.holdingsFieldID, callerID, field.Type)
	if err != nil {
		return nil, err
	}
	if len(callerOptionIDs) == 0 {
		return map[string]bool{}, nil
	}

	heldIDs := slices.Collect(maps.Keys(callerOptionIDs))
	if field.Type == model.PropertyFieldTypeRank {
		if len(candidateOptionIDs) == 0 {
			return map[string]bool{}, nil
		}
		ranks, err := c.ranksFor(h, field, slices.Concat(candidateOptionIDs, heldIDs))
		if err != nil {
			return nil, err
		}
		return rankCovered(ranks, candidateOptionIDs, heldIDs), nil
	}
	return h.propertyService.OptionsCoveredBy(rctx, field, candidateOptionIDs, heldIDs)
}

// maskFieldOptions filters field's inline option list to what callerID may
// see, by the same coverage rule as value reads.
//
// This runs only on the branch permissionsAllows already admitted for
// option.read; a caller the gate refused never reaches it.
func (h *AccessControlHook) maskFieldOptions(rctx request.CTX, c maskingContext, field *model.PropertyField, fm fieldMasking, callerID string) *model.PropertyField {
	if !field.Type.SupportsOptions() {
		return field
	}

	// Options withheld: the read left the list out because the field has more
	// than model.PropertyFieldMaxHydratedOptions of them, so there is nothing
	// to intersect the caller's holdings against. Hide the lot — returning the
	// field as-is would hand an unentitled caller the option count, which on a
	// masked field is itself controlled information.
	if model.PropertyFieldOptionsOmitted(field.Attrs) {
		return h.hiddenOptionsFieldCopy(field)
	}

	if field.Attrs == nil {
		return field
	}
	optionsArr, ok := field.Attrs[model.PropertyFieldAttributeOptions]
	if !ok {
		return field
	}
	optionsSlice, ok := optionsArr.([]any)
	if !ok {
		return field
	}

	visible, err := c.visibleOptionIDs(h, rctx, field, fm, extractOptionIDList(optionsSlice), callerID)
	if err != nil {
		rctx.Logger().Error(
			"Hiding a masked property field's options because which of them the caller may see could not be established",
			mlog.String("field_id", field.ID),
			mlog.Err(err),
		)
		return h.hiddenOptionsFieldCopy(field)
	}

	filteredOptions := []any{}
	for _, opt := range optionsSlice {
		optMap, ok := opt.(map[string]any)
		if !ok {
			continue
		}
		optID, ok := optMap["id"].(string)
		if !ok {
			continue
		}
		if visible[optID] {
			filteredOptions = append(filteredOptions, opt)
		}
	}

	filteredField := h.copyPropertyField(field)
	filteredField.Attrs[model.PropertyFieldAttributeOptions] = filteredOptions
	return filteredField
}

// filterMaskedOptionPage judges only this page so the work stays bounded by
// page size; building the caller's full reach would walk the whole hierarchy.
//
// A resolution failure is returned as an error rather than answered with an
// empty page: every other masking path hides because it has nowhere to put a
// failure, but a listing does, and an empty page here would be
// indistinguishable from a field with no options -- exactly the confusion
// the option rows exist to prevent.
func (h *AccessControlHook) filterMaskedOptionPage(rctx request.CTX, c maskingContext, field *model.PropertyField, fm fieldMasking, options []*model.PropertyFieldOption, callerID string) ([]*model.PropertyFieldOption, error) {
	if len(options) == 0 {
		return []*model.PropertyFieldOption{}, nil
	}

	pageIDs := make([]string, 0, len(options))
	for _, option := range options {
		pageIDs = append(pageIDs, option.ID)
	}

	visible, err := c.visibleOptionIDs(h, rctx, field, fm, pageIDs, callerID)
	if err != nil {
		return nil, fmt.Errorf("failed to establish which of field %s's options the caller may see: %w", field.ID, err)
	}

	shown := []*model.PropertyFieldOption{}
	for _, option := range options {
		if !visible[option.ID] {
			continue
		}
		// A parent is above the kept option, so reporting it would name
		// something masking withholds. Clearing Parents means "not reported",
		// not "this is a root".
		copied := *option
		copied.Parents = nil
		shown = append(shown, &copied)
	}
	return shown, nil
}

// maskScalarValue applies binary masking to a non-option field's value: the
// value as stored when it equals one of the caller's own stored values on the
// holdings field (compared as stored bytes), nil otherwise -- and an error
// when the caller's holdings could not be searched, which is not the same
// answer as nil and must not be read as one. Caller and target may
// legitimately store nothing, in which case the value is hidden.
func (h *AccessControlHook) maskScalarValue(rctx request.CTX, c maskingContext, field *model.PropertyField, fm fieldMasking, value *model.PropertyValue, callerID string) (*model.PropertyValue, error) {
	if value == nil || len(value.Value) == 0 {
		return nil, nil
	}

	callerValues, err := c.callerValuesForHoldings(rctx, h, field.GroupID, fm.holdingsFieldID, callerID)
	if err != nil {
		return nil, err
	}
	if len(callerValues) == 0 {
		return nil, nil
	}

	for _, cv := range callerValues {
		if bytes.Equal(cv.Value, value.Value) {
			filtered := *value
			return &filtered, nil
		}
	}
	return nil, nil
}

// storedValue returns the value currently stored at (fieldID, targetID), nil
// when there is none. The row comes from the cache when a delete path
// primed it with primeStoredValue, and from the store otherwise. An empty
// targetID never has a single row to load, so it short-circuits to nothing
// stored.
func (c maskingContext) storedValue(rctx request.CTX, h *AccessControlHook, groupID, fieldID, targetID string) (*model.PropertyValue, error) {
	if targetID == "" {
		return nil, nil
	}
	key := [2]string{fieldID, targetID}
	if v, ok := c.existingValues[key]; ok {
		return v, nil
	}
	values, err := h.propertyService.searchPropertyValues(rctx, groupID, model.PropertyValueSearchOpts{
		FieldID:   fieldID,
		TargetIDs: []string{targetID},
		PerPage:   1,
	})
	if err != nil {
		return nil, err
	}
	var v *model.PropertyValue
	if len(values) > 0 {
		v = values[0]
	}
	return v, nil
}

// primeStoredValue seeds storedValue's cache with a row the caller already
// has in hand, so a delete path that loaded the value to find its field does
// not pay a second read for the same lookup.
func (c maskingContext) primeStoredValue(fieldID, targetID string, value *model.PropertyValue) {
	if targetID == "" {
		return
	}
	c.existingValues[[2]string{fieldID, targetID}] = value
}

// checkValueWriteVisibility refuses a write to a masked field when the
// caller cannot see the whole of what is already stored at valueTargetID.
// Masking narrows what a read returns without touching what a write
// replaces, so without this a caller shown only part of a value could
// destroy the rest of it by editing and saving back what little they were
// shown. Reuses maskValue itself rather than a second set of per-type
// overlap rules, so the rule holds for every field type the same way the
// read filter already does.
//
// maskValue answers "cannot see" and "could not establish what they see"
// both with a nil value, which are not the same situation: the first is
// ErrAccessDenied, ordinary and fail-closed exactly like the read path; the
// second is a store or parse failure that gets no fairer a hearing by being
// told to the caller as a refusal, and a client has no reason to retry a
// refusal the way it would retry a server error. So that second case is
// returned wrapped for context and never folded into ErrAccessDenied.
//
// Runs only once the permission decision has already admitted the write; it
// can only refuse a write the gate would otherwise allow, never grant one it
// denied.
func (h *AccessControlHook) checkValueWriteVisibility(rctx request.CTX, mc maskingContext, field *model.PropertyField, callerID, valueTargetID string) error {
	fm, err := mc.resolve(h, rctx, field)
	if err != nil {
		return err
	}
	if fm.masking == nil || h.exempt(rctx, fm.masking.Except, callerID) {
		return nil
	}

	existing, err := mc.storedValue(rctx, h, field.GroupID, field.ID, valueTargetID)
	if err != nil {
		return err
	}
	if existing == nil || model.IsEmptyPropertyValue(existing.Value) {
		// Nothing stored yet to hide any of -- this is what lets a caller tag
		// an object they cannot fully see. A cleared value leaves an empty row
		// behind rather than none, and masks to nothing just as a hidden one
		// does, so it has to be let through here too or a cleared value could
		// only ever be set again by a caller exempt from masking.
		return nil
	}

	masked, err := h.maskValue(rctx, mc, field, fm, existing, callerID)
	if err != nil {
		return fmt.Errorf("field %s: could not establish what caller %q may see of the value already stored at target %q: %w", field.ID, callerID, valueTargetID, err)
	}
	visible, err := h.valueFullyVisible(field, existing, masked)
	if err != nil {
		return fmt.Errorf("field %s: could not establish what caller %q may see of the value already stored at target %q: %w", field.ID, callerID, valueTargetID, err)
	}
	if !visible {
		return fmt.Errorf("field %s refuses caller %q a write on target %q: the stored value contains data the caller may not read: %w", field.ID, callerID, valueTargetID, ErrAccessDenied)
	}
	return nil
}

// valueFullyVisible reports whether masked -- maskValue's answer for
// existing -- is the whole of existing rather than part of it. A scalar
// field's mask is exact-or-nothing already (maskScalarValue never returns a
// partial value), so any non-nil answer is the whole thing. An
// option-supporting field's mask can be a subset, so full visibility means
// the masked answer names exactly as many options as the stored value does
// -- it can only ever be a subset of them, so equal counts mean equal sets.
func (h *AccessControlHook) valueFullyVisible(field *model.PropertyField, existing, masked *model.PropertyValue) (bool, error) {
	if masked == nil {
		return false, nil
	}
	if !field.Type.SupportsOptions() {
		return true, nil
	}
	originalIDs, err := extractOptionIDsFromValue(field.Type, existing.Value)
	if err != nil {
		return false, err
	}
	maskedIDs, err := extractOptionIDsFromValue(field.Type, masked.Value)
	if err != nil {
		return false, err
	}
	return len(maskedIDs) == len(originalIDs), nil
}
