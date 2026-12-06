// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import semver from 'semver';

import type {CallsConfig, UserSessionState} from '@mattermost/calls-common/lib/types';

import {createSelector} from 'mattermost-redux/selectors/create_selector';

import {suitePluginIds} from 'utils/constants';

import type {GlobalState} from 'types/store';

const CALLS_PLUGIN = `plugins-${suitePluginIds.calls}`;

// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore
const pluginState = (state: GlobalState) => state[CALLS_PLUGIN];

export function isCallsEnabled(state: GlobalState, minVersion = '0.4.2') {
    return Boolean(state.plugins.plugins[suitePluginIds.calls] &&
        semver.gte(String(semver.clean(state.plugins.plugins[suitePluginIds.calls].version || '0.0.0')), minVersion));
}

// isCallsRingingEnabledOnServer is the flag for the ringing/notification feature in calls
export function isCallsRingingEnabledOnServer(state: GlobalState) {
    return Boolean(pluginState(state)?.callsConfig?.EnableRinging);
}

// isCallsPhoneDialingEnabled reports whether the calls plugin can place outbound phone calls
export function isCallsPhoneDialingEnabled(state: GlobalState) {
    return Boolean(pluginState(state)?.callsConfig?.EnableSIPOutbound);
}

// areGroupCallsAllowed is false when the license only allows calls in direct messages.
export function areGroupCallsAllowed(state: GlobalState): boolean {
    return Boolean(pluginState(state)?.callsConfig?.GroupCallsAllowed);
}

export function channelHasCall(state: GlobalState, channelId: string): boolean {
    return Boolean(channelId && pluginState(state)?.calls?.[channelId]);
}

// getConnectedCallChannelId is the channel of the call this client is connected to, or '' when none. It mirrors the
// Calls plugin's channelIDForCurrentCall: the live client first, then the desktop global widget's connection.
// Not memoised, since window.callsClient lives outside the store.
export function getConnectedCallChannelId(state: GlobalState): string {
    const callsClient = (window as unknown as {callsClient?: {channelID?: string}}).callsClient;
    return callsClient?.channelID || pluginState(state)?.clientStateReducer?.channelID || '';
}

// isCallsClientConnecting is true while this client is starting or joining a call and has not connected yet.
export function isCallsClientConnecting(state: GlobalState): boolean {
    return Boolean(pluginState(state)?.clientConnecting);
}

// getMaxCallParticipants is the participant limit for a call, or 0 when there is none.
export function getMaxCallParticipants(state: GlobalState): number {
    return pluginState(state)?.callsConfig?.MaxCallParticipants || 0;
}

// isCallFull reports whether the call in the channel has reached the participant limit, so no one else can join.
export function isCallFull(state: GlobalState, channelId: string): boolean {
    const max = getMaxCallParticipants(state);
    if (!channelId || max <= 0) {
        return false;
    }
    const users = new Set<string>();
    for (const session of Object.values(pluginState(state)?.sessions?.[channelId] ?? {}) as UserSessionState[]) {
        if (session.user_id) {
            users.add(session.user_id);
        }
    }
    return users.size >= max;
}

export const getSessionsInCalls = createSelector(
    'getSessionsInCalls',
    pluginState,
    (state): Record<string, Record<string, UserSessionState>> => {
        return state?.sessions || {};
    },
);

export const getCallsConfig = createSelector(
    'getCallsConfig',
    pluginState,
    (state): CallsConfig => {
        return state?.callsConfig || {};
    },
);

export function getCallsChannelState(state: GlobalState, channelId: string): {enabled?: boolean} {
    const callsState = pluginState(state);

    if (!callsState || !callsState.channels || !callsState.channels[channelId]) {
        return {};
    }

    return callsState.channels[channelId];
}

export function callsChannelExplicitlyEnabled(state: GlobalState, channelId: string) {
    return Boolean(getCallsChannelState(state, channelId).enabled);
}

export function callsChannelExplicitlyDisabled(state: GlobalState, channelId: string) {
    const enabled = getCallsChannelState(state, channelId).enabled;
    return (typeof enabled !== 'undefined') && !enabled;
}
