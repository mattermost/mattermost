// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {getCallsConfig, getCallsPluginId, isCallsEnabled} from './calls';

function makeState(pluginId?: string, version = '1.0.0') {
    const state: Record<string, unknown> = {
        plugins: {
            plugins: pluginId ? {[pluginId]: {id: pluginId, version}} : {},
        },
    };
    if (pluginId) {
        state[`plugins-${pluginId}`] = {callsConfig: {EnableRinging: true, pluginId}};
    }
    return state as unknown as GlobalState;
}

describe('selectors/calls', () => {
    test.each([
        ['no Calls plugin', undefined, 'com.mattermost.calls'],
        ['Calls v1', 'com.mattermost.calls', 'com.mattermost.calls'],
        ['Calls v2', 'com.mattermost.calls_v2', 'com.mattermost.calls_v2'],
    ])('getCallsPluginId with %s', (_, installed, expected) => {
        expect(getCallsPluginId(makeState(installed))).toBe(expected);
    });

    test.each([
        'com.mattermost.calls',
        'com.mattermost.calls_v2',
    ])('isCallsEnabled and plugin state follow %s', (pluginId) => {
        const state = makeState(pluginId, '2.0.0');
        expect(isCallsEnabled(state)).toBe(true);
        expect(isCallsEnabled(state, '3.0.0')).toBe(false);
        expect(getCallsConfig(state)).toEqual({EnableRinging: true, pluginId});
    });

    test('isCallsEnabled is false without a Calls plugin', () => {
        expect(isCallsEnabled(makeState())).toBe(false);
    });
});
