// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import semver from 'semver';

import type {CallsConfig, UserSessionState} from '@mattermost/calls-common/lib/types';
import type {Channel} from '@mattermost/types/channels';

import {General} from 'mattermost-redux/constants';
import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {isCurrentLicenseCloud} from 'mattermost-redux/selectors/entities/cloud';
import {getLicense} from 'mattermost-redux/selectors/entities/general';
import {getCurrentUserId, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';

import {suitePluginIds} from 'utils/constants';
import {getIsStarterLicense} from 'utils/license_utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction, CallConnectingPhase} from 'types/store/plugins';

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
// whichever is installed. A registration with no start action counts as none: it has no call to start or join, so every
// control reads it as Calls not being installed rather than offering a button that can't be used or explained.
export const getMattermostCallsRegisteredCallButtonAction = createSelector(
    'getMattermostCallsRegisteredCallButtonAction',
    getAllPluginsRegisteringCallButtonAction,
    getCallsPluginId,
    (actions, callsPluginId) => actions.find((action) => action.pluginId === callsPluginId && action.startCallAction),
);

// getOtherPluginsCallButtonAction is what every calling plugin other than Mattermost Calls, v1 or v2, registered through
// registerCallButtonAction, such as Zoom. Each registration is its own entry.
export const getOtherPluginsCallButtonAction = createSelector(
    'getOtherPluginsCallButtonAction',
    getAllPluginsRegisteringCallButtonAction,
    getCallsPluginId,
    (actions, callsPluginId) => actions.filter((action) => action.pluginId !== callsPluginId),
);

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

// getChannelIdForCurrentCall is the channel of this client's own call, connecting or connected, as Calls reads it:
// its client, else its client state, else, while this client is still connecting, the channel Calls says it connects
// to. On Desktop the call runs in its own window, so until it has joined that last is the only place the channel is
// known; Calls older than connectingChannelID doesn't say, and a phone call being placed has no channel. A connected
// call's channel always wins. A call the user is in on another device or tab isn't this client's.
export function getChannelIdForCurrentCall(state: GlobalState): string {
    const callsClient = (window as Window & {callsClient?: {channelID?: string}}).callsClient;
    const callsState = pluginState(state);
    return callsClient?.channelID ||
        callsState?.clientStateReducer?.channelID ||
        (isCallsClientConnecting(state) && callsState?.connectingChannelID) ||
        '';
}

// isCallsClientConnecting is whether this client is starting or joining a call, which doesn't say which.
export function isCallsClientConnecting(state: GlobalState): boolean {
    return Boolean(pluginState(state)?.clientConnecting);
}

// isCallAtParticipantLimit follows Calls' isParticipantLimitReached and the server's join check: the call holds as many
// sessions as MaxCallParticipants allows, so a user on two devices counts twice. Zero means no limit.
export function isCallAtParticipantLimit(state: GlobalState, channelId: string): boolean {
    const max = getCallsConfig(state).MaxCallParticipants;
    return max > 0 && Object.keys(getSessionsInCalls(state)[channelId] ?? {}).length >= max;
}

// areGroupCallsAllowed is false when the license only allows calls in direct messages.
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
// count: Calls explains it when the button is clicked, and lets anyone join a call already going. The profile popover,
// whose click creates the DM first, also checks isCallStartBlockedByTestMode.
export function canMattermostCallsRunIn(state: GlobalState, channel?: Pick<Channel, 'id' | 'type'> | null): boolean {
    const {id, type} = channel ?? NEW_DM;
    return Boolean(getMattermostCallsRegisteredCallButtonAction(state)) &&
        isCallsEnabled(state) &&
        !callsChannelExplicitlyDisabled(state, id) &&
        (type === General.DM_CHANNEL || areGroupCallsAllowed(state));
}

// isCallStartBlockedByTestMode follows Calls' joinCall: in test mode only system admins can start a call, unless calls
// are turned on in the channel, and anyone else is shown a prompt instead. Anyone can join a call already going. A
// missing channel is a DM that doesn't exist yet, so it has neither.
export function isCallStartBlockedByTestMode(state: GlobalState, channel?: Pick<Channel, 'id'> | null): boolean {
    const id = channel?.id ?? '';
    return !getCallsConfig(state).DefaultEnabled &&
        !isCurrentUserSystemAdmin(state) &&
        !callsChannelExplicitlyEnabled(state, id) &&
        !channelHasCall(state, id);
}

// CallStatus is this client's place in the channel's call, read from the Calls plugin's state. Starting or joining
// comes first, so Start and Join can't be clicked again meanwhile. Full is a call to join that has no room left.
export type CallStatus = CallConnectingPhase | 'connected' | 'joinable' | 'full' | 'idle';

// getCallStatus follows Calls' own call button. This client is in the channel's call only when its own call is there,
// not when the user is in it on another device or tab, where they can still join from here. It connects while the
// plugin says so, which doesn't say whether it starts or joins: it joins when the call already has a session other than
// this client's own, including the user's own on another device or tab. A
// call with as many people as the plugin allows can't be joined, except on Cloud Starter, where clicking Join offers a
// free trial, which lifts the limit.
export function getCallStatus(state: GlobalState, callButton: CallButtonAction | undefined, channelId: string | undefined): CallStatus {
    if (!callButton || !channelId) {
        return 'idle';
    }

    if (getChannelIdForCurrentCall(state) === channelId) {
        if (isCallsClientConnecting(state)) {
            return hasOtherCallSession(state, channelId) ? 'joining' : 'starting';
        }
        return 'connected';
    }

    const hasCall = channelHasCall(state, channelId) || getCallSessions(state, channelId).some((session) => Boolean(session.user_id));
    if (!hasCall) {
        return 'idle';
    }
    if (isCallAtParticipantLimit(state, channelId) && !(isCurrentLicenseCloud(state) && getIsStarterLicense(getLicense(state)))) {
        return 'full';
    }
    return 'joinable';
}

// getCallSessions is the sessions in the channel's call, as the plugin's state lists them.
function getCallSessions(state: GlobalState, channelId: string): UserSessionState[] {
    return Object.values(getSessionsInCalls(state)[channelId] ?? {});
}

// hasOtherCallSession is whether the channel's call has a session that isn't this client's own while it connects. Where
// this client runs the call itself, Calls' client holds its session ID once the server gives one, and a client without
// one has no session yet. On Desktop the call runs in its own window, whose session this one learns only once it has
// joined, so until then any session of the user's own counts as this client's.
function hasOtherCallSession(state: GlobalState, channelId: string): boolean {
    const sessions = Object.entries(getSessionsInCalls(state)[channelId] ?? {}).filter(([, session]) => Boolean(session.user_id));
    const callsClient = (window as Window & {callsClient?: {getSessionID?: () => string | null}}).callsClient;
    if (callsClient) {
        const ownSessionId = callsClient.getSessionID?.() || '';
        return sessions.some(([sessionId]) => sessionId !== ownSessionId);
    }
    const currentUserId = getCurrentUserId(state);
    return sessions.some(([, session]) => session.user_id !== currentUserId);
}
