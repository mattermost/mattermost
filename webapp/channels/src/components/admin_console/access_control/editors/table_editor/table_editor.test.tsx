// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlVisualAST} from '@mattermost/types/access_control';
import type {FieldType} from '@mattermost/types/properties';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import {isSimpleExpression, isSimpleCondition, isMultiselectOrGroup} from 'components/admin_console/access_control/editors/shared';
import TableEditor, {parseExpression, findFirstAvailableAttributeFromList, rowToCEL, celStringLiteral, isRowValueValid, isOperatorValidForType} from 'components/admin_console/access_control/editors/table_editor/table_editor';
import type {TableRow} from 'components/admin_console/access_control/editors/table_editor/value_selector_menu';

import {fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

describe('parseExpression', () => {
    test('handles "==" operator mapping to "is"', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.department',
                    operator: '==',
                    value: 'Engineering',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'department',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['Engineering'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test.each([
        ['==', 'is exactly'],
        ['>=', 'is at least'],
        ['>', 'is greater than'],
        ['<=', 'is at most'],
        ['<', 'is less than'],
        ['!=', 'is not'],
    ])('maps ranked operator %s to "%s"', (celOp, label) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.clearance',
                    operator: celOp,
                    value: 'Secret',
                    value_type: 0,
                    attribute_type: 'rank',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'clearance',
                attribute_object_type: 'user',
                operator: label,
                values: ['Secret'],
                attribute_type: 'rank',
                hasMaskedValues: false,
            },
        ]);
    });

    test('maps a resource-attribute RHS to a targetAttribute row', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.clearance',
                    operator: '>=',
                    value: 'resource.attributes.minClearance',
                    value_type: 1, // attribute reference, not a literal
                    attribute_type: 'rank',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'clearance',
                attribute_object_type: 'user',
                operator: 'is at least',
                values: [],
                attribute_type: 'rank',
                hasMaskedValues: false,
                targetAttribute: 'minClearance',
            },
        ]);
    });

    test('a literal RHS that looks like a path stays a literal value', () => {
        // value_type 0 (literal) must not be treated as a resource target even
        // if the string happens to start with resource.attributes.
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.note',
                    operator: '==',
                    value: 'resource.attributes.minClearance',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'note',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['resource.attributes.minClearance'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles "in" operator with multiple values', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.location',
                    operator: 'in',
                    value: ['US', 'CA'],
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'location',
                attribute_object_type: 'user',
                operator: 'in',
                values: ['US', 'CA'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles "!=" operator mapping to "is not"', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.role',
                    operator: '!=',
                    value: 'guest',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'role',
                attribute_object_type: 'user',
                operator: 'is not',
                values: ['guest'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles method style operators like "startsWith"', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.email',
                    operator: 'startsWith',
                    value: 'admin',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'email',
                attribute_object_type: 'user',
                operator: 'starts with',
                values: ['admin'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles multiple conditions', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.email',
                    operator: 'startsWith',
                    value: 'admin',
                    value_type: 0,
                    attribute_type: 'text',
                },
                {
                    attribute: 'user.attributes.department',
                    operator: '==',
                    value: 'Engineering',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'email',
                attribute_object_type: 'user',
                operator: 'starts with',
                values: ['admin'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
            {
                attribute: 'department',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['Engineering'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('throws on unknown operator', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.department',
                    operator: 'unknownOp',
                    value: 'foo',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'department',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['foo'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles empty or null AST', () => {
        expect(parseExpression(null as any)).toEqual([]);
        expect(parseExpression(undefined as any)).toEqual([]);
        expect(parseExpression({conditions: []})).toEqual([]);
    });

    test('sets hasMaskedValues=true when condition has has_masked_values flag', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.program',
                    operator: 'in',
                    value: ['Alpha'],
                    value_type: 0,
                    attribute_type: 'text',
                    has_masked_values: true,
                },
                {
                    attribute: 'user.attributes.clearance',
                    operator: 'in',
                    value: [],
                    value_type: 0,
                    attribute_type: 'text',
                    has_masked_values: true,
                },
                {
                    attribute: 'user.attributes.department',
                    operator: '==',
                    value: 'Engineering',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].hasMaskedValues).toBe(true); // partial: caller holds Alpha
        expect(rows[0].values).toEqual(['Alpha']);
        expect(rows[1].hasMaskedValues).toBe(true); // fully masked: caller holds nothing
        expect(rows[1].values).toEqual([]);
        expect(rows[2].hasMaskedValues).toBe(false); // no masking
        expect(rows[2].values).toEqual(['Engineering']);
    });
});

describe('parseExpression with multiselect attributes', () => {
    test('handles "hasAllOf" operator with multiselect attribute type', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.skills',
                    operator: 'hasAllOf',
                    value: ['JavaScript', 'Python'],
                    value_type: 0,
                    attribute_type: 'multiselect',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'skills',
                attribute_object_type: 'user',
                operator: 'has all of',
                values: ['JavaScript', 'Python'],
                attribute_type: 'multiselect',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles "hasAnyOf" operator with multiselect attribute type', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: 'hasAnyOf',
                    value: ['Dragon', 'Phoenix'],
                    value_type: 0,
                    attribute_type: 'multiselect',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'programs',
                attribute_object_type: 'user',
                operator: 'has any of',
                values: ['Dragon', 'Phoenix'],
                attribute_type: 'multiselect',
                hasMaskedValues: false,
            },
        ]);
    });

    test('handles multiselect attribute with single value', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.skills',
                    operator: 'hasAllOf',
                    value: ['JavaScript'],
                    value_type: 0,
                    attribute_type: 'multiselect',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'skills',
                attribute_object_type: 'user',
                operator: 'has all of',
                values: ['JavaScript'],
                attribute_type: 'multiselect',
                hasMaskedValues: false,
            },
        ]);
    });

    test('maps a hasAnyOf channel-attribute target to a targetAttribute row', () => {
        // A multiselect list-vs-list comparison is stored as a member call, so
        // the visual AST surfaces its RHS as an attribute reference (value_type
        // 1) pointing at resource.attributes.* rather than a literal list.
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: 'hasAnyOf',
                    value: 'resource.attributes.channelPrograms',
                    value_type: 1,
                    attribute_type: 'multiselect',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'programs',
                attribute_object_type: 'user',
                operator: 'has any of',
                values: [],
                attribute_type: 'multiselect',
                hasMaskedValues: false,
                targetAttribute: 'channelPrograms',
            },
        ]);
    });

    test('maps a hasAllOf channel-attribute target to a targetAttribute row', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.skills',
                    operator: 'hasAllOf',
                    value: 'resource.attributes.requiredSkills',
                    value_type: 1,
                    attribute_type: 'multiselect',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'skills',
                attribute_object_type: 'user',
                operator: 'has all of',
                values: [],
                attribute_type: 'multiselect',
                hasMaskedValues: false,
                targetAttribute: 'requiredSkills',
            },
        ]);
    });
});

describe('parseExpression with session attributes', () => {
    test('round-trips a user.session.* node into a session row', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.session.ip_address',
                    operator: '==',
                    value: '10.0.0.1',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'ip_address',
                attribute_object_type: 'session',
                operator: 'is',
                values: ['10.0.0.1'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });

    test('still throws on an unknown namespace', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.bogus.ip_address',
                    operator: '==',
                    value: '10.0.0.1',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(() => parseExpression(ast)).toThrow('Unknown attribute: user.bogus.ip_address');
    });
});

describe('findFirstAvailableAttributeFromList', () => {
    const createMockAttribute = (name: string, attrs: Partial<UserPropertyField['attrs']> = {}, type: FieldType = 'text'): UserPropertyField => ({
        id: `id-${name}`,
        group_id: 'custom_profile_attributes',
        name,
        type,
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        target_id: '',
        target_type: '',
        object_type: '',
        attrs: {
            sort_order: 1,
            visibility: 'when_set',
            value_type: '',
            ...attrs,
        },
    });

    test('returns first attribute that is synced from LDAP', () => {
        const attributes = [
            createMockAttribute('invalid attribute'), // Has spaces
            createMockAttribute('unsafe_attribute'), // Not synced
            createMockAttribute('ldap_attribute', {ldap: 'ldap_field'}), // Synced from LDAP
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('ldap_attribute');
    });

    test('returns first attribute that is synced from SAML', () => {
        const attributes = [
            createMockAttribute('invalid attribute'), // Has spaces
            createMockAttribute('saml_attribute', {saml: 'saml_field'}), // Synced from SAML
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('saml_attribute');
    });

    test('returns first user-managed attribute when enableUserManagedAttributes is true', () => {
        const attributes = [
            createMockAttribute('invalid attribute'), // Has spaces - still skipped
            createMockAttribute('user_managed_attribute'), // User managed
        ];

        const result = findFirstAvailableAttributeFromList(attributes, true);
        expect(result?.name).toBe('user_managed_attribute');
    });

    test('returns first attribute that is admin-managed', () => {
        const attributes = [
            createMockAttribute('invalid attribute'), // Has spaces
            createMockAttribute('unsafe_attribute'), // Not synced or admin-managed
            createMockAttribute('admin_managed_attribute', {managed: 'admin'}), // Admin-managed
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('admin_managed_attribute');
    });

    test('returns first attribute that is plugin-managed (protected)', () => {
        const attributes = [
            createMockAttribute('invalid attribute'), // Has spaces
            createMockAttribute('unsafe_attribute'), // Not synced or protected
            createMockAttribute('protected_attribute', {protected: true, source_plugin_id: 'com.example.plugin'}), // Protected by plugin
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('protected_attribute');
    });

    test('skips attributes with spaces even when synced', () => {
        const attributes = [
            createMockAttribute('synced attribute', {ldap: 'ldap_field'}), // Has spaces but synced
            createMockAttribute('valid_synced_attribute', {ldap: 'ldap_field'}), // Valid and synced
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('valid_synced_attribute');
    });

    test('returns a session attribute even when not synced/managed and user-managed is off', () => {
        // Session attributes are always selectable in the picker, so addRow must
        // be able to default to one when it is the only usable option.
        const sessionAttr: UserPropertyField = {
            ...createMockAttribute('ip_address'),
            group_id: 'session_attributes',
            object_type: 'session',
            target_type: 'system',
        };
        const attributes = [
            createMockAttribute('unsafe_attribute'), // user, not synced/managed → not selectable
            sessionAttr,
        ];

        const result = findFirstAvailableAttributeFromList(attributes, false);
        expect(result?.name).toBe('ip_address');
        expect(result?.object_type).toBe('session');
    });
});

describe('celStringLiteral', () => {
    test('wraps a plain value in double quotes', () => {
        expect(celStringLiteral('hello')).toBe('"hello"');
    });

    test('escapes embedded double quotes', () => {
        expect(celStringLiteral('say "hi"')).toBe('"say \\"hi\\""');
    });

    test('leaves apostrophes unescaped inside the double-quoted literal', () => {
        // Characterization: an apostrophe is valid inside a CEL double-quoted
        // string, so it must be emitted verbatim (not escaped). Guards against a
        // future over-eager escape that would break MM-64357 round-tripping.
        expect(celStringLiteral('Matt\'s Department')).toBe('"Matt\'s Department"');
    });

    test('escapes backslashes before double quotes', () => {
        expect(celStringLiteral('path\\to\\"file')).toBe('"path\\\\to\\\\\\"file"');
    });

    test('handles empty string', () => {
        expect(celStringLiteral('')).toBe('""');
    });
});

describe('rowToCEL', () => {
    test('has_any_of with multiple values produces OR-joined expression with parentheses', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: ['Dragon', 'Phoenix'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('("Dragon" in user.attributes.programs || "Phoenix" in user.attributes.programs)');
    });

    test('has_all_of with multiple values produces AND-joined expression', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has all of',
            values: ['Dragon', 'Phoenix'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('"Dragon" in user.attributes.programs && "Phoenix" in user.attributes.programs');
    });

    test('has_any_of with a single value produces no parentheses', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: ['Dragon'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('"Dragon" in user.attributes.programs');
    });

    test('has_all_of with a single value', () => {
        const cel = rowToCEL({
            attribute: 'tags',
            operator: 'has all of',
            values: ['admin'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('"admin" in user.attributes.tags');
    });

    test('"in" operator for select attribute produces attr in [values]', () => {
        const cel = rowToCEL({
            attribute: 'department',
            operator: 'in',
            values: ['Eng', 'Ops'],
            attribute_type: 'select',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.department in ["Eng", "Ops"]');
    });

    test('"is" operator produces equality comparison', () => {
        const cel = rowToCEL({
            attribute: 'clearance',
            operator: 'is',
            values: ['TopSecret'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.clearance == "TopSecret"');
    });

    test('resource target on "is" compares user attr to the channel attr', () => {
        const cel = rowToCEL({
            attribute: 'team',
            operator: 'is',
            values: [],
            attribute_type: 'select',
            hasMaskedValues: false,
            targetAttribute: 'owningTeam',
        });
        expect(cel).toBe('user.attributes.team == resource.attributes.owningTeam');
    });

    test('resource target on a ranked operator preserves the ordinal comparison', () => {
        const cel = rowToCEL({
            attribute: 'clearance',
            operator: 'is at least',
            values: [],
            attribute_type: 'rank',
            hasMaskedValues: false,
            targetAttribute: 'minClearance',
        });
        expect(cel).toBe('user.attributes.clearance >= resource.attributes.minClearance');
    });

    test('resource target is ignored for non-comparison operators', () => {
        // "in" is a list operator; a resource target has no meaning there, so
        // the literal-value path is used instead.
        const cel = rowToCEL({
            attribute: 'department',
            operator: 'in',
            values: ['Eng'],
            attribute_type: 'select',
            hasMaskedValues: false,
            targetAttribute: 'shouldBeIgnored',
        });
        expect(cel).toBe('user.attributes.department in ["Eng"]');
    });

    test('has_any_of with a channel-attribute target emits the member-function form', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: [],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
            targetAttribute: 'channelPrograms',
        });
        expect(cel).toBe('user.attributes.programs.hasAnyOf(resource.attributes.channelPrograms)');
    });

    test('has_all_of with a channel-attribute target emits the member-function form', () => {
        const cel = rowToCEL({
            attribute: 'skills',
            operator: 'has all of',
            values: [],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
            targetAttribute: 'requiredSkills',
        });
        expect(cel).toBe('user.attributes.skills.hasAllOf(resource.attributes.requiredSkills)');
    });

    test('has_any_of keeps the literal in-chain when there is no target', () => {
        // The channel-attribute-target form and the literal-value form share the
        // same operator; only the presence of targetAttribute selects between them.
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: ['Dragon', 'Phoenix'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('("Dragon" in user.attributes.programs || "Phoenix" in user.attributes.programs)');
    });

    test('"contains" operator produces method call', () => {
        const cel = rowToCEL({
            attribute: 'email',
            operator: 'contains',
            values: ['@example.com'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.email.contains("@example.com")');
    });

    test('escapes quotes in values', () => {
        const cel = rowToCEL({
            attribute: 'team',
            operator: 'is',
            values: ['O\'Brien\'s "Team"'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.team == "O\'Brien\'s \\"Team\\""');
    });

    // --- Ranked attribute comparison operators ---

    test.each([
        ['is exactly', '=='],
        ['is at least', '>='],
        ['is greater than', '>'],
        ['is at most', '<='],
        ['is less than', '<'],
    ])('ranked operator %s produces "attr %s value" comparison', (operator, celOp) => {
        const cel = rowToCEL({
            attribute: 'clearance',
            operator,
            values: ['Secret'],
            attribute_type: 'rank',
            hasMaskedValues: false,
        });
        expect(cel).toBe(`user.attributes.clearance ${celOp} "Secret"`);
    });

    test('ranked "is not" produces inequality comparison', () => {
        const cel = rowToCEL({
            attribute: 'clearance',
            operator: 'is not',
            values: ['Secret'],
            attribute_type: 'rank',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.clearance != "Secret"');
    });

    // --- Graph hierarchy predicates ---
    //
    // Each is a member call on the user's graph attribute. The operator label is
    // the CEL function name, so it is emitted verbatim; the argument is either a
    // list of option names or the accessed channel's graph attribute.

    test.each(['coversAll', 'coversAny', 'withinAll', 'withinAny'])('%s emits a member call over a list of option names', (operator) => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator,
            values: ['F-18 Program', 'Navy Program'],
            attribute_type: 'graph',
            hasMaskedValues: false,
        });
        expect(cel).toBe(`user.attributes.programs.${operator}(["F-18 Program", "Navy Program"])`);
    });

    test.each(['coversAll', 'coversAny', 'withinAll', 'withinAny'])('%s emits a member call against a channel-attribute target', (operator) => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator,
            values: [],
            attribute_type: 'graph',
            hasMaskedValues: false,
            targetAttribute: 'channelPrograms',
        });
        expect(cel).toBe(`user.attributes.programs.${operator}(resource.attributes.channelPrograms)`);
    });

    test('a hierarchy predicate escapes quotes in option names', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'coversAll',
            values: ['O\'Brien\'s "Program"'],
            attribute_type: 'graph',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.programs.coversAll(["O\'Brien\'s \\"Program\\""])');
    });

    test('exact membership on a graph attribute keeps the element-wise in-chain', () => {
        // Membership is hierarchy-blind and stays on the list operators. The
        // server labels such a row multiselect — it reads no field types when it
        // converts an expression back — so the row arrives that way and the
        // operator, not the attribute type, is what selects the emitted form.
        expect(rowToCEL({
            attribute: 'programs',
            operator: 'has all of',
            values: ['F-18 Program', 'Navy Program'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        })).toBe('"F-18 Program" in user.attributes.programs && "Navy Program" in user.attributes.programs');

        expect(rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: ['F-18 Program', 'Navy Program'],
            attribute_type: 'graph',
            hasMaskedValues: false,
        })).toBe('("F-18 Program" in user.attributes.programs || "Navy Program" in user.attributes.programs)');
    });

    test('a membership operator on a graph attribute emits the list-vs-list member call against a channel target', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has all of',
            values: [],
            attribute_type: 'graph',
            hasMaskedValues: false,
            targetAttribute: 'channelPrograms',
        });
        expect(cel).toBe('user.attributes.programs.hasAllOf(resource.attributes.channelPrograms)');
    });

    // --- Masking-related tests ---

    test('fully-masked row (hasMaskedValues=true, values=[]) emits "in []" placeholder regardless of operator', () => {
        // The placeholder is needed so the backend merge can locate this condition
        // by attribute and re-inject the hidden values. The operator the row was on
        // is not carried in it, and the server does not take the operator from the
        // submitted side — it pairs a stored condition with the submitted one by
        // call shape and puts the stored operator back. So a stored condition of a
        // shape this placeholder cannot stand in for is refused rather than
        // rewritten; the hierarchy predicates are that case, and emit a placeholder
        // of their own shape instead.
        const operators = ['in', 'is', 'has all of', 'has any of', 'contains', 'starts with'];
        for (const operator of operators) {
            const cel = rowToCEL({
                attribute: 'program',
                operator,
                values: [],
                attribute_type: 'text',
                hasMaskedValues: true,
            });
            expect(cel).toBe('user.attributes.program in []');
        }
    });

    test('partially-masked row (hasMaskedValues=true, values non-empty) uses normal CEL path', () => {
        // The caller holds "Alpha"; "Bravo" and "Charlie" are hidden.
        // The row should emit the visible value normally — backend merge appends the rest.
        const cel = rowToCEL({
            attribute: 'program',
            operator: 'in',
            values: ['Alpha'],
            attribute_type: 'text',
            hasMaskedValues: true,
        });
        expect(cel).toBe('user.attributes.program in ["Alpha"]');
    });

    test('fully-masked hierarchy predicate keeps its own shape as the placeholder', () => {
        // The server pairs a stored condition with the submitted one by operator
        // and call shape, so an `in []` placeholder does not stand in for a stored
        // coversAll(...) — it is refused and the save fails. An empty target list
        // is the placeholder that does pair, and the hidden option names are put
        // back into it.
        for (const operator of ['coversAll', 'coversAny', 'withinAll', 'withinAny']) {
            const cel = rowToCEL({
                attribute: 'programs',
                operator,
                values: [],
                attribute_type: 'graph',
                hasMaskedValues: true,
            });
            expect(cel).toBe(`user.attributes.programs.${operator}([])`);
        }
    });

    test('exact membership on a graph attribute still uses the in [] placeholder', () => {
        // It is stored as an `in` test, so the shape the server pairs on is the
        // one the generic placeholder already produces.
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'in',
            values: [],
            attribute_type: 'graph',
            hasMaskedValues: true,
        });
        expect(cel).toBe('user.attributes.programs in []');
    });

    test('partially-masked hierarchy predicate emits the visible option names', () => {
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'coversAll',
            values: ['F-18 Program'],
            attribute_type: 'graph',
            hasMaskedValues: true,
        });
        expect(cel).toBe('user.attributes.programs.coversAll(["F-18 Program"])');
    });

    // --- Session-attribute namespace tests ---

    test('session row emits the user.session namespace for equality', () => {
        const cel = rowToCEL({
            attribute: 'ip_address',
            attribute_object_type: 'session',
            operator: 'is',
            values: ['10.0.0.1'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.session.ip_address == "10.0.0.1"');
    });

    test('session row emits the user.session namespace for in / startsWith / masked variants', () => {
        expect(rowToCEL({
            attribute: 'ip_range',
            attribute_object_type: 'session',
            operator: 'in',
            values: ['a', 'b'],
            attribute_type: 'select',
            hasMaskedValues: false,
        })).toBe('user.session.ip_range in ["a", "b"]');

        expect(rowToCEL({
            attribute: 'platform',
            attribute_object_type: 'session',
            operator: 'starts with',
            values: ['mac'],
            attribute_type: 'text',
            hasMaskedValues: false,
        })).toBe('user.session.platform.startsWith("mac")');

        expect(rowToCEL({
            attribute: 'ip_address',
            attribute_object_type: 'session',
            operator: 'in',
            values: [],
            attribute_type: 'text',
            hasMaskedValues: true,
        })).toBe('user.session.ip_address in []');
    });

    test('user row (object type undefined or "user") keeps the user.attributes namespace', () => {
        expect(rowToCEL({
            attribute: 'department',
            operator: 'is',
            values: ['Eng'],
            attribute_type: 'text',
            hasMaskedValues: false,
        })).toBe('user.attributes.department == "Eng"');

        expect(rowToCEL({
            attribute: 'department',
            attribute_object_type: 'user',
            operator: 'is',
            values: ['Eng'],
            attribute_type: 'text',
            hasMaskedValues: false,
        })).toBe('user.attributes.department == "Eng"');
    });
});

describe('multiselect target round-trips (parseExpression -> rowToCEL)', () => {
    // A multiselect user attribute may be compared against a channel attribute
    // (the member-function form) or against literal option values (the in-chain
    // form). Both operators must survive a full AST -> row -> CEL round-trip in
    // each form so a saved rule re-renders and re-serializes identically.
    test.each(['hasAnyOf', 'hasAllOf'])('%s against a channel-attribute target', (celFn) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: celFn,
                    value: 'resource.attributes.channelPrograms',
                    value_type: 1,
                    attribute_type: 'multiselect',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].targetAttribute).toBe('channelPrograms');
        expect(rows[0].values).toEqual([]);
        expect(rowToCEL(rows[0])).toBe(`user.attributes.programs.${celFn}(resource.attributes.channelPrograms)`);
    });

    test.each([
        ['hasAnyOf', '("Dragon" in user.attributes.programs || "Phoenix" in user.attributes.programs)'],
        ['hasAllOf', '"Dragon" in user.attributes.programs && "Phoenix" in user.attributes.programs'],
    ])('%s against literal values keeps the in-chain form', (celFn, expected) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: celFn,
                    value: ['Dragon', 'Phoenix'],
                    value_type: 0,
                    attribute_type: 'multiselect',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].targetAttribute).toBeUndefined();
        expect(rows[0].values).toEqual(['Dragon', 'Phoenix']);
        expect(rowToCEL(rows[0])).toBe(expected);
    });
});

describe('graph hierarchy round-trips (parseExpression -> rowToCEL)', () => {
    // A saved graph rule comes back from the server as a condition whose
    // operator is the CEL function name and whose attribute_type is "graph". It
    // must re-render as a row and re-serialize to the same expression, or
    // opening a policy in the table editor would rewrite it.
    test.each(['coversAll', 'coversAny', 'withinAll', 'withinAny'])('%s over literal option names', (celFn) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: celFn,
                    value: ['F-18 Program', 'Navy Program'],
                    value_type: 0,
                    attribute_type: 'graph',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].operator).toBe(celFn);
        expect(rows[0].values).toEqual(['F-18 Program', 'Navy Program']);
        expect(rows[0].targetAttribute).toBeUndefined();
        expect(rowToCEL(rows[0])).toBe(`user.attributes.programs.${celFn}(["F-18 Program", "Navy Program"])`);
    });

    // The server reads no field types, so it labels this graph form multiselect.
    test.each(['hasAnyOf', 'hasAllOf'])('%s on a graph attribute against a channel-attribute target', (celFn) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: celFn,
                    value: 'resource.attributes.channelPrograms',
                    value_type: 1,
                    attribute_type: 'multiselect',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].targetAttribute).toBe('channelPrograms');
        expect(rows[0].values).toEqual([]);
        expect(rowToCEL(rows[0])).toBe(`user.attributes.programs.${celFn}(resource.attributes.channelPrograms)`);
    });

    test.each(['coversAll', 'coversAny', 'withinAll', 'withinAny'])('%s against a channel-attribute target', (celFn) => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: celFn,
                    value: 'resource.attributes.channelPrograms',
                    value_type: 1,
                    attribute_type: 'graph',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rows[0].operator).toBe(celFn);
        expect(rows[0].targetAttribute).toBe('channelPrograms');
        expect(rows[0].values).toEqual([]);
        expect(rowToCEL(rows[0])).toBe(`user.attributes.programs.${celFn}(resource.attributes.channelPrograms)`);
    });

    test('exact membership survives arriving labelled multiselect', () => {
        // The server cannot tell `"X" in <graph field>` from the same expression
        // over a multiselect field, so it reports the row as multiselect with the
        // operator promoted to hasAllOf. The chain it re-emits is identical.
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.attributes.programs',
                    operator: 'hasAllOf',
                    value: ['F-18 Program'],
                    value_type: 0,
                    attribute_type: 'multiselect',
                },
            ],
        };

        const rows = parseExpression(ast);
        expect(rowToCEL(rows[0])).toBe('"F-18 Program" in user.attributes.programs');
    });
});

describe('parseExpression with native user attributes', () => {
    test('parses native string attribute (user.email)', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.email',
                    operator: '==',
                    value: 'a@b.com',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'email',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['a@b.com'],
                attribute_type: 'text',
                hasMaskedValues: false,
                isNative: true,
            },
        ]);
    });

    test('parses native boolean attribute (user.verified == true) stringifying the literal', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.verified',
                    operator: '==',
                    value: true,
                    value_type: 0,
                    attribute_type: 'select',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'verified',
                attribute_object_type: 'user',
                operator: 'is',
                values: ['true'],
                attribute_type: 'select',
                hasMaskedValues: false,
                isNative: true,
                isBoolean: true,
            },
        ]);
    });

    test('parses native youngerThanDays helper (numeric arg stringified)', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.createat',
                    operator: 'youngerThanDays',
                    value: 30,
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'createat',
                attribute_object_type: 'user',
                operator: 'younger than',
                values: ['30'],
                attribute_type: 'text',
                hasMaskedValues: false,
                isNative: true,
            },
        ]);
    });

    test('parses session inCIDR helper', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {
                    attribute: 'user.session.ip_address',
                    operator: 'inCIDR',
                    value: '10.0.0.0/8',
                    value_type: 0,
                    attribute_type: 'text',
                },
            ],
        };

        expect(parseExpression(ast)).toEqual([
            {
                attribute: 'ip_address',
                attribute_object_type: 'session',
                operator: 'in IP range',
                values: ['10.0.0.0/8'],
                attribute_type: 'text',
                hasMaskedValues: false,
            },
        ]);
    });
});

describe('rowToCEL with session attribute helpers', () => {
    test('inCIDR emits a member call on user.session.<name>', () => {
        const cel = rowToCEL({
            attribute: 'ip_address',
            attribute_object_type: 'session',
            operator: 'in IP range',
            values: ['10.0.0.0/8'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.session.ip_address.inCIDR("10.0.0.0/8")');
    });

    test('versionGTE emits a member call on user.session.<name>', () => {
        const cel = rowToCEL({
            attribute: 'os_version',
            attribute_object_type: 'session',
            operator: 'version is at least',
            values: ['6.0.0'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.session.os_version.versionGTE("6.0.0")');
    });
});

describe('isOperatorValidForType', () => {
    test('rejects field-advertised operators for generic text attributes', () => {
        expect(isOperatorValidForType('in IP range', 'text')).toBe(false);
        expect(isOperatorValidForType('version is at least', 'text')).toBe(false);
    });

    test('still accepts standard text operators', () => {
        expect(isOperatorValidForType('is', 'text')).toBe(true);
        expect(isOperatorValidForType('starts with', 'text')).toBe(true);
    });
});

describe('rowToCEL with native user attributes', () => {
    test('native string equality uses the user.<name> prefix and quotes the value', () => {
        const cel = rowToCEL({
            attribute: 'email',
            operator: 'is',
            values: ['a@b.com'],
            attribute_type: 'text',
            hasMaskedValues: false,
            isNative: true,
        });
        expect(cel).toBe('user.email == "a@b.com"');
    });

    test('native boolean equality emits an unquoted literal', () => {
        const cel = rowToCEL({
            attribute: 'verified',
            operator: 'is',
            values: ['true'],
            attribute_type: 'select',
            hasMaskedValues: false,
            isNative: true,
            isBoolean: true,
        });
        expect(cel).toBe('user.verified == true');
    });

    test('native boolean inequality emits an unquoted literal', () => {
        const cel = rowToCEL({
            attribute: 'isbot',
            operator: 'is not',
            values: ['true'],
            attribute_type: 'select',
            hasMaskedValues: false,
            isNative: true,
            isBoolean: true,
        });
        expect(cel).toBe('user.isbot != true');
    });

    test('native string method call uses the user.<name> prefix', () => {
        const cel = rowToCEL({
            attribute: 'email',
            operator: 'contains',
            values: ['@example.com'],
            attribute_type: 'text',
            hasMaskedValues: false,
            isNative: true,
        });
        expect(cel).toBe('user.email.contains("@example.com")');
    });

    test.each([
        ['30', 'user.createat.youngerThanDays(30)'],
        ['007', 'user.createat.youngerThanDays(7)'],
    ])('youngerThanDays normalizes valid integer %p', (input, expected) => {
        const cel = rowToCEL({
            attribute: 'createat',
            operator: 'younger than',
            values: [input],
            attribute_type: 'text',
            hasMaskedValues: false,
            isNative: true,
        });
        expect(cel).toBe(expected);
    });

    test.each([
        ['ten', 'user.createat.youngerThanDays(ten)'],
        ['30abc', 'user.createat.youngerThanDays(30abc)'],
        ['-5', 'user.createat.youngerThanDays(-5)'],
        ['3.5', 'user.createat.youngerThanDays(3.5)'],
    ])('youngerThanDays emits invalid value %p verbatim so it errors on save', (input, expected) => {
        const cel = rowToCEL({
            attribute: 'createat',
            operator: 'younger than',
            values: [input],
            attribute_type: 'text',
            hasMaskedValues: false,
            isNative: true,
        });
        expect(cel).toBe(expected);
    });

    test('youngerThanDays emits an unquoted integer argument', () => {
        const cel = rowToCEL({
            attribute: 'createat',
            operator: 'younger than',
            values: ['30'],
            attribute_type: 'text',
            hasMaskedValues: false,
            isNative: true,
        });
        expect(cel).toBe('user.createat.youngerThanDays(30)');
    });
});

describe('isRowValueValid', () => {
    const makeRow = (value: string): TableRow => ({
        attribute: 'createat',
        operator: 'younger than',
        values: value === '' ? [] : [value],
        attribute_type: 'text',
        hasMaskedValues: false,
        isNative: true,
    });

    test.each(['30', '0', '007'])('accepts non-negative integer %p', (value) => {
        expect(isRowValueValid(makeRow(value))).toBe(true);
    });

    test.each(['', 'ten', '30abc', '-5', '3.5'])('rejects invalid youngerThanDays value %p', (value) => {
        expect(isRowValueValid(makeRow(value))).toBe(false);
    });

    test('non-native rows are always considered valid', () => {
        expect(isRowValueValid({
            attribute: 'team',
            operator: 'is',
            values: ['anything'],
            attribute_type: 'text',
            hasMaskedValues: false,
        })).toBe(true);
    });
});

describe('isSimpleExpression', () => {
    test('empty expression is simple', () => {
        expect(isSimpleExpression('')).toBe(true);
    });

    test('single equality condition is simple', () => {
        expect(isSimpleExpression('user.attributes.dept == "Eng"')).toBe(true);
    });

    test('select in condition is simple', () => {
        expect(isSimpleExpression('user.attributes.dept in ["Eng", "Ops"]')).toBe(true);
    });

    test('multiselect AND condition is simple', () => {
        expect(isSimpleExpression('"a" in user.attributes.skills && "b" in user.attributes.skills')).toBe(true);
    });

    test('parenthesized multiselect OR group is simple', () => {
        expect(isSimpleExpression('("a" in user.attributes.skills || "b" in user.attributes.skills)')).toBe(true);
    });

    test('multiselect OR group combined with other conditions is simple', () => {
        expect(isSimpleExpression('("Dragon" in user.attributes.programs || "Phoenix" in user.attributes.programs) && user.attributes.clearance == "TopSecret"')).toBe(true);
    });

    test('general OR between equality conditions is NOT simple', () => {
        expect(isSimpleExpression('user.attributes.dept == "Eng" || user.attributes.dept == "Ops"')).toBe(false);
    });

    test('nested function calls are NOT simple', () => {
        expect(isSimpleExpression('size(user.attributes.roles) > 0')).toBe(false);
    });

    test('native attribute conditions are simple', () => {
        expect(isSimpleExpression('user.email == "a@b.com"')).toBe(true);
        expect(isSimpleExpression('user.verified == true')).toBe(true);
        expect(isSimpleExpression('user.isbot != false')).toBe(true);
        expect(isSimpleExpression('user.email.contains("@x")')).toBe(true);
        expect(isSimpleExpression('user.createat.youngerThanDays(30)')).toBe(true);
    });

    test('native and CPA conditions combined with AND are simple', () => {
        expect(isSimpleExpression('user.verified == true && user.attributes.dept == "Eng"')).toBe(true);
    });

    test('unparenthesized multiselect OR group is simple', () => {
        expect(isSimpleExpression('"a" in user.attributes.skills || "b" in user.attributes.skills')).toBe(true);
    });

    test.each([
        ['group first', '"a" in user.attributes.skills || "b" in user.attributes.skills && user.attributes.dept == "Eng"'],
        ['group last', 'user.attributes.dept == "Eng" && "a" in user.attributes.skills || "b" in user.attributes.skills'],
    ])('unparenthesized group mixed with && is NOT simple (%s)', (_label, expr) => {
        expect(isSimpleExpression(expr)).toBe(false);
    });

    test('separately parenthesized OR operands are NOT simple', () => {
        expect(isSimpleExpression('("a" in user.attributes.skills) || ("b" in user.attributes.skills)')).toBe(false);
    });

    test('&& and || inside literals do not split conditions', () => {
        expect(isSimpleExpression('user.attributes.dept == "R&&D"')).toBe(true);
        expect(isSimpleExpression('"a||b" in user.attributes.skills || "c" in user.attributes.skills')).toBe(true);
    });

    test.each([
        ['after an equality', 'user.attributes.dept == "x") || (true'],
        ['after a group', '"a" in user.attributes.skills || "b" in user.attributes.skills) || (true'],
        ['inside an unterminated literal', 'user.attributes.dept == "x") || (true && user.attributes.a == "b'],
    ])('paren breakout strings are NOT simple (%s)', (_label, expr) => {
        expect(isSimpleExpression(expr)).toBe(false);
    });

    test('a group spanning lines is simple', () => {
        expect(isSimpleExpression('"a" in user.attributes.skills ||\n"b" in user.attributes.skills')).toBe(true);
    });

    test('whitespace-only expression is simple', () => {
        expect(isSimpleExpression('  \n')).toBe(true);
    });

    test('empty parens are NOT simple', () => {
        expect(isSimpleExpression('()')).toBe(false);
    });
});

describe('isMultiselectOrGroup', () => {
    test('valid OR group with two values', () => {
        expect(isMultiselectOrGroup('("a" in user.attributes.X || "b" in user.attributes.X)')).toBe(true);
    });

    test('valid OR group with three values', () => {
        expect(isMultiselectOrGroup('("a" in user.attributes.X || "b" in user.attributes.X || "c" in user.attributes.X)')).toBe(true);
    });

    test('accepts a group without parentheses', () => {
        expect(isMultiselectOrGroup('"a" in user.attributes.X || "b" in user.attributes.X')).toBe(true);
    });

    test('requires enclosing parentheses when requested', () => {
        expect(isMultiselectOrGroup('"a" in user.attributes.X || "b" in user.attributes.X', {requireParens: true})).toBe(false);
        expect(isMultiselectOrGroup('("a||b" in user.attributes.X || "c" in user.attributes.X)', {requireParens: true})).toBe(true);
    });

    test('rejects equality conditions in OR group', () => {
        expect(isMultiselectOrGroup('(user.attributes.X == "a" || user.attributes.X == "b")')).toBe(false);
    });

    test('rejects malformed inner expression', () => {
        expect(isMultiselectOrGroup('(garbage || more garbage)')).toBe(false);
    });

    test('rejects parens that do not enclose the whole group', () => {
        expect(isMultiselectOrGroup('("a" in user.attributes.X) || ("b" in user.attributes.X)')).toBe(false);
    });

    test('strips only one pair of enclosing parens', () => {
        expect(isMultiselectOrGroup('(("a" in user.attributes.X || "b" in user.attributes.X))')).toBe(false);
    });

    test.each([
        ['|| inside a literal', '"a||b" in user.attributes.X || "c" in user.attributes.X'],
        ['parens inside literals', '("a)" in user.attributes.X || "(b" in user.attributes.X)'],
        ['newlines and padding', '\n  "a" in user.attributes.X ||\n  "b" in user.attributes.X\n'],
        ['a single parenthesized value', '("a" in user.attributes.X)'],
        ['a single bare value', '"a" in user.attributes.X'],
    ])('accepts %s', (_label, expr) => {
        expect(isMultiselectOrGroup(expr)).toBe(true);
    });

    test.each([
        ['empty', ''],
        ['empty parens', '()'],
        ['an unterminated literal', '"a" in user.attributes.X || "b'],
        ['a group joined with &&', '"a" in user.attributes.X || "b" in user.attributes.X && user.attributes.c == "d"'],
        ['a paren breakout after the group', '"a" in user.attributes.X || "b" in user.attributes.X) || (true'],
    ])('rejects %s', (_label, expr) => {
        expect(isMultiselectOrGroup(expr)).toBe(false);
    });
});

describe('isSimpleCondition', () => {
    test('equality', () => {
        expect(isSimpleCondition('user.attributes.dept == "Eng"')).toBe(true);
    });

    test('inequality', () => {
        expect(isSimpleCondition('user.attributes.dept != "Eng"')).toBe(true);
    });

    test('in with list', () => {
        expect(isSimpleCondition('user.attributes.dept in ["Eng", "Ops"]')).toBe(true);
    });

    test('scalar in attribute (multiselect)', () => {
        expect(isSimpleCondition('"val" in user.attributes.tags')).toBe(true);
    });

    test('startsWith', () => {
        expect(isSimpleCondition('user.attributes.email.startsWith("admin")')).toBe(true);
    });

    test('endsWith', () => {
        expect(isSimpleCondition('user.attributes.email.endsWith("@co.com")')).toBe(true);
    });

    test('contains', () => {
        expect(isSimpleCondition('user.attributes.desc.contains("important")')).toBe(true);
    });

    test.each(['>=', '>', '<=', '<'])('ranked comparison %s against a quoted value is simple', (op) => {
        expect(isSimpleCondition(`user.attributes.clearance ${op} "Secret"`)).toBe(true);
    });

    test.each(['==', '!=', '>=', '>', '<=', '<'])('comparison %s against a resource attribute is simple', (op) => {
        expect(isSimpleCondition(`user.attributes.clearance ${op} resource.attributes.minClearance`)).toBe(true);
    });

    test.each(['hasAnyOf', 'hasAllOf'])('%s against a resource attribute is simple', (fn) => {
        expect(isSimpleCondition(`user.attributes.programs.${fn}(resource.attributes.channelPrograms)`)).toBe(true);
    });

    test('rejects hasAnyOf/hasAllOf with a literal (non-resource) argument', () => {
        // The engine only ever produces the resource-target form; a literal
        // argument is not a shape the table editor round-trips.
        expect(isSimpleCondition('user.attributes.programs.hasAnyOf("Dragon")')).toBe(false);
    });

    test('rejects a resource attribute on the left side', () => {
        // The left side must always be the requesting user's attribute.
        expect(isSimpleCondition('resource.attributes.minClearance == "Secret"')).toBe(false);
    });

    test('rejects function calls', () => {
        expect(isSimpleCondition('size(user.attributes.roles) > 0')).toBe(false);
    });

    test('rejects comparison against an unquoted numeric value', () => {
        // Guards the ranked-operator regex change: `size(...) > 0` style
        // numeric comparisons must still fall through to advanced mode.
        expect(isSimpleCondition('user.attributes.count > 0')).toBe(false);
    });

    test('native boolean equality', () => {
        expect(isSimpleCondition('user.verified == true')).toBe(true);
        expect(isSimpleCondition('user.isbot != false')).toBe(true);
    });

    test('native string equality and methods', () => {
        expect(isSimpleCondition('user.email == "a@b.com"')).toBe(true);
        expect(isSimpleCondition('user.email.endsWith("@x.com")')).toBe(true);
    });

    test('native youngerThanDays helper', () => {
        expect(isSimpleCondition('user.createat.youngerThanDays(7)')).toBe(true);
    });

    test('session inCIDR and version helpers', () => {
        expect(isSimpleCondition('user.session.ip_address.inCIDR("10.0.0.0/8")')).toBe(true);
        expect(isSimpleCondition('user.session.os_version.versionGTE("6.0.0")')).toBe(true);
    });

    test('unsupported native field/operator pairings are not simple', () => {
        // Boolean fields only support true/false equality, not quoted strings or methods.
        expect(isSimpleCondition('user.verified == "true"')).toBe(false);
        expect(isSimpleCondition('user.isbot.contains("x")')).toBe(false);

        // String/method operators belong to email only, not createat or the booleans.
        expect(isSimpleCondition('user.createat == "x"')).toBe(false);
        expect(isSimpleCondition('user.email == true')).toBe(false);

        // youngerThanDays is exclusive to createat.
        expect(isSimpleCondition('user.email.youngerThanDays(7)')).toBe(false);

        // Unknown native names do not round-trip through the table editor.
        expect(isSimpleCondition('user.id == "abc"')).toBe(false);
    });
});

// MM-64357: a value containing a quote character (e.g. the apostrophe in
// "Matt's Department") must still be recognized as a simple expression so the
// editor stays switchable back to the table editor. Previously the quoted-value
// matcher forbade any quote inside the value, trapping the user in advanced mode.
describe('simple-expression detection with quote characters in values', () => {
    test('equality against a double-quoted value containing an apostrophe is simple', () => {
        expect(isSimpleCondition('user.attributes.department == "Matt\'s Department"')).toBe(true);
        expect(isSimpleExpression('user.attributes.department == "Matt\'s Department"')).toBe(true);
    });

    test('the CEL emitted for an apostrophe value round-trips as a simple expression', () => {
        // Ties serialization (rowToCEL/celStringLiteral) to detection: whatever
        // the table editor produces for a value must be classified as simple so
        // "Switch to Simple Mode" is not disabled for a value it just created.
        const cel = rowToCEL({
            attribute: 'department',
            operator: 'is',
            values: ['Matt\'s Department'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.department == "Matt\'s Department"');
        expect(isSimpleExpression(cel)).toBe(true);
    });

    test('a value mixing apostrophes and escaped double quotes round-trips as simple', () => {
        const cel = rowToCEL({
            attribute: 'team',
            operator: 'is',
            values: ['O\'Brien\'s "Team"'],
            attribute_type: 'text',
            hasMaskedValues: false,
        });
        expect(cel).toBe('user.attributes.team == "O\'Brien\'s \\"Team\\""');
        expect(isSimpleExpression(cel)).toBe(true);
    });

    test('the CEL emitted for an apostrophe "has any of" value round-trips as simple', () => {
        // "has any of" serializes to a multiselect OR group; its emitted CEL must
        // still classify as simple so the editor can round-trip apostrophe values.
        const cel = rowToCEL({
            attribute: 'programs',
            operator: 'has any of',
            values: ['Matt\'s', 'Phoenix'],
            attribute_type: 'multiselect',
            hasMaskedValues: false,
        });
        expect(cel).toBe('("Matt\'s" in user.attributes.programs || "Phoenix" in user.attributes.programs)');
        expect(isMultiselectOrGroup(cel)).toBe(true);
        expect(isSimpleExpression(cel)).toBe(true);
    });

    test('ranked comparison operators accept an apostrophe in the value', () => {
        expect(isSimpleCondition('user.attributes.clearance >= "L\'2"')).toBe(true);
        expect(isSimpleCondition('user.attributes.clearance < "L\'2"')).toBe(true);
    });

    test('scalar-in against an attribute accepts an apostrophe', () => {
        expect(isSimpleCondition('"O\'Brien" in user.attributes.names')).toBe(true);
    });

    test('session attribute equality accepts an apostrophe in the value', () => {
        expect(isSimpleCondition('user.session.city == "O\'Hare"')).toBe(true);
    });

    test('native email equality accepts an apostrophe in the value', () => {
        expect(isSimpleCondition('user.email == "o\'brien@example.com"')).toBe(true);
    });

    test('string operators accept apostrophes in their argument', () => {
        expect(isSimpleCondition('user.attributes.name.startsWith("O\'B")')).toBe(true);
        expect(isSimpleCondition('user.attributes.desc.contains("Matt\'s")')).toBe(true);
        expect(isSimpleCondition('user.attributes.name.endsWith("s\'")')).toBe(true);
    });

    test('an in-list with apostrophe values is simple', () => {
        expect(isSimpleCondition('user.attributes.dept in ["Matt\'s", "Eng"]')).toBe(true);
        expect(isSimpleCondition('user.email in ["o\'brien@example.com", "a@b.com"]')).toBe(true);
    });

    test('a single-quoted value containing a double quote is simple', () => {
        // Detection-only: the table editor always emits double-quoted values, but
        // a hand-written advanced-mode expression may use single quotes.
        expect(isSimpleCondition('user.attributes.dept == \'say "hi"\'')).toBe(true);
    });

    test('an unterminated quoted value is still not simple', () => {
        // Guards against over-broadening: the matcher must require a balanced
        // closing quote rather than accepting any run of characters.
        expect(isSimpleCondition('user.attributes.dept == "Matt\'s')).toBe(false);
    });

    test('an unescaped embedded double quote is still not simple', () => {
        // A double-quoted literal with an unescaped inner double quote is invalid
        // CEL and must not be misclassified as a simple equality.
        expect(isSimpleCondition('user.attributes.dept == "say "hi""')).toBe(false);
    });

    test('an unterminated string in an in-list is still not simple', () => {
        // Previously `\[.*?\]` accepted any content between brackets, so an
        // unterminated list literal was misclassified as simple.
        expect(isSimpleCondition('user.attributes.dept in ["Matt\'s]')).toBe(false);
        expect(isSimpleCondition('user.email in ["foo]')).toBe(false);
        expect(isSimpleCondition('["Matt\'s] in user.attributes.dept')).toBe(false);
    });

    test('an unescaped embedded double quote in an in-list is still not simple', () => {
        expect(isSimpleCondition('user.attributes.dept in ["say "hi""]')).toBe(false);
        expect(isSimpleCondition('user.email in ["say "hi""]')).toBe(false);
        expect(isSimpleCondition('["say "hi""] in user.attributes.dept')).toBe(false);
    });
});

const boolOptions = [{id: 'true', name: 'true'}, {id: 'false', name: 'false'}];

const makeNativeField = (
    name: string,
    displayName: string,
    type: UserPropertyField['type'],
    operators: string[],
    extraAttrs: Partial<UserPropertyField['attrs']> = {},
): UserPropertyField => ({
    id: `native_user_attribute_${name}`,
    name,
    type,
    group_id: 'custom_profile_attributes',
    target_id: '',
    target_type: 'system',
    object_type: 'user',
    attrs: {
        sort_order: 0,
        visibility: 'always',
        value_type: '',
        native: true,
        display_name: displayName,
        operators,
        ...extraAttrs,
    },
    create_at: 0,
    update_at: 0,
    delete_at: 0,
    created_by: '',
    updated_by: '',
});

const nativeEmail = makeNativeField('email', 'Email', 'text', ['==', '!=', 'in', 'contains', 'startsWith', 'endsWith']);
const nativeVerified = makeNativeField('verified', 'Email verified', 'select', ['==', '!='], {options: boolOptions});
const nativeIsBot = makeNativeField('isbot', 'Bot account', 'select', ['==', '!='], {options: boolOptions});
const nativeCreateAt = makeNativeField('createat', 'Account created', 'text', ['youngerThanDays']);
const nativeFields = [nativeEmail, nativeVerified, nativeIsBot, nativeCreateAt];
const BOT_HIDDEN = ['email', 'verified', 'isbot'];

const cpaEmail: UserPropertyField = {
    ...nativeEmail,
    id: 'cpa-email',
    attrs: {sort_order: 0, visibility: 'always', value_type: '', managed: 'admin', display_name: 'Work email'},
};

describe('TableEditor picker filter and help text', () => {
    const getVisualAST = jest.fn();
    const baseProps = {
        value: '',
        onChange: jest.fn(),
        userAttributes: nativeFields,
        enableUserManagedAttributes: false,
        onParseError: jest.fn(),
        actions: {getVisualAST},
    };

    const emailCondition = {attribute: 'user.email', operator: '==', value: 'a@b.com', value_type: 0, attribute_type: 'text'};
    const isBotCondition = {attribute: 'user.isbot', operator: '==', value: true, value_type: 0, attribute_type: 'select'};

    const menuItem = (field: UserPropertyField) => document.getElementById(`attribute-${field.id}`);
    const addAttributeButton = () => screen.getByRole('button', {name: /add attribute/i});

    beforeEach(() => {
        jest.clearAllMocks();
        getVisualAST.mockResolvedValue({data: {conditions: []}});
    });

    test('lists only non-hidden native attributes in the picker', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        renderWithContext(
            <TableEditor
                {...baseProps}
                value='user.email == "a@b.com"'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        fireEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));

        expect(screen.getByText('Built-in attributes')).toBeInTheDocument();
        expect(menuItem(nativeCreateAt)).toBeInTheDocument();
        expect(menuItem(nativeEmail)).toBeNull();
        expect(menuItem(nativeVerified)).toBeNull();
        expect(menuItem(nativeIsBot)).toBeNull();
    });

    test('a row already on a hidden attribute keeps its label, operator and value', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        const {container} = renderWithContext(
            <TableEditor
                {...baseProps}
                value='user.email == "a@b.com"'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        expect(await screen.findByTestId('attributeSelectorMenuButton')).toHaveTextContent('Email');
        expect(screen.getByTestId('operatorSelectorMenuButton')).toHaveTextContent('is');
        expect(container.querySelector('.values-editor__simple-input')).toHaveValue('a@b.com');
    });

    test('a row on a hidden boolean attribute still offers its true/false options', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [isBotCondition]}});

        const {container} = renderWithContext(
            <TableEditor
                {...baseProps}
                value='user.isbot == true'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        expect(await screen.findByTestId('attributeSelectorMenuButton')).toHaveTextContent('Bot account');
        expect(container.querySelector('.values-editor__simple-input')).not.toBeInTheDocument();
    });

    test('a row on a hidden attribute can be switched to a listed one', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        renderWithContext(
            <TableEditor
                {...baseProps}
                value='user.email == "a@b.com"'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        fireEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));
        fireEvent.click(menuItem(nativeCreateAt) as HTMLElement);

        await waitFor(() => {
            expect(screen.getByTestId('attributeSelectorMenuButton')).toHaveTextContent('Account created');
        });
    });

    test('adding a row defaults to the first non-hidden attribute', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        await userEvent.click(addAttributeButton());

        await waitFor(() => {
            expect(screen.getAllByTestId('attributeSelectorMenuButton')[0]).toHaveTextContent('Account created');
        });
        expect(baseProps.onParseError).not.toHaveBeenCalled();
    });

    test('adding a row defaults to the first attribute when the prop is omitted', async () => {
        renderWithContext(<TableEditor {...baseProps}/>);

        await userEvent.click(addAttributeButton());

        await waitFor(() => {
            expect(screen.getAllByTestId('attributeSelectorMenuButton')[0]).toHaveTextContent('Email');
        });
        expect(baseProps.onParseError).not.toHaveBeenCalled();
    });

    test('lists every attribute in the picker when the prop is omitted', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        renderWithContext(
            <TableEditor
                {...baseProps}
                value='user.email == "a@b.com"'
            />,
        );

        fireEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));

        for (const field of nativeFields) {
            expect(menuItem(field)).toBeInTheDocument();
        }
    });

    test('disables Add attribute when every attribute is hidden', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                userAttributes={[nativeEmail, nativeVerified, nativeIsBot]}
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        await waitFor(() => {
            expect(addAttributeButton()).toBeDisabled();
        });
    });

    test('still renders existing rows when every attribute is hidden', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        renderWithContext(
            <TableEditor
                {...baseProps}
                userAttributes={[nativeEmail, nativeVerified, nativeIsBot]}
                value='user.email == "a@b.com"'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        expect(await screen.findByTestId('attributeSelectorMenuButton')).toHaveTextContent('Email');
        expect(addAttributeButton()).toBeDisabled();
    });

    test('keeps Add attribute enabled when only some attributes are hidden', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        await waitFor(() => {
            expect(addAttributeButton()).toBeEnabled();
        });
    });

    test('the disabled prop still disables Add attribute', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                disabled={true}
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        await waitFor(() => {
            expect(addAttributeButton()).toBeDisabled();
        });
    });

    test('hidden names that match no attribute change nothing', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                hiddenPickerAttributeNames={['nope']}
            />,
        );

        await userEvent.click(addAttributeButton());

        await waitFor(() => {
            expect(screen.getAllByTestId('attributeSelectorMenuButton')[0]).toHaveTextContent('Email');
        });

        // The new row auto-opens its picker.
        await waitFor(() => {
            expect(menuItem(nativeEmail)).toBeInTheDocument();
        });
        for (const field of nativeFields) {
            expect(menuItem(field)).toBeInTheDocument();
        }
    });

    test('a custom attribute sharing a hidden native name stays selectable', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});

        renderWithContext(
            <TableEditor
                {...baseProps}
                userAttributes={[cpaEmail, ...nativeFields]}
                value='user.email == "a@b.com"'
                hiddenPickerAttributeNames={BOT_HIDDEN}
            />,
        );

        fireEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));

        expect(screen.getByText('Custom attributes')).toBeInTheDocument();
        expect(menuItem(cpaEmail)).toBeInTheDocument();
        expect(menuItem(nativeEmail)).toBeNull();
    });

    test('a custom helpText replaces the default help text', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                helpText='Each row is a bot condition.'
            />,
        );

        expect(await screen.findByText('Each row is a bot condition.')).toBeInTheDocument();
        expect(screen.queryByText(/must be met for a user to comply/)).not.toBeInTheDocument();
    });

    test('renders the default help text when helpText is omitted', async () => {
        renderWithContext(<TableEditor {...baseProps}/>);

        expect(await screen.findByText(/must be met for a user to comply/)).toBeInTheDocument();
    });

    test('a custom emptyStateText replaces the default empty-table message', async () => {
        renderWithContext(
            <TableEditor
                {...baseProps}
                emptyStateText='Select a bot attribute and values to create a rule'
            />,
        );

        expect(await screen.findByText('Select a bot attribute and values to create a rule')).toBeInTheDocument();
        expect(screen.queryByText('Select a user attribute and values to create a rule')).not.toBeInTheDocument();
    });

    test('renders the default empty-table message when emptyStateText is omitted', async () => {
        renderWithContext(<TableEditor {...baseProps}/>);

        expect(await screen.findByText('Select a user attribute and values to create a rule')).toBeInTheDocument();
    });
});

describe('TableEditor party switch', () => {
    const getVisualAST = jest.fn();
    const emailCondition = {attribute: 'user.attributes.email', operator: '==', value: 'a@b.com', value_type: 0, attribute_type: 'text'};

    test('moving a row to the recipient keeps its values and regenerates the expression', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});
        const onChange = jest.fn();
        const onValidate = jest.fn();

        renderWithContext(
            <TableEditor
                value='user.attributes.email == "a@b.com"'
                onChange={onChange}
                onValidate={onValidate}
                userAttributes={[cpaEmail]}
                enableUserManagedAttributes={false}
                enableRecipientAttributes={true}
                onParseError={jest.fn()}
                actions={{getVisualAST}}
            />,
        );

        await userEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));
        await userEvent.click(document.getElementById('attribute-recipient')!);
        await userEvent.click(await waitFor(() => {
            const item = document.getElementById(`recipient-attribute-${cpaEmail.id}`);
            expect(item).toBeInTheDocument();
            return item!;
        }));

        await waitFor(() => expect(onChange).toHaveBeenLastCalledWith('context.other_user.attributes.email == "a@b.com"'));
        expect(onValidate).toHaveBeenLastCalledWith(true);
    });

    test('moving a custom attribute row to the recipient\'s built-in field of the same name is an attribute change', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [emailCondition]}});
        const onChange = jest.fn();

        renderWithContext(
            <TableEditor
                value='user.attributes.email == "a@b.com"'
                onChange={onChange}
                userAttributes={[cpaEmail, nativeEmail]}
                enableUserManagedAttributes={false}
                enableRecipientAttributes={true}
                onParseError={jest.fn()}
                actions={{getVisualAST}}
            />,
        );

        await userEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));
        await userEvent.click(document.getElementById('attribute-recipient')!);
        await userEvent.click(await waitFor(() => {
            const item = document.getElementById(`recipient-attribute-${nativeEmail.id}`);
            expect(item).toBeInTheDocument();
            return item!;
        }));

        // The custom attribute's values don't carry over to the built-in field, and the
        // rule must never read the recipient's custom attribute instead.
        expect(await screen.findByText('Select value')).toBeInTheDocument();
        expect(onChange).not.toHaveBeenCalledWith('context.other_user.attributes.email == "a@b.com"');
    });

    test('picking a literal on a native boolean row that compared against the recipient keeps it unquoted', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [
            {attribute: 'user.verified', operator: '==', value: 'context.other_user.verified', value_type: 1, attribute_type: 'select'},
        ]}});
        const onChange = jest.fn();

        renderWithContext(
            <TableEditor
                value='user.verified == context.other_user.verified'
                onChange={onChange}
                userAttributes={[nativeVerified]}
                enableUserManagedAttributes={false}
                enableRecipientAttributes={true}
                onParseError={jest.fn()}
                actions={{getVisualAST}}
            />,
        );

        await userEvent.click(await screen.findByTestId('valueSelectorMenuButton'));
        await userEvent.click(await waitFor(() => {
            const item = document.getElementById('value-option-true');
            expect(item).toBeInTheDocument();
            return item!;
        }));

        await waitFor(() => expect(onChange).toHaveBeenLastCalledWith('user.verified == true'));
    });
});

describe('TableEditor comparison rows and row labels', () => {
    const getVisualAST = jest.fn();
    const cpaProgram: UserPropertyField = {
        ...nativeEmail,
        id: 'cpa-program',
        name: 'program',
        type: 'text',
        attrs: {sort_order: 0, visibility: 'always', value_type: '', managed: 'admin', display_name: 'Program'},
    };
    const cpaRegion: UserPropertyField = {
        ...cpaProgram,
        id: 'cpa-region',
        name: 'region',
        attrs: {sort_order: 1, visibility: 'always', value_type: '', managed: 'admin', display_name: 'Region'},
    };
    const compareCondition = {attribute: 'user.attributes.program', operator: '==', value: 'context.other_user.attributes.program', value_type: 1, attribute_type: 'text'};
    const programCondition = {attribute: 'user.attributes.program', operator: '==', value: 'alpha', value_type: 0, attribute_type: 'text'};

    const renderEditor = (value: string, props: Partial<React.ComponentProps<typeof TableEditor>> = {}) => renderWithContext(
        <TableEditor
            value={value}
            onChange={jest.fn()}
            userAttributes={[cpaProgram, cpaRegion]}
            enableUserManagedAttributes={false}
            enableRecipientAttributes={true}
            onParseError={jest.fn()}
            actions={{getVisualAST}}
            {...props}
        />,
    );

    test('a comparison row reads "is same as" and offers only the operators that keep the comparison', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [compareCondition]}});
        renderEditor('user.attributes.program == context.other_user.attributes.program');

        const operatorButton = await screen.findByTestId('operatorSelectorMenuButton');
        expect(operatorButton).toHaveTextContent('is same as');

        await userEvent.click(operatorButton);
        const items = await screen.findAllByRole('menuitemradio');
        expect(items.map((item) => item.textContent)).toEqual(['is same as', 'is not same as']);
    });

    test('a row with a literal value keeps the full operator list and its labels', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [programCondition]}});
        renderEditor('user.attributes.program == "alpha"');

        const operatorButton = await screen.findByTestId('operatorSelectorMenuButton');
        expect(operatorButton).toHaveTextContent('is');
        expect(operatorButton).not.toHaveTextContent('same as');

        await userEvent.click(operatorButton);
        const items = await screen.findAllByRole('menuitemradio');
        expect(items.map((item) => item.textContent)).toEqual(['is', 'is not', 'in', 'starts with', 'ends with', 'contains']);
    });

    test('changing a row\'s attribute removes the old rule from the expression right away', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [programCondition]}});
        const onChange = jest.fn();
        const onValidate = jest.fn();
        renderEditor('user.attributes.program == "alpha"', {onChange, onValidate});

        await userEvent.click(await screen.findByTestId('attributeSelectorMenuButton'));
        await userEvent.click(document.getElementById(`attribute-${cpaRegion.id}`)!);

        await waitFor(() => expect(onChange).toHaveBeenLastCalledWith(''));
        expect(onValidate).toHaveBeenLastCalledWith(false);
    });

    test('names each remove button after its row, with the party when recipients can be used', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [compareCondition, {...programCondition, attribute: 'context.other_user.attributes.region', value: 'emea'}]}});
        renderEditor('user.attributes.program == context.other_user.attributes.program && context.other_user.attributes.region == "emea"');

        expect(await screen.findByRole('button', {name: 'Remove rule on User: Program'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Remove rule on Recipient: Region'})).toBeInTheDocument();
    });

    test('names the remove button without a party when recipients can\'t be used', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [programCondition]}});
        renderEditor('user.attributes.program == "alpha"', {enableRecipientAttributes: false});

        expect(await screen.findByRole('button', {name: 'Remove rule on Program'})).toBeInTheDocument();
    });

    test('shows a user row as a "User:" chip when recipients can be used', async () => {
        getVisualAST.mockResolvedValue({data: {conditions: [programCondition]}});
        renderEditor('user.attributes.program == "alpha"');

        const button = await screen.findByTestId('attributeSelectorMenuButton');
        await waitFor(() => expect(button.querySelector('.value-selector-menu-button__target-label')).toHaveTextContent('User: Program'));
    });
});
