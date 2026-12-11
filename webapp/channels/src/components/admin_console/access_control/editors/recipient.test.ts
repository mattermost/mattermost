// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AccessControlVisualAST} from '@mattermost/types/access_control';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import {operatorSupportsPersonTarget, parsePersonPath, personPathFor, personTargetUnavailableReason} from './recipient';
import {OperatorLabel, isSimpleExpression} from './shared';
import {parseExpression, rowToCEL} from './table_editor/table_editor';
import type {TableRow} from './table_editor/value_selector_menu';

import {referencedOtherUserAttributeNames, referencedOtherUserNativeAttributeNames, referencedUserAttributeNames, referencesOtherUser} from '../cel_lexer';

function field(name: string, type: UserPropertyField['type'], extra: Partial<UserPropertyField['attrs']> = {}, id = `id_${name}`): UserPropertyField {
    return {
        id,
        name,
        type,
        group_id: 'custom_profile_attributes',
        target_id: '',
        target_type: '',
        object_type: 'user',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        attrs: {sort_order: 0, visibility: 'always', value_type: '', ...extra},
    } as UserPropertyField;
}

describe('person paths', () => {
    test.each([
        ['context.other_user.attributes.program', {party: 'recipient', name: 'program', isNative: false}],
        ['context.other_user.email', {party: 'recipient', name: 'email', isNative: true}],
        ['user.attributes.program', {party: 'user', name: 'program', isNative: false}],
        ['user.email', {party: 'user', name: 'email', isNative: true}],
        ['user.session.os_platform', undefined],
        ['resource.attributes.program', undefined],
        ['context.other_user.session.x', undefined],
    ])('parsePersonPath(%s)', (path, want) => {
        expect(parsePersonPath(path)).toEqual(want);
    });

    test('personPathFor builds both roots', () => {
        expect(personPathFor('program', false, 'recipient')).toBe('context.other_user.attributes.program');
        expect(personPathFor('email', true, 'recipient')).toBe('context.other_user.email');
        expect(personPathFor('program', false)).toBe('user.attributes.program');
    });
});

describe('personTargetUnavailableReason', () => {
    const text = field('department', 'text');
    const select = field('program', 'select');
    const multi = field('teams', 'multiselect');
    const otherMulti = field('groups', 'multiselect');
    const rank = field('clearance', 'rank');
    const otherRank = field('level', 'rank');
    const graph = field('programs', 'graph');
    const linkedGraph = {...field('units', 'graph'), linked_field_id: graph.id};
    const otherGraph = field('sites', 'graph');
    const email = field('email', 'text', {native: true});
    const verified = field('verified', 'select', {native: true});
    const createat = field('createat', 'text', {native: true});

    test.each([
        ['text is select', text, select, OperatorLabel.IS, undefined],
        ['select is not text', select, text, OperatorLabel.IS_NOT, undefined],
        ['scalar is one of a multiselect', select, multi, OperatorLabel.IN, undefined],
        ['multiselect has any of a multiselect', multi, otherMulti, OperatorLabel.HAS_ANY_OF, undefined],
        ['multiselect has all of a multiselect', multi, otherMulti, OperatorLabel.HAS_ALL_OF, undefined],
        ['rank against the same rank', rank, rank, OperatorLabel.IS_AT_LEAST, undefined],
        ['email is the same email', email, email, OperatorLabel.IS, undefined],
        ['select is a multiselect', select, multi, OperatorLabel.IS, 'type'],
        ['multiselect is one of a multiselect', multi, otherMulti, OperatorLabel.IN, 'type'],
        ['rank against another rank', rank, otherRank, OperatorLabel.IS_AT_LEAST, 'same_field'],
        ['rank against text', rank, text, OperatorLabel.IS, 'same_field'],
        ['graph has any of the same graph', graph, graph, OperatorLabel.HAS_ANY_OF, undefined],
        ['graph covers a graph sharing its options', graph, linkedGraph, OperatorLabel.COVERS_ANY, undefined],
        ['graph within a graph sharing its options', linkedGraph, graph, OperatorLabel.WITHIN_ALL, undefined],
        ['graph against a graph with other options', graph, otherGraph, OperatorLabel.COVERS_ALL, 'graph'],
        ['graph against a select', graph, select, OperatorLabel.HAS_ANY_OF, 'graph'],
        ['graph is one of a graph', graph, graph, OperatorLabel.IN, 'operator'],
        ['email against verified', email, verified, OperatorLabel.IS, 'native'],
        ['email against a custom text', email, text, OperatorLabel.IS, 'native'],
        ['created has no target', createat, createat, OperatorLabel.IS, 'native'],
        ['email starts with the same email', email, email, OperatorLabel.STARTS_WITH, 'operator'],
        ['text starts with text', text, text, OperatorLabel.STARTS_WITH, 'operator'],
    ])('%s', (_name, left, target, operator, want) => {
        expect(personTargetUnavailableReason(left, target, operator)).toBe(want);
    });
});

test.each([
    [OperatorLabel.COVERS_ALL, true],
    [OperatorLabel.WITHIN_ANY, true],
    [OperatorLabel.HAS_ANY_OF, true],
    [OperatorLabel.STARTS_WITH, false],
])('operatorSupportsPersonTarget(%s)', (op, want) => {
    expect(operatorSupportsPersonTarget(op)).toBe(want);
});

describe('recipient rows in the table editor', () => {
    const base: TableRow = {attribute: 'program', attribute_object_type: 'user', operator: OperatorLabel.IS, values: [], attribute_type: 'select', hasMaskedValues: false};

    test.each<[string, TableRow, string]>([
        ['a recipient attribute against a literal', {...base, party: 'recipient', values: ['Alpha']}, 'context.other_user.attributes.program == "Alpha"'],
        ['a recipient built-in against a literal', {...base, attribute: 'email', isNative: true, party: 'recipient', operator: OperatorLabel.ENDS_WITH, values: ['@example.com']}, 'context.other_user.email.endsWith("@example.com")'],
        ['a user attribute is the recipient\'s', {...base, targetAttribute: 'program', targetParty: 'recipient'}, 'user.attributes.program == context.other_user.attributes.program'],
        ['a user attribute is not the recipient\'s', {...base, operator: OperatorLabel.IS_NOT, targetAttribute: 'program', targetParty: 'recipient'}, 'user.attributes.program != context.other_user.attributes.program'],
        ['a rank at least the recipient\'s', {...base, attribute: 'clearance', attribute_type: 'rank', operator: OperatorLabel.IS_AT_LEAST, targetAttribute: 'clearance', targetParty: 'recipient'}, 'user.attributes.clearance >= context.other_user.attributes.clearance'],
        ['a scalar is one of the recipient\'s multiselect', {...base, operator: OperatorLabel.IN, targetAttribute: 'teams', targetParty: 'recipient'}, 'user.attributes.program in context.other_user.attributes.teams'],
        ['a multiselect has any of the recipient\'s', {...base, attribute: 'teams', attribute_type: 'multiselect', operator: OperatorLabel.HAS_ANY_OF, targetAttribute: 'teams', targetParty: 'recipient'}, 'user.attributes.teams.hasAnyOf(context.other_user.attributes.teams)'],
        ['the same built-in', {...base, attribute: 'email', isNative: true, targetAttribute: 'email', targetParty: 'recipient', targetIsNative: true}, 'user.email == context.other_user.email'],
        ['a recipient attribute against the user\'s', {...base, party: 'recipient', operator: OperatorLabel.IN, targetAttribute: 'teams', targetParty: 'user'}, 'context.other_user.attributes.program in user.attributes.teams'],
        ['a graph covers the recipient\'s', {...base, attribute: 'org', attribute_type: 'graph', operator: OperatorLabel.COVERS_ANY, targetAttribute: 'org', targetParty: 'recipient'}, 'user.attributes.org.coversAny(context.other_user.attributes.org)'],
        ['a recipient graph within the user\'s', {...base, attribute: 'org', attribute_type: 'graph', party: 'recipient', operator: OperatorLabel.WITHIN_ALL, targetAttribute: 'org', targetParty: 'user'}, 'context.other_user.attributes.org.withinAll(user.attributes.org)'],
        ['a channel target is unchanged', {...base, targetAttribute: 'program'}, 'user.attributes.program == resource.attributes.program'],
        ['a graph channel target is unchanged', {...base, attribute: 'org', attribute_type: 'graph', operator: OperatorLabel.COVERS_ALL, targetAttribute: 'org'}, 'user.attributes.org.coversAll(resource.attributes.org)'],
    ])('rowToCEL: %s', (_name, row, want) => {
        expect(rowToCEL(row)).toBe(want);
    });

    test('parseExpression reads both sides and round-trips', () => {
        const ast: AccessControlVisualAST = {
            conditions: [
                {attribute: 'context.other_user.attributes.program', operator: '==', value: 'Alpha', value_type: 0, attribute_type: ''},
                {attribute: 'user.attributes.program', operator: '!=', value: 'context.other_user.attributes.program', value_type: 1, attribute_type: ''},
                {attribute: 'user.email', operator: '==', value: 'context.other_user.email', value_type: 1, attribute_type: ''},
                {attribute: 'context.other_user.attributes.program', operator: 'in', value: 'user.attributes.teams', value_type: 1, attribute_type: ''},
                {attribute: 'user.attributes.teams', operator: 'hasAllOf', value: 'context.other_user.attributes.teams', value_type: 1, attribute_type: 'multiselect'},
                {attribute: 'context.other_user.attributes.org', operator: 'coversAll', value: 'user.attributes.org', value_type: 1, attribute_type: 'graph'},
            ],
        };
        const rows = parseExpression(ast);
        expect(rows[0]).toMatchObject({attribute: 'program', party: 'recipient', values: ['Alpha']});
        expect(rows[1]).toMatchObject({attribute: 'program', operator: OperatorLabel.IS_NOT, targetAttribute: 'program', targetParty: 'recipient'});
        expect(rows[1].party).toBeUndefined();
        expect(rows[2]).toMatchObject({attribute: 'email', isNative: true, targetAttribute: 'email', targetParty: 'recipient', targetIsNative: true});
        expect(rows[3]).toMatchObject({party: 'recipient', operator: OperatorLabel.IN, targetAttribute: 'teams', targetParty: 'user'});
        expect(rows.map(rowToCEL)).toEqual([
            'context.other_user.attributes.program == "Alpha"',
            'user.attributes.program != context.other_user.attributes.program',
            'user.email == context.other_user.email',
            'context.other_user.attributes.program in user.attributes.teams',
            'user.attributes.teams.hasAllOf(context.other_user.attributes.teams)',
            'context.other_user.attributes.org.coversAll(user.attributes.org)',
        ]);
    });
});

describe('recipient expressions', () => {
    test.each([
        'context.other_user.attributes.program == "Alpha"',
        'user.attributes.program == context.other_user.attributes.program',
        'user.attributes.clearance >= context.other_user.attributes.clearance',
        'user.attributes.team in context.other_user.attributes.teams',
        'context.other_user.attributes.team in user.attributes.teams',
        'user.attributes.teams.hasAnyOf(context.other_user.attributes.teams)',
        'user.email == context.other_user.email',
        'context.other_user.isbot == false',
        '"a" in context.other_user.attributes.teams && user.attributes.program == "x"',
        'user.attributes.org.coversAny(context.other_user.attributes.org)',
    ])('%s is simple', (expr) => {
        expect(isSimpleExpression(expr)).toBe(true);
    });

    test('the lexer tells the recipient apart from the user', () => {
        const expr = 'user.attributes.program == context.other_user.attributes.team && context.other_user.email.endsWith("@x.com") && "context.other_user" == user.attributes.y';
        expect(referencesOtherUser(expr)).toBe(true);
        expect(referencedOtherUserAttributeNames(expr)).toEqual(['team']);
        expect(referencedOtherUserNativeAttributeNames(expr)).toEqual(['email']);
        expect(referencedUserAttributeNames(expr).sort()).toEqual(['program', 'y']);
        expect(referencesOtherUser('user.attributes.x == "context.other_user"')).toBe(false);
    });
});
