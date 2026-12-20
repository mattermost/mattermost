// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useSelector} from 'react-redux';

import {isCurrentLicenseCloud} from 'mattermost-redux/selectors/entities/cloud';
import {getLicense} from 'mattermost-redux/selectors/entities/general';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {
    channelHasCall,
    getChannelIdForCurrentCall,
    getSessionsInCalls,
    isCallAtParticipantLimit,
    isCallsClientConnecting,
} from 'selectors/calls';

import {getIsStarterLicense} from 'utils/license_utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction, CallConnectingPhase} from 'types/store/plugins';

// CallStatus is this client's place in the channel's call, read from the Calls plugin's state. Starting or joining
// comes first, so Start and Join can't be clicked again meanwhile. Full is a call to join that has no room left.
export type CallStatus = CallConnectingPhase | 'connected' | 'joinable' | 'full' | 'idle';

// getCallStatus follows Calls' own call button. This client is in the channel's call only when its own call is there,
// not when the user is in it on another device or tab, where they can still join from here. It connects while the
// plugin says so, which doesn't say whether it starts or joins: it joins when someone else is already in the call. A
// call with as many people as the plugin allows can't be joined, except on Cloud Starter, where clicking Join offers a
// free trial, which lifts the limit.
export function getCallStatus(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    if (!callButton || !channelId) {
        return 'idle';
    }

    if (getChannelIdForCurrentCall(state) === channelId) {
        if (isCallsClientConnecting(state)) {
            const currentUserId = getCurrentUserId(state);
            return hasCallSession(state, channelId, (userId) => Boolean(userId) && userId !== currentUserId) ? 'joining' : 'starting';
        }
        return 'connected';
    }

    const hasCall = channelHasCall(state, channelId) || hasCallSession(state, channelId, Boolean);
    if (!hasCall) {
        return 'idle';
    }
    return isCallAtParticipantLimit(state, channelId) && !isCloudStarter(state) ? 'full' : 'joinable';
}

// isCloudStarter is whether the workspace is on Cloud Starter, as Calls tells.
function isCloudStarter(state: GlobalState): boolean {
    return isCurrentLicenseCloud(state) && getIsStarterLicense(getLicense(state));
}

// hasCallSession is whether anyone with a session in the channel's call, as the plugin's state lists them, matches.
function hasCallSession(state: GlobalState, channelId: string, matches: (userId: string) => boolean): boolean {
    return Object.values(getSessionsInCalls(state)[channelId] ?? {}).some((session) => matches(session.user_id));
}

// useCallStatus is the call status for Mattermost Calls in the channel: idle when the plugin isn't offered there.
export default function useCallStatus(callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    return useSelector((state: GlobalState) => getCallStatus(state, callButton, channelId));
}
