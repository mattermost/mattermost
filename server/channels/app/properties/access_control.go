// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package properties

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync/atomic"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
	"github.com/mattermost/mattermost/server/public/shared/request"
	"github.com/mattermost/mattermost/server/v8/channels/store"
)

var (
	ErrAccessDenied      = errors.New("access denied")
	ErrSyncLocked        = errors.New("field is managed by external sync")
	ErrInvalidAccessMode = errors.New("invalid access_mode")
	ErrFieldNotFound     = errors.New("property field not found")
)

const (
	propertyAccessPaginationPageSize      = 100
	propertyAccessMaxPaginationIterations = 10
)

// NoCallerIDWarning is the message the hook logs when a call on an enforced
// group carries no caller ID and has a write refused or values hidden (see
// reportNoCaller).
const NoCallerIDWarning = "Property access control refused a write or hid values for a call with no caller ID"

// PluginChecker is a function type that checks if a plugin is installed.
// Returns true if the plugin exists and is installed, false otherwise.
type PluginChecker func(pluginID string) bool

// PropertyLadderChecker answers whether userID may perform action on field,
// as the union of the human restrictions ladder with any grant naming the
// caller as a user or one of their roles. The properties package cannot
// import the app package to compute this itself -- resolving a role needs
// channel/team membership -- so it arrives as an injected function pointed at
// the app-layer decision. A nil checker means no ladder is available and
// must deny rather than allow.
type PropertyLadderChecker func(rctx request.CTX, userID string, field *model.PropertyField, action, valueTargetID string) bool

// PropertyRoleLister answers which role names userID holds, the same names a
// role grant is matched against (propertyGrantForHuman) and a masking except
// role entry is matched against, so the exemption and the permission gate
// cannot disagree about what a caller is. The properties package cannot
// import the app package to compute this itself, so it arrives as an
// injected function pointed at the app-layer lookup. A nil lister, or one
// whose lookup fails, must be treated as no roles held.
type PropertyRoleLister func(rctx request.CTX, userID string) []string

// AccessControlHook implements the PropertyHook interface to enforce a
// field's Permissions object: machines by matching grants, humans by the
// injected ladder checker, and masked fields by filtering reads and refusing
// a write the caller cannot fully see.
//
// The hook only applies to PSAv2/PSAv3 property groups (isGroupEnforced).
// Operations on a PSAv1 group pass through without access control checks.
type AccessControlHook struct {
	BasePropertyHook
	propertyService *PropertyService
	pluginChecker   PluginChecker
	ladderChecker   PropertyLadderChecker
	roleLister      PropertyRoleLister

	// noCallerObserver is set only by tests (SetNoCallerObserverForTests).
	noCallerObserver atomic.Pointer[NoCallerObserver]
}

// Compile-time check that AccessControlHook implements PropertyHook.
var _ PropertyHook = (*AccessControlHook)(nil)

// NewAccessControlHook creates a new AccessControlHook.
// It receives the PropertyService to call private methods for database lookups
// needed during access control checks. The pluginChecker function is used to
// verify plugin installation status when checking access to protected fields.
// Pass nil for pluginChecker if plugin checking is not needed (e.g., in tests).
// The ladderChecker function answers the human half of a permissions decision
// (restrictions ladder plus user/role grants); pass nil where no permissions
// fields are under test.
// The roleLister function answers which roles a human caller holds, for
// matching a masking except list's role entries; pass nil where no masking
// with a role exemption is under test.
func NewAccessControlHook(ps *PropertyService, pluginChecker PluginChecker, ladderChecker PropertyLadderChecker, roleLister PropertyRoleLister) *AccessControlHook {
	return &AccessControlHook{
		propertyService: ps,
		pluginChecker:   pluginChecker,
		ladderChecker:   ladderChecker,
		roleLister:      roleLister,
	}
}

// isGroupEnforced reports whether groupID names a PSAv2 or PSAv3 property
// group. A version 1 group isn't enforced, so its fields' permissions are
// never consulted. Most of its fields are PSAv1 and can't hold a permissions
// object at all (PropertyField.IsValid), but on a database created by 11.7 a
// version 1 group can also hold fields with an ObjectType, which the
// permissions backfill leaves unconverted for the same reason. A group ID
// that fails to resolve has no fields to protect, so the error is returned
// rather than treated as unenforced: an unresolved group ID must not fail
// open.
func (h *AccessControlHook) isGroupEnforced(groupID string) (bool, error) {
	group, err := h.propertyService.GroupByID(groupID)
	if err != nil {
		return false, err
	}
	return group.IsPSAv2() || group.IsPSAv3(), nil
}

// Field Pre-Hooks

// PreCreatePropertyField enforces access control on field creation.
// When the caller is an installed plugin, source_plugin_id is automatically set.
// When the caller is not a plugin, source_plugin_id and protected are rejected.
// When linking to a source template, security attributes are validated and
// inherited from the source.
func (h *AccessControlHook) PreCreatePropertyField(rctx request.CTX, field *model.PropertyField) (_ *model.PropertyField, err error) {
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return field, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreCreatePropertyField", field.GroupID, []string{field.ID}, &err)
	}

	if isCallerPlugin(h.pluginChecker, callerID) {
		if field.Attrs == nil {
			field.Attrs = make(model.StringInterface)
		}
		field.Attrs[model.PropertyAttrsSourcePluginID] = callerID
	} else {
		if h.getSourcePluginID(field) != "" {
			return nil, fmt.Errorf("source_plugin_id can only be set by a plugin: %w", ErrAccessDenied)
		}
		if model.IsPropertyFieldProtected(field) {
			return nil, fmt.Errorf("protected can only be set by a plugin: %w", ErrAccessDenied)
		}
	}

	// Owners are managed only by administrators via the REST API. Machine
	// callers (plugins/sync) may not declare owners when creating a field.
	if isMachineCaller(h.pluginChecker, callerID) && model.HasPropertyFieldOwners(field) {
		return nil, fmt.Errorf("owners can only be set by an administrator: %w", ErrAccessDenied)
	}

	if field.LinkedFieldID != nil && *field.LinkedFieldID != "" {
		if err := h.validateAndInheritLinkedFieldSecurity(rctx, callerID, field); err != nil {
			return nil, fmt.Errorf("PreCreatePropertyField: %w", err)
		}
	}

	if err := model.ValidatePropertyFieldAccessMode(field); err != nil {
		return nil, fmt.Errorf("%s: %w", err.Error(), ErrInvalidAccessMode)
	}

	return field, nil
}

// validateAndInheritLinkedFieldSecurity gates a linked field on its template
// and seeds its restrictions from it. The two are independent: the gate applies
// only when the template's reads are restricted at all, or it is protected
// (field.write none) -- linking to an open template requires no permission
// on it, so gating every link would refuse
// callers who could already see everything the template holds. The
// inheritance runs for every template, restricted or not, whenever the
// caller supplied no permissions of its own: tying it to the gate would
// leave an open template's own write levels (say, field.write: sysadmin)
// unreachable from its linked fields, which would then take their write
// levels from whatever the creator submitted or the api4 default pin.
func (h *AccessControlHook) validateAndInheritLinkedFieldSecurity(rctx request.CTX, callerID string, field *model.PropertyField) error {
	source, err := h.propertyService.getPropertyFieldFromMaster(rctx, "", *field.LinkedFieldID)
	if err != nil {
		if store.IsErrNotFound(err) {
			return model.NewAppError(
				"CreatePropertyField",
				"app.property_field.create.linked_source_not_found.app_error",
				nil,
				fmt.Sprintf("linked source field %q not found", *field.LinkedFieldID),
				http.StatusBadRequest,
			)
		}
		return fmt.Errorf("failed to get linked source field %q: %w", *field.LinkedFieldID, err)
	}

	// A template nobody may write is a protected one, and its linked fields
	// inherit that lock, so linking to it is gated even when its reads are open.
	if templateReadsAreRestricted(source) || source.Permissions.Restrictions.TierFor(model.PropertyActionFieldWrite) == model.PermissionLevelNone {
		scope := h.extractActingAsScope(rctx)
		if !h.permissionsAllows(rctx, source, callerID, scope, model.PropertyActionFieldWrite, "") {
			// The refusal is an AppError rather than ErrAccessDenied, which
			// PreCreatePropertyField's deferred report does not match, so a
			// caller that names nobody is reported here.
			if callerID == "" {
				h.reportNoCaller(rctx, noCallerWriteRefused, "PreCreatePropertyField", field.GroupID, []string{field.ID})
			}
			return model.NewAppError(
				"CreatePropertyField",
				"app.property_field.create.linked_source_protected.app_error",
				nil,
				"only the source plugin can create linked fields from a protected template",
				http.StatusForbidden,
			)
		}
	}

	if field.Permissions == nil && source.Permissions != nil {
		// Only the restrictions are inherited, the faithful translation of master
		// copying the template's permission levels. The grants are the field's
		// own, converted from its attrs once createPropertyField has copied the
		// template's sync link onto it. Masking is never inherited: a linked
		// field cannot declare its own (PropertyField.IsValid refuses one) and
		// the read path resolves it from the template regardless.
		field.Permissions = &model.Permissions{
			Restrictions: source.Permissions.Restrictions,
		}
	}

	// source_plugin_id is identity metadata, not a permission, so it is copied
	// regardless of whether the template's reads are restricted; the
	// immutability check on update reads it from every linked field.
	if sourcePluginID := h.getSourcePluginID(source); sourcePluginID != "" {
		if field.Attrs == nil {
			field.Attrs = make(model.StringInterface)
		}
		field.Attrs[model.PropertyAttrsSourcePluginID] = sourcePluginID
	}

	// Copied once, never refreshed, so an older release reading this row after a
	// rollback still sees the template's protection and masking. Taken from the
	// projection because a v3-authored template carries neither attr. A legacy
	// access_mode is only valid alongside protected, so an unprotected template
	// with restricted reads (v3-authored, hence public to an older release too)
	// copies neither.
	if projected := model.ProjectLegacyPermissions(source); projected.Protected || model.IsPropertyFieldProtected(projected) {
		if field.Attrs == nil {
			field.Attrs = make(model.StringInterface)
		}
		field.Attrs[model.PropertyAttrsProtected] = true
		if accessMode, ok := projected.Attrs[model.PropertyAttrsAccessMode]; ok {
			field.Attrs[model.PropertyAttrsAccessMode] = accessMode
		}
	}

	return nil
}

// templateReadsAreRestricted reports whether source has anything worth
// gating a link to: an explicit read filter, or a read tier below everyone.
// A nil Permissions object -- unreached in production, since the backfill
// converted every stored PSAv2/v3 field and the create path defaults one onto
// every new one -- fails closed rather than treating "nothing to check" as
// "nothing to protect". Linking to such a field is therefore refused outright,
// which is the fail-closed answer for a row the conversion did not reach.
func templateReadsAreRestricted(source *model.PropertyField) bool {
	if source.Permissions == nil {
		return true
	}
	if source.Permissions.Masking != nil {
		return true
	}
	restrictions := source.Permissions.Restrictions
	return restrictions.TierFor(model.PropertyActionValueRead) != model.PermissionLevelEveryone ||
		restrictions.TierFor(model.PropertyActionOptionRead) != model.PermissionLevelEveryone
}

// PreUpdatePropertyField enforces access control on field updates.
// Checks write access and ensures source_plugin_id is not changed.
func (h *AccessControlHook) PreUpdatePropertyField(rctx request.CTX, groupID string, field *model.PropertyField) (_ *model.PropertyField, err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return field, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpdatePropertyField", groupID, []string{field.ID}, &err)
	}

	existingField, err := h.propertyService.getPropertyField(store.RequestContextWithMaster(rctx), groupID, field.ID)
	if err != nil {
		return nil, err
	}

	if err := h.enforceFieldUpdateAccess(rctx, existingField, field, callerID); err != nil {
		return nil, err
	}

	if err := h.ensureSourcePluginIDUnchanged(existingField, field); err != nil {
		return nil, err
	}

	template, tErr := h.propertyService.legacyViewTemplate(rctx, existingField, nil)
	if tErr != nil {
		return nil, tErr
	}
	accessModeChanged, protectedChanged := legacyValidatorGates(field, existingField, template)

	if protectedChanged {
		if err := h.validateProtectedFieldUpdate(field, callerID); err != nil {
			return nil, err
		}
	}

	if accessModeChanged {
		if err := model.ValidatePropertyFieldAccessMode(field); err != nil {
			return nil, fmt.Errorf("%s: %w", err.Error(), ErrInvalidAccessMode)
		}
	}

	return field, nil
}

// PreUpdatePropertyFields enforces access control on batch field updates.
// Checks write access for all fields atomically before allowing any updates.
func (h *AccessControlHook) PreUpdatePropertyFields(rctx request.CTX, groupID string, fields []*model.PropertyField) (_ []*model.PropertyField, err error) {
	if len(fields) == 0 {
		return fields, nil
	}
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return fields, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpdatePropertyFields", groupID, propertyFieldIDs(fields), &err)
	}

	// Get field IDs
	fieldIDs := make([]string, len(fields))
	for i, field := range fields {
		fieldIDs[i] = field.ID
	}

	existingFields, err := h.propertyService.getPropertyFields(store.RequestContextWithMaster(rctx), groupID, fieldIDs)
	if err != nil {
		return nil, err
	}

	existingFieldMap := make(map[string]*model.PropertyField, len(existingFields))
	for _, field := range existingFields {
		existingFieldMap[field.ID] = field
	}

	templates := maps.Clone(existingFieldMap)
	for _, field := range fields {
		existingField, exists := existingFieldMap[field.ID]
		if !exists {
			return nil, fmt.Errorf("field %s: %w", field.ID, ErrFieldNotFound)
		}

		if err := h.enforceFieldUpdateAccess(rctx, existingField, field, callerID); err != nil {
			return nil, fmt.Errorf("field %s: %w", field.ID, err)
		}

		if err := h.ensureSourcePluginIDUnchanged(existingField, field); err != nil {
			return nil, fmt.Errorf("field %s: %w", field.ID, err)
		}

		template, err := h.propertyService.legacyViewTemplate(rctx, existingField, templates)
		if err != nil {
			return nil, fmt.Errorf("field %s: %w", field.ID, err)
		}
		accessModeChanged, protectedChanged := legacyValidatorGates(field, existingField, template)

		if protectedChanged {
			if err := h.validateProtectedFieldUpdate(field, callerID); err != nil {
				return nil, fmt.Errorf("field %s: %w", field.ID, err)
			}
		}

		if accessModeChanged {
			if err := model.ValidatePropertyFieldAccessMode(field); err != nil {
				return nil, fmt.Errorf("field %s: %s: %w", field.ID, err.Error(), ErrInvalidAccessMode)
			}
		}
	}

	return fields, nil
}

// PreCountPropertyFields is a no-op — counts don't expose per-row metadata,
// so access control doesn't apply. License gating happens in LicenseCheckHook.
func (h *AccessControlHook) PreCountPropertyFields(_ request.CTX, _ string) error {
	return nil
}

// PreDeletePropertyField enforces access control on field deletion.
func (h *AccessControlHook) PreDeletePropertyField(rctx request.CTX, groupID string, id string) (err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return err
	}
	if !enforced {
		return nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreDeletePropertyField", groupID, []string{id}, &err)
	}

	existingField, err := h.propertyService.getPropertyField(rctx, groupID, id)
	if err != nil {
		return err
	}

	return h.checkFieldDeleteAccess(rctx, existingField, callerID)
}

// PostUpdatePropertyFields is a no-op for access control; cleanup of dependent
// values is handled by TypeChangeValueCleanupHook.
func (h *AccessControlHook) PostUpdatePropertyFields(_ request.CTX, _ string, _, requested, propagated []*model.PropertyField) ([]*model.PropertyField, []*model.PropertyField, []string, error) {
	return requested, propagated, nil, nil
}

// Field Post-Hooks

// Field option hooks

// PreChangePropertyFieldOptions gates a change to a field's options on
// option.write, which is measured at the field's own target for this
// operation. The same answer has to come out of the other path to a field's
// options, a field update carrying nothing but a new option list, which
// enforceFieldUpdateAccess routes here's equivalent; otherwise one of the two
// endpoints is a way around the other.
//
// The field is the one the store has. An option change alters no attribute of
// the field, so there is no incoming copy to judge, and in particular no owners
// list a caller could be adding itself to.
func (h *AccessControlHook) PreChangePropertyFieldOptions(rctx request.CTX, field *model.PropertyField) (err error) {
	if field == nil {
		return nil
	}
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil {
		return err
	}
	if !enforced {
		return nil
	}
	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreChangePropertyFieldOptions", field.GroupID, []string{field.ID}, &err)
	}
	if err := refuseSyncOptionChange(field, callerID); err != nil {
		return err
	}
	return h.enforceOptionWriteAccess(rctx, field, callerID)
}

// refuseSyncOptionChange gives a sync changing field's options the answers
// the validation hook's PreChangePropertyFieldOptions gives it, before any
// grant is judged: on a field synced from another source a 403, and on a
// field synced from nothing a 409. The second is how the syncer learns that
// an admin unlinked the field while it was running, so that it keeps the
// stored value and stops syncing the field. Unlinking takes the sync's grant
// off the template, so judged on grants first the sync would get a 403
// instead and clear the value it could not replace. The field's own sync,
// and every other caller, goes on to the grants. Only the options endpoints
// answer this way; master never refuses a value write with the 409.
func refuseSyncOptionChange(field *model.PropertyField, callerID string) error {
	source := model.PropertySyncSourceForCallerID(callerID)
	if source == "" || !field.Type.SupportsOptions() || isFieldSync(field, callerID) {
		return nil
	}
	if model.IsPropertyFieldSynced(field) {
		return syncedOptionsLockedError("PropertyFieldOptions", field)
	}
	return syncSourceUnlinkedError("PropertyFieldOptions", field, source)
}

// enforceOptionWriteAccess answers option.write for a caller changing a field's
// option list. Separate from enforceFieldUpdateAccess because the two name
// different grid cells: a field configured field.write: sysadmin with
// option.write: member delegates option management to members without letting
// them touch the definition, and gating options as a field write would make
// that configuration unusable.
func (h *AccessControlHook) enforceOptionWriteAccess(rctx request.CTX, field *model.PropertyField, callerID string) error {
	if field.Permissions == nil {
		// The same fail-closed arm enforceFieldUpdateAccess has, for the same
		// reason: every PSAv2/v3 field has carried a converted object since the
		// backfill, so this is unreached in production.
		return fmt.Errorf("field %s carries no permissions object: %w", field.ID, ErrAccessDenied)
	}
	if !h.permissionsAllows(rctx, field, callerID, "", model.PropertyActionOptionWrite, "") {
		return fmt.Errorf("field %s refuses caller %q an option write: %w", field.ID, callerID, ErrAccessDenied)
	}

	return h.refuseMaskedOptionWrite(rctx, field, callerID)
}

// refuseMaskedOptionWrite refuses a caller the field's masking applies to. Such
// a caller sees only some of the options, so a write of the option list would
// delete the rest, and a write that resolves names against the unmasked set
// would let them probe hidden option names through collisions.
func (h *AccessControlHook) refuseMaskedOptionWrite(rctx request.CTX, field *model.PropertyField, callerID string) error {
	fm, err := maskingContextFromRequest(rctx).resolve(h, rctx, field)
	if err != nil {
		return fmt.Errorf("failed to resolve field %s's masking: %w", field.ID, err)
	}
	if fm.masking != nil && !h.exempt(rctx, fm.masking.Except, callerID) {
		return fmt.Errorf("field %s is masked from caller %q, who may not write its options: %w", field.ID, callerID, ErrAccessDenied)
	}
	return nil
}

// PostGetPropertyFieldOptions applies the field's read access to a page of its
// options, which are otherwise read straight from their own rows and so reach
// none of the filtering a field read applies to the option list it carries
// inline.
//
// Gated on option.read, then -- when the field is also masked -- the page is
// filtered to what the caller may see via filterMaskedOptionPage, the same
// overlap rule a value read applies.
//
// The filter PreGetPropertyFieldOptions decided for this listing only narrowed
// the query; this method re-judges the page on its own, so it is not consulted.
func (h *AccessControlHook) PostGetPropertyFieldOptions(rctx request.CTX, field *model.PropertyField, _ *model.PropertyFieldOptionPageFilter, options []*model.PropertyFieldOption) ([]*model.PropertyFieldOption, error) {
	if field == nil {
		return options, nil
	}
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return options, nil
	}
	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		h.reportNoCaller(rctx, noCallerOptionsHidden, "PostGetPropertyFieldOptions", field.GroupID, []string{field.ID})
	}
	scope := h.extractActingAsScope(rctx)
	if !h.permissionsAllows(rctx, field, callerID, scope, model.PropertyActionOptionRead, "") {
		return []*model.PropertyFieldOption{}, nil
	}
	if field.Permissions == nil {
		// Unconverted row: the ladder already admitted this caller (a
		// local-mode admin). There is no masking object to apply.
		return options, nil
	}

	c := maskingContextFromRequest(rctx)
	fm, err := c.resolve(h, rctx, field)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve field %s's masking: %w", field.ID, err)
	}
	if fm.masking == nil || h.exempt(rctx, fm.masking.Except, callerID) {
		return options, nil
	}
	return h.filterMaskedOptionPage(rctx, c, field, fm, options, callerID)
}

// PreGetPropertyFieldOptions answers, without paging through a field's option
// rows, which of its options the caller may ever see from its listing. It
// decides on the same permissions object and the same masking resolution as
// PostGetPropertyFieldOptions, so the two cannot drift into disagreeing about
// the same caller: ShowNothing here means exactly what that method would hand
// back an empty page for, on every page rather than only the one asked.
//
// A caller option.read refuses is served nothing on any page. So is a caller
// of a masked field whose holdings are empty, since masking shows only what
// overlaps them, or whose holdings field reads a different option list, since
// held IDs mean nothing against this one. A caller with holdings gets them as
// CoveredBy, which the store applies as the same rule visibleOptionIDs does:
// ancestry for a graph field, rank order for a rank field, and exact
// membership for every other type, whose options have no edges to cover
// through.
func (h *AccessControlHook) PreGetPropertyFieldOptions(rctx request.CTX, field *model.PropertyField, filter *model.PropertyFieldOptionPageFilter) (*model.PropertyFieldOptionPageFilter, error) {
	if field == nil {
		return filter, nil
	}
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return filter, nil
	}
	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		h.reportNoCaller(rctx, noCallerOptionsHidden, "PreGetPropertyFieldOptions", field.GroupID, []string{field.ID})
	}
	if !h.permissionsAllows(rctx, field, callerID, h.extractActingAsScope(rctx), model.PropertyActionOptionRead, "") {
		return &model.PropertyFieldOptionPageFilter{ShowNothing: true}, nil
	}
	if field.Permissions == nil {
		return filter, nil
	}

	c := maskingContextFromRequest(rctx)
	fm, err := c.resolve(h, rctx, field)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve field %s's masking: %w", field.ID, err)
	}
	if fm.masking == nil || h.exempt(rctx, fm.masking.Except, callerID) {
		return filter, nil
	}
	if fm.holdingsListDiffers {
		return &model.PropertyFieldOptionPageFilter{ShowNothing: true}, nil
	}

	held, err := c.callerOptionIDsForHoldings(rctx, h, field.GroupID, fm.holdingsFieldID, callerID, field.Type)
	if err != nil {
		return nil, fmt.Errorf("failed to read the caller's own options of masked field %s: %w", field.ID, err)
	}
	if len(held) == 0 {
		return &model.PropertyFieldOptionPageFilter{ShowNothing: true}, nil
	}
	return &model.PropertyFieldOptionPageFilter{CoveredBy: slices.Collect(maps.Keys(held))}, nil
}

// PostGetPropertyField applies read access control to a single field.
func (h *AccessControlHook) PostGetPropertyField(rctx request.CTX, field *model.PropertyField) (*model.PropertyField, error) {
	enforced, err := h.isGroupEnforced(field.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return field, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		h.reportNoCaller(rctx, noCallerOptionsHidden, "PostGetPropertyField", field.GroupID, []string{field.ID})
	}
	return h.applyFieldReadAccessControl(rctx, newMaskingContext(), field, callerID), nil
}

// PostGetPropertyFields applies read access control to a list of fields.
// All fields in a batch share the same GroupID (enforced by the public API).
func (h *AccessControlHook) PostGetPropertyFields(rctx request.CTX, fields []*model.PropertyField) ([]*model.PropertyField, error) {
	if len(fields) == 0 {
		return fields, nil
	}

	enforced, err := h.isGroupEnforced(fields[0].GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return fields, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		h.reportNoCaller(rctx, noCallerOptionsHidden, "PostGetPropertyFields", fields[0].GroupID, propertyFieldIDs(fields))
	}
	return h.applyFieldReadAccessControlToList(rctx, fields, callerID), nil
}

// Value Pre-Hooks

// PreCreatePropertyValue enforces write access and sync locking on the value's field before creation.
func (h *AccessControlHook) PreCreatePropertyValue(rctx request.CTX, value *model.PropertyValue) (_ *model.PropertyValue, err error) {
	enforced, err := h.isGroupEnforced(value.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return value, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreCreatePropertyValue", value.GroupID, []string{value.FieldID}, &err)
	}

	field, err := h.propertyService.getPropertyField(rctx, value.GroupID, value.FieldID)
	if err != nil {
		return nil, err
	}

	if err := h.checkValueWriteAccess(rctx, newMaskingContext(), field, callerID, h.extractActingAsScope(rctx), value.TargetID); err != nil {
		return nil, err
	}

	return value, nil
}

// PreCreatePropertyValues enforces write access and sync locking for all fields atomically before creation.
// All values in a batch share the same GroupID (enforced by the public API).
func (h *AccessControlHook) PreCreatePropertyValues(rctx request.CTX, values []*model.PropertyValue) (_ []*model.PropertyValue, err error) {
	if len(values) == 0 {
		return values, nil
	}
	enforced, err := h.isGroupEnforced(values[0].GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return values, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreCreatePropertyValues", values[0].GroupID, propertyValueFieldIDs(values), &err)
	}
	scope := h.extractActingAsScope(rctx)

	fieldMap, err := h.getFieldsForValues(rctx, values)
	if err != nil {
		return nil, err
	}

	cache := make(valueWriteAccessCache)
	mc := newMaskingContext()
	for _, value := range values {
		field, exists := fieldMap[value.FieldID]
		if !exists {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, ErrFieldNotFound)
		}
		if err := cache.check(h, rctx, mc, field, callerID, scope, value.TargetID); err != nil {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, err)
		}
	}

	return values, nil
}

// PreUpdatePropertyValue enforces write access and sync locking on the value's field before update.
func (h *AccessControlHook) PreUpdatePropertyValue(rctx request.CTX, groupID string, value *model.PropertyValue) (_ *model.PropertyValue, err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return value, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpdatePropertyValue", groupID, []string{value.FieldID}, &err)
	}

	field, err := h.propertyService.getPropertyField(rctx, groupID, value.FieldID)
	if err != nil {
		return nil, err
	}

	if err := h.checkValueWriteAccess(rctx, newMaskingContext(), field, callerID, h.extractActingAsScope(rctx), value.TargetID); err != nil {
		return nil, err
	}

	return value, nil
}

// PreUpdatePropertyValues enforces write access and sync locking for all fields atomically before update.
// All values in a batch share the same GroupID (enforced by the public API).
func (h *AccessControlHook) PreUpdatePropertyValues(rctx request.CTX, groupID string, values []*model.PropertyValue) (_ []*model.PropertyValue, err error) {
	if len(values) == 0 {
		return values, nil
	}
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return values, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpdatePropertyValues", groupID, propertyValueFieldIDs(values), &err)
	}
	scope := h.extractActingAsScope(rctx)

	fieldMap, err := h.getFieldsForValues(rctx, values)
	if err != nil {
		return nil, err
	}

	cache := make(valueWriteAccessCache)
	mc := newMaskingContext()
	for _, value := range values {
		field, exists := fieldMap[value.FieldID]
		if !exists {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, ErrFieldNotFound)
		}
		if err := cache.check(h, rctx, mc, field, callerID, scope, value.TargetID); err != nil {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, err)
		}
	}

	return values, nil
}

// PreUpsertPropertyValue enforces write access and sync locking on the value's field before upsert.
func (h *AccessControlHook) PreUpsertPropertyValue(rctx request.CTX, value *model.PropertyValue) (_ *model.PropertyValue, err error) {
	enforced, err := h.isGroupEnforced(value.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return value, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpsertPropertyValue", value.GroupID, []string{value.FieldID}, &err)
	}

	field, err := h.propertyService.getPropertyField(rctx, value.GroupID, value.FieldID)
	if err != nil {
		return nil, err
	}

	if err := h.checkValueWriteAccess(rctx, newMaskingContext(), field, callerID, h.extractActingAsScope(rctx), value.TargetID); err != nil {
		return nil, err
	}

	return value, nil
}

// PreUpsertPropertyValues enforces write access and sync locking for all fields atomically before upsert.
// All values in a batch share the same GroupID (enforced by the public API).
func (h *AccessControlHook) PreUpsertPropertyValues(rctx request.CTX, values []*model.PropertyValue) (_ []*model.PropertyValue, err error) {
	if len(values) == 0 {
		return values, nil
	}
	enforced, err := h.isGroupEnforced(values[0].GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return values, nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreUpsertPropertyValues", values[0].GroupID, propertyValueFieldIDs(values), &err)
	}
	scope := h.extractActingAsScope(rctx)

	fieldMap, err := h.getFieldsForValues(rctx, values)
	if err != nil {
		return nil, err
	}

	cache := make(valueWriteAccessCache)
	mc := newMaskingContext()
	for _, value := range values {
		field, exists := fieldMap[value.FieldID]
		if !exists {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, ErrFieldNotFound)
		}
		if err := cache.check(h, rctx, mc, field, callerID, scope, value.TargetID); err != nil {
			return nil, fmt.Errorf("field %s: %w", value.FieldID, err)
		}
	}

	return values, nil
}

// ValidateValueWrite runs the masking check of a value write without writing:
// a caller who can't see the whole of a stored value may not replace it. The
// permission gate is left to the write, since a tier can depend on the target's
// current shape, such as a group message about to become a channel.
func (h *AccessControlHook) ValidateValueWrite(rctx request.CTX, values []*model.PropertyValue) error {
	if len(values) == 0 {
		return nil
	}
	enforced, err := h.isGroupEnforced(values[0].GroupID)
	if err != nil || !enforced {
		return err
	}

	fieldMap, err := h.getFieldsForValues(rctx, values)
	if err != nil {
		return err
	}

	callerID := h.extractCallerID(rctx)
	mc := newMaskingContext()
	for _, value := range values {
		field, exists := fieldMap[value.FieldID]
		if !exists {
			return fmt.Errorf("field %s: %w", value.FieldID, ErrFieldNotFound)
		}
		if field.Permissions == nil {
			continue
		}
		if err := h.checkValueWriteVisibility(rctx, mc, field, callerID, value.TargetID); err != nil {
			return fmt.Errorf("field %s: %w", value.FieldID, err)
		}
	}
	return nil
}

// PreDeletePropertyValue enforces write access before deleting a value.
func (h *AccessControlHook) PreDeletePropertyValue(rctx request.CTX, groupID string, id string) (err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return err
	}
	if !enforced {
		return nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreDeletePropertyValue", groupID, nil, &err)
	}

	value, err := h.propertyService.getPropertyValue(groupID, id)
	if err != nil {
		return err
	}

	field, err := h.propertyService.getPropertyField(rctx, groupID, value.FieldID)
	if err != nil {
		return err
	}

	// value is already loaded, so hand it to the visibility check directly
	// rather than paying a second read for the same row.
	mc := newMaskingContext()
	mc.primeStoredValue(field.ID, value.TargetID, value)

	return h.checkValueWriteAccess(rctx, mc, field, callerID, h.extractActingAsScope(rctx), value.TargetID)
}

// PreDeletePropertyValuesForTarget enforces write access for all affected fields
// before deleting all values for a target.
func (h *AccessControlHook) PreDeletePropertyValuesForTarget(rctx request.CTX, groupID string, targetType string, targetID string) (err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return err
	}
	if !enforced {
		return nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreDeletePropertyValuesForTarget", groupID, nil, &err)
	}

	// Collect one value per field for targetID -- the deletion this hook is
	// gating -- so checkValueWriteVisibility can judge each field's write
	// without a second read for the row already in hand.
	fieldValues := make(map[string]*model.PropertyValue)
	var cursor model.PropertyValueSearchCursor
	iterations := 0

	for {
		iterations++
		if iterations > propertyAccessMaxPaginationIterations {
			return fmt.Errorf("exceeded maximum pagination iterations (%d)", propertyAccessMaxPaginationIterations)
		}

		opts := model.PropertyValueSearchOpts{
			TargetType: targetType,
			TargetIDs:  []string{targetID},
			PerPage:    propertyAccessPaginationPageSize,
		}

		if !cursor.IsEmpty() {
			opts.Cursor = cursor
		}

		values, searchErr := h.propertyService.searchPropertyValues(rctx, groupID, opts)
		if searchErr != nil {
			return searchErr
		}

		for _, value := range values {
			fieldValues[value.FieldID] = value
		}

		if len(values) < propertyAccessPaginationPageSize {
			break
		}

		lastValue := values[len(values)-1]
		cursor = model.PropertyValueSearchCursor{
			PropertyValueID: lastValue.ID,
			CreateAt:        lastValue.CreateAt,
		}
	}

	if len(fieldValues) == 0 {
		return nil
	}

	fieldIDSlice := make([]string, 0, len(fieldValues))
	for fieldID := range fieldValues {
		fieldIDSlice = append(fieldIDSlice, fieldID)
	}

	fields, err := h.propertyService.getPropertyFields(rctx, groupID, fieldIDSlice)
	if err != nil {
		return err
	}

	mc := newMaskingContext()
	for fieldID, value := range fieldValues {
		mc.primeStoredValue(fieldID, targetID, value)
	}

	cache := make(valueWriteAccessCache)
	scope := h.extractActingAsScope(rctx)
	for _, field := range fields {
		if err := cache.check(h, rctx, mc, field, callerID, scope, targetID); err != nil {
			return fmt.Errorf("field %s: %w", field.ID, err)
		}
	}

	return nil
}

// PreDeletePropertyValuesForField enforces access before deleting all values for a field.
//
// On a field carrying a typed permissions object, the caller needs both
// field.write and value.write. Clearing every value a field has is an act on
// the field, and it is also a write of every one of those values, so holding
// either action alone is not enough. A sync lock withholds value.write while
// leaving field.write, so a caller the lock keeps from writing a single value
// cannot clear them all through this call either. That guards this call
// only: deleting the field itself still needs only field.write and removes
// every value with it, so the lock does not fully protect a field's values.
//
// value.write is judged as the single-value write judges it, with no target,
// since the delete reaches every object at once. A machine caller needs a
// value.write grant matching its acting-as scope; grants never depend on the
// target. A human caller is judged by the ladder and their user and role
// grants with an empty target. A tier measured against the value's object
// (member, admin or creator on a channel or post field) then has no single
// object to be measured against and admits only a sysadmin, who passes it on
// every channel and post; on a user, system or template field those tiers are
// measured against the field's own target and resolve as usual.
//
// On a masked field a machine caller must also be named in except. It holds
// nothing for masking to match, so it cannot see the values, and a single
// write is refused on a value the caller cannot see (checkValueWriteVisibility).
// A linked field takes its masking from its template.
//
// Field delete never comes through here: it removes the values in the store
// directly, judged by PreDeletePropertyField's field.write check alone. A
// field without a permissions object is refused, as every other check here
// refuses one.
func (h *AccessControlHook) PreDeletePropertyValuesForField(rctx request.CTX, groupID string, fieldID string) (err error) {
	enforced, err := h.isGroupEnforced(groupID)
	if err != nil {
		return err
	}
	if !enforced {
		return nil
	}

	callerID := h.extractCallerID(rctx)
	if callerID == "" {
		defer h.reportRefusedNoCallerWrite(rctx, "PreDeletePropertyValuesForField", groupID, []string{fieldID}, &err)
	}
	scope := h.extractActingAsScope(rctx)

	field, err := h.propertyService.getPropertyField(rctx, groupID, fieldID)
	if err != nil {
		return err
	}

	if field.Permissions == nil {
		// Unreached in production: every PSAv2/v3 field carries a converted
		// permissions object from backfill or create/update. Fail closed rather
		// than deciding from Attrs owners, protected, or a sync source.
		return fmt.Errorf("field %s carries no permissions object: %w", field.ID, ErrAccessDenied)
	}

	if !isMachineCaller(h.pluginChecker, callerID) {
		if !h.permissionsAllows(rctx, field, callerID, "", model.PropertyActionFieldWrite, "") {
			return fmt.Errorf("field %s refuses caller %q the field.write a delete of all its values needs: %w", field.ID, callerID, ErrAccessDenied)
		}
		if !h.permissionsAllows(rctx, field, callerID, "", model.PropertyActionValueWrite, "") {
			return fmt.Errorf("field %s refuses caller %q the value.write a delete of all its values needs: %w", field.ID, callerID, ErrAccessDenied)
		}
		// No except check: a human holding field.write could remove the masking anyway.
		return nil
	}

	if !h.permissionsGrantAllows(field, callerID, "", model.PropertyActionFieldWrite) {
		return fmt.Errorf("field %s carries permissions and caller %q matches no field.write grant: %w", field.ID, callerID, ErrAccessDenied)
	}
	if !h.permissionsGrantAllows(field, callerID, scope, model.PropertyActionValueWrite) {
		return fmt.Errorf("field %s carries permissions and caller %q acting as scope %q matches no value.write grant: %w", field.ID, callerID, scope, ErrAccessDenied)
	}

	fm, err := h.resolveFieldMasking(rctx, field)
	if err != nil {
		return err
	}
	if fm.masking != nil && !h.exempt(rctx, fm.masking.Except, callerID) {
		return fmt.Errorf("field %s is masked and caller %q is not exempt, so it may not delete values it cannot see: %w", field.ID, callerID, ErrAccessDenied)
	}
	return nil
}

// Value Post-Hooks

// PostGetPropertyValue applies read access control to a single value.
// Returns nil if the caller doesn't have access.
func (h *AccessControlHook) PostGetPropertyValue(rctx request.CTX, value *model.PropertyValue) (*model.PropertyValue, error) {
	if value == nil {
		return nil, nil
	}
	enforced, err := h.isGroupEnforced(value.GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return value, nil
	}

	callerID := h.extractCallerID(rctx)

	filtered, err := h.applyValueReadAccessControl(rctx, []*model.PropertyValue{value}, callerID)
	if err != nil {
		return nil, err
	}

	if len(filtered) == 0 {
		if callerID == "" {
			h.reportNoCaller(rctx, noCallerValuesHidden, "PostGetPropertyValue", value.GroupID, []string{value.FieldID})
		}
		return nil, nil
	}

	return filtered[0], nil
}

// PostGetPropertyValues applies read access control to a list of values.
// Values the caller doesn't have access to are silently filtered out.
// All values in a batch share the same GroupID (enforced by the public API).
func (h *AccessControlHook) PostGetPropertyValues(rctx request.CTX, values []*model.PropertyValue) ([]*model.PropertyValue, error) {
	if len(values) == 0 {
		return values, nil
	}
	enforced, err := h.isGroupEnforced(values[0].GroupID)
	if err != nil {
		return nil, err
	}
	if !enforced {
		return values, nil
	}

	callerID := h.extractCallerID(rctx)

	filtered, err := h.applyValueReadAccessControl(rctx, values, callerID)
	if err == nil && callerID == "" && len(filtered) < len(values) {
		h.reportNoCaller(rctx, noCallerValuesHidden, "PostGetPropertyValues", values[0].GroupID, propertyValueFieldIDs(values))
	}
	return filtered, err
}

// Access Control Helper Methods

// extractCallerID gets the caller ID from a request context using the property service's extractor.
func (h *AccessControlHook) extractCallerID(rctx request.CTX) string {
	return h.propertyService.extractCallerID(rctx)
}

// noCallerOutcome is what an enforced hook call with no caller ID cost the
// caller. permissionsAllows refuses an empty caller everything, so such a call
// is either a genuinely anonymous caller or an internal call that forgot to
// tag its caller, and the hook cannot tell the two apart.
type noCallerOutcome int

const (
	// noCallerOptionsHidden is a field read that came back with its options
	// hidden. The field itself is still returned, so it is not logged.
	noCallerOptionsHidden noCallerOutcome = iota
	// noCallerValuesHidden is a value read that came back missing values.
	noCallerValuesHidden
	// noCallerWriteRefused is a write the hook refused.
	noCallerWriteRefused
)

// NoCallerObserver is told about every enforced hook call that carried no
// caller ID and had a write refused, or options or values hidden, with the
// operation and the group and field IDs it covered. Tests only; see
// SetNoCallerObserverForTests.
type NoCallerObserver func(operation, groupID string, fieldIDs []string)

// SetNoCallerObserverForTests installs observer, replacing any previous one;
// nil removes it. It lets a test fail on any untagged call that reached the
// hook, whatever logger its context carries.
func (h *AccessControlHook) SetNoCallerObserverForTests(observer NoCallerObserver) {
	if observer == nil {
		h.noCallerObserver.Store(nil)
		return
	}
	h.noCallerObserver.Store(&observer)
}

// reportNoCaller reports a hook call that carried no caller ID, once per hook
// call rather than once per value: to the test observer whatever it cost,
// and as a warning when it cost data -- a write refused or values hidden. A
// field read that only hid options logs nothing, since the field still comes
// back. Empty IDs (a field not yet created) are left out.
func (h *AccessControlHook) reportNoCaller(rctx request.CTX, outcome noCallerOutcome, operation, groupID string, fieldIDs []string) {
	fieldIDs = slices.DeleteFunc(slices.Clone(fieldIDs), func(id string) bool { return id == "" })
	if observer := h.noCallerObserver.Load(); observer != nil {
		(*observer)(operation, groupID, fieldIDs)
	}
	if outcome == noCallerOptionsHidden || rctx == nil {
		return
	}
	rctx.Logger().Warn(
		NoCallerIDWarning,
		mlog.String("operation", operation),
		mlog.String("group_id", groupID),
		mlog.Array("field_ids", fieldIDs),
	)
}

// reportRefusedNoCallerWrite is reportNoCaller for a write hook called with no
// caller ID, deferred with the hook's error result: it reports the write only
// if the hook refused it. Such a write is not always refused -- creating an
// unprotected field is not -- and one that goes through has lost nothing.
func (h *AccessControlHook) reportRefusedNoCallerWrite(rctx request.CTX, operation, groupID string, fieldIDs []string, err *error) {
	if errors.Is(*err, ErrAccessDenied) {
		h.reportNoCaller(rctx, noCallerWriteRefused, operation, groupID, fieldIDs)
	}
}

// propertyFieldIDs returns the IDs of fields, for logging.
func propertyFieldIDs(fields []*model.PropertyField) []string {
	ids := make([]string, 0, len(fields))
	for _, field := range fields {
		ids = append(ids, field.ID)
	}
	return ids
}

// propertyValueFieldIDs returns the distinct field IDs values belong to, for
// logging.
func propertyValueFieldIDs(values []*model.PropertyValue) []string {
	ids := make([]string, 0, len(values))
	for _, value := range values {
		if !slices.Contains(ids, value.FieldID) {
			ids = append(ids, value.FieldID)
		}
	}
	return ids
}

// extractActingAsScope gets the caller's acting-as scope from a request context
// using the property service's extractor.
func (h *AccessControlHook) extractActingAsScope(rctx request.CTX) string {
	return h.propertyService.extractRequestOptions(rctx).ActingAsScope
}

// isCallerPlugin checks whether the callerID corresponds to an installed plugin.
func isCallerPlugin(pluginChecker PluginChecker, callerID string) bool {
	return callerID != "" && pluginChecker != nil && pluginChecker(callerID)
}

// isMachineCaller reports whether the caller is a machine actor (an installed
// plugin, a built-in sync service, or a system subsystem's setup migration)
// rather than a human. A system caller holds no position in any scheme, so
// the restrictions ladder is meaningless for it -- like a plugin or a sync
// service, it acts only by matching a grant. Humans are judged by the
// injected ladder checker; machines match grants only.
func isMachineCaller(pluginChecker PluginChecker, callerID string) bool {
	if callerID == "" {
		return false
	}
	if isCallerPlugin(pluginChecker, callerID) ||
		model.PropertySyncSourceForCallerID(callerID) != "" {
		return true
	}
	_, isSystem := model.SystemCallerOwnedGroup(callerID)
	return isSystem
}

// callerOwnerIdentity maps a machine caller (and its acting-as scope) to the
// owner identity it would match in a field's owners list. A built-in sync
// service is a singleton (one AD/LDAP, one SAML, one OpenID Connect), so its
// owner type is "service" and it carries no scope; a system subsystem is the
// same shape, keyed by the group name it owns rather than a fixed attr name;
// for a plugin the manifest ID is the owner ID and the scope is whatever the
// plugin declared on the request context.
func callerOwnerIdentity(callerID, scope string) (ownerID, ownerType, effectiveScope string) {
	if source := model.PropertySyncSourceForCallerID(callerID); source != "" {
		return model.PropertySyncSourceAttr(source), model.PropertyOwnerTypeService, ""
	}
	if group, ok := model.SystemCallerOwnedGroup(callerID); ok {
		return group, model.PropertyOwnerTypeService, ""
	}
	return callerID, model.PropertyOwnerTypePlugin, scope
}

// permissionsGrantAllows reports whether a machine caller may perform action
// on field under its typed permissions object. A machine caller has no human
// role, so the restrictions ladder never applies to it: the decision is
// grant-only, with nothing to fall back on when no grant matches. Callers
// must confirm isMachineCaller first -- callerOwnerIdentity's fallback
// assumes a plugin, and a human's user ID would otherwise be resolved as one.
func (h *AccessControlHook) permissionsGrantAllows(field *model.PropertyField, callerID, scope, action string) bool {
	ownerID, ownerType, effectiveScope := callerOwnerIdentity(callerID, scope)
	return field.Permissions.MatchingGrant(ownerType, ownerID, effectiveScope, action) != nil
}

// lateLinkedSyncAllows reports whether the sync caller may take action, a
// value read or write, on field when no grant of its own allows it. That is
// the case for a user field linked to its template before the template got
// its sync link: the field carries no copy of the template's sync attr, so
// it has neither the sync lock nor the sync's grant, and the sync follows
// the template for it (see isDefinitionSync). Master leaves such a field open
// to every machine caller, the sync included, so the sync is let in only
// where any plugin would be, that is where the field's catch-all plugin grant
// allows action. An owned or protected field has no such grant for a value
// write, so the sync is still refused there, as master's owners and
// protected checks refuse it. Only a user field takes a sync link, so a
// channel or post field never admits it. The template is read once per call
// through mc, however many values are judged.
func (h *AccessControlHook) lateLinkedSyncAllows(rctx request.CTX, mc maskingContext, field *model.PropertyField, callerID, action string) bool {
	if model.PropertySyncSourceForCallerID(callerID) == "" || field.Permissions == nil ||
		field.ObjectType != model.PropertyFieldObjectTypeUser || field.LinkSourceID() == "" ||
		!wildcardPluginGrantAllows(field.Permissions, action) {
		return false
	}
	return mc.isDefinitionSync(rctx, h.propertyService, field, callerID)
}

// wildcardPluginGrantAllows reports whether p's unscoped catch-all plugin
// grant allows action, which is to say whether p admits any plugin to it.
func wildcardPluginGrantAllows(p *model.Permissions, action string) bool {
	wildcard := model.Identity{Type: model.PropertyOwnerTypePlugin, ID: "*"}
	for _, g := range p.Grants {
		if g.Identity == wildcard && len(g.Scopes) == 0 && slices.Contains(g.Allow, action) {
			return true
		}
	}
	return false
}

// isListedOwner reports whether the machine caller matches an explicit owner
// entry on the field (by id and type). Scope is not consulted: being a listed
// owner is what authorizes managing the field; scope only gates value writes.
func isListedOwner(field *model.PropertyField, callerID string) bool {
	ownerID, ownerType, _ := callerOwnerIdentity(callerID, "")
	for _, owner := range model.GetPropertyFieldOwners(field) {
		if owner.Type == ownerType && owner.ID == ownerID {
			return true
		}
	}
	return false
}

// permissionsAllows answers whether a caller may read or write a field
// carrying a typed permissions object. A machine caller is judged by
// its grants alone -- the restrictions ladder never applies to it. A human
// caller is judged by the injected ladderChecker, which already answers the
// union of the ladder and the caller's user/role grants as one bool, so this
// function's only job is splitting machine from human.
func (h *AccessControlHook) permissionsAllows(rctx request.CTX, field *model.PropertyField, callerID, scope, action, valueTargetID string) bool {
	if callerID == "" || field == nil {
		return false
	}
	if h.permissionsAllowsOn(rctx, field, callerID, scope, action, valueTargetID) {
		return true
	}
	// A linked field cannot carry an option.read grant (IsValid refuses it;
	// conversion strips it). Machine callers are grant-only, so option.read
	// for a linked field is the grant they hold on the template, which is
	// where the identity holds option.read over the template's own option
	// scheme. Humans are judged by the linked
	// field's own option.read tier and must not inherit the template's.
	if action != model.PropertyActionOptionRead || !isMachineCaller(h.pluginChecker, callerID) ||
		field.LinkedFieldID == nil || *field.LinkedFieldID == "" {
		return false
	}
	template, err := h.propertyService.getPropertyField(rctx, field.GroupID, *field.LinkedFieldID)
	if err != nil || template == nil || template.Permissions == nil {
		return false
	}
	return h.permissionsAllowsOn(rctx, template, callerID, scope, action, valueTargetID)
}

func (h *AccessControlHook) permissionsAllowsOn(rctx request.CTX, field *model.PropertyField, callerID, scope, action, valueTargetID string) bool {
	if isMachineCaller(h.pluginChecker, callerID) {
		if field.Permissions == nil {
			return false
		}
		return h.permissionsGrantAllows(field, callerID, scope, action)
	}
	if h.ladderChecker == nil {
		return false
	}
	return h.ladderChecker(rctx, callerID, field, action, valueTargetID)
}

// enforceFieldUpdateAccess gates a field-definition update. A machine caller
// needs a field.write grant on the stored (existing) field -- so it cannot
// grant itself the write in the same patch that uses it -- and a human caller
// is judged by the same permissions object, via the injected ladder checker.
// updated is never consulted for those grants, for the same reason: judging the
// field being written would let a caller author its own way past the check. It
// is only compared against existing to see whether the option list changed.
func (h *AccessControlHook) enforceFieldUpdateAccess(rctx request.CTX, existing, updated *model.PropertyField, callerID string) error {
	// The Global Attributes reorder moves rows the admin may not own, such as a
	// plugin's field.write: none row. The exemption is as narrow as the reorder:
	// the endpoint's marker for this group, a human caller, and a change that
	// touches nothing but sort_order.
	if existing.GroupID != "" && listingSortOrderWriteGroup(rctx) == existing.GroupID &&
		callerID != "" && !isMachineCaller(h.pluginChecker, callerID) &&
		model.PropertyFieldChangeIsSortOrderOnly(existing, updated) {
		return nil
	}

	// An update that changes nothing but the option list is an option write, not
	// a field write, and has to be answered the same way the options endpoint
	// answers it. channels/api4's patchPropertyField already routes such a patch
	// to option.write (isOptionsOnlyPatch); the hook sees only the merged field,
	// so it derives the same distinction by comparing. Without this the two
	// layers decide about different grid cells and a field delegating option
	// management to members is allowed at api4 and refused here.
	if model.PropertyFieldChangeIsOptionsOnly(existing, updated) {
		return h.enforceOptionWriteAccess(rctx, existing, callerID)
	}

	if err := h.enforceFieldWriteAccess(rctx, existing, callerID); err != nil {
		return err
	}

	// A masked caller's view of the field omits options, so an update that
	// changes the list alongside anything else must be refused just as an
	// options-only one is. Compared in order, as PropertyFieldChangeIsOptionsOnly
	// compares, so a reorder is refused with a rename just as it is without one.
	if !model.PropertyFieldOptionsEqualInOrder(existing.Attrs, updated.Attrs) {
		return h.refuseMaskedOptionWrite(rctx, existing, callerID)
	}
	return nil
}

// enforceFieldWriteAccess answers field.write on the stored field.
func (h *AccessControlHook) enforceFieldWriteAccess(rctx request.CTX, existing *model.PropertyField, callerID string) error {
	if existing.Permissions != nil {
		if isMachineCaller(h.pluginChecker, callerID) {
			if h.permissionsGrantAllows(existing, callerID, "", model.PropertyActionFieldWrite) {
				return nil
			}
			return fmt.Errorf("field %s carries permissions and caller %q matches no field.write grant: %w", existing.ID, callerID, ErrAccessDenied)
		}
		if h.permissionsAllows(rctx, existing, callerID, "", model.PropertyActionFieldWrite, "") {
			return nil
		}
		return fmt.Errorf("field %s refuses caller %q a field write: %w", existing.ID, callerID, ErrAccessDenied)
	}

	// Unreached in production: every PSAv2/v3 field carries a converted
	// permissions object from backfill or create/update. Fail closed rather
	// than deciding from Attrs owners or source_plugin_id.
	return fmt.Errorf("field %s carries no permissions object: %w", existing.ID, ErrAccessDenied)
}

// getSourcePluginID extracts the source_plugin_id from a PropertyField's attrs.
func (h *AccessControlHook) getSourcePluginID(field *model.PropertyField) string {
	if field.Attrs == nil {
		return ""
	}
	sourcePluginID, _ := field.Attrs[model.PropertyAttrsSourcePluginID].(string)
	return sourcePluginID
}

// ensureSourcePluginIDUnchanged checks that the source_plugin_id attribute hasn't changed between fields.
func (h *AccessControlHook) ensureSourcePluginIDUnchanged(existingField, updatedField *model.PropertyField) error {
	existingSourcePluginID := h.getSourcePluginID(existingField)
	updatedSourcePluginID := h.getSourcePluginID(updatedField)

	if existingSourcePluginID != updatedSourcePluginID {
		return fmt.Errorf("source_plugin_id is immutable and cannot be changed from '%s' to '%s': %w", existingSourcePluginID, updatedSourcePluginID, ErrAccessDenied)
	}

	return nil
}

// validateProtectedFieldUpdate validates that a field can be updated to protected=true.
func (h *AccessControlHook) validateProtectedFieldUpdate(updatedField *model.PropertyField, callerID string) error {
	if !model.IsPropertyFieldProtected(updatedField) {
		return nil
	}

	sourcePluginID := h.getSourcePluginID(updatedField)
	if sourcePluginID == "" {
		return fmt.Errorf("cannot set protected=true on a field without a source_plugin_id: %w", ErrAccessDenied)
	}

	if sourcePluginID != callerID {
		return fmt.Errorf("cannot set protected=true: only source plugin '%s' can modify this field: %w", sourcePluginID, ErrAccessDenied)
	}

	return nil
}

// checkFieldDeleteAccess checks if the given caller can delete a PropertyField.
// There is no separate delete action, so deleting a definition is judged as a
// field.write.
// IMPORTANT: Always pass the existing field fetched from the database, not a field provided by the caller.
func (h *AccessControlHook) checkFieldDeleteAccess(rctx request.CTX, field *model.PropertyField, callerID string) error {
	if field.Permissions != nil {
		if isMachineCaller(h.pluginChecker, callerID) {
			if h.permissionsGrantAllows(field, callerID, "", model.PropertyActionFieldWrite) {
				return nil
			}
			return fmt.Errorf("field %s carries permissions and caller %q matches no field.write grant: %w", field.ID, callerID, ErrAccessDenied)
		}
		decideOn, _ := OrphanedFieldForDelete(field, h.pluginChecker)
		if h.permissionsAllows(rctx, decideOn, callerID, "", model.PropertyActionFieldWrite, "") {
			return nil
		}
		return fmt.Errorf("field %s refuses caller %q a field delete: %w", field.ID, callerID, ErrAccessDenied)
	}

	// Unreached in production: every PSAv2/v3 field carries a converted
	// permissions object from backfill or create/update. Fail closed rather
	// than deciding from Attrs owners or source_plugin_id.
	return fmt.Errorf("field %s carries no permissions object: %w", field.ID, ErrAccessDenied)
}

// OrphanedFieldForDelete returns the field a human's delete of field should be
// judged on. A protected field (field.write none) whose source plugin is no
// longer installed would otherwise be undeletable, so it is judged as if
// field.write were sysadmin: the copy is returned with true. Otherwise field
// itself is returned with false. A nil isInstalled counts every plugin as
// installed. Only deletes use this; edits of an orphan stay refused.
func OrphanedFieldForDelete(field *model.PropertyField, isInstalled PluginChecker) (*model.PropertyField, bool) {
	if field == nil || field.Permissions == nil || isInstalled == nil ||
		field.Permissions.Restrictions.TierFor(model.PropertyActionFieldWrite) != model.PermissionLevelNone {
		return field, false
	}
	sourcePluginID, _ := field.Attrs[model.PropertyAttrsSourcePluginID].(string)
	if sourcePluginID == "" || isInstalled(sourcePluginID) {
		return field, false
	}

	// Callers reuse field afterwards (e.g. as an audit's prior state), so the
	// copy must not share the Permissions or Restrictions it changes.
	permissions := *field.Permissions
	var restrictions model.Restrictions
	if permissions.Restrictions != nil {
		restrictions = *permissions.Restrictions
	}
	restrictions.Field.Write = model.PermissionLevelSysadmin
	permissions.Restrictions = &restrictions
	orphan := *field
	orphan.Permissions = &permissions
	return &orphan, true
}

// valueWriteAccessCache memoizes checkValueWriteAccess within one hook call
// that gates several values or fields at once. The human arm resolves role
// and channel/team membership on every call, so without this a batch write
// on one field and target would repeat that resolution once per value.
type valueWriteAccessCache map[[2]string]error

func (c valueWriteAccessCache) check(h *AccessControlHook, rctx request.CTX, mc maskingContext, field *model.PropertyField, callerID, scope, valueTargetID string) error {
	key := [2]string{field.ID, valueTargetID}
	if err, ok := c[key]; ok {
		return err
	}
	err := h.checkValueWriteAccess(rctx, mc, field, callerID, scope, valueTargetID)
	c[key] = err
	return err
}

// checkValueWriteAccess gates a value write: a machine caller is allowed only
// by a matching value.write grant, and a human caller is judged against
// valueTargetID, the object the value hangs off. Once either has admitted the
// write, a masked field still gets a say: checkValueWriteVisibility refuses it
// if the caller cannot see the whole of what is already stored there.
func (h *AccessControlHook) checkValueWriteAccess(rctx request.CTX, mc maskingContext, field *model.PropertyField, callerID, scope, valueTargetID string) error {
	if field.Permissions != nil {
		if isMachineCaller(h.pluginChecker, callerID) {
			if !h.permissionsGrantAllows(field, callerID, scope, model.PropertyActionValueWrite) &&
				!h.lateLinkedSyncAllows(rctx, mc, field, callerID, model.PropertyActionValueWrite) {
				return fmt.Errorf("field %s carries permissions and caller %q acting as scope %q matches no value.write grant: %w", field.ID, callerID, scope, ErrAccessDenied)
			}
		} else if !h.permissionsAllows(rctx, field, callerID, scope, model.PropertyActionValueWrite, valueTargetID) {
			return fmt.Errorf("field %s refuses caller %q a value write on target %q: %w", field.ID, callerID, valueTargetID, ErrAccessDenied)
		}
		return h.checkValueWriteVisibility(rctx, mc, field, callerID, valueTargetID)
	}

	// Unreached in production: every PSAv2/v3 field carries a converted
	// permissions object from backfill or create/update. Fail closed rather
	// than deciding from Attrs owners, protected, or a sync source.
	return fmt.Errorf("field %s carries no permissions object: %w", field.ID, ErrAccessDenied)
}

// getCallerValuesForField retrieves all property values for the caller on a specific field.
func (h *AccessControlHook) getCallerValuesForField(rctx request.CTX, groupID, fieldID, callerID string) ([]*model.PropertyValue, error) {
	if callerID == "" {
		return []*model.PropertyValue{}, nil
	}

	allValues := []*model.PropertyValue{}
	var cursor model.PropertyValueSearchCursor
	iterations := 0

	for {
		iterations++
		if iterations > propertyAccessMaxPaginationIterations {
			return nil, fmt.Errorf("exceeded maximum pagination iterations (%d)", propertyAccessMaxPaginationIterations)
		}

		opts := model.PropertyValueSearchOpts{
			FieldID:   fieldID,
			TargetIDs: []string{callerID},
			PerPage:   propertyAccessPaginationPageSize,
		}

		if !cursor.IsEmpty() {
			opts.Cursor = cursor
		}

		values, err := h.propertyService.searchPropertyValues(rctx, groupID, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to get caller values for field: %w", err)
		}

		allValues = append(allValues, values...)

		if len(values) < propertyAccessPaginationPageSize {
			break
		}

		lastValue := values[len(values)-1]
		cursor = model.PropertyValueSearchCursor{
			PropertyValueID: lastValue.ID,
			CreateAt:        lastValue.CreateAt,
		}
	}

	return allValues, nil
}

// buildOptionRankMap returns a map of option ID to rank for a rank field.
// Options without a rank are skipped.
//
// An empty map means "no option has a rank", which every caller reads as "the
// caller holds no clearance" and answers by hiding. That is the right answer for
// a field whose options were withheld from the read because it has more than
// model.PropertyFieldMaxHydratedOptions of them: the ranks needed to decide what
// the caller may see are simply not here, and on a masking path missing data
// hides rather than shows. Stated as its own branch so a future reader does not
// "fix" the empty map into something permissive.
func buildOptionRankMap(field *model.PropertyField) map[string]int {
	out := map[string]int{}
	if field.Attrs == nil {
		return out
	}
	if model.PropertyFieldOptionsOmitted(field.Attrs) {
		return out
	}
	rawOpts, ok := field.Attrs[model.PropertyFieldAttributeOptions]
	if !ok {
		return out
	}
	opts, err := model.NewPropertyOptionsFromFieldAttrs[*model.CustomProfileAttributesSelectOption](rawOpts)
	if err != nil {
		return out
	}
	for _, o := range opts {
		if o.Rank == nil {
			continue
		}
		out[o.ID] = *o.Rank
	}
	return out
}

// extractOptionIDsFromValue parses a JSON value and extracts option IDs into a set.
func extractOptionIDsFromValue(fieldType model.PropertyFieldType, value []byte) (map[string]struct{}, error) {
	if len(value) == 0 {
		return nil, nil
	}

	optionIDs := make(map[string]struct{})

	switch fieldType {
	case model.PropertyFieldTypeSelect, model.PropertyFieldTypeRank:
		var optionID string
		if err := json.Unmarshal(value, &optionID); err != nil {
			return nil, err
		}
		if optionID != "" {
			optionIDs[optionID] = struct{}{}
		}

	// A graph value holds the options an object is marked with, which is a
	// multiselect value's shape; what differs is the relation between those
	// options, and nothing about parsing them.
	case model.PropertyFieldTypeMultiselect, model.PropertyFieldTypeGraph:
		var ids []string
		if err := json.Unmarshal(value, &ids); err != nil {
			return nil, err
		}
		for _, id := range ids {
			if id != "" {
				optionIDs[id] = struct{}{}
			}
		}

	default:
		return nil, fmt.Errorf("extractOptionIDsFromValue only supports select, multiselect, rank and graph field types, got: %s", fieldType)
	}

	return optionIDs, nil
}

// copyPropertyField returns a copy of a PropertyField with a fresh Attrs map.
// The Attrs copy is shallow: nested slices/maps (notably Attrs["options"])
// share backing storage with the original. That is safe today because
// maskFieldOptions (masking.go) replaces Attrs["options"] wholesale rather
// than mutating in place. A future hook that mutates a nested value in the
// returned copy would also mutate the caller's original — deep-copy those
// entries if that changes.
func (h *AccessControlHook) copyPropertyField(field *model.PropertyField) *model.PropertyField {
	copied := *field
	copied.Attrs = make(model.StringInterface)
	if field.Attrs != nil {
		maps.Copy(copied.Attrs, field.Attrs)
	}
	return &copied
}

// hiddenOptionsFieldCopy returns a copy of field with its option list hidden,
// for a caller who may not read it. A field whose type carries no options is
// copied untouched: HideOptions would otherwise give it an empty option list
// it never had.
//
// The withheld-options marker is restored after hiding, because the store
// keys its option reconciliation on that marker to tell "this field has no
// options" from "this field has too many to inline". A masked field that lost
// it could not be written back at all: a read-modify-write would look
// identical to a caller asserting the field has no options. options_count
// stays deleted -- on a masked field the count is controlled information too.
func (h *AccessControlHook) hiddenOptionsFieldCopy(field *model.PropertyField) *model.PropertyField {
	if !field.Type.SupportsOptions() {
		return h.copyPropertyField(field)
	}
	hidden := h.copyPropertyField(field)
	hidden.HideOptions()
	if model.PropertyFieldOptionsOmitted(field.Attrs) {
		hidden.Attrs[model.PropertyFieldAttributeOptionsOmitted] = true
	}
	return hidden
}

// getCallerOptionIDsForField retrieves the caller's values for a field and extracts all option IDs.
func (h *AccessControlHook) getCallerOptionIDsForField(rctx request.CTX, groupID, fieldID, callerID string, fieldType model.PropertyFieldType) (map[string]struct{}, error) {
	callerValues, err := h.getCallerValuesForField(rctx, groupID, fieldID, callerID)
	if err != nil {
		return make(map[string]struct{}), err
	}

	if len(callerValues) == 0 {
		return make(map[string]struct{}), nil
	}

	callerOptionIDs := make(map[string]struct{})
	for _, val := range callerValues {
		optionIDs, err := extractOptionIDsFromValue(fieldType, val.Value)
		if err == nil && optionIDs != nil {
			for optionID := range optionIDs {
				callerOptionIDs[optionID] = struct{}{}
			}
		}
	}

	return callerOptionIDs, nil
}

// applyFieldReadAccessControl applies read access control to a single field.
// A caller who holds option.read gets the field back, its option list
// filtered to what masking allows them to see; a caller who does not is
// still given the field itself -- field.read is left unenforced -- with its
// option list hidden.
//
// c is the masking context for the batch this field read is part of --
// callers that read one field at a time still build one, of one field, so
// there is a single path through the masking resolution.
func (h *AccessControlHook) applyFieldReadAccessControl(rctx request.CTX, c maskingContext, field *model.PropertyField, callerID string) *model.PropertyField {
	scope := h.extractActingAsScope(rctx)
	if !h.permissionsAllows(rctx, field, callerID, scope, model.PropertyActionOptionRead, "") {
		// Denied: the field itself is still returned -- field.read is left
		// unenforced -- only its option list is hidden. An unconverted
		// row (Permissions == nil) takes this arm for every machine and
		// ordinary human; a local-mode admin is admitted by the ladder
		// even without a permissions object, so policy authoring can
		// still see the option names a rank comparison desugars against.
		return h.hiddenOptionsFieldCopy(field)
	}
	if field.Permissions == nil {
		return field
	}
	fm, err := c.resolve(h, rctx, field)
	if err != nil {
		rctx.Logger().Error(
			"Hiding a property field's options because its masking could not be resolved",
			mlog.String("field_id", field.ID),
			mlog.Err(err),
		)
		return h.hiddenOptionsFieldCopy(field)
	}
	if fm.masking == nil || h.exempt(rctx, fm.masking.Except, callerID) {
		return field
	}
	return h.maskFieldOptions(rctx, c, field, fm, callerID)
}

// applyFieldReadAccessControlToList applies read access control to a list of
// fields, sharing one masking context across the batch: a holdings search a
// field's masking needs runs once for every field that shares the same
// holdings field, and each field's masking is resolved once rather than once
// per call into it. The template lookup a linked field's resolution makes is
// not shared -- maskingContext has no template cache -- so fields linked to
// the same template each pay their own template read.
func (h *AccessControlHook) applyFieldReadAccessControlToList(rctx request.CTX, fields []*model.PropertyField, callerID string) []*model.PropertyField {
	if len(fields) == 0 {
		return fields
	}

	c := newMaskingContext()
	filtered := make([]*model.PropertyField, 0, len(fields))
	for _, field := range fields {
		filtered = append(filtered, h.applyFieldReadAccessControl(rctx, c, field, callerID))
	}

	return filtered
}

// getFieldsForValues fetches all unique fields associated with the given values.
func (h *AccessControlHook) getFieldsForValues(rctx request.CTX, values []*model.PropertyValue) (map[string]*model.PropertyField, error) {
	if len(values) == 0 {
		return make(map[string]*model.PropertyField), nil
	}

	groupAndFieldIDs := make(map[string]map[string]struct{})
	for _, value := range values {
		if groupAndFieldIDs[value.GroupID] == nil {
			groupAndFieldIDs[value.GroupID] = make(map[string]struct{})
		}
		groupAndFieldIDs[value.GroupID][value.FieldID] = struct{}{}
	}

	fieldMap := make(map[string]*model.PropertyField)
	for groupID, fieldIDs := range groupAndFieldIDs {
		fieldIDSlice := make([]string, 0, len(fieldIDs))
		for fieldID := range fieldIDs {
			fieldIDSlice = append(fieldIDSlice, fieldID)
		}

		fields, err := h.propertyService.getPropertyFields(rctx, groupID, fieldIDSlice)
		if err != nil {
			return nil, fmt.Errorf("failed to fetch fields for values: %w", err)
		}

		for _, field := range fields {
			fieldMap[field.ID] = field
		}
	}

	return fieldMap, nil
}

// applyValueReadAccessControl applies read access control to a list of values.
func (h *AccessControlHook) applyValueReadAccessControl(rctx request.CTX, values []*model.PropertyValue, callerID string) ([]*model.PropertyValue, error) {
	if len(values) == 0 {
		return values, nil
	}

	fieldMap, err := h.getFieldsForValues(rctx, values)
	if err != nil {
		return nil, fmt.Errorf("applyValueReadAccessControl: %w", err)
	}

	scope := h.extractActingAsScope(rctx)
	mc := newMaskingContext()

	filtered := make([]*model.PropertyValue, 0, len(values))
	for _, value := range values {
		field, exists := fieldMap[value.FieldID]
		if !exists {
			return nil, fmt.Errorf("applyValueReadAccessControl: field not found for value %s", value.ID)
		}

		if !h.permissionsAllows(rctx, field, callerID, scope, model.PropertyActionValueRead, value.TargetID) &&
			!h.lateLinkedSyncAllows(rctx, mc, field, callerID, model.PropertyActionValueRead) {
			continue
		}
		if field.Permissions == nil {
			filtered = append(filtered, value)
			continue
		}

		fm, err := mc.resolve(h, rctx, field)
		if err != nil {
			// Hide, as for a filter failure below: a field whose masking
			// cannot be resolved must not fail the read of every other
			// field's values.
			logMaskingFailure(rctx, field, value, err)
			continue
		}
		if fm.masking == nil || h.exempt(rctx, fm.masking.Except, callerID) {
			filtered = append(filtered, value)
			continue
		}
		maskedValue, err := h.maskValue(rctx, mc, field, fm, value, callerID)
		if err != nil {
			// Hide rather than fail the read: what one value's filter could not
			// establish must not turn into an error for the whole list.
			logMaskingFailure(rctx, field, value, err)
		} else if maskedValue != nil {
			filtered = append(filtered, maskedValue)
		}
	}

	return filtered, nil
}
