// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyBoundsRule, PropertyField, PropertyFieldOption} from '@mattermost/types/properties';

import {
    allowedOptions,
    formatPropertyFieldLabel,
    getOptionRank,
    getPropertyFieldChangePolicy,
    getPropertyFieldLabel,
    getPropertyFieldOptions,
    getPropertyFieldSyncSources,
    isChannelFieldFillableByCreators,
    isPropertyFieldEditable,
    isPropertyFieldRequired,
    isPropertyFieldSourceManaged,
    isPropertyFieldSynced,
    isPropertyFieldSyncedForAuthService,
    isPropertyValueSet,
    isPSAv1PropertyField,
    optionListWithheld,
    sortOptionsByRank,
} from './property_utils';

function makeField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field-1',
        group_id: 'group-1',
        name: 'test',
        type: 'text',
        target_id: '',
        target_type: '',
        object_type: '',
        create_at: 1000,
        update_at: 1000,
        delete_at: 0,
        created_by: 'user-1',
        updated_by: 'user-1',
        ...overrides,
    };
}

describe('isPSAv1PropertyField', () => {
    test('returns true when object_type is undefined', () => {
        const field = makeField({object_type: undefined});
        expect(isPSAv1PropertyField(field)).toBe(true);
    });

    test('returns true when object_type is empty string', () => {
        const field = makeField({object_type: ''});
        expect(isPSAv1PropertyField(field)).toBe(true);
    });

    test('returns true when object_type is null (from JSON deserialization)', () => {
        const field = makeField({object_type: null as unknown as string});
        expect(isPSAv1PropertyField(field)).toBe(true);
    });

    test('returns false when object_type is a non-empty string', () => {
        const field = makeField({object_type: 'post'});
        expect(isPSAv1PropertyField(field)).toBe(false);
    });
});

describe('isPropertyFieldRequired', () => {
    test('returns true only for an explicit true', () => {
        expect(isPropertyFieldRequired(makeField({attrs: {required: true}}))).toBe(true);
    });

    test('returns false when absent, false, or a non-boolean', () => {
        expect(isPropertyFieldRequired(makeField())).toBe(false);
        expect(isPropertyFieldRequired(makeField({attrs: {}}))).toBe(false);
        expect(isPropertyFieldRequired(makeField({attrs: {required: false}}))).toBe(false);
        expect(isPropertyFieldRequired(makeField({attrs: {required: 'true'}}))).toBe(false);
    });
});

describe('isPropertyFieldEditable', () => {
    test('returns true when absent, so fields predating the key are not read as locked', () => {
        expect(isPropertyFieldEditable(makeField())).toBe(true);
        expect(isPropertyFieldEditable(makeField({attrs: {}}))).toBe(true);
    });

    test('returns false only for an explicit false', () => {
        expect(isPropertyFieldEditable(makeField({attrs: {editable: false}}))).toBe(false);
        expect(isPropertyFieldEditable(makeField({attrs: {editable: true}}))).toBe(true);
    });

    test('ignores a non-boolean rather than locking the field', () => {
        expect(isPropertyFieldEditable(makeField({attrs: {editable: 'false'}}))).toBe(true);
    });
});

describe('isPropertyFieldSourceManaged', () => {
    test('reads a protected plugin field as source-managed', () => {
        expect(isPropertyFieldSourceManaged(makeField({
            attrs: {protected: true, source_plugin_id: 'com.example.markings'},
        }))).toBe(true);
    });

    // The server refuses the write either way: a protected field with no source
    // plugin has no caller that could satisfy it at all.
    test('reads a protected field with no source plugin as source-managed', () => {
        expect(isPropertyFieldSourceManaged(makeField({attrs: {protected: true}}))).toBe(true);
    });

    test('reads an owner-managed field as source-managed', () => {
        expect(isPropertyFieldSourceManaged(makeField({
            attrs: {owners: [{id: 'com.example.scim', type: 'plugin', scopes: []}]},
        }))).toBe(true);
    });

    // checkOwnerValueWriteAccess rejects a human caller before it reads the owner
    // type, so a service or role owner locks the values just as a plugin does.
    test('reads an owner of any type as source-managed', () => {
        for (const type of ['service', 'role', 'user']) {
            expect(isPropertyFieldSourceManaged(makeField({
                attrs: {owners: [{id: 'ldap', type, scopes: []}]},
            }))).toBe(true);
        }
    });

    test('reads a synced field as source-managed', () => {
        expect(isPropertyFieldSourceManaged(makeField({attrs: {ldap: 'department'}}))).toBe(true);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {saml: 'Department'}}))).toBe(true);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {openid: 'address.country'}}))).toBe(true);
    });

    test('leaves an ordinary admin-authored field alone', () => {
        expect(isPropertyFieldSourceManaged(makeField())).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {required: true}}))).toBe(false);
    });

    // A plugin may create a field it does not reserve; only protected locks the
    // values, so source_plugin_id on its own must stay editable.
    test('leaves a plugin-created field that is not protected alone', () => {
        expect(isPropertyFieldSourceManaged(makeField({
            attrs: {source_plugin_id: 'com.example.markings'},
        }))).toBe(false);
    });

    test('does not read an off or empty flag as source-managed', () => {
        expect(isPropertyFieldSourceManaged(makeField({attrs: {protected: false}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {owners: []}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {ldap: '', saml: ''}}))).toBe(false);
    });

    // Anything non-boolean predates the server's validation of the key, and an
    // owners blob that is not a list is not a list of owners.
    test('ignores values of the wrong shape rather than guessing', () => {
        expect(isPropertyFieldSourceManaged(makeField({attrs: {protected: 'true'}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {owners: 'com.example.scim'}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {ldap: true}}))).toBe(false);
        expect(isPropertyFieldSourceManaged(makeField({attrs: {saml: 42}}))).toBe(false);
    });

    // Ownership is a property of the field, not of how its value is edited.
    test('answers the same for every field type', () => {
        for (const type of ['text', 'select', 'multiselect', 'rank', 'graph'] as const) {
            expect(isPropertyFieldSourceManaged(makeField({
                type,
                attrs: {protected: true, source_plugin_id: 'com.example.markings'},
            }))).toBe(true);
        }
    });
});

describe('sync sources', () => {
    test('lists the linked sources in the order the server resolves them', () => {
        expect(getPropertyFieldSyncSources(makeField({attrs: {openid: 'groups', saml: 'Groups', ldap: 'memberOf'}}))).toEqual(['ldap', 'saml', 'openid']);
        expect(getPropertyFieldSyncSources(makeField({attrs: {openid: 'groups'}}))).toEqual(['openid']);
        expect(getPropertyFieldSyncSources(makeField({attrs: {ldap: '', openid: 7}}))).toEqual([]);
        expect(getPropertyFieldSyncSources(makeField())).toEqual([]);
    });

    test('reads a field as synced when any source names an attribute', () => {
        expect(isPropertyFieldSynced(makeField({attrs: {openid: 'department'}}))).toBe(true);
        expect(isPropertyFieldSynced(makeField({attrs: {}}))).toBe(false);
    });

    test('matches the source to the auth service the user signs in with', () => {
        const field = makeField({attrs: {openid: 'department'}});
        expect(isPropertyFieldSyncedForAuthService(field, 'openid')).toBe(true);
        expect(isPropertyFieldSyncedForAuthService(field, 'saml')).toBe(false);
        expect(isPropertyFieldSyncedForAuthService(field, '')).toBe(false);
        expect(isPropertyFieldSyncedForAuthService(field, undefined)).toBe(false);
        expect(isPropertyFieldSyncedForAuthService(makeField({attrs: {ldap: 'department', saml: 'Department'}}), 'saml')).toBe(true);
    });
});

describe('getPropertyFieldLabel', () => {
    test('prefers display_name', () => {
        expect(getPropertyFieldLabel(makeField({name: 'caveat', attrs: {display_name: 'Caveat / Releasability'}}))).toBe('Caveat / Releasability');
    });

    test('falls back to name when display_name is missing or empty', () => {
        expect(getPropertyFieldLabel(makeField({name: 'caveat'}))).toBe('caveat');
        expect(getPropertyFieldLabel(makeField({name: 'caveat', attrs: {display_name: ''}}))).toBe('caveat');
        expect(getPropertyFieldLabel(makeField({name: 'caveat', attrs: {display_name: 42}}))).toBe('caveat');
    });

    test('title-cases the classification slug so Channel Info matches the attribute name', () => {
        expect(getPropertyFieldLabel(makeField({name: 'classification'}))).toBe('Classification');
        expect(getPropertyFieldLabel(makeField({name: 'classification', attrs: {display_name: ''}}))).toBe('Classification');
        expect(getPropertyFieldLabel(makeField({name: 'classification', attrs: {display_name: 'Classification'}}))).toBe('Classification');
    });
});

// Also the Manage Attributes page heading, which renders a field's slug directly.
describe('formatPropertyFieldLabel', () => {
    test('title-cases the first letter so internal names read as headings', () => {
        expect(formatPropertyFieldLabel('classification')).toBe('Classification');
        expect(formatPropertyFieldLabel('  department')).toBe('Department');
    });

    test('leaves an already-capitalized display name unchanged', () => {
        expect(formatPropertyFieldLabel('Test Attribute')).toBe('Test Attribute');
    });

    test('returns an empty string when the name is blank', () => {
        expect(formatPropertyFieldLabel('   ')).toBe('');
        expect(formatPropertyFieldLabel('')).toBe('');
    });
});

describe('getPropertyFieldOptions', () => {
    test('returns the field\'s options', () => {
        const options = [{id: 'a', name: 'A'}];
        expect(getPropertyFieldOptions(makeField({attrs: {options}}))).toBe(options);
    });

    // An absent list and an empty one are not distinguishable on the wire, so
    // both read as empty rather than as undefined.
    test('returns an empty array when the field declares no options', () => {
        expect(getPropertyFieldOptions(makeField())).toEqual([]);
        expect(getPropertyFieldOptions(makeField({attrs: {}}))).toEqual([]);
        expect(getPropertyFieldOptions(makeField({attrs: {options: []}}))).toEqual([]);
    });
});

function makeRankField(policy?: string): PropertyField {
    return makeField({
        type: 'rank',
        attrs: {
            change_policy: policy,
            options: [
                {id: 'low', name: 'LOW', rank: 1},
                {id: 'mid', name: 'MID', rank: 2},
                {id: 'high', name: 'HIGH', rank: 3},
            ],
        },
    });
}

describe('getPropertyFieldChangePolicy', () => {
    test('defaults to any when absent or unrecognised', () => {
        expect(getPropertyFieldChangePolicy(makeField())).toBe('any');
        expect(getPropertyFieldChangePolicy(makeField({attrs: {}}))).toBe('any');
        expect(getPropertyFieldChangePolicy(makeField({attrs: {change_policy: 'frozen'}}))).toBe('any');
    });

    test('reads each known policy', () => {
        expect(getPropertyFieldChangePolicy(makeField({attrs: {change_policy: 'never'}}))).toBe('never');
        expect(getPropertyFieldChangePolicy(makeField({attrs: {change_policy: 'raise_only'}}))).toBe('raise_only');
        expect(getPropertyFieldChangePolicy(makeField({attrs: {change_policy: 'lower_only'}}))).toBe('lower_only');
    });

    test('folds a legacy editable=false into never, and change_policy wins over it', () => {
        expect(getPropertyFieldChangePolicy(makeField({attrs: {editable: false}}))).toBe('never');
        expect(getPropertyFieldChangePolicy(makeField({attrs: {editable: false, change_policy: 'raise_only'}}))).toBe('raise_only');
    });
});

describe('isPropertyValueSet', () => {
    test('treats null, undefined, empty string and empty list as unset', () => {
        expect(isPropertyValueSet(null)).toBe(false);
        expect(isPropertyValueSet(undefined)).toBe(false);
        expect(isPropertyValueSet('')).toBe(false);
        expect(isPropertyValueSet([])).toBe(false);
    });

    test('treats anything else as set', () => {
        expect(isPropertyValueSet('SECRET')).toBe(true);
        expect(isPropertyValueSet(['a'])).toBe(true);
        expect(isPropertyValueSet(0)).toBe(true);
        expect(isPropertyValueSet(false)).toBe(true);
    });
});

describe('getOptionRank', () => {
    test('reads the explicit rank', () => {
        expect(getOptionRank(makeRankField(), 'mid')).toBe(2);
    });

    test('returns undefined for an option without a stored rank', () => {
        const field = makeField({type: 'rank', attrs: {options: [{id: 'a', name: 'A'}, {id: 'b', name: 'B', rank: 2}]}});
        expect(getOptionRank(field, 'a')).toBeUndefined();
        expect(getOptionRank(field, 'b')).toBe(2);
    });

    test('returns undefined for an option that is no longer on the field', () => {
        expect(getOptionRank(makeRankField(), 'gone')).toBeUndefined();
    });
});

describe('sortOptionsByRank', () => {
    const ids = (options: PropertyFieldOption[]) => options.map((o) => o.id);

    test('puts the highest rank first', () => {
        const options: PropertyFieldOption[] = [
            {id: 'low', name: 'Low', rank: 1},
            {id: 'top', name: 'Top', rank: 3},
            {id: 'mid', name: 'Mid', rank: 2},
        ];

        expect(ids(sortOptionsByRank(options))).toEqual(['top', 'mid', 'low']);
    });

    test('puts unranked options last, keeping their stored order', () => {
        const options: PropertyFieldOption[] = [
            {id: 'u1', name: 'U1'},
            {id: 'low', name: 'Low', rank: 1},
            {id: 'u2', name: 'U2'},
            {id: 'top', name: 'Top', rank: 3},
        ];

        expect(ids(sortOptionsByRank(options))).toEqual(['top', 'low', 'u1', 'u2']);
    });

    test('treats rank 0 as ranked: below positive ranks, above unranked', () => {
        const options: PropertyFieldOption[] = [
            {id: 'u', name: 'U'},
            {id: 'zero', name: 'Zero', rank: 0},
            {id: 'one', name: 'One', rank: 1},
        ];

        expect(ids(sortOptionsByRank(options))).toEqual(['one', 'zero', 'u']);
    });

    test('keeps the stored order of equal ranks', () => {
        const options: PropertyFieldOption[] = [
            {id: 'a', name: 'A', rank: 2},
            {id: 'b', name: 'B', rank: 2},
            {id: 'c', name: 'C', rank: 5},
        ];

        expect(ids(sortOptionsByRank(options))).toEqual(['c', 'a', 'b']);
    });

    test('returns a new array and leaves the input untouched', () => {
        const options: PropertyFieldOption[] = [
            {id: 'low', name: 'Low', rank: 1},
            {id: 'top', name: 'Top', rank: 3},
        ];

        const sorted = sortOptionsByRank(options);

        expect(sorted).not.toBe(options);
        expect(ids(options)).toEqual(['low', 'top']);
    });

    test('returns an empty array for no options', () => {
        expect(sortOptionsByRank([])).toEqual([]);
    });
});

describe('channel field fillability', () => {
    const channelField = (overrides: Partial<PropertyField> = {}) => makeField({object_type: 'channel', ...overrides});

    describe('legacy permission_values', () => {
        it.each([
            ['admin', true],
            ['member', true],
            ['creator', true],
            ['everyone', true],
            ['sysadmin', false],
            ['none', false],
            ['', false],
        ] as const)('permission_values %s is fillable=%s', (level, expected) => {
            expect(isChannelFieldFillableByCreators(channelField({permission_values: level}))).toBe(expected);
        });

        it('treats a missing permission_values as the admin default', () => {
            expect(isChannelFieldFillableByCreators(channelField())).toBe(true);
        });
    });

    it('is never fillable for a field that is not a channel field', () => {
        expect(isChannelFieldFillableByCreators(makeField({object_type: 'user', permission_values: 'admin'}))).toBe(false);
    });

    it.each([
        ['managed by admin', {managed: 'admin'}],
        ['owned', {owners: [{type: 'plugin', id: 'p'}]}],
        ['protected', {protected: true}],
        ['synced', {ldap: 'attr'}],
        ['source_only access', {access_mode: 'source_only'}],
        ['shared_only access (masked)', {access_mode: 'shared_only'}],
    ])('a %s field is not fillable', (_label, attrs) => {
        const field = channelField({permission_values: 'admin', attrs});
        expect(isChannelFieldFillableByCreators(field)).toBe(false);
    });

    describe('permissions', () => {
        const withRestrictions = (value: {read?: 'member' | 'everyone' | 'creator' | 'admin' | 'none'; write?: 'admin' | 'member' | 'everyone' | 'creator' | 'sysadmin' | 'none'}, optionRead: 'member' | 'everyone' | 'creator' | 'none' = 'everyone', masking?: Record<string, unknown>) => channelField({
            permission_values: 'sysadmin',
            permissions: {restrictions: {value, option: {read: optionRead}, field: {}}, grants: [], masking},
        });

        it.each([
            ['admin', true],
            ['member', true],
            ['everyone', true],
            ['creator', true],
            ['sysadmin', false],
            ['none', false],
        ] as const)('value.write %s is fillable=%s and wins over the legacy keys', (write, expected) => {
            expect(isChannelFieldFillableByCreators(withRestrictions({read: 'everyone', write}))).toBe(expected);
        });

        it('needs members to read the values and options', () => {
            expect(isChannelFieldFillableByCreators(withRestrictions({read: 'member', write: 'admin'}, 'member'))).toBe(true);
            expect(isChannelFieldFillableByCreators(withRestrictions({read: 'creator', write: 'admin'}))).toBe(false);
            expect(isChannelFieldFillableByCreators(withRestrictions({read: 'everyone', write: 'admin'}, 'creator'))).toBe(false);
            expect(isChannelFieldFillableByCreators(withRestrictions({write: 'admin'}))).toBe(false);
        });

        it('is not fillable when masked', () => {
            expect(isChannelFieldFillableByCreators(withRestrictions({read: 'everyone', write: 'admin'}))).toBe(true);
            const masked = withRestrictions({read: 'everyone', write: 'admin'}, 'everyone', {mask_by_field_id: 'x'});
            expect(isChannelFieldFillableByCreators(masked)).toBe(false);
        });
    });
});

describe('allowedOptions', () => {
    const RANKS = [
        {id: 'low', name: 'LOW', rank: 1},
        {id: 'mid', name: 'MID', rank: 2},
        {id: 'high', name: 'HIGH', rank: 3},
    ];
    const ALL = ['low', 'mid', 'high'];
    const below = (reference: string): PropertyBoundsRule => ({operator: 'at_or_below', reference});
    const above = (reference: string): PropertyBoundsRule => ({operator: 'at_or_above', reference});

    const channelField = (overrides: Partial<PropertyField> = {}) => makeField({
        id: 'channel-field',
        type: 'rank',
        object_type: 'channel',
        linked_field_id: 'template',
        attrs: {options: RANKS},
        ...overrides,
    });
    const systemField = (overrides: Partial<PropertyField> = {}) => makeField({id: 'system-field', type: 'rank', object_type: 'system', linked_field_id: 'template', attrs: {options: RANKS}, ...overrides});
    const postField = (overrides: Partial<PropertyField> = {}) => makeField({id: 'post-field', type: 'rank', object_type: 'post', linked_field_id: 'template', attrs: {options: RANKS}, ...overrides});

    const parentsWith = (fields: PropertyField[], values: Record<string, unknown>) => ({fields, valueOf: (field: PropertyField) => values[field.id]});

    const allowed = (field: PropertyField, context: Partial<Parameters<typeof allowedOptions>[2]> = {}) => {
        const result = allowedOptions(field, RANKS, {enforced: true, ...context});
        return {...result, ids: ALL.filter((id) => result.optionIds.has(id))};
    };

    describe('parent reference', () => {
        test('caps a channel at the server value', () => {
            const field = channelField({bounds: [below('parent')]});
            expect(allowed(field, {parents: parentsWith([systemField()], {'system-field': 'mid'})}).ids).toEqual(['low', 'mid']);
        });

        test('at_or_above keeps the server value and everything over it', () => {
            const field = channelField({bounds: [above('parent')]});
            expect(allowed(field, {parents: parentsWith([systemField()], {'system-field': 'mid'})}).ids).toEqual(['mid', 'high']);
        });

        test('a server with no value, or one the reader can\'t see, sets no limit', () => {
            const field = channelField({bounds: [below('parent')]});
            expect(allowed(field, {parents: parentsWith([systemField()], {})}).ids).toEqual(ALL);
            expect(allowed(field).ids).toEqual(ALL);
        });

        test('a server value outside the reader\'s options sets no limit', () => {
            const field = channelField({bounds: [below('parent')]});
            expect(allowed(field, {parents: parentsWith([systemField()], {'system-field': 'masked-top'})}).ids).toEqual(ALL);
        });

        test('no limit without exactly one live parent field', () => {
            const field = channelField({bounds: [below('parent')]});
            const values = {'system-field': 'low', other: 'low'};
            expect(allowed(field, {parents: parentsWith([systemField({delete_at: 1})], values)}).ids).toEqual(ALL);
            expect(allowed(field, {parents: parentsWith([systemField(), systemField({id: 'other'})], values)}).ids).toEqual(ALL);
            expect(allowed(field, {parents: parentsWith([systemField({linked_field_id: 'another'})], values)}).ids).toEqual(ALL);
        });

        test('a post in a channel with no value falls back to the server only through a capped channel field', () => {
            const field = postField({bounds: [below('parent')]});
            const capped = parentsWith([channelField({bounds: [below('parent')]}), systemField()], {'system-field': 'low'});
            const uncapped = parentsWith([channelField(), systemField()], {'system-field': 'low'});
            expect(allowed(field, {parents: capped}).ids).toEqual(['low']);
            expect(allowed(field, {parents: uncapped}).ids).toEqual(ALL);
        });

        test('a post with a channel value is held to the channel, not the server', () => {
            const field = postField({bounds: [below('parent')]});
            const parents = parentsWith([channelField({bounds: [below('parent')]}), systemField()], {'channel-field': 'mid', 'system-field': 'low'});
            expect(allowed(field, {parents}).ids).toEqual(['low', 'mid']);
        });

        test('never makes a clear unavailable', () => {
            const field = channelField({bounds: [below('parent')]});
            expect(allowed(field, {stored: 'mid', parents: parentsWith([systemField()], {'system-field': 'low'})}).clearable).toBe(true);
        });
    });

    describe('self reference', () => {
        test('raise-only keeps the stored value and everything above it, and can\'t be cleared', () => {
            const result = allowed(channelField({bounds: [above('self')]}), {stored: 'mid'});
            expect(result.ids).toEqual(['mid', 'high']);
            expect(result.clearable).toBe(false);
            expect(result.change).toBe('raise_only');
        });

        test('lower-only is the mirror', () => {
            const result = allowed(channelField({bounds: [below('self')]}), {stored: 'mid'});
            expect(result.ids).toEqual(['low', 'mid']);
            expect(result.change).toBe('lower_only');
        });

        test('sets no limit on a first write', () => {
            const result = allowed(channelField({bounds: [above('self')]}));
            expect(result.ids).toEqual(ALL);
            expect(result.locked).toBe(false);
        });

        test('is locked at the top under raise-only', () => {
            expect(allowed(channelField({bounds: [above('self')]}), {stored: 'high'}).locked).toBe(true);
        });

        test('fails closed when the stored value can\'t be ranked', () => {
            const result = allowed(channelField({bounds: [above('self')]}), {stored: 'gone'});
            expect(result.ids).toEqual([]);
            expect(result.locked).toBe(true);
        });

        test('combines with a parent rule', () => {
            const field = channelField({bounds: [below('parent'), above('self')]});
            const result = allowed(field, {stored: 'low', parents: parentsWith([systemField()], {'system-field': 'mid'})});
            expect(result.ids).toEqual(['low', 'mid']);
        });
    });

    describe('mutability', () => {
        test('write_once allows any first value, then only the stored one', () => {
            const field = channelField({mutability: 'write_once'});
            expect(allowed(field).ids).toEqual(ALL);
            const set = allowed(field, {stored: 'mid'});
            expect(set.ids).toEqual(['mid']);
            expect(set.clearable).toBe(false);
            expect(set.locked).toBe(true);
            expect(set.change).toBe('write_once');
        });

        test('set_on_create allows a value only on a create write with nothing stored', () => {
            const field = channelField({mutability: 'set_on_create'});
            expect(allowed(field, {writeKind: 'create'}).ids).toEqual(ALL);
            expect(allowed(field, {writeKind: 'create', stored: 'mid'}).ids).toEqual(['mid']);
            const standard = allowed(field);
            expect(standard.ids).toEqual([]);
            expect(standard.locked).toBe(true);
        });

        test('a restore fills only a missing required set_on_create value', () => {
            expect(allowed(channelField({mutability: 'set_on_create', attrs: {options: RANKS, required: true}}), {writeKind: 'fill_missing'}).ids).toEqual(ALL);
            expect(allowed(channelField({mutability: 'set_on_create'}), {writeKind: 'fill_missing'}).ids).toEqual([]);
            expect(allowed(channelField({mutability: 'set_on_create', attrs: {options: RANKS, required: true}}), {writeKind: 'fill_missing', stored: 'low'}).ids).toEqual(['low']);
        });

        test('locks a text field the same way', () => {
            const text = makeField({type: 'text', object_type: 'channel', mutability: 'write_once'});
            expect(allowedOptions(text, [], {enforced: true, stored: 'x'}).locked).toBe(true);
            expect(allowedOptions(text, [], {enforced: true}).locked).toBe(false);
            expect(allowedOptions(makeField({type: 'text', mutability: 'set_on_create'}), [], {enforced: true}).locked).toBe(true);
        });

        test('a graph field locks only through its mutability, even with its options withheld', () => {
            const graph = (overrides: Partial<PropertyField> = {}) => makeField({type: 'graph', object_type: 'channel', attrs: {options_omitted: true}, ...overrides});
            expect(allowedOptions(graph(), [], {enforced: true}).locked).toBe(false);
            expect(allowedOptions(graph({mutability: 'set_on_create'}), [], {enforced: true}).locked).toBe(true);
            expect(optionListWithheld(graph())).toBe(false);
        });

        test.each(['select', 'multiselect', 'rank'] as const)('a %s field whose option list was withheld is locked, set or not, licensed or not', (type) => {
            const withheld = channelField({type, attrs: {options_omitted: true}});
            expect(optionListWithheld(withheld)).toBe(true);
            expect(allowedOptions(withheld, [], {enforced: true}).locked).toBe(true);
            expect(allowedOptions(withheld, [], {enforced: true, stored: 'mid'}).locked).toBe(true);
            expect(allowedOptions(withheld, [], {enforced: false}).locked).toBe(true);
            expect(optionListWithheld(channelField({type}))).toBe(false);
        });

        // A field broadcast arrives marked options_omitted with the cached options carried onto it.
        test('a field marked options_omitted with options in hand is not withheld', () => {
            const broadcast = makeField({type: 'select', object_type: 'channel', attrs: {options_omitted: true, options: [{id: 'a', name: 'A'}]}});
            expect(optionListWithheld(broadcast)).toBe(false);
            expect(allowedOptions(broadcast, [{id: 'a'}], {enforced: true}).locked).toBe(false);
            expect(allowedOptions(broadcast, [{id: 'a'}], {enforced: false}).locked).toBe(false);
        });

        test('an unknown mutability is treated as mutable', () => {
            const result = allowed(channelField({mutability: 'frozen' as PropertyField['mutability']}), {stored: 'mid'});
            expect(result.ids).toEqual(ALL);
            expect(result.clearable).toBe(true);
        });
    });

    test('a rule with an unknown operator or reference narrows nothing', () => {
        expect(allowed(channelField({bounds: [{operator: 'within', reference: 'parent'}]}), {stored: 'mid'}).ids).toEqual(ALL);
        expect(allowed(channelField({bounds: [{operator: 'at_or_below', reference: 'writer'}]}), {stored: 'mid'}).ids).toEqual(ALL);
    });

    test('filters nothing without Enterprise Advanced', () => {
        const field = channelField({bounds: [below('parent'), above('self')], mutability: 'write_once'});
        const result = allowedOptions(field, RANKS, {enforced: false, stored: 'mid', parents: parentsWith([systemField()], {'system-field': 'low'})});
        expect(ALL.filter((id) => result.optionIds.has(id))).toEqual(ALL);
        expect(result.clearable).toBe(true);
        expect(result.locked).toBe(false);
        expect(result.change).toBe('any');
    });

    describe('without v3 data', () => {
        test('keeps the change_policy behaviour', () => {
            const never = allowedOptions(makeRankField('never'), RANKS, {enforced: true, stored: 'mid'});
            expect(never.locked).toBe(true);
            expect(never.change).toBe('write_once');

            const raise = allowedOptions(makeRankField('raise_only'), RANKS, {enforced: true, stored: 'mid'});
            expect(ALL.filter((id) => raise.optionIds.has(id))).toEqual(['mid', 'high']);
            expect(raise.clearable).toBe(false);
        });

        test('filters nothing without Enterprise Advanced', () => {
            const result = allowedOptions(makeRankField('never'), RANKS, {enforced: false, stored: 'mid'});
            expect(ALL.filter((id) => result.optionIds.has(id))).toEqual(ALL);
            expect(result.clearable).toBe(true);
            expect(result.locked).toBe(false);
        });

        test('reads a stale editable=false as locked', () => {
            const field = makeField({type: 'rank', attrs: {options: RANKS, editable: false}});
            expect(allowedOptions(field, RANKS, {enforced: true, stored: 'low'}).locked).toBe(true);
        });

        test('allows everything under any', () => {
            const result = allowedOptions(makeRankField('any'), RANKS, {enforced: true, stored: 'mid'});
            expect(result.optionIds.size).toBe(3);
            expect(result.clearable).toBe(true);
        });
    });
});
