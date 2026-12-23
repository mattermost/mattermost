// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {currentUserId, dmChannel, makeCallButton, makeState as makeCallMenuState, userId} from 'components/call_menu/call_menu_test_helpers';
import type {StateOptions} from 'components/call_menu/call_menu_test_helpers';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import {canMattermostCallsRunIn, getCallStatus, getCallsConfig, getChannelIdForCurrentCall, getCallsPluginId, getMattermostCallsRegisteredCallButtonAction, getOtherPluginsCallButtonAction, isCallsEnabled} from './calls';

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

    const action = (pluginId: string, extra: Partial<CallButtonAction> = {}) => ({id: `${pluginId}_button`, pluginId, startCallAction: jest.fn(), ...extra} as CallButtonAction);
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
        });

        test('finds nothing when only other calling plugins registered one', () => {
            const state = withActions(makeState('com.mattermost.calls'), [action('provider.zoom')]);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBeUndefined();
        });

        test('finds nothing without registrations', () => {
            const state = withActions(makeState('com.mattermost.calls'), []);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBeUndefined();
        });

        test('finds nothing when Calls registered without a start action', () => {
            const state = withActions(makeState('com.mattermost.calls'), [action('com.mattermost.calls', {startCallAction: undefined})]);

            expect(getMattermostCallsRegisteredCallButtonAction(state)).toBeUndefined();
            expect(getOtherPluginsCallButtonAction(state)).toEqual([]);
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
            const state = withActions(makeState('com.mattermost.calls'), pluginIds.map((pluginId) => action(pluginId)));

            expect(getOtherPluginsCallButtonAction(state)).toEqual([]);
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
    });

    const callStatusStateFor = (opts: Partial<StateOptions> = {}) => makeCallMenuState({callButtons: [], ...opts}) as unknown as GlobalState;

    const sessionOf = (user: string) => ({sessions: {[dmChannel.id]: {session1: {user_id: user}}}});

    // A call going in the DM, as the plugin's own state lists it.
    const callGoing = {calls: {[dmChannel.id]: {id: 'call'}}};

    describe('getChannelIdForCurrentCall', () => {
        afterEach(() => {
            delete (window as Window & {callsClient?: unknown}).callsClient;
        });

        test('is the channel Calls connects to while connecting, when neither its client nor client state has one, as on Desktop', () => {
            expect(getChannelIdForCurrentCall(callStatusStateFor({clientConnecting: true, connectingChannelId: dmChannel.id}))).toBe(dmChannel.id);
        });

        test('ignores the channel Calls connects to when it isn\'t connecting', () => {
            expect(getChannelIdForCurrentCall(callStatusStateFor({clientConnecting: false, connectingChannelId: dmChannel.id}))).toBe('');
        });

        test('is empty while connecting with Calls that doesn\'t say where, or a phone call with no channel', () => {
            expect(getChannelIdForCurrentCall(callStatusStateFor({clientConnecting: true}))).toBe('');
            expect(getChannelIdForCurrentCall(callStatusStateFor({clientConnecting: true, connectingChannelId: ''}))).toBe('');
        });

        test('prefers the channel of Calls\' client, then its client state, to the one it connects to', () => {
            const connectingElsewhere = {clientConnecting: true, connectingChannelId: 'other_channel'};
            expect(getChannelIdForCurrentCall(callStatusStateFor({...connectingElsewhere, currentCallChannelId: dmChannel.id}))).toBe(dmChannel.id);

            (window as Window & {callsClient?: unknown}).callsClient = {channelID: 'client_channel'};
            expect(getChannelIdForCurrentCall(callStatusStateFor({...connectingElsewhere, currentCallChannelId: dmChannel.id}))).toBe('client_channel');
        });
    });

    describe('getCallStatus', () => {
        test('is idle without the plugin or a channel', () => {
            const connecting = {clientConnecting: true, currentCallChannelId: dmChannel.id};
            expect(getCallStatus(callStatusStateFor(connecting), undefined, dmChannel.id)).toBe('idle');
            expect(getCallStatus(callStatusStateFor(connecting), makeCallButton(), undefined)).toBe('idle');
        });

        describe('from the plugin\'s state', () => {
            afterEach(() => {
                delete (window as Window & {callsClient?: unknown}).callsClient;
            });

            test('is connected when this client\'s own call is in the channel, as its client state or client says', () => {
                const thisClientInCall = {...callGoing, ...sessionOf(currentUserId), currentCallChannelId: dmChannel.id};
                expect(getCallStatus(callStatusStateFor(thisClientInCall), makeCallButton(), dmChannel.id)).toBe('connected');

                (window as Window & {callsClient?: unknown}).callsClient = {channelID: dmChannel.id};
                expect(getCallStatus(callStatusStateFor({...callGoing, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('connected');
            });

            test('offers to join a call the user is in on another device or tab', () => {
                expect(getCallStatus(callStatusStateFor({...callGoing, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('joinable');
                expect(getCallStatus(callStatusStateFor(sessionOf(currentUserId)), makeCallButton(), dmChannel.id)).toBe('joinable');
            });

            test('is joinable rather than connected when this client\'s call is in another channel', () => {
                expect(getCallStatus(callStatusStateFor({...callGoing, currentCallChannelId: 'other_channel'}), makeCallButton(), dmChannel.id)).toBe('joinable');
            });

            test('offers to join a call in the plugin\'s state, or another user\'s session', () => {
                expect(getCallStatus(callStatusStateFor(callGoing), makeCallButton(), dmChannel.id)).toBe('joinable');
                expect(getCallStatus(callStatusStateFor(sessionOf(userId)), makeCallButton(), dmChannel.id)).toBe('joinable');
            });

            test('is starting or joining while this client connects to the channel\'s call', () => {
                const connecting = {clientConnecting: true, currentCallChannelId: dmChannel.id};
                expect(getCallStatus(callStatusStateFor(connecting), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...sessionOf(userId)}), makeCallButton(), dmChannel.id)).toBe('joining');
            });

            test('is joining, not starting, while this client connects to a call the user is in on another device', () => {
                const connecting = {clientConnecting: true};
                const ownSession = {sessions: {[dmChannel.id]: {own_session: {user_id: currentUserId}}}};
                const otherDevice = {sessions: {[dmChannel.id]: {other_device: {user_id: currentUserId}}}};
                const callsClient = (sessionId: string | null) => {
                    (window as Window & {callsClient?: unknown}).callsClient = {channelID: dmChannel.id, getSessionID: () => sessionId};
                };

                callsClient('own_session');
                expect(getCallStatus(callStatusStateFor({...connecting, ...ownSession}), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...otherDevice}), makeCallButton(), dmChannel.id)).toBe('joining');

                // Before the server gives this client its session, every session in the call is someone else's.
                callsClient(null);
                expect(getCallStatus(callStatusStateFor(connecting), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...otherDevice}), makeCallButton(), dmChannel.id)).toBe('joining');
            });

            test('is starting or joining while Calls connects to the channel only it names, as on Desktop', () => {
                const connecting = {clientConnecting: true, connectingChannelId: dmChannel.id};
                expect(getCallStatus(callStatusStateFor(connecting), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('starting');
                expect(getCallStatus(callStatusStateFor({...connecting, ...sessionOf(userId)}), makeCallButton(), dmChannel.id)).toBe('joining');
                expect(getCallStatus(callStatusStateFor({clientConnecting: true, connectingChannelId: 'other_channel'}), makeCallButton(), dmChannel.id)).toBe('idle');
            });

            test('is not connecting in a channel other than the one this client connects to', () => {
                expect(getCallStatus(callStatusStateFor({clientConnecting: true, currentCallChannelId: 'other_channel'}), makeCallButton(), dmChannel.id)).toBe('idle');
            });

            test('is full when the call has as many sessions as MaxCallParticipants allows, counting a user on two devices twice', () => {
                const twoUsersThreeSessions = {sessions: {[dmChannel.id]: {s1: {user_id: userId}, s2: {user_id: currentUserId}, s3: {user_id: currentUserId}}}};
                expect(getCallStatus(callStatusStateFor({...twoUsersThreeSessions, maxCallParticipants: 3}), makeCallButton(), dmChannel.id)).toBe('full');
                expect(getCallStatus(callStatusStateFor({...twoUsersThreeSessions, maxCallParticipants: 4}), makeCallButton(), dmChannel.id)).toBe('joinable');
                expect(getCallStatus(callStatusStateFor({...twoUsersThreeSessions, maxCallParticipants: 0}), makeCallButton(), dmChannel.id)).toBe('joinable');
            });

            test('stays joinable when full on Cloud Starter, where clicking Join offers a free trial', () => {
                const full = {...sessionOf(userId), maxCallParticipants: 1};
                const cloudStarter = (license: object) => {
                    const state = callStatusStateFor(full);
                    (state.entities.general as {license?: object}).license = license;
                    return state;
                };

                expect(getCallStatus(cloudStarter({Cloud: 'true', SkuShortName: 'starter'}), makeCallButton(), dmChannel.id)).toBe('joinable');
                expect(getCallStatus(cloudStarter({Cloud: 'true', SkuShortName: 'professional'}), makeCallButton(), dmChannel.id)).toBe('full');
                expect(getCallStatus(cloudStarter({Cloud: 'false', SkuShortName: 'starter'}), makeCallButton(), dmChannel.id)).toBe('full');
            });

            test('is connected rather than full once this client is in the full call', () => {
                const full = {...sessionOf(currentUserId), maxCallParticipants: 1, currentCallChannelId: dmChannel.id};
                expect(getCallStatus(callStatusStateFor(full), makeCallButton(), dmChannel.id)).toBe('connected');
            });

            test('is idle with no call or session in the channel', () => {
                expect(getCallStatus(callStatusStateFor(), makeCallButton(), dmChannel.id)).toBe('idle');
            });
        });
    });
});
