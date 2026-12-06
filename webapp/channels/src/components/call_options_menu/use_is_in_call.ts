// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {channelHasCall, getSessionsInCalls} from 'selectors/calls';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

// hasStartCallMenu reports whether the plugin sent the extra menu actions. The menu is shown either way.
// These actions only add Copy call link, Call settings, or the plugin's own in-call check.
export function hasStartCallMenu(callButton?: CallButtonAction): boolean {
    return Boolean(callButton?.callSettingsAction || callButton?.isInCall || callButton?.getCallLink || callButton?.isConnecting);
}

// isInCall prefers the plugin's own answer, which covers starting and ringing before anyone has joined, and tells this
// client's call apart from one on the user's other devices. Without it, any session of the current user counts.
export function isInCall(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    if (!channelId) {
        return false;
    }
    if (callButton?.isInCall) {
        return callButton.isInCall(state, channelId);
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
    const userId = getCurrentUserId(state);
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => session.user_id && session.user_id !== userId);
}

// isCallConnecting is the plugin's answer to whether its call in this channel is starting or joining and has not
// connected yet. Only the plugin knows, so without isConnecting there is no connecting state.
export function isCallConnecting(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): boolean {
    return Boolean(channelId && callButton?.isConnecting?.(state, channelId));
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
