// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {channelHasCall, getConnectedCallChannelId, getSessionsInCalls, isCallsClientConnecting} from 'selectors/calls';

import {suitePluginIds} from 'utils/constants';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

// hasStartCallMenu reports whether the plugin sent the extra menu actions. The menu is shown either way.
// These actions only add Copy call link, Call settings, or the plugin's own in-call check.
export function hasStartCallMenu(callButton?: CallButtonAction): boolean {
    return Boolean(callButton?.callSettingsAction || callButton?.isInCall || callButton?.getCallLink || callButton?.isConnecting);
}

export function isCallsProvider(callButton?: CallButtonAction): boolean {
    return callButton?.pluginId === suitePluginIds.calls;
}

// isInCall prefers the plugin's own answer, which covers starting and ringing before anyone has joined.
// Without it, Mattermost Calls counts the call this client is connected to. A session on another device, such as
// the user's phone, is a call to join from here. Other plugins count any session of the current user.
export function isInCall(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId) {
        return false;
    }
    if (callButton?.isInCall) {
        return callButton.isInCall(state, channelId);
    }
    if (isCallsProvider(callButton)) {
        return getConnectedCallChannelId(state) === channelId;
    }
    const userId = getCurrentUserId(state);
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => session.user_id === userId);
}

// canJoinCall is a call already going in the channel that this client has not joined.
export function canJoinCall(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId || isInCall(state, callButton, channelId)) {
        return false;
    }
    if (channelHasCall(state, channelId)) {
        return true;
    }
    if (callButton?.isInCall) {
        return false;
    }
    const sessions = Object.values(getSessionsInCalls(state)[channelId] ?? {});
    if (isCallsProvider(callButton)) {
        return sessions.some((session) => session.user_id);
    }
    const userId = getCurrentUserId(state);
    return sessions.some((session) => session.user_id && session.user_id !== userId);
}

// isCallConnecting is true while a call in this channel is starting or joining and has not connected yet. It prefers
// the plugin's own answer. Without it, Mattermost Calls reads the plugin's connecting state, unless the plugin
// answers isInCall, which then covers connecting as being in the call.
export function isCallConnecting(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId) {
        return false;
    }
    if (callButton?.isConnecting) {
        return callButton.isConnecting(state, channelId);
    }
    if (callButton?.isInCall || !isCallsProvider(callButton) || !isCallsClientConnecting(state)) {
        return false;
    }
    const connectedChannelId = getConnectedCallChannelId(state);
    return !connectedChannelId || connectedChannelId === channelId;
}

export function useJoinableCall(callButton: CallButtonAction | undefined, channelId: string | undefined, enabled = true): boolean {
    return useSelector((state: GlobalState) => enabled && canJoinCall(state, callButton, channelId));
}

export function useCallConnecting(callButton: CallButtonAction | undefined, channelId: string | undefined, enabled = true): boolean {
    return useSelector((state: GlobalState) => enabled && isCallConnecting(state, callButton, channelId));
}

export default function useIsInCall(callButton: CallButtonAction | undefined, channelId: string | undefined, enabled = true): boolean {
    return useSelector((state: GlobalState) => enabled && isInCall(state, callButton, channelId));
}
