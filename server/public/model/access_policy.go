// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package model

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/pkg/errors"
	"golang.org/x/mod/semver"
)

const (
	AccessControlPolicyTypeParent        = "parent"
	AccessControlPolicyTypeChannel       = "channel"
	AccessControlPolicyTypePermission    = "permission"
	AccessControlPolicyTypeTeam          = "team"
	AccessControlPolicyTypeSystemSetting = "system_setting"

	MaxPolicyNameLength = 128

	// PluginAccessControlPolicyTypeSeparator separates the owning plugin ID
	// from the resource-type segment of a plugin-owned policy type, e.g.
	// "mattermost-ai:agent". Ownership is encoded in the key itself, so core
	// treats these types opaquely.
	PluginAccessControlPolicyTypeSeparator = ":"

	// MaxPluginResourceTypeLength bounds the resource-type segment of a
	// plugin-owned policy type.
	MaxPluginResourceTypeLength = 64

	// MaxPolicyTypeLength bounds a whole policy type to the width of the
	// AccessControlPolicies.Type column. A valid plugin ID alone can exceed
	// it, so the combined key must be bounded here or an otherwise-valid type
	// would fail at insert time instead of validation.
	MaxPolicyTypeLength = 128

	// MaxPolicyActionLength bounds an action name.
	MaxPolicyActionLength = 64

	AccessControlPolicyVersionV0_1 = "v0.1"
	AccessControlPolicyVersionV0_2 = "v0.2"
	AccessControlPolicyVersionV0_3 = "v0.3"
	AccessControlPolicyVersionV0_4 = "v0.4"
	AccessControlPolicyVersionV0_5 = "v0.5"
	AccessControlPolicyVersionV0_6 = "v0.6"

	AccessControlPolicyActionMembership              = "membership"
	AccessControlPolicyActionUploadFileAttachment    = "upload_file_attachment"
	AccessControlPolicyActionDownloadFileAttachment  = "download_file_attachment"
	AccessControlPolicyActionChannelReadAccess       = "channel_read_access"
	AccessControlPolicyActionChannelWriteAccess      = "channel_write_access"
	AccessControlPolicyActionChannelManagementAccess = "channel_management_access"
	AccessControlPolicyActionCreateBurnOnReadPost    = "create_burn_on_read_post"

	AccessControlPolicyScopeTeam = "team"

	// AccessControlPolicyRoleSystemBot targets a permission policy at bot
	// accounts. It is a permission-policy-only role, not an RBAC role: no Role
	// row exists for it and it is never assigned to a user. The policy engine
	// resolves it for bot subjects ahead of their system role.
	AccessControlPolicyRoleSystemBot = "system_bot"

	// AccessControlRuleMetadataAutoAdd opts a resource into the membership
	// sync job's add pass. It lives on the membership rule rather than on the
	// policy so the setting travels with the rule it governs. The value is one
	// of the AccessControlAutoAdd* modes; an absent key means no auto-adding.
	AccessControlRuleMetadataAutoAdd = "auto_add"

	// AccessControlAutoAddAlways re-evaluates on every sync pass, so a user who
	// starts matching is added even long after the policy was written.
	AccessControlAutoAddAlways = "always"

	// AccessControlRuleMetadataValues maps each ClientConfig key in a
	// system_setting rule's Actions to its typed override value.
	AccessControlRuleMetadataValues = "values"
)

// allowedRuleMetadataKeys is the set of keys permitted in
// AccessControlPolicyRule.Metadata. Unknown keys are rejected so the bag stays
// a reviewed surface rather than arbitrary client storage; since keys are
// unique, this also bounds the map size.
var allowedRuleMetadataKeys = map[string]bool{
	AccessControlRuleMetadataAutoAdd: true,
	AccessControlRuleMetadataValues:  true,
}

// AccessControlAutoAddModes lists every recognized auto-add mode. Adding a mode
// here is what makes it valid on the wire and searchable in the store.
var AccessControlAutoAddModes = []string{
	AccessControlAutoAddAlways,
}

var permissionPolicyAllowedRoles = []string{
	SystemAdminRoleId,
	SystemGuestRoleId,
	SystemUserRoleId,
	AccessControlPolicyRoleSystemBot,
}

// IsValidAccessControlAutoAddMode reports whether mode is a recognized auto-add
// mode. The empty string is not a mode: auto-add off is the absence of the key.
func IsValidAccessControlAutoAddMode(mode string) bool {
	return slices.Contains(AccessControlAutoAddModes, mode)
}

// System permission actions are added directly to allowedActionsV0_3 without
// separate type or role checks in IsValid: SavePolicy and PermissionPolicyCache
// already handle version upgrades, membership rules, and the four built-in
// system roles, leaving raw API saves on other roles or policy types as harmless
// no-ops (matching existing file actions). Eventually allowedActionsV0_3 will be
// the sole check governing permission policy actions.
var allowedActionsV0_3 = map[string]bool{
	AccessControlPolicyActionMembership:              true,
	AccessControlPolicyActionUploadFileAttachment:    true,
	AccessControlPolicyActionDownloadFileAttachment:  true,
	AccessControlPolicyActionChannelReadAccess:       true,
	AccessControlPolicyActionChannelWriteAccess:      true,
	AccessControlPolicyActionChannelManagementAccess: true,
	AccessControlPolicyActionCreateBurnOnReadPost:    true,
}

// allowedChannelRolesV0_4 is the set of channel-scoped roles that may appear
// on a v0.4 channel resource policy rule.
var allowedChannelRolesV0_4 = map[string]bool{
	ChannelGuestRoleId: true,
	ChannelUserRoleId:  true,
	ChannelAdminRoleId: true,
}

// allowedPermissionActionsV0_4 is the set of non-membership actions that may
// appear on a v0.4 channel resource policy rule. Each such rule must carry a
// channel-scoped role.
var allowedPermissionActionsV0_4 = map[string]bool{
	AccessControlPolicyActionUploadFileAttachment:    true,
	AccessControlPolicyActionDownloadFileAttachment:  true,
	AccessControlPolicyActionChannelReadAccess:       true,
	AccessControlPolicyActionChannelWriteAccess:      true,
	AccessControlPolicyActionChannelManagementAccess: true,
	AccessControlPolicyActionCreateBurnOnReadPost:    true,
}

// IsPermissionAction reports whether the given action is a non-membership
// permission action governed by a v0.4 channel rule.
func IsPermissionAction(action string) bool {
	return allowedPermissionActionsV0_4[action]
}

// channelPermissionActions are the permission actions that govern access to a
// channel itself, gated by the ChannelPermissionActions feature flag.
var channelPermissionActions = map[string]bool{
	AccessControlPolicyActionChannelReadAccess:       true,
	AccessControlPolicyActionChannelWriteAccess:      true,
	AccessControlPolicyActionChannelManagementAccess: true,
}

// IsChannelPermissionAction reports whether the given action is one of the
// channel permission actions gated by the ChannelPermissionActions feature flag.
func IsChannelPermissionAction(action string) bool {
	return channelPermissionActions[action]
}

// pluginResourceTypeRe constrains the resource-type segment of a plugin-owned
// policy type to the same charset as a plugin ID.
var pluginResourceTypeRe = regexp.MustCompile(ValidIdRegex)

// policyActionRe constrains action names to lowercase alphanumeric segments
// joined by single underscores, matching the shape of the built-in actions
// (membership, upload_file_attachment). It rejects the "*" wildcard.
var policyActionRe = regexp.MustCompile(`^[a-z0-9]+(_[a-z0-9]+)*$`)

// SplitPluginAccessControlPolicyType splits a plugin-owned policy type into
// its owning plugin ID and resource-type segment. ok is false unless both
// segments are well formed.
func SplitPluginAccessControlPolicyType(policyType string) (pluginID string, resourceType string, ok bool) {
	if len(policyType) > MaxPolicyTypeLength {
		return "", "", false
	}
	pluginID, resourceType, found := strings.Cut(policyType, PluginAccessControlPolicyTypeSeparator)
	if !found || !IsValidPluginId(pluginID) {
		return "", "", false
	}
	if resourceType == "" || len(resourceType) > MaxPluginResourceTypeLength || !pluginResourceTypeRe.MatchString(resourceType) {
		return "", "", false
	}
	return pluginID, resourceType, true
}

// IsPluginAccessControlPolicyType reports whether policyType is a well-formed
// plugin-owned resource-policy type ("<pluginID>:<resourceType>").
func IsPluginAccessControlPolicyType(policyType string) bool {
	_, _, ok := SplitPluginAccessControlPolicyType(policyType)
	return ok
}

// PluginOwnsAccessControlPolicyType reports whether policyType is a
// well-formed plugin policy type whose plugin-ID prefix is pluginID. The
// prefix is the entire ownership check. The comparison is exact: the stored
// type is matched byte-for-byte everywhere (delete, evaluation), so accepting
// case variants here would let a mixed-case type be read but never deleted or
// evaluated.
func PluginOwnsAccessControlPolicyType(pluginID, policyType string) bool {
	owner, _, ok := SplitPluginAccessControlPolicyType(policyType)
	return ok && owner == pluginID
}

// IsValidPolicyAction reports whether action is a well-formed action name.
// Plugin policies choose their own action names, so core validates only the
// format.
func IsValidPolicyAction(action string) bool {
	return len(action) <= MaxPolicyActionLength && policyActionRe.MatchString(action)
}

// HasPermissionRuleAction reports whether any rule on this policy carries a
// non-membership permission action. API4 uses it to reject channel policies
// with permission rules while the ChannelPermissionPolicies flag is off.
// Safe to call on a nil policy.
func (p *AccessControlPolicy) HasPermissionRuleAction() bool {
	if p == nil {
		return false
	}
	for i := range p.Rules {
		if slices.ContainsFunc(p.Rules[i].Actions, IsPermissionAction) {
			return true
		}
	}
	return false
}

// HasChannelPermissionAction reports whether any rule on this policy carries a
// channel permission action. API4 uses it to reject such policies while the
// ChannelPermissionActions flag is off. Safe to call on a nil policy.
func (p *AccessControlPolicy) HasChannelPermissionAction() bool {
	if p == nil {
		return false
	}
	for i := range p.Rules {
		if slices.ContainsFunc(p.Rules[i].Actions, IsChannelPermissionAction) {
			return true
		}
	}
	return false
}

// AccessControlAttribute represents a user attribute with its name and possible values
type AccessControlAttribute struct {
	Attribute PropertyField `json:"attribute"`
	Values    []string      `json:"values"`
}

type AccessControlPolicyTestResponse struct {
	Users []*User `json:"users"`
	Total int64   `json:"total"`
}

type GetAccessControlPolicyOptions struct {
	Type     string                    `json:"type"`
	ParentID string                    `json:"parent_id"`
	Cursor   AccessControlPolicyCursor `json:"cursor"`
	Limit    int                       `json:"limit"`
}

type AccessControlPolicySearch struct {
	Term            string                    `json:"term"`
	Type            string                    `json:"type"`
	ExcludeTypes    []string                  `json:"-"`
	ParentID        string                    `json:"parent_id"`
	IDs             []string                  `json:"ids"`
	Cursor          AccessControlPolicyCursor `json:"cursor"`
	Limit           int                       `json:"limit"`
	IncludeChildren bool                      `json:"include_children"`
	Active          bool                      `json:"active"`
	// AutoAdd filters on whether the membership rule sets any auto_add mode. Nil
	// means no filter; the pointer distinguishes "unset" from an explicit false.
	AutoAdd *bool    `json:"auto_add,omitempty"`
	TeamID  string   `json:"team_id"`
	Scope   string   `json:"scope,omitempty"`
	ScopeID string   `json:"scope_id,omitempty"`
	Actions []string `json:"actions"`
}

type AccessControlPolicyCursor struct {
	ID string `json:"id"`
}

type AccessControlPoliciesWithCount struct {
	Policies []*AccessControlPolicy `json:"policies"`
	Total    int64                  `json:"total"`
}

type AccessControlPolicy struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Active   bool   `json:"active"`
	CreateAt int64  `json:"create_at"`

	Revision int    `json:"revision"`
	Version  string `json:"version"`

	Roles   []string                  `json:"roles"`
	Imports []string                  `json:"imports"`
	Rules   []AccessControlPolicyRule `json:"rules"`

	Scope   string `json:"scope,omitempty"`    // "" (system) or "team"
	ScopeID string `json:"scope_id,omitempty"` // team ID when scope="team"

	Props map[string]any `json:"props"` // add auto-sync property here, also maybe the attributes being used in the expression
}

type AccessControlPolicyRule struct {
	Actions    []string `json:"actions"`
	Expression string   `json:"expression"`
	// Name is an admin-facing label for the rule. Required for v0.4 permission
	// rules and must be unique within the same policy.
	Name string `json:"name,omitempty"`
	// Role is the channel-scoped role this rule applies to (channel_guest,
	// channel_user, channel_admin) for v0.4 permission rules. Membership rules
	// must leave this empty.
	Role string `json:"role,omitempty"`
	// Metadata carries per-rule settings that do not participate in CEL
	// evaluation. Keys are restricted to allowedRuleMetadataKeys. Use the
	// accessors rather than reading the map directly.
	Metadata map[string]any `json:"metadata,omitempty"`
}

// IsMembershipRule reports whether the rule fills its policy's single
// membership slot. v0.3+ membership rules carry the membership action and no
// Name; legacy v0.1/v0.2 policies used the wildcard "*" for the same role, so
// both anchor the same slot.
func (r *AccessControlPolicyRule) IsMembershipRule() bool {
	if r == nil || r.Name != "" {
		return false
	}
	return slices.Contains(r.Actions, AccessControlPolicyActionMembership) ||
		slices.Contains(r.Actions, "*")
}

// AutoAddMode returns how this rule adds matching users to its resource, or ""
// when it does not. An unrecognized stored value reads as off: validation
// rejects it on write, and failing closed is the safe direction for a mode the
// running server does not know how to honour.
func (r *AccessControlPolicyRule) AutoAddMode() string {
	if r == nil {
		return ""
	}
	mode, ok := r.Metadata[AccessControlRuleMetadataAutoAdd].(string)
	if !ok || !IsValidAccessControlAutoAddMode(mode) {
		return ""
	}
	return mode
}

// AutoAdd reports whether this rule opts its resource into the membership sync
// job's add pass, in any mode.
func (r *AccessControlPolicyRule) AutoAdd() bool {
	return r.AutoAddMode() != ""
}

// SetAutoAddMode records the auto-add mode. Only a recognized mode is persisted:
// anything else deletes the key and drops an emptied map, which keeps the stored
// JSON canonical for the containment predicate the store filters on.
func (r *AccessControlPolicyRule) SetAutoAddMode(mode string) {
	if r == nil {
		return
	}
	if !IsValidAccessControlAutoAddMode(mode) {
		delete(r.Metadata, AccessControlRuleMetadataAutoAdd)
		if len(r.Metadata) == 0 {
			r.Metadata = nil
		}
		return
	}
	if r.Metadata == nil {
		r.Metadata = make(map[string]any, 1)
	}
	r.Metadata[AccessControlRuleMetadataAutoAdd] = mode
}

// IsMetadataCarrier reports whether the rule exists only to hold metadata. A
// membership rule with no expression governs nothing, because the engine skips
// empty expressions when it compiles a policy.
func (r *AccessControlPolicyRule) IsMetadataCarrier() bool {
	return r != nil && strings.TrimSpace(r.Expression) == "" && r.IsMembershipRule()
}

// Values returns a shallow copy of the setting-key-to-value map stored in
// Metadata, or nil when unset or malformed.
func (r *AccessControlPolicyRule) Values() map[string]any {
	if r == nil {
		return nil
	}
	typed, ok := r.Metadata[AccessControlRuleMetadataValues].(map[string]any)
	if !ok || len(typed) == 0 {
		return nil
	}
	return maps.Clone(typed)
}

// SetValues records the setting-key-to-value map in Metadata. An empty map
// deletes the key and drops an emptied Metadata bag to keep stored JSON canonical.
func (r *AccessControlPolicyRule) SetValues(values map[string]any) {
	if r == nil {
		return
	}
	if len(values) == 0 {
		delete(r.Metadata, AccessControlRuleMetadataValues)
		if len(r.Metadata) == 0 {
			r.Metadata = nil
		}
		return
	}
	if r.Metadata == nil {
		r.Metadata = make(map[string]any, 1)
	}
	r.Metadata[AccessControlRuleMetadataValues] = maps.Clone(values)
}

// validateMetadata enforces the metadata contract: only known keys, correctly
// typed, auto_add restricted to the membership rule the sync job reads, and
// values restricted to system_setting rules. An empty auto_add is accepted as
// "off" — clients turn the setting off that way — though the accessors
// canonicalize it to the absence of the key on write.
func (r *AccessControlPolicyRule) validateMetadata(policyType string) *AppError {
	for key, value := range r.Metadata {
		if !allowedRuleMetadataKeys[key] {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_key.app_error", nil, fmt.Sprintf("unrecognized rule metadata key: %q", key), 400)
		}

		switch key {
		case AccessControlRuleMetadataAutoAdd:
			mode, ok := value.(string)
			if !ok {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_auto_add_type.app_error", nil, "auto_add must be a string", 400)
			}
			if mode != "" && !IsValidAccessControlAutoAddMode(mode) {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_auto_add_mode.app_error", map[string]any{"Mode": mode}, fmt.Sprintf("unrecognized auto_add mode: %q", mode), 400)
			}
			if !r.IsMembershipRule() {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_auto_add.app_error", nil, "auto_add is only valid on the policy's membership rule", 400)
			}
		case AccessControlRuleMetadataValues:
			if _, ok := value.(map[string]any); !ok {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_values_type.app_error", nil, "values must be a map of setting keys to values", 400)
			}
			if policyType != AccessControlPolicyTypeSystemSetting {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_values.app_error", nil, "values is only valid on system_setting policy rules", 400)
			}
		}
	}

	return nil
}

// MembershipRule returns the policy's membership rule, or nil when it has none.
// The pointer aliases the slice element so callers can update metadata in place.
func (p *AccessControlPolicy) MembershipRule() *AccessControlPolicyRule {
	if p == nil {
		return nil
	}
	for i := range p.Rules {
		if p.Rules[i].IsMembershipRule() {
			return &p.Rules[i]
		}
	}
	return nil
}

// EffectiveRules returns the rules that contribute to policy evaluation,
// skipping metadata carriers. Callers asking "does this policy define anything?"
// want this rather than the raw Rules slice.
func (p *AccessControlPolicy) EffectiveRules() []AccessControlPolicyRule {
	if p == nil {
		return nil
	}

	rules := make([]AccessControlPolicyRule, 0, len(p.Rules))
	for _, rule := range p.Rules {
		if !rule.IsMetadataCarrier() {
			rules = append(rules, rule)
		}
	}

	return rules
}

// HasEffectiveRules reports whether the policy declares any rule that
// contributes to evaluation.
func (p *AccessControlPolicy) HasEffectiveRules() bool {
	if p == nil {
		return false
	}
	for i := range p.Rules {
		if !p.Rules[i].IsMetadataCarrier() {
			return true
		}
	}
	return false
}

// AutoAddMode returns how this policy adds matching users to its resource, or
// "" when it does not. Auto-add is never inherited from an imported parent: the
// parent's value is only a template applied when the policy is assigned, so each
// channel and team owns its own setting thereafter.
func (p *AccessControlPolicy) AutoAddMode() string {
	return p.MembershipRule().AutoAddMode()
}

// AutoAddMembers reports whether this policy opts its resource into the
// membership sync job's add pass, in any mode.
func (p *AccessControlPolicy) AutoAddMembers() bool {
	return p.AutoAddMode() != ""
}

// SetAutoAddMode records the auto-add mode on the policy's membership rule,
// appending an expression-less carrier rule when the policy has none. The
// carrier is how a child policy that only imports a parent holds its own
// setting; it contributes nothing to evaluation because the engine skips empty
// expressions when compiling.
func (p *AccessControlPolicy) SetAutoAddMode(mode string) {
	if p == nil {
		return
	}

	if rule := p.MembershipRule(); rule != nil {
		rule.SetAutoAddMode(mode)
		return
	}

	if !IsValidAccessControlAutoAddMode(mode) {
		return
	}

	carrier := AccessControlPolicyRule{Actions: []string{AccessControlPolicyActionMembership}}
	carrier.SetAutoAddMode(mode)
	p.Rules = append(p.Rules, carrier)
}

// PruneInertMembershipRule removes a membership rule that has neither an
// expression nor any metadata left to carry, so clearing an expression and
// turning auto-add off doesn't leave an inert rule in the stored JSON.
func (p *AccessControlPolicy) PruneInertMembershipRule() {
	if p == nil {
		return
	}

	p.Rules = slices.DeleteFunc(p.Rules, func(rule AccessControlPolicyRule) bool {
		return rule.IsMetadataCarrier() && len(rule.Metadata) == 0
	})
}

type CELExpressionError struct {
	Line    int    `json:"line"`
	Column  int    `json:"column"`
	Message string `json:"message"`
}

type AccessControlQueryResult struct {
	MatchedSubjectIDs []string `json:"matched_subject_ids"`
}

// AccessControlPolicyActiveUpdate represents a single policy's active status
// update as it arrives on the wire.
//
// Deprecated: the active flag no longer drives auto-adding members. The field is
// kept so existing clients keep working and is translated into an
// AccessControlPolicyAutoAddUpdate on the way in.
type AccessControlPolicyActiveUpdate struct {
	ID     string `json:"id"`
	Active bool   `json:"active"`
}

// AccessControlPolicyAutoAddUpdate requests a change to a single policy's
// auto-add-members setting. An empty AutoAdd turns auto-adding off.
type AccessControlPolicyAutoAddUpdate struct {
	ID      string `json:"id"`
	AutoAdd string `json:"auto_add"`
}

// AccessControlPolicyActiveUpdateRequest is used in the API to update active status for multiple policies.
type AccessControlPolicyActiveUpdateRequest struct {
	Entries []AccessControlPolicyActiveUpdate `json:"entries"`
	TeamID  string                            `json:"team_id,omitempty"`
}

func (r *AccessControlPolicyActiveUpdateRequest) Auditable() map[string]any {
	entries := make([]map[string]any, 0, len(r.Entries))
	for _, entry := range r.Entries {
		entries = append(entries, map[string]any{
			"id":     entry.ID,
			"active": entry.Active,
		})
	}
	result := map[string]any{
		"entries": entries,
	}
	if r.TeamID != "" {
		result["team_id"] = r.TeamID
	}
	return result
}

func (p *AccessControlPolicy) IsValid() *AppError {
	if p.Scope != "" || p.ScopeID != "" {
		if appErr := p.validateScope(); appErr != nil {
			return appErr
		}
	}

	switch p.Version {
	case AccessControlPolicyVersionV0_1:
		return p.accessPolicyVersionV0_1()
	case AccessControlPolicyVersionV0_2:
		return p.accessPolicyVersionV0_2()
	case AccessControlPolicyVersionV0_3:
		return p.accessPolicyVersionV0_3()
	case AccessControlPolicyVersionV0_4:
		return p.accessPolicyVersionV0_4()
	case AccessControlPolicyVersionV0_5:
		return p.accessPolicyVersionV0_5()
	case AccessControlPolicyVersionV0_6:
		return p.accessPolicyVersionV0_6()
	default:
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}
}

func (p *AccessControlPolicy) validateScope() *AppError {
	switch p.Scope {
	case "":
		if p.ScopeID != "" {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.scope_id_without_scope.app_error", nil, "", 400)
		}
	case AccessControlPolicyScopeTeam:
		if !IsValidId(p.ScopeID) {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.scope_id.app_error", nil, "", 400)
		}
	default:
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.scope.app_error", nil, "", 400)
	}
	return nil
}

func (p *AccessControlPolicy) accessPolicyVersionV0_1() *AppError {
	if !slices.Contains([]string{AccessControlPolicyTypeParent, AccessControlPolicyTypeChannel}, p.Type) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	if p.Type == AccessControlPolicyTypeParent && (p.Name == "" || len(p.Name) > MaxPolicyNameLength) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	switch p.Type {
	case AccessControlPolicyTypeParent:
		if len(p.Rules) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
		}

		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeChannel:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}

		if len(p.Rules) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
		}

		if len(p.Imports) > 1 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	}

	for _, rule := range p.Rules {
		if _, hasValues := rule.Metadata[AccessControlRuleMetadataValues]; hasValues {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_values.app_error", nil, "values is only valid on system_setting policy rules", 400)
		}
	}

	return nil
}

func (p *AccessControlPolicy) accessPolicyVersionV0_2() *AppError {
	if !slices.Contains([]string{AccessControlPolicyTypeParent, AccessControlPolicyTypeChannel}, p.Type) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	if p.Type == AccessControlPolicyTypeParent && (p.Name == "" || len(p.Name) > MaxPolicyNameLength) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	switch p.Type {
	case AccessControlPolicyTypeParent:
		if len(p.Rules) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
		}

		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeChannel:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
	}

	for _, rule := range p.Rules {
		if _, hasValues := rule.Metadata[AccessControlRuleMetadataValues]; hasValues {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_values.app_error", nil, "values is only valid on system_setting policy rules", 400)
		}
	}

	return nil
}

// validatePermissionPolicyRoles requires exactly one non-blank role.
func validatePermissionPolicyRoles(roles []string) *AppError {
	if len(roles) != 1 || strings.TrimSpace(roles[0]) == "" {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.roles.app_error", nil, "", 400)
	}
	return nil
}

func (p *AccessControlPolicy) accessPolicyVersionV0_3() *AppError {
	if !slices.Contains([]string{AccessControlPolicyTypeParent, AccessControlPolicyTypeChannel, AccessControlPolicyTypePermission, AccessControlPolicyTypeTeam}, p.Type) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	if (p.Type == AccessControlPolicyTypeParent || p.Type == AccessControlPolicyTypePermission) && (p.Name == "" || len(p.Name) > MaxPolicyNameLength) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	switch p.Type {
	case AccessControlPolicyTypeParent:
		if len(p.Rules) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
		}

		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeChannel:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeTeam:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypePermission:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}

		// Permissions are only allowed to be applied to a single role as of v0.3
		// role hierarchy is resolved at the PDP
		if err := validatePermissionPolicyRoles(p.Roles); err != nil {
			return err
		}

		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	}

	for _, rule := range p.Rules {
		if len(rule.Actions) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, "actions must not be empty", 400)
		}
		for _, action := range rule.Actions {
			if !allowedActionsV0_3[action] {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, fmt.Sprintf("unrecognized action: %s", action), 400)
			}
		}
		if slices.Contains(rule.Actions, AccessControlPolicyActionMembership) && strings.Contains(rule.Expression, "user.session") {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.session_attribute_on_membership.app_error", nil, "", 400)
		}
		// The channel-access actions only make sense where the policy resolves to a
		// channel: a system permission policy, or a channel resource policy. On a
		// parent or team policy the rule would be stored under the unscoped rule key
		// and evaluated for the wrong subjects. v0.4 already rejects every
		// permission action outside channel policies; v0.3 has no such check,
		// and tightening it for the channel-access actions alone avoids changing how
		// existing file-action policies validate.
		if slices.Contains(rule.Actions, AccessControlPolicyActionChannelReadAccess) &&
			p.Type != AccessControlPolicyTypePermission && p.Type != AccessControlPolicyTypeChannel {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.channel_read_access_type.app_error", nil, fmt.Sprintf("channel_read_access is not allowed on %s policies", p.Type), 400)
		}
		if slices.Contains(rule.Actions, AccessControlPolicyActionChannelWriteAccess) &&
			p.Type != AccessControlPolicyTypePermission && p.Type != AccessControlPolicyTypeChannel {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.channel_write_access_type.app_error", nil, fmt.Sprintf("channel_write_access is not allowed on %s policies", p.Type), 400)
		}
		if slices.Contains(rule.Actions, AccessControlPolicyActionChannelManagementAccess) &&
			p.Type != AccessControlPolicyTypePermission && p.Type != AccessControlPolicyTypeChannel {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.channel_management_access_type.app_error", nil, fmt.Sprintf("channel_management_access is not allowed on %s policies", p.Type), 400)
		}
		// The PDP resolves a system permission policy for a subject's built-in system role
		// (system_admin, system_guest or system_user, whatever custom roles the user also
		// holds), and for a bot tries system_bot first, falling back to its system role when
		// no system_bot policy covers the action. Its rules are matched without a channel
		// role. A channel-access rule on any other role, or one carrying a rule role (the
		// channel-policy shape), would save but never apply, and for a read rule an admin
		// would believe the channel restricted when it isn't.
		if p.Type == AccessControlPolicyTypePermission && slices.ContainsFunc(rule.Actions, IsChannelPermissionAction) {
			if len(p.Roles) != 1 || !slices.Contains(permissionPolicyAllowedRoles, p.Roles[0]) {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.channel_access_policy_role.app_error", nil, fmt.Sprintf("channel access actions require a %s, %s, %s or %s policy role", SystemUserRoleId, SystemGuestRoleId, SystemAdminRoleId, AccessControlPolicyRoleSystemBot), 400)
			}
			if rule.Role != "" {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.channel_access_rule_role.app_error", nil, "a channel access rule on a permission policy must not carry a rule role", 400)
			}
		}

		if appErr := rule.validateRuleContract(p.Type); appErr != nil {
			return appErr
		}
	}

	return nil
}

// validateRuleContract holds the per-rule checks shared by v0.3, v0.4, and
// v0.6: the metadata contract, plus the rule that an expression-less rule is
// only meaningful on the membership slot, where it acts as a metadata carrier.
// Anywhere else an empty expression governs nothing and is an authoring error.
func (r *AccessControlPolicyRule) validateRuleContract(policyType string) *AppError {
	if appErr := r.validateMetadata(policyType); appErr != nil {
		return appErr
	}

	if strings.TrimSpace(r.Expression) == "" && !r.IsMembershipRule() {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_expression.app_error", nil, "only a membership rule may omit its expression", 400)
	}

	return nil
}

// accessPolicyVersionV0_4 validates a v0.4 policy. v0.4 extends v0.3 by
// allowing channel resource policies to carry channel-role-scoped permission
// rules alongside membership rules.
//
// Constraints layered on top of v0.3:
//   - Permission action rules MUST carry a non-empty Name (unique within the
//     policy) and a Role in {channel_guest, channel_user, channel_admin}.
//   - Membership rules MUST NOT carry a Role and MUST be alone in their rule
//     entry (cannot be combined with permission actions).
//   - Permission action rules are only allowed on `channel` policy types.
//     `parent` and system `permission` policy types remain membership-only at
//     v0.4 (multi-action support there is a follow-up iteration).
func (p *AccessControlPolicy) accessPolicyVersionV0_4() *AppError {
	if !slices.Contains([]string{AccessControlPolicyTypeParent, AccessControlPolicyTypeChannel, AccessControlPolicyTypePermission, AccessControlPolicyTypeTeam}, p.Type) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	if (p.Type == AccessControlPolicyTypeParent || p.Type == AccessControlPolicyTypePermission) && (p.Name == "" || len(p.Name) > MaxPolicyNameLength) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	switch p.Type {
	case AccessControlPolicyTypeParent:
		if len(p.Rules) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
		}
		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeChannel:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypeTeam:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
	case AccessControlPolicyTypePermission:
		if len(p.Rules) == 0 && len(p.Imports) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules_imports.app_error", nil, "", 400)
		}
		if err := validatePermissionPolicyRoles(p.Roles); err != nil {
			return err
		}
		if len(p.Imports) > 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
		}
	}

	seenNames := make(map[string]struct{})
	for _, rule := range p.Rules {
		if len(rule.Actions) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, "actions must not be empty", 400)
		}

		hasMembership := false
		hasPermission := false
		for _, action := range rule.Actions {
			if !allowedActionsV0_3[action] {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, fmt.Sprintf("unrecognized action: %s", action), 400)
			}
			if action == AccessControlPolicyActionMembership {
				hasMembership = true
			}
			if allowedPermissionActionsV0_4[action] {
				hasPermission = true
			}
		}

		// Membership cannot be combined with permission actions in the same rule.
		if hasMembership && hasPermission {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.membership_combined.app_error", nil, "membership cannot be combined with other actions in the same rule", 400)
		}

		// Permission rules are only allowed on channel-type policies in v0.4.
		if hasPermission && p.Type != AccessControlPolicyTypeChannel {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.permission_type.app_error", nil, "permission action rules are only allowed on channel policies", 400)
		}

		// Permission rules require a Name (unique within policy) and a Role.
		// Normalise once: TrimSpace lets the empty-/length-/uniqueness
		// checks share the same view of the name, so authoring errors
		// like "Uploads" vs "Uploads " are caught as duplicates instead
		// of slipping through and forming two visually identical rules.
		if hasPermission {
			n := strings.TrimSpace(rule.Name)
			if n == "" || len(n) > MaxPolicyNameLength {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_name.app_error", nil, "permission rules require a non-empty name within the policy max length", 400)
			}
			if !allowedChannelRolesV0_4[rule.Role] {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_role.app_error", nil, fmt.Sprintf("invalid channel role: %q", rule.Role), 400)
			}
			if _, exists := seenNames[n]; exists {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_name_unique.app_error", nil, fmt.Sprintf("duplicate rule name: %q", n), 400)
			}
			seenNames[n] = struct{}{}
		}

		// Membership rules must not carry a role.
		if hasMembership && rule.Role != "" {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_role.app_error", nil, "membership rules must not have a role", 400)
		}

		if appErr := rule.validateRuleContract(p.Type); appErr != nil {
			return appErr
		}
	}

	return nil
}

// accessPolicyVersionV0_5 validates a v0.5 policy. v0.5 is the lane for
// plugin-owned resource policies, which differ from the core versions in ways
// that are not expressible there: the type is a "<pluginID>:<resourceType>"
// key rather than one of the core type constants, and actions are
// plugin-defined rather than drawn from the core action set. On top of that it
// pins resource-scoped policies to system scope with no imports or roles.
func (p *AccessControlPolicy) accessPolicyVersionV0_5() *AppError {
	if !IsPluginAccessControlPolicyType(p.Type) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.plugin_type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	// Name is required — no backing entity supplies one for plugin types.
	if p.Name == "" || len(p.Name) > MaxPolicyNameLength {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	if len(p.Rules) == 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
	}

	if len(p.Imports) > 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
	}

	if len(p.Roles) > 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.roles.app_error", nil, "", 400)
	}

	// validateScope allows team scopes; plugin policies are system scope only.
	if p.Scope != "" || p.ScopeID != "" {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.scope.app_error", nil, "", 400)
	}

	for _, rule := range p.Rules {
		if len(rule.Actions) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, "actions must not be empty", 400)
		}
		for _, action := range rule.Actions {
			if !IsValidPolicyAction(action) {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, fmt.Sprintf("malformed action: %s", action), 400)
			}
		}
		if rule.Role != "" {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_role.app_error", nil, "plugin policy rules must not have a role", 400)
		}
		if len(rule.Name) > MaxPolicyNameLength {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_name.app_error", nil, "rule name exceeds the policy max length", 400)
		}
		// A plugin policy has no membership rule, so this rejects auto_add
		// outright and keeps the metadata bag to known keys here too.
		if appErr := rule.validateMetadata(p.Type); appErr != nil {
			return appErr
		}
	}

	return nil
}

// accessPolicyVersionV0_6 validates a v0.6 policy. v0.6 is the lane for
// system_setting policies, whose rules target policy-configurable ClientConfig
// keys paired with typed override values in rule metadata rather than core
// access actions.
func (p *AccessControlPolicy) accessPolicyVersionV0_6() *AppError {
	if p.Type != AccessControlPolicyTypeSystemSetting {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.type.app_error", nil, "", 400)
	}

	if !IsValidId(p.ID) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.id.app_error", nil, "", 400)
	}

	if p.Name == "" || len(p.Name) > MaxPolicyNameLength {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.name.app_error", nil, "", 400)
	}

	if p.Revision < 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.revision.app_error", nil, "", 400)
	}

	if !semver.IsValid(p.Version) {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.version.app_error", nil, "", 400)
	}

	if len(p.Rules) == 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rules.app_error", nil, "", 400)
	}

	if err := validatePermissionPolicyRoles(p.Roles); err != nil {
		return err
	}
	switch p.Roles[0] {
	case SystemUserRoleId, SystemAdminRoleId, SystemGuestRoleId:
	default:
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_role.app_error", nil, fmt.Sprintf("invalid system_setting role: %s", p.Roles[0]), 400)
	}

	if len(p.Imports) > 0 {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.imports.app_error", nil, "", 400)
	}

	if p.Scope != "" || p.ScopeID != "" {
		return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.scope.app_error", nil, "", 400)
	}

	seenKeys := make(map[string]struct{}, len(p.Rules))
	for i, rule := range p.Rules {
		if len(rule.Actions) == 0 {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.actions.app_error", nil, "actions must not be empty", 400)
		}
		for _, key := range rule.Actions {
			if _, ok := LookupSystemSettingDefinition(key); !ok {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_key.app_error", map[string]any{"Key": key}, fmt.Sprintf("unrecognized system setting key: %s", key), 400)
			}
			if _, dup := seenKeys[key]; dup {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_duplicate_key.app_error", map[string]any{"Key": key}, fmt.Sprintf("duplicate system setting key: %s", key), 400)
			}
			seenKeys[key] = struct{}{}
		}

		if rule.Role != "" {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_role.app_error", nil, "system_setting rules must not have a role", 400)
		}
		if len(rule.Name) > MaxPolicyNameLength {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_name.app_error", nil, "rule name exceeds the policy max length", 400)
		}
		if appErr := rule.validateRuleContract(p.Type); appErr != nil {
			return appErr
		}

		values := rule.Values()
		for _, key := range rule.Actions {
			def, _ := LookupSystemSettingDefinition(key)
			val, hasVal := values[key]
			if !hasVal {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_value.app_error", map[string]any{"Key": key}, fmt.Sprintf("missing value for system setting %s", key), 400)
			}
			if err := def.ValidateValue(val); err != nil {
				return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_value.app_error", map[string]any{"Key": key}, err.Error(), 400)
			}
		}
		if len(values) != len(rule.Actions) {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.rule_metadata_values_mismatch.app_error", nil, "rule metadata values keys must match rule actions", 400)
		}
		if i > 0 && rule.Expression != p.Rules[0].Expression {
			return NewAppError("AccessControlPolicy.IsValid", "model.access_policy.is_valid.system_setting_expression_mismatch.app_error", nil, "all rules in a system_setting policy must share the same expression", 400)
		}
	}

	return nil
}

func (p *AccessControlPolicy) Inherit(parent *AccessControlPolicy) *AppError {
	if p.Type == AccessControlPolicyTypeSystemSetting || parent.Type == AccessControlPolicyTypeSystemSetting {
		return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.system_setting.app_error", nil, "", 400)
	}

	rules := make([]AccessControlPolicyRule, len(p.Rules))

	switch p.Version {
	case AccessControlPolicyVersionV0_1:
		p.Imports = []string{parent.ID}
		for i, rule := range p.Rules {
			actions := make([]string, len(rule.Actions))
			copy(actions, rule.Actions)
			rules[i] = AccessControlPolicyRule{
				Actions:    actions,
				Expression: fmt.Sprintf("policies.id_%s", p.ID),
			}
		}
	case AccessControlPolicyVersionV0_2:
		if slices.Contains(p.Imports, parent.ID) {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.already_imported.app_error", nil, "", 400)
		}
		p.Imports = append(p.Imports, parent.ID)
	case AccessControlPolicyVersionV0_3:
		if p.Type == AccessControlPolicyTypePermission || parent.Type == AccessControlPolicyTypePermission {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.permission.app_error", nil, "", 400)
		}
		if parent.Type != AccessControlPolicyTypeParent {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.parent_type.app_error", nil, "imports must target a parent-type policy", 400)
		}
		if parent.Version != AccessControlPolicyVersionV0_3 {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.version.app_error", nil, "", 400)
		}
		if slices.Contains(p.Imports, parent.ID) {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.already_imported.app_error", nil, "", 400)
		}
		p.Imports = append(p.Imports, parent.ID)
	case AccessControlPolicyVersionV0_4:
		if p.Type == AccessControlPolicyTypePermission || parent.Type == AccessControlPolicyTypePermission {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.permission.app_error", nil, "", 400)
		}
		// v0.4 channel policies may import v0.3 or v0.4 parent policies.
		// Parents themselves remain membership-only at v0.4 (validator enforces).
		if parent.Version != AccessControlPolicyVersionV0_3 && parent.Version != AccessControlPolicyVersionV0_4 {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.version.app_error", nil, "", 400)
		}
		// v0.4 inherit is strictly child-channel → parent-membership.
		// A channel→channel or permission→channel import has no
		// well-defined semantics in the v0.4 model (parents are the
		// only carriers of reusable membership rules), so reject the
		// import rather than silently appending a peer policy's ID
		// into Imports where the loader would later treat it as a
		// membership parent.
		if parent.Type != AccessControlPolicyTypeParent {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.parent_type.app_error", nil, "v0.4 imports must target a membership parent policy", 400)
		}
		if slices.Contains(p.Imports, parent.ID) {
			return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.already_imported.app_error", nil, "", 400)
		}
		// Stage Imports on a probe copy so a post-merge IsValid failure
		// leaves the receiver untouched (transactional contract).
		newImports := append(slices.Clone(p.Imports), parent.ID)
		probe := *p
		probe.Imports = newImports
		if appErr := probe.IsValid(); appErr != nil {
			return appErr
		}
		p.Imports = newImports
		return nil
	default:
		return NewAppError("AccessControlPolicy.Inherit", "model.access_policy.inherit.version.app_error", nil, "", 400)
	}

	if appErr := p.IsValid(); appErr != nil {
		return appErr
	}

	return nil
}

func (c *AccessControlPolicyCursor) IsEmpty() bool {
	return c.ID == ""
}

func (c *AccessControlPolicyCursor) IsValid() error {
	if c.IsEmpty() {
		return nil
	}

	if !IsValidId(c.ID) {
		return errors.New("cursor id is invalid")
	}

	return nil
}

func (p *AccessControlPolicy) Auditable() map[string]any {
	return map[string]any{
		"id":       p.ID,
		"type":     p.Type,
		"revision": p.Revision,
	}
}
