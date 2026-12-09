// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, waitFor} from '@testing-library/react';
import {createElement} from 'react';
import {useStore} from 'react-redux';

import type {PropertyField, PropertyValue} from '@mattermost/types/properties';

import {GeneralTypes} from 'mattermost-redux/action_types';
import PropertyTypes from 'mattermost-redux/action_types/properties';
import {fetchPropertyFields, fetchPropertyValues, fetchSystemPropertyValues} from 'mattermost-redux/actions/properties';
import {ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE, POST_OBJECT_TYPE} from 'mattermost-redux/constants/properties';

import {renderHookWithContext, renderWithContext} from 'tests/react_testing_utils';

import useChannelBoundsParents from './useChannelBoundsParents';

type PartialState = Parameters<typeof renderHookWithContext>[1];

jest.mock('mattermost-redux/actions/properties', () => ({
    __esModule: true,
    fetchPropertyFields: jest.fn(),
    fetchPropertyValues: jest.fn(),
    fetchSystemPropertyValues: jest.fn(),
}));

const mockedFetchFields = fetchPropertyFields as jest.MockedFunction<typeof fetchPropertyFields>;
const mockedFetchValues = fetchPropertyValues as jest.MockedFunction<typeof fetchPropertyValues>;
const mockedFetchSystemValues = fetchSystemPropertyValues as jest.MockedFunction<typeof fetchSystemPropertyValues>;

const GROUP_ID = 'group_access_control';
const CHANNEL_ID = 'channel_1';
const TEMPLATE_ID = 'template_classification';
const LIMIT = [{operator: 'at_or_below', reference: 'parent'}];

function field(overrides: Partial<PropertyField>): PropertyField {
    return {
        id: 'f',
        group_id: GROUP_ID,
        name: 'classification',
        type: 'rank',
        target_id: '',
        target_type: 'system',
        object_type: POST_OBJECT_TYPE,
        linked_field_id: TEMPLATE_ID,
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        created_by: '',
        updated_by: '',
        ...overrides,
    };
}

const postField = field({id: 'f_post', bounds: LIMIT} as Partial<PropertyField>);
const channelField = field({id: 'f_channel', object_type: CHANNEL_OBJECT_TYPE});

const channelValue = {
    id: 'v_channel',
    field_id: channelField.id,
    target_id: CHANNEL_ID,
    target_type: 'channel',
    group_id: GROUP_ID,
    value: 'opt_secret',
} as PropertyValue<unknown>;

function state(fields: PropertyField[] = [channelField], loadedValueTargets: Record<string, boolean> = {}, channelValues: Array<PropertyValue<unknown>> = []): PartialState {
    const byObjectType: Record<string, Record<string, Record<string, PropertyField>>> = {};
    for (const f of fields) {
        byObjectType[f.object_type] = {[GROUP_ID]: {...byObjectType[f.object_type]?.[GROUP_ID], [f.id]: f}};
    }

    return {
        entities: {
            general: {
                config: {FeatureFlagChannelAttributes: 'true'},
                license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            },
            properties: {
                groups: {
                    byId: {[GROUP_ID]: {id: GROUP_ID, name: ACCESS_CONTROL_PROPERTY_GROUP}},
                    byName: {[ACCESS_CONTROL_PROPERTY_GROUP]: {id: GROUP_ID, name: ACCESS_CONTROL_PROPERTY_GROUP}},
                },
                fields: {
                    byId: Object.fromEntries(fields.map((f) => [f.id, f])),
                    byObjectType,
                },
                values: {
                    byTargetId: channelValues.length === 0 ? {} : {[CHANNEL_ID]: Object.fromEntries(channelValues.map((v) => [v.field_id, v]))},
                    byFieldId: {},
                },
                loadedValueTargets,
            },
        },
    } as PartialState;
}

describe('useChannelBoundsParents', () => {
    beforeEach(() => {
        jest.clearAllMocks();
        mockedFetchFields.mockReturnValue((() => Promise.resolve({data: []})) as ReturnType<typeof fetchPropertyFields>);
        mockedFetchSystemValues.mockReturnValue((() => Promise.resolve({data: []})) as unknown as ReturnType<typeof fetchSystemPropertyValues>);
    });

    test('loads a post\'s missing channel values once, and reads the channel value from them', async () => {
        mockedFetchValues.mockReturnValue(((dispatch: (action: unknown) => void) => {
            dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: [channelValue]}});
            dispatch({type: PropertyTypes.PROPERTY_VALUES_LOADED_FOR_TARGET, data: {targetId: CHANNEL_ID}});
            return Promise.resolve({data: [channelValue]});
        }) as unknown as ReturnType<typeof fetchPropertyValues>);

        const {result, rerender} = renderHookWithContext(() => useChannelBoundsParents([postField], CHANNEL_ID), state());

        await waitFor(() => expect(result.current.valueOf(channelField)).toBe('opt_secret'));
        rerender();

        expect(mockedFetchValues).toHaveBeenCalledTimes(1);
        expect(mockedFetchValues).toHaveBeenCalledWith(ACCESS_CONTROL_PROPERTY_GROUP, CHANNEL_OBJECT_TYPE, CHANNEL_ID);
        expect(result.current.fields).toContainEqual(channelField);
    });

    test('doesn\'t retry a channel values load that brought nothing', async () => {
        mockedFetchValues.mockReturnValue((() => Promise.resolve({data: []})) as unknown as ReturnType<typeof fetchPropertyValues>);

        const {rerender} = renderHookWithContext(() => useChannelBoundsParents([postField], CHANNEL_ID), state());
        await waitFor(() => expect(mockedFetchValues).toHaveBeenCalledTimes(1));
        rerender();
        rerender();

        expect(mockedFetchValues).toHaveBeenCalledTimes(1);
    });

    test('reloads a channel\'s cached values once after a reconnect', async () => {
        const raised = {...channelValue, value: 'opt_top_secret'};
        mockedFetchValues.mockReturnValue(((dispatch: (action: unknown) => void) => {
            dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: [raised]}});
            dispatch({type: PropertyTypes.PROPERTY_VALUES_LOADED_FOR_TARGET, data: {targetId: CHANNEL_ID}});
            return Promise.resolve({data: [raised]});
        }) as unknown as ReturnType<typeof fetchPropertyValues>);

        const {result, rerender} = renderHookWithContext(
            () => ({store: useStore(), parents: useChannelBoundsParents([postField], CHANNEL_ID)}),
            state([channelField], {[CHANNEL_ID]: true}, [channelValue]),
        );
        expect(result.current.parents.valueOf(channelField)).toBe('opt_secret');
        expect(mockedFetchValues).not.toHaveBeenCalled();

        act(() => {
            result.current.store.dispatch({type: GeneralTypes.WEBSOCKET_SUCCESS, timestamp: 100});
        });

        await waitFor(() => expect(result.current.parents.valueOf(channelField)).toBe('opt_top_secret'));
        rerender();
        expect(mockedFetchValues).toHaveBeenCalledTimes(1);
    });

    test('loads a channel\'s values again after a reconnect, having loaded them itself', async () => {
        const raised = {...channelValue, value: 'opt_top_secret'};
        const responses = [channelValue, raised];
        mockedFetchValues.mockImplementation((() => (dispatch: (action: unknown) => void) => {
            const value = responses.shift();
            dispatch({type: PropertyTypes.RECEIVED_PROPERTY_VALUES, data: {values: [value]}});
            dispatch({type: PropertyTypes.PROPERTY_VALUES_LOADED_FOR_TARGET, data: {targetId: CHANNEL_ID}});
            return Promise.resolve({data: [value]});
        }) as unknown as typeof fetchPropertyValues);

        const {result, rerender} = renderHookWithContext(
            () => ({store: useStore(), parents: useChannelBoundsParents([postField], CHANNEL_ID)}),
            state(),
        );
        await waitFor(() => expect(result.current.parents.valueOf(channelField)).toBe('opt_secret'));

        act(() => {
            result.current.store.dispatch({type: GeneralTypes.WEBSOCKET_SUCCESS, timestamp: 100});
        });

        await waitFor(() => expect(result.current.parents.valueOf(channelField)).toBe('opt_top_secret'));
        rerender();
        expect(mockedFetchValues).toHaveBeenCalledTimes(2);
    });

    test('loads the server\'s values once across editor mounts, even when it has none', async () => {
        const limitedChannelField = {...channelField, bounds: LIMIT} as PropertyField;
        const systemField = field({id: 'f_system', object_type: 'system'});
        mockedFetchSystemValues.mockReturnValue(((dispatch: (action: unknown) => void) => {
            dispatch({type: PropertyTypes.PROPERTY_VALUES_LOADED_FOR_TARGET, data: {targetId: 'system'}});
            return Promise.resolve({data: []});
        }) as unknown as ReturnType<typeof fetchSystemPropertyValues>);

        function Editor() {
            useChannelBoundsParents([postField], CHANNEL_ID);
            return null;
        }

        const {rerender} = renderWithContext(createElement(Editor, {key: 'centre'}), state([limitedChannelField, systemField], {[CHANNEL_ID]: true}));
        await waitFor(() => expect(mockedFetchSystemValues).toHaveBeenCalledTimes(1));

        rerender(createElement(Editor, {key: 'thread'}));

        expect(mockedFetchSystemValues).toHaveBeenCalledTimes(1);
        expect(mockedFetchFields).not.toHaveBeenCalled();
    });

    test('loads nothing for a channel field, or a post field without a limit', () => {
        renderHookWithContext(() => useChannelBoundsParents([field({id: 'f_post_free'}), field({id: 'f_ch', object_type: CHANNEL_OBJECT_TYPE})], CHANNEL_ID), state());

        expect(mockedFetchValues).not.toHaveBeenCalled();
    });
});
