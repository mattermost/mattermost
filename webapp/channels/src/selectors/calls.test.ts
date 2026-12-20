// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import {canMattermostCallsRunIn, getCallsConfig, getCallsPluginId, getMattermostCallsRegisteredCallButtonAction, getOtherPluginsCallButtonAction, hasMattermostCallsRegisteredCallButtonAction, hasOtherPluginsRegisteredCallButtonAction, isCallsEnabled} from './calls';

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

    const action = (pluginId: string) => ({id: `${pluginId}_button`, pluginId} as CallButtonAction);
    const withActions = (state: GlobalState, actions: CallButtonAction[]) => {
        (state.plugins as {components?: object}).components = {CallButton: actions};
        return state;
    };

    describe('getMattermostCallsRegisteredCallButtonAction', () => {
        test.each([
            ['Calls v1', 'com.mattermost.calls'],
            ['Calls v2', 'com.mattermost.calls_v2'],
        ])('finds the call button %s registered, among other calling plugins', (_, pluginId) => {
            const calls = action(pluginId);
            const state = withActions(makeState(pluginId), [action('provider.zoom'), calls]);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBe(calls);
            expect(hasMattermostCallsRegisteredCallButtonAction(state)).toBe(true);
        });

        test('finds nothing when only other calling plugins registered one', () => {
            const state = withActions(makeState('com.mattermost.calls'), [action('provider.zoom')]);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBeUndefined();
            expect(hasMattermostCallsRegisteredCallButtonAction(state)).toBe(false);
        });

        test('finds nothing without registrations', () => {
            const state = withActions(makeState('com.mattermost.calls'), []);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBeUndefined();
            expect(hasMattermostCallsRegisteredCallButtonAction(state)).toBe(false);
        });
    });

    describe('getOtherPluginsCallButtonAction', () => {
        test.each([
            ['Calls v1', 'com.mattermost.calls'],
            ['Calls v2', 'com.mattermost.calls_v2'],
        ])('leaves out what %s registered, keeping the other calling plugins in order', (_, pluginId) => {
            const zoom = action('provider.zoom');
            const meet = action('provider.meet');
            const state = withActions(makeState(pluginId), [zoom, action(pluginId), meet]);

            expect(getOtherPluginsCallButtonAction(state)).toEqual([zoom, meet]);
            expect(hasOtherPluginsRegisteredCallButtonAction(state)).toBe(true);
        });

        test('leaves out every registration Mattermost Calls made, not only the first', () => {
            const zoom = action('provider.zoom');
            const state = withActions(makeState('com.mattermost.calls'), [action('com.mattermost.calls'), zoom, action('com.mattermost.calls')]);

            expect(getOtherPluginsCallButtonAction(state)).toEqual([zoom]);
        });

        test.each([
            ['only Mattermost Calls registered one', ['com.mattermost.calls']],
            ['nothing did', []],
        ])('is empty when %s', (_, pluginIds) => {
            const state = withActions(makeState('com.mattermost.calls'), pluginIds.map(action));

            expect(getOtherPluginsCallButtonAction(state)).toEqual([]);
            expect(hasOtherPluginsRegisteredCallButtonAction(state)).toBe(false);
        });
    });

    describe('canMattermostCallsRunIn', () => {
        const channel = {id: 'channel_id', type: 'O' as const};
        const dm = {id: 'dm_id', type: 'D' as const};

        // Calls v1 installed and registered, unless left out, with the given config and per-channel state.
        const stateFor = (opts: {installed?: boolean; registered?: Partial<CallButtonAction> | false; defaultEnabled?: boolean; enabledIn?: Record<string, boolean>; groupCallsAllowed?: boolean} = {}) => {
            const state = makeState(opts.installed === false ? undefined : 'com.mattermost.calls') as unknown as Record<string, unknown>;
            state['plugins-com.mattermost.calls'] = {
                callsConfig: {DefaultEnabled: opts.defaultEnabled ?? true, GroupCallsAllowed: opts.groupCallsAllowed ?? true},
                channels: Object.fromEntries(Object.entries(opts.enabledIn ?? {}).map(([id, enabled]) => [id, {enabled}])),
            };
            const actions = opts.registered === false ? [] : [{...action('com.mattermost.calls'), ...opts.registered}];
            return withActions(state as unknown as GlobalState, actions);
        };

        test('lets Calls run where it is installed, registered and on', () => {
            expect(canMattermostCallsRunIn(stateFor(), channel)).toBe(true);
        });

        test('ignores test mode, which Calls explains when its button is clicked', () => {
            expect(canMattermostCallsRunIn(stateFor({defaultEnabled: false}), channel)).toBe(true);
        });

        test.each([
            ['the plugin is not installed', {installed: false}],
            ['Calls registered no call button', {registered: false as const}],
            ['calls are turned off in the channel', {enabledIn: {channel_id: false}}],
            ['the license only allows DM calls', {groupCallsAllowed: false}],
        ])('doesn\'t let Calls run where %s', (_, opts) => {
            expect(canMattermostCallsRunIn(stateFor(opts), channel)).toBe(false);
        });

        test('lets Calls run in a DM, even a new one, when the license only allows DM calls', () => {
            expect(canMattermostCallsRunIn(stateFor({groupCallsAllowed: false}), dm)).toBe(true);
            expect(canMattermostCallsRunIn(stateFor({groupCallsAllowed: false}))).toBe(true);
        });

        test('asks Calls through isCallsAvailable when it passes one, rather than reading its state', () => {
            const isCallsAvailable = jest.fn(() => false);

            expect(canMattermostCallsRunIn(stateFor({registered: {isCallsAvailable}}), channel)).toBe(false);
            expect(isCallsAvailable).toHaveBeenCalledWith(expect.anything(), channel);
        });
    });
});
