// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {ClientError} from '@mattermost/client';
import type {PropertyField, PropertyFieldOption, PropertyValue} from '@mattermost/types/properties';

import {Client4} from 'mattermost-redux/client';
import {ACCESS_CONTROL_PROPERTY_GROUP, DISPLAY_BANNER_BOTTOM, DISPLAY_BANNER_TOP} from 'mattermost-redux/constants/properties';

import ModalController from 'components/modal_controller';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import ClassificationMarkings from './classification_markings';
import * as Utils from './utils';
import {
    detectPreset,
    optionsToLevels,
    levelsToOptions,
    processClassificationField,
    fetchClassificationField,
    fetchChannelClassificationField,
    fetchLinkedClassificationField,
    fetchUserLinkedFields,
    fetchPostLinkedFields,
    saveDeletePostLinkedField,
    CLASSIFICATIONS_CHANNEL_FIELD_NAME,
    CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
    CLASSIFICATIONS_FIELD_TARGET_ID,
    CLASSIFICATIONS_FIELD_TARGET_TYPE,
    CLASSIFICATIONS_POST_OBJECT_TYPE,
    CLASSIFICATIONS_SYSTEM_FIELD_NAME,
    CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
    CLASSIFICATIONS_SYSTEM_VALUE_TARGET_ID,
    CLASSIFICATIONS_TEMPLATE_FIELD_NAME,
    CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
    CLASSIFICATIONS_USER_OBJECT_TYPE,
    CLEARANCE_FIELD_NAME,
} from './utils';
import type {ClassificationLevel} from './utils/presets';
import {PRESET_CUSTOM, presets} from './utils/presets';

const MOCK_USER_ID = 'current_user_id_12345678';
const BASE_STATE = {entities: {users: {currentUserId: MOCK_USER_ID}}};

jest.mock('mattermost-redux/client');

const mockHistoryPush = jest.fn();
jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: mockHistoryPush}),
}));

function makePropertyField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'field1',
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        name: CLASSIFICATIONS_TEMPLATE_FIELD_NAME,
        type: 'rank',
        attrs: {options: []},
        target_id: '',
        target_type: CLASSIFICATIONS_FIELD_TARGET_TYPE,
        object_type: CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
        create_at: 1000,
        update_at: 1000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
        ...overrides,
    };
}

function makeLinkedField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'linked_field1',
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        name: CLASSIFICATIONS_SYSTEM_FIELD_NAME,
        type: 'rank',
        attrs: {actions: []},
        target_id: CLASSIFICATIONS_FIELD_TARGET_ID,
        target_type: CLASSIFICATIONS_FIELD_TARGET_TYPE,
        object_type: CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
        linked_field_id: 'field1',
        create_at: 2000,
        update_at: 2000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
        ...overrides,
    };
}

function makeChannelLinkedField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'channel_field1',
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        name: CLASSIFICATIONS_CHANNEL_FIELD_NAME,
        type: 'rank',
        attrs: {},
        target_id: '',
        target_type: CLASSIFICATIONS_FIELD_TARGET_TYPE,
        object_type: CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
        linked_field_id: 'field1',
        create_at: 4000,
        update_at: 4000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
        ...overrides,
    };
}

// An unrelated attribute in Attribute Management that happens to be called
// `clearance`. A template, not a user field, so the server's own uniqueness check
// never sees it as a collision with the user field this page creates — only an
// admin does.
function makeForeignClearanceTemplate(overrides: Partial<PropertyField> = {}): PropertyField {
    return makePropertyField({
        id: 'foreign_clearance_template',
        name: 'Clearance',
        type: 'select',
        attrs: {options: [{id: 'opt1', name: 'Yes'}]},
        create_at: 6000,
        update_at: 6000,
        ...overrides,
    });
}

// A "Clearance" user field linked to the classification template ('field1').
function makeUserLinkedField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'clearance_field1',
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        name: CLEARANCE_FIELD_NAME,
        type: 'rank',
        attrs: {},
        target_id: '',
        target_type: CLASSIFICATIONS_FIELD_TARGET_TYPE,
        object_type: CLASSIFICATIONS_USER_OBJECT_TYPE,
        linked_field_id: 'field1',
        create_at: 5000,
        update_at: 5000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
        ...overrides,
    };
}

// State with ABAC enabled, which reveals the clearance attribute checkbox.
const ABAC_STATE = {
    entities: {
        users: {currentUserId: MOCK_USER_ID},
        admin: {config: {AccessControlSettings: {EnableAttributeBasedAccessControl: true}}},
    },
};

function makeSystemValue(fieldId: string, optionId: string): PropertyValue<string> {
    return {
        id: 'value1',
        target_id: CLASSIFICATIONS_SYSTEM_VALUE_TARGET_ID,
        target_type: CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        field_id: fieldId,
        value: optionId,
        create_at: 3000,
        update_at: 3000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
    };
}

// The page reads one paged list per object type, so keying the mock on the object
// type keeps a test independent of how many lookups the load and save paths make
// and in what order — a `mockResolvedValueOnce` chain silently feeds the wrong
// page to the wrong lookup as soon as either changes.
// Serves one page per object type and an empty page for every cursored follow-up,
// which is how the paged lookups know to stop. Each lookup starts from no cursor,
// so the same object type can be read more than once in a test.
function mockFieldsByObjectType(byType: Partial<Record<string, PropertyField[]>>) {
    return jest.spyOn(Client4, 'getPropertyFields').mockImplementation(
        async (_group, objectType, query) => (query?.cursorId ? [] : (byType[objectType] ?? [])),
    );
}

// Same fixture as mockFieldsByObjectType, except that the *second* page of the
// template object type rejects.
//
// Two different lookups read that object type — the classification lookup
// (findLiveFieldByName) and the clearance name-conflict listing
// (listLiveFields) — so the object type alone cannot tell them apart. How they
// page can. findLiveFieldByName returns the moment a page contains a field
// called `classification` and never asks for another; listLiveFields has no
// name to stop at, so it always requests one more page to learn it has reached
// the end. Serving a first page that already holds the classification template
// therefore satisfies the lookup outright, and rejecting only the cursored
// follow-up breaks the listing and nothing else.
function mockFieldsByObjectTypeWithFailingTemplateListing(byType: Partial<Record<string, PropertyField[]>>, error: unknown) {
    return jest.spyOn(Client4, 'getPropertyFields').mockImplementation(
        async (_group, objectType, query) => {
            if (objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE && query?.cursorId) {
                throw error;
            }
            return query?.cursorId ? [] : (byType[objectType] ?? []);
        },
    );
}

// Cursored reads of the template object type, which only the clearance
// name-conflict listing issues: the classification lookup stops at the first
// page that holds `classification`, and an empty first page ends it too.
function templateListingCalls() {
    return (Client4.getPropertyFields as jest.Mock).mock.calls.filter(
        ([, objectType, query]) => objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE && query?.cursorId,
    );
}

// The listing runs in its own effect, so the clearance section can be on screen
// before it has landed — waiting on the section alone would make a "no warning"
// assertion a statement about the state the page starts in. The cursored
// follow-up above is what says the listing has read to the end.
//
// Needs a fixture whose first template page is non-empty: an empty one ends the
// paging outright, and there is then no second call to wait for.
async function waitForClearanceNameListing() {
    await waitFor(() => {
        expect(templateListingCalls().length).toBeGreaterThan(0);
    });
    await act(async () => {});
}

// The suite runs with clearMocks, which empties call history but leaves queued
// mockResolvedValueOnce values and installed implementations in place, so an
// unconsumed one leaks into the next test. restoreAllMocks drops the spies this
// file puts on real modules (Utils); the resets cover the automocked Client4
// methods, which restoring does not return to anything useful.
// Saving with classification turned off asks before deleting anything.
async function confirmDisable(user: ReturnType<typeof userEvent.setup>) {
    const confirm = await screen.findByRole('button', {name: 'Turn off and delete values'});
    await act(async () => {
        await user.click(confirm);
    });
}

function resetPropertyFieldMocks() {
    jest.restoreAllMocks();
    (Client4.getPropertyFields as jest.Mock).mockReset();
    (Client4.getSystemPropertyValues as jest.Mock).mockReset();
    (Client4.createPropertyField as jest.Mock).mockReset();
    (Client4.patchPropertyField as jest.Mock).mockReset();
    (Client4.deletePropertyField as jest.Mock).mockReset();
}

describe('detectPreset', () => {
    test('should match each built-in preset', () => {
        for (const preset of presets) {
            expect(detectPreset(preset.levels)).toBe(preset.id);
        }
    });

    test('should return custom when levels length differs', () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const truncated = usPreset.levels.slice(0, 2);
        expect(detectPreset(truncated)).toBe(PRESET_CUSTOM);
    });

    test('should return custom when a name differs', () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const modified = usPreset.levels.map((l) => ({...l}));
        modified[0].name = 'MODIFIED';
        expect(detectPreset(modified)).toBe(PRESET_CUSTOM);
    });

    test('should return custom when a rank differs', () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const modified = usPreset.levels.map((l) => ({...l}));
        modified[0].rank = 999;
        expect(detectPreset(modified)).toBe(PRESET_CUSTOM);
    });

    test('should match colors case-insensitively', () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const lowered = usPreset.levels.map((l) => ({...l, color: l.color.toLowerCase()}));
        expect(detectPreset(lowered)).toBe('us');
    });

    test('should return custom for empty levels', () => {
        expect(detectPreset([])).toBe(PRESET_CUSTOM);
    });
});

describe('optionsToLevels', () => {
    test('should convert options to levels with explicit rank and color', () => {
        const options: PropertyFieldOption[] = [
            {id: 'a', name: 'Alpha', color: '#FF0000', rank: 2},
            {id: 'b', name: 'Beta', color: '#00FF00', rank: 1},
        ];

        const levels = optionsToLevels(options);

        expect(levels).toHaveLength(2);
        expect(levels[0]).toEqual({id: 'b', name: 'Beta', color: '#00FF00', rank: 1});
        expect(levels[1]).toEqual({id: 'a', name: 'Alpha', color: '#FF0000', rank: 2});
    });

    test('should default color to #000000 when missing', () => {
        const options: PropertyFieldOption[] = [
            {id: 'a', name: 'NoColor'},
        ];

        const levels = optionsToLevels(options);
        expect(levels[0].color).toBe('#000000');
    });

    test('should default rank to index+1 when missing', () => {
        const options: PropertyFieldOption[] = [
            {id: 'a', name: 'First'},
            {id: 'b', name: 'Second'},
            {id: 'c', name: 'Third'},
        ];

        const levels = optionsToLevels(options);
        expect(levels[0].rank).toBe(1);
        expect(levels[1].rank).toBe(2);
        expect(levels[2].rank).toBe(3);
    });

    test('should handle empty options', () => {
        expect(optionsToLevels([])).toEqual([]);
    });
});

describe('levelsToOptions', () => {
    test('should convert levels to options preserving name, color, rank', () => {
        const levels: ClassificationLevel[] = [
            {id: 'real_id', name: 'SECRET', color: '#C8102E', rank: 1},
        ];

        const options = levelsToOptions(levels);
        expect(options).toEqual([{id: 'real_id', name: 'SECRET', color: '#C8102E', rank: 1}]);
    });

    test('should strip pending_ IDs to empty string', () => {
        const levels: ClassificationLevel[] = [
            {id: 'pending_12345', name: 'NEW', color: '#000000', rank: 1},
            {id: 'existing_id', name: 'OLD', color: '#111111', rank: 2},
        ];

        const options = levelsToOptions(levels);
        expect(options[0].id).toBe('');
        expect(options[1].id).toBe('existing_id');
    });

    test('should handle empty levels', () => {
        expect(levelsToOptions([])).toEqual([]);
    });
});

describe('processClassificationField', () => {
    test('should extract levels and detect preset from a field', () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const field = makePropertyField({
            attrs: {
                options: usPreset.levels.map((l) => ({
                    id: l.id,
                    name: l.name,
                    color: l.color,
                    rank: l.rank,
                })),
            },
        });

        const result = processClassificationField(field);
        expect(result.presetId).toBe('us');
        expect(result.levels).toHaveLength(usPreset.levels.length);
        expect(result.levels[0].name).toBe('UNCLASSIFIED');
    });

    test('should return custom preset for non-matching options', () => {
        const field = makePropertyField({
            attrs: {
                options: [
                    {id: 'x', name: 'CUSTOM_LEVEL', color: '#123456', rank: 1},
                ],
            },
        });

        const result = processClassificationField(field);
        expect(result.presetId).toBe(PRESET_CUSTOM);
        expect(result.levels).toHaveLength(1);
    });

    test('should handle field with no attrs', () => {
        const field = makePropertyField({attrs: undefined});
        const result = processClassificationField(field);
        expect(result.presetId).toBe(PRESET_CUSTOM);
        expect(result.levels).toEqual([]);
    });
});

describe('fetchClassificationField', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should return the matching field from first page', async () => {
        const expected = makePropertyField({delete_at: 0});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([
            makePropertyField({id: 'other', name: 'other_field', delete_at: 0}),
            expected,
        ]);

        const result = await fetchClassificationField();
        expect(result).toEqual({field: expected});
        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(1);
    });

    test('should skip soft-deleted fields', async () => {
        const active = makePropertyField({id: 'active', delete_at: 0});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([
            makePropertyField({id: 'deleted', delete_at: 1234}),
            active,
        ]);

        const result = await fetchClassificationField();
        expect(result).toEqual({field: active});
    });

    test('should report a non-rank template named classification as a conflict rather than adopting it', async () => {
        const foreign = makePropertyField({id: 'foreign', type: 'text'});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([foreign]);

        const result = await fetchClassificationField();
        expect(result).toEqual({conflict: foreign});
    });

    test('should paginate when field not found on first page', async () => {
        const page1 = [
            makePropertyField({id: 'p1', name: 'other1', delete_at: 0, create_at: 100}),
            makePropertyField({id: 'p2', name: 'other2', delete_at: 0, create_at: 200}),
        ];
        const expected = makePropertyField({id: 'found', delete_at: 0});
        const page2 = [expected];

        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce(page1).
            mockResolvedValueOnce(page2);

        const result = await fetchClassificationField();
        expect(result).toEqual({field: expected});
        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(2);

        const secondCallArgs = (Client4.getPropertyFields as jest.Mock).mock.calls[1];
        expect(secondCallArgs[2]).toMatchObject({cursorId: 'p2', cursorCreateAt: 200});
    });

    test('should report neither field nor conflict when no pages contain the name', async () => {
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([]);

        const result = await fetchClassificationField();
        expect(result).toEqual({});
    });

    test('should stop after 500 items to avoid infinite loop', async () => {
        const makePage = (startId: number) =>
            Array.from({length: 100}, (_, i) =>
                makePropertyField({id: `id_${startId + i}`, name: `other_${startId + i}`, delete_at: 0, create_at: startId + i}),
            );

        const spy = jest.spyOn(Client4, 'getPropertyFields');
        for (let i = 0; i < 6; i++) {
            spy.mockResolvedValueOnce(makePage(i * 100));
        }

        const result = await fetchClassificationField();
        expect(result).toEqual({});

        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(5);
    });
});

describe('fetchLinkedClassificationField', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should return the system field linked to the given template', async () => {
        const expected = makeLinkedField({linked_field_id: 'field1'});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([expected]);

        const result = await fetchLinkedClassificationField('field1');
        expect(result).toEqual({field: expected});
        expect(Client4.getPropertyFields).toHaveBeenCalledWith(
            ACCESS_CONTROL_PROPERTY_GROUP,
            CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
            expect.objectContaining({targetType: CLASSIFICATIONS_FIELD_TARGET_TYPE, targetId: CLASSIFICATIONS_FIELD_TARGET_ID}),
        );
    });

    test('should report a system field linked to a different template as a conflict', async () => {
        const foreign = makeLinkedField({id: 'foreign', linked_field_id: 'some_other_template'});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([foreign]);

        const result = await fetchLinkedClassificationField('field1');
        expect(result).toEqual({conflict: foreign});
    });

    test('should report an unlinked system field as a conflict', async () => {
        const orphan = makeLinkedField({id: 'orphan', linked_field_id: ''});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([orphan]);

        const result = await fetchLinkedClassificationField('field1');
        expect(result).toEqual({conflict: orphan});
    });

    test.each([
        ['unlinked', ''],
        ['linked to a foreign template', 'some_other_template'],
    ])('should report a system field %s as a conflict when no template exists', async (_label, linkedFieldId) => {
        // This is the state the save path starts from before the template is
        // created: nothing can legitimately be linked yet, so no system field
        // here is ours, whatever it points at.
        const orphan = makeLinkedField({id: 'orphan', linked_field_id: linkedFieldId});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([orphan]);

        const result = await fetchLinkedClassificationField('');
        expect(result).toEqual({conflict: orphan});
    });

    test('should paginate until the name is found', async () => {
        const expected = makeLinkedField({id: 'found'});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([makeLinkedField({id: 'p1', name: 'other', create_at: 100})]).
            mockResolvedValueOnce([expected]);

        expect(await fetchLinkedClassificationField('field1')).toEqual({field: expected});

        const secondCallArgs = (Client4.getPropertyFields as jest.Mock).mock.calls[1];
        expect(secondCallArgs[2]).toMatchObject({cursorId: 'p1', cursorCreateAt: 100});
    });
});

describe('fetchChannelClassificationField', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should return the matching channel-linked field from first page', async () => {
        const expected = makeChannelLinkedField();
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([
            makeChannelLinkedField({id: 'other', name: 'other_field'}),
            expected,
        ]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({field: expected});
        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(1);
        expect(Client4.getPropertyFields).toHaveBeenCalledWith(
            ACCESS_CONTROL_PROPERTY_GROUP,
            CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
            expect.objectContaining({
                targetType: CLASSIFICATIONS_FIELD_TARGET_TYPE,
                targetId: '',
            }),
        );
    });

    test('should report an unlinked channel field as a conflict', async () => {
        const orphan = makeChannelLinkedField({id: 'orphan', linked_field_id: ''});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([orphan]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({conflict: orphan});
    });

    test('should report a channel field linked to a different template as a conflict', async () => {
        const foreign = makeChannelLinkedField({id: 'foreign', linked_field_id: 'some_other_template'});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([foreign]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({conflict: foreign});
    });

    test.each([
        ['unlinked', ''],
        ['linked to a foreign template', 'some_other_template'],
    ])('should report a channel field %s as a conflict when no template exists', async (_label, linkedFieldId) => {
        const orphan = makeChannelLinkedField({id: 'orphan', linked_field_id: linkedFieldId});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([orphan]);

        const result = await fetchChannelClassificationField('');
        expect(result).toEqual({conflict: orphan});
    });

    test('should skip soft-deleted channel-linked fields', async () => {
        const deleted = makeChannelLinkedField({id: 'deleted', delete_at: 999});
        const active = makeChannelLinkedField({id: 'active'});
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([deleted, active]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({field: active});
    });

    test('should paginate using cursor when field not found on first page', async () => {
        const page1 = [
            makeChannelLinkedField({id: 'p1', name: 'other1', create_at: 100}),
            makeChannelLinkedField({id: 'p2', name: 'other2', create_at: 200}),
        ];
        const expected = makeChannelLinkedField({id: 'found'});
        const page2 = [expected];

        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce(page1).
            mockResolvedValueOnce(page2);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({field: expected});
        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(2);

        const secondCallArgs = (Client4.getPropertyFields as jest.Mock).mock.calls[1];
        expect(secondCallArgs[2]).toMatchObject({cursorId: 'p2', cursorCreateAt: 200});
    });

    test('should report neither field nor conflict when field list is empty', async () => {
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({});
    });

    test('should report neither field nor conflict when no page holds the name', async () => {
        jest.spyOn(Client4, 'getPropertyFields').mockResolvedValueOnce([
            makeChannelLinkedField({id: 'irrelevant', name: 'other'}),
        ]).mockResolvedValueOnce([]);

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({});
    });

    test('should stop after 500 items to avoid infinite loop', async () => {
        const makePage = (startId: number) =>
            Array.from({length: 100}, (_, i) =>
                makeChannelLinkedField({id: `id_${startId + i}`, name: `other_${startId + i}`, create_at: startId + i}),
            );

        const spy = jest.spyOn(Client4, 'getPropertyFields');
        for (let i = 0; i < 6; i++) {
            spy.mockResolvedValueOnce(makePage(i * 100));
        }

        const result = await fetchChannelClassificationField('field1');
        expect(result).toEqual({});
        expect(Client4.getPropertyFields).toHaveBeenCalledTimes(5);
    });
});

describe('fetchUserLinkedFields', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should collect every live user field linked to the template regardless of name', async () => {
        const clearance = makeUserLinkedField();
        const renamed = makeUserLinkedField({id: 'renamed', name: 'security_level'});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([clearance, renamed]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('field1');
        expect(result).toEqual({fields: [clearance, renamed]});
    });

    test('should report a clearance-named user field linked elsewhere as a conflict', async () => {
        const foreign = makeUserLinkedField({id: 'foreign', linked_field_id: 'some_other_template'});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([foreign]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('field1');
        expect(result).toEqual({fields: [], conflict: foreign});
    });

    test('should ignore unlinked user fields that do not hold the clearance name', async () => {
        const unrelated = makeUserLinkedField({id: 'unrelated', name: 'department', linked_field_id: ''});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([unrelated]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('field1');
        expect(result).toEqual({fields: []});
    });

    test('should ignore soft-deleted user fields on both sides', async () => {
        const deletedLink = makeUserLinkedField({id: 'deleted_link', delete_at: 999});
        const deletedConflict = makeUserLinkedField({id: 'deleted_conflict', linked_field_id: 'other', delete_at: 999});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([deletedLink, deletedConflict]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('field1');
        expect(result).toEqual({fields: []});
    });

    test.each([
        ['unlinked', ''],
        ['linked to a foreign template', 'some_other_template'],
    ])('should report a clearance-named user field %s as a conflict when no template exists', async (_label, linkedFieldId) => {
        const orphan = makeUserLinkedField({id: 'orphan', linked_field_id: linkedFieldId});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([orphan]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('');
        expect(result).toEqual({fields: [], conflict: orphan});
    });

    test('should collect matches and the conflict across pages', async () => {
        const linked = makeUserLinkedField({id: 'linked', name: 'security_level', create_at: 100});
        const foreign = makeUserLinkedField({id: 'foreign', linked_field_id: 'some_other_template'});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([linked]).
            mockResolvedValueOnce([foreign]).
            mockResolvedValueOnce([]);

        const result = await fetchUserLinkedFields('field1');
        expect(result).toEqual({fields: [linked], conflict: foreign});

        const secondCallArgs = (Client4.getPropertyFields as jest.Mock).mock.calls[1];
        expect(secondCallArgs[2]).toMatchObject({cursorId: 'linked', cursorCreateAt: 100});
    });
});

describe('ClassificationMarkings component', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should show loading screen initially', () => {
        jest.spyOn(Client4, 'getPropertyFields').mockReturnValue(new Promise(() => {}));

        const {container} = renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        expect(screen.getByText('Classification Markings')).toBeInTheDocument();
        expect(container.querySelector('.loading-screen')).toBeInTheDocument();
    });

    test('should show error when load fails', async () => {
        const error = new Error('Network error');
        (error as unknown as Record<string, number>).status_code = 500;
        jest.spyOn(Client4, 'getPropertyFields').mockRejectedValue(error);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText(/Failed to load classification markings/);
        expect(screen.getByText(/Network error/)).toBeInTheDocument();
    });

    test('should show informational notice when loaded', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');

        expect(screen.getByRole('heading', {name: 'Classification markings are informational only'})).toBeInTheDocument();
        expect(
            screen.getByText('Markings are not tied to access control decisions at this time and are for display purposes only.'),
        ).toBeInTheDocument();
    });

    test('should hide the informational notice while the clearance attribute is enabled', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        const linked = makeLinkedField({attrs: {actions: []}});
        const channel = makeChannelLinkedField();
        const clearance = makeUserLinkedField();

        // Clearance exists, so the levels are enforced and the notice is untrue.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [channel],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [clearance],
        });

        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        const checkbox = await screen.findByRole('checkbox', {name: 'Enable clearance attribute'});

        expect(checkbox).toHaveAttribute('data-testid', 'clearanceAttributeCheckbox');
        expect(checkbox).toBeChecked();
        expect(
            screen.queryByRole('heading', {name: 'Classification markings are informational only'}),
        ).not.toBeInTheDocument();

        // ...and it comes back the moment enforcement is turned off again.
        await userEvent.setup().click(checkbox);
        expect(
            await screen.findByRole('heading', {name: 'Classification markings are informational only'}),
        ).toBeInTheDocument();
        await act(async () => {});
    });

    test('should navigate to the membership policies page from the clearance help text', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        await screen.findByTestId('clearanceAttributeCheckbox');

        await userEvent.setup().click(screen.getByText('membership policy'));
        expect(mockHistoryPush).toHaveBeenCalledWith('/admin_console/system_attributes/membership_policies');
    });

    test('should quote the clearance attribute in the help text under the name it is actually created with', async () => {
        // The display name is pinned as a literal where the create call is
        // asserted, and this copy quotes the same name: the two are one pair, so
        // renaming the attribute without this reads as two different attributes.
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        await screen.findByTestId('clearanceAttributeCheckbox');
        await waitForClearanceNameListing();

        expect(screen.getByTestId('clearanceAttributehelp-text')).toHaveTextContent(
            'Creates a ranked "Classification clearance" user attribute linked to these classification levels. ' +
            'Channel membership can then be managed with a corresponding membership policy.',
        );
    });

    test('should render disabled state when no existing field', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');

        const falseRadio = screen.getByRole('radio', {name: /False/i}) as HTMLInputElement;
        expect(falseRadio.checked).toBe(true);

        expect(screen.queryByText('Classification preset')).not.toBeInTheDocument();
    });

    test('should render enabled state with levels when field exists', async () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const field = makePropertyField({
            attrs: {
                options: usPreset.levels.map((l) => ({
                    id: l.id,
                    name: l.name,
                    color: l.color,
                    rank: l.rank,
                })),
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('Classification preset');

        const classificationTrueRadio = screen.getByTestId('classificationEnabledtrue') as HTMLInputElement;
        expect(classificationTrueRadio.checked).toBe(true);

        expect(screen.getByText('Classification levels')).toBeInTheDocument();
    });

    test('should show preset and levels sections when enabled', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');

        const user = userEvent.setup();
        const trueRadio = screen.getByRole('radio', {name: /True/i});
        await act(async () => {
            await user.click(trueRadio);
        });

        expect(screen.getByText('Classification preset')).toBeInTheDocument();
        expect(screen.getByText('Classification levels')).toBeInTheDocument();
    });

    test('should not show Custom option when a named preset is active and no custom edits exist', async () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const field = makePropertyField({
            attrs: {
                options: usPreset.levels.map((l) => ({
                    id: l.id,
                    name: l.name,
                    color: l.color,
                    rank: l.rank,
                })),
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('Classification levels');

        // The selected value should be US, and Custom should not appear anywhere
        expect(screen.getByText('United States')).toBeInTheDocument();
        expect(screen.queryByText('Custom classification levels')).not.toBeInTheDocument();
    });

    test('should show Custom indicator after editing a level', async () => {
        const usPreset = presets.find((p) => p.id === 'us')!;
        const field = makePropertyField({
            attrs: {
                options: usPreset.levels.map((l) => ({
                    id: l.id,
                    name: l.name,
                    color: l.color,
                    rank: l.rank,
                })),
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('Classification levels');

        const user = userEvent.setup();

        // Initially shows US preset, not Custom
        expect(screen.queryByText('Custom classification levels')).not.toBeInTheDocument();

        // Edit the first level name to trigger switchToCustom
        const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInputs[0]);
        await user.type(nameInputs[0], 'MODIFIED');
        await user.tab();

        // Custom should now appear as the selected dropdown value
        expect(screen.getByText('Custom classification levels')).toBeInTheDocument();
    });

    test('should detect hasChanges when toggling enabled', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');

        const user = userEvent.setup();

        const trueRadio = screen.getByRole('radio', {name: /True/i});
        await act(async () => {
            await user.click(trueRadio);
        });

        expect(screen.getByText('Save')).toBeInTheDocument();
    });

    test('should validate empty levels when saving while enabled', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');

        const user = userEvent.setup();

        await act(async () => {
            await user.click(screen.getByRole('radio', {name: /True/i}));
        });

        await act(async () => {
            await user.click(screen.getByText('Save'));
        });

        await screen.findByText(/At least one classification level is required/);
    });

    test('should handle 404 error as no field found', async () => {
        const error = new Error('Not found');
        (error as unknown as Record<string, number>).status_code = 404;
        jest.spyOn(Client4, 'getPropertyFields').mockRejectedValue(error);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('True');
        expect(screen.queryByText(/Failed to load/)).not.toBeInTheDocument();
    });

    test('should allow typing a full 6-char hex color without auto-fill at 3 chars', async () => {
        const field = makePropertyField({
            attrs: {
                options: [
                    {id: 'lvl1', name: 'SECRET', color: '#C8102E', rank: 1},
                ],
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const colorInput = screen.getByTestId('color-inputColorValue');

        await act(async () => {
            await user.clear(colorInput);
            await user.type(colorInput, '#1a2b3c');
        });

        expect(colorInput).toHaveValue('#1a2b3c');
    });

    test('should sync color to level on blur', async () => {
        const field = makePropertyField({
            attrs: {
                options: [
                    {id: 'lvl1', name: 'SECRET', color: '#C8102E', rank: 1},
                ],
            },
        });
        const patchedTemplate = makePropertyField({
            attrs: {
                options: [
                    {id: 'lvl1', name: 'SECRET', color: '#1a2b3c', rank: 1},
                ],
            },
        });

        // Use an existing linked field so persistLevels uses patchPropertyField
        // (not createPropertyField) for the linked field.
        const linkedField = makeLinkedField({attrs: {actions: []}});

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linkedField],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()],
        });
        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(patchedTemplate). // patch template
            mockResolvedValueOnce(linkedField); // patch linked

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const colorInput = screen.getByTestId('color-inputColorValue');

        await user.clear(colorInput);
        await user.type(colorInput, '#1a2b3c');
        await user.tab();

        const saveButton = await screen.findByText('Save');
        await user.click(saveButton);

        await waitFor(() => {
            expect(Client4.patchPropertyField).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                'field1',
                expect.objectContaining({
                    attrs: expect.objectContaining({
                        options: expect.arrayContaining([
                            expect.objectContaining({color: '#1a2b3c'}),
                        ]),
                    }),
                }),
            );
        });
        await act(async () => {}); // flush remaining async state updates
    });

    test('should pass disabled prop to disable controls', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings disabled={true}/>, BASE_STATE);

        await screen.findByText('True');

        const trueRadio = screen.getByRole('radio', {name: /True/i}) as HTMLInputElement;
        expect(trueRadio.disabled).toBe(true);
    });
});

describe('GlobalClassificationIndicators section', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should not show Global Classification Indicators when classification is disabled', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('True');

        expect(screen.queryByText('Global Classification Indicators')).not.toBeInTheDocument();
    });

    test('should show Global Classification Indicators when classification is enabled', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        const {container} = renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Global Classification Indicators');

        // Preset and clearance settings sit in the enable form, not in a panel.
        expect(container.querySelector('#classification_markings_settings')).not.toBeInTheDocument();

        expect(container.querySelector('#classification_levels.AdminPanel')).toBeInTheDocument();
        expect(container.querySelector('#global_classification_indicators.AdminPanel')).toBeInTheDocument();
        expect(screen.getByRole('heading', {level: 2, name: 'Classification levels'})).toBeInTheDocument();
        expect(screen.getByRole('heading', {level: 2, name: 'Global Classification Indicators'})).toBeInTheDocument();
        expect(screen.getByText('Set the server classification level and configure the global classification banner.')).toBeInTheDocument();
        expect(screen.getByText('Global Classification Banner')).toBeInTheDocument();
    });

    test('should read initial banner state from linked field actions and system property value', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]); // system value

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Banner visibility');

        // top_and_bottom placement: the "false" radio (top_and_bottom side) should be selected
        expect(screen.getByTestId('globalBannerPlacementfalse')).toBeChecked();

        expect(screen.getByText('UNCLASSIFIED')).toBeInTheDocument();
    });

    test('should show placement and level controls when global banner is enabled', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Banner visibility');

        expect(screen.getByText('Top only')).toBeInTheDocument();
        expect(screen.getByText('Top and bottom')).toBeInTheDocument();
        expect(screen.getByText('Server classification level')).toBeInTheDocument();
    });

    test('should validate that a level is selected when global banner is enabled', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Global Classification Indicators');

        const user = userEvent.setup();

        // Enable the global banner without selecting a level
        await user.click(screen.getByTestId('globalBannerEnabledtrue'));
        await user.click(screen.getByText('Save'));

        await screen.findByText(/A server classification level must be selected/);
    });

    test('should not invalidate banner when the referenced level is renamed (ID still matches)', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();

        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'DECLASSIFIED');
        await user.tab();

        // The banner still references the same level by ID, so no error should appear.
        expect(
            screen.queryByText(/The previously selected level no longer exists/),
        ).not.toBeInTheDocument();
    });

    test('should validate that the referenced level still exists when it was deleted', async () => {
        const field = makePropertyField({
            attrs: {
                options: [
                    {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
                    {id: 'lvl2', name: 'CONFIDENTIAL', color: '#FFD700', rank: 2},
                ],
            },
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();

        // Delete the first level (UNCLASSIFIED) which is referenced by the banner.
        const deleteButtons = screen.getAllByRole('button', {name: /Delete level/i});
        await user.click(deleteButtons[0]);
        await user.click(screen.getByText('Save'));

        await screen.findByText(/The server classification level no longer exists/);
    });

    test('should patch linked field with actions, without rewriting an unchanged level, when banner placement changes', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        const patchedTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#112233', rank: 1}]},
        });
        const patchedLinked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]},
        });

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()], // already exists during save
        });

        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]);

        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(patchedTemplate). // patch template field
            mockResolvedValueOnce(patchedLinked); // patch linked field

        // Spy at utility level to avoid auto-mock limitations for patchSystemPropertyValues.
        const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();

        // Change the level color.
        const colorInput = screen.getByTestId('color-inputColorValue');
        await user.clear(colorInput);
        await user.type(colorInput, '#112233');
        await user.tab();

        // Change banner placement to top_and_bottom.
        await user.click(screen.getByTestId('globalBannerPlacementfalse'));

        const saveButton = await screen.findByText('Save');
        await user.click(saveButton);

        await waitFor(() => {
            // Template field patched without global_banner in attrs.
            expect(Client4.patchPropertyField).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                'field1',
                expect.objectContaining({
                    attrs: expect.objectContaining({options: expect.any(Array)}),
                }),
            );
            expect(Client4.patchPropertyField).not.toHaveBeenCalledWith(
                expect.anything(),
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                expect.anything(),
                expect.objectContaining({
                    attrs: expect.objectContaining({global_banner: expect.anything()}),
                }),
            );

            // Linked field patched with updated actions (top_and_bottom).
            expect(Client4.patchPropertyField).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
                'linked_field1',
                expect.objectContaining({
                    attrs: expect.objectContaining({
                        actions: [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM],
                    }),
                }),
            );
        });

        // The level didn't change, so the stored value is left alone.
        expect(saveUpsertSpy).not.toHaveBeenCalled();
        await act(async () => {}); // flush pending React state updates
    });

    test('should patch template and linked field when only levels change', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});

        const patchedTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'MODIFIED', color: '#007A33', rank: 1}]},
        });
        const patchedLinked = makeLinkedField({attrs: {actions: []}});

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()], // already exists during save
        });

        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(patchedTemplate).
            mockResolvedValueOnce(patchedLinked);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'MODIFIED');
        await user.tab();

        const saveButton = await screen.findByText('Save');
        await user.click(saveButton);

        await waitFor(() => {
            // Template field saved without global_banner.
            expect(Client4.patchPropertyField).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                'field1',
                expect.not.objectContaining({
                    attrs: expect.objectContaining({global_banner: expect.anything()}),
                }),
            );

            // Linked field patched with empty actions (banner disabled).
            expect(Client4.patchPropertyField).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
                'linked_field1',
                expect.objectContaining({
                    attrs: expect.objectContaining({actions: []}),
                }),
            );
        });
        await act(async () => {});
    });

    test('should delete linked field before template when classification is disabled', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});

        // No channel or clearance field, so the disable path only deletes these two.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        const deleteOrder: string[] = [];
        const deleteFieldSpy = jest.spyOn(Client4, 'deletePropertyField');
        deleteFieldSpy.mockImplementation(async (_group, objectType, _id) => {
            deleteOrder.push(objectType === CLASSIFICATIONS_SYSTEM_OBJECT_TYPE ? `linked:${_id}` : `template:${_id}`);
            return {status: 'OK'};
        });

        // Suppress "not configured to support act" warnings triggered by the
        // large number of batched setState calls when classification is fully
        // disabled and the form resets.
        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Global Classification Indicators');

            const user = userEvent.setup();

            await act(async () => {
                await user.click(screen.getByTestId('classificationEnabledfalse'));
            });

            await act(async () => {
                await user.click(screen.getByText('Save'));
            });
            await confirmDisable(user);

            await waitFor(() => {
                expect(deleteOrder).toHaveLength(2);
            });
            await act(async () => {});

            expect(deleteOrder[0]).toBe('linked:linked_field1');
            expect(deleteOrder[1]).toBe('template:field1');
        } finally {
            console.error = origError;
        }
    });

    describe('server classification level with the banner off', () => {
        const LEVELS = [
            {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
            {id: 'lvl2', name: 'CONFIDENTIAL', color: '#FFD700', rank: 2},
        ];

        async function renderBannerOff() {
            mockFieldsByObjectType({
                [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [makePropertyField({attrs: {options: LEVELS}})],
                [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [makeLinkedField({attrs: {actions: []}})],
                [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()],
            });
            jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([makeSystemValue('linked_field1', 'lvl1')]);
            jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => (
                objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE ? makePropertyField({attrs: {options: LEVELS}}) : makeLinkedField({attrs: patch.attrs})
            ));

            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Classification levels');
            return userEvent.setup();
        }

        function systemFieldActions() {
            return (Client4.patchPropertyField as jest.Mock).mock.calls.
                filter(([, objectType]) => objectType === CLASSIFICATIONS_SYSTEM_OBJECT_TYPE).
                map(([, , , patch]) => patch.attrs.actions);
        }

        test('shows the stored level', async () => {
            await renderBannerOff();

            expect(screen.queryByText('Banner visibility')).not.toBeInTheDocument();
            expect(within(screen.getByTestId('globalBannerLevel')).getByText('UNCLASSIFIED')).toBeInTheDocument();
        });

        test('writes a changed level and leaves the banner off', async () => {
            const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
            const user = await renderBannerOff();

            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            await user.click(await screen.findByText('CONFIDENTIAL'));
            await user.click(screen.getByText('Save'));

            await waitFor(() => expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'lvl2'));
            expect(systemFieldActions()).toEqual([[]]);
        });

        test('clears the level by writing null', async () => {
            const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
            const user = await renderBannerOff();

            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            await user.click(await screen.findByText('None'));
            await user.click(screen.getByText('Save'));

            await waitFor(() => expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', null));
            expect(systemFieldActions()).toEqual([[]]);
        });

        test('clears the level before the levels PATCH deletes it', async () => {
            const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
            const user = await renderBannerOff();

            await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);
            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            await user.click(await screen.findByText('None'));
            await user.click(screen.getByText('Save'));

            await waitFor(() => expect(systemFieldActions()).toEqual([[]]));
            expect(saveUpsertSpy).toHaveBeenCalledTimes(1);
            expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', null);
            const patchMock = Client4.patchPropertyField as jest.Mock;
            const templatePatch = patchMock.mock.calls.findIndex(([, objectType]) => objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE);
            expect(saveUpsertSpy.mock.invocationCallOrder[0]).toBeLessThan(patchMock.mock.invocationCallOrder[templatePatch]);
        });

        test('writes the old level back after a save that stored the new one and then failed', async () => {
            const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
            const user = await renderBannerOff();
            jest.spyOn(Utils, 'fetchChannelClassificationField').mockRejectedValueOnce(new Error('channel lookup failed'));

            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            await user.click(await screen.findByText('CONFIDENTIAL'));
            await user.click(screen.getByText('Save'));
            await screen.findByText('channel lookup failed');
            expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'lvl2');

            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            await user.click(await screen.findByText('UNCLASSIFIED'));
            await user.click(screen.getByTestId('globalBannerEnabledtrue'));
            await user.click(screen.getByText('Save'));

            await waitFor(() => expect(saveUpsertSpy).toHaveBeenCalledTimes(2));
            expect(saveUpsertSpy).toHaveBeenLastCalledWith('linked_field1', 'lvl1');
        });

        test('offers None only while the banner is off, since the banner needs a level', async () => {
            const user = await renderBannerOff();

            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            expect(await screen.findByText('None')).toBeInTheDocument();
            await user.keyboard('{Escape}');

            await user.click(screen.getByTestId('globalBannerEnabledtrue'));
            await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
            expect(await screen.findByText('CONFIDENTIAL')).toBeInTheDocument();
            expect(screen.queryByText('None')).not.toBeInTheDocument();
        });
    });
});

describe('Channel classification linked field branches', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should create the channel-linked field on the transition into enabled', async () => {
        // The other half of the rule below: creation happens once, when classification
        // is turned on, so enabling it still gives channels a classification to carry.
        //
        // Nothing exists yet, so the page starts disabled and the save creates all three.
        mockFieldsByObjectType({});

        const createdTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'NEW', color: '#007A33', rank: 1}]},
        });
        const createSpy = jest.spyOn(Client4, 'createPropertyField').
            mockResolvedValueOnce(createdTemplate). // template
            mockResolvedValueOnce(makeLinkedField({attrs: {actions: []}})). // system linked
            mockResolvedValueOnce(makeChannelLinkedField()); // channel linked

        // Suppress noisy "not configured to support act" warnings from the enable flow.
        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('True');

            const user = userEvent.setup();
            await act(async () => {
                await user.click(screen.getByRole('radio', {name: /True/i}));
            });
            await act(async () => {
                await user.click(screen.getByText('Add level'));
            });

            const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
            await user.type(nameInput, 'NEW');
            await user.tab();

            await act(async () => {
                await user.click(screen.getByText('Save'));
            });

            await waitFor(() => {
                expect(createSpy).toHaveBeenCalledWith(
                    ACCESS_CONTROL_PROPERTY_GROUP,
                    CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
                    expect.objectContaining({
                        name: CLASSIFICATIONS_CHANNEL_FIELD_NAME,

                        // The same type the conflict check reads, so a field this
                        // page creates can never be mistaken for a foreign one.
                        type: 'rank',
                        linked_field_id: createdTemplate.id,
                    }),
                );
            });

            expect(createSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                expect.objectContaining({name: CLASSIFICATIONS_TEMPLATE_FIELD_NAME, type: 'rank'}),
            );
            expect(createSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
                expect.objectContaining({name: CLASSIFICATIONS_SYSTEM_FIELD_NAME, type: 'rank'}),
            );
            await act(async () => {});
        } finally {
            console.error = origError;
        }
    });

    test.each([
        ['caps', true, [{operator: 'at_or_below', reference: 'parent'}]],
        ['does not cap', false, undefined],
    ])('%s the channel-linked field at the server level when value rules are on: %s', async (_label, rulesOn, expectedBounds) => {
        // The cap keeps a channel from being marked above its server, which is the
        // point of a server level. Without value rules the server refuses bounds,
        // so none are sent.
        mockFieldsByObjectType({});

        const createdTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'NEW', color: '#007A33', rank: 1}]},
        });
        const createSpy = jest.spyOn(Client4, 'createPropertyField').
            mockResolvedValueOnce(createdTemplate).
            mockResolvedValueOnce(makeLinkedField({attrs: {actions: []}})).
            mockResolvedValueOnce(makeChannelLinkedField());

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        const state = rulesOn ? {
            entities: {
                ...BASE_STATE.entities,
                general: {
                    config: {FeatureFlagPropertyFieldPermissionsV3: 'true', FeatureFlagPropertyFieldBounds: 'true'},
                    license: {IsLicensed: 'true', SkuShortName: 'advanced'},
                },
            },
        } : BASE_STATE;

        try {
            renderWithContext(<ClassificationMarkings/>, state);
            await screen.findByText('True');

            const user = userEvent.setup();
            await act(async () => {
                await user.click(screen.getByRole('radio', {name: /True/i}));
            });
            await act(async () => {
                await user.click(screen.getByText('Add level'));
            });
            await user.type(screen.getByRole('textbox', {name: /Classification level name/i}), 'NEW');
            await user.tab();
            await act(async () => {
                await user.click(screen.getByText('Save'));
            });

            await waitFor(() => {
                expect(createSpy).toHaveBeenCalledWith(
                    ACCESS_CONTROL_PROPERTY_GROUP,
                    CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
                    expect.objectContaining({name: CLASSIFICATIONS_CHANNEL_FIELD_NAME}),
                );
            });
            const channelCreate = createSpy.mock.calls.find((call) => call[1] === CLASSIFICATIONS_CHANNEL_OBJECT_TYPE)!;
            expect(channelCreate[2].bounds).toEqual(expectedBounds);
            await act(async () => {});
        } finally {
            console.error = origError;
        }
    });

    test('should patch rather than duplicate a system field the initial load missed', async () => {
        // The load-time lookup can race a field that was already there, which is
        // why save re-fetches. That re-fetch has to recognise the field as ours,
        // or the save creates a second one and the server refuses it.
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});

        let systemLookups = 0;
        jest.spyOn(Client4, 'getPropertyFields').mockImplementation(async (_group, objectType, query) => {
            if (query?.cursorId) {
                return [];
            }
            if (objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE) {
                return [field];
            }
            if (objectType === CLASSIFICATIONS_SYSTEM_OBJECT_TYPE) {
                // Invisible while the page loads, present by the time it saves.
                systemLookups += 1;
                return systemLookups === 1 ? [] : [linked];
            }
            return [];
        });

        const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(field);
        const createSpy = jest.spyOn(Client4, 'createPropertyField');

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'MODIFIED');
        await user.tab();
        await user.click(await screen.findByText('Save'));

        await waitFor(() => {
            expect(patchSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
                linked.id,
                expect.anything(),
            );
        });
        expect(createSpy).not.toHaveBeenCalledWith(
            expect.anything(),
            CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
            expect.anything(),
        );
    });

    test('should not reinstate a channel-linked field that was removed while enabled', async () => {
        // The channel field is created on the transition into enabled, not on every
        // save. An admin who removed the Channels resource from the attribute page
        // would otherwise get it back by saving anything here.
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});
        const patchedTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'MODIFIED', color: '#007A33', rank: 1}]},
        });
        const patchedLinked = makeLinkedField({attrs: {actions: []}});

        // No channel-linked field: the one that was removed must stay removed.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(patchedTemplate).
            mockResolvedValueOnce(patchedLinked);

        const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(makeLinkedField());

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'MODIFIED');
        await user.tab();

        await user.click(await screen.findByText('Save'));

        await waitFor(() => {
            expect(Client4.patchPropertyField).toHaveBeenCalled();
        });
        await act(async () => {});

        expect(createSpy).not.toHaveBeenCalledWith(
            expect.anything(),
            CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
            expect.anything(),
        );
    });

    test('should not create channel-linked field when one already exists during save', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});
        const patchedTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'MODIFIED', color: '#007A33', rank: 1}]},
        });
        const patchedLinked = makeLinkedField({attrs: {actions: []}});
        const existingChannelField = makeChannelLinkedField();

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [existingChannelField],
        });

        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(patchedTemplate).
            mockResolvedValueOnce(patchedLinked);

        const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(makeLinkedField());

        const {store} = renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');

        const user = userEvent.setup();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'MODIFIED');
        await user.tab();

        await user.click(await screen.findByText('Save'));

        await waitFor(() => {
            expect(Client4.patchPropertyField).toHaveBeenCalled();
        });
        await act(async () => {});

        // Channel field must not be created since one already exists.
        expect(createSpy).not.toHaveBeenCalledWith(
            expect.anything(),
            CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
            expect.anything(),
        );

        // Existing channel field must be pushed into the store alongside the saved template
        // and linked field so consumers that read from Redux get it immediately.
        const fieldsById = store.getState().entities.properties.fields.byId;
        expect(fieldsById[existingChannelField.id]).toEqual(existingChannelField);
    });

    test('should create the linked Clearance user field on save when the clearance checkbox is enabled (ABAC on)', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        const linked = makeLinkedField({attrs: {actions: []}});
        const channel = makeChannelLinkedField();

        // No existing clearance field; everything else already exists (patch, not create).
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [channel],
        });
        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}})).
            mockResolvedValueOnce(makeLinkedField({attrs: {actions: []}}));
        const createdClearance = makeUserLinkedField();
        const createSpy = jest.spyOn(Client4, 'createPropertyField').mockResolvedValue(createdClearance);

        const {store} = renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        await screen.findByTestId('clearanceAttributeCheckbox');

        const user = userEvent.setup();
        await user.click(screen.getByTestId('clearanceAttributeCheckbox'));
        await user.click(await screen.findByText('Save'));

        await waitFor(() => {
            expect(createSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_USER_OBJECT_TYPE,
                expect.objectContaining({
                    name: CLEARANCE_FIELD_NAME,
                    type: 'rank',
                    linked_field_id: field.id,

                    // Spelled out rather than read from the constant production
                    // uses: an expectation built from that constant passes
                    // whatever it says.
                    attrs: expect.objectContaining({managed: 'admin', display_name: 'Classification clearance'}),
                }),
            );
        });
        await act(async () => {});

        // Pushed into Redux eagerly, like every other field this save touches, so
        // a consumer reading the properties slice sees it without a reload.
        expect(store.getState().entities.properties.fields.byId[createdClearance.id]).toEqual(createdClearance);
    });

    test('should delete the linked Clearance user field on save when the clearance checkbox is disabled (ABAC on)', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        const linked = makeLinkedField({attrs: {actions: []}});
        const channel = makeChannelLinkedField();
        const clearance = makeUserLinkedField();

        // Two linked clearance fields: this UI only ever creates one, but every
        // match must be deleted — leaving one behind would keep enforcement live
        // while the saved state records it as off.
        const extraClearance = makeUserLinkedField({id: 'clearance_field2', name: 'clearance_dupe'});

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [channel],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [clearance, extraClearance],
        });
        jest.spyOn(Client4, 'patchPropertyField').
            mockResolvedValueOnce(makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}})).
            mockResolvedValueOnce(makeLinkedField({attrs: {actions: []}}));
        const deleteSpy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});

        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        await screen.findByTestId('clearanceAttributeCheckbox');

        const user = userEvent.setup();
        const checkbox = screen.getByTestId('clearanceAttributeCheckbox');
        expect(checkbox).toBeChecked();
        await user.click(checkbox);
        await user.click(await screen.findByText('Save'));

        await waitFor(() => {
            expect(deleteSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_USER_OBJECT_TYPE,
                clearance.id,
            );
            expect(deleteSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_USER_OBJECT_TYPE,
                extraClearance.id,
            );
        });
        await act(async () => {});
    });

    test('should delete channel-linked field before linked and template when disabling', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});
        const channel = makeChannelLinkedField();

        // No clearance user field.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [channel],
        });

        const deleteOrder: string[] = [];
        jest.spyOn(Client4, 'deletePropertyField').mockImplementation(async (_group, objectType, id) => {
            if (objectType === CLASSIFICATIONS_CHANNEL_OBJECT_TYPE) {
                deleteOrder.push(`channel:${id}`);
            } else if (objectType === CLASSIFICATIONS_SYSTEM_OBJECT_TYPE) {
                deleteOrder.push(`linked:${id}`);
            } else {
                deleteOrder.push(`template:${id}`);
            }
            return {status: 'OK'};
        });

        // Suppress noisy "not configured to support act" warnings from the bulk state reset.
        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Global Classification Indicators');

            const user = userEvent.setup();

            await act(async () => {
                await user.click(screen.getByTestId('classificationEnabledfalse'));
            });

            await act(async () => {
                await user.click(screen.getByText('Save'));
            });
            await confirmDisable(user);

            await waitFor(() => {
                expect(deleteOrder).toHaveLength(3);
            });
            await act(async () => {});

            expect(deleteOrder[0]).toBe(`channel:${channel.id}`);
            expect(deleteOrder[1]).toBe('linked:linked_field1');
            expect(deleteOrder[2]).toBe('template:field1');
        } finally {
            console.error = origError;
        }
    });

    test('should not attempt to delete channel-linked field when none exists', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});

        // No channel field, no clearance user field.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
        });

        const deletedTypes: string[] = [];
        jest.spyOn(Client4, 'deletePropertyField').mockImplementation(async (_group, objectType) => {
            deletedTypes.push(objectType);
            return {status: 'OK'};
        });

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Global Classification Indicators');

            const user = userEvent.setup();

            await act(async () => {
                await user.click(screen.getByTestId('classificationEnabledfalse'));
            });
            await act(async () => {
                await user.click(screen.getByText('Save'));
            });
            await confirmDisable(user);

            await waitFor(() => {
                expect(deletedTypes).toEqual([CLASSIFICATIONS_SYSTEM_OBJECT_TYPE, CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]);
            });
        } finally {
            console.error = origError;
        }
    });

    test('should delete an existing clearance field when disabling even with ABAC off', async () => {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        const linked = makeLinkedField({attrs: {actions: []}});
        const clearance = makeUserLinkedField();

        // ABAC is off now, but the clearance field was created while it was on.
        // Skipping its deletion would leave a dependent and fail the template delete.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [clearance],
        });

        const deletedIds: string[] = [];
        jest.spyOn(Client4, 'deletePropertyField').mockImplementation(async (_group, _objectType, id) => {
            deletedIds.push(id);
            return {status: 'OK'};
        });

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Global Classification Indicators');

            const user = userEvent.setup();

            await act(async () => {
                await user.click(screen.getByTestId('classificationEnabledfalse'));
            });
            await act(async () => {
                await user.click(screen.getByText('Save'));
            });

            // The page skips the clearance lookup with ABAC off; the prompt still names it.
            expect(await screen.findByText('This deletes the Classification attribute, every classification set on channels and posts, and every user\'s clearance. It cannot be undone from Mattermost.')).toBeInTheDocument();
            expect(deletedIds).toEqual([]);
            await confirmDisable(user);

            await waitFor(() => {
                expect(deletedIds).toEqual([clearance.id, linked.id, field.id]);
            });
        } finally {
            console.error = origError;
        }
    });
});

describe('Custom preset caching and dropdown visibility', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should restore cached custom levels when switching back to Custom', async () => {
        const field = makePropertyField({
            attrs: {
                options: [
                    {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
                    {id: 'lvl2', name: 'SECRET', color: '#C8102E', rank: 2},
                ],
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Classification levels');

            const user = userEvent.setup();

            // Edit the first level to make it custom
            const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
            await user.clear(nameInputs[0]);
            await user.type(nameInputs[0], 'MY_CUSTOM_LEVEL');
            await user.tab();

            // Now the preset is Custom (shown as selected value)
            expect(screen.getByText('Custom classification levels')).toBeInTheDocument();

            // Open dropdown and switch to UK preset
            await act(async () => {
                await user.click(screen.getByText('Custom classification levels'));
            });
            await act(async () => {
                await user.click(screen.getByText('UK (GSCP)'));
            });

            // Confirm the preset switch in the modal
            await act(async () => {
                await user.click(screen.getByText('Change preset'));
            });

            // Wait for the modal to close
            await waitFor(() => {
                expect(screen.queryByText('Change classification preset?')).not.toBeInTheDocument();
            });

            // Now on UK preset — verify UK levels are shown
            expect(screen.getByDisplayValue('OFFICIAL')).toBeInTheDocument();

            // Switch back to Custom from dropdown
            await act(async () => {
                await user.click(screen.getByText('UK (GSCP)'));
            });
            await act(async () => {
                await user.click(screen.getByText('Custom classification levels'));
            });

            // The cached custom levels should be restored
            expect(screen.getByDisplayValue('MY_CUSTOM_LEVEL')).toBeInTheDocument();
            expect(screen.getByDisplayValue('SECRET')).toBeInTheDocument();
        } finally {
            console.error = origError;
        }
    });

    test('should show Custom option in dropdown after caching custom edits', async () => {
        const field = makePropertyField({
            attrs: {
                options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}],
            },
        });
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field]});

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Classification levels');

            const user = userEvent.setup();

            // Edit a level to enter custom mode
            const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
            await user.clear(nameInputs[0]);
            await user.type(nameInputs[0], 'EDITED');
            await user.tab();

            // Open dropdown and switch to US (caches custom levels)
            await act(async () => {
                await user.click(screen.getByText('Custom classification levels'));
            });
            await act(async () => {
                await user.click(screen.getByText('United States'));
            });

            // Confirm the preset switch
            await act(async () => {
                await user.click(screen.getByText('Change preset'));
            });

            // Wait for modal to close
            await waitFor(() => {
                expect(screen.queryByText('Change classification preset?')).not.toBeInTheDocument();
            });

            // Now on US — "Custom classification levels" should remain visible as
            // an option (rendered by react-select as the last non-selected option
            // or still in the DOM). Since it's not the selected value, check after
            // opening the dropdown menu.
            expect(screen.getByText('United States')).toBeInTheDocument();

            // The Custom option should still be available (rendered in the dropdown
            // options list since cachedCustomLevels.length > 0)
            await act(async () => {
                await user.click(screen.getByText('United States'));
            });
            expect(screen.getByText('Custom classification levels')).toBeInTheDocument();
        } finally {
            console.error = origError;
        }
    });

    test('should treat PRESET_EMPTY selection as a no-op', async () => {
        mockFieldsByObjectType({});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('True');

        const user = userEvent.setup();

        // Enable classification
        await act(async () => {
            await user.click(screen.getByRole('radio', {name: /True/i}));
        });

        // The placeholder "Select a preset…" should be the selected value
        expect(screen.getByText('Select a preset…')).toBeInTheDocument();

        // No levels should be rendered
        expect(screen.queryAllByRole('textbox', {name: /Classification level name/i})).toHaveLength(0);

        // No confirmation dialog should be shown
        expect(screen.queryByText('Change classification preset?')).not.toBeInTheDocument();
    });

    test('should remap banner level_id from pending ID to server-assigned ID by rank after save', async () => {
        // Start with an existing field and banner enabled so the global
        // classification indicators section is visible with a level selected.
        const field = makePropertyField({
            attrs: {
                options: [{id: 'lvl1', name: 'EXISTING', color: '#007A33', rank: 1}],
            },
        });
        const linked = makeLinkedField({
            attrs: {actions: [DISPLAY_BANNER_TOP]},
        });
        const sysValue = makeSystemValue('linked_field1', 'lvl1');

        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [linked],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()], // already exists during save
        });
        jest.spyOn(Client4, 'getSystemPropertyValues').
            mockResolvedValueOnce([sysValue]);

        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };

        try {
            renderWithContext(<ClassificationMarkings/>, BASE_STATE);
            await screen.findByText('Classification levels');

            const user = userEvent.setup();

            // Delete the existing level and add a new one (gets a pending_ ID)
            const deleteButtons = screen.getAllByRole('button', {name: /Delete level/i});
            await act(async () => {
                await user.click(deleteButtons[0]);
            });

            await act(async () => {
                await user.click(screen.getByText('Add level'));
            });

            const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
            await user.type(nameInput, 'NEW_LEVEL');
            await user.tab();

            // Select the new level for the global banner using the level dropdown.
            const levelDropdownWrapper = screen.getByTestId('globalBannerLevel');
            const levelControl = levelDropdownWrapper.querySelector('.DropDown__control')!;
            await act(async () => {
                await user.click(levelControl);
            });
            await act(async () => {
                await user.click(screen.getByText('NEW_LEVEL'));
            });

            // Set up mocks for the save — server returns the template with a new ID
            const serverGeneratedId = 'server_generated_new_id';
            const patchedTemplate = makePropertyField({
                attrs: {
                    options: [{id: serverGeneratedId, name: 'NEW_LEVEL', color: '#000000', rank: 1}],
                },
            });
            const patchedLinked = makeLinkedField({attrs: {actions: []}});

            jest.spyOn(Client4, 'patchPropertyField').
                mockResolvedValueOnce(patchedTemplate). // patch template
                mockResolvedValueOnce(patchedLinked); // patch linked (disable banner first)

            const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);

            // The final patch linked (enable banner) needs a mock too
            jest.spyOn(Client4, 'patchPropertyField').
                mockResolvedValueOnce(patchedLinked);

            // Save
            await act(async () => {
                await user.click(screen.getByText('Save'));
            });

            await waitFor(() => {
                // The upsert should use the server-generated ID, NOT the pending_ ID
                expect(saveUpsertSpy).toHaveBeenCalledWith(
                    'linked_field1',
                    serverGeneratedId,
                );
            });
            await act(async () => {});
        } finally {
            console.error = origError;
        }
    });
});

// Every field this feature owns is named `classification` (or `clearance` for the
// user field), but those names are not reserved: Attribute Management can create
// either. A conflicting field can neither be adopted nor replaced, and the teardown
// on disable would delete whatever owns it.
describe('Conflicting same-named fields', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should refuse to adopt a text template named classification and go read-only', async () => {
        const foreign = makePropertyField({id: 'foreign_text', type: 'text', attrs: {}});
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [foreign]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        expect(await screen.findByRole('heading', {name: 'Classification markings cannot be configured'})).toBeInTheDocument();
        expect(screen.getByText(/An attribute named "classification" already exists with a different type/)).toBeInTheDocument();

        // Adopting it would show the feature enabled with an empty levels table.
        const enabledFalse = screen.getByTestId('classificationEnabledfalse') as HTMLInputElement;
        expect(enabledFalse.checked).toBe(true);
        expect(screen.queryByText('Classification levels')).not.toBeInTheDocument();

        // Read-only: the toggle cannot be moved, so the teardown that would delete
        // the foreign field can never run.
        expect(screen.getByTestId('classificationEnabledtrue')).toBeDisabled();
        expect(enabledFalse).toBeDisabled();

        await userEvent.setup().click(screen.getByTestId('classificationEnabledtrue'));
        expect(enabledFalse.checked).toBe(true);
        expect(screen.getByText('Save').closest('button')).toBeDisabled();
    });

    test('should block on an unlinked channel field named classification before anything is created', async () => {
        // Nothing exists yet, so the page would otherwise offer to create the
        // feature's fields: the template and system field would commit and the
        // channel field would 409, leaving a half-built setup behind.
        const orphanChannel = makeChannelLinkedField({id: 'orphan_channel', linked_field_id: ''});
        const createSpy = jest.spyOn(Client4, 'createPropertyField');
        mockFieldsByObjectType({[CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [orphanChannel]});

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        expect(await screen.findByRole('heading', {name: 'Classification markings cannot be configured'})).toBeInTheDocument();
        expect(screen.getByText(/A channel attribute named "classification" already exists/)).toBeInTheDocument();

        // Save stays inert rather than committing the template and system field
        // and then failing on the channel one.
        const user = userEvent.setup();
        await user.click(screen.getByTestId('classificationEnabledtrue'));
        expect(screen.getByText('Save').closest('button')).toBeDisabled();

        await user.click(screen.getByText('Save'));
        expect(createSpy).not.toHaveBeenCalled();
    });

    test('should block on a system field named classification that is linked to another template', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        const foreignSystem = makeLinkedField({id: 'foreign_system', linked_field_id: 'some_other_template'});
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [foreignSystem],
        });

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        expect(await screen.findByRole('heading', {name: 'Classification markings cannot be configured'})).toBeInTheDocument();
        expect(screen.getByText(/A system attribute named "classification" already exists/)).toBeInTheDocument();

        // The real template is still shown, just not editable: the admin can see
        // what exists without being able to act on it.
        const levelName = screen.getByRole('textbox', {name: /Classification level name/i});
        expect(levelName).toHaveValue('UNCLASSIFIED');
        expect(levelName).toHaveAttribute('readonly');
        expect(screen.queryByText('Add level')).not.toBeInTheDocument();
        expect(screen.getByText('Save').closest('button')).toBeDisabled();
    });

    test('should disable only the clearance checkbox when a clearance user field belongs to another template', async () => {
        const field = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});
        const foreignClearance = makeUserLinkedField({id: 'foreign_clearance', linked_field_id: 'some_other_template'});
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [foreignClearance],
        });

        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);

        const checkbox = await screen.findByTestId('clearanceAttributeCheckbox');
        expect(checkbox).toBeDisabled();
        expect(checkbox).not.toBeChecked();
        expect(screen.getByRole('heading', {name: 'Clearance attribute cannot be created'})).toBeInTheDocument();
        expect(screen.getByText(/A user attribute named "clearance" already exists/)).toBeInTheDocument();

        // Scoped to that one control: the levels are still editable.
        expect(screen.getByRole('textbox', {name: /Classification level name/i})).not.toHaveAttribute('readonly');
        expect(screen.getByText('Add level')).toBeInTheDocument();
        expect(screen.queryByRole('heading', {name: 'Classification markings cannot be configured'})).not.toBeInTheDocument();
    });
});

// Attribute Management can hold a template called `clearance` while this page owns
// a user field of the same name: different object types, so the server accepts
// both, and an admin sees one attribute with two sets of values.
describe('Clearance name shared with another attribute', () => {
    beforeEach(resetPropertyFieldMocks);

    const configuredTemplate = makePropertyField({
        attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
    });

    // Spelled out in full because the copy has to read correctly whether or not
    // clearance is already on, which a partial match would not hold it to.
    const WARNING_TEXT = 'Rename "Clearance" in Attribute Management so it isn\'t mistaken for this clearance attribute.';

    async function renderClearanceSection() {
        renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
        await screen.findByTestId('clearanceAttributeCheckbox');
        await waitForClearanceNameListing();
        return within(screen.getByTestId('clearanceAttribute'));
    }

    test('should name the other attribute without disabling the clearance checkbox', async () => {
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, makeForeignClearanceTemplate()],
        });

        const section = await renderClearanceSection();

        expect(section.getByRole('heading', {name: 'Another attribute already uses this name'})).toBeInTheDocument();
        expect(section.getByText(WARNING_TEXT)).toBeInTheDocument();

        // Its severity, not only its presence: the blocking notice below carries
        // the same icon and differs from this one in nothing a query by role or
        // text can see, so without this the warning could be dressed as a block
        // while still reading as a warning. SectionNotice puts its type on the
        // root's class list.
        const notice = section.getByRole('heading', {name: 'Another attribute already uses this name'}).closest('[class*="section-notice--type-"]');
        expect(notice?.className).toContain('section-notice--type-warning');
        expect(notice?.className).not.toContain('section-notice--type-danger');

        // The half that matters: this one warns, it does not block. The server
        // accepts the user field this page creates, so the admin is still allowed
        // to create it — unlike the same-named user field below.
        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeEnabled();
        expect(screen.getByTestId('clearanceAttributeCheckbox')).not.toBeChecked();
        expect(section.queryByRole('heading', {name: 'Clearance attribute cannot be created'})).not.toBeInTheDocument();
    });

    test('should read the same way, and stay unblocking, once clearance is already enabled', async () => {
        // The warning outlives the decision it describes: an admin who already
        // turned clearance on still has two attributes called `clearance`, so the
        // copy has to describe what exists rather than what enabling would create.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, makeForeignClearanceTemplate()],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [makeUserLinkedField()],
        });

        const section = await renderClearanceSection();

        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeChecked();
        expect(section.getByRole('heading', {name: 'Another attribute already uses this name'})).toBeInTheDocument();
        expect(section.getByText(WARNING_TEXT)).toBeInTheDocument();

        // Still not a block: the checkbox stays live so clearance can be turned
        // back off, which is the only action the warning leaves to take.
        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeEnabled();
        expect(section.queryByRole('heading', {name: 'Clearance attribute cannot be created'})).not.toBeInTheDocument();
    });

    test('should catch the name in a casing the server would not call a conflict', async () => {
        // The server compares names exactly, so `CLEARANCE` and `clearance` coexist
        // happily. An admin reading a policy still cannot tell which one it means.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, makeForeignClearanceTemplate({name: 'CLEARANCE'})],
        });

        const section = await renderClearanceSection();

        expect(section.getByRole('heading', {name: 'Another attribute already uses this name'})).toBeInTheDocument();
        expect(section.getByText(/Rename "CLEARANCE" in Attribute Management/)).toBeInTheDocument();
        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeEnabled();
    });

    test('should stay quiet about an attribute whose name is something else', async () => {
        // Attribute Management is rarely empty, and the classification template
        // alone proves nothing: it is named `classification`, so no name check
        // has to run for it to be passed over. `department` is the field that
        // makes this a name check.
        const unrelatedTemplate = makePropertyField({
            id: 'department_template',
            name: 'department',
            type: 'text',
            attrs: {},
            create_at: 6000,
            update_at: 6000,
        });
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, unrelatedTemplate],
        });

        const section = await renderClearanceSection();

        expect(section.queryByRole('heading', {name: 'Another attribute already uses this name'})).not.toBeInTheDocument();
        expect(section.queryByText(/in Attribute Management so it isn't mistaken/)).not.toBeInTheDocument();
        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeEnabled();
    });

    test('should drop the warning while the blocking user-field conflict is showing', async () => {
        // The blocking conflict disables the checkbox, so nothing can be created and
        // the warning would describe an outcome that cannot happen.
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, makeForeignClearanceTemplate()],
            [CLASSIFICATIONS_USER_OBJECT_TYPE]: [makeUserLinkedField({id: 'foreign_clearance', linked_field_id: 'some_other_template'})],
        });

        const section = await renderClearanceSection();

        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeDisabled();
        expect(section.getByRole('heading', {name: 'Clearance attribute cannot be created'})).toBeInTheDocument();
        expect(section.queryByRole('heading', {name: 'Another attribute already uses this name'})).not.toBeInTheDocument();
    });
});

// The listing behind that warning is the only lookup on this page whose answer
// nothing depends on: it decides a sentence, and every other decision the page
// makes is already settled without it. So it reads the templates on its own
// rather than from inside the load the page waits on, whose catch turns any
// failure into the load-error screen and whose 404 branch returns before the
// loaded configuration is ever applied.
describe('Clearance name listing failures', () => {
    beforeEach(resetPropertyFieldMocks);

    const configuredTemplate = makePropertyField({
        attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
    });

    // Exactly the fixture the warning tests above use, so the only difference
    // between a warning and no warning here is whether the listing answered.
    const fixture = {
        [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [configuredTemplate, makeForeignClearanceTemplate()],
    };

    async function renderWithFailingListing(error: unknown) {
        // The page logs the failure it swallows. Swallowed here too, but only
        // that one line: anything else console.error says still surfaces.
        const origError = console.error;
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].startsWith('ClassificationMarkings-load-clearance-name-conflict')) {
                return;
            }
            origError(...args);
        };

        try {
            mockFieldsByObjectTypeWithFailingTemplateListing(fixture, error);
            renderWithContext(<ClassificationMarkings/>, ABAC_STATE);
            await screen.findByTestId('clearanceAttributeCheckbox');
            await waitForClearanceNameListing();
        } finally {
            console.error = origError;
        }
    }

    // Everything the page is for, none of which the failed listing has any say
    // over. Spelled out rather than checked through a single "not the error
    // screen" assertion, because the 404 case would not render the error screen
    // either: the load path's 404 branch returns before the loaded configuration
    // is applied, leaving an empty, never-configured page.
    function expectPageFullyUsable() {
        // Configured, not never-configured: the levels that came back are on
        // screen and the feature reads as enabled.
        expect(screen.getByTestId('classificationEnabledtrue')).toBeChecked();
        expect(screen.getByRole('textbox', {name: /Classification level name/i})).toHaveValue('UNCLASSIFIED');
        expect(screen.getByText('Classification levels')).toBeInTheDocument();
        expect(screen.getByText('Add level')).toBeInTheDocument();

        expect(screen.getByTestId('classificationPreset')).toBeInTheDocument();

        expect(screen.getByTestId('clearanceAttributeCheckbox')).toBeEnabled();

        expect(screen.queryByText(/Failed to load classification markings/)).not.toBeInTheDocument();
    }

    test('should keep the whole page usable, minus the warning, when the listing 500s', async () => {
        await renderWithFailingListing(new ClientError('https://example.com', {
            message: 'Internal Server Error',
            server_error_id: 'api.context.internal_error',
            status_code: 500,
            url: '/api/v4/properties/groups/access_control/template/fields',
        }));

        expectPageFullyUsable();

        // The only casualty. The same fixture warns in the tests above, so its
        // absence here is the failed listing and nothing else.
        expect(screen.queryByRole('heading', {name: 'Another attribute already uses this name'})).not.toBeInTheDocument();
        expect(screen.queryByText(/in Attribute Management so it isn't mistaken/)).not.toBeInTheDocument();
    });

    test('should still show the configured levels when the listing 404s', async () => {
        // A 404 is the one status the load path treats as "nothing is set up
        // here", so a listing failing with it inside that path reported a fully
        // configured instance as never configured.
        await renderWithFailingListing(new ClientError('https://example.com', {
            message: 'Not Found',
            server_error_id: 'api.context.404.app_error',
            status_code: 404,
            url: '/api/v4/properties/groups/access_control/template/fields',
        }));

        expectPageFullyUsable();

        expect(screen.queryByRole('heading', {name: 'Another attribute already uses this name'})).not.toBeInTheDocument();
        expect(screen.queryByText(/in Attribute Management so it isn't mistaken/)).not.toBeInTheDocument();
    });

    test('should not list the templates at all while ABAC is off', async () => {
        // Clearance is an ABAC-only concept and its section is not rendered
        // without it, so the listing behind its warning is a request for
        // something nothing on the page could show.
        mockFieldsByObjectType(fixture);

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);

        await screen.findByText('Classification levels');
        await act(async () => {});

        // One read of the template object type — the classification lookup,
        // which stops on its first page. A listing would have followed it with a
        // cursored second read.
        const templateCalls = (Client4.getPropertyFields as jest.Mock).mock.calls.filter(
            ([, objectType]) => objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
        );
        expect(templateCalls).toHaveLength(1);
        expect(templateListingCalls()).toHaveLength(0);

        expect(screen.queryByTestId('clearanceAttributeCheckbox')).not.toBeInTheDocument();
        expect(screen.queryByRole('heading', {name: 'Another attribute already uses this name'})).not.toBeInTheDocument();
    });
});

describe('Save conflict error mapping', () => {
    beforeEach(resetPropertyFieldMocks);

    // Both conflicts answer 409, so the status alone cannot tell them apart:
    // mapping on it alone told an admin *enabling* the feature that it could not
    // be disabled while channel classifications exist.
    const existingTemplate = makePropertyField({attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]}});

    async function renderConfiguredPage() {
        mockFieldsByObjectType({[CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [existingTemplate]});
        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');
        return userEvent.setup();
    }

    test('should name the conflicting attribute when a create is refused for a duplicate name', async () => {
        // The template is already there so it is patched, and the system field is
        // created — the race this leaves open once load-time checks pass is a
        // same-named field appearing in between.
        jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(existingTemplate);
        jest.spyOn(Client4, 'createPropertyField').mockRejectedValue(new ClientError('https://example.com', {
            message: 'Cannot create property "classification": a property with this name already exists at the system level.',

            // Spelled out rather than taken from the constant production reads,
            // so a typo in that constant cannot pass unnoticed. It comes from
            // CreatePropertyField in server/channels/app/properties/property_field.go.
            server_error_id: 'app.property_field.create.name_conflict.app_error',
            status_code: 409,
            url: '/api/v4/properties/groups/access_control/system/fields',
        }));

        const user = await renderConfiguredPage();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'MODIFIED');
        await user.tab();
        await user.click(await screen.findByText('Save'));

        expect(await screen.findByText(/an attribute with a conflicting name already exists/)).toHaveTextContent(
            'a property with this name already exists at the system level',
        );
        expect(screen.queryByText(/Cannot disable classification markings/)).not.toBeInTheDocument();
    });

    test('should keep the cannot-disable copy for a delete-dependents conflict', async () => {
        // Turning the feature off deletes the template, which the server refuses
        // while anything still links to it. This is the one case that copy fits.
        jest.spyOn(Client4, 'deletePropertyField').mockRejectedValue(new ClientError('https://example.com', {
            message: 'Cannot delete property field while other fields are linked to it.',
            server_error_id: 'app.property_field.delete.has_dependents.app_error',
            status_code: 409,
            url: '/api/v4/properties/groups/access_control/template/fields/field1',
        }));

        const user = await renderConfiguredPage();
        await user.click(screen.getByTestId('classificationEnabledfalse'));
        await user.click(await screen.findByText('Save'));
        await confirmDisable(user);

        expect(await screen.findByText(/Cannot disable classification markings while channel classifications exist/)).toBeInTheDocument();
    });
});

// The channel field this page creates carries the server limit, so the server
// can refuse a Markings save with a 409 that has nothing to do with disabling.
describe('Value rules refusals', () => {
    beforeEach(resetPropertyFieldMocks);

    const LEVELS = [
        {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
        {id: 'lvl2', name: 'CONFIDENTIAL', color: '#FFD700', rank: 2},
    ];

    function refusal(serverErrorId: string, message: string) {
        return new ClientError('https://example.com', {
            message,
            server_error_id: serverErrorId,
            status_code: 409,
            url: '/api/v4/properties/groups/access_control/system/values',
        });
    }

    // Server level CONFIDENTIAL, banner on top and bottom, Channels row present.
    async function renderWithBanner(templateAfterSave: PropertyField) {
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [makePropertyField({attrs: {options: LEVELS}})],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [makeLinkedField({attrs: {actions: [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]}})],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()],
        });
        jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([makeSystemValue('linked_field1', 'lvl2')]);
        jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => (
            objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE ? templateAfterSave : makeLinkedField({attrs: patch.attrs})
        ));

        renderWithContext(<ClassificationMarkings/>, BASE_STATE);
        await screen.findByText('Classification levels');
        return userEvent.setup();
    }

    async function pickBannerLevel(user: ReturnType<typeof userEvent.setup>, name: string) {
        await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
        await user.click(await screen.findByText(name));
    }

    function systemFieldPatches() {
        return (Client4.patchPropertyField as jest.Mock).mock.calls.
            filter(([, objectType]) => objectType === CLASSIFICATIONS_SYSTEM_OBJECT_TYPE).
            map(([, , , patch]) => patch.attrs.actions);
    }

    test('should show the server message and restore the banner when lowering the server level is refused', async () => {
        const message = '3 values inside would be out of bounds after this change, for example on channel abc. Change those values first.';
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal('app.property_value.bounds_contained_values.app_error', message));

        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(message)).toBeInTheDocument();
        expect(screen.queryByText(/Cannot disable classification markings/)).not.toBeInTheDocument();

        // Disabled before the value write, then put back as it was.
        expect(systemFieldPatches()).toEqual([[], [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]]);
    });

    test('should keep Save enabled when turning the banner back on fails after the level write', async () => {
        const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => {
            if (objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE) {
                return makePropertyField({attrs: {options: LEVELS}});
            }
            if ((patch.attrs?.actions as string[]).length) {
                throw new Error('banner patch failed');
            }
            return makeLinkedField({attrs: patch.attrs});
        });

        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText('banner patch failed')).toBeInTheDocument();
        expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'lvl1');
        expect(systemFieldPatches()).toEqual([[], [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]]);
        expect(screen.getByText('Save').closest('button')).toBeEnabled();
    });

    // The save turns the banner off before the value write. Once the banner is
    // back on, turning it off in the draft is a change again.
    test('should keep Save enabled when turning the banner off after a refused level write put it back', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal('app.property_value.bounds_contained_values.app_error', 'refused'));

        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));
        await screen.findByText('refused');
        expect(systemFieldPatches()).toEqual([[], [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]]);

        await pickBannerLevel(user, 'CONFIDENTIAL');
        await user.click(screen.getByTestId('globalBannerEnabledfalse'));

        expect(screen.getByText('Save').closest('button')).toBeEnabled();
    });

    test('should keep Save enabled when turning the banner off after a step past its re-enable failed', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        jest.spyOn(Utils, 'fetchChannelClassificationField').mockRejectedValueOnce(new Error('channel lookup failed'));

        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));
        await screen.findByText('channel lookup failed');
        expect(systemFieldPatches()).toEqual([[], [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]]);

        await user.click(screen.getByTestId('globalBannerEnabledfalse'));

        expect(screen.getByText('Save').closest('button')).toBeEnabled();
    });

    // Deletes the stored level (CONFIDENTIAL) and adds a level named NEW, whose
    // ID is pending until the levels PATCH.
    async function replaceStoredLevelWithNewOne(user: ReturnType<typeof userEvent.setup>) {
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await user.click(screen.getByText('Add level'));
        const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
        await user.type(nameInputs[nameInputs.length - 1], 'NEW');
        await user.tab();
        await pickBannerLevel(user, 'NEW');
    }

    function templatePatchCallOrder() {
        const patchMock = Client4.patchPropertyField as jest.Mock;
        const index = patchMock.mock.calls.findIndex(([, objectType]) => objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE);
        return index === -1 ? undefined : patchMock.mock.invocationCallOrder[index];
    }

    test('should move the server level off a deleted level before the levels PATCH', async () => {
        const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);

        const user = await renderWithBanner(makePropertyField({attrs: {options: [LEVELS[0]]}}));
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        await waitFor(() => expect(systemFieldPatches()).toEqual([[], [DISPLAY_BANNER_TOP, DISPLAY_BANNER_BOTTOM]]));
        expect(saveUpsertSpy).toHaveBeenCalledTimes(1);
        expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'lvl1');
        expect(saveUpsertSpy.mock.invocationCallOrder[0]).toBeLessThan(templatePatchCallOrder()!);
    });

    test('should save nothing when moving the server level off a deleted level is refused', async () => {
        const message = '3 values inside would be out of bounds after this change, for example on channel abc. Change those values first.';
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal('app.property_value.bounds_contained_values.app_error', message));

        const user = await renderWithBanner(makePropertyField({attrs: {options: [LEVELS[0]]}}));
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await pickBannerLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(message)).toBeInTheDocument();
        expect(Client4.patchPropertyField).not.toHaveBeenCalled();
    });

    test('should write a new level after the levels PATCH that gives it an ID', async () => {
        const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);

        const user = await renderWithBanner(makePropertyField({attrs: {options: [LEVELS[0], {id: 'lvl3', name: 'NEW', color: '#000000', rank: 2}]}}));
        await replaceStoredLevelWithNewOne(user);
        await user.click(screen.getByText('Save'));

        await waitFor(() => expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'lvl3'));
        expect(saveUpsertSpy).toHaveBeenCalledTimes(1);
        expect(saveUpsertSpy.mock.invocationCallOrder[0]).toBeGreaterThan(templatePatchCallOrder()!);
    });

    test('should write a level from a newly applied preset after the levels PATCH that adds it', async () => {
        const saveUpsertSpy = jest.spyOn(Utils, 'saveUpsertSystemValue').mockResolvedValue([]);
        const ukLevels = presets.find((p) => p.id === 'uk')!.levels;

        const user = await renderWithBanner(makePropertyField({attrs: {options: ukLevels.map((l) => ({...l, id: `srv_${l.rank}`}))}}));
        await user.click(screen.getByText('Custom classification levels'));
        await user.click(screen.getByText('UK (GSCP)'));
        await user.click(screen.getByText('Change preset'));
        await waitFor(() => expect(screen.queryByText('Change classification preset?')).not.toBeInTheDocument());
        await pickBannerLevel(user, 'OFFICIAL-SENSITIVE');
        await user.click(screen.getByText('Save'));

        await waitFor(() => expect(saveUpsertSpy).toHaveBeenCalledWith('linked_field1', 'srv_2'));
        expect(saveUpsertSpy).toHaveBeenCalledTimes(1);
        expect(saveUpsertSpy.mock.invocationCallOrder[0]).toBeGreaterThan(templatePatchCallOrder()!);
    });

    test('should leave the banner off when the template save removed the stored level', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal('app.property_value.bounds_check_failed.app_error', "This value couldn't be checked against the field's rules."));

        const user = await renderWithBanner(makePropertyField({attrs: {options: [LEVELS[0], {id: 'lvl3', name: 'NEW', color: '#000000', rank: 2}]}}));
        await replaceStoredLevelWithNewOne(user);
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText("This value couldn't be checked against the field's rules.")).toBeInTheDocument();
        expect(systemFieldPatches()).toEqual([[]]);
    });

    test('should show the server message when reordering levels is refused', async () => {
        const message = 'Changing these ranks would put 2 stored values out of bounds, for example on channel abc. Change those values first.';
        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        (Client4.patchPropertyField as jest.Mock).mockRejectedValueOnce(refusal('app.property_field.option_ranks_stored_values.app_error', message));

        const nameInput = screen.getAllByRole('textbox', {name: /Classification level name/i})[0];
        await user.clear(nameInput);
        await user.type(nameInput, 'PUBLIC');
        await user.tab();
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(message)).toBeInTheDocument();
        expect(screen.queryByText(/Cannot disable classification markings/)).not.toBeInTheDocument();
    });

    test('should show the server message when deleting a level a rule compares against is refused', async () => {
        const message = '1 values of classification that other values are checked against hold the options being deleted, for example on system. Change those values, or remove the parent rule that compares against them, before deleting these options.';
        const user = await renderWithBanner(makePropertyField({attrs: {options: LEVELS}}));
        (Client4.patchPropertyField as jest.Mock).mockRejectedValueOnce(refusal('app.property_field.option_delete_container_values.app_error', message));

        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(message)).toBeInTheDocument();
    });
});

describe('Removing a level channels use', () => {
    beforeEach(resetPropertyFieldMocks);

    const template = makePropertyField({
        attrs: {
            options: [
                {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
                {id: 'lvl2', name: 'SECRET', color: '#C8102E', rank: 2},
            ],
        },
    });
    const requiredOn = {entities: {...BASE_STATE.entities, general: {config: {FeatureFlagChannelAttributes: 'true', FeatureFlagChannelAttributesRequired: 'true'}}}};

    async function renderPage(state: typeof BASE_STATE | typeof requiredOn, withChannelField = true) {
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [template],
            ...(withChannelField ? {[CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()]} : {}),
        });
        renderWithContext(<ClassificationMarkings/>, state);
        await screen.findByText('Classification levels');
        return userEvent.setup();
    }

    test('keeps a level channels use and shows the error on its row', async () => {
        const inUse = jest.spyOn(Client4, 'getPropertyFieldOptionsInUse').mockResolvedValue({option_ids: ['lvl1']});

        const user = await renderPage(requiredOn);
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);

        const error = await screen.findByTestId('optionInUseError-lvl1');
        expect(error).toHaveAttribute('role', 'alert');
        expect(error).toHaveTextContent("This option is applied to channels and can't be deleted.");
        expect(inUse).toHaveBeenCalledWith(ACCESS_CONTROL_PROPERTY_GROUP, 'template', 'field1', ['lvl1']);
        expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(2);
    });

    test('removes a level no channel uses', async () => {
        jest.spyOn(Client4, 'getPropertyFieldOptionsInUse').mockResolvedValue({option_ids: []});

        const user = await renderPage(requiredOn);
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);

        await waitFor(() => expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(1));
    });

    test('does not check when the feature flag is off or no channel field exists', async () => {
        const inUse = jest.spyOn(Client4, 'getPropertyFieldOptionsInUse');

        const user = await renderPage(BASE_STATE);
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);
        await waitFor(() => expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(1));
        expect(inUse).not.toHaveBeenCalled();
    });

    test('does not check when channels do not use the levels', async () => {
        const inUse = jest.spyOn(Client4, 'getPropertyFieldOptionsInUse');

        const user = await renderPage(requiredOn, false);
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);

        await waitFor(() => expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(1));
        expect(inUse).not.toHaveBeenCalled();
    });

    test('shows the save error and restores the levels when the save is refused for a level in use', async () => {
        jest.spyOn(Client4, 'getPropertyFieldOptionsInUse').mockResolvedValue({option_ids: []});
        jest.spyOn(Client4, 'patchPropertyField').mockRejectedValue(new ClientError('https://example.com', {
            message: 'in use',
            server_error_id: 'api.property_field.options.delete.in_use.app_error',
            status_code: 409,
            url: '/api/v4/properties/groups/access_control/template/fields/field1',
        }));

        const user = await renderPage(requiredOn);
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[0]);
        await waitFor(() => expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(1));
        await user.click(await screen.findByText('Save'));

        expect(await screen.findByText(/A level you removed is applied to channels and can't be deleted/)).toBeInTheDocument();
        expect(screen.queryByText(/Cannot disable classification markings/)).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getAllByRole('button', {name: /Delete level/i})).toHaveLength(2));
    });
});

function makePostLinkedField(overrides: Partial<PropertyField> = {}): PropertyField {
    return {
        id: 'post_field1',
        group_id: ACCESS_CONTROL_PROPERTY_GROUP,
        name: 'classification',
        type: 'rank',
        attrs: {},
        target_id: '',
        target_type: CLASSIFICATIONS_FIELD_TARGET_TYPE,
        object_type: CLASSIFICATIONS_POST_OBJECT_TYPE,
        linked_field_id: 'field1',
        create_at: 7000,
        update_at: 7000,
        delete_at: 0,
        created_by: 'user1',
        updated_by: 'user1',
        ...overrides,
    };
}

const POST_ATTRIBUTES_ON_STATE = {
    entities: {
        users: {currentUserId: MOCK_USER_ID},
        general: {
            config: {FeatureFlagPostAttributes: 'true'},
            license: {IsLicensed: 'true', SkuShortName: 'advanced'},
        },
    },
};

const POST_ATTRIBUTES_OFF_STATE = {
    entities: {
        users: {currentUserId: MOCK_USER_ID},
        general: {
            config: {FeatureFlagPostAttributes: 'false'},
            license: {IsLicensed: 'true', SkuShortName: 'advanced'},
        },
    },
};

describe('fetchPostLinkedFields', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should return only live post fields linked to the template', async () => {
        const mine = makePostLinkedField();
        const other = makePostLinkedField({id: 'other_template_post', linked_field_id: 'another_template'});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([mine, other]).
            mockResolvedValueOnce([]);

        await expect(fetchPostLinkedFields('field1')).resolves.toEqual([mine]);
        expect(Client4.getPropertyFields).toHaveBeenCalledWith(
            ACCESS_CONTROL_PROPERTY_GROUP,
            CLASSIFICATIONS_POST_OBJECT_TYPE,
            expect.objectContaining({targetType: CLASSIFICATIONS_FIELD_TARGET_TYPE, targetId: CLASSIFICATIONS_FIELD_TARGET_ID}),
        );
    });

    test('should skip deleted fields and unlinked fields named classification', async () => {
        const deleted = makePostLinkedField({id: 'deleted_post', delete_at: 9000});
        const unlinked = makePostLinkedField({id: 'unlinked_post', linked_field_id: undefined});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([deleted, unlinked]).
            mockResolvedValueOnce([]);

        await expect(fetchPostLinkedFields('field1')).resolves.toEqual([]);
    });

    test('should page through results with the last field as the cursor', async () => {
        const first = makePostLinkedField({id: 'p1', create_at: 100});
        const second = makePostLinkedField({id: 'p2', create_at: 200});
        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([first]).
            mockResolvedValueOnce([second]).
            mockResolvedValueOnce([]);

        await expect(fetchPostLinkedFields('field1')).resolves.toEqual([first, second]);
        expect((Client4.getPropertyFields as jest.Mock).mock.calls[1][2]).toMatchObject({cursorId: 'p1', cursorCreateAt: 100});
        expect((Client4.getPropertyFields as jest.Mock).mock.calls[2][2]).toMatchObject({cursorId: 'p2', cursorCreateAt: 200});
    });
});

describe('saveDeletePostLinkedField', () => {
    beforeEach(resetPropertyFieldMocks);

    test('should delete the field from the post object type of the access_control group', async () => {
        const spy = jest.spyOn(Client4, 'deletePropertyField').mockResolvedValue({status: 'OK'});
        await saveDeletePostLinkedField('post_field1');
        expect(spy).toHaveBeenCalledWith('access_control', 'post', 'post_field1');
    });
});

describe('ClassificationMarkings posts', () => {
    beforeEach(resetPropertyFieldMocks);

    const origError = console.error;
    beforeEach(() => {
        // The form resets through many batched setState calls once classification
        // is turned off or on.
        console.error = (...args: Parameters<typeof console.error>) => {
            if (typeof args[0] === 'string' && args[0].includes('not configured to support act')) {
                return;
            }
            origError(...args);
        };
    });
    afterEach(() => {
        console.error = origError;
    });

    function setupEnabled(postFields: PropertyField[], extra: Partial<Record<string, PropertyField[]>> = {}) {
        const field = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1}]},
        });
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [field],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [makeLinkedField({attrs: {actions: []}})],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [makeChannelLinkedField()],
            [CLASSIFICATIONS_POST_OBJECT_TYPE]: postFields,
            ...extra,
        });
        const deleted: Array<{objectType: string; id: string}> = [];
        jest.spyOn(Client4, 'deletePropertyField').mockImplementation(async (_group, objectType, id) => {
            deleted.push({objectType, id});
            return {status: 'OK'};
        });
        return deleted;
    }

    async function disableAndSave(state: Parameters<typeof renderWithContext>[1]) {
        renderWithContext(<ClassificationMarkings/>, state);
        await screen.findByText('Global Classification Indicators');
        const user = userEvent.setup();
        await act(async () => {
            await user.click(screen.getByTestId('classificationEnabledfalse'));
        });
        await act(async () => {
            await user.click(screen.getByText('Save'));
        });
        return user;
    }

    async function disableSaveAndConfirm(state: Parameters<typeof renderWithContext>[1]) {
        await confirmDisable(await disableAndSave(state));
    }

    test('should ask before disabling, and delete nothing on cancel', async () => {
        const deleted = setupEnabled([makePostLinkedField()]);

        await disableAndSave(POST_ATTRIBUTES_ON_STATE);

        expect(await screen.findByText('Turn off Classification Markings?')).toBeInTheDocument();
        expect(deleted).toEqual([]);

        await act(async () => {
            await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));
        });
        await waitFor(() => {
            expect(screen.queryByText('Turn off Classification Markings?')).not.toBeInTheDocument();
        });
        expect(deleted).toEqual([]);
        expect(Client4.deletePropertyField).not.toHaveBeenCalled();
    });

    test('should ask before disabling even when there is no post field', async () => {
        const deleted = setupEnabled([]);

        await disableAndSave(POST_ATTRIBUTES_ON_STATE);

        expect(await screen.findByText('Turn off Classification Markings?')).toBeInTheDocument();
        expect(deleted).toEqual([]);
    });

    test('should name only channels and posts in the prompt when there is no clearance field', async () => {
        setupEnabled([]);

        await disableAndSave(POST_ATTRIBUTES_ON_STATE);

        expect(await screen.findByText('This deletes the Classification attribute and every classification set on channels and posts. It cannot be undone from Mattermost.')).toBeInTheDocument();
        expect(screen.queryByText(/clearance/)).not.toBeInTheDocument();
    });

    test('should delete a post field before the channel field and the template when disabling', async () => {
        const deleted = setupEnabled([makePostLinkedField()]);

        await disableSaveAndConfirm(POST_ATTRIBUTES_ON_STATE);

        await waitFor(() => {
            expect(deleted.map((d) => d.id)).toContain('field1');
        });
        await act(async () => {});

        const ids = deleted.map((d) => d.id);
        expect(ids.indexOf('post_field1')).toBe(0);
        expect(ids.indexOf('post_field1')).toBeLessThan(ids.indexOf('channel_field1'));
        expect(ids.indexOf('channel_field1')).toBeLessThan(ids.indexOf('linked_field1'));
        expect(ids[ids.length - 1]).toBe('field1');
        expect(deleted[0].objectType).toBe(CLASSIFICATIONS_POST_OBJECT_TYPE);
    });

    test('should delete every post field linked to the template when disabling', async () => {
        const deleted = setupEnabled([
            makePostLinkedField({id: 'post_a'}),
            makePostLinkedField({id: 'post_b', create_at: 8000}),
        ]);

        await disableSaveAndConfirm(POST_ATTRIBUTES_ON_STATE);

        await waitFor(() => {
            expect(deleted.map((d) => d.id)).toContain('field1');
        });
        const ids = deleted.map((d) => d.id);
        expect(ids).toEqual(expect.arrayContaining(['post_a', 'post_b']));
        expect(ids.indexOf('post_a')).toBeLessThan(ids.indexOf('channel_field1'));
        expect(ids.indexOf('post_b')).toBeLessThan(ids.indexOf('channel_field1'));
        await act(async () => {});
    });

    test('should still delete a post field and the template when post attributes are off', async () => {
        const deleted = setupEnabled([makePostLinkedField()]);

        await disableSaveAndConfirm(POST_ATTRIBUTES_OFF_STATE);

        await waitFor(() => {
            expect(deleted.map((d) => d.id)).toContain('field1');
        });
        expect(deleted.map((d) => d.id)).toContain('post_field1');
        expect(deleted[0].id).toBe('post_field1');
        await act(async () => {});
    });

    test('should make the same deletes as before plus one post list when there is no post field', async () => {
        const deleted = setupEnabled([]);

        await disableSaveAndConfirm(POST_ATTRIBUTES_ON_STATE);

        await waitFor(() => {
            expect(deleted.map((d) => d.id)).toContain('field1');
        });
        await act(async () => {});

        expect(deleted.map((d) => d.id)).toEqual(['channel_field1', 'linked_field1', 'field1']);
        const postListCalls = (Client4.getPropertyFields as jest.Mock).mock.calls.filter(
            ([, objectType]) => objectType === CLASSIFICATIONS_POST_OBJECT_TYPE,
        );

        expect(postListCalls).toHaveLength(1);
    });

    test('should not create a post field when classification is turned on', async () => {
        mockFieldsByObjectType({});
        const createdTemplate = makePropertyField({
            attrs: {options: [{id: 'lvl1', name: 'NEW', color: '#007A33', rank: 1}]},
        });
        const createSpy = jest.spyOn(Client4, 'createPropertyField').
            mockResolvedValueOnce(createdTemplate).
            mockResolvedValueOnce(makeLinkedField({attrs: {actions: []}})).
            mockResolvedValueOnce(makeChannelLinkedField());

        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_ON_STATE);
        await screen.findByText('True');
        const user = userEvent.setup();
        await act(async () => {
            await user.click(screen.getByRole('radio', {name: /True/i}));
        });
        await act(async () => {
            await user.click(screen.getByText('Add level'));
        });
        await user.type(screen.getByRole('textbox', {name: /Classification level name/i}), 'NEW');
        await user.tab();
        await act(async () => {
            await user.click(screen.getByText('Save'));
        });

        await waitFor(() => {
            expect(createSpy).toHaveBeenCalledWith(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_CHANNEL_OBJECT_TYPE,
                expect.objectContaining({name: CLASSIFICATIONS_CHANNEL_FIELD_NAME}),
            );
        });
        await act(async () => {});

        expect(createSpy.mock.calls.filter(([, objectType]) => objectType === CLASSIFICATIONS_POST_OBJECT_TYPE)).toHaveLength(0);
    });

    test('should not create a post field when saving changed levels while enabled', async () => {
        setupEnabled([]);
        const createSpy = jest.spyOn(Client4, 'createPropertyField');
        const patchSpy = jest.spyOn(Client4, 'patchPropertyField').mockResolvedValue(makePropertyField());

        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_ON_STATE);
        await screen.findByText('Global Classification Indicators');
        const user = userEvent.setup();
        const nameInput = screen.getByRole('textbox', {name: /Classification level name/i});
        await user.clear(nameInput);
        await user.type(nameInput, 'RENAMED');
        await user.tab();
        await act(async () => {
            await user.click(screen.getByText('Save'));
        });

        await waitFor(() => {
            expect(patchSpy).toHaveBeenCalled();
        });
        await act(async () => {});

        expect(createSpy).not.toHaveBeenCalled();
    });

    test('should show the post attributes help line linking to the Classification attribute page when post attributes are on', async () => {
        setupEnabled([]);
        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_ON_STATE);
        await screen.findByText('Global Classification Indicators');

        const hint = screen.getByTestId('classificationPostsHint');
        expect(hint).toHaveTextContent('To let users classify individual posts, apply the Classification attribute to Posts in Attribute Management.');

        const link = within(hint).getByRole('link', {name: 'Attribute Management'});
        expect(link).toHaveAttribute('href', '/admin_console/system_attributes/manage_attributes/classification');

        await userEvent.click(link);
        expect(mockHistoryPush).toHaveBeenCalledWith('/admin_console/system_attributes/manage_attributes/classification');
    });

    test('should show the help line while classification is disabled', async () => {
        mockFieldsByObjectType({});
        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_ON_STATE);
        await screen.findByText('True');

        expect(screen.getByTestId('classificationPostsHint')).toBeInTheDocument();
    });

    test('should drop the link from the help line until classification is saved on', async () => {
        mockFieldsByObjectType({});
        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_ON_STATE);
        await screen.findByText('True');

        const hint = screen.getByTestId('classificationPostsHint');
        expect(hint).toHaveTextContent('Once Classification Markings is saved on, you can apply the Classification attribute to Posts in Attribute Management to let users classify individual posts.');
        expect(within(hint).queryByRole('link')).not.toBeInTheDocument();

        // Turning it on without saving leaves nothing to apply yet.
        await userEvent.click(screen.getByTestId('classificationEnabledtrue'));
        expect(within(screen.getByTestId('classificationPostsHint')).queryByRole('link')).not.toBeInTheDocument();
    });

    test('should hide the help line when post attributes are off', async () => {
        setupEnabled([]);
        renderWithContext(<ClassificationMarkings/>, POST_ATTRIBUTES_OFF_STATE);
        await screen.findByText('Global Classification Indicators');

        expect(screen.queryByTestId('classificationPostsHint')).not.toBeInTheDocument();
        expect(screen.queryByText(/classify individual posts/)).not.toBeInTheDocument();
    });
});

describe('Server level guards', () => {
    beforeEach(resetPropertyFieldMocks);

    const LEVELS = [
        {id: 'lvl1', name: 'UNCLASSIFIED', color: '#007A33', rank: 1},
        {id: 'lvl2', name: 'CONFIDENTIAL', color: '#FFD700', rank: 2},
    ];
    const AT_OR_BELOW_PARENT = [{operator: 'at_or_below', reference: 'parent'}];
    const RULES_STATE = {
        entities: {
            ...BASE_STATE.entities,
            general: {
                config: {FeatureFlagPropertyFieldPermissionsV3: 'true', FeatureFlagPropertyFieldBounds: 'true'},
                license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            },
        },
    };

    // Server level CONFIDENTIAL with the banner off, so "None" is offered.
    async function renderPage({channelField = makeChannelLinkedField({bounds: AT_OR_BELOW_PARENT}), state = RULES_STATE, levels = LEVELS}: {channelField?: PropertyField; state?: typeof BASE_STATE; levels?: typeof LEVELS} = {}) {
        mockFieldsByObjectType({
            [CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE]: [makePropertyField({attrs: {options: levels}})],
            [CLASSIFICATIONS_SYSTEM_OBJECT_TYPE]: [makeLinkedField({attrs: {actions: []}})],
            [CLASSIFICATIONS_CHANNEL_OBJECT_TYPE]: [channelField],
        });
        jest.spyOn(Client4, 'getSystemPropertyValues').mockResolvedValue([makeSystemValue('linked_field1', 'lvl2')]);
        jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => (
            objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE ? makePropertyField({attrs: {options: levels}}) : makeLinkedField({attrs: patch.attrs})
        ));

        renderWithContext(
            <>
                <ClassificationMarkings/>
                <ModalController/>
            </>,
            state,
        );
        await screen.findByText('Classification levels');
        return userEvent.setup();
    }

    async function pickLevel(user: ReturnType<typeof userEvent.setup>, name: string) {
        await user.click(screen.getByTestId('globalBannerLevel').querySelector('.DropDown__control')!);
        await user.click(await screen.findByText(name));
    }

    function refusal() {
        return new ClientError('https://example.com', {
            message: '2 values inside would be out of bounds after this change, for example on c1, c2. Change those values first.',
            server_error_id: 'app.property_value.bounds_contained_values.app_error',
            status_code: 409,
            url: '/api/v4/properties/groups/access_control/system/values',
        });
    }

    test('should list the channels above a refused server level', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 3, target_type_counts: {channel: 2, post: 1}, breaches: [], targets: null});

        const user = await renderPage();
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText('2 channels are above UNCLASSIFIED')).toBeInTheDocument();
        expect(screen.getByText('The server level can\'t be set to UNCLASSIFIED until those are lowered.')).toBeInTheDocument();
        expect(getBreaches).toHaveBeenCalledWith(ACCESS_CONTROL_PROPERTY_GROUP, {value: {field_id: 'linked_field1', target_type: 'system', target_id: 'system', value: 'lvl1'}}, 'channel', 0, 1);

        // The notice replaces the server's message, which says the same with raw IDs; a short line by Save says it failed.
        expect(screen.queryByText(/2 values inside would be out of bounds/)).not.toBeInTheDocument();
        expect(screen.getByText('The server level couldn\'t be saved. Lower the channels or posts above it first.')).toBeInTheDocument();

        // It describes the level that was refused, not one picked since.
        await pickLevel(user, 'CONFIDENTIAL');
        expect(screen.queryByText('2 channels are above UNCLASSIFIED')).not.toBeInTheDocument();
    });

    test('should drop the channels-above notice when the next Save starts', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValueOnce(refusal()).mockResolvedValue(undefined as never);
        jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 2, target_type_counts: {channel: 2}, breaches: [], targets: null});

        const user = await renderPage();
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));
        expect(await screen.findByText('2 channels are above UNCLASSIFIED')).toBeInTheDocument();

        await user.click(screen.getByText('Save'));

        await waitFor(() => expect(screen.queryByText('2 channels are above UNCLASSIFIED')).not.toBeInTheDocument());
        expect(Utils.saveUpsertSystemValue).toHaveBeenCalledTimes(2);
    });

    test('should list the channels above a level written before the levels PATCH', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 2, target_type_counts: {channel: 2}, breaches: [], targets: null});

        // Deleting the stored level (CONFIDENTIAL) moves the server level off it before the levels PATCH.
        const user = await renderPage();
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText('2 channels are above UNCLASSIFIED')).toBeInTheDocument();
        expect(getBreaches).toHaveBeenCalledWith(ACCESS_CONTROL_PROPERTY_GROUP, {value: {field_id: 'linked_field1', target_type: 'system', target_id: 'system', value: 'lvl1'}}, 'channel', 0, 1);
        expect(Client4.patchPropertyField).not.toHaveBeenCalled();
    });

    // A breach on c1 at the stored level CONFIDENTIAL (lvl2), deleted in the draft.
    function breachAtDeletedLevel() {
        return jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({
            total_count: 1,
            target_type_counts: {channel: 1},
            breaches: [{field_id: 'channel_field1', target_type: 'channel', target_id: 'c1', value: 'lvl2'}],
            targets: {c1: {name: 'ops', display_name: 'Ops', type: 'P', team_id: 't1', team_display_name: 'Team One'}},
        } as never);
    }

    test('should name a level deleted only in the draft in the channels-above list', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        breachAtDeletedLevel();

        // The refused write stops the save before the levels PATCH, so CONFIDENTIAL is still on the server.
        const user = await renderPage();
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));
        await user.click(await screen.findByRole('button', {name: 'Review channels'}));

        const modal = await screen.findByRole('dialog');
        expect(await within(modal).findByText('Ops')).toBeInTheDocument();
        expect(within(modal).getByText('CONFIDENTIAL')).toBeInTheDocument();
        expect(within(modal).queryByText('Deleted level')).not.toBeInTheDocument();
    });

    test('should name a level renamed only in the draft by its stored name in the channels-above list', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({
            total_count: 1,
            target_type_counts: {channel: 1},
            breaches: [{field_id: 'channel_field1', target_type: 'channel', target_id: 'c1', value: 'lvl3'}],
            targets: {c1: {name: 'ops', display_name: 'Ops', type: 'P', team_id: 't1', team_display_name: 'Team One'}},
        } as never);

        // The refused write stops the save before the levels PATCH, so SECRET keeps its stored name.
        const user = await renderPage({levels: [...LEVELS, {id: 'lvl3', name: 'SECRET', color: '#C8102E', rank: 3}]});
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        const secretInput = screen.getAllByRole('textbox', {name: /Classification level name/i})[1];
        await user.clear(secretInput);
        await user.type(secretInput, 'RESTRICTED');
        await user.tab();
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));
        await user.click(await screen.findByRole('button', {name: 'Review channels'}));

        const modal = await screen.findByRole('dialog');
        expect(await within(modal).findByText('Ops')).toBeInTheDocument();
        expect(within(modal).getByText('SECRET')).toBeInTheDocument();
        expect(within(modal).queryByText('RESTRICTED')).not.toBeInTheDocument();
    });

    test('should call a level the levels PATCH deleted a deleted level in the channels-above list', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        breachAtDeletedLevel();

        // NEW isn't on the server yet, so its write waits for the levels PATCH, which deletes CONFIDENTIAL.
        const user = await renderPage();
        jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => (
            objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE ? makePropertyField({attrs: {options: [LEVELS[0], {id: 'lvl3', name: 'NEW', color: '#000000', rank: 2}]}}) : makeLinkedField({attrs: patch.attrs})
        ));
        await user.click(screen.getAllByRole('button', {name: /Delete level/i})[1]);
        await user.click(screen.getByText('Add level'));
        const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
        await user.type(nameInputs[nameInputs.length - 1], 'NEW');
        await user.tab();
        await pickLevel(user, 'NEW');
        await user.click(screen.getByText('Save'));
        await user.click(await screen.findByRole('button', {name: 'Review channels'}));

        const modal = await screen.findByRole('dialog');
        expect(await within(modal).findByText('Ops')).toBeInTheDocument();
        expect(within(modal).getByText('Deleted level')).toBeInTheDocument();
    });

    test('should list the channels above a level added in the same save', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 2, target_type_counts: {channel: 2}, breaches: [], targets: null});

        const user = await renderPage();
        const savedLevels = [...LEVELS, {id: 'lvl3', name: 'NEW', color: '#000000', rank: 3}];
        jest.spyOn(Client4, 'patchPropertyField').mockImplementation(async (_group, objectType, _id, patch) => (
            objectType === CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE ? makePropertyField({attrs: {options: savedLevels}}) : makeLinkedField({attrs: patch.attrs})
        ));
        await user.click(screen.getByText('Add level'));
        const nameInputs = screen.getAllByRole('textbox', {name: /Classification level name/i});
        await user.type(nameInputs[nameInputs.length - 1], 'NEW');
        await user.tab();
        await pickLevel(user, 'NEW');
        await user.click(screen.getByText('Save'));

        // The read asks about the ID the server gave the level; the notice stays
        // under the dropdown, which still holds the level's draft ID.
        expect(await screen.findByText('2 channels are above NEW')).toBeInTheDocument();
        expect(getBreaches).toHaveBeenCalledWith(ACCESS_CONTROL_PROPERTY_GROUP, {value: {field_id: 'linked_field1', target_type: 'system', target_id: 'system', value: 'lvl3'}}, 'channel', 0, 1);
    });

    test('should show the server message when no channel or post is above the level', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        jest.spyOn(Client4, 'getPropertyBoundsBreaches').mockResolvedValue({total_count: 2, target_type_counts: {user: 2}, breaches: [], targets: null});

        const user = await renderPage();
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(/2 values inside would be out of bounds/)).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Review channels'})).not.toBeInTheDocument();
    });

    test('should show only the server message with value rules off', async () => {
        jest.spyOn(Utils, 'saveUpsertSystemValue').mockRejectedValue(refusal());
        const getBreaches = jest.spyOn(Client4, 'getPropertyBoundsBreaches');

        const user = await renderPage({state: BASE_STATE});
        await pickLevel(user, 'UNCLASSIFIED');
        await user.click(screen.getByText('Save'));

        expect(await screen.findByText(/2 values inside would be out of bounds/)).toBeInTheDocument();
        expect(getBreaches).not.toHaveBeenCalled();
    });

    test('should say whether channels are capped at the server level', async () => {
        await renderPage();
        expect(screen.getByText(/Channels can't be marked above this level\./)).toBeInTheDocument();
    });

    test('should say how to cap channels when they are not', async () => {
        await renderPage({channelField: makeChannelLinkedField()});
        expect(screen.getByText(/Channels can be marked above it: to stop that, set a Limit on Channels/)).toBeInTheDocument();
    });

    test('should keep the neutral help text for a custom channel limit', async () => {
        await renderPage({channelField: makeChannelLinkedField({bounds: [{operator: 'at_or_above', reference: 'parent'}]})});
        expect(screen.getByText(/When Channels has a limit set, channels can't be marked above this level\./)).toBeInTheDocument();
    });

    test('should keep the neutral help text while no server level is picked', async () => {
        const user = await renderPage({channelField: makeChannelLinkedField()});
        await pickLevel(user, 'None');
        expect(screen.getByText(/When Channels has a limit set, channels can't be marked above this level\./)).toBeInTheDocument();
    });

    // Turning Markings on creates the channel field, with the limit only under Enterprise Advanced.
    async function turnOnMarkings(state: typeof RULES_STATE) {
        mockFieldsByObjectType({});
        renderWithContext(<ClassificationMarkings/>, state);
        await screen.findByText('True');
        const user = userEvent.setup();
        await user.click(screen.getByRole('radio', {name: /True/i}));
        await user.click(screen.getByText('Add level'));
        await user.type(screen.getByRole('textbox', {name: /Classification level name/i}), 'NEW');
        await user.tab();
        await pickLevel(user, 'NEW');
    }

    test('should say channels will be capped while Classification Markings is being turned on', async () => {
        await turnOnMarkings(RULES_STATE);
        expect(await screen.findByText(/Channels can't be marked above this level\./)).toBeInTheDocument();
    });

    test('should say channels won\'t be capped while Classification Markings is being turned on without Enterprise Advanced', async () => {
        await turnOnMarkings({
            ...RULES_STATE,
            entities: {...RULES_STATE.entities, general: {...RULES_STATE.entities.general, license: {IsLicensed: 'false', SkuShortName: ''}}},
        });
        expect(await screen.findByText(/Channels can be marked above it: to stop that, set a Limit on Channels/)).toBeInTheDocument();
    });

    test('should keep the help text as it was with value rules off', async () => {
        await renderPage({state: BASE_STATE});
        expect(screen.getByText(/When Channels has a limit set, channels can't be marked above this level\./)).toBeInTheDocument();
    });

    test('should ask before clearing the server level while channels are capped', async () => {
        const user = await renderPage();

        await pickLevel(user, 'None');
        expect(await screen.findByText('Clear the server classification level?')).toBeInTheDocument();
        await user.click(screen.getByRole('button', {name: 'Cancel'}));
        await waitFor(() => expect(screen.queryByText('Clear the server classification level?')).not.toBeInTheDocument());
        expect(screen.getByTestId('globalBannerLevel')).toHaveTextContent('CONFIDENTIAL');

        await pickLevel(user, 'None');
        await user.click(await screen.findByRole('button', {name: 'Clear level'}));
        await waitFor(() => expect(screen.getByTestId('globalBannerLevel')).toHaveTextContent('None'));
    });

    test('should clear the server level without asking while channels are not capped', async () => {
        const user = await renderPage({channelField: makeChannelLinkedField()});

        await pickLevel(user, 'None');

        expect(screen.getByTestId('globalBannerLevel')).toHaveTextContent('None');
        expect(screen.queryByText('Clear the server classification level?')).not.toBeInTheDocument();
    });
});
