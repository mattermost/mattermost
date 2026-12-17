// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import semver from 'semver';

import type {CallsConfig, UserSessionState} from '@mattermost/calls-common/lib/types';

import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getLicense} from 'mattermost-redux/selectors/entities/general';

import {LicenseSkus, suitePluginIds} from 'utils/constants';

import type {GlobalState} from 'types/store';

// Calls v1 and v2 ship as separate plugins that refuse to run alongside each other.
export function getCallsPluginId(state: GlobalState) {
    if (state.plugins?.plugins?.[suitePluginIds.callsV2]) {
        return suitePluginIds.callsV2;
    }
    return suitePluginIds.calls;
}

// eslint-disable-next-line @typescript-eslint/ban-ts-comment
// @ts-ignore
const pluginState = (state: GlobalState) => state[`plugins-${getCallsPluginId(state)}`];

export function isCallsEnabled(state: GlobalState, minVersion = '0.4.2') {
    const plugin = state.plugins.plugins[getCallsPluginId(state)];
    return Boolean(plugin && semver.gte(String(semver.clean(plugin.version || '0.0.0')), minVersion));
}

// isCallsRingingEnabledOnServer is the flag for the ringing/notification feature in calls
export function isCallsRingingEnabledOnServer(state: GlobalState) {
    return Boolean(pluginState(state)?.callsConfig?.EnableRinging);
}

// isCallsPhoneDialingEnabled reports whether the calls plugin can place outbound phone calls
export function isCallsPhoneDialingEnabled(state: GlobalState) {
    return Boolean(pluginState(state)?.callsConfig?.EnableSIPOutbound);
}

// TODO(MM-73083): areGroupCallsAllowed, channelHasCall, getSessionsInCalls, getChannelIdForCurrentCall,
// isCallsClientConnecting, isCloudStarter and isCallAtParticipantLimit serve only the call menu's fallback for Calls versions without
// isCallsAvailable, channelHasCall, isInCall and isConnecting. Remove them with it.

// getChannelIdForCurrentCall is the channel of this client's own call, connecting or connected, as Calls v1.12.7 reads
// it: its client, else its client state. A call the user is in on another device or tab isn't this client's.
export function getChannelIdForCurrentCall(state: GlobalState): string {
    const callsClient = (window as Window & {callsClient?: {channelID?: string}}).callsClient;
    return callsClient?.channelID || pluginState(state)?.clientStateReducer?.channelID || '';
}

// isCallsClientConnecting is whether this client is starting or joining a call, which doesn't say which.
export function isCallsClientConnecting(state: GlobalState): boolean {
    return Boolean(pluginState(state)?.clientConnecting);
}

// isCloudStarter is whether the workspace is on Cloud Starter, as Calls v1.12.7 tells: clicking Join on a full call
// there offers a free trial instead of ignoring the click.
export function isCloudStarter(state: GlobalState): boolean {
    const license = getLicense(state);
    return license?.Cloud === 'true' && license?.SkuShortName === LicenseSkus.Starter;
}

// isCallAtParticipantLimit is whether the channel's call holds as many people as MaxCallParticipants allows, counted as
// Calls v1.12.7 counts them: each user once, however many sessions they have. Zero means no limit.
export function isCallAtParticipantLimit(state: GlobalState, channelId: string): boolean {
    const max = pluginState(state)?.callsConfig?.MaxCallParticipants;
    if (!max || max <= 0) {
        return false;
    }
    const users = new Set(Object.values(getSessionsInCalls(state)[channelId] ?? {}).map((session) => session.user_id));
    return users.size >= max;
}

// areGroupCallsAllowed is false when the license only allows calls in direct messages. Calls versions before v1.0.0
// don't send GroupCallsAllowed, and had no such limit, so a missing value allows group calls.
export function areGroupCallsAllowed(state: GlobalState): boolean {
    return pluginState(state)?.callsConfig?.GroupCallsAllowed !== false;
}

export function channelHasCall(state: GlobalState, channelId: string): boolean {
    return Boolean(channelId && pluginState(state)?.calls?.[channelId]);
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
