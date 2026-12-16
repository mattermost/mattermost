// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {currentUserId, dmChannel, makeCallButton, makeState, userId} from './call_menu_test_helpers';
import type {StateOptions} from './call_menu_test_helpers';
import {canJoinCall, isCallConnecting, isInCall} from './use_is_in_call';

const stateFor = (opts: Partial<StateOptions> = {}) => makeState({callButtons: [], ...opts}) as unknown as GlobalState;

const sessionOf = (user: string) => ({sessions: {[dmChannel.id]: {session1: {user_id: user}}}});

describe('isInCall', () => {
    test('is false without a channel', () => {
        expect(isInCall(stateFor(sessionOf(currentUserId)), makeCallButton(), undefined)).toBe(false);
    });

    test('without the plugin\'s answer, counts any session of the current user', () => {
        const callButton = makeCallButton();
        expect(isInCall(stateFor(sessionOf(currentUserId)), callButton, dmChannel.id)).toBe(true);
        expect(isInCall(stateFor(sessionOf(userId)), callButton, dmChannel.id)).toBe(false);
        expect(isInCall(stateFor(), callButton, dmChannel.id)).toBe(false);
    });

    test('prefers the plugin\'s own answer over sessions', () => {
        const isInCallAnswer = jest.fn(() => false);
        const callButton = makeCallButton(false, {isInCall: isInCallAnswer});
        const state = stateFor(sessionOf(currentUserId));

        expect(isInCall(state, callButton, dmChannel.id)).toBe(false);
        expect(isInCallAnswer).toHaveBeenCalledWith(state, dmChannel.id);
    });
});

describe('canJoinCall', () => {
    test('is false without a channel, or once this client is in the call', () => {
        const calls = {calls: {[dmChannel.id]: {id: 'call'}}};
        expect(canJoinCall(stateFor(calls), makeCallButton(), undefined)).toBe(false);
        expect(canJoinCall(stateFor({...calls, ...sessionOf(currentUserId)}), makeCallButton(), dmChannel.id)).toBe(false);
    });

    test('is true for a call going in the channel', () => {
        expect(canJoinCall(stateFor({calls: {[dmChannel.id]: {id: 'call'}}}), makeCallButton(), dmChannel.id)).toBe(true);
    });

    test('without the plugin\'s answer, counts another user\'s session as a call to join', () => {
        expect(canJoinCall(stateFor(sessionOf(userId)), makeCallButton(), dmChannel.id)).toBe(true);
        expect(canJoinCall(stateFor(), makeCallButton(), dmChannel.id)).toBe(false);
    });

    test('with the plugin\'s answer, trusts only the calls it lists', () => {
        const callButton = makeCallButton(false, {isInCall: () => false});
        expect(canJoinCall(stateFor(sessionOf(userId)), callButton, dmChannel.id)).toBe(false);
    });
});

describe('isCallConnecting', () => {
    test('is the plugin\'s answer for the channel', () => {
        const state = stateFor();
        expect(isCallConnecting(state, makeCallButton(false, {isConnecting: () => true}), dmChannel.id)).toBe(true);
        expect(isCallConnecting(state, makeCallButton(false, {isConnecting: () => false}), dmChannel.id)).toBe(false);
    });

    test('is false without the plugin\'s answer or a channel', () => {
        const state = stateFor();
        expect(isCallConnecting(state, makeCallButton(), dmChannel.id)).toBe(false);
        expect(isCallConnecting(state, makeCallButton(false, {isConnecting: () => true}), undefined)).toBe(false);
    });
});
