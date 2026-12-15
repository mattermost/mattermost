// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {WebSocketMessage, WebSocketMessages} from '@mattermost/client';
import {WebSocketEvents} from '@mattermost/client';
import type {PropertyField} from '@mattermost/types/properties';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import type {GlobalState} from '@mattermost/types/store';
import type {DeepPartial} from '@mattermost/types/utilities';

import {PropertyTypes} from 'mattermost-redux/action_types';
import {getCustomProfileAttributeFields} from 'mattermost-redux/actions/general';
import {fetchPropertyFields} from 'mattermost-redux/actions/properties';
import {Client4} from 'mattermost-redux/client';
import {Permissions} from 'mattermost-redux/constants';
import {getCustomProfileAttributes} from 'mattermost-redux/selectors/entities/general';
import {getPropertyFieldById} from 'mattermost-redux/selectors/entities/properties';

import {handlePropertyFieldCreatedOrUpdated, handlePropertyFieldDeleted} from 'actions/websocket_actions';
import realConfigureStore from 'store';

import {subscribeToAttributeFieldChanges} from 'components/admin_console/global_attributes/listing_events';
import {clearGraphOptionNameCache, commitGraphOptionNames, getGraphOptionNames} from 'components/property_fields/graph/use_graph_option_names';

import mockStore from 'tests/test_store';

jest.mock('mattermost-redux/actions/properties', () => ({
    fetchPropertyFields: jest.fn(() => ({type: ''})),
}));

jest.mock('mattermost-redux/actions/general', () => ({
    ...jest.requireActual('mattermost-redux/actions/general'),
    getCustomProfileAttributeFields: jest.fn(() => ({type: ''})),
}));

// A field refetch waits out a random delay. Flushing it after every test keeps
// a scope still pending from swallowing the next test's refetch.
beforeEach(() => {
    jest.useFakeTimers();
});

afterEach(() => {
    jest.runOnlyPendingTimers();
    jest.clearAllMocks();
    jest.useRealTimers();
});

const CHANNEL_ID = 'channel_id_1';
const FIELD_ID = 'field_id_1';
const GROUP_ID = 'group_id_1';
const GROUP_NAME = 'group_name_1';

const CACHED_OPTIONS = [{id: 'option_id_1', name: 'AURORA'}];

function storedField(overrides: Record<string, unknown> = {}): PropertyField {
    return {
        id: FIELD_ID,
        group_id: GROUP_ID,
        name: 'Classification',
        type: 'select',
        attrs: {options: CACHED_OPTIONS, options_count: 1},
        target_id: CHANNEL_ID,
        target_type: 'channel',
        object_type: 'channel',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        ...overrides,
    } as PropertyField;
}

function dispatchEvent(field: Record<string, unknown>, {cachedField, cachedGroup = true, config = {}}: {cachedField?: PropertyField; cachedGroup?: boolean; config?: Record<string, string>} = {}) {
    const store = mockStore({
        entities: {
            general: {config, license: {}},
            properties: {
                fields: {
                    byId: cachedField ? {[FIELD_ID]: cachedField} : {},
                    byObjectType: {},
                },
                values: {byTargetId: {}, byFieldId: {}},
                groups: {
                    byId: cachedGroup ? {[GROUP_ID]: {id: GROUP_ID, name: GROUP_NAME}} : {},
                    byName: {},
                },
            },
            channelCategories: {byId: {}, orderByTeam: {}},
        },
    });

    const msg = {
        event: 'property_field_updated',
        data: {property_field: JSON.stringify(field), object_type: 'channel'},
        broadcast: {omit_users: null, user_id: '', channel_id: CHANNEL_ID, team_id: ''},
        seq: 1,
    };

    store.dispatch(handlePropertyFieldCreatedOrUpdated(msg as any) as any);
    return store.getActions().flatMap((action: any) => (Array.isArray(action) ? action : [action]));
}

function receivedField(actions: any[]): any {
    return actions.find((a) => a.type === PropertyTypes.RECEIVED_PROPERTY_FIELDS)?.data.fields[0];
}

describe('property_field_updated withheld option lists', () => {
    afterEach(() => {
        jest.clearAllMocks();
    });

    test('a withheld field keeps the cached options and triggers a refetch', () => {
        const eventField = storedField({attrs: {options_omitted: true}});
        const actions = dispatchEvent(eventField, {cachedField: storedField()});

        expect(receivedField(actions).attrs.options).toEqual(CACHED_OPTIONS);
        expect(receivedField(actions).attrs.options_count).toBe(1);
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'channel', targetId: CHANNEL_ID}, {replaceScope: false});
    });

    test('an unmarked field is stored as received and triggers no refetch', () => {
        // No options_omitted marker: a genuinely option-less field is
        // indistinguishable from a withheld one without it, so the handler
        // keys on the marker alone.
        const eventField = storedField({attrs: {}});
        const actions = dispatchEvent(eventField, {cachedField: storedField()});

        expect(receivedField(actions).attrs.options).toBeUndefined();
        jest.runAllTimers();
        expect(fetchPropertyFields).not.toHaveBeenCalled();
    });

    test('a withheld field with nothing cached is stored as received, refetch still fires', () => {
        const eventField = storedField({attrs: {options_omitted: true}});
        const actions = dispatchEvent(eventField);

        expect(receivedField(actions).attrs.options).toBeUndefined();
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'channel', targetId: CHANNEL_ID}, {replaceScope: false});
    });

    test('a withheld field whose group is unknown triggers no refetch', () => {
        const eventField = storedField({attrs: {options_omitted: true}});
        const actions = dispatchEvent(eventField, {cachedField: storedField(), cachedGroup: false});

        expect(receivedField(actions).attrs.options).toEqual(CACHED_OPTIONS);
        jest.runAllTimers();
        expect(fetchPropertyFields).not.toHaveBeenCalled();
    });

    test("a withheld field still applies the event's other changes", () => {
        const eventField = storedField({name: 'Renamed', attrs: {options_omitted: true}});
        const actions = dispatchEvent(eventField, {cachedField: storedField()});

        expect(receivedField(actions).name).toBe('Renamed');
        expect(receivedField(actions).attrs.options).toEqual(CACHED_OPTIONS);
    });
});

describe('property_field_updated value rules', () => {
    const BOUNDS = [{operator: 'at_or_below', reference: 'parent'}];

    afterEach(() => {
        jest.clearAllMocks();
    });

    test('a field cached with value rules keeps them and triggers a refetch', () => {
        const eventField = storedField({name: 'Renamed'});
        const actions = dispatchEvent(eventField, {cachedField: storedField({bounds: BOUNDS, mutability: 'set_on_create'})});

        expect(receivedField(actions).name).toBe('Renamed');
        expect(receivedField(actions).bounds).toEqual(BOUNDS);
        expect(receivedField(actions).mutability).toBe('set_on_create');
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'channel', targetId: CHANNEL_ID}, {replaceScope: false});
    });

    test('a field cached without value rules is stored as received and triggers no refetch', () => {
        const actions = dispatchEvent(storedField(), {cachedField: storedField()});

        expect(receivedField(actions)).not.toHaveProperty('bounds');
        expect(receivedField(actions)).not.toHaveProperty('mutability');
        jest.runAllTimers();
        expect(fetchPropertyFields).not.toHaveBeenCalled();
    });

    test('a channel field cached without value rules is refetched while permissions v3 is on', () => {
        const v3 = {FeatureFlagPropertyFieldPermissionsV3: 'true'};
        dispatchEvent(storedField({name: 'Renamed'}), {cachedField: storedField(), config: v3});
        dispatchEvent(storedField({name: 'Renamed again'}), {cachedField: storedField(), config: v3});

        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'channel', targetId: CHANNEL_ID}, {replaceScope: false});
    });

    test('with permissions v3 on, an uncached channel field is refetched for its rules', () => {
        const v3 = {FeatureFlagPropertyFieldPermissionsV3: 'true'};
        dispatchEvent(storedField({target_type: 'system', target_id: ''}), {config: v3});

        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'system', targetId: ''}, {replaceScope: false});
    });

    test('with permissions v3 on, a user-object field is not refetched for its rules', () => {
        const v3 = {FeatureFlagPropertyFieldPermissionsV3: 'true'};
        dispatchEvent(storedField({object_type: 'user', target_type: 'system', target_id: ''}), {cachedField: storedField({object_type: 'user', target_type: 'system', target_id: ''}), config: v3});

        jest.runAllTimers();
        expect(fetchPropertyFields).not.toHaveBeenCalled();
    });

    test('an event carrying value rules replaces the cached ones', () => {
        const actions = dispatchEvent(storedField({mutability: 'write_once'}), {cachedField: storedField({bounds: BOUNDS, mutability: 'set_on_create'})});

        expect(receivedField(actions)).not.toHaveProperty('bounds');
        expect(receivedField(actions).mutability).toBe('write_once');
        jest.runAllTimers();
        expect(fetchPropertyFields).not.toHaveBeenCalled();
    });

    test('a field with withheld options and value rules is refetched once', () => {
        const eventField = storedField({attrs: {options_omitted: true}});
        const actions = dispatchEvent(eventField, {cachedField: storedField({bounds: BOUNDS})});

        expect(receivedField(actions).attrs.options).toEqual(CACHED_OPTIONS);
        expect(receivedField(actions).bounds).toEqual(BOUNDS);
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);
    });
});

describe('property_field_updated refetch timing', () => {
    const SCOPE = {targetType: 'channel', targetId: CHANNEL_ID};

    test('the refetch waits for a delay', () => {
        dispatchEvent(storedField({attrs: {options_omitted: true}}), {cachedField: storedField()});

        jest.advanceTimersByTime(999);
        expect(fetchPropertyFields).not.toHaveBeenCalled();

        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', SCOPE, {replaceScope: false});
    });

    test('events for one scope inside the delay give one refetch', () => {
        dispatchEvent(storedField({attrs: {options_omitted: true}}), {cachedField: storedField()});
        dispatchEvent(storedField({name: 'Renamed'}), {cachedField: storedField({mutability: 'write_once'})});

        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(1);

        dispatchEvent(storedField({attrs: {options_omitted: true}}), {cachedField: storedField()});
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(2);
    });

    test('events for different scopes each refetch', () => {
        dispatchEvent(storedField({attrs: {options_omitted: true}}), {cachedField: storedField()});
        dispatchEvent(storedField({target_id: 'channel_id_2', attrs: {options_omitted: true}}), {cachedField: storedField()});

        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(2);
        expect(fetchPropertyFields).toHaveBeenCalledWith(GROUP_NAME, 'channel', {targetType: 'channel', targetId: 'channel_id_2'}, {replaceScope: false});
    });
});

describe('property_field_updated refetch merges into the cache', () => {
    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('refetching a team-targeted field keeps the system fields of its group', async () => {
        const systemField = storedField({id: 'system_field_id', target_type: 'system', target_id: ''});
        const teamField = storedField({id: 'team_field_id', target_type: 'team', target_id: 'team_id_1'});
        const store = realConfigureStore({
            entities: {
                general: {config: {FeatureFlagPropertyFieldPermissionsV3: 'true'}, license: {}},
                properties: {
                    fields: {
                        byId: {[systemField.id]: systemField, [teamField.id]: teamField},
                        byObjectType: {channel: {[GROUP_ID]: {[systemField.id]: systemField, [teamField.id]: teamField}}},
                    },
                    groups: {
                        byId: {[GROUP_ID]: {id: GROUP_ID, name: GROUP_NAME}},
                        byName: {[GROUP_NAME]: {id: GROUP_ID, name: GROUP_NAME}},
                    },
                },
            },
        });

        jest.spyOn(Client4, 'getPropertyFields').
            mockResolvedValueOnce([teamField]).
            mockResolvedValueOnce([]);

        // Run the real fetch, keeping hold of its promise so the test can wait
        // for it to settle after the timer fires.
        const {fetchPropertyFields: realFetchPropertyFields} = jest.requireActual('mattermost-redux/actions/properties');
        let refetch: Promise<unknown> | undefined;
        jest.mocked(fetchPropertyFields).mockImplementationOnce((...args) => ((dispatch: unknown, getState: unknown) => {
            refetch = realFetchPropertyFields(...args)(dispatch, getState);
            return refetch;
        }) as any);

        store.dispatch(handlePropertyFieldCreatedOrUpdated({
            event: WebSocketEvents.PropertyFieldUpdated,
            data: {property_field: JSON.stringify({...teamField, name: 'Renamed'}), object_type: 'channel'},
        } as unknown as WebSocketMessages.PropertyFieldUpdated) as any);
        jest.runAllTimers();
        await refetch;

        const fields = store.getState().entities.properties.fields;
        expect(fields.byId[systemField.id]).toBeDefined();
        expect(fields.byObjectType.channel[GROUP_ID][systemField.id]).toBeDefined();
        expect(fields.byObjectType.channel[GROUP_ID][teamField.id]).toBeDefined();
    });
});

describe('property_field_updated graph option names', () => {
    beforeEach(() => {
        clearGraphOptionNameCache();
    });

    test('a graph field carrying options replaces the cached names', () => {
        commitGraphOptionNames(FIELD_ID, {option_id_1: 'AURORA', option_id_gone: 'REMOVED'});

        const eventField = storedField({
            type: 'graph',
            attrs: {options: [{id: 'option_id_1', name: 'BOREALIS'}, {id: 'option_id_2', name: 'CIRRUS'}]},
        });
        dispatchEvent(eventField);

        expect(getGraphOptionNames(FIELD_ID)).toEqual({
            names: {option_id_1: 'BOREALIS', option_id_2: 'CIRRUS'},
            didResolve: true,
        });
    });

    test('a graph field with a withheld option list leaves the field unresolved', () => {
        commitGraphOptionNames(FIELD_ID, {option_id_1: 'AURORA'});

        const eventField = storedField({type: 'graph', attrs: {options_omitted: true}});
        dispatchEvent(eventField, {cachedField: storedField({type: 'graph'})});

        expect(getGraphOptionNames(FIELD_ID)).toEqual({names: {}, didResolve: false});
    });

    test('a non-graph field leaves the cached names untouched', () => {
        commitGraphOptionNames(FIELD_ID, {option_id_1: 'AURORA'});

        dispatchEvent(storedField());

        expect(getGraphOptionNames(FIELD_ID)).toEqual({
            names: {option_id_1: 'AURORA'},
            didResolve: true,
        });
    });
});

// Attribute Management saves user attributes through the generic property-fields
// API, so these events are the only notice User Management and the profile
// surfaces get that a definition changed. Those surfaces read the custom profile
// attribute slice, which is what these assert on.
describe('property_field events for user attributes', () => {
    // Real fields carry the group's UUID; UserPropertyField still types group_id
    // as the legacy group names, so these stay widened to plain strings.
    const CPA_GROUP_ID: string = 'access_control_group_id';
    const OTHER_GROUP_ID: string = 'plugin_group_id';

    function wsMessage<T extends WebSocketMessage>(msg: DeepPartial<T>): T {
        return msg as unknown as T;
    }

    function userAttribute({attrs, ...overrides}: Record<string, unknown> & {attrs?: Record<string, unknown>} = {}): UserPropertyField {
        return {
            id: 'clearance_field_id',
            group_id: CPA_GROUP_ID,
            name: 'clearance',
            type: 'text',
            attrs: {
                display_name: 'Clearance Level',
                visibility: 'when_set',
                sort_order: 0,
                value_type: '',
                ...attrs,
            },
            target_id: '',
            target_type: 'system',
            object_type: 'user',
            create_at: 1,
            update_at: 1,
            delete_at: 0,
            created_by: '',
            updated_by: '',
            ...overrides,
        } as UserPropertyField;
    }

    function makeStore(
        customProfileAttributes: Record<string, UserPropertyField>,
        {groupCachedByName = false, cachedPropertyFields = [] as PropertyField[], licensed = true, canManageUserSettings = false} = {},
    ) {
        return realConfigureStore({
            entities: {
                general: {
                    customProfileAttributes,

                    // property_field_* events fan out to every client; the CPA
                    // slice only exists under an Enterprise license, so the
                    // handler ignores these events without one.
                    license: licensed ? {IsLicensed: 'true', SkuShortName: 'enterprise'} : {},
                },
                properties: {
                    fields: {
                        byId: Object.fromEntries(cachedPropertyFields.map((field) => [field.id, field])),
                        byObjectType: {},
                    },
                    groups: groupCachedByName ? {
                        byId: {[CPA_GROUP_ID]: {id: CPA_GROUP_ID, name: 'access_control'}},
                        byName: {access_control: {id: CPA_GROUP_ID, name: 'access_control'}},
                    } : {byId: {}, byName: {}},
                },
                users: {
                    currentUserId: 'admin_user_id',
                    profiles: {
                        admin_user_id: {id: 'admin_user_id', roles: 'system_user'},
                    },
                },
                roles: {
                    roles: {
                        system_user: {
                            permissions: canManageUserSettings ? [Permissions.SYSCONSOLE_WRITE_USERMANAGEMENT_USERS] : [],
                        },
                    },
                },
            },
        });
    }

    function createdEvent(field: PropertyField) {
        return wsMessage<WebSocketMessages.PropertyFieldCreated>({
            event: WebSocketEvents.PropertyFieldCreated,
            data: {property_field: JSON.stringify(field), object_type: field.object_type},
        });
    }

    function updatedEvent(field: PropertyField) {
        return wsMessage<WebSocketMessages.PropertyFieldUpdated>({
            event: WebSocketEvents.PropertyFieldUpdated,
            data: {property_field: JSON.stringify(field), object_type: field.object_type},
        });
    }

    function deletedEvent(fieldId: string, objectType: string) {
        return wsMessage<WebSocketMessages.PropertyFieldDeleted>({
            event: WebSocketEvents.PropertyFieldDeleted,
            data: {field_id: fieldId, object_type: objectType},
        });
    }

    function attributeNames(state: GlobalState): string[] {
        return getCustomProfileAttributes(state).map((field) => field.name);
    }

    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('a newly created user attribute joins the existing ones in sort order', () => {
        const existing = userAttribute({attrs: {sort_order: 1}});
        const store = makeStore({[existing.id]: existing});

        const created = userAttribute({
            id: 'duty_station_field_id',
            name: 'duty_station',
            attrs: {sort_order: 0},
        });
        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(created)));

        expect(attributeNames(store.getState())).toEqual(['duty_station', 'clearance']);
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();

        // The generic slice still gets the field, as every other consumer relies on.
        expect(getPropertyFieldById(store.getState(), created.id)).toMatchObject({id: created.id});
    });

    test('an updated user attribute replaces the cached definition rather than merging into it', () => {
        const existing = userAttribute({attrs: {sort_order: 0, ldap: 'department'}});
        const store = makeStore({[existing.id]: existing});

        const adminManaged = userAttribute({attrs: {sort_order: 0, managed: 'admin'}});
        store.dispatch(handlePropertyFieldCreatedOrUpdated(updatedEvent(adminManaged)));

        const fields = getCustomProfileAttributes(store.getState());
        expect(fields).toHaveLength(1);
        expect(fields[0].attrs.managed).toBe('admin');
        expect(fields[0].attrs.ldap).toBeUndefined();
    });

    test('a deleted user attribute disappears from both slices', () => {
        const existing = userAttribute();
        const store = makeStore({[existing.id]: existing}, {cachedPropertyFields: [existing]});

        store.dispatch(handlePropertyFieldDeleted(deletedEvent(existing.id, 'user')));

        expect(getCustomProfileAttributes(store.getState())).toEqual([]);
        expect(getPropertyFieldById(store.getState(), existing.id)).toBeUndefined();
    });

    test('the first user attribute is picked up from the cached access_control group', () => {
        const store = makeStore({}, {groupCachedByName: true});

        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(userAttribute())));

        expect(attributeNames(store.getState())).toEqual(['clearance']);
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
    });

    test('a user attribute is ignored while the access_control group is unknown', () => {
        // Nothing has resolved access_control to its UUID yet, so a user-object
        // field cannot be told apart from one in some other group. Ignore it
        // rather than refetch on every such event -- the mount and reconnect
        // fetches pick up anything missed.
        const store = makeStore({});

        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(userAttribute())));

        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
        expect(getCustomProfileAttributes(store.getState())).toEqual([]);
    });

    test('an unlicensed server ignores user-object field events', () => {
        // The group is resolvable here, so only the license gate keeps the field
        // out of the slice.
        const store = makeStore({}, {groupCachedByName: true, licensed: false});

        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(userAttribute())));

        expect(attributeNames(store.getState())).toEqual([]);
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
    });

    test('a channel attribute from the same group is not a user attribute', () => {
        const existing = userAttribute();
        const store = makeStore({[existing.id]: existing});

        const channelField = userAttribute({
            id: 'channel_field_id',
            name: 'classification',
            object_type: 'channel',
        });
        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(channelField)));

        expect(attributeNames(store.getState())).toEqual(['clearance']);
    });

    test.each([
        ['resolved from a cached user attribute', false],
        ['resolved from the cached access_control group', true],
    ])('a user-object field from another group is not a user attribute (%s)', (_label, groupCachedByName) => {
        const existing = userAttribute();
        const store = makeStore({[existing.id]: existing}, {groupCachedByName});

        const pluginField = userAttribute({
            id: 'plugin_field_id',
            name: 'plugin_owned',
            group_id: OTHER_GROUP_ID,
        });
        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(pluginField)));

        expect(attributeNames(store.getState())).toEqual(['clearance']);
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
    });

    test('a user-object field from another group is ignored while the access_control group is unknown', () => {
        // The plugin field must not land in the CPA slice, and with nothing to
        // tell the groups apart yet the event is simply dropped.
        const store = makeStore({});

        const pluginField = userAttribute({
            id: 'plugin_field_id',
            name: 'plugin_owned',
            group_id: OTHER_GROUP_ID,
        });
        store.dispatch(handlePropertyFieldCreatedOrUpdated(createdEvent(pluginField)));

        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
        expect(getCustomProfileAttributes(store.getState())).toEqual([]);
    });

    test('deleting an unrelated field removes it without touching the user attributes', () => {
        const existing = userAttribute();
        const channelField = userAttribute({id: 'channel_field_id', object_type: 'channel'});
        const store = makeStore({[existing.id]: existing}, {cachedPropertyFields: [existing, channelField]});

        store.dispatch(handlePropertyFieldDeleted(deletedEvent(channelField.id, 'channel')));

        expect(attributeNames(store.getState())).toEqual(['clearance']);
        expect(getPropertyFieldById(store.getState(), channelField.id)).toBeUndefined();
    });

    // The generic scope refetch only fires when the group name is resolvable, so
    // it varies with the cache while the user attribute options restore does not.
    test.each([
        ['the access_control group is not cached', false, 0],
        ['the access_control group is cached', true, 1],
    ])('a user attribute whose options were withheld is restored from the cached definition, when %s', (_label, groupCachedByName, scopeRefetches) => {
        const existing = userAttribute({
            type: 'select',
            attrs: {options: [{id: 'option_id_1', name: 'AURORA'}]},
        });
        const store = makeStore({[existing.id]: existing}, {groupCachedByName});

        const withheld = userAttribute({type: 'select', attrs: {options_omitted: true}});
        store.dispatch(handlePropertyFieldCreatedOrUpdated(updatedEvent(withheld)));

        // Patched in place from the field's own cached entry rather than dropping
        // the whole map and reloading it. Clients without User Management write
        // permission do not refetch.
        expect(getCustomProfileAttributes(store.getState())[0].attrs.options).toEqual([{id: 'option_id_1', name: 'AURORA'}]);
        expect(getCustomProfileAttributeFields).not.toHaveBeenCalled();
        jest.runAllTimers();
        expect(fetchPropertyFields).toHaveBeenCalledTimes(scopeRefetches);
    });

    test('a User Management administrator refetches withheld options after restoring the cached list', () => {
        // User Management skips its mount fetch when the slice is nonempty, so
        // the restored options would otherwise stay until reconnect. Those
        // admins follow the patch with a refetch; other clients do not.
        const existing = userAttribute({
            type: 'select',
            attrs: {options: [{id: 'option_id_1', name: 'AURORA'}]},
        });
        const store = makeStore({[existing.id]: existing}, {canManageUserSettings: true});

        const withheld = userAttribute({type: 'select', attrs: {options_omitted: true}});
        store.dispatch(handlePropertyFieldCreatedOrUpdated(updatedEvent(withheld)));

        expect(getCustomProfileAttributes(store.getState())[0].attrs.options).toEqual([{id: 'option_id_1', name: 'AURORA'}]);
        expect(getCustomProfileAttributeFields).toHaveBeenCalledTimes(1);
    });

    test('a user attribute whose options were withheld with nothing cached is read back from the server', () => {
        // No prior entry to restore the options from, so a stripped definition
        // would blank them for every reader -- read the authoritative list back.
        const store = makeStore({}, {groupCachedByName: true});

        const withheld = userAttribute({type: 'select', attrs: {options_omitted: true}});
        store.dispatch(handlePropertyFieldCreatedOrUpdated(updatedEvent(withheld)));

        expect(getCustomProfileAttributeFields).toHaveBeenCalledTimes(1);
    });
});

// The Attribute Management listing is composed server-side, so a field event
// only tells it that its rows may be stale.
describe('property_field events notify the Attribute Management listing', () => {
    const listener = jest.fn();
    let unsubscribe: () => void;

    function makeStore(cachedFields: PropertyField[] = []) {
        return realConfigureStore({
            entities: {
                general: {license: {}},
                properties: {
                    fields: {
                        byId: Object.fromEntries(cachedFields.map((field) => [field.id, field])),
                        byObjectType: {},
                    },
                    groups: {byId: {}, byName: {}},
                },
            },
        });
    }

    beforeEach(() => {
        listener.mockReset();
        unsubscribe = subscribeToAttributeFieldChanges(listener);
    });

    afterEach(() => {
        unsubscribe();
    });

    test.each([
        [WebSocketEvents.PropertyFieldCreated],
        [WebSocketEvents.PropertyFieldUpdated],
    ])('%s reports the changed field\'s group', (event) => {
        const store = makeStore();

        store.dispatch(handlePropertyFieldCreatedOrUpdated({
            event,
            data: {property_field: JSON.stringify(storedField({object_type: 'template'})), object_type: 'template'},
        } as unknown as WebSocketMessages.PropertyFieldCreated));

        expect(listener).toHaveBeenCalledTimes(1);
        expect(listener).toHaveBeenCalledWith(GROUP_ID);
    });

    test('a delete reports the group of the cached field, read before it is removed', () => {
        const store = makeStore([storedField()]);

        store.dispatch(handlePropertyFieldDeleted({
            event: WebSocketEvents.PropertyFieldDeleted,
            data: {field_id: FIELD_ID, object_type: 'channel'},
        } as unknown as WebSocketMessages.PropertyFieldDeleted));

        expect(getPropertyFieldById(store.getState(), FIELD_ID)).toBeUndefined();
        expect(listener).toHaveBeenCalledWith(GROUP_ID);
    });

    test('a delete of a field that was never cached still notifies, with no group', () => {
        const store = makeStore();

        store.dispatch(handlePropertyFieldDeleted({
            event: WebSocketEvents.PropertyFieldDeleted,
            data: {field_id: 'unknown_field_id', object_type: 'user'},
        } as unknown as WebSocketMessages.PropertyFieldDeleted));

        expect(listener).toHaveBeenCalledWith(undefined);
    });

    test('an event that does not parse notifies nothing', () => {
        const store = makeStore();

        store.dispatch(handlePropertyFieldCreatedOrUpdated({
            event: WebSocketEvents.PropertyFieldUpdated,
            data: {property_field: '{not json', object_type: 'user'},
        } as unknown as WebSocketMessages.PropertyFieldUpdated));

        expect(listener).not.toHaveBeenCalled();
    });
});
