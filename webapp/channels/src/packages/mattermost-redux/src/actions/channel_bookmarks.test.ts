// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {ChannelBookmark} from '@mattermost/types/channel_bookmarks';

import {ChannelBookmarkTypes} from 'mattermost-redux/action_types';
import {fetchChannelBookmarks} from 'mattermost-redux/actions/channel_bookmarks';
import {Client4} from 'mattermost-redux/client';
import {getChannelBookmarks} from 'mattermost-redux/selectors/entities/channel_bookmarks';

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
    const otherChannel: ChannelBookmark = {...kept, id: 'other', channel_id: 'channel2'};

    function createStore() {
        return configureStore({
            entities: {
                channelBookmarks: {
                    byChannelId: {
                        channel1: {[kept.id]: kept, [deleted.id]: deleted},
                        channel2: {[otherChannel.id]: otherChannel},
                    },
                },
            },
        });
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
            {name: 'some bookmarks remain', response: [kept]},
            {name: 'no bookmarks remain', response: []},
        ])('removes cached bookmarks missing from the response when $name', async ({response}) => {
            const store = createStore();
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(200, response);

            const result = await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(result).toEqual({data: response});
            expect(Object.values(getChannelBookmarks(store.getState(), 'channel1'))).toEqual(response);
            expect(getChannelBookmarks(store.getState(), 'channel2')).toEqual({[otherChannel.id]: otherChannel});
        });

        test('keeps cached bookmarks when the request fails', async () => {
            const store = createStore();
            const cached = getChannelBookmarks(store.getState(), 'channel1');
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(500, {message: 'Unable to fetch bookmarks'});

            const result = await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(result.error).toBeDefined();
            expect(getChannelBookmarks(store.getState(), 'channel1')).toBe(cached);
        });

        test.each([
            {name: 'created', live: {...kept, id: 'created'}},
            {name: 'updated', live: {...deleted, display_name: 'Renamed', update_at: 2}},
        ])('keeps a bookmark $name while the request is in flight', async ({live}) => {
            const store = createStore();
            nock(Client4.getBaseRoute()).
                get('/channels/channel1/bookmarks').
                reply(() => {
                    store.dispatch({type: ChannelBookmarkTypes.RECEIVED_BOOKMARK, data: live});
                    return [200, [kept]];
                });

            await store.dispatch(fetchChannelBookmarks('channel1'));

            expect(getChannelBookmarks(store.getState(), 'channel1')).toEqual({[kept.id]: kept, [live.id]: live});
        });
    });
});
