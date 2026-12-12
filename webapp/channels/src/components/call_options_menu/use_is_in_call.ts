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
    return Boolean(callButton?.callSettingsAction || callButton?.isInCall || callButton?.getCallLink);
}

// isInCall prefers the plugin's own answer, which covers starting and ringing before anyone has joined.
// Without it, only a session belonging to the current user counts. Someone else's call is a call to join.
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

// canJoinCall is a call already going in the channel that this user has not joined.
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

export function useJoinableCall(callButton: CallButtonAction | undefined, channelId: string | undefined, enabled = true): boolean {
    return useSelector((state: GlobalState) => enabled && canJoinCall(state, callButton, channelId));
}

export default function useIsInCall(callButton: CallButtonAction | undefined, channelId: string | undefined, enabled = true): boolean {
    return useSelector((state: GlobalState) => enabled && isInCall(state, callButton, channelId));
}
