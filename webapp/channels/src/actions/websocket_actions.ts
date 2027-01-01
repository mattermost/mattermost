// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/* eslint-disable max-lines */

import React from 'react';
import {batchActions} from 'redux-batched-actions';

import type {WebSocketMessage, WebSocketMessages} from '@mattermost/client';
import {WebSocketEvents} from '@mattermost/client';
import {AlertCircleOutlineIcon, InformationOutlineIcon} from '@mattermost/compass-icons/components';
import {
    ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS,
    ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
    ACCESS_CONTROL_ACTION_DOWNLOAD_FILE,
    ACCESS_CONTROL_DM_GM_ACTIONS,
    ACCESS_CONTROL_PERMISSION_ACTIONS,
    ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION,
    ACCESS_CONTROL_SYSTEM_RESOURCE_ID,
} from '@mattermost/types/access_control';
import type {ChannelBookmarkWithFileInfo, UpdateChannelBookmarkResponse} from '@mattermost/types/channel_bookmarks';
import type {Channel, ChannelJoinRequest, ChannelMembership} from '@mattermost/types/channels';
import type {Draft} from '@mattermost/types/drafts';
import type {Emoji} from '@mattermost/types/emojis';
import {FileDownloadTypes} from '@mattermost/types/files';
import type {Group, GroupMember} from '@mattermost/types/groups';
import type {OpenDialogRequest} from '@mattermost/types/integrations';
import type {Job} from '@mattermost/types/jobs';
import type {Post, PostAcknowledgement} from '@mattermost/types/posts';
import type {PreferenceType} from '@mattermost/types/preferences';
import {supportsHierarchy, type PropertyField, type PropertyFieldsScope, type PropertyValue} from '@mattermost/types/properties';
import {SESSION_ATTRIBUTES_OBJECT_TYPE, USER_OBJECT_TYPE} from '@mattermost/types/properties_user';
import type {Reaction} from '@mattermost/types/reactions';
import type {Role} from '@mattermost/types/roles';
import type {ScheduledPost} from '@mattermost/types/schedule_post';
import type {GlobalState} from '@mattermost/types/store';
import type {Team, TeamMembership} from '@mattermost/types/teams';
import type {UserThread} from '@mattermost/types/threads';

import type {MMReduxAction} from 'mattermost-redux/action_types';
import {
    ChannelTypes,
    EmojiTypes,
    FileTypes,
    GroupTypes,
    JobTypes,
    PostTypes,
    TeamTypes,
    UserTypes,
    RoleTypes,
    GeneralTypes,
    IntegrationTypes,
    PreferenceTypes,
    AppsTypes,
    CloudTypes,
    ChannelBookmarkTypes,
    PropertyTypes,
    ScheduledPostTypes,
    ContentFlaggingTypes,
} from 'mattermost-redux/action_types';
import {getStandardAnalytics} from 'mattermost-redux/actions/admin';
import {fetchAppBindings, fetchRHSAppsBindings} from 'mattermost-redux/actions/apps';
import {addChannelToInitialCategory, fetchMyCategories, handleManagedCategoryPropertyValuesUpdated, receivedCategoryOrder} from 'mattermost-redux/actions/channel_categories';
import {
    getChannelAndMyMember,
    getChannelMember,
    getMyChannelMember,
    getChannelStats,
    markMultipleChannelsAsRead,
    getChannelMemberCountsByGroup,
    fetchAllMyChannelMembers,
    fetchChannelsAndMembers,
} from 'mattermost-redux/actions/channels';
import {clearErrors, logError} from 'mattermost-redux/actions/errors';
import {setServerVersion, getClientConfig, getCustomProfileAttributeFields} from 'mattermost-redux/actions/general';
import {getGroup as fetchGroup} from 'mattermost-redux/actions/groups';
import {getServerLimits} from 'mattermost-redux/actions/limits';
import {
    getCustomEmojiForReaction,
    getPosts,
    getPostsAround,
    getPostThread,
    getPostThreads,
    postDeleted,
    receivedNewPost,
    receivedPost,
    resetReloadPostsInChannel,
    resetReloadPostsInTranslatedChannels,
} from 'mattermost-redux/actions/posts';
import {
    fetchPropertyFields,
    fetchPropertyValues,
    fetchSystemPropertyValues,
} from 'mattermost-redux/actions/properties';
import {getRecap} from 'mattermost-redux/actions/recaps';
import {invalidateDmGmContextDecisions, invalidateRenderDecisionsForChannel, clearRenderDecisions} from 'mattermost-redux/actions/render_permissions';
import {loadRolesIfNeeded} from 'mattermost-redux/actions/roles';
import {fetchTeamScheduledPosts} from 'mattermost-redux/actions/scheduled_posts';
import {fetchChannelRemotes} from 'mattermost-redux/actions/shared_channels';
import {batchFetchStatusesProfilesGroupsFromPosts} from 'mattermost-redux/actions/status_profile_polling';
import * as TeamActions from 'mattermost-redux/actions/teams';
import {
    getThread as fetchThread,
    getCountsAndThreadsSince,
    handleAllMarkedRead,
    handleReadChanged,
    handleFollowChanged,
    handleThreadArrived,
    handleAllThreadsInChannelMarkedRead,
    updateThreadRead,
    decrementThreadCounts,
} from 'mattermost-redux/actions/threads';
import {
    checkForModifiedUsers,
    getCustomProfileAttributeValues,
    getUser as loadUser,
} from 'mattermost-redux/actions/users';
import {removeNotVisibleUsers} from 'mattermost-redux/actions/websocket';
import {Client4} from 'mattermost-redux/client';
import {General, Permissions} from 'mattermost-redux/constants';
import {ACCESS_CONTROL_PROPERTY_GROUP} from 'mattermost-redux/constants/properties';
import {appsEnabled} from 'mattermost-redux/selectors/entities/apps';
import {
    getChannel,
    getChannelMembersInChannels,
    getChannelsInTeam,
    getCurrentChannel,
    getCurrentChannelId,
    getMyChannelMemberships,
    getRedirectChannelNameForTeam,
    hasAutotranslationBecomeEnabled,
} from 'mattermost-redux/selectors/entities/channels';
import {getIsUserStatusesConfigEnabled} from 'mattermost-redux/selectors/entities/common';
import {getConfig, getCustomProfileAttributes, getFeatureFlagValue, getLicense, isChannelPermissionActionsEnabled, isPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getGroup} from 'mattermost-redux/selectors/entities/groups';
import {getPost, getMostRecentPostIdInChannel, getTeamIdFromPost} from 'mattermost-redux/selectors/entities/posts';
import {isCollapsedThreadsEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {getPropertyFieldById, getPropertyGroupById, getPropertyGroupByName} from 'mattermost-redux/selectors/entities/properties';
import {hasDeniedSessionDecision, hasDmGmContextDecisions, isDmGmReadDenied} from 'mattermost-redux/selectors/entities/render_permissions';
import {haveISystemPermission, haveITeamPermission} from 'mattermost-redux/selectors/entities/roles';
import {getScheduledPostTeamId, isScheduledPostsEnabled} from 'mattermost-redux/selectors/entities/scheduled_posts';
import {
    getTeamIdByChannelId,
    getMyTeams,
    getCurrentTeamId,
    getCurrentTeamUrl,
    getTeam,
    getRelativeTeamUrl,
} from 'mattermost-redux/selectors/entities/teams';
import {getNewestThreadInTeam, getThread, getThreads} from 'mattermost-redux/selectors/entities/threads';
import {getCurrentUser, getCurrentUserId, getUser, getIsManualStatusForUserId, isCurrentUserSystemAdmin} from 'mattermost-redux/selectors/entities/users';
import {hasV3Rules} from 'mattermost-redux/utils/property_utils';
import {isGuest} from 'mattermost-redux/utils/user_utils';

import {handlePostExpired} from 'actions/burn_on_read_deletion';
import {handleBurnOnReadPostRevealed, handleBurnOnReadAllRevealed} from 'actions/burn_on_read_websocket';
import {loadChannelsForCurrentUser} from 'actions/channel_actions';
import {reconcileChannelReadAccess, reconcileChannelReadAccessWithJitter} from 'actions/channel_read_access';
import {
    getTeamsUsage,
} from 'actions/cloud';
import {fetchDmGmAccess} from 'actions/dm_gm_access';
import {loadCustomEmojisIfNeeded} from 'actions/emoji_actions';
import {redirectUserToDefaultTeam} from 'actions/global_actions';
import {sendDesktopNotification} from 'actions/notification_actions';
import {handleNewPost} from 'actions/post_actions';
import * as StatusActions from 'actions/status_actions';
import {setGlobalItem} from 'actions/storage';
import {loadProfilesForDM, loadProfilesForGM, loadProfilesForSidebar} from 'actions/user_actions';
import {loadUnreads, syncPostsInChannel} from 'actions/views/channel';
import {setGlobalDraft, transformServerDraft} from 'actions/views/drafts';
import {openModal, closeModal} from 'actions/views/modals';
import {closeRightHandSide} from 'actions/views/rhs';
import {resetWsErrorCount} from 'actions/views/system';
import {updateThreadLastOpened} from 'actions/views/threads';
import {getConnectionId} from 'selectors/general';
import {getCurrentLocale} from 'selectors/i18n';
import {getSelectedChannelId, getSelectedPost} from 'selectors/rhs';
import {isThreadOpen, isThreadManuallyUnread} from 'selectors/views/threads';
import store from 'stores/redux_store';

import {
    CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
    CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
    CLASSIFICATIONS_FIELD_TARGET_TYPE,
    CLASSIFICATIONS_FIELD_TARGET_ID,
} from 'components/admin_console/classification_markings/utils';
import {notifyAttributeFieldChanged} from 'components/admin_console/global_attributes/listing_events';
import {EntityType, invalidateAccessControlAttributesCache} from 'components/common/hooks/useAccessControlAttributes';
import DialogRouter from 'components/dialog_router';
import InfoToast from 'components/info_toast/info_toast';
import {clearGraphOptionNamesForField, commitGraphOptionNames} from 'components/property_fields/graph/use_graph_option_names';
import RemovedFromChannelModal from 'components/removed_from_channel_modal';

import WebSocketClient from 'client/web_websocket_client';
import {loadPlugin, loadPluginsIfNecessary, removePlugin} from 'plugins';
import {getHistory} from 'utils/browser_history';
import {ActionTypes, Constants, AnnouncementBarMessages, SocketEvents, UserStatuses, ModalIdentifiers, PageLoadContext} from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {getIntl} from 'utils/i18n';
import {MAX_OPEN_DIALOGS, getOpenDialogCount} from 'utils/interactive_dialog';
import {isEnterpriseLicense} from 'utils/license_utils';
import {isChannelPopoutWindow} from 'utils/popouts/popout_windows';
import {isWithheldPropertyValue} from 'utils/properties';
import {getSiteURL} from 'utils/url';

import type {ActionFunc, ThunkActionFunc} from 'types/store';

import {temporarilySetPageLoadContext} from './telemetry_actions';

const dispatch = store.dispatch;
const getState = store.getState;

const MAX_WEBSOCKET_FAILS = 7;

const pluginEventHandlers: Record<string, Record<string, (msg: WebSocketMessages.Unknown) => void>> = {};

let awaitingReconnectHello = false;
let missedMessagesOnReconnect = false;
let retriedMissingChannelPostsForId = '';
let retriedMissingChannelPostsToken = 0;

export function initialize() {
    if (!window.WebSocket) {
        // eslint-disable-next-line no-console
        console.log('Browser does not support WebSocket');
        return;
    }

    // eslint-disable-next-line no-console
    console.log('Initializing or re-initializing WebSocket');

    const config = getConfig(getState());
    let connUrl = '';
    if (config.WebsocketURL) {
        connUrl = config.WebsocketURL;
    } else {
        const url = new URL(getSiteURL());

        // replace the protocol with a websocket one
        if (url.protocol === 'https:') {
            url.protocol = 'wss:';
        } else {
            url.protocol = 'ws:';
        }

        // append a port number if one isn't already specified
        if (!(/:\d+$/).test(url.host)) {
            if (url.protocol === 'wss:') {
                url.host += ':' + config.WebsocketSecurePort;
            } else {
                url.host += ':' + config.WebsocketPort;
            }
        }

        connUrl = url.toString();
    }

    // Strip any trailing slash before appending the pathname below.
    if (connUrl.length > 0 && connUrl[connUrl.length - 1] === '/') {
        connUrl = connUrl.substring(0, connUrl.length - 1);
    }

    connUrl += Client4.getUrlVersion() + '/websocket';

    awaitingReconnectHello = false;
    missedMessagesOnReconnect = false;
    retriedMissingChannelPostsForId = '';
    retriedMissingChannelPostsToken++;

    WebSocketClient.addMessageListener(handleEvent);
    WebSocketClient.addFirstConnectListener(handleFirstConnect);
    WebSocketClient.addReconnectListener(handleReconnect);
    WebSocketClient.addMissedMessageListener(restart);
    WebSocketClient.addCloseListener(handleClose);

    WebSocketClient.initialize(connUrl, undefined, true);
}

export function close() {
    WebSocketClient.close();

    WebSocketClient.removeMessageListener(handleEvent);
    WebSocketClient.removeFirstConnectListener(handleFirstConnect);
    WebSocketClient.removeReconnectListener(handleReconnect);
    WebSocketClient.removeMissedMessageListener(restart);
    WebSocketClient.removeCloseListener(handleClose);

    awaitingReconnectHello = false;
    missedMessagesOnReconnect = false;
    retriedMissingChannelPostsForId = '';
    retriedMissingChannelPostsToken++;
}

const pluginReconnectHandlers: Record<string, () => void> = {};

export function registerPluginReconnectHandler(pluginId: string, handler: () => void) {
    pluginReconnectHandlers[pluginId] = handler;
}

export function unregisterPluginReconnectHandler(pluginId: string) {
    Reflect.deleteProperty(pluginReconnectHandlers, pluginId);
}

function handleReconnect() {
    awaitingReconnectHello = true;
    retriedMissingChannelPostsForId = '';

    dispatch(batchActions([
        {
            type: GeneralTypes.WEBSOCKET_SUCCESS,
            timestamp: Date.now(),
        },
        resetWsErrorCount(),
        clearErrors(),
    ]));

    // A lossless WebSocket resume does not replay a failed initial REST post load.
    const state = getState();
    const currentTeamId = getCurrentTeamId(state);
    const currentChannelId = getCurrentChannelId(state);
    if (currentTeamId && currentChannelId && !state.entities.posts.postsInChannel[currentChannelId]) {
        const token = ++retriedMissingChannelPostsToken;
        retriedMissingChannelPostsForId = currentChannelId;
        const clearRetriedChannel = () => {
            if (retriedMissingChannelPostsToken === token) {
                retriedMissingChannelPostsForId = '';
            }
        };
        Promise.resolve(dispatch(getPosts(currentChannelId))).then(clearRetriedChannel, clearRetriedChannel);
    }
}

function restart() {
    missedMessagesOnReconnect = true;

    // We fetch the client config again on the server restart.
    dispatch(getClientConfig());
}

export function reconnect() {
    // eslint-disable-next-line
    console.log('Reconnecting WebSocket');

    temporarilySetPageLoadContext(PageLoadContext.RECONNECT);

    dispatch({
        type: GeneralTypes.WEBSOCKET_SUCCESS,
        timestamp: Date.now(),
    });

    const state = getState();
    const currentTeamId = getCurrentTeamId(state);
    if (currentTeamId) {
        const currentUserId = getCurrentUserId(state);
        const currentChannelId = getCurrentChannelId(state);
        const mostRecentId = getMostRecentPostIdInChannel(state, currentChannelId);
        const mostRecentPost = mostRecentId && getPost(state, mostRecentId);

        if (appsEnabled(state)) {
            dispatch(handleRefreshAppsBindings());
        }

        // Access can change while disconnected, and fetchAllMyTeamsChannels adds
        // what is visible but never drops what no longer is. reconcileChannelReadAccess
        // does that fetch itself and then drops what the server stopped returning, so
        // it stands in for the plain refresh rather than running alongside it.
        dispatch(reconcileChannelReadAccess());
        dispatch(fetchDmGmAccess());
        if (isScheduledPostsEnabled(state)) {
            dispatch(fetchTeamScheduledPosts(currentTeamId, true, true));
        }
        dispatch(fetchAllMyChannelMembers());
        dispatch(fetchMyCategories(currentTeamId));
        loadProfilesForSidebar();

        if (mostRecentPost) {
            dispatch(syncPostsInChannel(currentChannelId, mostRecentPost.create_at));
        } else if (currentChannelId && currentChannelId !== retriedMissingChannelPostsForId) {
            // if network timed-out the first time when loading a channel
            // we can request for getPosts again when socket is connected
            dispatch(getPosts(currentChannelId));
        }
        retriedMissingChannelPostsForId = '';

        const enabledUserStatuses = getIsUserStatusesConfigEnabled(state);
        if (enabledUserStatuses) {
            dispatch(StatusActions.addVisibleUsersInCurrentChannelAndSelfToStatusPoll());
        }

        const crtEnabled = isCollapsedThreadsEnabled(state);
        dispatch(TeamActions.getMyTeamUnreads(crtEnabled));
        if (crtEnabled) {
            const teams = getMyTeams(state);
            syncThreads(currentTeamId, currentUserId);

            for (const team of teams) {
                if (team.id === currentTeamId) {
                    continue;
                }
                syncThreads(team.id, currentUserId);
            }
        }

        // Re-syncing the current channel and team ids.
        WebSocketClient.updateActiveChannel(currentChannelId);
        WebSocketClient.updateActiveTeam(currentTeamId);
    }

    loadPluginsIfNecessary();

    Object.values(pluginReconnectHandlers).forEach((handler) => {
        if (handler && typeof handler === 'function') {
            handler();
        }
    });

    // Refresh custom profile attributes on reconnect
    if (isEnterpriseLicense(getLicense(state))) {
        dispatch(getCustomProfileAttributeFields());
    }

    // Refresh classification fields on reconnect when the feature flag is active
    const classificationMarkings = getFeatureFlagValue(state, 'ClassificationMarkings') === 'true';
    if (classificationMarkings) {
        dispatch(
            fetchPropertyFields(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_TEMPLATE_OBJECT_TYPE,
                {targetType: CLASSIFICATIONS_FIELD_TARGET_TYPE, targetId: CLASSIFICATIONS_FIELD_TARGET_ID},
            ),
        );
        dispatch(
            fetchPropertyFields(
                ACCESS_CONTROL_PROPERTY_GROUP,
                CLASSIFICATIONS_SYSTEM_OBJECT_TYPE,
                {targetType: CLASSIFICATIONS_FIELD_TARGET_TYPE, targetId: CLASSIFICATIONS_FIELD_TARGET_ID},
            ),
        );
    }

    // Classification Markings needs the system values; anyone else who cached them
    // (a channel field's parent rule) fetched them once, so a value raised while
    // the socket was down would keep hiding channel options it now allows.
    if (classificationMarkings || state.entities.properties.values.byTargetId.system) {
        dispatch(fetchSystemPropertyValues(ACCESS_CONTROL_PROPERTY_GROUP));
    }

    if (state.websocket.lastDisconnectAt) {
        dispatch(checkForModifiedUsers());
    }

    // Manifest may have changed; tell the Desktop App to re-fetch it.
    DesktopApp.invalidateSessionAttributeManifest();

    dispatch(resetWsErrorCount());
    dispatch(clearErrors());
}

function syncThreads(teamId: string, userId: string) {
    const state = getState();
    const newestThread = getNewestThreadInTeam(state, teamId);

    // no need to sync if we have nothing yet
    if (!newestThread) {
        return;
    }
    dispatch(getCountsAndThreadsSince(userId, teamId, newestThread.last_reply_at));
}

export function registerPluginWebSocketEvent(pluginId: string, event: string, action: (msg: WebSocketMessages.Unknown) => void) {
    if (!pluginEventHandlers[pluginId]) {
        pluginEventHandlers[pluginId] = {};
    }
    pluginEventHandlers[pluginId][event] = action;
}

export function unregisterPluginWebSocketEvent(pluginId: string, event: string) {
    const events = pluginEventHandlers[pluginId];
    if (!events) {
        return;
    }

    Reflect.deleteProperty(events, event);
}

export function unregisterAllPluginWebSocketEvents(pluginId: string) {
    Reflect.deleteProperty(pluginEventHandlers, pluginId);
}

function handleFirstConnect() {
    awaitingReconnectHello = false;
    missedMessagesOnReconnect = false;
    retriedMissingChannelPostsForId = '';
    retriedMissingChannelPostsToken++;

    dispatch(batchActions([
        {
            type: GeneralTypes.WEBSOCKET_SUCCESS,
            timestamp: Date.now(),
        },
        clearErrors(),
    ]));

    // Tell the Desktop App to re-deliver its session attributes on the next request.
    DesktopApp.resendSessionAttributes();
}

function handleClose(failCount: number) {
    if (failCount > MAX_WEBSOCKET_FAILS) {
        dispatch(logError({type: 'critical', message: AnnouncementBarMessages.WEBSOCKET_PORT_ERROR}));
    }
    dispatch(batchActions([
        {
            type: GeneralTypes.WEBSOCKET_FAILURE,
            timestamp: Date.now(),
        },

        // TODO The accompanying logic causes the post textbox to turn yellow when there are WebSocket issues,
        // and it's been broken since https://github.com/mattermost/mattermost-webapp/pull/2981. Either this and the
        // batchActions should be removed, or we should fix this by changing incrementWsErrorCount to be a non-thunk
        // action.
        // incrementWsErrorCount(),
    ]));
}

export function handleEvent(msg: WebSocketMessage) {
    switch (msg.event) {
    case WebSocketEvents.Posted:
    case WebSocketEvents.EphemeralMessage:
        handleNewPostEventDebounced(msg);
        break;

    case WebSocketEvents.PostEdited:
        handlePostEditEvent(msg);
        break;

    case WebSocketEvents.PostDeleted:
        handlePostDeleteEvent(msg);
        break;

    case WebSocketEvents.PostUnread:
        handlePostUnreadEvent(msg);
        break;

    case WebSocketEvents.BurnOnReadPostRevealed:
        dispatch(handleBurnOnReadPostRevealed(msg.data));
        break;

    case WebSocketEvents.BurnOnReadPostBurned:
        dispatch(handlePostExpired(msg.data.post_id));
        break;

    case WebSocketEvents.BurnOnReadPostAllRevealed:
        dispatch(handleBurnOnReadAllRevealed(msg.data));
        break;

    case WebSocketEvents.LeaveTeam:
        handleLeaveTeamEvent(msg);
        break;

    case WebSocketEvents.UpdateTeam:
        handleUpdateTeamEvent(msg);
        break;

    case WebSocketEvents.UpdateTeamScheme:
        handleUpdateTeamSchemeEvent();
        break;

    case WebSocketEvents.DeleteTeam:
        handleDeleteTeamEvent(msg);
        break;

    case WebSocketEvents.AddedToTeam:
        handleTeamAddedEvent(msg);
        break;

    case WebSocketEvents.UserAdded:
        dispatch(handleUserAddedEvent(msg));
        break;

    case WebSocketEvents.UserRemoved:
        handleUserRemovedEvent(msg);
        break;

    case WebSocketEvents.UserUpdated:
        handleUserUpdatedEvent(msg);
        break;

    case WebSocketEvents.ChannelSchemeUpdated:
        handleChannelSchemeUpdatedEvent(msg);
        break;

    case WebSocketEvents.MemberRoleUpdated:
        handleUpdateMemberRoleEvent(msg);
        break;

    case WebSocketEvents.RoleUpdated:
        handleRoleUpdatedEvent(msg);
        break;

    case WebSocketEvents.ChannelCreated:
        dispatch(handleChannelCreatedEvent(msg));
        break;

    case WebSocketEvents.ChannelDeleted:
        handleChannelDeletedEvent(msg);
        break;

    case WebSocketEvents.ChannelRestored:
        handleChannelUnarchivedEvent(msg);
        break;

    case WebSocketEvents.ChannelConverted:
        handleChannelConvertedEvent(msg);
        break;

    case WebSocketEvents.SharedChannelRemoteUpdated:
        handleSharedChannelRemoteUpdatedEvent(msg);
        break;

    case WebSocketEvents.ChannelUpdated:
        dispatch(handleChannelUpdatedEvent(msg));
        break;

    case WebSocketEvents.ChannelMemberUpdated:
        dispatch(handleChannelMemberUpdatedEvent(msg));
        break;

    case WebSocketEvents.ChannelBookmarkCreated:
        dispatch(handleChannelBookmarkCreated(msg));
        break;

    case WebSocketEvents.ChannelBookmarkUpdated:
        dispatch(handleChannelBookmarkUpdated(msg));
        break;

    case WebSocketEvents.ChannelBookmarkDeleted:
        dispatch(handleChannelBookmarkDeleted(msg));
        break;

    case WebSocketEvents.ChannelBookmarkSorted:
        dispatch(handleChannelBookmarkSorted(msg));
        break;

    case WebSocketEvents.ChannelAccessControlUpdated:
        dispatch(handleChannelAccessControlUpdatedEvent(msg));
        break;

    case WebSocketEvents.PermissionPolicyUpdated:
        dispatch(handlePermissionPolicyUpdatedEvent(msg));
        break;

    case WebSocketEvents.TeamAccessControlUpdated:
        dispatch(handleTeamAccessControlUpdatedEvent(msg));
        break;

    case WebSocketEvents.ChannelJoinRequestCreated:
        dispatch(handleChannelJoinRequestCreated(msg));
        break;

    case WebSocketEvents.ChannelJoinRequestUpdated:
        dispatch(handleChannelJoinRequestUpdated(msg));
        break;

    case WebSocketEvents.DirectAdded:
        dispatch(handleDirectAddedEvent(msg));
        break;

    case WebSocketEvents.GroupAdded:
        dispatch(handleGroupAddedEvent(msg));
        break;

    case WebSocketEvents.PreferenceChanged:
        handlePreferenceChangedEvent(msg);
        break;

    case WebSocketEvents.PreferencesChanged:
        handlePreferencesChangedEvent(msg);
        break;

    case WebSocketEvents.PreferencesDeleted:
        handlePreferencesDeletedEvent(msg);
        break;

    case WebSocketEvents.StatusChange:
        dispatch(handleStatusChangedEvent(msg));
        break;

    case WebSocketEvents.Hello:
        handleHelloEvent(msg);
        break;

    case WebSocketEvents.ReactionAdded:
        handleReactionAddedEvent(msg);
        break;

    case WebSocketEvents.ReactionRemoved:
        handleReactionRemovedEvent(msg);
        break;

    case WebSocketEvents.EmojiAdded:
        handleAddEmoji(msg);
        break;

    case WebSocketEvents.MultipleChannelsViewed:
        handleMultipleChannelsViewedEvent(msg);
        break;

    case WebSocketEvents.PluginEnabled:
        handlePluginEnabled(msg);
        break;

    case WebSocketEvents.PluginDisabled:
        handlePluginDisabled(msg);
        break;

    case WebSocketEvents.UserRoleUpdated:
        handleUserRoleUpdated(msg);
        break;

    case WebSocketEvents.ConfigChanged:
        handleConfigChanged(msg);
        break;

    case WebSocketEvents.LicenseChanged:
        handleLicenseChanged(msg);
        break;

    case WebSocketEvents.OpenDialog:
        handleOpenDialogEvent(msg);
        break;

    case WebSocketEvents.ReceivedGroup:
        handleGroupUpdatedEvent(msg);
        break;

    case WebSocketEvents.GroupMemberAdded:
        dispatch(handleGroupAddedMemberEvent(msg));
        break;

    case WebSocketEvents.GroupMemberDeleted:
        dispatch(handleGroupDeletedMemberEvent(msg));
        break;

    case WebSocketEvents.ReceivedGroupAssociatedToTeam:
        handleGroupAssociatedToTeamEvent(msg);
        break;

    case WebSocketEvents.ReceivedGroupNotAssociatedToTeam:
        handleGroupNotAssociatedToTeamEvent(msg);
        break;

    case WebSocketEvents.ReceivedGroupAssociatedToChannel:
        handleGroupAssociatedToChannelEvent(msg);
        break;

    case WebSocketEvents.ReceivedGroupNotAssociatedToChannel:
        handleGroupNotAssociatedToChannelEvent(msg);
        break;

    case WebSocketEvents.SidebarCategoryCreated:
        dispatch(handleSidebarCategoryCreated(msg));
        break;

    case WebSocketEvents.SidebarCategoryUpdated:
        dispatch(handleSidebarCategoryUpdated(msg));
        break;

    case WebSocketEvents.SidebarCategoryDeleted:
        dispatch(handleSidebarCategoryDeleted(msg));
        break;
    case WebSocketEvents.SidebarCategoryOrderUpdated:
        dispatch(handleSidebarCategoryOrderUpdated(msg));
        break;
    case WebSocketEvents.PropertyFieldCreated:
    case WebSocketEvents.PropertyFieldUpdated:
        dispatch(
            handlePropertyFieldCreatedOrUpdated(
                msg as
                    WebSocketMessages.PropertyFieldCreated |
                    WebSocketMessages.PropertyFieldUpdated,
            ),
        );
        break;
    case WebSocketEvents.PropertyFieldDeleted:
        dispatch(
            handlePropertyFieldDeleted(
                msg as WebSocketMessages.PropertyFieldDeleted,
            ),
        );
        break;
    case WebSocketEvents.PropertyValuesUpdated:
        dispatch(handlePropertyValuesUpdated(msg));
        break;
    case WebSocketEvents.UserActivationStatusChange:
        dispatch(handleUserActivationStatusChange());
        break;
    case WebSocketEvents.CloudSubscriptionChanged:
        dispatch(handleCloudSubscriptionChanged(msg));
        break;
    case WebSocketEvents.FirstAdminVisitMarketplaceStatusReceived:
        handleFirstAdminVisitMarketplaceStatusReceivedEvent(msg);
        break;
    case WebSocketEvents.ThreadFollowChanged:
        dispatch(handleThreadFollowChanged(msg));
        break;
    case WebSocketEvents.ThreadReadChanged:
        dispatch(handleThreadReadChanged(msg));
        break;
    case WebSocketEvents.ThreadUpdated:
        dispatch(handleThreadUpdated(msg));
        break;
    case SocketEvents.APPS_FRAMEWORK_REFRESH_BINDINGS:
        dispatch(handleRefreshAppsBindings());
        break;
    case SocketEvents.APPS_FRAMEWORK_PLUGIN_ENABLED:
        dispatch(handleAppsPluginEnabled());
        break;
    case SocketEvents.APPS_FRAMEWORK_PLUGIN_DISABLED:
        dispatch(handleAppsPluginDisabled());
        break;
    case WebSocketEvents.PostAcknowledgementAdded:
        dispatch(handlePostAcknowledgementAdded(msg));
        break;
    case WebSocketEvents.PostAcknowledgementRemoved:
        dispatch(handlePostAcknowledgementRemoved(msg));
        break;
    case WebSocketEvents.DraftCreated:
    case WebSocketEvents.DraftUpdated:
        dispatch(handleUpsertDraftEvent(msg));
        break;
    case WebSocketEvents.DraftDeleted:
        dispatch(handleDeleteDraftEvent(msg));
        break;
    case WebSocketEvents.ScheduledPostCreated:
        dispatch(handleCreateScheduledPostEvent(msg));
        break;
    case WebSocketEvents.ScheduledPostUpdated:
        dispatch(handleUpdateScheduledPostEvent(msg));
        break;
    case WebSocketEvents.ScheduledPostDeleted:
        dispatch(handleDeleteScheduledPostEvent(msg));
        break;
    case WebSocketEvents.PersistentNotificationTriggered:
        dispatch(handlePersistentNotification(msg));
        break;
    case WebSocketEvents.CPAValuesUpdated:
        dispatch(handleCustomAttributeValuesUpdated(msg));
        break;
    case WebSocketEvents.CPAFieldCreated:
        dispatch(handleCustomAttributesCreated(msg));
        break;
    case WebSocketEvents.CPAFieldUpdated:
        dispatch(handleCustomAttributesUpdated(msg));
        break;
    case WebSocketEvents.CPAFieldDeleted:
        dispatch(handleCustomAttributesDeleted(msg));
        break;
    case WebSocketEvents.ContentFlaggingReportValueUpdated:
        dispatch(handleContentFlaggingReportValueChanged(msg));
        break;
    case WebSocketEvents.PostTranslationUpdated:
        dispatch(handlePostTranslationUpdated(msg));
        break;
    case WebSocketEvents.JobUpdated:
        dispatch(handleJobUpdated(msg as WebSocketMessages.JobUpdated));
        break;
    case WebSocketEvents.RecapUpdated:
        dispatch(handleRecapUpdated(msg));
        break;
    case WebSocketEvents.FileDownloadRejected:
        dispatch(handleFileDownloadRejected(msg));
        break;
    case WebSocketEvents.FileUploadRejected:
        dispatch(handleFileUploadRejected(msg));
        break;
    case WebSocketEvents.ShowToast:
        dispatch(handleShowToast(msg));
        break;
    default:
    }

    Object.values(pluginEventHandlers).forEach((pluginEvents) => {
        if (!pluginEvents) {
            return;
        }

        if (Object.hasOwn(pluginEvents, msg.event) && typeof pluginEvents[msg.event] === 'function') {
            pluginEvents[msg.event](msg);
        }
    });
}

// The server publishes shared_channel_remote_updated from the onInvite callback after a remote
// (cluster or plugin) accepts a channel invitation. The channel is already shared at that point,
// and the channel_updated event that set shared=true ran earlier in the share flow, so the local
// channel should already reflect shared=true when this arrives. If it doesn't, the event isn't
// meaningful for us and we skip the fetch.
function handleSharedChannelRemoteUpdatedEvent(msg: WebSocketMessages.SharedChannelRemoteUpdated) {
    const channelId = msg.data.channel_id || msg.broadcast.channel_id;
    if (!channelId) {
        return;
    }

    const channel = getChannel(getState(), channelId);
    if (!channel?.shared) {
        return;
    }

    dispatch(fetchChannelRemotes(channelId, true));
}

// handleChannelConvertedEvent handles updating of channel which is converted between public and private
function handleChannelConvertedEvent(msg: WebSocketMessages.ChannelConverted) {
    const channelId = msg.data.channel_id;
    if (channelId) {
        const channel = getChannel(getState(), channelId);
        if (channel) {
            const newType = msg.data.channel_type === General.OPEN_CHANNEL ? General.OPEN_CHANNEL : General.PRIVATE_CHANNEL;
            dispatch({
                type: ChannelTypes.RECEIVED_CHANNEL,
                data: {...channel, type: newType},
            });
        }
    }
}

export function handleChannelUpdatedEvent(msg: WebSocketMessages.ChannelUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (!msg.data.channel) {
            return;
        }

        const channel = JSON.parse(msg.data.channel) as Channel;

        const actions: MMReduxAction[] = [{type: ChannelTypes.RECEIVED_CHANNEL, data: channel}];

        // handling the case of GM converted to private channel.
        const state = doGetState();
        const existingChannel = getChannel(state, channel.id);

        // if the updated channel exists in store
        if (existingChannel) {
            // and it was a GM, converted to a private channel
            if (existingChannel.type === General.GM_CHANNEL && channel.type === General.PRIVATE_CHANNEL) {
                actions.push({type: ChannelTypes.GM_CONVERTED_TO_CHANNEL, data: channel});
            }

            if (hasAutotranslationBecomeEnabled(state, channel)) {
                doDispatch(resetReloadPostsInChannel(channel.id));
            }

            if (existingChannel.disable_join_leave_messages !== channel.disable_join_leave_messages) {
                doDispatch(resetReloadPostsInChannel(channel.id));
            }
        }

        doDispatch(batchActions(actions));

        if (channel.id === getCurrentChannelId(state)) {
            // using channel's team_id to ensure we always redirect to current channel even if channel's team changes.
            const teamId = channel.team_id || getCurrentTeamId(state);
            const teamUrl = getRelativeTeamUrl(state, teamId);
            let channelPath = `${teamUrl}/channels/${channel.name}`;

            // For the popout we make an exception and redirect to the popout path instead of the channel path.
            // DM/GM names never change, so we only need to handle regular channels here.
            if (isChannelPopoutWindow() && channel.type !== General.DM_CHANNEL && channel.type !== General.GM_CHANNEL) {
                channelPath = `/_popout/channel${teamUrl}/channels/${channel.name}`;
            }
            getHistory().replace(channelPath);
        }
    };
}

export function handleChannelAccessControlUpdatedEvent(msg: WebSocketMessages.ChannelAccessControlUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        // The server leaves the channel out for a member its read rules deny. The reconcile
        // drops the channel; the refetch is for posts in other channels that ~mention it,
        // which were resolved to its name and link while the member could still read it.
        if (!msg.data.channel) {
            if (isPermissionPoliciesEnabled(doGetState())) {
                doDispatch(refreshPostsAfterPolicyChange());
                doDispatch(reconcileChannelReadAccessWithJitter());
            }
            return;
        }

        const channel = JSON.parse(msg.data.channel) as Channel;

        // Refresh the channel record so consumers see the latest
        // policy_enforced flag (and any other access-control-derived fields).
        // Only a channel the client still holds: one it dropped when read access went
        // comes back with its membership from the reconcile below. Re-added here without
        // one, the reconcile could not tell if access went again, and its name would keep
        // resolving in ~mentions.
        if (getChannel(doGetState(), channel.id)) {
            doDispatch({type: ChannelTypes.RECEIVED_CHANNEL, data: channel});
        }

        // Drop any cached access control attributes for this channel so
        // consumers (e.g. the channel invite modal banner) refetch the
        // latest attribute set after a policy change.
        invalidateAccessControlAttributesCache(EntityType.Channel, channel.id);

        // Nothing sanitizes posts or gates affordances without the feature, so no stale render
        // state to drop. Matches the CPA and role handlers.
        if (!isPermissionPoliciesEnabled(doGetState())) {
            return;
        }

        doDispatch(invalidateRenderDecisionsForChannel(channel.id));
        doDispatch(refreshPostsAfterPolicyChange(channel.id));
        doDispatch(reconcileChannelReadAccessWithJitter());
    };
}

// Posts already loaded were sanitized under the old policy. Off-screen channels just lose their
// chunks and reload on next visit; the channel in view is refetched explicitly, rather than via
// resetReloadPostsInChannel's deselect/reselect, which does not reliably remount PostList. A
// permalink view reloads the range around its focused post itself (PostList.componentDidUpdate).
//
// loadUnreads and not loadLatestPosts: the unread endpoint carries no ETag, so it cannot 304 onto
// the metadata the old policy produced.
function refreshPostsAfterPolicyChange(channelId?: string): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        doDispatch({type: PostTypes.RESET_POSTS_IN_CHANNEL, channelId});

        const currentChannelId = getCurrentChannelId(doGetState());
        if (currentChannelId && (!channelId || channelId === currentChannelId)) {
            doDispatch(loadUnreads(currentChannelId));
        }
    };
}

// Permission policies are system-scoped, hence no resource ID on the event and no narrower reset.
export function handlePermissionPolicyUpdatedEvent(msg: WebSocketMessages.PermissionPolicyUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (!isPermissionPoliciesEnabled(doGetState())) {
            return;
        }

        // Every connected client gets this event, so each step runs only when an action it
        // depends on changed. A server that predates the action list sends none, and then any
        // action may have.
        const {actions} = msg.data;
        const changed = (...dependsOn: string[]) => !actions || dependsOn.some((action) => actions.includes(action));

        // Every permission policy action is answered as a render decision, the channel write
        // and management gates included.
        if (changed(...ACCESS_CONTROL_PERMISSION_ACTIONS)) {
            doDispatch(clearRenderDecisions());
        }

        // Loaded posts carry file metadata sanitized under download_file_attachment, and
        // lists that drop posts of channels channel_read_access denies.
        if (changed(ACCESS_CONTROL_ACTION_DOWNLOAD_FILE, ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS)) {
            doDispatch(refreshPostsAfterPolicyChange());
        }

        // Only a Read change can hide or reveal a channel, and a DM/GM Read rule about the
        // members of a conversation hides that one alone.
        if (changed(ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS)) {
            doDispatch(reconcileChannelReadAccessWithJitter());
        }

        // DM/GM decisions are the session's own. Besides the broadcast, this event goes to one
        // session alone, with no action list, when its own attributes flip a DM/GM decision.
        if (changed(...ACCESS_CONTROL_DM_GM_ACTIONS)) {
            doDispatch(fetchDmGmAccess({jitter: true}));
        }
    };
}

export function handleTeamAccessControlUpdatedEvent(msg: WebSocketMessages.TeamAccessControlUpdated): ThunkActionFunc<void> {
    return (doDispatch) => {
        if (!msg.data.team) {
            return;
        }

        const team = JSON.parse(msg.data.team) as Team;

        // Refresh the team record so consumers see the latest policy_enforced
        // flag (and any other access-control-derived fields).
        doDispatch({type: TeamTypes.RECEIVED_TEAM, data: team});
    };
}

// channel_join_request_created arrives on the admin set only (server-side
// hook narrows the channel-id broadcast). When the current user is the
// requester we never see this event — the create path's thunk dispatches the
// row directly.
function handleChannelJoinRequestCreated(msg: WebSocketMessages.ChannelJoinRequestCreated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (!msg.data.request) {
            return;
        }
        let req: ChannelJoinRequest;
        try {
            req = JSON.parse(msg.data.request) as ChannelJoinRequest;
        } catch {
            return;
        }
        doDispatch({
            type: ChannelTypes.CHANNEL_JOIN_REQUEST_CREATED,
            data: req,
        });

        // If the current user happens to be the requester (e.g. tab open in
        // two windows) keep myPendingByChannel in sync.
        const currentUserId = getCurrentUserId(doGetState());
        if (req.user_id === currentUserId) {
            doDispatch({
                type: ChannelTypes.RECEIVED_MY_CHANNEL_JOIN_REQUEST,
                data: req,
            });
        }
    };
}

// channel_join_request_updated covers approve / deny / withdraw transitions
// AND the dedicated requester-scoped copy so a non-member requester sees
// their own row flip in real time.
function handleChannelJoinRequestUpdated(msg: WebSocketMessages.ChannelJoinRequestUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (!msg.data.request) {
            return;
        }
        let req: ChannelJoinRequest;
        try {
            req = JSON.parse(msg.data.request) as ChannelJoinRequest;
        } catch {
            return;
        }
        doDispatch({
            type: ChannelTypes.CHANNEL_JOIN_REQUEST_UPDATED,
            data: req,
        });

        const currentUserId = getCurrentUserId(doGetState());
        if (req.user_id === currentUserId) {
            doDispatch({
                type: ChannelTypes.RECEIVED_MY_CHANNEL_JOIN_REQUEST,
                data: req,
            });
        }
    };
}

export function handleChannelMemberUpdatedEvent(msg: WebSocketMessages.ChannelMemberUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const channelMember = JSON.parse(msg.data.channelMember) as ChannelMembership;
        const roles = channelMember.roles.split(' ');
        doDispatch(loadRolesIfNeeded(roles));

        const state = doGetState();
        const becameEnabled = hasAutotranslationBecomeEnabled(state, channelMember);
        const channelRoleChanged = hasChannelRoleChanged(state, channelMember);

        doDispatch({type: ChannelTypes.RECEIVED_MY_CHANNEL_MEMBER, data: channelMember});

        if (becameEnabled) {
            doDispatch(resetReloadPostsInChannel(channelMember.channel_id));
        }

        // The role is an input to every channel decision, so the cached ones for this
        // channel are stale; they are refetched on demand.
        if (channelRoleChanged) {
            doDispatch(invalidateRenderDecisionsForChannel(channelMember.channel_id));
        }

        if (channelRoleChanged && isChannelPermissionActionsEnabled(state)) {
            doDispatch(reconcileChannelReadAccess());
        }
    };
}

function hasChannelRoleChanged(state: GlobalState, member: ChannelMembership): boolean {
    const previous = getMyChannelMemberships(state)[member.channel_id];
    if (!previous) {
        return false;
    }

    return previous.roles !== member.roles ||
        previous.scheme_admin !== member.scheme_admin ||
        previous.scheme_user !== member.scheme_user;
}

function debouncePostEvent(wait: number) {
    let timeout: number | undefined;
    let queue: Array<WebSocketMessages.Posted | WebSocketMessages.EphemeralPost> = [];
    let count = 0;

    // Called when timeout triggered
    const triggered = () => {
        timeout = undefined;

        if (queue.length > 0) {
            dispatch(handleNewPostEvents(queue));
        }

        queue = [];
        count = 0;
    };

    return function fx(msg: WebSocketMessages.Posted | WebSocketMessages.EphemeralPost) {
        if (timeout && count > 4) {
            // If the timeout is going this is the second or further event so queue them up.
            if (queue.push(msg) > 200) {
                // Don't run us out of memory, give up if the queue gets insane
                queue = [];
                console.log('channel broken because of too many incoming messages'); //eslint-disable-line no-console
            }
            clearTimeout(timeout);
            timeout = window.setTimeout(triggered, wait);
        } else {
            // Apply immediately for events up until count reaches limit
            count += 1;
            dispatch(handleNewPostEvent(msg));
            clearTimeout(timeout);
            timeout = window.setTimeout(triggered, wait);
        }
    };
}

const handleNewPostEventDebounced = debouncePostEvent(100);

export function handleNewPostEvent(msg: WebSocketMessages.Posted | WebSocketMessages.EphemeralPost): ThunkActionFunc<void> {
    return (myDispatch, myGetState) => {
        const post = JSON.parse(msg.data.post) as Post;

        if ((window as any).logPostEvents) {
            // eslint-disable-next-line no-console
            console.log('handleNewPostEvent - new post received', post);
        }

        myDispatch(handleNewPost(post, msg));
        myDispatch(batchFetchStatusesProfilesGroupsFromPosts([post]));

        // Since status updates aren't real time, assume another user is online if they have posted and:
        // 1. The user hasn't set their status manually to something that isn't online
        // 2. The server hasn't told the client not to set the user to online. This happens when:
        //     a. The post is from the auto responder
        //     b. The post is a response to a push notification
        if (
            post.user_id !== getCurrentUserId(myGetState()) &&
            !getIsManualStatusForUserId(myGetState(), post.user_id) &&
            'set_online' in msg.data && msg.data.set_online
        ) {
            myDispatch({
                type: UserTypes.RECEIVED_STATUSES,
                data: {[post.user_id]: UserStatuses.ONLINE},
            });
        }
    };
}

export function handleNewPostEvents(queue: Array<WebSocketMessages.Posted | WebSocketMessages.EphemeralPost>): ThunkActionFunc<void> {
    return (myDispatch, myGetState) => {
        // Note that this method doesn't properly update the sidebar state for these posts
        const posts = queue.map((msg) => JSON.parse(msg.data.post) as Post);

        if ((window as any).logPostEvents) {
            // eslint-disable-next-line no-console
            console.log('handleNewPostEvents - new posts received', posts);
        }

        posts.forEach((post, index) => {
            const msg = queue[index];
            if ('should_ack' in msg.data && msg.data.should_ack) {
                WebSocketClient.acknowledgePostedNotification(post.id, 'not_sent', 'too_many_posts');
            }
        });

        // Receive the posts as one continuous block since they were received within a short period
        const crtEnabled = isCollapsedThreadsEnabled(myGetState());
        const actions = posts.map((post) => receivedNewPost(post, crtEnabled));
        myDispatch(batchActions(actions));

        // Load the posts' threads
        myDispatch(getPostThreads(posts));
        myDispatch(batchFetchStatusesProfilesGroupsFromPosts(posts));
    };
}

export function handlePostEditEvent(msg: WebSocketMessages.PostEdited) {
    // Store post
    const post = JSON.parse(msg.data.post) as Post;

    if ((window as any).logPostEvents) {
        // eslint-disable-next-line no-console
        console.log('handlePostEditEvent - post edit received', post);
    }

    const crtEnabled = isCollapsedThreadsEnabled(getState());
    dispatch(receivedPost(post, crtEnabled));

    dispatch(batchFetchStatusesProfilesGroupsFromPosts([post]));

    // This is to handle the case for Data Spillage handling. When a hidden flagged post is restored,
    // this ensures the post is made visible if a) lies within the boundaries of loaded post blocks,
    // or b) is newer than all loaded blocks. This ensures an old restored post doesn't become visible on
    // channel page and cause issue when user scrolls up and loads the older posts in order.
    if (!post.root_id) {
        const state = getState();
        const channelBlocks = state.entities.posts.postsInChannel[post.channel_id];
        if (channelBlocks && !channelBlocks.some((b) => b.order.includes(post.id))) {
            const postsDict = state.entities.posts.posts;

            let globalNewest = 0;

            const inLoadedRange = channelBlocks.some((block) => {
                if (block.order.length === 0) {
                    return false;
                }
                const newest = postsDict[block.order[0]];
                const oldest = postsDict[block.order[block.order.length - 1]];
                if (!newest || !oldest) {
                    return false;
                }

                globalNewest = Math.max(globalNewest, newest.create_at);
                return post.create_at >= oldest.create_at && post.create_at <= newest.create_at;
            });

            const currentChannelId = getCurrentChannelId(state);
            if (inLoadedRange || (post.create_at > globalNewest && post.channel_id === currentChannelId)) {
                dispatch(getPostsAround(post.channel_id, post.id));
            }
        }
    }
}

async function handlePostDeleteEvent(msg: WebSocketMessages.PostDeleted) {
    const post = JSON.parse(msg.data.post) as Post;

    if ((window as any).logPostEvents) {
        // eslint-disable-next-line no-console
        console.log('handlePostDeleteEvent - post delete received', post);
    }

    const state = getState();
    const collapsedThreads = isCollapsedThreadsEnabled(state);

    if (!post.root_id && collapsedThreads) {
        dispatch(decrementThreadCounts(post));
    }

    dispatch(postDeleted(post));

    // update thread when a comment is deleted and CRT is on
    if (post.root_id && collapsedThreads) {
        const thread = getThread(state, post.root_id);
        if (thread) {
            const userId = getCurrentUserId(state);
            const teamId = getTeamIdFromPost(state, post);
            if (teamId) {
                dispatch(fetchThread(userId, teamId, post.root_id, true));
            }
        } else {
            const res = await dispatch(getPostThread(post.root_id));
            if (res.data) {
                const {order, posts} = res.data;
                const rootPost = posts[order[0]];
                dispatch(receivedPost(rootPost));
            }
        }
    }

    if (post.is_pinned) {
        dispatch(getChannelStats(post.channel_id));
    }
}

export function handlePostUnreadEvent(msg: WebSocketMessages.PostUnread) {
    dispatch(
        {
            type: ActionTypes.POST_UNREAD_SUCCESS,
            data: {
                lastViewedAt: msg.data.last_viewed_at,
                channelId: msg.broadcast.channel_id,
                msgCount: msg.data.msg_count,
                msgCountRoot: msg.data.msg_count_root,
                mentionCount: msg.data.mention_count,
                mentionCountRoot: msg.data.mention_count_root,
                urgentMentionCount: msg.data.urgent_mention_count,
            },
        },
    );
}

async function handleTeamAddedEvent(msg: WebSocketMessages.UserAddedToTeam) {
    await dispatch(TeamActions.getTeam(msg.data.team_id));
    await dispatch(TeamActions.getMyTeamMembers());
    const state = getState();
    await dispatch(TeamActions.getMyTeamUnreads(isCollapsedThreadsEnabled(state)));
    await dispatch(fetchChannelsAndMembers(msg.data.team_id));
    const license = getLicense(state);
    if (license.Cloud === 'true') {
        dispatch(getTeamsUsage());
    }
}

export function handleLeaveTeamEvent(msg: WebSocketMessages.UserRemovedFromTeam) {
    const state = getState();

    const actions: MMReduxAction[] = [
        {
            type: UserTypes.RECEIVED_PROFILE_NOT_IN_TEAM,
            data: {id: msg.data.team_id, user_id: msg.data.user_id},
        },
        {
            type: TeamTypes.REMOVE_MEMBER_FROM_TEAM,
            data: {team_id: msg.data.team_id, user_id: msg.data.user_id},
        },
    ];

    const channelsPerTeam = getChannelsInTeam(state);
    const channels = (channelsPerTeam && channelsPerTeam[msg.data.team_id]) || [];

    for (const channel of channels) {
        actions.push({
            type: ChannelTypes.REMOVE_MEMBER_FROM_CHANNEL,
            data: {id: channel, user_id: msg.data.user_id},
        });
    }

    const config = getConfig(state);
    if (config.RestrictDirectMessage === 'team') {
        actions.push({type: ChannelTypes.RESTRICTED_DMS_TEAMS_CHANGED});
    }

    dispatch(batchActions(actions));
    const currentUser = getCurrentUser(state);

    if (currentUser.id === msg.data.user_id) {
        // Include channel IDs so reducers can clean up posts/embeds for those channels
        dispatch({type: TeamTypes.LEAVE_TEAM, data: {id: msg.data.team_id, channelIds: channels}});

        // if they are on the team being removed redirect them to default team
        if (getCurrentTeamId(state) === msg.data.team_id) {
            if (!global.location.pathname.startsWith('/admin_console')) {
                redirectUserToDefaultTeam();
            }
        }
        if (isGuest(currentUser.roles)) {
            dispatch(removeNotVisibleUsers());
        }
    } else {
        const team = getTeam(state, msg.data.team_id);
        const members = getChannelMembersInChannels(state);
        const isMember = Object.values(members).some((member) => member[msg.data.user_id]);
        if (team && isGuest(currentUser.roles) && !isMember) {
            dispatch(batchActions([
                {
                    type: UserTypes.PROFILE_NO_LONGER_VISIBLE,
                    data: {user_id: msg.data.user_id},
                },
                {
                    type: TeamTypes.REMOVE_MEMBER_FROM_TEAM,
                    data: {team_id: team.id, user_id: msg.data.user_id},
                },
            ]));
        }
    }
}

function handleUpdateTeamEvent(msg: WebSocketMessages.Team) {
    const state = store.getState();
    const license = getLicense(state);
    dispatch({type: TeamTypes.UPDATED_TEAM, data: JSON.parse(msg.data.team) as Team});
    if (license.Cloud === 'true') {
        dispatch(getTeamsUsage());
    }
}

function handleUpdateTeamSchemeEvent() {
    dispatch(TeamActions.getMyTeamMembers());
}

function handleDeleteTeamEvent(msg: WebSocketMessages.Team) {
    const deletedTeam = JSON.parse(msg.data.team) as Team;
    const state = store.getState();
    const {teams} = state.entities.teams;
    const license = getLicense(state);
    if (license.Cloud === 'true') {
        dispatch(getTeamsUsage());
    }
    if (
        deletedTeam &&
        teams &&
        teams[deletedTeam.id] &&
        teams[deletedTeam.id].delete_at === 0
    ) {
        const {currentUserId} = state.entities.users;
        const {currentTeamId, myMembers} = state.entities.teams;
        const teamMembers = Object.values(myMembers);
        const teamMember = teamMembers.find((m) => m.user_id === currentUserId && m.team_id === currentTeamId);

        let newTeamId = '';
        if (
            deletedTeam &&
            teamMember &&
            deletedTeam.id === teamMember.team_id
        ) {
            const myTeams: Record<string, Team> = {};
            getMyTeams(state).forEach((t) => {
                myTeams[t.id] = t;
            });

            for (let i = 0; i < teamMembers.length; i++) {
                const memberTeamId = teamMembers[i].team_id;
                if (
                    myTeams &&
                    myTeams[memberTeamId] &&
                    myTeams[memberTeamId].delete_at === 0 &&
                    deletedTeam.id !== memberTeamId
                ) {
                    newTeamId = memberTeamId;
                    break;
                }
            }
        }

        dispatch(batchActions([
            {type: TeamTypes.RECEIVED_TEAM_DELETED, data: {id: deletedTeam.id}},
            {type: TeamTypes.UPDATED_TEAM, data: deletedTeam},
        ]));

        if (currentTeamId === deletedTeam.id) {
            if (newTeamId) {
                dispatch({type: TeamTypes.SELECT_TEAM, data: newTeamId});
                const globalState = getState();
                const redirectChannel = getRedirectChannelNameForTeam(globalState, newTeamId);
                getHistory().push(`${getCurrentTeamUrl(globalState)}/channels/${redirectChannel}`);
            } else {
                getHistory().push('/');
            }
            if (isChannelPopoutWindow()) {
                window.close();
            }
        }
    }
}

function handleUpdateMemberRoleEvent(msg: WebSocketMessages.TeamMemberRoleUpdated) {
    const memberData = JSON.parse(msg.data.member) as TeamMembership;
    const newRoles = memberData.roles.split(' ');

    dispatch(loadRolesIfNeeded(newRoles));

    dispatch({
        type: TeamTypes.RECEIVED_MY_TEAM_MEMBER,
        data: memberData,
    });
}

function handleDirectAddedEvent(msg: WebSocketMessages.DirectChannelCreated) {
    return fetchConversationAndAddToSidebar(msg.broadcast.channel_id);
}

function handleGroupAddedEvent(msg: WebSocketMessages.GroupChannelCreated) {
    return fetchConversationAndAddToSidebar(msg.broadcast.channel_id);
}

// The server drops these events for a Read-denied session; one that raced the denial would
// bring back a conversation that is meant to stay hidden.
function fetchConversationAndAddToSidebar(channelId: string): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if (isDmGmReadDenied(doGetState())) {
            return;
        }

        doDispatch(fetchChannelAndAddToSidebar(channelId));
    };
}

export function handleUserAddedEvent(msg: WebSocketMessages.UserAddedToChannel): ThunkActionFunc<void> {
    return async (doDispatch, doGetState) => {
        const state = doGetState();
        const config = getConfig(state);
        const license = getLicense(state);
        const currentChannelId = getCurrentChannelId(state);
        if (currentChannelId === msg.broadcast.channel_id) {
            doDispatch(getChannelStats(currentChannelId));
            doDispatch({
                type: UserTypes.RECEIVED_PROFILE_IN_CHANNEL,
                data: {id: msg.broadcast.channel_id, user_id: msg.data.user_id},
            });

            // The member list selectors drop users whose profile is not loaded. This
            // happens for remote users synced into a shared channel, since the viewer
            // has never loaded their profile. Fetch it if missing.
            if (!getUser(state, msg.data.user_id)) {
                doDispatch(loadUser(msg.data.user_id));
            }

            // The member list also requires the ChannelMembership relation, which the
            // user_added event does not carry. Without it, the participant list filters
            // the user out even when their profile is loaded (e.g. after they post), so
            // members added while the channel is open (notably remote shared-channel
            // members synced in from another server) never appear until the member list
            // is fully reloaded. Fetch the membership if we don't already have it.
            if (!getChannelMembersInChannels(state)[currentChannelId]?.[msg.data.user_id]) {
                doDispatch(getChannelMember(currentChannelId, msg.data.user_id));
            }

            if (license?.IsLicensed === 'true' && license?.LDAPGroups === 'true' && config.EnableConfirmNotificationsToChannel === 'true') {
                doDispatch(getChannelMemberCountsByGroup(currentChannelId));
            }
        }

        // Load the channel so that it appears in the sidebar
        const currentUserId = getCurrentUserId(doGetState());
        if (currentUserId === msg.data.user_id) {
            doDispatch(fetchChannelAndAddToSidebar(msg.broadcast.channel_id));
        }

        // This event is fired when a user first joins the server, so refresh analytics to see if we're now over the user limit
        if (license.Cloud === 'true' && isCurrentUserSystemAdmin(doGetState())) {
            doDispatch(getStandardAnalytics());
        }

        if (msg.data.team_id && config.RestrictDirectMessage === 'team') {
            dispatch({type: ChannelTypes.RESTRICTED_DMS_TEAMS_CHANGED});
        }
    };
}

/**
 * User attributes reach the server two ways: the custom profile attribute REST
 * API, which emits custom_profile_attributes_field_*, and Attribute Management,
 * which writes the same fields through the generic property-fields API and emits
 * only property_field_*. Everything that renders user attributes reads the
 * custom profile attribute slice, so the generic events have to land there too.
 *
 * property_field_* events for a system-targeted field fan out to every connected
 * client, not just admins, and the custom profile attribute slice only exists
 * under an Enterprise license. Gate on the license the same way the reconnect
 * refresh does so unlicensed servers never touch the slice off these events.
 *
 * The access_control group lives under a server-generated UUID. The property
 * group cache only learns that mapping once something fetches the group by name,
 * so fall back to the cached definitions, which all come from that group. While
 * neither is known a user-object field cannot be told apart from a plugin's own,
 * so treat it as not-a-CPA-field; the mount and reconnect fetches pick up
 * anything missed rather than refetch on every unrelated event.
 */
function isUserAttributeField(state: GlobalState, field: PropertyField): boolean {
    if (field.object_type !== USER_OBJECT_TYPE || !isEnterpriseLicense(getLicense(state))) {
        return false;
    }
    const groupId = getPropertyGroupByName(state, ACCESS_CONTROL_PROPERTY_GROUP)?.id ?? getCustomProfileAttributes(state)[0]?.group_id;
    return Boolean(groupId) && field.group_id === groupId;
}

// The floor gives a database replica time to catch up with the write the event
// announces; the spread keeps every client that received the broadcast from
// fetching in the same second.
const PROPERTY_FIELD_REFETCH_MIN_DELAY_MS = 1000;
const PROPERTY_FIELD_REFETCH_MAX_DELAY_MS = 10 * 1000;

// Scopes whose refetch is waiting to start. Its fetch is still to come, so it
// already covers any event for the same scope that arrives meanwhile.
const pendingPropertyFieldRefetches = new Set<string>();

function refetchPropertyFieldsWithJitter(groupName: string, field: PropertyField): ThunkActionFunc<void> {
    return (doDispatch) => {
        const key = JSON.stringify([groupName, field.object_type, field.target_type, field.target_id]);
        if (pendingPropertyFieldRefetches.has(key)) {
            return;
        }
        pendingPropertyFieldRefetches.add(key);

        const delay = PROPERTY_FIELD_REFETCH_MIN_DELAY_MS + (Math.random() * (PROPERTY_FIELD_REFETCH_MAX_DELAY_MS - PROPERTY_FIELD_REFETCH_MIN_DELAY_MS));
        setTimeout(() => {
            pendingPropertyFieldRefetches.delete(key);

            // A field's target_type is a plain string, which can't narrow to
            // one of the scope union's literal arms, hence the cast; the scope
            // is spread straight into the query, so both keys are sent.
            // The cached bucket also holds fields of other targets (system
            // fields beside a team-targeted one), which a one-target result
            // would evict, so it merges; deletions arrive as their own events.
            doDispatch(fetchPropertyFields(groupName, field.object_type, {
                targetType: field.target_type,
                targetId: field.target_id,
            } as PropertyFieldsScope, {replaceScope: false}));
        }, delay);
    };
}

// One custom profile attribute save sends both a property_field_* and a
// custom_profile_attributes_* event. Each fetch reads the whole list, so a
// refetch still waiting to start covers every event that arrives meanwhile.
let customProfileAttributeFieldsRefetchPending = false;

function refetchCustomProfileAttributeFieldsWithJitter(): ThunkActionFunc<void> {
    return (doDispatch) => {
        if (customProfileAttributeFieldsRefetchPending) {
            return;
        }
        customProfileAttributeFieldsRefetchPending = true;

        const delay = PROPERTY_FIELD_REFETCH_MIN_DELAY_MS + (Math.random() * (PROPERTY_FIELD_REFETCH_MAX_DELAY_MS - PROPERTY_FIELD_REFETCH_MIN_DELAY_MS));
        setTimeout(() => {
            customProfileAttributeFieldsRefetchPending = false;
            doDispatch(getCustomProfileAttributeFields());
        }, delay);
    };
}

/*
 * A custom profile attribute field event whose option list was withheld
 * (options_omitted). Caching the stripped definition would blank the options
 * for every reader, so the cached options from the field's own custom profile
 * attribute entry ride along until the refetch brings this client's own list,
 * which may hold options the cached copy lacks.
 *
 * With no cached copy, storeIfUncached puts the event's field in that slice
 * before the refetch lands. The custom_profile_attributes_* socket events pass
 * it because they are the only thing that writes the field there; the property
 * field event does not, because it already stored the field in the properties
 * slice and leaves this one to the refetch.
 */
function keepCachedCustomAttributeOptions(field: PropertyField, storeIfUncached = false): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const cached = doGetState().entities.general.customProfileAttributes[field.id];
        if (cached) {
            doDispatch({
                type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_PATCHED,
                data: {
                    ...field,
                    attrs: {
                        ...field.attrs,
                        options: cached.attrs?.options,
                        options_count: cached.attrs?.options_count,
                    },
                },
            });
        } else if (storeIfUncached) {
            doDispatch({type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_PATCHED, data: field});
        }
        doDispatch(refetchCustomProfileAttributeFieldsWithJitter());
    };
}

export function handlePropertyFieldCreatedOrUpdated(
    msg:
    | WebSocketMessages.PropertyFieldCreated |
    WebSocketMessages.PropertyFieldUpdated,
): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        let field;
        try {
            field = JSON.parse(msg.data.property_field);
        } catch {
            return;
        }

        // A broadcast field carries no option list the sender considered
        // caller-specific; options_omitted marks where the list was withheld.
        // Storing it as received would empty the list for every client, so the
        // cached options ride along on the dispatch and a refetch of the field's
        // scope brings back the authoritative, per-caller-filtered list.
        const optionsOmitted = field.attrs?.options_omitted === true;
        const state = doGetState();
        const cached = getPropertyFieldById(state, field.id);
        if (optionsOmitted && cached) {
            field = {
                ...field,
                attrs: {
                    ...field.attrs,
                    options: cached.attrs?.options,
                    options_count: cached.attrs?.options_count,
                },
            };
        }

        // Broadcasts never carry bounds or mutability, and a field without them
        // reads as one with no v3 rules, which would drop its limits and locks
        // from the pickers. Keep the cached rules until the refetch settles them.
        const rulesOmitted = cached !== undefined && hasV3Rules(cached) && !hasV3Rules(field);
        if (rulesOmitted) {
            field = {...field, bounds: cached.bounds, mutability: cached.mutability};
        }

        // Broadcasts never carry rules, so while v3 rules can exist every channel
        // field event rereads its scope, including a field this client never
        // cached, such as one just created with rules.
        const rulesMayHaveChanged = field.object_type === 'channel' && getConfig(state).FeatureFlagPropertyFieldPermissionsV3 === 'true';

        if (optionsOmitted || rulesOmitted || rulesMayHaveChanged) {
            const groupName = getPropertyGroupById(state, field.group_id)?.name;
            if (groupName) {
                doDispatch(refetchPropertyFieldsWithJitter(groupName, field));
            }
        }

        // A renamed or added graph option would otherwise show its stale cached
        // name. An inline option list is authoritative for this caller, so it
        // replaces the cache; a withheld list is caller-specific, so the next
        // display fetches the names itself.
        if (supportsHierarchy(field)) {
            clearGraphOptionNamesForField(field.id);
            if (!optionsOmitted && Array.isArray(field.attrs?.options)) {
                const names: Record<string, string> = {};
                for (const option of field.attrs.options) {
                    if (option.id) {
                        names[option.id] = option.name;
                    }
                }
                commitGraphOptionNames(field.id, names);
            }
        }

        doDispatch({
            type: PropertyTypes.RECEIVED_PROPERTY_FIELDS,
            data: {fields: [field]},
        });

        notifyAttributeFieldChanged(field.group_id);

        if (isUserAttributeField(doGetState(), field)) {
            if (optionsOmitted) {
                doDispatch(keepCachedCustomAttributeOptions(field));
            } else {
                doDispatch({
                    type: msg.event === WebSocketEvents.PropertyFieldCreated ? GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_CREATED : GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_PATCHED,
                    data: field,
                });
            }
        }

        // Session attribute field changed; forward the updated field to the Desktop App.
        if (msg.data.object_type === SESSION_ATTRIBUTES_OBJECT_TYPE) {
            DesktopApp.updateSessionAttribute(field);
        }
    };
}

export function handlePropertyFieldDeleted(
    msg: WebSocketMessages.PropertyFieldDeleted,
): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        // Read before the reducer drops the field; the payload itself names no group.
        const groupId = getPropertyFieldById(doGetState(), msg.data.field_id)?.group_id;

        doDispatch({
            type: PropertyTypes.PROPERTY_FIELD_DELETED,
            data: {fieldId: msg.data.field_id},
        });

        notifyAttributeFieldChanged(groupId);

        // The payload carries no field, so the group it belonged to is unknown
        // here. The reducer leaves the slice alone for an id it doesn't hold,
        // which is the same membership test a group check would make.
        doDispatch({
            type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_DELETED,
            data: msg.data.field_id,
        });
    };
}

// The server emits five distinct payloads under one event, distinguished only by
// which keys are present (see TestPropertyValuesUpdatedPayloadShapes):
//
//   upsert            object_type + target_id + the target's full values array
//   single delete     same keys, but one synthesized row with an empty id
//   delete for target same keys, values "[]"
//   delete for field  field_id, no object_type/target_id, values "[]"
//   withheld          same keys as upsert, but one or more rows carry the
//                     withheld marker in place of their value
//
// A delete tombstone carries no value, and a nil RawMessage marshals to null, so
// it is byte-identical to a user-initiated `PATCH value: null` apart from the
// empty id. Treating either of the empty-array shapes as an upsert is a no-op,
// and treating a tombstone as one leaves a blank row in place of the deleted
// value — so each shape has to be routed to its own reducer action. A withheld
// row carries a real id, so it can't be mistaken for the tombstone shape either;
// it is split out below and repaired with a refetch instead of being stored.
export function handlePropertyValuesUpdated(msg: WebSocketMessages.PropertyValuesUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        let values;
        try {
            values = JSON.parse(msg.data.values ?? '[]');
        } catch {
            // invalid JSON
            return;
        }

        // Shape routing stays keyed on the full array: an event whose every row is
        // withheld must not be mistaken for the values.length === 0 branch below,
        // which would wipe the target's values for fields the client can't see.
        const withheld: Array<PropertyValue<string>> = values.filter((value: PropertyValue<unknown>) => isWithheldPropertyValue(value.value));
        const visible: Array<PropertyValue<string>> = values.filter((value: PropertyValue<unknown>) => !isWithheldPropertyValue(value.value));

        const parsedPropertyValuesUpdated = {
            object_type: msg.data.object_type,
            target_id: msg.data.target_id,
            field_id: msg.data.field_id,
            values: visible,
        };

        const {object_type: objectType, target_id: targetId, field_id: fieldId} = msg.data;
        const isTargetScoped = objectType !== undefined && targetId !== undefined;

        if (!isTargetScoped && fieldId) {
            doDispatch({
                type: PropertyTypes.PROPERTY_VALUES_DELETED_FOR_FIELD,
                data: {fieldId},
            });
        } else if (isTargetScoped && values.length === 0) {
            doDispatch({
                type: PropertyTypes.PROPERTY_VALUES_DELETED_FOR_TARGET,
                data: {targetId},
            });
        } else if (isTargetScoped && values.every((value: PropertyValue<unknown>) => !value.id)) {
            for (const value of values) {
                doDispatch({
                    type: PropertyTypes.PROPERTY_VALUE_DELETED,
                    data: {targetId: value.target_id ?? targetId, fieldId: value.field_id},
                });
            }
        } else if (visible.length > 0) {
            // Populate the Redux property values store so any component that reads
            // from entities.properties.values (e.g. GlobalClassificationBanner) gets
            // real-time updates without an extra network round-trip.
            doDispatch({
                type: PropertyTypes.RECEIVED_PROPERTY_VALUES,
                data: {values: visible},
            });
        }

        if (withheld.length > 0 && isTargetScoped) {
            const state = doGetState();
            const groupIds = new Set<string>(withheld.map((value) => value.group_id));
            for (const groupId of groupIds) {
                const groupName = getPropertyGroupById(state, groupId)?.name;
                if (groupName) {
                    doDispatch(fetchPropertyValues(groupName, objectType, targetId));
                }
            }
        }

        doDispatch(handleManagedCategoryPropertyValuesUpdated(parsedPropertyValuesUpdated));
    };
}

function fetchChannelAndAddToSidebar(channelId: string): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const {data, error} = await doDispatch(getChannelAndMyMember(channelId));

        if (data && !error) {
            doDispatch(addChannelToInitialCategory(data.channel));
        }
    };
}

export function handleUserRemovedEvent(msg: WebSocketMessages.UserRemovedFromChannel) {
    const state = getState();
    const currentChannel = getCurrentChannel(state);
    const currentUser = getCurrentUser(state);
    const config = getConfig(state);
    const license = getLicense(state);

    if (msg.broadcast.user_id === currentUser.id) {
        dispatch(loadChannelsForCurrentUser());

        const rhsChannelId = getSelectedChannelId(state);
        if (msg.data.channel_id === rhsChannelId) {
            dispatch(closeRightHandSide());
        }

        if (currentChannel && msg.data.channel_id === currentChannel.id) {
            if (msg.data.remover_id !== msg.broadcast.user_id) {
                const user = getUser(state, msg.data.remover_id);
                if (!user) {
                    dispatch(loadUser(msg.data.remover_id));
                }

                dispatch(openModal({
                    modalId: ModalIdentifiers.REMOVED_FROM_CHANNEL,
                    dialogType: RemovedFromChannelModal,
                    dialogProps: {
                        channelName: currentChannel.display_name,
                        removerId: msg.data.remover_id,
                    },
                }));
            }
        }

        const channel = getChannel(state, msg.data.channel_id ?? '');

        dispatch({
            type: ChannelTypes.LEAVE_CHANNEL,
            data: {
                id: msg.data.channel_id,
                user_id: msg.broadcast.user_id,
                team_id: channel?.team_id,
            },
        });

        if (currentChannel && msg.data.channel_id === currentChannel.id) {
            const redirect = redirectUserToDefaultTeam();
            if (isChannelPopoutWindow()) {
                redirect.then(() => window.close());
            }
        }

        if (isGuest(currentUser.roles)) {
            dispatch(removeNotVisibleUsers());
        }
    } else if (currentChannel && msg.broadcast.channel_id === currentChannel.id) {
        dispatch(getChannelStats(currentChannel.id));
        dispatch({
            type: UserTypes.RECEIVED_PROFILE_NOT_IN_CHANNEL,
            data: {id: msg.broadcast.channel_id, user_id: msg.data.user_id},
        });
        if (license?.IsLicensed === 'true' && license?.LDAPGroups === 'true' && config.EnableConfirmNotificationsToChannel === 'true') {
            dispatch(getChannelMemberCountsByGroup(currentChannel.id));
        }
    }

    if (msg.broadcast.user_id !== currentUser.id) {
        const channel = getChannel(state, msg.broadcast.channel_id);
        const members = getChannelMembersInChannels(state);
        const isMember = Object.values(members).some((member) => msg.data.user_id && member[msg.data.user_id]);
        if (channel && isGuest(currentUser.roles) && !isMember) {
            const actions = [
                {
                    type: UserTypes.PROFILE_NO_LONGER_VISIBLE,
                    data: {user_id: msg.data.user_id},
                },
                {
                    type: TeamTypes.REMOVE_MEMBER_FROM_TEAM,
                    data: {team_id: channel.team_id, user_id: msg.data.user_id},
                },
            ];
            dispatch(batchActions(actions));
        }
    }

    const channelId = msg.broadcast.channel_id || msg.data.channel_id || '';
    const userId = msg.broadcast.user_id || msg.data.user_id;
    const channel = getChannel(state, channelId);
    if (channel && !haveISystemPermission(state, {permission: Permissions.VIEW_MEMBERS}) && !haveITeamPermission(state, channel.team_id, Permissions.VIEW_MEMBERS)) {
        dispatch(batchActions([
            {
                type: UserTypes.RECEIVED_PROFILE_NOT_IN_TEAM,
                data: {id: channel.team_id, user_id: userId},
            },
            {
                type: TeamTypes.REMOVE_MEMBER_FROM_TEAM,
                data: {team_id: channel.team_id, user_id: userId},
            },
        ]));
    }
}

export async function handleUserUpdatedEvent(msg: WebSocketMessages.UserUpdated) {
    // This websocket event is sent to all non-guest users on the server, so be careful requesting data from the server
    // in response to it. That can overwhelm the server if every connected user makes such a request at the same time.
    // See https://mattermost.atlassian.net/browse/MM-40050 for more information.

    const state = getState();
    const currentUser = getCurrentUser(state);
    const user = msg.data.user;
    if (user && user.props) {
        const customStatus = user.props.customStatus ? JSON.parse(user.props.customStatus) : undefined;
        dispatch(loadCustomEmojisIfNeeded([customStatus?.emoji]));
    }

    if (currentUser.id === user.id) {
        if (user.update_at > currentUser.update_at) {
            // update user to unsanitized user data received from websocket message
            dispatch({
                type: UserTypes.RECEIVED_ME,
                data: user,
            });
            dispatch(loadRolesIfNeeded(user.roles.split(' ')));
        }
        const autotranslationIsEnabled = getConfig(state)?.EnableAutoTranslation === 'true';
        if (autotranslationIsEnabled && user.locale !== currentUser.locale) {
            dispatch(resetReloadPostsInTranslatedChannels());
        }
    } else {
        dispatch({
            type: UserTypes.RECEIVED_PROFILE,
            data: user,
        });
    }
}

function handleChannelSchemeUpdatedEvent(msg: WebSocketMessages.ChannelSchemeUpdated) {
    dispatch(getMyChannelMember(msg.broadcast.channel_id));
}

function handleRoleUpdatedEvent(msg: WebSocketMessages.RoleUpdated) {
    const role = JSON.parse(msg.data.role) as Role;

    dispatch({
        type: RoleTypes.RECEIVED_ROLE,
        data: role,
    });
}

function handleChannelCreatedEvent(msg: WebSocketMessages.ChannelCreated): ThunkActionFunc<void> {
    return async (myDispatch, myGetState) => {
        const channelId = msg.data.channel_id;
        const teamId = msg.data.team_id;
        const state = myGetState();

        if (getCurrentTeamId(state) === teamId) {
            let channel = getChannel(state, channelId);

            if (!channel) {
                await myDispatch(getChannelAndMyMember(channelId));

                channel = getChannel(myGetState(), channelId);
            }

            if (!channel) {
                return;
            }

            myDispatch(addChannelToInitialCategory(channel, false));
        }
    };
}

function handleChannelDeletedEvent(msg: WebSocketMessages.ChannelDeleted) {
    dispatch({type: ChannelTypes.RECEIVED_CHANNEL_DELETED, data: {id: msg.data.channel_id, team_id: msg.broadcast.team_id, deleteAt: msg.data.delete_at, viewArchivedChannels: true}});
}

function handleChannelUnarchivedEvent(msg: WebSocketMessages.ChannelRestored) {
    dispatch({type: ChannelTypes.RECEIVED_CHANNEL_UNARCHIVED, data: {id: msg.data.channel_id, team_id: msg.broadcast.team_id, viewArchivedChannels: true}});
}

function handlePreferenceChangedEvent(msg: WebSocketMessages.PreferenceChanged) {
    const preference = JSON.parse(msg.data.preference) as PreferenceType;
    dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [preference]});

    if (addedNewDmUser(preference)) {
        loadProfilesForDM();
    }

    if (addedNewGmUser(preference)) {
        loadProfilesForGM();
    }
}

function handlePreferencesChangedEvent(msg: WebSocketMessages.PreferencesChanged) {
    const preferences = JSON.parse(msg.data.preferences) as PreferenceType[];
    dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: preferences});

    if (preferences.findIndex(addedNewDmUser) !== -1) {
        loadProfilesForDM();
    }

    if (preferences.findIndex(addedNewGmUser) !== -1) {
        loadProfilesForGM();
    }
}

function handlePreferencesDeletedEvent(msg: WebSocketMessages.PreferencesChanged) {
    const preferences = JSON.parse(msg.data.preferences) as PreferenceType[];
    dispatch({type: PreferenceTypes.DELETED_PREFERENCES, data: preferences});
}

function addedNewDmUser(preference: PreferenceType) {
    return preference.category === Constants.Preferences.CATEGORY_DIRECT_CHANNEL_SHOW && preference.value === 'true';
}

function addedNewGmUser(preference: PreferenceType) {
    return preference.category === Constants.Preferences.CATEGORY_GROUP_CHANNEL_SHOW && preference.value === 'true';
}

export function handleStatusChangedEvent(msg: WebSocketMessages.StatusChanged) {
    return {
        type: UserTypes.RECEIVED_STATUSES,
        data: {[msg.data.user_id]: msg.data.status},
    };
}

function handleHelloEvent(msg: WebSocketMessages.Hello) {
    const prevConnectionId = getConnectionId(getState()) || '';
    const nextConnectionId = msg.data.connection_id;

    dispatch(setServerVersion(msg.data.server_version));
    dispatch(setConnectionId(nextConnectionId));
    dispatch(setServerHostname(msg.data.server_hostname));

    // Only run the heavy REST resync when the connection actually reset or missed events,
    // rather than on every WebSocket reopen when reliable WebSockets resume the same stream.
    const connectionIdChanged = Boolean(prevConnectionId) && prevConnectionId !== nextConnectionId;
    const sequenceReset = Boolean(prevConnectionId) && msg.seq === 0;
    const firstConnectionAfterReconnect = awaitingReconnectHello && (!nextConnectionId || prevConnectionId !== nextConnectionId);
    const shouldResync = missedMessagesOnReconnect || connectionIdChanged || sequenceReset || firstConnectionAfterReconnect;

    awaitingReconnectHello = false;
    missedMessagesOnReconnect = false;

    if (shouldResync) {
        reconnect();
    } else {
        retriedMissingChannelPostsForId = '';
    }
}

function handleReactionAddedEvent(msg: WebSocketMessages.PostReaction) {
    const reaction = JSON.parse(msg.data.reaction) as Reaction;

    dispatch(getCustomEmojiForReaction(reaction.emoji_name));

    dispatch({
        type: PostTypes.RECEIVED_REACTION,
        data: reaction,
    });
}

function setConnectionId(connectionId: string) {
    return {
        type: GeneralTypes.SET_CONNECTION_ID,
        payload: {connectionId},
    };
}

function setServerHostname(serverHostname: string | undefined) {
    return {
        type: GeneralTypes.SET_SERVER_HOSTNAME,
        payload: {serverHostname},
    };
}

function handleAddEmoji(msg: WebSocketMessages.EmojiAdded) {
    const data = JSON.parse(msg.data.emoji) as Emoji;

    dispatch({
        type: EmojiTypes.RECEIVED_CUSTOM_EMOJI,
        data,
    });
}

function handleReactionRemovedEvent(msg: WebSocketMessages.PostReaction) {
    const reaction = JSON.parse(msg.data.reaction) as Reaction;

    dispatch({
        type: PostTypes.REACTION_DELETED,
        data: reaction,
    });
}

function handleMultipleChannelsViewedEvent(msg: WebSocketMessages.MultipleChannelsViewed) {
    if (getCurrentUserId(getState()) === msg.broadcast.user_id) {
        dispatch(markMultipleChannelsAsRead(msg.data.channel_times));
    }
}

export function handlePluginEnabled(msg: WebSocketMessages.Plugin) {
    const manifest = msg.data.manifest;
    dispatch({type: ActionTypes.RECEIVED_WEBAPP_PLUGIN, data: manifest});

    loadPlugin(manifest).catch((error) => {
        console.error(error.message); //eslint-disable-line no-console
    });
}

export function handlePluginDisabled(msg: WebSocketMessages.Plugin) {
    const manifest = msg.data.manifest;
    removePlugin(manifest);
}

function handleUserRoleUpdated(msg: WebSocketMessages.UserRoleUpdated) {
    const user = store.getState().entities.users.profiles[msg.data.user_id];

    if (user) {
        const roles = msg.data.roles;
        const newRoles = roles.split(' ');
        const demoted = user.roles.includes(Constants.PERMISSIONS_SYSTEM_ADMIN) && !roles.includes(Constants.PERMISSIONS_SYSTEM_ADMIN);

        store.dispatch({type: UserTypes.RECEIVED_PROFILE, data: {...user, roles}});
        dispatch(loadRolesIfNeeded(newRoles));

        if (msg.data.user_id === getCurrentUserId(store.getState()) &&
                isPermissionPoliciesEnabled(store.getState())) {
            store.dispatch(clearRenderDecisions());
            store.dispatch(refreshPostsAfterPolicyChange());
            store.dispatch(fetchDmGmAccess());
        }

        if (msg.data.user_id === getCurrentUserId(store.getState()) &&
                isChannelPermissionActionsEnabled(store.getState())) {
            store.dispatch(reconcileChannelReadAccess());
        }

        if (demoted && global.location.pathname.startsWith('/admin_console')) {
            redirectUserToDefaultTeam();
        }
    }
}

function handleConfigChanged(msg: WebSocketMessages.ConfigChanged) {
    const state = getState();
    const currentConfig = getConfig(state);
    const newConfig = msg.data.config;

    // Check if EnableAutoTranslation changed from enabled to disabled
    const enableAutoTranslationWasEnabled = currentConfig?.EnableAutoTranslation === 'true';
    const enableAutoTranslationIsEnabled = newConfig?.EnableAutoTranslation === 'true';

    if (!enableAutoTranslationWasEnabled && enableAutoTranslationIsEnabled) {
        dispatch(resetReloadPostsInTranslatedChannels());
    }

    // If the permission-policies feature availability changed, cached render
    // decisions may no longer be valid; clear them so they are recomputed. The session's
    // decisions go too, and DmGmAccessSync refetches them once the flag is on.
    // Otherwise a config change can still lift a denial, e.g. by disabling ABAC, including one
    // cached for particular people while the session's own decisions allow.
    if (currentConfig?.FeatureFlagPermissionPolicies !== newConfig?.FeatureFlagPermissionPolicies) {
        store.dispatch(clearRenderDecisions({includeSessionDecisions: true}));
    } else if (hasDeniedSessionDecision(state) || hasDmGmContextDecisions(state)) {
        store.dispatch(fetchDmGmAccess({jitter: true}));
    }

    store.dispatch({type: GeneralTypes.CLIENT_CONFIG_RECEIVED, data: newConfig});
}

function handleLicenseChanged(msg: WebSocketMessages.LicenseChanged) {
    store.dispatch({type: GeneralTypes.CLIENT_LICENSE_RECEIVED, data: msg.data.license});

    // A license change can flip ABAC availability, so clear cached render
    // decisions; they will be recomputed on demand.
    store.dispatch(clearRenderDecisions());
    store.dispatch(fetchDmGmAccess({jitter: true}));

    // Refresh server limits when license changes since limits may have changed
    dispatch(getServerLimits());
}

function handleOpenDialogEvent(msg: WebSocketMessages.OpenDialog) {
    const data = (msg.data && msg.data.dialog);
    const dialog = JSON.parse(data) as OpenDialogRequest || {};

    // Store the dialog before the trigger-id guard. The WS open_dialog event can
    // arrive before the command/action response has set dialogTriggerId; storing
    // the dialog now lets the store.subscribe fallback in interactive_dialog.ts
    // open it once the trigger id lands. Skipping this dispatch loses the dialog.
    store.dispatch({type: IntegrationTypes.RECEIVED_DIALOG, data: dialog});

    const currentTriggerId = getState().entities.integrations.dialogTriggerId;

    if (dialog.trigger_id !== currentTriggerId) {
        return;
    }

    if (getOpenDialogCount(getState()) >= MAX_OPEN_DIALOGS) {
        // eslint-disable-next-line no-console
        console.warn('Maximum number of open dialogs reached');
        store.dispatch({type: IntegrationTypes.REMOVE_DIALOG, data: dialog.trigger_id});
        return;
    }

    const modalId = `${ModalIdentifiers.INTERACTIVE_DIALOG}_${dialog.trigger_id}`;
    store.dispatch(openModal({
        modalId,
        dialogType: DialogRouter,
        dialogProps: {
            triggerId: dialog.trigger_id,
            onExited: () => store.dispatch({type: IntegrationTypes.REMOVE_DIALOG, data: dialog.trigger_id}),
        },
    }));
}

function handleGroupUpdatedEvent(msg: WebSocketMessages.ReceivedGroup) {
    const data = JSON.parse(msg.data.group) as Group;
    dispatch(
        {
            type: GroupTypes.PATCHED_GROUP,
            data,
        },
    );
}

function handleMyGroupUpdate(groupMember: GroupMember) {
    dispatch(batchActions([
        {
            type: GroupTypes.ADD_MY_GROUP,
            id: groupMember.group_id,
        },
        {
            type: GroupTypes.RECEIVED_MEMBER_TO_ADD_TO_GROUP,
            data: groupMember,
            id: groupMember.group_id,
        },
        {
            type: UserTypes.RECEIVED_PROFILES_FOR_GROUP,
            data: [groupMember],
            id: groupMember.group_id,
        },
    ]));
}

export function handleGroupAddedMemberEvent(msg: WebSocketMessages.GroupMember): ThunkActionFunc<void> {
    return async (doDispatch, doGetState) => {
        const state = doGetState();
        const currentUserId = getCurrentUserId(state);
        const groupMember = JSON.parse(msg.data.group_member) as GroupMember;

        if (currentUserId === groupMember.user_id) {
            const group = getGroup(state, groupMember.group_id);
            if (group) {
                handleMyGroupUpdate(groupMember);
            } else {
                const {error} = await doDispatch(fetchGroup(groupMember.group_id, true));
                if (!error) {
                    handleMyGroupUpdate(groupMember);
                }
            }
        }
    };
}

function handleGroupDeletedMemberEvent(msg: WebSocketMessages.GroupMember): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();
        const currentUserId = getCurrentUserId(state);
        const data = JSON.parse(msg.data.group_member) as GroupMember;

        if (currentUserId === data.user_id) {
            dispatch(batchActions([
                {
                    type: GroupTypes.REMOVE_MY_GROUP,
                    data,
                    id: data.group_id,
                },
                {
                    type: UserTypes.RECEIVED_PROFILES_LIST_TO_REMOVE_FROM_GROUP,
                    data: [data],
                    id: data.group_id,
                },
                {
                    type: GroupTypes.RECEIVED_MEMBER_TO_REMOVE_FROM_GROUP,
                    data,
                    id: data.group_id,
                },
            ]));
        }
    };
}

function handleGroupAssociatedToTeamEvent(msg: WebSocketMessages.GroupAssociatedToTeam) {
    store.dispatch({
        type: GroupTypes.RECEIVED_GROUP_ASSOCIATED_TO_TEAM,
        data: {teamID: msg.broadcast.team_id, groups: [{id: msg.data.group_id}]},
    });
}

function handleGroupNotAssociatedToTeamEvent(msg: WebSocketMessages.GroupAssociatedToTeam) {
    store.dispatch({
        type: GroupTypes.RECEIVED_GROUP_NOT_ASSOCIATED_TO_TEAM,
        data: {teamID: msg.broadcast.team_id, groups: [{id: msg.data.group_id}]},
    });
}

function handleGroupAssociatedToChannelEvent(msg: WebSocketMessages.GroupAssociatedToChannel) {
    store.dispatch({
        type: GroupTypes.RECEIVED_GROUP_ASSOCIATED_TO_CHANNEL,
        data: {channelID: msg.broadcast.channel_id, groups: [{id: msg.data.group_id}]},
    });
}

function handleGroupNotAssociatedToChannelEvent(msg: WebSocketMessages.GroupAssociatedToChannel) {
    store.dispatch({
        type: GroupTypes.RECEIVED_GROUP_NOT_ASSOCIATED_TO_CHANNEL,
        data: {channelID: msg.broadcast.channel_id, groups: [{id: msg.data.group_id}]},
    });
}

function handleSidebarCategoryCreated(msg: WebSocketMessages.SidebarCategoryCreated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();

        if (!msg.broadcast.team_id) {
            return;
        }

        if (msg.broadcast.team_id !== getCurrentTeamId(state)) {
            // The new category will be loaded when we switch teams.
            return;
        }

        // Fetch all categories, including ones that weren't explicitly updated, in case any other categories had channels
        // moved out of them.
        doDispatch(fetchMyCategories(msg.broadcast.team_id));
    };
}

function handleSidebarCategoryUpdated(msg: WebSocketMessages.SidebarCategoryUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();

        if (!msg.broadcast.team_id) {
            return;
        }

        if (msg.broadcast.team_id !== getCurrentTeamId(state)) {
            // The updated categories will be loaded when we switch teams.
            return;
        }

        // Fetch all categories in case any other categories had channels moved out of them.
        // True indicates it is called from WebSocket
        doDispatch(fetchMyCategories(msg.broadcast.team_id, true));
    };
}

function handleSidebarCategoryDeleted(msg: WebSocketMessages.SidebarCategoryDeleted): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();

        if (!msg.broadcast.team_id) {
            return;
        }

        if (msg.broadcast.team_id !== getCurrentTeamId(state)) {
            // The category will be removed when we switch teams.
            return;
        }

        // Fetch all categories since any channels that were in the deleted category were moved to other categories.
        doDispatch(fetchMyCategories(msg.broadcast.team_id));
    };
}

function handleSidebarCategoryOrderUpdated(msg: WebSocketMessages.SidebarCategoryOrderUpdated) {
    return receivedCategoryOrder(msg.broadcast.team_id, msg.data.order);
}

export function handleUserActivationStatusChange(): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();
        const license = getLicense(state);

        // This event is fired when a user first joins the server, so refresh analytics to see if we're now over the user limit
        if (license.Cloud === 'true') {
            if (isCurrentUserSystemAdmin(state)) {
                doDispatch(getStandardAnalytics());
            }
        }
    };
}

export function handleCloudSubscriptionChanged(msg: WebSocketMessages.CloudSubscriptionChanged): ActionFunc<boolean> {
    return (doDispatch, doGetState) => {
        const state = doGetState();
        const license = getLicense(state);

        if (license.Cloud === 'true') {
            if (msg.data.subscription) {
                doDispatch({
                    type: CloudTypes.RECEIVED_CLOUD_SUBSCRIPTION,
                    data: msg.data.subscription,
                });
            }
        }
        return {data: true};
    };
}

function handleRefreshAppsBindings(): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const state = doGetState();

        doDispatch(fetchAppBindings(getCurrentChannelId(state)));

        const siteURL = state.entities.general.config.SiteURL;
        const currentURL = window.location.href;
        let threadIdentifier;
        if (siteURL && currentURL.startsWith(siteURL)) {
            const parts = currentURL.substr(siteURL.length + (siteURL.endsWith('/') ? 0 : 1)).split('/');
            if (parts.length === 3 && parts[1] === 'threads') {
                threadIdentifier = parts[2];
            }
        }
        const rhsPost = getSelectedPost(state);
        let selectedThread;
        if (threadIdentifier) {
            selectedThread = getThread(state, threadIdentifier);
        }
        const rootID = threadIdentifier || rhsPost?.id;
        const channelID = selectedThread?.post?.channel_id || rhsPost?.channel_id;
        if (!rootID) {
            return {data: true};
        }

        doDispatch(fetchRHSAppsBindings(channelID));
        return {data: true};
    };
}

export function handleAppsPluginEnabled() {
    dispatch(handleRefreshAppsBindings());

    return {
        type: AppsTypes.APPS_PLUGIN_ENABLED,
    };
}

export function handleAppsPluginDisabled() {
    return {
        type: AppsTypes.APPS_PLUGIN_DISABLED,
    };
}

function handleFirstAdminVisitMarketplaceStatusReceivedEvent(msg: WebSocketMessages.FirstAdminVisitMarketplaceStatusReceived) {
    const receivedData = JSON.parse(msg.data.firstAdminVisitMarketplaceStatus) as boolean;
    store.dispatch({type: GeneralTypes.FIRST_ADMIN_VISIT_MARKETPLACE_STATUS_RECEIVED, data: receivedData});
}

function handleThreadReadChanged(msg: WebSocketMessages.ThreadReadChanged): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        if ('thread_id' in msg.data && msg.data.thread_id) {
            const state = doGetState();
            const thread = getThreads(state)?.[msg.data.thread_id];

            // skip marking the thread as read (when the user is viewing the thread)
            if (thread && !isThreadOpen(state, thread.id)) {
                doDispatch(updateThreadLastOpened(thread.id, msg.data.timestamp));
            }

            doDispatch(
                handleReadChanged(
                    msg.data.thread_id,
                    msg.broadcast.team_id,
                    msg.data.channel_id,
                    {
                        lastViewedAt: msg.data.timestamp,
                        prevUnreadMentions: thread?.unread_mentions ?? msg.data.previous_unread_mentions,
                        newUnreadMentions: msg.data.unread_mentions,
                        prevUnreadReplies: thread?.unread_replies ?? msg.data.previous_unread_replies,
                        newUnreadReplies: msg.data.unread_replies,
                    },
                ),
            );
        } else if (msg.broadcast.channel_id) {
            doDispatch(handleAllThreadsInChannelMarkedRead(msg.broadcast.channel_id, msg.data.timestamp));
        } else {
            doDispatch(handleAllMarkedRead(msg.broadcast.team_id));
        }
    };
}

function handleThreadUpdated(msg: WebSocketMessages.ThreadUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        let threadData;
        try {
            threadData = JSON.parse(msg.data.thread) as UserThread;
        } catch {
            // invalid JSON
            return;
        }

        const state = doGetState();
        const currentUserId = getCurrentUserId(state);
        const currentTeamId = getCurrentTeamId(state);

        let lastViewedAt;

        // if current user has replied to the thread
        // make sure to set following as true
        if (currentUserId === threadData.post.user_id) {
            threadData.is_following = true;
        }

        if (isThreadOpen(state, threadData.id) && window.isActive && !isThreadManuallyUnread(state, threadData.id)) {
            lastViewedAt = Date.now();

            // Sometimes `Date.now()` was generating a timestamp before the
            // last_reply_at of the thread, thus marking the thread as unread
            // instead of read. Here we set the timestamp to after the
            // last_reply_at if this happens.
            if (lastViewedAt < threadData.last_reply_at) {
                lastViewedAt = threadData.last_reply_at + 1;
            }

            // prematurely update thread data as read
            // so we won't flash the indicators when
            // we mark the thread as read on the server
            threadData.last_viewed_at = lastViewedAt;
            threadData.unread_mentions = 0;
            threadData.unread_replies = 0;

            // mark thread as read on the server
            dispatch(updateThreadRead(currentUserId, currentTeamId, threadData.id, lastViewedAt));
        }

        handleThreadArrived(doDispatch, doGetState, threadData, msg.broadcast.team_id, msg.data.previous_unread_replies, msg.data.previous_unread_mentions);
    };
}

function handleThreadFollowChanged(msg: WebSocketMessages.ThreadFollowedChanged): ThunkActionFunc<void> {
    return async (doDispatch, doGetState) => {
        const state = doGetState();
        const thread = getThread(state, msg.data.thread_id);
        if (!thread && msg.data.state && msg.data.reply_count) {
            await doDispatch(fetchThread(getCurrentUserId(state), msg.broadcast.team_id, msg.data.thread_id, true));
        }
        handleFollowChanged(doDispatch, msg.data.thread_id, msg.broadcast.team_id, msg.data.state);
    };
}

function handlePostAcknowledgementAdded(msg: WebSocketMessages.PostAcknowledgement) {
    const data = JSON.parse(msg.data.acknowledgement) as PostAcknowledgement;

    return {
        type: PostTypes.CREATE_ACK_POST_SUCCESS,
        data,
    };
}

function handlePostAcknowledgementRemoved(msg: WebSocketMessages.PostAcknowledgement) {
    const data = JSON.parse(msg.data.acknowledgement) as PostAcknowledgement;

    return {
        type: PostTypes.DELETE_ACK_POST_SUCCESS,
        data,
    };
}

function handleUpsertDraftEvent(msg: WebSocketMessages.PostDraft): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const draft = JSON.parse(msg.data.draft) as Draft;
        const {key, value} = transformServerDraft(draft);
        value.show = true;

        doDispatch(setGlobalDraft(key, value, true));
    };
}

function handleCreateScheduledPostEvent(msg: WebSocketMessages.ScheduledPost): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const scheduledPost = JSON.parse(msg.data.scheduledPost) as ScheduledPost;
        const state = getState();
        const teamId = getTeamIdByChannelId(state, scheduledPost.channel_id);

        doDispatch({
            type: ScheduledPostTypes.SINGLE_SCHEDULED_POST_RECEIVED,
            data: {
                scheduledPost,
                teamId,
            },
        });
    };
}

function handleUpdateScheduledPostEvent(msg: WebSocketMessages.ScheduledPost): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const scheduledPost = JSON.parse(msg.data.scheduledPost) as ScheduledPost;
        const teamId = getScheduledPostTeamId(getState(), scheduledPost);

        doDispatch({
            type: ScheduledPostTypes.SCHEDULED_POST_UPDATED,
            data: {
                scheduledPost,
                teamId,
            },
        });
    };
}

function handleDeleteScheduledPostEvent(msg: WebSocketMessages.ScheduledPost): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const scheduledPost = JSON.parse(msg.data.scheduledPost) as ScheduledPost;

        doDispatch({
            type: ScheduledPostTypes.SCHEDULED_POST_DELETED,
            data: {
                scheduledPost,
            },
        });
    };
}

function handleDeleteDraftEvent(msg: WebSocketMessages.PostDraft): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const draft = JSON.parse(msg.data.draft) as Draft;
        const {key} = transformServerDraft(draft);

        doDispatch(setGlobalItem(key, {
            message: '',
            fileInfos: [],
            uploadsInProgress: [],
        }));
    };
}

function handlePersistentNotification(msg: WebSocketMessages.PersistentNotificationTriggered): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const post = JSON.parse(msg.data.post) as Post;

        doDispatch(sendDesktopNotification(post, msg.data));
    };
}

function handleChannelBookmarkCreated(msg: WebSocketMessages.ChannelBookmarkCreated) {
    const bookmark = JSON.parse(msg.data.bookmark) as ChannelBookmarkWithFileInfo;

    return {
        type: ChannelBookmarkTypes.RECEIVED_BOOKMARK,
        data: bookmark,
    };
}

function handleChannelBookmarkUpdated(msg: WebSocketMessages.ChannelBookmarkUpdated): ThunkActionFunc<void> {
    return async (doDispatch) => {
        const {updated, deleted} = JSON.parse(msg.data.bookmarks) as UpdateChannelBookmarkResponse;

        if (updated) {
            doDispatch({
                type: ChannelBookmarkTypes.RECEIVED_BOOKMARK,
                data: updated,
            });
        }

        if (deleted) {
            doDispatch({
                type: ChannelBookmarkTypes.BOOKMARK_DELETED,
                data: deleted,
            });
        }
    };
}

function handleChannelBookmarkDeleted(msg: WebSocketMessages.ChannelBookmarkDeleted) {
    const bookmark = JSON.parse(msg.data.bookmark) as ChannelBookmarkWithFileInfo;

    return {
        type: ChannelBookmarkTypes.BOOKMARK_DELETED,
        data: bookmark,
    };
}

function handleChannelBookmarkSorted(msg: WebSocketMessages.ChannelBookmarkSorted) {
    const bookmarks = JSON.parse(msg.data.bookmarks) as ChannelBookmarkWithFileInfo[];

    return {
        type: ChannelBookmarkTypes.RECEIVED_BOOKMARKS,
        data: {channelId: msg.broadcast.channel_id, bookmarks},
    };
}

export function handleCustomAttributeValuesUpdated(msg: WebSocketMessages.CPAValuesUpdated): ThunkActionFunc<void> {
    return (doDispatch, doGetState) => {
        const entries = Object.entries(msg.data.values);
        const withheld = entries.filter(([, value]) => isWithheldPropertyValue(value));
        const visible = Object.fromEntries(entries.filter(([, value]) => !isWithheldPropertyValue(value)));

        if (Object.keys(visible).length > 0) {
            doDispatch({
                type: UserTypes.RECEIVED_CPA_VALUES,
                data: {userID: msg.data.user_id, customAttributeValues: visible},
            });
        }

        // A withheld field id is dropped rather than stored, so the reducer's merge
        // leaves whatever the store already had for it until the refetch below lands.
        if (withheld.length > 0) {
            doDispatch(getCustomProfileAttributeValues(msg.data.user_id));
        }

        // The current user's attribute values are an input to ABAC evaluation, so
        // their render decisions are now stale. Other users' updates do not affect
        // the current user's own decisions.
        if (msg.data.user_id === getCurrentUserId(doGetState()) &&
                isPermissionPoliciesEnabled(doGetState())) {
            doDispatch(clearRenderDecisions());
            doDispatch(refreshPostsAfterPolicyChange());
            doDispatch(fetchDmGmAccess());
            return;
        }

        // Another person's values feed the decisions cached for conversations with them. Drop only
        // those, with no request: whoever shows one asks again. The event reaches every client, so
        // a refetch here would spike during a bulk attribute sync.
        const contextIds = dmGmContextDecisionIdsWith(doGetState(), msg.data.user_id);
        if (contextIds.length > 0) {
            doDispatch(invalidateDmGmContextDecisions(contextIds));
        }
    };
}

// The decisions cached for particular people or conversations that userId is part of. A group
// message whose members aren't loaded counts, since it may include them.
function dmGmContextDecisionIdsWith(state: GlobalState, userId: string): string[] {
    const forType = state.entities.renderPermissions?.byResource?.[ACCESS_CONTROL_RESOURCE_TYPE_PERMISSION];
    if (!forType) {
        return [];
    }

    return Object.keys(forType).filter((id) => {
        if (id === ACCESS_CONTROL_SYSTEM_RESOURCE_ID) {
            return false;
        }
        if (id.startsWith('users:')) {
            return id.slice('users:'.length).split(',').includes(userId);
        }

        const channel = state.entities.channels.channels[id];
        if (channel?.type === Constants.DM_CHANNEL) {
            return channel.name.split('__').includes(userId);
        }
        const members = state.entities.users.profilesInChannel[id];
        return !members || members.has(userId);
    });
}

export function handleCustomAttributesCreated(msg: WebSocketMessages.CPAFieldCreated): ThunkActionFunc<void> {
    return (dispatch) => {
        const field = msg.data.field;
        if (field.attrs?.options_omitted === true) {
            dispatch(keepCachedCustomAttributeOptions(field, true));
            return;
        }
        dispatch({
            type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_CREATED,
            data: field,
        });
    };
}

export function handleCustomAttributesUpdated(msg: WebSocketMessages.CPAFieldUpdated): ThunkActionFunc<void> {
    return (dispatch) => {
        const {field, delete_values: deleteValues} = msg.data;

        // Check if server indicates values should be deleted
        if (deleteValues) {
            // Clear values for the field when type changes
            dispatch({
                type: UserTypes.CLEAR_CPA_VALUES,
                data: {fieldId: field.id},
            });
        }

        if (field.attrs?.options_omitted === true) {
            dispatch(keepCachedCustomAttributeOptions(field, true));
            return;
        }

        // Update the field
        dispatch({
            type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_PATCHED,
            data: field,
        });
    };
}

export function handleCustomAttributesDeleted(msg: WebSocketMessages.CPAFieldDeleted) {
    return {
        type: GeneralTypes.CUSTOM_PROFILE_ATTRIBUTE_FIELD_DELETED,
        data: msg.data.field_id,
    };
}

export function handleContentFlaggingReportValueChanged(msg: WebSocketMessages.ContentFlaggingReportValueUpdated) {
    return {
        type: ContentFlaggingTypes.CONTENT_FLAGGING_REPORT_VALUE_UPDATED,
        data: msg.data,
    };
}

export function handlePostTranslationUpdated(msg: WebSocketMessages.PostTranslationUpdated): ThunkActionFunc<void> {
    return (dispatch, getState) => {
        const locale = getCurrentLocale(getState());
        const t = msg.data.translations[locale];
        if (!t) {
            return;
        }

        dispatch({
            type: PostTypes.POST_TRANSLATION_UPDATED,
            data: {
                object_id: msg.data.object_id,
                language: locale,
                ...t,
            },
        });
    };
}

export function handleJobUpdated(msg: WebSocketMessages.JobUpdated): ThunkActionFunc<void> {
    return (dispatch) => {
        let job;
        try {
            job = JSON.parse(msg.data.job) as Job;
        } catch {
            return;
        }
        dispatch({
            type: JobTypes.RECEIVED_JOB,
            data: job,
        });
    };
}

export function handleRecapUpdated(msg: WebSocketMessages.RecapUpdated): ThunkActionFunc<void> {
    const recapId = msg.data.recap_id;

    return async (doDispatch) => {
        // Fetch the updated recap and dispatch to Redux
        doDispatch(getRecap(recapId));
    };
}

export function handleFileDownloadRejected(msg: WebSocketMessages.FileDownloadRejected): ThunkActionFunc<void> {
    return (dispatch, getState) => {
        const {file_id: fileId, file_name: fileName, rejection_reason: rejectionReason, channel_id: channelId, post_id: postId, download_type: downloadType} = msg.data;

        // Store the rejected file ID in Redux state
        dispatch({
            type: FileTypes.FILE_DOWNLOAD_REJECTED,
            data: {
                file_id: fileId,
                file_name: fileName,
                rejection_reason: rejectionReason,
                channel_id: channelId,
                post_id: postId,
                download_type: downloadType,
            },
        });

        // Handle different download types appropriately:
        // - Thumbnail: Small preview in message list, loaded automatically, no modal, no toast
        // - Preview: Can be either:
        //   a) Large image in channel list (SingleImageView) - loaded automatically, no modal, no toast
        //   b) Full-screen modal view - user clicked, modal open, close it WITH toast
        // - File: User clicked download button, close modal WITH toast
        // - Public: User requested public link, close modal WITH toast

        if (downloadType === FileDownloadTypes.THUMBNAIL) {
            // Thumbnails are loaded automatically in the background
            // No modal to close, no toast to show
            return;
        }

        if (downloadType === FileDownloadTypes.PREVIEW) {
            // Check if the file preview modal is actually open
            const state = getState();
            const isModalOpen = state.views?.modals?.modalState?.[ModalIdentifiers.FILE_PREVIEW_MODAL]?.open;

            if (!isModalOpen) {
                // Preview was loaded in channel list (SingleImageView), not in modal
                // This is an automatic background load, no toast needed
                return;
            }

            // Modal is open, so user clicked to view the preview
            // Close the modal and show toast to explain why
            // Continue to close modal and show toast below
        }

        // Close the file preview modal for preview (when open), file, and public rejections
        dispatch(closeModal(ModalIdentifiers.FILE_PREVIEW_MODAL));

        // Show a toast notification to explain why the modal was closed
        // Use normalized message format for all file types
        const intl = getIntl();

        const displayMessage = intl.formatMessage(
            {id: 'file_download.rejected.file', defaultMessage: 'File access blocked: {reason}'},
            {reason: rejectionReason},
        );

        // Show toast notification using the existing InfoToast system
        dispatch(openModal({
            modalId: ModalIdentifiers.INFO_TOAST,
            dialogType: InfoToast,
            dialogProps: {
                content: {
                    icon: React.createElement(AlertCircleOutlineIcon, {size: 18}),
                    message: displayMessage,
                },
                position: 'bottom-center',
                onExited: () => {
                    // Close the modal when the toast is dismissed
                    dispatch(closeModal(ModalIdentifiers.INFO_TOAST));
                },
            },
        }));
    };
}

export function handleFileUploadRejected(msg: WebSocketMessages.FileUploadRejected): ThunkActionFunc<void> {
    return (dispatch) => {
        const {rejection_reason: rejectionReason} = msg.data;

        const intl = getIntl();
        const displayMessage = intl.formatMessage(
            {id: 'file_upload.rejected.file', defaultMessage: 'File upload blocked: {reason}'},
            {reason: rejectionReason},
        );

        dispatch(openModal({
            modalId: ModalIdentifiers.INFO_TOAST,
            dialogType: InfoToast,
            dialogProps: {
                content: {
                    icon: React.createElement(AlertCircleOutlineIcon, {size: 18}),
                    message: displayMessage,
                },
                position: 'bottom-center',
                onExited: () => {
                    dispatch(closeModal(ModalIdentifiers.INFO_TOAST));
                },
            },
        }));
    };
}

function handleShowToast(msg: WebSocketMessages.ShowToast): ThunkActionFunc<void> {
    return (doDispatch) => {
        const {message, position} = msg.data;
        if (message) {
            const toastPosition = position as 'top-left' | 'top-center' | 'top-right' | 'bottom-left' | 'bottom-center' | 'bottom-right' | undefined;
            doDispatch(openModal({
                modalId: ModalIdentifiers.INFO_TOAST,
                dialogType: InfoToast,
                dialogProps: {
                    content: {
                        message,
                        icon: React.createElement(InformationOutlineIcon, {size: 18}),
                    },
                    position: toastPosition || 'bottom-right',
                    onExited: () => {
                        doDispatch(closeModal(ModalIdentifiers.INFO_TOAST));
                    },
                },
            }));
        }
    };
}
