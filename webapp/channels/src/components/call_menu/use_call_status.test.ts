// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {currentUserId, dmChannel, makeCallButton, makeState, userId} from './call_menu_test_helpers';
import type {StateOptions} from './call_menu_test_helpers';
import {getCallStatus} from './use_call_status';

const stateFor = (opts: Partial<StateOptions> = {}) => makeState({callButtons: [], ...opts}) as unknown as GlobalState;

const sessionOf = (user: string) => ({sessions: {[dmChannel.id]: {session1: {user_id: user}}}});

// A call going in the DM, as the plugin's own state lists it.
const callGoing = {calls: {[dmChannel.id]: {id: 'call'}}};

describe('getCallStatus', () => {
    test('is idle without the plugin or a channel', () => {
        const callButton = makeCallButton(false, {isConnecting: () => 'starting'});
        expect(getCallStatus(stateFor(), undefined, dmChannel.id)).toBe('idle');
        expect(getCallStatus(stateFor(sessionOf(currentUserId)), callButton, undefined)).toBe('idle');
    });

    test('is the plugin\'s phase while it starts or joins, ahead of being in the call', () => {
        const state = stateFor();
        expect(getCallStatus(state, makeCallButton(false, {isInCall: () => true, isConnecting: () => 'starting'}), dmChannel.id)).toBe('starting');
        expect(getCallStatus(state, makeCallButton(false, {isInCall: () => true, isConnecting: () => 'joining'}), dmChannel.id)).toBe('joining');
    });

    test('is connected, joinable or idle once the plugin isn\'t connecting', () => {
        const notConnecting = {isConnecting: () => false as const};
        expect(getCallStatus(stateFor(), makeCallButton(false, {...notConnecting, isInCall: () => true}), dmChannel.id)).toBe('connected');
        expect(getCallStatus(stateFor(), makeCallButton(false, {...notConnecting, isInCall: () => false, channelHasCall: () => true}), dmChannel.id)).toBe('joinable');
        expect(getCallStatus(stateFor(), makeCallButton(false, {...notConnecting, isInCall: () => false, channelHasCall: () => false}), dmChannel.id)).toBe('idle');
    });

    describe('for a Calls version that passes neither isInCall nor channelHasCall, such as v1.12.7', () => {
        afterEach(() => {
            delete (window as Window & {callsClient?: unknown}).callsClient;
        });

        test('is connected when this client\'s own call is in the channel, as its client state or client says', () => {
            const thisClientInCall = {...callGoing, ...sessionOf(currentUserId), currentCallChannelId: dmChannel.id};
            expect(getCallStatus(stateFor(thisClientInCall), makeCallButton(), dmChannel.id)).toBe('connected');

            (window as Window & {callsClient?: unknown}).callsClient = {channelID: dmChannel.id};
            expect(getCallStatus(stateFor({...callGoing, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('connected');
        });

        test('offers to join a call the user is in on another device or tab', () => {
            expect(getCallStatus(stateFor({...callGoing, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('joinable');
            expect(getCallStatus(stateFor(sessionOf(currentUserId)), makeCallButton(), dmChannel.id)).toBe('joinable');
        });

        test('is joinable rather than connected when this client\'s call is in another channel', () => {
            expect(getCallStatus(stateFor({...callGoing, currentCallChannelId: 'other_channel'}), makeCallButton(), dmChannel.id)).toBe('joinable');
        });

        test('offers to join a call in the plugin\'s state, or another user\'s session', () => {
            expect(getCallStatus(stateFor(callGoing), makeCallButton(), dmChannel.id)).toBe('joinable');
            expect(getCallStatus(stateFor(sessionOf(userId)), makeCallButton(), dmChannel.id)).toBe('joinable');
        });

        test('is starting or joining while this client connects to the channel\'s call', () => {
            const connecting = {clientConnecting: true, currentCallChannelId: dmChannel.id};
            expect(getCallStatus(stateFor(connecting), makeCallButton(), dmChannel.id)).toBe('starting');
            expect(getCallStatus(stateFor({...connecting, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('starting');
            expect(getCallStatus(stateFor({...connecting, ...sessionOf(userId)}), makeCallButton(), dmChannel.id)).toBe('joining');
        });

        test('is not connecting in a channel other than the one this client connects to', () => {
            expect(getCallStatus(stateFor({clientConnecting: true, currentCallChannelId: 'other_channel'}), makeCallButton(), dmChannel.id)).toBe('idle');
        });

        test('is full when the call has as many users as MaxCallParticipants allows, counting each user once', () => {
            const twoUsers = {sessions: {[dmChannel.id]: {s1: {user_id: userId}, s2: {user_id: currentUserId}, s3: {user_id: currentUserId}}}};
            expect(getCallStatus(stateFor({...twoUsers, maxCallParticipants: 2}), makeCallButton(), dmChannel.id)).toBe('full');
            expect(getCallStatus(stateFor({...twoUsers, maxCallParticipants: 3}), makeCallButton(), dmChannel.id)).toBe('joinable');
            expect(getCallStatus(stateFor({...twoUsers, maxCallParticipants: 0}), makeCallButton(), dmChannel.id)).toBe('joinable');
        });

        test('stays joinable when full on Cloud Starter, where clicking Join offers a free trial', () => {
            const full = {...sessionOf(userId), maxCallParticipants: 1};
            const cloudStarter = (license: object) => {
                const state = stateFor(full);
                (state.entities.general as {license?: object}).license = license;
                return state;
            };

            expect(getCallStatus(cloudStarter({Cloud: 'true', SkuShortName: 'starter'}), makeCallButton(), dmChannel.id)).toBe('joinable');
            expect(getCallStatus(cloudStarter({Cloud: 'true', SkuShortName: 'professional'}), makeCallButton(), dmChannel.id)).toBe('full');
            expect(getCallStatus(cloudStarter({Cloud: 'false', SkuShortName: 'starter'}), makeCallButton(), dmChannel.id)).toBe('full');
        });

        test('is connected rather than full once this client is in the full call', () => {
            const full = {...sessionOf(currentUserId), maxCallParticipants: 1, currentCallChannelId: dmChannel.id};
            expect(getCallStatus(stateFor(full), makeCallButton(), dmChannel.id)).toBe('connected');
        });

        test('is idle with no call or session in the channel', () => {
            expect(getCallStatus(stateFor(), makeCallButton(), dmChannel.id)).toBe('idle');
        });
    });

    describe('for a Calls version that passes isInCall', () => {
        test('prefers its answer over the current user\'s sessions', () => {
            const isInCall = jest.fn(() => false);
            const state = stateFor(sessionOf(currentUserId));

            expect(getCallStatus(state, makeCallButton(false, {isInCall}), dmChannel.id)).toBe('idle');
            expect(isInCall).toHaveBeenCalledWith(state, dmChannel.id);
        });

        test('is never full: the plugin explains a full call itself', () => {
            const full = {...sessionOf(userId), ...callGoing, maxCallParticipants: 1};
            expect(getCallStatus(stateFor(full), makeCallButton(false, {isInCall: () => false}), dmChannel.id)).toBe('joinable');
        });

        test('trusts only the calls the plugin lists, not another user\'s session', () => {
            expect(getCallStatus(stateFor(sessionOf(userId)), makeCallButton(false, {isInCall: () => false}), dmChannel.id)).toBe('idle');
            expect(getCallStatus(stateFor(callGoing), makeCallButton(false, {isInCall: () => false}), dmChannel.id)).toBe('joinable');
        });
    });

    test('asks the plugin whether the channel has a call rather than reading its state', () => {
        const channelHasCall = jest.fn(() => false);
        const state = stateFor(callGoing);

        expect(getCallStatus(state, makeCallButton(false, {isInCall: () => false, channelHasCall}), dmChannel.id)).toBe('idle');
        expect(channelHasCall).toHaveBeenCalledWith(state, dmChannel.id);
        expect(getCallStatus(stateFor(), makeCallButton(false, {isInCall: () => false, channelHasCall: () => true}), dmChannel.id)).toBe('joinable');
    });
});
