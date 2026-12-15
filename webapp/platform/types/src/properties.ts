// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {IDMappedObjects} from './utilities';

export type FieldType = (
    'text' |
    'select' |
    'multiselect' |
    'date' |
    'user' |
    'multiuser' |
    'rank' |

    // A multi-valued select whose options form a hierarchy. Manage Attributes
    // create may write options (and parent edges) when PropertyFieldGraph is on.
    // Other editors (CPA, board attributes) still do not author them.
    'graph' |

    // A JSON number; null or absent is empty. Not allowed in the access control
    // group, so CPA and Attribute Management never offer it.
    'number' |

    // A JSON boolean; false or absent is unchecked. Not allowed in the access
    // control group either.
    'checkbox'
);

export type FieldVisibility = 'always' | 'hidden' | 'when_set';
export type FieldValueType =
    'email' |
    'url' |
    'phone' |
    '';

// Mirrors model/property_field.go, including the creator level that grants the
// author of the entity the action concerns. Empty means the server fills in the
// default for the field's object type.
export type PropertyPermissionLevel = 'none' | 'sysadmin' | 'admin' | 'member' | 'creator' | 'everyone' | '';

// The actions a property permission tier or grant applies to. Mirrors the
// PropertyAction constants in model/property_permissions.go.
export type PropertyAction = 'field.write' | 'option.read' | 'option.write' | 'value.read' | 'value.write';

// Who a grant or a masking exception names. Mirrors model.Identity.
export type PropertyIdentity = {
    type: 'user' | 'role' | 'plugin' | 'service';
    id: string;
};

// Admits the identity to the listed actions whatever the restrictions say. A
// grant with scopes applies only within them. Mirrors model.Grant.
export type PropertyGrant = PropertyIdentity & {
    scopes?: string[];
    allow: PropertyAction[];
};

// The tier each action requires. An omitted leaf means none. Mirrors
// model.Restrictions, which has no field.read by construction.
export type PropertyRestrictions = {
    value: {read?: PropertyPermissionLevel; write?: PropertyPermissionLevel};
    option: {read?: PropertyPermissionLevel; write?: PropertyPermissionLevel};
    field: {write?: PropertyPermissionLevel};
};

// The read filter for a field whose option list is sensitive. Mirrors model.Masking.
export type PropertyMasking = {
    mask_by_field_id?: string;
    except?: PropertyIdentity[];
};

// A field's PSv3 permissions. Mirrors model.Permissions.
export type PropertyPermissions = {
    restrictions?: PropertyRestrictions;
    grants: PropertyGrant[];
    masking?: PropertyMasking;

    // Set only on a copy the server stripped for a caller who may not see all of it.
    filtered?: boolean;
};

// A change to a field's permissions, applied key by key: an absent key keeps
// what the field has, and null clears it. Mirrors model.PermissionsPatch.
export type PropertyPermissionsPatch = {
    restrictions?: PropertyRestrictions | null;
    grants?: PropertyGrant[] | null;
    masking?: PropertyMasking | null;
};

export type PropertyField = {
    id: string;
    group_id: string;
    name: string;
    type: FieldType;
    attrs?: {
        subType?: string;
        [key: string]: unknown;
    };
    target_id: string;
    target_type: string;
    object_type: string;
    linked_field_id?: string;
    protected?: boolean;

    // The server is authoritative on all of these; the client reads them only to
    // decide whether to offer an editing affordance. A field in a PSv3 group
    // carries `permissions`, which supersedes the legacy permission_* levels.
    permission_field?: PropertyPermissionLevel;
    permission_values?: PropertyPermissionLevel;
    permission_options?: PropertyPermissionLevel;
    permissions?: PropertyPermissions;

    // Served only in the v3 field format. Absent bounds means no rules and
    // absent mutability means mutable.
    bounds?: PropertyBoundsRule[];
    mutability?: PropertyFieldMutability;
    create_at: number;
    update_at: number;
    delete_at: number;
    created_by: string;
    updated_by: string;
};

export type PropertyGroup = {
    id: string;
    name: string;
};

type PropertyFieldsPagination = {
    cursorId?: string;
    cursorCreateAt?: number;
    perPage?: number;
};

/**
 * Scope for a property field query. The two modes are mutually exclusive on the
 * server, so they are modelled as a union rather than as four independent
 * optional keys.
 */
export type PropertyFieldsScope =
    {channelId: string; teamId?: never; targetType?: never; targetId?: never} |
    {teamId: string; channelId?: never; targetType?: never; targetId?: never} |
    {targetType: 'system'; targetId?: string; channelId?: never; teamId?: never} |
    {targetType: 'team' | 'channel'; targetId: string; channelId?: never; teamId?: never};

export type PropertyFieldsQuery = PropertyFieldsScope & PropertyFieldsPagination;

export type NameMappedPropertyFields = {[key: PropertyField['name']]: PropertyField};

export type PropertyValue<T> = {
    id: string;
    target_id: string;
    target_type: string;
    group_id: string;
    field_id: string;
    value: T;
    create_at: number;
    update_at: number;
    delete_at: number;
    created_by: string;
    updated_by: string;
};

/**
 * Base shape for a select/multiselect option. Features that constrain or
 * extend an option define their own type by aliasing this one.
 */
export type PropertyFieldOption = {
    id: string;
    name: string;
    color?: string;

    // Optional explicit ordering. When unset, consumers fall back to the
    // position of the option within `attrs.options`.
    rank?: number;

    // Names of parent options. Graph-only. Empty array marks a root. Omitting
    // the key on a graph write is a server no-op (leaves existing parents
    // unchanged); create must therefore send [] for roots.
    parents?: string[];

    // Reported by the options endpoints, never accepted on a write. True for an
    // option a field inherits from the template it links to.
    read_only?: boolean;

    // Reported by the options endpoints, never accepted on a write. Half of the
    // keyset cursor the options listing pages on, alongside the id. Absent when
    // zero, and zero is not a usable cursor value.
    create_at?: number;
};

/**
 * One page of a field's options, mirroring model.PropertyFieldOptionPage.
 *
 * `has_more` is the only signal that ends a listing: a short page does not,
 * and an empty page does not either. Loop while `has_more`, sending
 * `next_cursor_create_at` and `next_cursor_id` back each time.
 *
 * The cursor names the last candidate the page query examined, not the last
 * option it returned. Those differ when a coverage filter dropped rows at the
 * end of the window. Resuming from the last option returned would re-examine
 * the dropped rows, and a page that returns nothing would never advance.
 *
 * Cursor halves are omitempty on the wire, so both are optional. An empty
 * page serializes `options` as [] rather than null.
 */
export type PropertyFieldOptionPage = {
    options: PropertyFieldOption[];
    has_more: boolean;
    next_cursor_create_at?: number;
    next_cursor_id?: string;
};

export type SelectPropertyField = PropertyField & {
    attrs?: {
        editable?: boolean;

        /**
         * Absent both for a field with no options and for one whose list the
         * server declined to inline because the field has too many. In the
         * latter case `options_count` reports how many there are and
         * `options_omitted` is true; check it before treating an absent list as
         * "this field has no options".
         *
         * An editor that reads such a field holds no option list, so it must not
         * send one back: the server rejects a non-empty list on a field whose
         * options it withheld, because appending to the empty list the editor
         * was given would ask it to delete the rest. Sending no list, or an
         * empty one, leaves the options untouched and lets every other attr be
         * patched normally.
         */
        options?: PropertyFieldOption[];
        options_count?: number;
        options_omitted?: boolean;
    };
};

export const supportsOptions = (field: {type: FieldType}): boolean => {
    return field.type === 'select' || field.type === 'multiselect' || field.type === 'rank';
};

export const supportsHierarchy = (field: {type: FieldType}): boolean => field.type === 'graph';

// Whether an identity source can populate the field, mirroring
// PropertyFieldType.SupportsExternalSync in model/property_field.go. Text and
// select store the first value the source delivers and multiselect stores all
// of them; a select or multiselect field's options are then owned by the sync.
// Any other type has to become text before it can be linked to a source.
export const supportsExternalSync = (field: {type: FieldType}): boolean => {
    return field.type === 'text' || field.type === 'select' || field.type === 'multiselect';
};

// Whether a field's stored value is a list of option ids that has to be resolved
// against attrs.options before it is shown. supportsOptions answers a narrower
// question -- whether the plain option-list editor can write this field's options
// -- and excludes graph on purpose: a graph field's options carry parent links
// that editor has no way to send back.
export const valueRefersToOptions = (field: PropertyField) => {
    return supportsOptions(field) || supportsHierarchy(field);
};

export const isTextField = (field: PropertyField) => {
    return field.type === 'text';
};

// How a value may move once it is set, mirroring attrs.change_policy in
// model/property_field_attrs_validation.go. raise_only and lower_only compare
// option ranks, so the server strips them from any field that is not a rank.
export const PROPERTY_CHANGE_POLICIES = ['any', 'raise_only', 'lower_only', 'never'] as const;

export type PropertyChangePolicy = typeof PROPERTY_CHANGE_POLICIES[number];

export const ORDERED_PROPERTY_CHANGE_POLICIES: PropertyChangePolicy[] = ['raise_only', 'lower_only'];

export function isOrderedChangePolicy(policy: PropertyChangePolicy): boolean {
    return ORDERED_PROPERTY_CHANGE_POLICIES.includes(policy);
}

// One rule a value must satisfy, mirroring model.PropertyBoundsRule. Operator
// and reference are open-ended lists on the server, so they are plain strings
// here: a rule this client doesn't know must still round-trip unchanged.
export type PropertyBoundsRule = {
    operator: string;
    reference: string;
};

export const PROPERTY_BOUNDS_OPERATOR_AT_OR_BELOW = 'at_or_below';
export const PROPERTY_BOUNDS_OPERATOR_AT_OR_ABOVE = 'at_or_above';
export const PROPERTY_BOUNDS_REFERENCE_PARENT = 'parent';
export const PROPERTY_BOUNDS_REFERENCE_SELF = 'self';

export type PropertyFieldMutability = 'mutable' | 'write_once' | 'set_on_create';

// PSA v2 state types

export type PropertiesState = {
    fields: PropertyFieldsState;
    values: PropertyValuesState;
    loadedValueTargets: LoadedValueTargetsState;
    groups: PropertyGroupsState;
};

// Targets whose values have been fetched, so an empty bucket in values.byTargetId
// can be told apart from one that was never loaded.
export type LoadedValueTargetsState = {
    [targetId: string]: true;
};

export type PropertyFieldsState = {
    byObjectType: {
        [objectType: string]: {
            [groupId: string]: IDMappedObjects<PropertyField>;
        };
    };
    byId: IDMappedObjects<PropertyField>;
};

export type PropertyValuesState = {
    byTargetId: {
        [targetId: string]: {
            [fieldId: string]: PropertyValue<unknown>;
        };
    };
    byFieldId: {
        [fieldId: string]: {
            [targetId: string]: PropertyValue<unknown>;
        };
    };
};

export type PropertyGroupsState = {
    byId: IDMappedObjects<PropertyGroup>;
    byName: {[name: string]: PropertyGroup};
};

export type PropertyValuesUpdated<T> = {
    object_type?: string;
    target_id?: string;
    field_id?: string;
    values: Array<PropertyValue<T>>;
};

// Required-channel-attribute compliance (MM-70717). Mirrors
// model/channel_attribute_compliance.go.

export type ChannelAttributeAdmin = {
    id: string;
    username: string;
    first_name: string;
    last_name: string;
    nickname: string;
};

export type ChannelMissingAttributeValue = {
    channel_id: string;
    channel_name: string;
    channel_display_name: string;
    channel_type: string;
    team_id: string;
    team_display_name: string;

    // False for shared/remote channels. Those are informational only -- they
    // are excluded from the required-attribute gate and count.
    is_local: boolean;

    // Empty when the channel has no channel admin to notify.
    channel_admins: ChannelAttributeAdmin[];
};

export type ChannelsMissingAttributeValueList = {
    channels: ChannelMissingAttributeValue[];
    total_count: number;
};

// One proposed change whose stored-value breaches to list: exactly one of a
// field's new bounds and mutability (keys left out keep the stored ones) or a
// container's new value.
export type PropertyBoundsBreachesRequest = {
    field?: Pick<PropertyField, 'id' | 'bounds' | 'mutability'>;
    value?: Pick<PropertyValue<unknown>, 'field_id' | 'target_type' | 'target_id' | 'value'>;
};

export type PropertyBoundsBreach = {
    field_id: string;
    target_type: string;
    target_id: string;
    value: unknown;
};

// What a client can't look up itself, such as a private channel on another team.
export type PropertyBoundsBreachTarget = {
    name: string;
    display_name: string;
    type: string;
    team_id: string;
    team_display_name: string;
};

// One page of breaches, highest value first. The counts cover every row, the
// ones left out of the page because the caller can't read them included, and
// target_type_counts has no key for a type with none.
export type PropertyBoundsBreaches = {
    total_count: number;
    target_type_counts: Record<string, number> | null;
    breaches: PropertyBoundsBreach[];
    targets: Record<string, PropertyBoundsBreachTarget> | null;
};

// The count-only view behind the Required toggle's banner. field_id is
// omitted in create mode, before the attribute has been saved.
export type ChannelAttributeComplianceSummary = {
    field_id?: string;
    required: boolean;
    missing_channel_count: number;
    shared_channel_count: number;
    unique_admin_count: number;
    channels_without_admin_count: number;
    message_preview: string;

    // Milliseconds until a notify for this field is accepted again; 0 when it
    // is accepted now.
    notify_cooldown_ms: number;
};

export type ChannelAttributeNotifyResult = {
    queued_admin_count: number;
    queued_channel_count: number;
    channels_without_admin_count: number;

    // True when the server's (admin, channel) assignment scan hit its batch
    // cap -- some admins may not have been queued for every one of their
    // affected channels.
    truncated: boolean;
};
