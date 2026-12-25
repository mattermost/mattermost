// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {SearchParameter} from '@mattermost/types/search';

import * as Actions from 'mattermost-redux/actions/search';
import {Client4} from 'mattermost-redux/client';
import {RequestStatus} from 'mattermost-redux/constants';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.Search', () => {
    let store = configureStore();
    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('Perform Search', async () => {
        const {dispatch, getState} = store;

        let post1 = {
            ...TestHelper.fakePost(TestHelper.basicChannel!.id),
            message: 'try searching for this using the first and last word',
        };

        let post2 = {
            ...TestHelper.fakePost(TestHelper.basicChannel!.id),
            message: 'return this message in second attempt',
        };

        nock(Client4.getBaseRoute()).
            post('/posts').
            reply(201, {...post1, id: TestHelper.generateId()});
        post1 = await Client4.createPost(post1);

        nock(Client4.getBaseRoute()).
            post('/posts').
            reply(201, {...post2, id: TestHelper.generateId()});
        post2 = await Client4.createPost(post2);

        // Test for a couple of words
        const search1 = 'try word';

        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/posts/search`).
            reply(200, {order: [post1.id], posts: {[post1.id]: post1}});
        nock(Client4.getChannelsRoute()).
            get(`/${TestHelper.basicChannel!.id}/members/me`).
            reply(201, {user_id: TestHelper.basicUser!.id, channel_id: TestHelper.basicChannel!.id});

        await dispatch(Actions.searchPosts(TestHelper.basicTeam!.id, search1, false, false));

        let state = getState();
        let {results} = state.entities.search;
        const {posts} = state.entities.posts;
        let current = state.entities.search.current[TestHelper.basicTeam!.id];
        expect(results.length).toEqual(1);
        expect(posts[results[0]]).toBeTruthy();
        expect(!current.isEnd).toBeTruthy();

        // Search the next page and check the end of the search
        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/posts/search`).
            reply(200, {order: [], posts: {}});

        await dispatch(Actions.searchPostsWithParams(TestHelper.basicTeam!.id, {terms: search1, page: 1} as SearchParameter));
        state = getState();
        current = state.entities.search.current[TestHelper.basicTeam!.id];
        results = state.entities.search.results;
        expect(results.length).toEqual(1);
        expect(current.isEnd).toBeTruthy();
    });

    it('Perform Files Search', async () => {
        const {dispatch, getState} = store;

        const files = TestHelper.fakeFiles(2);
        (files[0] as any).channel_id = TestHelper.basicChannel!.id;
        (files[1] as any).channel_id = TestHelper.basicChannel!.id;

        // Test for a couple of words
        const search1 = 'try word';

        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/files/search`).
            reply(200, {order: [files[0].id], file_infos: {[files[0].id]: files[0]}});
        nock(Client4.getChannelsRoute()).
            get(`/${TestHelper.basicChannel!.id}/members/me`).
            reply(201, {user_id: TestHelper.basicUser!.id, channel_id: TestHelper.basicChannel!.id});

        await dispatch(Actions.searchFilesWithParams(TestHelper.basicTeam!.id, {terms: search1, is_or_search: false, include_deleted_channels: false, page: 0, per_page: Actions.WEBAPP_SEARCH_PER_PAGE}));

        let state = getState();
        let {fileResults} = state.entities.search;
        const {filesFromSearch} = state.entities.files;
        let current = state.entities.search.current[TestHelper.basicTeam!.id];
        expect(fileResults.length).toEqual(1);
        expect(filesFromSearch[fileResults[0]]).toBeTruthy();
        expect(!current.isFilesEnd).toBeTruthy();

        // Search the next page and check the end of the search
        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/files/search`).
            reply(200, {order: [], file_infos: {}});

        await dispatch(Actions.searchFilesWithParams(TestHelper.basicTeam!.id, {terms: search1, page: 1} as SearchParameter));
        state = getState();
        current = state.entities.search.current[TestHelper.basicTeam!.id];
        fileResults = state.entities.search.fileResults;
        expect(fileResults.length).toEqual(1);
        expect(current.isFilesEnd).toBeTruthy();
    });

    it('should use has_next and truncated from the server', async () => {
        const {dispatch, getState} = store;

        const post = {...TestHelper.fakePostWithId(TestHelper.basicChannel!.id)};
        const params = {terms: 'word', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};

        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/posts/search`).
            reply(200, {order: [post.id], posts: {[post.id]: post}, has_next: false, truncated: true});
        nock(Client4.getChannelsRoute()).
            get(`/${TestHelper.basicChannel!.id}/members/me`).
            times(2).
            reply(201, {user_id: TestHelper.basicUser!.id, channel_id: TestHelper.basicChannel!.id});

        await dispatch(Actions.searchPostsWithParams(TestHelper.basicTeam!.id, params));

        let current = getState().entities.search.current[TestHelper.basicTeam!.id];
        expect(current.isEnd).toBe(true);
        expect(current.hasNextReported).toBe(true);
        expect(current.pagingCapped).toBe(true);

        // A full page doesn't end the search while the server says another page exists.
        nock(Client4.getTeamsRoute()).
            post(`/${TestHelper.basicTeam!.id}/posts/search`).
            reply(200, {order: [post.id], posts: {[post.id]: post}, has_next: true});

        await dispatch(Actions.searchPostsWithParams(TestHelper.basicTeam!.id, params));

        current = getState().entities.search.current[TestHelper.basicTeam!.id];
        expect(current.isEnd).toBe(false);
        expect(current.pagingCapped).toBe(false);
    });

    it('should page file search results with the file search parameters', async () => {
        const {dispatch, getState} = store;

        const files = TestHelper.fakeFiles(2);
        (files[0] as any).channel_id = TestHelper.basicChannel!.id;
        (files[1] as any).channel_id = TestHelper.basicChannel!.id;

        const teamId = TestHelper.basicTeam!.id;
        const postParams = {terms: 'channel:abc', is_or_search: false, include_deleted_channels: true, page: 0, per_page: 1};
        const filesParams = {...postParams, terms: 'channel:abc ext:pdf'};

        nock(Client4.getTeamsRoute()).
            post(`/${teamId}/files/search`).
            reply(200, {order: [files[0].id], file_infos: {[files[0].id]: files[0]}, has_next: true, truncated: true});
        nock(Client4.getChannelsRoute()).
            get(`/${TestHelper.basicChannel!.id}/members/me`).
            times(3).
            reply(201, {user_id: TestHelper.basicUser!.id, channel_id: TestHelper.basicChannel!.id});

        await dispatch(Actions.searchFilesWithParams(teamId, filesParams));

        nock(Client4.getTeamsRoute()).
            post(`/${teamId}/posts/search`).
            reply(200, {order: [], posts: {}, has_next: false});

        await dispatch(Actions.searchPostsWithParams(teamId, postParams));

        let current = getState().entities.search.current[teamId];
        expect(current.isFilesEnd).toBe(false);
        expect(current.filesPagingCapped).toBe(true);
        expect(current.params).toEqual(postParams);

        let requestBody: any;
        nock(Client4.getTeamsRoute()).
            post(`/${teamId}/files/search`, (body) => {
                requestBody = body;
                return true;
            }).
            reply(200, {order: [files[1].id], file_infos: {[files[1].id]: files[1]}, has_next: false});

        await dispatch(Actions.getMoreFilesForSearch(teamId));

        expect(requestBody).toMatchObject({terms: 'channel:abc ext:pdf', page: 1});
        current = getState().entities.search.current[teamId];
        expect(current.isFilesEnd).toBe(true);
        expect(current.filesPagingCapped).toBe(false);
        expect(getState().entities.search.fileResults).toEqual([files[0].id, files[1].id]);
    });

    it('should not ask for more files while a file search is in progress', async () => {
        const teamId = TestHelper.basicTeam!.id;
        const filesParams = {terms: 'word', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};
        store = configureStore({
            entities: {
                search: {
                    current: {[teamId]: {filesParams, isFilesEnd: false}},
                },
            },
            requests: {
                search: {
                    files: {status: RequestStatus.STARTED, error: null},
                },
            },
        });
        const searchFiles = jest.spyOn(Client4, 'searchFilesWithParams');

        await store.dispatch(Actions.getMoreFilesForSearch(teamId));

        expect(searchFiles).not.toHaveBeenCalled();
        searchFiles.mockRestore();
    });

    it('should not ask for more posts while a message search is in progress', async () => {
        const teamId = TestHelper.basicTeam!.id;
        const params = {terms: 'word', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};
        store = configureStore({
            entities: {
                search: {
                    isSearchGettingMore: true,
                    current: {[teamId]: {params, isEnd: false}},
                },
            },
        });
        const searchPosts = jest.spyOn(Client4, 'searchPostsWithParams');

        await store.dispatch(Actions.getMorePostsForSearch(teamId));

        expect(searchPosts).not.toHaveBeenCalled();
        searchPosts.mockRestore();
    });

    it('should retry a page whose load-more request failed', async () => {
        const teamId = TestHelper.basicTeam!.id;
        const params = {terms: 'word', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};
        store = configureStore({
            entities: {
                search: {
                    current: {[teamId]: {params, isEnd: false}},
                },
            },
        });
        const searchPosts = jest.spyOn(Client4, 'searchPostsWithParams').
            mockRejectedValueOnce(new Error('failed')).
            mockResolvedValueOnce({order: [], posts: {}, matches: {}, has_next: false} as any);

        await store.dispatch(Actions.getMorePostsForSearch(teamId));
        expect(store.getState().entities.search.isSearchGettingMore).toBe(false);

        await store.dispatch(Actions.getMorePostsForSearch(teamId));
        expect(searchPosts).toHaveBeenCalledTimes(2);
        expect(searchPosts.mock.calls[1][1]).toMatchObject({page: 1});
        searchPosts.mockRestore();
    });

    it('should keep a newer request loading when an older one fails', async () => {
        const teamId = TestHelper.basicTeam!.id;
        const params = {terms: 'word', is_or_search: false, include_deleted_channels: false, page: 1, per_page: 1};
        let failOlder: (error: Error) => void = () => {};
        const searchPosts = jest.spyOn(Client4, 'searchPostsWithParams').
            mockImplementationOnce(() => new Promise((resolve, reject) => {
                failOlder = reject;
            })).
            mockImplementationOnce(() => new Promise(() => {}));

        const older = store.dispatch(Actions.searchPostsWithParams(teamId, params));
        store.dispatch(Actions.searchPostsWithParams(teamId, {...params, page: 2}));
        failOlder(new Error('failed'));
        await older;

        expect(store.getState().entities.search.isSearchGettingMore).toBe(true);
        searchPosts.mockRestore();
    });

    it('should keep the previous file search when a new one fails', async () => {
        const {dispatch, getState} = store;
        const teamId = TestHelper.basicTeam!.id;

        const files = TestHelper.fakeFiles(1);
        (files[0] as any).channel_id = TestHelper.basicChannel!.id;
        const filesParams = {terms: 'first', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};

        nock(Client4.getTeamsRoute()).
            post(`/${teamId}/files/search`).
            reply(200, {order: [files[0].id], file_infos: {[files[0].id]: files[0]}, has_next: true});
        nock(Client4.getChannelsRoute()).
            get(`/${TestHelper.basicChannel!.id}/members/me`).
            reply(201, {user_id: TestHelper.basicUser!.id, channel_id: TestHelper.basicChannel!.id});
        await dispatch(Actions.searchFilesWithParams(teamId, filesParams));

        nock(Client4.getTeamsRoute()).
            post(`/${teamId}/files/search`).
            reply(500, {message: 'failed'});
        await dispatch(Actions.searchFilesWithParams(teamId, {...filesParams, terms: 'second'}));

        expect(getState().requests.search.files.status).toBe(RequestStatus.FAILURE);
        expect(getState().entities.search.current[teamId].filesParams).toEqual(filesParams);

        // The first search's files must not show under the second search's terms, nor page on.
        expect(getState().entities.search.fileResults).toEqual([]);
        expect(getState().entities.search.current[teamId].isFilesEnd).toBe(true);
    });

    it('should clear the previous results when a new message search fails, and keep them when a later page fails', async () => {
        const teamId = TestHelper.basicTeam!.id;
        const params = {terms: 'first', is_or_search: false, include_deleted_channels: false, page: 0, per_page: 1};
        store = configureStore({
            entities: {
                search: {
                    results: ['post1'],
                    matches: {post1: ['first']},
                    current: {[teamId]: {params, isEnd: false, hasNextReported: true}},
                },
            },
        });
        const searchPosts = jest.spyOn(Client4, 'searchPostsWithParams').mockRejectedValue(new Error('failed'));

        await store.dispatch(Actions.getMorePostsForSearch(teamId));
        let search = store.getState().entities.search;
        expect(search.results).toEqual(['post1']);
        expect(search.matches).toEqual({post1: ['first']});
        expect(search.current[teamId].isEnd).toBe(false);

        await store.dispatch(Actions.searchPostsWithParams(teamId, {...params, terms: 'second'}));
        search = store.getState().entities.search;
        expect(search.results).toEqual([]);
        expect(search.matches).toEqual({});
        expect(search.current[teamId].isEnd).toBe(true);
        expect(search.isSearchingTerm).toBe(false);
        searchPosts.mockRestore();
    });
});
