// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {PropertyField, PropertyValue} from '@mattermost/types/properties';
import type {GlobalState} from '@mattermost/types/store';

import {fetchPropertyFields, fetchPropertyValues, fetchSystemPropertyValues, patchPropertyField, patchPropertyValues} from 'mattermost-redux/actions/properties';
import {Client4} from 'mattermost-redux/client';

import TestHelper from 'packages/mattermost-redux/test/test_helper';
import configureStore from 'packages/mattermost-redux/test/test_store';

const GROUP = 'session_attributes';
const OBJECT_TYPE = 'session';

function makeField(id: string, attrs: Record<string, unknown>): PropertyField {
    return {
        id,
        name: id,
        type: 'text',
        group_id: GROUP,
        create_at: 1736541716295,
        update_at: 0,
        delete_at: 0,
        object_type: OBJECT_TYPE,
        attrs,
    } as unknown as PropertyField;
}

describe('Actions.patchPropertyField', () => {
    const store = configureStore();

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('patches the field and upserts the response into the store', async () => {
        const updated = makeField('field-1', {enabled: true, ttl_seconds: 3600, grace_period_seconds: 60});

        nock(Client4.getBaseRoute()).
            patch(`/properties/groups/${GROUP}/${OBJECT_TYPE}/fields/field-1`).
            reply(200, updated);

        const result = await store.dispatch(patchPropertyField(GROUP, OBJECT_TYPE, 'field-1', {attrs: {ttl_seconds: 3600}}));

        expect(result.data).toEqual(updated);

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byId['field-1']).toEqual(updated);
    });

    it('returns an error and does not upsert when the patch fails', async () => {
        nock(Client4.getBaseRoute()).
            patch(`/properties/groups/${GROUP}/${OBJECT_TYPE}/fields/field-missing`).
            reply(403, {message: 'forbidden'});

        const result = await store.dispatch(patchPropertyField(GROUP, OBJECT_TYPE, 'field-missing', {attrs: {enabled: false}}));

        expect(result.error).toBeDefined();

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byId['field-missing']).toBeUndefined();
    });
});

describe('Actions.fetchPropertyFields', () => {
    const TARGET_TYPE = 'system';

    // The server keys fields under a real group UUID that differs from the group
    // NAME the caller passes; the action exposes the name -> group mapping so
    // consumers can resolve that id.
    const GROUP_UUID = 'realgroupuuid000000000001x';

    const getPropertyFields = jest.spyOn(Client4, 'getPropertyFields');

    beforeEach(() => {
        getPropertyFields.mockReset();
    });

    afterAll(() => {
        getPropertyFields.mockRestore();
    });

    it('dispatches the group name -> uuid mapping keyed off the fetched fields', async () => {
        const store = configureStore();
        const field = makeField('field-1', {enabled: true});
        field.group_id = GROUP_UUID;

        getPropertyFields.mockResolvedValueOnce([field]).mockResolvedValue([]);

        const result = await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        expect(result.data).toEqual([field]);

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.groups.byName[GROUP]).toEqual({id: GROUP_UUID, name: GROUP});
        expect(state.entities.properties.groups.byId[GROUP_UUID]).toEqual({id: GROUP_UUID, name: GROUP});
    });

    it('does not dispatch a group mapping when no fields are returned', async () => {
        const store = configureStore();
        getPropertyFields.mockResolvedValue([]);

        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.groups.byName[GROUP]).toBeUndefined();
    });

    it('clears a previously-cached scope when a subsequent fetch returns nothing', async () => {
        const store = configureStore();
        const field = makeField('field-1', {enabled: true});
        field.group_id = GROUP_UUID;

        getPropertyFields.mockResolvedValueOnce([field]).mockResolvedValueOnce([]);
        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        let state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byObjectType[OBJECT_TYPE]?.[GROUP_UUID]?.['field-1']).toEqual(field);

        // The field was deleted server-side; a directory-mode refetch no longer returns it.
        getPropertyFields.mockResolvedValue([]);
        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byObjectType[OBJECT_TYPE]?.[GROUP_UUID]).toBeUndefined();
        expect(state.entities.properties.fields.byId['field-1']).toBeUndefined();
    });

    it('ignores a stale scope-replace dispatch from an older, out-of-order fetch', async () => {
        const store = configureStore();
        const field = makeField('field-1', {enabled: true});
        field.group_id = GROUP_UUID;

        // Seed the store as if an earlier fetch already cached this field for the scope.
        getPropertyFields.mockResolvedValueOnce([field]).mockResolvedValueOnce([]);
        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        let resolveOlderPage: (fields: PropertyField[]) => void = () => {};

        getPropertyFields.
            mockImplementationOnce(() => new Promise((resolve) => {
                resolveOlderPage = resolve;
            })).
            mockResolvedValueOnce([]). // newer fetch's only page: the field is gone
            mockResolvedValueOnce([]); // older fetch's terminating (empty) page

        // Start an older fetch (still in flight) before a newer one for the same scope.
        const olderFetch = store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));
        const newerFetch = store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        // The newer fetch resolves first, discovering the field was deleted server-side.
        await newerFetch;

        let state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byObjectType[OBJECT_TYPE]?.[GROUP_UUID]).toBeUndefined();

        // The older fetch resolves after, with its stale (pre-deletion) result. Its
        // scope-replace must be ignored, not resurrect the field the newer fetch cleared.
        resolveOlderPage([field]);
        await olderFetch;

        state = store.getState() as GlobalState;
        expect(state.entities.properties.fields.byObjectType[OBJECT_TYPE]?.[GROUP_UUID]).toBeUndefined();
    });

    it('carries a superseded fetch\'s scope replace into the merging fetch that superseded it', async () => {
        const store = configureStore();
        const kept = makeField('field-a', {enabled: true});
        kept.group_id = GROUP_UUID;
        const deleted = makeField('field-x', {enabled: true});
        deleted.group_id = GROUP_UUID;

        getPropertyFields.mockResolvedValueOnce([kept, deleted]).mockResolvedValueOnce([]);
        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));

        let resolveReplacingPage: (fields: PropertyField[]) => void = () => {};

        getPropertyFields.
            mockImplementationOnce(() => new Promise((resolve) => {
                resolveReplacingPage = resolve;
            })).
            mockResolvedValueOnce([kept]). // merging fetch's only page: field-x is gone
            mockResolvedValueOnce([]). // merging fetch's terminating page
            mockResolvedValueOnce([]); // replacing fetch's terminating page

        const replacingFetch = store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}));
        await store.dispatch(fetchPropertyFields(GROUP, OBJECT_TYPE, {targetType: TARGET_TYPE}, {replaceScope: false}));

        resolveReplacingPage([kept]);
        await replacingFetch;

        const state = store.getState() as GlobalState;
        expect(Object.keys(state.entities.properties.fields.byObjectType[OBJECT_TYPE]?.[GROUP_UUID] ?? {})).toEqual(['field-a']);
        expect(state.entities.properties.fields.byId['field-x']).toBeUndefined();
    });
});

describe('Actions.patchPropertyValues', () => {
    const TARGET_ID = 'post-1';
    const VALUES_GROUP = 'access_control';
    const VALUES_OBJECT_TYPE = 'post';
    const GROUP_UUID = 'realgroupuuid000000000002x';
    const ROUTE = `/properties/groups/${VALUES_GROUP}/${VALUES_OBJECT_TYPE}/values/${TARGET_ID}`;

    function makeValue(fieldId: string, value: unknown, updateAt = 1): PropertyValue<unknown> {
        return {
            id: `value-${fieldId}`,
            target_id: TARGET_ID,
            target_type: 'post',
            group_id: GROUP_UUID,
            field_id: fieldId,
            value,
            create_at: 1,
            update_at: updateAt,
            delete_at: 0,
            created_by: 'user-1',
            updated_by: 'user-1',
        } as PropertyValue<unknown>;
    }

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    afterEach(() => {
        nock.cleanAll();
    });

    it('sends the items on the values route and merges the response into the slice', async () => {
        const store = configureStore();
        const returned = makeValue('field-1', 'opt_b', 2);

        // Matched on the body as well as the route: the server contracts on a
        // bare JSON array of patch items, and a spy on the client method would
        // not notice either of those changing.
        nock(Client4.getBaseRoute()).
            patch(ROUTE, [{field_id: 'field-1', value: 'opt_b'}]).
            reply(200, [returned]);

        const result = await store.dispatch(patchPropertyValues(
            VALUES_GROUP,
            VALUES_OBJECT_TYPE,
            TARGET_ID,
            [{field_id: 'field-1', value: 'opt_b'}],
        ));

        expect(result.data).toEqual([returned]);

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId[TARGET_ID]['field-1']).toEqual(returned);
    });

    it('merges rather than replaces, so a write to one field leaves the others alone', async () => {
        const store = configureStore();
        const first = makeValue('field-1', 'opt_a');
        const second = makeValue('field-2', 'kept');

        nock(Client4.getBaseRoute()).patch(ROUTE).reply(200, [first, second]);
        await store.dispatch(patchPropertyValues(VALUES_GROUP, VALUES_OBJECT_TYPE, TARGET_ID, [
            {field_id: 'field-1', value: 'opt_a'},
            {field_id: 'field-2', value: 'kept'},
        ]));

        nock(Client4.getBaseRoute()).patch(ROUTE).reply(200, [makeValue('field-1', 'opt_b', 2)]);
        await store.dispatch(patchPropertyValues(VALUES_GROUP, VALUES_OBJECT_TYPE, TARGET_ID, [
            {field_id: 'field-1', value: 'opt_b'},
        ]));

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId[TARGET_ID]['field-1'].value).toBe('opt_b');
        expect(state.entities.properties.values.byTargetId[TARGET_ID]['field-2']).toEqual(second);
    });

    it('returns the error and dispatches nothing when the write is rejected', async () => {
        const store = configureStore();

        nock(Client4.getBaseRoute()).patch(ROUTE).reply(403, {
            id: 'api.context.permissions.app_error',
            message: 'forbidden',
            status_code: 403,
        });

        const result = await store.dispatch(patchPropertyValues(
            VALUES_GROUP,
            VALUES_OBJECT_TYPE,
            TARGET_ID,
            [{field_id: 'field-1', value: 'opt_b'}],
        ));

        expect(result.error).toBeDefined();
        expect(result.error).toHaveProperty('status_code', 403);

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId[TARGET_ID]).toBeUndefined();
    });
});

describe('Actions.fetchPropertyValues', () => {
    const TARGET = 'channel-1';
    const ROUTE = `/properties/groups/${GROUP}/${OBJECT_TYPE}/values/${TARGET}`;

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('stores the values and marks the target loaded', async () => {
        const store = configureStore();
        const value = {id: 'v1', target_id: TARGET, field_id: 'field-1', value: 'a', update_at: 1, delete_at: 0};

        nock(Client4.getBaseRoute()).get(ROUTE).query({per_page: 200}).reply(200, [value]);

        await store.dispatch(fetchPropertyValues(GROUP, OBJECT_TYPE, TARGET));

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId[TARGET]['field-1']).toMatchObject({id: 'v1'});
        expect(state.entities.properties.loadedValueTargets[TARGET]).toBe(true);
    });

    it('marks the target loaded for an empty list', async () => {
        const store = configureStore();

        nock(Client4.getBaseRoute()).get(ROUTE).query({per_page: 200}).reply(200, []);

        await store.dispatch(fetchPropertyValues(GROUP, OBJECT_TYPE, TARGET));

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId[TARGET]).toBeUndefined();
        expect(state.entities.properties.loadedValueTargets[TARGET]).toBe(true);
    });

    it('does not mark the target loaded when the fetch fails', async () => {
        const store = configureStore();

        nock(Client4.getBaseRoute()).get(ROUTE).query({per_page: 200}).reply(500, {message: 'boom'});

        await expect(store.dispatch(fetchPropertyValues(GROUP, OBJECT_TYPE, TARGET))).rejects.toBeDefined();

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.loadedValueTargets[TARGET]).toBeUndefined();
    });
});

describe('Actions.fetchSystemPropertyValues', () => {
    const ROUTE = `/properties/groups/${GROUP}/system/values`;

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('marks the system target loaded for an empty list', async () => {
        const store = configureStore();

        nock(Client4.getBaseRoute()).get(ROUTE).query({per_page: 200}).reply(200, []);

        await store.dispatch(fetchSystemPropertyValues(GROUP));

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.values.byTargetId.system).toBeUndefined();
        expect(state.entities.properties.loadedValueTargets.system).toBe(true);
    });

    it('does not mark the system target loaded when the fetch fails', async () => {
        const store = configureStore();

        nock(Client4.getBaseRoute()).get(ROUTE).query({per_page: 200}).reply(500, {message: 'boom'});

        await expect(store.dispatch(fetchSystemPropertyValues(GROUP))).rejects.toBeDefined();

        const state = store.getState() as GlobalState;
        expect(state.entities.properties.loadedValueTargets.system).toBeUndefined();
    });
});
