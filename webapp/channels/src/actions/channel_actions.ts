// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessage} from 'react-intl';
import {batchActions} from 'redux-batched-actions';

import {ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_START} from '@mattermost/types/access_control';
import type {Channel} from '@mattermost/types/channels';
import type {ServerError} from '@mattermost/types/errors';
import type {UserProfile} from '@mattermost/types/users';

import {PreferenceTypes} from 'mattermost-redux/action_types';
import * as ChannelActions from 'mattermost-redux/actions/channels';
import {savePreferences} from 'mattermost-redux/actions/preferences';
import {ensureDmGmDecisionsWith} from 'mattermost-redux/actions/render_permissions';
import {getChannelByName, getUnreadChannelIds, getChannel} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, isDmGmReadDeniedWith, isDmGmStartDeniedForUsers} from 'mattermost-redux/selectors/entities/render_permissions';
import {getCurrentTeamUrl, getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {loadNewDMIfNeeded, loadNewGMIfNeeded, loadProfilesForSidebar} from 'actions/user_actions';

import {getHistory} from 'utils/browser_history';
import {Constants, Preferences, NotificationLevels} from 'utils/constants';
import {getDirectChannelName} from 'utils/utils';

import type {ActionFuncAsync} from 'types/store';

// Starting a DM needs both dm_gm_start and dm_gm_read_access, so this doesn't claim the server's
// start-denial id.
export const START_DENIED_ERROR: ServerError = {message: 'A permission policy prevents starting this direct message.'};

// Returned instead when a rule about the people picked, rather than the user, refuses it.
export const START_DENIED_FOR_USERS_ERROR: ServerError = {message: 'A permission policy prevents starting a direct message with these people.'};

// Returned when a rule about the people in a conversation keeps the user from reading it.
export const READ_DENIED_FOR_USERS_ERROR: ServerError = {message: 'A permission policy prevents opening a direct message with these people.'};

// Shown where the user picks people to message when that would start a conversation.
export const startDeniedMessage = defineMessage({
    id: 'direct_channels.start_denied',
    defaultMessage: 'You can\'t start a conversation with this person.',
});

// Shown instead when a rule about the people picked, rather than the user, refuses it.
export const startDeniedForUsersMessage = defineMessage({
    id: 'direct_channels.start_denied_for_users',
    defaultMessage: 'You can\'t start a conversation with these people.',
});

export function openDirectChannelToUserId(userId: UserProfile['id']): ActionFuncAsync<Channel> {
    return async (dispatch, getState) => {
        const state = getState();
        const currentUserId = getCurrentUserId(state);
        const channelName = getDirectChannelName(currentUserId, userId);
        const channel = getChannelByName(state, channelName);

        // A rule about the person may decide, and is known only once asked for.
        const decisions = channel ? [ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS] : [ACCESS_CONTROL_ACTION_DM_GM_START, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS];
        await dispatch(ensureDmGmDecisionsWith(decisions, {other_user_ids: [userId]}));
        const current = getState();

        if (!channel) {
            // Checked here rather than left to the server, which would create the DM when only
            // Read is denied: one the user then couldn't see.
            if (!canStartDmGm(current, [userId])) {
                return {error: isDmGmStartDeniedForUsers(current, [userId]) ? START_DENIED_FOR_USERS_ERROR : START_DENIED_ERROR};
            }

            return dispatch(ChannelActions.createDirectChannel(currentUserId, userId));
        }

        // A cached DM opens without the server, so a Read rule about the person is checked here.
        if (isDmGmReadDeniedWith(current, [userId])) {
            return {error: READ_DENIED_FOR_USERS_ERROR};
        }

        const now = Date.now();
        const prefDirect = {
            category: Preferences.CATEGORY_DIRECT_CHANNEL_SHOW,
            name: userId,
            value: 'true',
        };
        const prefOpenTime = {
            category: Preferences.CATEGORY_CHANNEL_OPEN_TIME,
            name: channel.id,
            value: now.toString(),
        };
        const actions = [{
            type: PreferenceTypes.RECEIVED_PREFERENCES,
            data: [prefDirect],
        }, {
            type: PreferenceTypes.RECEIVED_PREFERENCES,
            data: [prefOpenTime],
        }];
        dispatch(batchActions(actions));

        dispatch(savePreferences(currentUserId, [
            {user_id: currentUserId, ...prefDirect},
            {user_id: currentUserId, ...prefOpenTime},
        ]));

        return {data: channel};
    };
}

export function openGroupChannelToUserIds(userIds: Array<UserProfile['id']>): ActionFuncAsync<Channel> {
    return async (dispatch, getState) => {
        // The server creates or reopens a GM whatever a Read rule about its members says, which
        // would leave the user with one they couldn't open.
        await dispatch(ensureDmGmDecisionsWith([ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS], {other_user_ids: userIds}));
        if (isDmGmReadDeniedWith(getState(), userIds)) {
            return {error: READ_DENIED_FOR_USERS_ERROR};
        }

        const result = await dispatch(ChannelActions.createGroupChannel(userIds));

        if (result.error) {
            getHistory().push(getCurrentTeamUrl(getState()));
        }

        return result;
    };
}

export function loadChannelsForCurrentUser(): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const unreads = getUnreadChannelIds(state);

        await dispatch(ChannelActions.fetchChannelsAndMembers(getCurrentTeamId(state)));
        for (const id of unreads) {
            const channel = getChannel(state, id);
            if (channel && channel.type === Constants.DM_CHANNEL) {
                dispatch(loadNewDMIfNeeded(channel.id));
            } else if (channel && channel.type === Constants.GM_CHANNEL) {
                dispatch(loadNewGMIfNeeded(channel.id));
            }
        }

        loadProfilesForSidebar();
        return {data: true};
    };
}

export function autocompleteChannels(term: string, success: (channels: Channel[]) => void, error?: (err: ServerError) => void): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();
        const teamId = getCurrentTeamId(state);
        if (!teamId) {
            return {data: false};
        }

        const {data, error: err} = await dispatch(ChannelActions.autocompleteChannels(teamId, term));
        if (data && success) {
            success(data);
        } else if (err && error) {
            error({id: err.server_error_id, ...err});
        }

        return {data: true};
    };
}

export function autocompleteActiveChannels(term: string, success: (channels: Channel[]) => void, error?: (err: ServerError) => void): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const teamId = getCurrentTeamId(state);
        if (!teamId) {
            return {data: false};
        }

        const {data, error: err} = await dispatch(ChannelActions.autocompleteChannels(teamId, term));
        if (data && success) {
            const activeChannels = data.filter((channel: Channel) => channel.delete_at === 0);
            success(activeChannels);
        } else if (err && error) {
            error({id: err.server_error_id, ...err});
        }

        return {data: true};
    };
}

export function autocompleteChannelsForSearch(term: string, success?: (channels: Channel[]) => void, error?: (err: ServerError) => void): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const teamId = getCurrentTeamId(state);

        if (!teamId) {
            return {data: false};
        }

        const {data, error: err} = await dispatch(ChannelActions.autocompleteChannelsForSearch(teamId, term));
        if (data && success) {
            success(data);
        } else if (err && error) {
            error({id: err.server_error_id, ...err});
        }
        return {data: true};
    };
}

export function autocompleteChannelsForSearchInTeam(term: string, teamId: string, success?: (channels: Channel[]) => void, error?: (err: ServerError) => void): ActionFuncAsync {
    return async (dispatch) => {
        if (!teamId) {
            return {data: false};
        }

        const {data, error: err} = await dispatch(ChannelActions.autocompleteChannelsForSearch(teamId, term));
        if (data && success) {
            success(data);
        } else if (err && error) {
            error({id: err.server_error_id, ...err});
        }
        return {data: true};
    };
}

export function addUsersToChannel(channelId: Channel['id'], userIds: Array<UserProfile['id']>): ActionFuncAsync {
    return async (dispatch) => {
        const error = await dispatch(ChannelActions.addChannelMembers(channelId, userIds));
        if (error) {
            return error;
        }
        return {data: true};
    };
}

export function unmuteChannel(userId: UserProfile['id'], channelId: Channel['id']) {
    return ChannelActions.updateChannelNotifyProps(userId, channelId, {
        mark_unread: NotificationLevels.ALL,
    });
}

export function muteChannel(userId: UserProfile['id'], channelId: Channel['id']) {
    return ChannelActions.updateChannelNotifyProps(userId, channelId, {
        mark_unread: NotificationLevels.MENTION,
    });
}

