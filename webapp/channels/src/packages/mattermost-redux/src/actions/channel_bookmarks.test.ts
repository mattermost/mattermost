// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {ChannelBookmark} from '@mattermost/types/channel_bookmarks';

import {ChannelBookmarkTypes} from 'mattermost-redux/action_types';
import {fetchChannelBookmarks} from 'mattermost-redux/actions/channel_bookmarks';
import {Client4} from 'mattermost-redux/client';
import {getChannelBookmarks} from 'mattermost-redux/selectors/entities/channel_bookmarks';
import {getFile} from 'mattermost-redux/selectors/entities/files';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';

describe('Actions.ChannelBookmarks', () => {
    const kept: ChannelBookmark = {
        id: 'kept',
        channel_id: 'channel1',
        owner_id: 'user1',
        create_at: 1,
        update_at: 1,
        delete_at: 0,
        display_name: 'Kept',
        sort_order: 0,
        type: 'link',
        link_url: 'https://example.com',
    };
    const deleted: ChannelBookmark = {...kept, id: 'deleted', display_name: 'Deleted', sort_order: 1};
    const removed: ChannelBookmark = {...deleted, update_at: 3, delete_at: 3};

    function createStore(syncedAt: Record<string, number> = {}) {
        return configureStore({
            entities: {
                channelBookmarks: {
                    byChannelId: {
                        channel1: {[kept.id]: kept, [deleted.id]: deleted},
                    },
                    syncedAt,
                },
            },
        });
    }

    function getSyncedAt(store: ReturnType<typeof createStore>) {
        return store.getState().entities.channelBookmarks.syncedAt.channel1;
    }

    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    afterEach(() => {
        nock.cleanAll();
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    describe('fetchChannelBookmarks', () => {
        test.each([
            {name: 'some bookmarks remain', response: [kept], syncedAt: 1},
            {name: 'no bookmarks remain', response: [], syncedAt: 0},
        ])('replaces the cache with the full list on the first fetch when $name', async ({response, syncedAt}) => {
            const store = createStore();
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(200, response);

            const result = await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(result).toEqual({data: response});
            expect(Object.values(getChannelBookmarks(store.getState(), 'channel1'))).toEqual(response);
            expect(getSyncedAt(store)).toBe(syncedAt);
        });

        test('removes missing bookmarks but keeps one received while the first fetch is in flight', async () => {
            const store = createStore();
            const created = {...kept, id: 'created', create_at: 4, update_at: 4};
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(() => {
                    store.dispatch({type: ChannelBookmarkTypes.RECEIVED_BOOKMARK, data: created});
                    return [200, [kept]];
                });

            await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(getChannelBookmarks(store.getState(), 'channel1')).toEqual({[kept.id]: kept, [created.id]: created});
        });

        test('requests changes since the last fetch and removes deleted bookmarks', async () => {
            const store = createStore({channel1: 1});
            const renamed = {...kept, display_name: 'Renamed', update_at: 2};
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                query({bookmarks_since: 2}).
                reply(200, [renamed, removed]);

            await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(getChannelBookmarks(store.getState(), 'channel1')).toEqual({[kept.id]: renamed});
            expect(getSyncedAt(store)).toBe(3);
        });

        test('still receives a missed deletion after a later websocket update', async () => {
            const store = createStore({channel1: 1});
            const created = {...kept, id: 'created', create_at: 4, update_at: 4};
            store.dispatch({type: ChannelBookmarkTypes.RECEIVED_BOOKMARK, data: created});
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                query({bookmarks_since: 2}).
                reply(200, [removed, created]);

            await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(getChannelBookmarks(store.getState(), 'channel1')).toEqual({[kept.id]: kept, [created.id]: created});
            expect(getSyncedAt(store)).toBe(4);
        });

        test('stores the file info of fetched file bookmarks', async () => {
            const store = createStore();
            const file = TestHelper.getFileInfoMock({id: 'file1'});
            const fileBookmark: ChannelBookmark = {...kept, id: 'file_bookmark', type: 'file', file_id: file.id, file};
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(200, [fileBookmark]);

            await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(getFile(store.getState(), file.id)).toEqual(file);
        });

        test('keeps the cache and sync point when the request fails', async () => {
            const store = createStore({channel1: 1});
            const cached = getChannelBookmarks(store.getState(), 'channel1');
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                query({bookmarks_since: 2}).
                reply(500, {message: 'Unable to fetch bookmarks'});

            const result = await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(result.error).toBeDefined();
            expect(getChannelBookmarks(store.getState(), 'channel1')).toBe(cached);
            expect(getSyncedAt(store)).toBe(1);
        });
    });
});
