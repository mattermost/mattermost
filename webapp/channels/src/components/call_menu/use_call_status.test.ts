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

    describe('for a Calls version that passes neither isInCall nor channelHasCall', () => {
        test('counts any session of the current user as being in the call', () => {
            expect(getCallStatus(stateFor(sessionOf(currentUserId)), makeCallButton(), dmChannel.id)).toBe('connected');
        });

        test('is connected rather than joinable once the current user is in the call going there', () => {
            expect(getCallStatus(stateFor({...callGoing, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe('connected');
        });

        test('offers to join a call in the plugin\'s state, or another user\'s session', () => {
            expect(getCallStatus(stateFor(callGoing), makeCallButton(), dmChannel.id)).toBe('joinable');
            expect(getCallStatus(stateFor(sessionOf(userId)), makeCallButton(), dmChannel.id)).toBe('joinable');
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
