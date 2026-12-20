// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import semver from 'semver';

import type {CallsConfig, UserSessionState} from '@mattermost/calls-common/lib/types';
import type {Channel} from '@mattermost/types/channels';

import {General} from 'mattermost-redux/constants';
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

// getAllPluginsRegisteringCallButtonAction is what every plugin registered through registerCallButtonAction: Mattermost
// Calls and any other calling plugin, such as Zoom. Each registration is its own entry.
export const getAllPluginsRegisteringCallButtonAction = createSelector(
    'getAllPluginsRegisteringCallButtonAction',
    (state: GlobalState) => state.plugins.components.CallButton,
    (components = []) => {
        return components;
    },
);

// getMattermostCallsRegisteredCallButtonAction is the call button action Mattermost Calls registered, from Calls v1 or v2,
// whichever is installed.
export const getMattermostCallsRegisteredCallButtonAction = createSelector(
    'getMattermostCallsRegisteredCallButtonAction',
    getAllPluginsRegisteringCallButtonAction,
    getCallsPluginId,
    (actions, callsPluginId) => actions.find((action) => action.pluginId === callsPluginId),
);

export function hasMattermostCallsRegisteredCallButtonAction(state: GlobalState) {
    return Boolean(getMattermostCallsRegisteredCallButtonAction(state));
}

// getOtherPluginsCallButtonAction is what every calling plugin other than Mattermost Calls, v1 or v2, registered through
// registerCallButtonAction, such as Zoom. Each registration is its own entry.
export const getOtherPluginsCallButtonAction = createSelector(
    'getOtherPluginsCallButtonAction',
    getAllPluginsRegisteringCallButtonAction,
    getCallsPluginId,
    (actions, callsPluginId) => actions.filter((action) => action.pluginId !== callsPluginId),
);

export function hasOtherPluginsRegisteredCallButtonAction(state: GlobalState) {
    return getOtherPluginsCallButtonAction(state).length > 0;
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

// A DM that doesn't exist yet, as Calls is asked about it.
const NEW_DM: Pick<Channel, 'id' | 'type'> = {id: '', type: General.DM_CHANNEL};

// canMattermostCallsRunIn is the one guard for Mattermost Calls in the channel header and the profile popover alike:
// Calls, v1 or v2, is on and registered a call button, and it says calls are available in the channel, such as not
// turned off there and allowed by the license. A missing channel is a DM that doesn't exist yet. Test mode doesn't
// count: Calls explains it when the button is clicked, and lets anyone join a call already going. Calls versions that
// don't pass isCallsAvailable have their state read directly.
export function canMattermostCallsRunIn(state: GlobalState, channel?: Pick<Channel, 'id' | 'type'> | null): boolean {
    const callButtonAction = getMattermostCallsRegisteredCallButtonAction(state);
    if (!callButtonAction || !isCallsEnabled(state)) {
        return false;
    }
    const target = channel ?? NEW_DM;
    if (callButtonAction.isCallsAvailable) {
        return callButtonAction.isCallsAvailable(state, target);
    }

    // TODO(MM-73083): remove this fallback once every supported Calls version passes isCallsAvailable.
    return !callsChannelExplicitlyDisabled(state, target.id) && (target.type === General.DM_CHANNEL || areGroupCallsAllowed(state));
}
