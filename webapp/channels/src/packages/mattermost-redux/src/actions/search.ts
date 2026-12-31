// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {batchActions} from 'redux-batched-actions';

import type {FileSearchResults, FileSearchResultItem} from '@mattermost/types/files';
import type {PostList, PostSearchResults} from '@mattermost/types/posts';
import type {SearchParameter} from '@mattermost/types/search';

import {SearchTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {RequestStatus} from 'mattermost-redux/constants';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import type {ActionResult, ActionFuncAsync, ThunkActionFunc} from 'mattermost-redux/types/actions';

import {getChannel, getChannelAndMyMember, getChannelMembers} from './channels';
import {logError} from './errors';
import {receivedFiles} from './files';
import {forceLogoutIfNecessary} from './helpers';
import {getMentionsAndStatusesForPosts, receivedPosts} from './posts';

export const WEBAPP_SEARCH_PER_PAGE = 20;

// Servers that report has_next say whether another page exists. Older servers don't, so an empty page is
// taken as the end.
function isEndOfResults(hasNext: boolean | undefined, pageLength: number) {
    if (typeof hasNext === 'boolean') {
        return !hasNext;
    }
    return pageLength === 0;
}

export function getMissingChannelsFromPosts(posts: PostList['posts']): ThunkActionFunc<unknown> {
    return async (dispatch, getState) => {
        const {
            channels,
            membersInChannel,
            myMembers,
        } = getState().entities.channels;
        const promises: Array<Promise<ActionResult>> = [];
        Object.values(posts).forEach((post) => {
            const id = post.channel_id;

            if (!channels[id]) {
                // Fetch channel data independently so a 403 on the membership request (e.g. for public channels
                // the user hasn't joined) doesn't prevent the channel from being loaded.
                promises.push(dispatch(getChannel(id)));
            }

            if (!myMembers[id]) {
                // Best-effort: will 403 for non-member public channels, which is fine.
                promises.push(dispatch(getChannelAndMyMember(id)));
            }

            if (!membersInChannel[id]) {
                promises.push(dispatch(getChannelMembers(id)));
            }
        });
        return Promise.all(promises);
    };
}

export function getMissingChannelsFromFiles(files: Map<string, FileSearchResultItem>): ThunkActionFunc<Promise<ActionResult[]>> {
    return async (dispatch, getState) => {
        const {
            channels,
            membersInChannel,
            myMembers,
        } = getState().entities.channels;
        const promises: Array<Promise<ActionResult>> = [];
        Object.values(files).forEach((file) => {
            const id = file.channel_id;

            if (!channels[id]) {
                // Fetch channel data independently so a 403 on the membership request (e.g. for public channels
                // the user hasn't joined) doesn't prevent the channel from being loaded.
                promises.push(dispatch(getChannel(id)));
            }

            if (!myMembers[id]) {
                // Best-effort: will 403 for non-member public channels, which is fine.
                promises.push(dispatch(getChannelAndMyMember(id)));
            }

            if (!membersInChannel[id]) {
                promises.push(dispatch(getChannelMembers(id)));
            }
        });
        return Promise.all(promises);
    };
}

// Counts message search requests, so a failure only clears the loading flags if no newer request started.
let latestPostSearchRequest = 0;

export function searchPostsWithParams(teamId: string, params: SearchParameter): ActionFuncAsync<PostSearchResults> {
    return async (dispatch, getState) => {
        const isGettingMore = params.page > 0;
        const request = ++latestPostSearchRequest;
        dispatch({
            type: SearchTypes.SEARCH_POSTS_REQUEST,
            isGettingMore,
        });

        // Reset truncation info for new searches (not pagination)
        if (!isGettingMore) {
            dispatch({
                type: SearchTypes.RECEIVED_SEARCH_TRUNCATION_INFO,
                data: {
                    firstInaccessiblePostTime: 0,
                    searchType: 'posts',
                },
            });
        }

        let posts;

        try {
            posts = await Client4.searchPostsWithParams(teamId, params);

            const profilesAndStatuses = getMentionsAndStatusesForPosts(posts.posts, dispatch, getState);
            const missingChannels = dispatch(getMissingChannelsFromPosts(posts.posts));
            const arr = [profilesAndStatuses, missingChannels];
            await Promise.all(arr);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            if (request === latestPostSearchRequest) {
                // Clears the loading flags, so the next scroll can retry a later page. A failed first page
                // also clears the previous search's results, which would otherwise show under the new terms.
                dispatch({type: SearchTypes.SEARCH_POSTS_FAILURE, error, isGettingMore, teamId});
            }
            dispatch(logError(error));
            return {error};
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_POSTS,
                data: posts,
                isGettingMore,
            },
            receivedPosts(posts),
            {
                type: SearchTypes.RECEIVED_SEARCH_TERM,
                data: {
                    teamId,
                    params,
                    isEnd: isEndOfResults(posts.has_next, posts.order.length),
                    hasNextReported: typeof posts.has_next === 'boolean',
                    pagingCapped: Boolean(posts.truncated),
                },
            },
            {
                type: SearchTypes.SEARCH_POSTS_SUCCESS,
            },
        ], 'SEARCH_POST_BATCH'));

        // Dispatch truncation info separately to avoid typing conflicts
        const firstInaccessiblePostTime = posts.first_inaccessible_post_time || 0;
        if (firstInaccessiblePostTime > 0) {
            dispatch({
                type: SearchTypes.RECEIVED_SEARCH_TRUNCATION_INFO,
                data: {
                    firstInaccessiblePostTime,
                    searchType: 'posts',
                },
            });
        }

        return {data: posts};
    };
}

export function searchPosts(teamId: string, terms: string, isOrSearch: boolean, includeDeletedChannels: boolean) {
    return searchPostsWithParams(teamId, {terms, is_or_search: isOrSearch, include_deleted_channels: includeDeletedChannels, page: 0, per_page: WEBAPP_SEARCH_PER_PAGE});
}

export function getMorePostsForSearch(teamId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        const {current, isSearchingTerm, isSearchGettingMore} = getState().entities.search;
        const {params, isEnd} = current[teamId || 'ALL_TEAMS'] || {};

        // Wait for a message search in progress, for the same reasons as getMoreFilesForSearch.
        if (!isEnd && params && !isSearchingTerm && !isSearchGettingMore) {
            const newParams = Object.assign({}, params);
            newParams.page += 1;
            return dispatch(searchPostsWithParams(teamId, newParams));
        }
        return {data: true};
    };
}

export function clearSearch(): ActionFuncAsync {
    return async (dispatch) => {
        dispatch({type: SearchTypes.REMOVE_SEARCH_POSTS});
        dispatch({type: SearchTypes.REMOVE_SEARCH_FILES});

        return {data: true};
    };
}

// Counts file search requests, for the same reason as latestPostSearchRequest.
let latestFileSearchRequest = 0;

export function searchFilesWithParams(teamId: string, params: SearchParameter): ActionFuncAsync {
    return async (dispatch, getState) => {
        const isGettingMore = params.page > 0;
        const request = ++latestFileSearchRequest;
        dispatch({
            type: SearchTypes.SEARCH_FILES_REQUEST,
            isGettingMore,
        });

        // Reset truncation info for new searches (not pagination)
        if (!isGettingMore) {
            dispatch({
                type: SearchTypes.RECEIVED_SEARCH_TRUNCATION_INFO,
                data: {
                    firstInaccessiblePostTime: 0,
                    searchType: 'files',
                },
            });
        }

        let files: FileSearchResults;
        try {
            files = await Client4.searchFilesWithParams(teamId, params);

            await dispatch(getMissingChannelsFromFiles(files.file_infos));
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            if (request === latestFileSearchRequest) {
                // As for messages: a failed first page clears the previous search's files.
                dispatch({type: SearchTypes.SEARCH_FILES_FAILURE, error, isGettingMore, teamId});
            }
            dispatch(logError(error));
            return {error};
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_FILES,
                data: files,
                isGettingMore,
            },
            receivedFiles(files.file_infos),
            {
                type: SearchTypes.RECEIVED_SEARCH_TERM,
                data: {
                    teamId,
                    filesParams: params,
                    isFilesEnd: isEndOfResults(files.has_next, files.order.length),
                    hasNextReported: typeof files.has_next === 'boolean',
                    filesPagingCapped: Boolean(files.truncated),
                },
            },
            {
                type: SearchTypes.SEARCH_FILES_SUCCESS,
            },
        ], 'SEARCH_FILE_BATCH'));

        return {data: files};
    };
}

export function getMoreFilesForSearch(teamId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        const state = getState();
        const {filesParams, isFilesEnd} = state.entities.search.current[teamId || 'ALL_TEAMS'] || {};

        // Wait for a file search in progress, so that a page is never asked for twice or
        // asked for from the previous search before the first page of a new one arrives.
        const isSearchingFiles = state.requests.search.files.status === RequestStatus.STARTED;
        if (!isFilesEnd && filesParams && !isSearchingFiles) {
            const newParams = Object.assign({}, filesParams);
            newParams.page += 1;
            return dispatch(searchFilesWithParams(teamId, newParams));
        }
        return {data: true};
    };
}

export function getFlaggedPosts(): ActionFuncAsync<PostList> {
    return async (dispatch, getState) => {
        const state = getState();
        const userId = getCurrentUserId(state);

        dispatch({type: SearchTypes.SEARCH_FLAGGED_POSTS_REQUEST});

        let posts;
        try {
            posts = await Client4.getFlaggedPosts(userId);

            await Promise.all([getMentionsAndStatusesForPosts(posts.posts, dispatch, getState), dispatch(getMissingChannelsFromPosts(posts.posts))]);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch({type: SearchTypes.SEARCH_FLAGGED_POSTS_FAILURE, error});
            dispatch(logError(error));
            return {error};
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_FLAGGED_POSTS,
                data: posts,
            },
            receivedPosts(posts),
            {
                type: SearchTypes.SEARCH_FLAGGED_POSTS_SUCCESS,
            },
        ], 'SEARCH_FLAGGED_POSTS_BATCH'));

        return {data: posts};
    };
}

export function getPinnedPosts(channelId: string): ActionFuncAsync {
    return async (dispatch, getState) => {
        dispatch({type: SearchTypes.SEARCH_PINNED_POSTS_REQUEST});

        let result;
        try {
            result = await Client4.getPinnedPosts(channelId);

            const profilesAndStatuses = getMentionsAndStatusesForPosts(result.posts, dispatch, getState);
            const missingChannels = dispatch(getMissingChannelsFromPosts(result.posts));
            const arr = [profilesAndStatuses, missingChannels];
            await Promise.all(arr);
        } catch (error) {
            forceLogoutIfNecessary(error, dispatch, getState);
            dispatch({type: SearchTypes.SEARCH_PINNED_POSTS_FAILURE, error});
            return {error};
        }

        dispatch(batchActions([
            {
                type: SearchTypes.RECEIVED_SEARCH_PINNED_POSTS,
                data: {
                    pinned: result,
                    channelId,
                },
            },
            receivedPosts(result),
            {
                type: SearchTypes.SEARCH_PINNED_POSTS_SUCCESS,
            },
        ], 'SEARCH_PINNED_POSTS_BATCH'));

        return {data: result};
    };
}

export default {
    clearSearch,
    searchPosts,
};
