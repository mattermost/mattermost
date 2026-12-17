// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import debounce from 'lodash/debounce';
import type {AnyAction} from 'redux';
import {batchActions} from 'redux-batched-actions';

import type {Post} from '@mattermost/types/posts';

import {SearchTypes} from 'mattermost-redux/action_types';
import {getChannel} from 'mattermost-redux/actions/channels';
import {getPostsByIds, getPost as fetchPost} from 'mattermost-redux/actions/posts';
import {
    clearSearch,
    getFlaggedPosts,
    getPinnedPosts,
    searchPostsWithParams,
    searchFilesWithParams,
} from 'mattermost-redux/actions/search';
import {getCurrentChannelId, getCurrentChannelNameForSearchShortcut, getChannel as getChannelSelector} from 'mattermost-redux/selectors/entities/channels';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getMyGroupMentionKeys} from 'mattermost-redux/selectors/entities/groups';
import {getLatestInteractablePostId, getPost, getPostIdsInChannel, isPostIdSending} from 'mattermost-redux/selectors/entities/posts';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentTimezone} from 'mattermost-redux/selectors/entities/timezone';
import {getCurrentUser, getCurrentUserMentionKeys} from 'mattermost-redux/selectors/entities/users';

import {
    getSearchType,
    getSearchTerms,
    getRhsState,
    getIsRhsOpen,
    getPluggableId,
    getExplicitSearchTeam,
    getMentionFilters,
    getFilesSearchExtFilter,
    getPreviousRhsState,
    getPreviousSelectedPostId,
    getPreviousPluggableId,
    getSelectedEntity,
    getSelectedPostId,
    getSearchTeam,
} from 'selectors/rhs';

import {SidebarSize} from 'components/resizable_sidebar/constants';

import {ActionTypes, RHSStates, Constants} from 'utils/constants';
import {canSearchFiles} from 'utils/file_utils';
import {buildMentionSearchQuery, defaultMentionFilters, mentionKeysForTypes} from 'utils/mention_search';
import {Mark, Measure, measureAndReport} from 'utils/performance_telemetry';
import {getBrowserUtcOffset, getUtcOffsetForTimeZone} from 'utils/timezone';

import type {ActionFunc, ActionFuncAsync, GlobalState, ThunkActionFunc} from 'types/store';
import type {EntitySelection, MentionFilters, MentionType, RhsState} from 'types/store/rhs';

function selectPostWithPreviousState(post: Post, previousRhsState?: RhsState): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const state = getState();

        dispatch(selectPost(post, previousRhsState || getRhsState(state)));

        return {data: true};
    };
}

function selectPostCardFromRightHandSideSearchWithPreviousState(post: Post, previousRhsState?: RhsState): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();

        dispatch({
            type: ActionTypes.SELECT_POST_CARD,
            postId: post.id,
            channelId: post.channel_id,
            previousRhsState: previousRhsState || getRhsState(state),
        });

        return {data: true};
    };
}

export function updateRhsState(rhsState: string, channelId?: string, previousRhsState?: RhsState): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const action: AnyAction = {
            type: ActionTypes.UPDATE_RHS_STATE,
            state: rhsState,
        };

        if ([
            RHSStates.PIN,
            RHSStates.CHANNEL_FILES,
            RHSStates.CHANNEL_INFO,
            RHSStates.CHANNEL_MEMBERS,
        ].includes(rhsState)) {
            action.channelId = channelId || getCurrentChannelId(getState());
        }
        if (previousRhsState) {
            action.previousRhsState = previousRhsState;
        }

        dispatch(action);

        return {data: true};
    };
}

export function openShowEditHistory(post: Post) {
    return {
        type: ActionTypes.UPDATE_RHS_STATE,
        state: RHSStates.EDIT_HISTORY,
        postId: post.id,
        channelId: post.channel_id,
        timestamp: Date.now(),
    };
}

export function goBack(): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const prevState = getPreviousRhsState(getState());
        const defaultTab = 'channel-info';

        dispatch({
            type: ActionTypes.RHS_GO_BACK,
            state: prevState || defaultTab,
        });

        return {data: true};
    };
}

export function selectPostFromRightHandSideSearch(post: Post) {
    return selectPostWithPreviousState(post);
}

export function selectPostFromRightHandSideSearchByPostId(postId: string): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const post = getPost(getState(), postId);
        return dispatch(selectPostFromRightHandSideSearch(post));
    };
}

const PENDING_POST_TIMEOUT = 5000;
const PENDING_POST_POLL_INTERVAL = 100;

// A post that is being retried keeps failed set until the server replies, so whether it is
// being sent comes from pendingPostIds rather than from the post itself
function isPostSending(state: GlobalState, postId: string) {
    const post = getPost(state, postId);
    return Boolean(post && post.id === post.pending_post_id && isPostIdSending(state, postId));
}

async function waitForPendingPostToBeConfirmed(getState: () => GlobalState, channelId: string, pendingPostId: string) {
    for (let elapsed = 0; elapsed < PENDING_POST_TIMEOUT; elapsed += PENDING_POST_POLL_INTERVAL) {
        // eslint-disable-next-line no-await-in-loop
        await new Promise((resolve) => setTimeout(resolve, PENDING_POST_POLL_INTERVAL));

        const state = getState();
        if (getPost(state, pendingPostId)) {
            if (!isPostIdSending(state, pendingPostId)) {
                // The send failed
                return false;
            }
            continue;
        }

        // The pending copy is gone: either the confirmed post replaced it, or the post was cancelled
        return Boolean(getPostIdsInChannel(state, channelId)?.some((postId) => getPost(state, postId)?.pending_post_id === pendingPostId));
    }

    return false;
}

function getRhsSnapshot(state: GlobalState) {
    return {
        channelId: getCurrentChannelId(state),
        selectedPostId: getSelectedPostId(state),
        rhsState: getRhsState(state),
        isRhsOpen: getIsRhsOpen(state),
    };
}

function isSameRhsSnapshot(a: ReturnType<typeof getRhsSnapshot>, b: ReturnType<typeof getRhsSnapshot>) {
    return a.channelId === b.channelId &&
        a.selectedPostId === b.selectedPostId &&
        a.rhsState === b.rhsState &&
        a.isRhsOpen === b.isRhsOpen;
}

export function replyToLatestPostInChannel(channelId: string): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const newestPostId = getPostIdsInChannel(getState(), channelId)?.[0];
        if (newestPostId && isPostSending(getState(), newestPostId)) {
            const startingSnapshot = getRhsSnapshot(getState());

            const confirmed = await waitForPendingPostToBeConfirmed(getState, channelId, newestPostId);

            // Don't replace whatever the user opened or switched to while waiting
            const userNavigatedAway = !isSameRhsSnapshot(startingSnapshot, getRhsSnapshot(getState()));
            if (!confirmed || userNavigatedAway) {
                return {data: false};
            }
        }

        const postId = getLatestInteractablePostId(getState(), channelId);
        return dispatch(selectPostFromRightHandSideSearchByPostId(postId));
    };
}

export function updateSearchTerms(terms: string) {
    return {
        type: ActionTypes.UPDATE_RHS_SEARCH_TERMS,
        terms,
    };
}

export function updateSearchTeam(teamId: string | null) {
    return {
        type: ActionTypes.UPDATE_RHS_SEARCH_TEAM,
        teamId,
    };
}

export function setRhsSize(rhsSize?: SidebarSize) {
    let newSidebarSize = rhsSize;
    if (!newSidebarSize) {
        const width = window.innerWidth;

        switch (true) {
        case width <= Constants.SMALL_SIDEBAR_BREAKPOINT: {
            newSidebarSize = SidebarSize.SMALL;
            break;
        }
        case width > Constants.SMALL_SIDEBAR_BREAKPOINT && width <= Constants.MEDIUM_SIDEBAR_BREAKPOINT: {
            newSidebarSize = SidebarSize.MEDIUM;
            break;
        }
        case width > Constants.MEDIUM_SIDEBAR_BREAKPOINT && width <= Constants.LARGE_SIDEBAR_BREAKPOINT: {
            newSidebarSize = SidebarSize.LARGE;
            break;
        }
        default: {
            newSidebarSize = SidebarSize.XLARGE;
        }
        }
    }
    return {
        type: ActionTypes.SET_RHS_SIZE,
        size: newSidebarSize,
    };
}

export function updateSearchTermsForShortcut(): ThunkActionFunc<unknown> {
    return (dispatch, getState) => {
        const currentChannelName = getCurrentChannelNameForSearchShortcut(getState());
        return dispatch(updateSearchTerms(`in:${currentChannelName} `));
    };
}

export function updateSearchType(searchType: string) {
    return {
        type: ActionTypes.UPDATE_RHS_SEARCH_TYPE,
        searchType,
    };
}

function updateSearchResultsTerms(terms: string) {
    return {
        type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TERMS,
        terms,
    };
}

function updateSearchResultsType(searchType: string) {
    return {
        type: ActionTypes.UPDATE_RHS_SEARCH_RESULTS_TYPE,
        searchType,
    };
}

export function performSearch(terms: string, teamId: string, isMentionSearch?: boolean): ThunkActionFunc<unknown> {
    return (dispatch, getState) => {
        const extensionsFilters = getFilesSearchExtFilter(getState());

        const extensions = extensionsFilters?.map((ext) => `ext:${ext}`).join(' ');
        let termsWithExtensionsFilters = terms;
        if (extensions?.trim().length > 0) {
            termsWithExtensionsFilters += ` ${extensions}`;
        }

        // timezone offset in seconds
        const userCurrentTimezone = getCurrentTimezone(getState());
        const timezoneOffset = ((userCurrentTimezone && (userCurrentTimezone.length > 0)) ? getUtcOffsetForTimeZone(userCurrentTimezone) : getBrowserUtcOffset()) * 60;
        const messagesPromise = dispatch(searchPostsWithParams(teamId, {terms, is_or_search: Boolean(isMentionSearch), include_deleted_channels: true, time_zone_offset: timezoneOffset, page: 0, per_page: 20}));
        const filesPromise = canSearchFiles(getConfig(getState())) ? dispatch(searchFilesWithParams(teamId, {terms: termsWithExtensionsFilters, is_or_search: Boolean(isMentionSearch), include_deleted_channels: true, time_zone_offset: timezoneOffset, page: 0, per_page: 20})) : Promise.resolve({data: undefined});
        return Promise.all([filesPromise, messagesPromise]);
    };
}

export function filterFilesSearchByExt(extensions: string[]) {
    return {
        type: ActionTypes.SET_FILES_FILTER_BY_EXT,
        data: extensions,
    };
}

export function showSearchResults(isMentionSearch = false): ThunkActionFunc<unknown> {
    return (dispatch, getState) => {
        const state = getState();

        const searchTerms = getSearchTerms(state);
        const teamId = getSearchTeam(state);
        const searchType = getSearchType(state);

        // A mention search is rebuilt from its filters rather than from the terms, so that re-running
        // it keeps the channel and date filters it was showing.
        if (isMentionSearch) {
            return dispatch(runMentionSearch(getMentionFilters(state), getExplicitSearchTeam(state)));
        }

        dispatch(updateRhsState(RHSStates.SEARCH));
        dispatch(updateSearchResultsTerms(searchTerms));
        dispatch(updateSearchResultsType(searchType));

        return dispatch(performSearch(searchTerms, teamId));
    };
}

export function showRHSPlugin(pluggableId: string) {
    return {
        type: ActionTypes.UPDATE_RHS_STATE,
        state: RHSStates.PLUGIN,
        pluggableId,
    };
}

export function showChannelMembers(channelId: string, inEditingMode = false): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();

        if (inEditingMode) {
            await dispatch(setEditChannelMembers(true));
        }

        let previousRhsState = getRhsState(state);
        if (previousRhsState === RHSStates.CHANNEL_MEMBERS) {
            previousRhsState = getPreviousRhsState(state);
        }
        dispatch({
            type: ActionTypes.UPDATE_RHS_STATE,
            channelId,
            state: RHSStates.CHANNEL_MEMBERS,
            previousRhsState,
        });

        return {data: true};
    };
}

export function hideRHSPlugin(pluggableId: string): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const state = getState();

        if (getPluggableId(state) === pluggableId) {
            dispatch(closeRightHandSide());
        }

        return {data: true};
    };
}

export function toggleRHSPlugin(pluggableId: string): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const state = getState();

        if (getPluggableId(state) === pluggableId) {
            dispatch(hideRHSPlugin(pluggableId));
            return {data: false};
        }

        dispatch(showRHSPlugin(pluggableId));
        return {data: true};
    };
}

export function showFlaggedPosts(): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const teamId = getCurrentTeamId(state);

        dispatch({
            type: ActionTypes.UPDATE_RHS_STATE,
            state: RHSStates.FLAG,
        });

        const results = await dispatch(getFlaggedPosts());
        let data;
        if ('data' in results) {
            data = results.data;
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_POSTS,
                data,
            },
            {
                type: SearchTypes.RECEIVED_SEARCH_TERM,
                data: {
                    teamId,
                    terms: null,
                    isOrSearch: false,
                },
            },
        ]));

        return {data: true};
    };
}

export function showPinnedPosts(channelId?: string): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();
        const currentChannelId = getCurrentChannelId(state);
        const teamId = getCurrentTeamId(state);

        let previousRhsState = getRhsState(state);
        if (previousRhsState === RHSStates.PIN) {
            previousRhsState = getPreviousRhsState(state);
        }
        dispatch({
            type: ActionTypes.UPDATE_RHS_STATE,
            channelId: channelId || currentChannelId,
            state: RHSStates.PIN,
            previousRhsState,
        });

        const results = await dispatch(getPinnedPosts(channelId || currentChannelId));

        let data;
        if ('data' in results) {
            data = results.data;
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_POSTS,
                data,
            },
            {
                type: SearchTypes.RECEIVED_SEARCH_TERM,
                data: {
                    teamId,
                    terms: null,
                    isOrSearch: false,
                },
            },
        ]));

        return {data: true};
    };
}

export function showChannelFiles(channelId: string): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();
        const teamId = getSearchTeam(state);

        let previousRhsState = getRhsState(state);
        if (previousRhsState === RHSStates.CHANNEL_FILES) {
            previousRhsState = getPreviousRhsState(state);
        }
        dispatch({
            type: ActionTypes.UPDATE_RHS_STATE,
            channelId,
            state: RHSStates.CHANNEL_FILES,
            previousRhsState,
        });
        dispatch(updateSearchType('files'));

        const results = await dispatch(performSearch('channel:' + channelId, teamId));
        const fileData = results instanceof Array ? results[0].data : null;
        const missingPostIds: string[] = [];

        if (fileData) {
            Object.values(fileData.file_infos).forEach((file: any) => {
                const postId = file?.post_id;

                if (postId && !getPost(state, postId)) {
                    missingPostIds.push(postId);
                }
            });
        }
        if (missingPostIds.length > 0) {
            await dispatch(getPostsByIds(missingPostIds));
        }

        let data: any;
        if (results && results instanceof Array && results.length === 2 && 'data' in results[1]) {
            data = results[1].data;
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_POSTS,
                data,
            },
            {
                type: SearchTypes.RECEIVED_SEARCH_TERM,
                data: {
                    teamId,
                    terms: null,
                    isOrSearch: false,
                },
            },
        ]));

        return {data: true};
    };
}

function getMentionSearchKeys(state: GlobalState, types: MentionType[]): string[] {
    const user = getCurrentUser(state);

    return mentionKeysForTypes(
        types,
        user?.username ?? '',
        getCurrentUserMentionKeys(state),
        getMyGroupMentionKeys(state, false),
    );
}

// runMentionSearch is the single place a recent mentions search is assembled. The filters are held in
// the RHS state rather than written into the search terms, so that the search box keeps showing the
// mention keys and the chips have real ids to render names from.
function runMentionSearch(filters: MentionFilters, teamId: string | null): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const state = getState();
        const mentionKeys = getMentionSearchKeys(state, filters.mentionTypes);

        // Terms shown in the search box, without the filters. The trailing space lets the user keep
        // typing after them.
        const terms = mentionKeys.join(' ').trim() + ' ';

        // With no keys to match, an in: or date filter on its own would return every post it allows
        // rather than the mentions among them.
        if (mentionKeys.length === 0) {
            dispatch(clearSearch());
        } else {
            const query = buildMentionSearchQuery(mentionKeys, filters, getCurrentTimezone(state));
            dispatch(performSearch(query, teamId ?? '', true));
        }

        dispatch(batchActions([
            {
                type: ActionTypes.UPDATE_RHS_SEARCH_TERMS,
                terms,
            },
            {
                type: ActionTypes.UPDATE_RHS_STATE,
                state: RHSStates.MENTION,
            },
            {
                type: ActionTypes.UPDATE_RHS_SEARCH_TEAM,
                teamId,
            },
            {
                type: ActionTypes.UPDATE_RHS_MENTION_FILTERS,
                filters,
            },
        ]));

        return {data: true};
    };
}

// showMentions opens recent mentions across every team, with no filters applied.
export function showMentions(): ActionFunc<boolean> {
    return (dispatch) => dispatch(runMentionSearch(defaultMentionFilters, null));
}

// updateMentionFilters re-runs the recent mentions search with a new set of filters. The channel
// selection is cleared by the popover when the team changes, since those channels belong to the team
// being left, so the filters arrive here ready to search on. It is also how a popped out window
// applies the filters it was opened with.
export function updateMentionFilters(filters: MentionFilters, teamId: string | null): ActionFunc<boolean> {
    return (dispatch) => dispatch(runMentionSearch(filters, teamId));
}

export function showChannelInfo(channelId: string) {
    return {
        type: ActionTypes.UPDATE_RHS_STATE,
        channelId,
        state: RHSStates.CHANNEL_INFO,
    };
}

export function showEntity(entity: EntitySelection): ActionFunc<boolean> {
    return (dispatch, getState) => {
        const state = getState();
        const selectedPostId = getSelectedPostId(state);
        const rhsState = getRhsState(state);
        const alreadyEntity = rhsState === RHSStates.ENTITY;

        // Threads are selectedPostId with a null rhsState. Remember the thread so Back can
        // restore it; when already on an entity card, keep any thread we came from.
        const previousSelectedPostId = selectedPostId || (alreadyEntity ? getPreviousSelectedPostId(state) : '');
        const previousPluggableId = (rhsState === RHSStates.PLUGIN && getPluggableId(state)) ||
            (alreadyEntity ? getPreviousPluggableId(state) : '');

        const action: AnyAction = {
            type: ActionTypes.UPDATE_RHS_STATE,
            state: RHSStates.ENTITY,
            entity,
            previousSelectedPostId,
            previousPluggableId,
        };

        if (selectedPostId) {
            // Keep the stack under the thread (e.g. search → thread → entity).
            action.preservePreviousRhsStates = true;
        } else if (alreadyEntity) {
            action.preservePreviousRhsStates = true;
        } else if (rhsState) {
            action.previousRhsState = rhsState;
        }

        dispatch(action);

        return {data: true};
    };
}

export function closeRightHandSide(): ActionFunc {
    return (dispatch) => {
        const actionsBatch: AnyAction[] = [
            {
                type: ActionTypes.UPDATE_RHS_STATE,
                state: null,
            },
            {
                type: ActionTypes.SELECT_POST,
                postId: '',
                channelId: '',
                timestamp: 0,
            },
        ];

        dispatch(batchActions(actionsBatch));
        return {data: true};
    };
}

// closeEntity leaves the entity RHS and restores whatever it covered (thread or a
// previous RHS panel). With nothing underneath it closes the RHS. Used by both X and
// root-level Back so a habitual close does not destroy the working thread.
export function closeEntity(): ActionFuncAsync<boolean> {
    return async (dispatch, getState) => {
        const state = getState();
        const closingEntity = getSelectedEntity(state);
        const returnPostId = getPreviousSelectedPostId(state);
        const previousRhsState = getPreviousRhsState(state);
        const previousPluggableId = getPreviousPluggableId(state);

        if (returnPostId) {
            const post = getPost(state, returnPostId);
            if (post && post.state !== 'DELETED' && !post.delete_at) {
                // Preserve the stack under the thread (e.g. search → thread → entity)
                // instead of appending previousRhsState again via selectPost.
                dispatch(selectPostPreservingRhsStack(post));
                return {data: true};
            }
            const fetched = (await dispatch(fetchPost(returnPostId))).data as Post | undefined;
            const stillClosingSameEntity = getRhsState(getState()) === RHSStates.ENTITY &&
                getSelectedEntity(getState()) === closingEntity;
            if (!stillClosingSameEntity) {
                return {data: true};
            }
            const restored = fetched && fetched.state !== 'DELETED' && fetched.delete_at === 0 ? fetched : undefined;
            if (restored) {
                const channel = getChannelSelector(getState(), restored.channel_id);
                if (!channel) {
                    await dispatch(getChannel(restored.channel_id));
                }
                if (getRhsState(getState()) !== RHSStates.ENTITY || getSelectedEntity(getState()) !== closingEntity) {
                    return {data: true};
                }
                dispatch(selectPostPreservingRhsStack(restored));
                return {data: true};
            }
            dispatch(closeRightHandSide());
            return {data: true};
        }
        if (previousRhsState === RHSStates.PLUGIN && previousPluggableId) {
            dispatch(showRHSPlugin(previousPluggableId));
            return {data: true};
        }
        if (previousRhsState) {
            dispatch(goBack());
            return {data: true};
        }
        dispatch(closeRightHandSide());
        return {data: true};
    };
}

export const toggleMenu = (): ThunkActionFunc<unknown> => (dispatch) => dispatch({
    type: ActionTypes.TOGGLE_RHS_MENU,
});

export const openMenu = (): ThunkActionFunc<unknown> => (dispatch) => dispatch({
    type: ActionTypes.OPEN_RHS_MENU,
});

export const closeMenu = (): ThunkActionFunc<unknown> => (dispatch) => dispatch({
    type: ActionTypes.CLOSE_RHS_MENU,
});

export function setRhsExpanded(expanded: boolean) {
    return {
        type: ActionTypes.SET_RHS_EXPANDED,
        expanded,
    };
}

export function toggleRhsExpanded() {
    return {
        type: ActionTypes.TOGGLE_RHS_EXPANDED,
    };
}

export function selectPost(post: Post, previousRhsState?: RhsState) {
    performance.mark(Mark.PostSelected);

    return {
        type: ActionTypes.SELECT_POST,
        postId: post.root_id || post.id,
        channelId: post.channel_id,
        previousRhsState,
        timestamp: Date.now(),
    };
}

// selectPostPreservingRhsStack restores a thread without pushing onto previousRhsStates.
function selectPostPreservingRhsStack(post: Post) {
    performance.mark(Mark.PostSelected);

    return {
        type: ActionTypes.SELECT_POST,
        postId: post.root_id || post.id,
        channelId: post.channel_id,
        preservePreviousRhsStates: true,
        timestamp: Date.now(),
    };
}

export function selectPostById(postId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const post: Post | undefined = getPost(state, postId) ?? (await dispatch(fetchPost(postId))).data;
        if (post && post.state !== 'DELETED' && post.delete_at === 0) {
            const channel = getChannelSelector(state, post.channel_id);
            if (!channel) {
                await dispatch(getChannel(post.channel_id));
            }
            dispatch(selectPost(post));
            return {data: true};
        }
        return {data: false};
    };
}

export function highlightReply(post: Post) {
    return {
        type: ActionTypes.HIGHLIGHT_REPLY,
        postId: post.id,
    };
}

export const clearHighlightReply = {
    type: ActionTypes.CLEAR_HIGHLIGHT_REPLY,
};

export const debouncedClearHighlightReply = debounce((dispatch) => {
    return dispatch(clearHighlightReply);
}, Constants.PERMALINK_FADEOUT);

export function selectPostAndHighlight(post: Post): ActionFunc {
    return (dispatch) => {
        dispatch(batchActions([
            selectPost(post),
            highlightReply(post),
        ]));

        debouncedClearHighlightReply(dispatch);

        return {data: true};
    };
}

export function selectPostCard(post: Post) {
    return {type: ActionTypes.SELECT_POST_CARD, postId: post.id, channelId: post.channel_id};
}

export function openRHSSearch(): ActionFunc {
    return (dispatch) => {
        dispatch(clearSearch());
        dispatch(updateSearchTerms(''));
        dispatch(updateSearchTeam(null));
        dispatch(updateSearchResultsTerms(''));

        dispatch(updateRhsState(RHSStates.SEARCH));

        return {data: true};
    };
}

export function openAtPrevious(previous: any): ThunkActionFunc<unknown> {
    return (dispatch, getState) => {
        if (!previous) {
            return dispatch(openRHSSearch());
        }

        if (previous.isChannelInfo) {
            const currentChannelId = getCurrentChannelId(getState());
            return dispatch(showChannelInfo(currentChannelId));
        }
        if (previous.isChannelMembers) {
            const currentChannelId = getCurrentChannelId(getState());
            return dispatch(showChannelMembers(currentChannelId));
        }
        if (previous.isRecentMentions) {
            return dispatch(showMentions());
        }
        if (previous.isPinnedPosts) {
            return dispatch(showPinnedPosts());
        }
        if (previous.isSavedPosts) {
            return dispatch(showFlaggedPosts());
        }
        if (previous.selectedPostId) {
            const post = getPost(getState(), previous.selectedPostId);
            return post ? dispatch(selectPostWithPreviousState(post, previous.previousRhsState)) : dispatch(openRHSSearch());
        }
        if (previous.selectedPostCardId) {
            const post = getPost(getState(), previous.selectedPostCardId);
            return post ? dispatch(selectPostCardFromRightHandSideSearchWithPreviousState(post, previous.previousRhsState)) : dispatch(openRHSSearch());
        }
        if (previous.isEntityView && previous.selectedEntity) {
            return dispatch(showEntity(previous.selectedEntity));
        }
        if (previous.searchVisible) {
            return dispatch(showSearchResults());
        }

        return dispatch(openRHSSearch());
    };
}

export const suppressRHS = {
    type: ActionTypes.SUPPRESS_RHS,
};

export const unsuppressRHS = {
    type: ActionTypes.UNSUPPRESS_RHS,
};

export function focusedRHS() {
    return {
        type: ActionTypes.RHS_FOCUSED,
    };
}

export function setEditChannelMembers(active: boolean) {
    return {
        type: ActionTypes.SET_EDIT_CHANNEL_MEMBERS,
        active,
    };
}

export function openChannelAttributeEditor(channelId: string, fieldId: string): ActionFunc {
    return (dispatch) => {
        dispatch(showChannelInfo(channelId));
        dispatch({
            type: ActionTypes.SET_PENDING_CHANNEL_ATTRIBUTE_EDIT,
            channelId,
            fieldId,
        });
        return {data: true};
    };
}

export function clearPendingChannelAttributeEdit() {
    return {
        type: ActionTypes.CLEAR_PENDING_CHANNEL_ATTRIBUTE_EDIT,
    };
}

export function measureRhsOpened() {
    return () => {
        measureAndReport({
            name: Measure.RhsLoad,
            startMark: Mark.PostSelected,
            canFail: true,
        });

        performance.clearMarks(Mark.PostSelected);
    };
}
