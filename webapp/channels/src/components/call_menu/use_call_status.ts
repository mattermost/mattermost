// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {channelHasCall, getSessionsInCalls} from 'selectors/calls';

import type {GlobalState} from 'types/store';
import type {CallButtonAction, CallConnectingPhase} from 'types/store/plugins';

// CallStatus is this client's place in the channel's call. Starting or joining comes first, so Start and Join can't be
// clicked again meanwhile, even once the plugin also counts the client as in the call. Only the plugin knows it is
// connecting, so without isConnecting there is no starting or joining status.
export type CallStatus = CallConnectingPhase | 'connected' | 'joinable' | 'idle';

export function getCallStatus(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    if (!callButton || !channelId) {
        return 'idle';
    }
    const connecting = callButton.isConnecting?.(state, channelId);
    if (connecting) {
        return connecting;
    }

    // TODO(MM-73083): remove the fallbacks below, which read the plugin's state directly, once every supported Calls
    // version passes isInCall and channelHasCall.
    const currentUserId = getCurrentUserId(state);

    // The plugin's isInCall covers starting and ringing before anyone has joined, and tells this client's call apart
    // from one on the user's other devices. Without it, any session of the current user counts.
    const inCall = callButton.isInCall ? callButton.isInCall(state, channelId) : hasCallSession(state, channelId, (userId) => userId === currentUserId);
    if (inCall) {
        return 'connected';
    }

    // The plugin's channelHasCall says whether a call is going in the channel. Without it, a call in the plugin's state
    // counts, and so does another user's session, unless the plugin answers isInCall, whose calls are the only ones to
    // trust.
    if (callButton.channelHasCall) {
        return callButton.channelHasCall(state, channelId) ? 'joinable' : 'idle';
    }
    if (channelHasCall(state, channelId)) {
        return 'joinable';
    }
    if (!callButton.isInCall && hasCallSession(state, channelId, (userId) => Boolean(userId) && userId !== currentUserId)) {
        return 'joinable';
    }
    return 'idle';
}

// hasCallSession is whether anyone with a session in the channel's call, as the plugin's state lists them, matches.
function hasCallSession(state: GlobalState, channelId: string, matches: (userId: string) => boolean): boolean {
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => matches(session.user_id));
}

// useCallStatus is the call status for Mattermost Calls in the channel: idle when the plugin isn't offered there.
export default function useCallStatus(callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    return useSelector((state: GlobalState) => getCallStatus(state, callButton, channelId));
}
