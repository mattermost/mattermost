// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {currentUserId, dmChannel, makeCallButton, makeState, userId} from './call_menu_test_helpers';
import type {StateOptions} from './call_menu_test_helpers';
import {canJoinCall, getCallStatus, isInCall} from './use_is_in_call';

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

    test('asks the plugin whether the channel has a call rather than reading its state', () => {
        const channelHasCall = jest.fn(() => false);
        const callButton = makeCallButton(false, {isInCall: () => false, channelHasCall});
        const state = stateFor({calls: {[dmChannel.id]: {id: 'call'}}});

        expect(canJoinCall(state, callButton, dmChannel.id)).toBe(false);
        expect(channelHasCall).toHaveBeenCalledWith(state, dmChannel.id);
        expect(canJoinCall(stateFor(), makeCallButton(false, {isInCall: () => false, channelHasCall: () => true}), dmChannel.id)).toBe(true);
    });
});

describe('getCallStatus', () => {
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

    test('is idle without the plugin or a channel', () => {
        const callButton = makeCallButton(false, {isConnecting: () => 'starting'});
        expect(getCallStatus(stateFor(), undefined, dmChannel.id)).toBe('idle');
        expect(getCallStatus(stateFor(), callButton, undefined)).toBe('idle');
    });
});
