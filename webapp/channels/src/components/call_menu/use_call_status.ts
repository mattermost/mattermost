// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {
    channelHasCall,
    getChannelIdForCurrentCall,
    getSessionsInCalls,
    isCallAtParticipantLimit,
    isCallsClientConnecting,
    isCloudStarter,
} from 'selectors/calls';

import type {GlobalState} from 'types/store';
import type {CallButtonAction, CallConnectingPhase} from 'types/store/plugins';

// CallStatus is this client's place in the channel's call. Starting or joining comes first, so Start and Join can't be
// clicked again meanwhile, even once the plugin also counts the client as in the call. Full is a call to join that has
// no room left, which only Calls versions without isInCall are asked about: later versions explain it when clicked.
export type CallStatus = CallConnectingPhase | 'connected' | 'joinable' | 'full' | 'idle';

export function getCallStatus(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    if (!callButton || !channelId) {
        return 'idle';
    }

    const connecting = callButton.isConnecting?.(state, channelId);
    if (connecting) {
        return connecting;
    }

    // TODO(MM-73083): remove the fallbacks below, which read the plugin's state directly as Calls v1.12.7 does, once
    // every supported Calls version passes isConnecting, isInCall and channelHasCall.
    if (!callButton.isInCall) {
        return getCallStatusFromPluginState(state, callButton, channelId);
    }

    // The plugin's isInCall covers starting and ringing before anyone has joined, and tells this client's call apart
    // from one on the user's other devices.
    if (callButton.isInCall(state, channelId)) {
        return 'connected';
    }

    // The plugin's channelHasCall says whether a call is going in the channel. Without it, a call in the plugin's state
    // counts; another user's session doesn't, since the plugin answers isInCall, whose calls are the only ones to trust.
    const hasCall = callButton.channelHasCall ? callButton.channelHasCall(state, channelId) : channelHasCall(state, channelId);
    return hasCall ? 'joinable' : 'idle';
}

// getCallStatusFromPluginState follows Calls v1.12.7's own call button. This client is in the channel's call only when
// its own call is there, not when the user is in it on another device or tab, where they can still join from here. It
// connects while the plugin says so. A call with as many people as the plugin allows can't be joined: v1.12.7 ignores
// the click and explained it in its own button's tooltip. On Cloud Starter, Join stays available, as clicking it there
// opens v1.12.7's offer of a free trial, which lifts the limit.
function getCallStatusFromPluginState(state: GlobalState, callButton: CallButtonAction, channelId: string): CallStatus {
    if (getChannelIdForCurrentCall(state) === channelId) {
        // The plugin's isConnecting, when it passes one, has already been asked. Without it, the client is joining when
        // someone else is already in the call.
        if (!callButton.isConnecting && isCallsClientConnecting(state)) {
            const currentUserId = getCurrentUserId(state);
            return hasCallSession(state, channelId, (userId) => Boolean(userId) && userId !== currentUserId) ? 'joining' : 'starting';
        }
        return 'connected';
    }

    const hasCall = callButton.channelHasCall ? callButton.channelHasCall(state, channelId) : channelHasCall(state, channelId) || hasCallSession(state, channelId, Boolean);
    if (!hasCall) {
        return 'idle';
    }
    return isCallAtParticipantLimit(state, channelId) && !isCloudStarter(state) ? 'full' : 'joinable';
}

// hasCallSession is whether anyone with a session in the channel's call, as the plugin's state lists them, matches.
function hasCallSession(state: GlobalState, channelId: string, matches: (userId: string) => boolean): boolean {
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => matches(session.user_id));
}

// useCallStatus is the call status for Mattermost Calls in the channel: idle when the plugin isn't offered there.
export default function useCallStatus(callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    return useSelector((state: GlobalState) => getCallStatus(state, callButton, channelId));
}
