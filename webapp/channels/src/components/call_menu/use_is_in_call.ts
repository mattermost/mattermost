// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {channelHasCall, getSessionsInCalls} from 'selectors/calls';

import type {GlobalState} from 'types/store';
import type {CallButtonAction, CallConnectingPhase} from 'types/store/plugins';

// isInCall prefers the plugin's own answer, which covers starting and ringing before anyone has joined, and tells this
// client's call apart from one on the user's other devices. Without it, any session of the current user counts.
export function isInCall(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId) {
        return false;
    }
    if (callButton?.isInCall) {
        return callButton.isInCall(state, channelId);
    }

    // TODO(MM-73083): remove this fallback once every supported Calls version passes isInCall.
    const userId = getCurrentUserId(state);
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => session.user_id === userId);
}

// canJoinCall is a call already going in the channel that this client has not joined.
export function canJoinCall(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId || isInCall(state, callButton, channelId)) {
        return false;
    }
    return hasCallToJoin(state, callButton, channelId);
}

// hasCallToJoin is whether there's a call going in the channel, for a client already known not to be in it. It
// prefers the plugin's answer; reading the plugin's state directly is for Calls versions that don't give one.
function hasCallToJoin(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string): boolean {
    if (callButton?.channelHasCall) {
        return callButton.channelHasCall(state, channelId);
    }

    // TODO(MM-73083): remove this fallback once every supported Calls version passes channelHasCall.
    if (channelHasCall(state, channelId)) {
        return true;
    }
    if (callButton?.isInCall) {
        return false;
    }
    const userId = getCurrentUserId(state);
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => session.user_id && session.user_id !== userId);
}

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
    if (isInCall(state, callButton, channelId)) {
        return 'connected';
    }
    return hasCallToJoin(state, callButton, channelId) ? 'joinable' : 'idle';
}

// useCallStatus is the call status for Mattermost Calls in the channel: idle when the plugin isn't offered there.
export default function useCallStatus(callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    return useSelector((state: GlobalState) => getCallStatus(state, callButton, channelId));
}
