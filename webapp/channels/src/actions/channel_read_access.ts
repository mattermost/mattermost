// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {batchActions} from 'redux-batched-actions';

import type {Channel} from '@mattermost/types/channels';

import {ChannelTypes} from 'mattermost-redux/action_types';
import {fetchMyCategories} from 'mattermost-redux/actions/channel_categories';
import {fetchAllMyTeamsChannels, fetchChannelsAndMembers} from 'mattermost-redux/actions/channels';
import {General} from 'mattermost-redux/constants';
import {getCurrentChannelId, getMyChannelMemberships} from 'mattermost-redux/selectors/entities/channels';
import {isPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {isDmGmReadDenied} from 'mattermost-redux/selectors/entities/render_permissions';

import {hideDirectAndGroupChannels} from 'actions/dm_gm_access';
import {redirectUserToDefaultTeam} from 'actions/global_actions';
import {openModal} from 'actions/views/modals';
import {closeRightHandSide} from 'actions/views/rhs';
import {getSelectedChannelId} from 'selectors/rhs';

import ChannelReadAccessDeniedModal from 'components/channel_read_access_denied_modal';

import {ModalIdentifiers} from 'utils/constants';

import type {DispatchFunc, GetStateFunc, ThunkActionFunc} from 'types/store';

function isConversation(channel: Channel): boolean {
    return channel.type === General.DM_CHANNEL || channel.type === General.GM_CHANNEL;
}

// A channel missing from the response only means "denied" if the response could have
// carried it. DMs and GMs are exempt from channel_read_access on the server, and the
// channel list omits archived channels whatever the policy says.
function isGoverned(channel: Channel): boolean {
    return !isConversation(channel) && channel.delete_at === 0;
}

/**
 * Drops the local copy of channels the session can no longer read. LEAVE_CHANNEL here is a
 * local reducer action only — no request is made, and the membership, followed threads, saved
 * posts and unread counts all survive on the server, so the channels reappear intact once
 * access returns.
 */
// conversations says which direct and group messages were lost, for the dialog: 'all' when the
// session's Read decision hides every one, 'one' when a rule about their members denies these.
export function dropChannelsLocally(channelIds: string[], {conversations}: {conversations?: 'all' | 'one'} = {}): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (channelIds.length === 0) {
            return;
        }

        const state = doGetState();
        const currentChannelId = getCurrentChannelId(state);

        doDispatch(batchActions(channelIds.map((channelId) => ({
            type: ChannelTypes.LEAVE_CHANNEL,
            data: {
                id: channelId,
                user_id: state.entities.users.currentUserId,
                team_id: state.entities.channels.channels[channelId]?.team_id,
            },
        }))));

        const rhsChannelId = getSelectedChannelId(state);
        if (rhsChannelId && channelIds.includes(rhsChannelId)) {
            doDispatch(closeRightHandSide());
        }

        if (currentChannelId && channelIds.includes(currentChannelId)) {
            doDispatch(openModal({
                modalId: ModalIdentifiers.CHANNEL_ACCESS_DENIED,
                dialogType: ChannelReadAccessDeniedModal,
                dialogProps: conversations ? {conversations} : {channelName: state.entities.channels.channels[currentChannelId]?.display_name},
            }));
            redirectUserToDefaultTeam();
        }
    };
}

async function restoreRegainedChannels(doDispatch: DispatchFunc, doGetState: GetStateFunc, channels: Channel[]): Promise<string[]> {
    const myMembers = getMyChannelMemberships(doGetState());
    const regained = channels.filter((channel) => isGoverned(channel) && !myMembers[channel.id]);
    if (regained.length === 0) {
        return [];
    }

    // The server filters both by read access, so neither brings back a channel still denied.
    const teamIds = new Set(regained.map((channel) => channel.team_id));
    const failedTeamIds = new Set<string>();
    await Promise.all([...teamIds].map(async (teamId) => {
        const results = await Promise.all([
            doDispatch(fetchChannelsAndMembers(teamId)),
            doDispatch(fetchMyCategories(teamId)),
        ]);
        if (results.some((result) => (result as {error?: unknown} | undefined)?.error)) {
            failedTeamIds.add(teamId);
        }
    }));

    // The channels that did not come back. The caller drops them again, so the next run
    // finds them without a membership and fetches both anew.
    const myMembersAfter = getMyChannelMemberships(doGetState());
    return regained.
        filter((channel) => failedTeamIds.has(channel.team_id) || !myMembersAfter[channel.id]).
        map((channel) => channel.id);
}

/**
 * Reconciles local channel state against the channels the server is still willing to
 * return. The server suppresses a denied channel rather than removing the user from
 * it, so dropping the local copy is what makes the channel disappear.
 *
 * Once the server returns a channel again, a later run reloads the membership and the
 * sidebar categories.
 */
async function reconcile(doDispatch: DispatchFunc, doGetState: GetStateFunc) {
    const knownChannelIds = Object.keys(getMyChannelMemberships(doGetState()));

    const {data: channels} = await doDispatch(fetchAllMyTeamsChannels());
    if (!channels) {
        // Dropping local state on a network error would hide channels the
        // policy still allows.
        return;
    }

    const stillAccessible = new Set((channels as Channel[]).map((channel) => channel.id));

    const notRestored = await restoreRegainedChannels(doDispatch, doGetState, channels as Channel[]);

    const after = doGetState();
    const missing = knownChannelIds.filter((channelId) => !stillAccessible.has(channelId) && after.entities.channels.channels[channelId]);
    const dropped = [
        ...missing.filter((channelId) => isGoverned(after.entities.channels.channels[channelId])),
        ...notRestored.filter((channelId) => Boolean(after.entities.channels.channels[channelId])),
    ];

    doDispatch(dropChannelsLocally(dropped));

    // The session's own Read decision hides every conversation. Otherwise the server leaves out
    // only those a Read rule about their members denies, so the ones missing go.
    if (isDmGmReadDenied(doGetState())) {
        doDispatch(hideDirectAndGroupChannels());
    } else if (isPermissionPoliciesEnabled(doGetState())) {
        const deniedConversations = missing.filter((channelId) => isConversation(after.entities.channels.channels[channelId]));
        doDispatch(dropChannelsLocally(deniedConversations, {conversations: 'one'}));
    }
}

// Set while a reconcile runs. A request made meanwhile can't rely on that run, whose
// response may predate the change behind the request, so it asks for one more; every
// request made during the same run shares it.
let running: Promise<void> | undefined;
let rerunRequested = false;

/**
 * Reconciles channel read access, one run at a time. The returned promise settles once
 * a run that started after the request has finished.
 */
export function reconcileChannelReadAccess(): ThunkActionFunc<Promise<void>> {
    return (doDispatch, doGetState) => {
        if (running) {
            rerunRequested = true;
            return running;
        }

        running = (async () => {
            try {
                do {
                    rerunRequested = false;

                    // eslint-disable-next-line no-await-in-loop
                    await reconcile(doDispatch, doGetState);
                } while (rerunRequested);
            } finally {
                running = undefined;
            }
        })();

        return running;
    };
}

const POLICY_EVENT_RECONCILE_MAX_DELAY_MS = 30 * 1000;

// Set while a jittered reconcile waits to start. Its fetch is still to come, so it
// already covers any request made meanwhile.
let pendingJitter: ReturnType<typeof setTimeout> | undefined;

/**
 * Reconciles after a random delay of up to 30 seconds. A policy event reaches every
 * affected client at once, and without the spread they would all fetch their channel
 * list in the same second.
 */
export function reconcileChannelReadAccessWithJitter(): ThunkActionFunc<void> {
    return (doDispatch) => {
        if (pendingJitter) {
            return;
        }

        pendingJitter = setTimeout(() => {
            pendingJitter = undefined;
            doDispatch(reconcileChannelReadAccess());
        }, Math.random() * POLICY_EVENT_RECONCILE_MAX_DELAY_MS);
    };
}
