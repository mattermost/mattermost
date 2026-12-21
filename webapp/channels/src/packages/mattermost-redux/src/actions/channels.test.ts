// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {CollapsedThreads} from '@mattermost/types/config';
import type {IncomingWebhook, OutgoingWebhook} from '@mattermost/types/integrations';
import type {TeamMembership} from '@mattermost/types/teams';

import {ChannelTypes, UserTypes} from 'mattermost-redux/action_types';
import * as Actions from 'mattermost-redux/actions/channels';
import {createIncomingHook, createOutgoingHook} from 'mattermost-redux/actions/integrations';
import {getProfilesByIds, loadMe} from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import TestHelper from '../../test/test_helper';
import configureStore from '../../test/test_store';
import {General, RequestStatus, Preferences, Permissions} from '../constants';
import {CategoryTypes} from '../constants/channel_categories';
import {MarkUnread} from '../constants/channels';

const OK_RESPONSE = {status: 'OK'};

describe('Actions.Channels', () => {
    let store = configureStore();
    beforeAll(() => {
        TestHelper.initBasic(Client4);
    });

    beforeEach(() => {
        store = configureStore({
            entities: {
                general: {
                    config: {
                        CollapsedThreads: CollapsedThreads.ALWAYS_ON,
                    },
                },
            },
        });
    });

    afterAll(() => {
        TestHelper.tearDown();
    });

    it('selectChannel', async () => {
        const channelId = TestHelper.generateId();

        await store.dispatch(Actions.selectChannel(channelId));
        await TestHelper.wait(100);
        const state = store.getState();

        expect(state.entities.channels.currentChannelId).toEqual(channelId);
    });

    it('createChannel', async () => {
        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        await store.dispatch(Actions.createChannel(TestHelper.fakeChannel(TestHelper.basicTeam!.id), TestHelper.basicUser!.id));

        const createRequest = store.getState().requests.channels.createChannel;

        if (createRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(createRequest.error));
        }

        const {channels, myMembers} = store.getState().entities.channels;
        const channelsCount = Object.keys(channels).length;
        const membersCount = Object.keys(myMembers).length;
        expect(channels).toBeTruthy();
        expect(myMembers).toBeTruthy();
        expect(channels[Object.keys(myMembers)[0]]).toBeTruthy();
        expect(myMembers[Object.keys(channels)[0]]).toBeTruthy();
        expect(myMembers[Object.keys(channels)[0]].user_id).toEqual(TestHelper.basicUser!.id);
        expect(channelsCount).toEqual(membersCount);
        expect(channelsCount).toEqual(1);
        expect(membersCount).toEqual(1);
    });

    it('createDirectChannel', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/ids').
            reply(200, [user]);

        await store.dispatch(getProfilesByIds([user.id]));

        nock(Client4.getBaseRoute()).
            post('/channels/direct').
            reply(201, {...TestHelper.fakeChannelWithId(''), type: 'D'});

        const created = (await store.dispatch(Actions.createDirectChannel(TestHelper.basicUser!.id, user.id))).data!;

        const createRequest = store.getState().requests.channels.createChannel;
        if (createRequest.status === RequestStatus.FAILURE) {
            throw new Error(createRequest.error);
        }

        const state = store.getState();
        const {channels, myMembers} = state.entities.channels;
        const {profiles, profilesInChannel} = state.entities.users;
        const preferences = state.entities.preferences.myPreferences;
        const channelsCount = Object.keys(channels).length;
        const membersCount = Object.keys(myMembers).length;

        // channels is empty
        expect(channels).toBeTruthy();

        // members is empty
        expect(myMembers).toBeTruthy();

        // profiles does not have userId
        expect(profiles[user.id]).toBeTruthy();

        // preferences is empty
        expect(Object.keys(preferences).length).toBeTruthy();

        // channels should have the member
        expect(channels[Object.keys(myMembers)[0]]).toBeTruthy();

        // members should belong to channel
        expect(myMembers[Object.keys(channels)[0]]).toBeTruthy();
        expect(myMembers[Object.keys(channels)[0]].user_id).toEqual(TestHelper.basicUser!.id);
        expect(channelsCount).toEqual(membersCount);
        expect(channels[Object.keys(channels)[0]].type).toEqual('D');
        expect(channelsCount).toEqual(1);
        expect(membersCount).toEqual(1);

        // profiles in channel is empty
        expect(profilesInChannel).toBeTruthy();

        // profiles in channel is empty for channel
        expect(profilesInChannel[created.id]).toBeTruthy();

        // 'incorrect number of profiles in channel'
        expect(profilesInChannel[created.id].size).toEqual(2);

        // creator is not in channel
        expect(profilesInChannel[created.id].has(TestHelper.basicUser!.id)).toBeTruthy();

        // user is not in channel
        expect(profilesInChannel[created.id].has(user.id)).toBeTruthy();
    });

    it('createGroupChannel', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user2 = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(loadMe());

        nock(Client4.getBaseRoute()).
            post('/users/ids').
            reply(200, [user, user2]);

        await store.dispatch(getProfilesByIds([user.id, user2.id]));

        nock(Client4.getBaseRoute()).
            post('/channels/group').
            reply(201, {...TestHelper.fakeChannelWithId(''), type: 'G'});

        const result = await store.dispatch(Actions.createGroupChannel([TestHelper.basicUser!.id, user.id, user2.id]));
        const created = result.data!;

        // error was returned
        expect(!result.error).toBeTruthy();

        // channel was not returned
        expect(created).toBeTruthy();

        const createRequest = store.getState().requests.channels.createChannel;
        if (createRequest.status === RequestStatus.FAILURE) {
            throw new Error(createRequest.error);
        }

        const state = store.getState();
        const {channels, myMembers} = state.entities.channels;
        const preferences = state.entities.preferences.myPreferences;
        const {profilesInChannel} = state.entities.users;

        // channels is empty
        expect(channels).toBeTruthy();

        // channel does not exist
        expect(channels[created.id]).toBeTruthy();

        // members is empty
        expect(myMembers).toBeTruthy();

        // member does not exist
        expect(myMembers[created.id]).toBeTruthy();

        // preferences is empty
        expect(Object.keys(preferences).length).toBeTruthy();

        // profiles in channel is empty
        expect(profilesInChannel).toBeTruthy();

        // profiles in channel is empty for channel
        expect(profilesInChannel[created.id]).toBeTruthy();

        // incorrect number of profiles in channel
        expect(profilesInChannel[created.id].size).toEqual(3);

        // creator is not in channel
        expect(profilesInChannel[created.id].has(TestHelper.basicUser!.id)).toBeTruthy();

        // user is not in channel
        expect(profilesInChannel[created.id].has(user.id)).toBeTruthy();

        // user2 is not in channel
        expect(profilesInChannel[created.id].has(user2.id)).toBeTruthy();
    });

    it('patchChannel', async () => {
        const channel = {
            header: 'MM with Redux2',
        };

        nock(Client4.getBaseRoute()).
            put(`/channels/${TestHelper.basicChannel!.id}/patch`).
            reply(200, {...TestHelper.basicChannel, ...channel});

        await store.dispatch(Actions.patchChannel(TestHelper.basicChannel!.id, channel));

        const {channels} = store.getState().entities.channels;
        const channelId = Object.keys(channels)[0];
        expect(channelId).toBeTruthy();
        expect(channels[channelId]).toBeTruthy();
        expect(channels[channelId].header).toEqual('MM with Redux2');
    });

    it('updateChannelPrivacy', async () => {
        const publicChannel = TestHelper.basicChannel!;
        nock(Client4.getChannelRoute(publicChannel.id)).
            put('/privacy').
            reply(200, {...publicChannel, type: General.PRIVATE_CHANNEL});

        expect(publicChannel.type).toEqual(General.OPEN_CHANNEL);

        await store.dispatch(Actions.updateChannelPrivacy(publicChannel.id, General.PRIVATE_CHANNEL));

        const {channels} = store.getState().entities.channels;
        const channelId = Object.keys(channels)[0];
        expect(channelId).toBeTruthy();
        expect(channels[channelId]).toBeTruthy();
        expect(channels[channelId].type).toEqual(General.PRIVATE_CHANNEL);
    });

    it('getChannel', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}`).
            reply(200, TestHelper.basicChannel!);

        await store.dispatch(Actions.getChannel(TestHelper.basicChannel!.id));

        const {channels} = store.getState().entities.channels;
        expect(channels[TestHelper.basicChannel!.id]).toBeTruthy();
    });

    it('getChannelByNameAndTeamName', async () => {
        nock(Client4.getTeamsRoute()).
            get(`/name/${TestHelper.basicTeam!.name}/channels/name/${TestHelper.basicChannel!.name}?include_deleted=false`).
            reply(200, TestHelper.basicChannel!);

        await store.dispatch(Actions.getChannelByNameAndTeamName(TestHelper.basicTeam!.name, TestHelper.basicChannel!.name));

        const {channels} = store.getState().entities.channels;
        expect(channels[TestHelper.basicChannel!.id]).toBeTruthy();
    });

    it('getChannelAndMyMember', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}`).
            reply(200, TestHelper.basicChannel!);

        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/members/me`).
            reply(200, TestHelper.basicChannelMember!);

        await store.dispatch(Actions.getChannelAndMyMember(TestHelper.basicChannel!.id));

        const {channels, myMembers} = store.getState().entities.channels;
        expect(channels[TestHelper.basicChannel!.id]).toBeTruthy();
        expect(myMembers[TestHelper.basicChannel!.id]).toBeTruthy();
    });

    it('fetchChannelsAndMembers', async () => {
        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/channels/direct').
            reply(201, {...TestHelper.fakeChannelWithId(''), team_id: '', type: 'D'});

        const directChannel = (await store.dispatch(Actions.createDirectChannel(TestHelper.basicUser!.id, user.id))).data!;

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels`).
            query(true).
            reply(200, [directChannel, TestHelper.basicChannel]);

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels/members`).
            reply(200, [{user_id: TestHelper.basicUser!.id, roles: 'channel_user', channel_id: directChannel.id}, TestHelper.basicChannelMember]);

        await store.dispatch(Actions.fetchChannelsAndMembers(TestHelper.basicTeam!.id));

        const {channels, channelsInTeam, myMembers} = store.getState().entities.channels;
        expect(channels).toBeTruthy();
        expect(myMembers).toBeTruthy();
        expect(channels[Object.keys(myMembers)[0]]).toBeTruthy();
        expect(myMembers[Object.keys(channels)[0]]).toBeTruthy();
        expect(channelsInTeam[''].has(directChannel.id)).toBeTruthy();
        expect(Object.keys(channels).length).toEqual(Object.keys(myMembers).length);
    });

    it('updateChannelNotifyProps', async () => {
        const notifyProps = {
            mark_unread: MarkUnread.MENTION as 'mention',
            desktop: 'none' as const,
        };

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels`).
            query(true).
            reply(200, [TestHelper.basicChannel]);

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels/members`).
            reply(200, [TestHelper.basicChannelMember]);

        await store.dispatch(Actions.fetchChannelsAndMembers(TestHelper.basicTeam!.id));

        nock(Client4.getBaseRoute()).
            put(`/channels/${TestHelper.basicChannel!.id}/members/${TestHelper.basicUser!.id}/notify_props`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateChannelNotifyProps(
            TestHelper.basicUser!.id,
            TestHelper.basicChannel!.id,
            notifyProps));

        const members = store.getState().entities.channels.myMembers;
        const member = members[TestHelper.basicChannel!.id];
        expect(member).toBeTruthy();
        expect(member.notify_props.mark_unread).toEqual(MarkUnread.MENTION);
        expect(member.notify_props.desktop).toEqual('none');
    });

    it('deleteChannel', async () => {
        const secondClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);
        await secondClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));
        const secondChannel = await secondClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id));

        nock(Client4.getBaseRoute()).
            post(`/channels/${secondChannel.id}/members`).
            reply(201, {user_id: TestHelper.basicUser!.id, roles: 'channel_user', channel_id: secondChannel.id});

        await store.dispatch(Actions.joinChannel(
            TestHelper.basicUser!.id,
            TestHelper.basicTeam!.id,
            secondChannel.id,
        ));

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels`).
            query(true).
            reply(200, [secondChannel, TestHelper.basicChannel]);

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels/members`).
            reply(200, [{user_id: TestHelper.basicUser!.id, roles: 'channel_user', channel_id: secondChannel.id}, TestHelper.basicChannelMember]);

        await store.dispatch(Actions.fetchChannelsAndMembers(TestHelper.basicTeam!.id));

        nock(Client4.getBaseRoute()).
            post('/hooks/incoming').
            reply(201, {
                id: TestHelper.generateId(),
                create_at: 1507840900004,
                update_at: 1507840900004,
                delete_at: 0,
                user_id: TestHelper.basicUser!.id,
                channel_id: secondChannel.id,
                team_id: TestHelper.basicTeam!.id,
                display_name: 'TestIncomingHook',
                description: 'Some description.',
            });
        const incomingHook = (await store.dispatch(createIncomingHook({channel_id: secondChannel.id, display_name: 'test', description: 'test'} as IncomingWebhook))).data!;

        nock(Client4.getBaseRoute()).
            post('/hooks/outgoing').
            reply(201, {
                id: TestHelper.generateId(),
                token: TestHelper.generateId(),
                create_at: 1507841118796,
                update_at: 1507841118796,
                delete_at: 0,
                creator_id: TestHelper.basicUser!.id,
                channel_id: secondChannel.id,
                team_id: TestHelper.basicTeam!.id,
                trigger_words: ['testword'],
                trigger_when: 0,
                callback_urls: ['http://notarealurl'],
                display_name: 'TestOutgoingHook',
                description: '',
                content_type: 'application/x-www-form-urlencoded',
            });
        const outgoingHook = (await store.dispatch(createOutgoingHook({
            channel_id: secondChannel.id,
            team_id: TestHelper.basicTeam!.id,
            display_name: 'TestOutgoingHook',
            trigger_words: [TestHelper.generateId()],
            callback_urls: ['http://notarealurl']} as OutgoingWebhook,
        ))).data!;

        nock(Client4.getBaseRoute()).
            delete(`/channels/${secondChannel.id}`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.deleteChannel(secondChannel.id));

        // In the real app, deleting a channel results in a websocket event that dispatches RECEIVED_CHANNEL_DELETED
        // which is what actually removes the channel's webhooks from the store.
        store.dispatch({type: ChannelTypes.RECEIVED_CHANNEL_DELETED, data: {id: secondChannel.id, team_id: TestHelper.basicTeam!.id, viewArchivedChannels: true}});

        const {incomingHooks, outgoingHooks} = store.getState().entities.integrations;

        if (incomingHooks[incomingHook.id]) {
            throw new Error('unexpected incomingHooks[incomingHook.id]');
        }
        if (outgoingHooks[outgoingHook.id]) {
            throw new Error('unexpected outgoingHooks[outgoingHook.id]');
        }
    });

    it('unarchiveChannel', async () => {
        const secondClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);
        await secondClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));
        const secondChannel = await secondClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id));

        nock(Client4.getBaseRoute()).
            post(`/channels/${secondChannel.id}/members`).
            reply(201, {user_id: TestHelper.basicUser!.id, roles: 'channel_user', channel_id: secondChannel.id});

        await store.dispatch(Actions.joinChannel(
            TestHelper.basicUser!.id,
            TestHelper.basicTeam!.id,
            secondChannel.id,
        ));

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels`).
            query(true).
            reply(200, [secondChannel, TestHelper.basicChannel]);

        nock(Client4.getBaseRoute()).
            get(`/users/me/teams/${TestHelper.basicTeam!.id}/channels/members`).
            reply(200, [{user_id: TestHelper.basicUser!.id, roles: 'channel_user', channel_id: secondChannel.id}, TestHelper.basicChannelMember]);

        await store.dispatch(Actions.fetchChannelsAndMembers(TestHelper.basicTeam!.id));

        nock(Client4.getBaseRoute()).
            post('/hooks/incoming').
            reply(201, {
                id: TestHelper.generateId(),
                create_at: 1507840900004,
                update_at: 1507840900004,
                delete_at: 1609090954545,
                user_id: TestHelper.basicUser!.id,
                channel_id: secondChannel.id,
                team_id: TestHelper.basicTeam!.id,
                display_name: 'TestIncomingHook',
                description: 'Some description.',
            });
        const incomingHook = (await store.dispatch(createIncomingHook({channel_id: secondChannel.id, display_name: 'test', description: 'test'} as IncomingWebhook))).data!;

        nock(Client4.getBaseRoute()).
            post('/hooks/outgoing').
            reply(201, {
                id: TestHelper.generateId(),
                token: TestHelper.generateId(),
                create_at: 1507841118796,
                update_at: 1507841118796,
                delete_at: 1609090954545,
                creator_id: TestHelper.basicUser!.id,
                channel_id: secondChannel.id,
                team_id: TestHelper.basicTeam!.id,
                trigger_words: ['testword'],
                trigger_when: 0,
                callback_urls: ['http://notarealurl'],
                display_name: 'TestOutgoingHook',
                description: '',
                content_type: 'application/x-www-form-urlencoded',
            });
        const outgoingHook = (await store.dispatch(createOutgoingHook({
            channel_id: secondChannel.id,
            team_id: TestHelper.basicTeam!.id,
            display_name: 'TestOutgoingHook',
            trigger_words: [TestHelper.generateId()],
            callback_urls: ['http://notarealurl']} as OutgoingWebhook,
        ))).data!;

        nock(Client4.getBaseRoute()).
            delete(`/channels/${secondChannel.id}`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.unarchiveChannel(secondChannel.id));

        // In the real app, deleting a channel results in a websocket event that dispatches RECEIVED_CHANNEL_DELETED
        // which is what actually removes the channel's webhooks from the store.
        store.dispatch({type: ChannelTypes.RECEIVED_CHANNEL_DELETED, data: {id: secondChannel.id, team_id: TestHelper.basicTeam!.id, viewArchivedChannels: true}});

        const {incomingHooks, outgoingHooks} = store.getState().entities.integrations;

        if (incomingHooks[incomingHook.id]) {
            throw new Error('unexpected incomingHooks[incomingHook.id]');
        }
        if (outgoingHooks[outgoingHook.id]) {
            throw new Error('unexpected outgoingHooks[outgoingHook.id]');
        }
    });

    describe('unarchiveChannel with property values', () => {
        const valuesRoute = (channelId: string) => `/properties/groups/access_control/channel/values/${channelId}`;

        it('stores the values sent with the restore', async () => {
            const channelId = TestHelper.generateId();
            const fieldId = TestHelper.generateId();
            const optionId = TestHelper.generateId();
            store = configureStore();

            const restoreScope = nock(Client4.getBaseRoute()).
                post(`/channels/${channelId}/restore`, {property_values: [{field_id: fieldId, value: optionId}]}).
                reply(200, {id: channelId});
            const valuesScope = nock(Client4.getBaseRoute()).
                get(valuesRoute(channelId)).
                query(true).
                reply(200, [{id: TestHelper.generateId(), target_id: channelId, target_type: 'channel', group_id: 'group', field_id: fieldId, value: optionId}]);

            const result = await store.dispatch(Actions.unarchiveChannel(channelId, [{field_id: fieldId, value: optionId}]));

            expect(result).toEqual({data: true});
            const stored = store.getState().entities.properties.values.byTargetId[channelId];
            expect(stored?.[fieldId]?.value).toBe(optionId);
            expect(store.getState().entities.properties.loadedValueTargets[channelId]).toBe(true);
            expect(restoreScope.isDone()).toBe(true);
            expect(valuesScope.isDone()).toBe(true);
        });

        it('does not fetch values when none were sent', async () => {
            const channelId = TestHelper.generateId();
            store = configureStore();

            nock(Client4.getBaseRoute()).
                post(`/channels/${channelId}/restore`).
                reply(200, {id: channelId});
            const valuesScope = nock(Client4.getBaseRoute()).
                get(valuesRoute(channelId)).
                query(true).
                reply(200, []);

            const result = await store.dispatch(Actions.unarchiveChannel(channelId));

            expect(result).toEqual({data: true});
            expect(valuesScope.isDone()).toBe(false);
        });

        it('still succeeds when the values refetch fails', async () => {
            const channelId = TestHelper.generateId();
            const fieldId = TestHelper.generateId();
            store = configureStore();

            nock(Client4.getBaseRoute()).
                post(`/channels/${channelId}/restore`).
                reply(200, {id: channelId});
            const valuesScope = nock(Client4.getBaseRoute()).
                get(valuesRoute(channelId)).
                query(true).
                reply(500, {message: 'boom'});

            const result = await store.dispatch(Actions.unarchiveChannel(channelId, [{field_id: fieldId, value: 'x'}]));

            expect(result).toEqual({data: true});
            expect(valuesScope.isDone()).toBe(true);
        });
    });

    describe('markChannelAsRead', () => {
        it('one read channel', async () => {
            const channelId = TestHelper.generateId();
            const teamId = TestHelper.generateId();

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            [channelId]: {
                                id: channelId,
                                team_id: teamId,
                            },
                        },
                        messageCounts: {
                            [channelId]: {total: 10},
                        },
                        myMembers: {
                            [channelId]: {
                                channel_id: channelId,
                                mention_count: 0,
                                msg_count: 10,
                                last_viewed_at: 1000,
                            },
                        },
                    },
                    teams: {
                        myMembers: {
                            [teamId]: {
                                id: teamId,
                                mention_count: 0,
                                msg_count: 0,
                            },
                        } as unknown as Record<string, TeamMembership>,
                    },
                },
            });

            await store.dispatch(Actions.markChannelAsRead(channelId));

            const state = store.getState();

            expect(state.entities.channels.myMembers[channelId].mention_count).toBe(0);
            expect(state.entities.channels.myMembers[channelId].msg_count).toBe(state.entities.channels.messageCounts[channelId].total);
            expect(state.entities.channels.myMembers[channelId].last_viewed_at).toBeGreaterThan(1000);

            expect(state.entities.teams.myMembers[teamId].mention_count).toBe(0);
            expect(state.entities.teams.myMembers[teamId].msg_count).toBe(0);
        });

        it('one unread channel', async () => {
            const channelId = TestHelper.generateId();
            const teamId = TestHelper.generateId();

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            [channelId]: {
                                id: channelId,
                                team_id: teamId,
                            },
                        },
                        messageCounts: {
                            [channelId]: {total: 10},
                        },
                        myMembers: {
                            [channelId]: {
                                channel_id: channelId,
                                mention_count: 2,
                                msg_count: 5,
                                last_viewed_at: 1000,
                            },
                        },
                    },
                    teams: {
                        myMembers: {
                            [teamId]: {
                                id: teamId,
                                mention_count: 2,
                                msg_count: 5,
                            },
                        } as unknown as Record<string, TeamMembership>,
                    },
                },
            });

            await store.dispatch(Actions.markChannelAsRead(channelId));

            const state = store.getState();

            expect(state.entities.channels.myMembers[channelId].mention_count).toBe(0);
            expect(state.entities.channels.myMembers[channelId].msg_count).toBe(state.entities.channels.messageCounts[channelId].total);
            expect(state.entities.channels.myMembers[channelId].last_viewed_at).toBeGreaterThan(1000);

            expect(state.entities.teams.myMembers[teamId].mention_count).toBe(0);
            expect(state.entities.teams.myMembers[teamId].msg_count).toBe(0);
        });

        it('one unread DM channel', async () => {
            const channelId = TestHelper.generateId();

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            [channelId]: {
                                id: channelId,
                                team_id: '',
                            },
                        },
                        messageCounts: {
                            [channelId]: {total: 10},
                        },
                        myMembers: {
                            [channelId]: {
                                channel_id: channelId,
                                mention_count: 2,
                                msg_count: 5,
                                last_viewed_at: 1000,
                            },
                        },
                    },
                    teams: {
                        myMembers: {
                        },
                    },
                },
            });

            await store.dispatch(Actions.markChannelAsRead(channelId));

            const state = store.getState();

            expect(state.entities.channels.myMembers[channelId].mention_count).toBe(0);
            expect(state.entities.channels.myMembers[channelId].msg_count).toBe(state.entities.channels.messageCounts[channelId].total);
            expect(state.entities.channels.myMembers[channelId].last_viewed_at).toBeGreaterThan(1000);
        });

        it('two unread channels, same team, reading one', async () => {
            const channelId1 = TestHelper.generateId();
            const channelId2 = TestHelper.generateId();
            const teamId = TestHelper.generateId();

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            [channelId1]: {
                                id: channelId1,
                                team_id: teamId,
                            },
                            [channelId2]: {
                                id: channelId2,
                                team_id: teamId,
                            },
                        },
                        messageCounts: {
                            [channelId1]: {total: 10},
                            [channelId2]: {total: 12},
                        },
                        myMembers: {
                            [channelId1]: {
                                channel_id: channelId1,
                                mention_count: 2,
                                msg_count: 5,
                                last_viewed_at: 1000,
                            },
                            [channelId2]: {
                                channel_id: channelId2,
                                mention_count: 4,
                                msg_count: 9,
                                last_viewed_at: 2000,
                            },
                        },
                    },
                    teams: {
                        myMembers: {
                            [teamId]: {
                                id: teamId,
                                mention_count: 6,
                                msg_count: 8,
                            },
                        } as unknown as Record<string, TeamMembership>,
                    },
                },
            });

            await store.dispatch(Actions.markChannelAsRead(channelId1));

            const state = store.getState();

            expect(state.entities.channels.myMembers[channelId1].mention_count).toBe(0);
            expect(state.entities.channels.myMembers[channelId1].msg_count).toBe(state.entities.channels.messageCounts[channelId1].total);
            expect(state.entities.channels.myMembers[channelId1].last_viewed_at).toBeGreaterThan(1000);

            expect(state.entities.channels.myMembers[channelId2].mention_count).toBe(4);
            expect(state.entities.channels.myMembers[channelId2].msg_count).toBe(9);
            expect(state.entities.channels.myMembers[channelId2].last_viewed_at).toBe(2000);

            expect(state.entities.teams.myMembers[teamId].mention_count).toBe(4);
            expect(state.entities.teams.myMembers[teamId].msg_count).toBe(3);
        });

        it('two unread channels, different teams, reading one', async () => {
            const channelId1 = TestHelper.generateId();
            const channelId2 = TestHelper.generateId();
            const teamId1 = TestHelper.generateId();
            const teamId2 = TestHelper.generateId();

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            [channelId1]: {
                                id: channelId1,
                                team_id: teamId1,
                            },
                            [channelId2]: {
                                id: channelId2,
                                team_id: teamId2,
                            },
                        },
                        messageCounts: {
                            [channelId1]: {total: 10},
                            [channelId2]: {total: 12},
                        },
                        myMembers: {
                            [channelId1]: {
                                channel_id: channelId1,
                                mention_count: 2,
                                msg_count: 5,
                                last_viewed_at: 1000,
                            },
                            [channelId2]: {
                                channel_id: channelId2,
                                mention_count: 4,
                                msg_count: 9,
                                last_viewed_at: 2000,
                            },
                        },
                    },
                    teams: {
                        myMembers: {
                            [teamId1]: {
                                id: teamId1,
                                mention_count: 2,
                                msg_count: 5,
                            },
                            [teamId2]: {
                                id: teamId2,
                                mention_count: 4,
                                msg_count: 3,
                            },
                        } as unknown as Record<string, TeamMembership>,
                    },
                },
            });

            await store.dispatch(Actions.markChannelAsRead(channelId1));

            const state = store.getState();

            expect(state.entities.channels.myMembers[channelId1].mention_count).toBe(0);
            expect(state.entities.channels.myMembers[channelId1].msg_count).toBe(state.entities.channels.messageCounts[channelId1].total);
            expect(state.entities.channels.myMembers[channelId1].last_viewed_at).toBeGreaterThan(1000);

            expect(state.entities.channels.myMembers[channelId2].mention_count).toBe(4);
            expect(state.entities.channels.myMembers[channelId2].msg_count).toBe(9);
            expect(state.entities.channels.myMembers[channelId2].last_viewed_at).toBe(2000);

            expect(state.entities.teams.myMembers[teamId1].mention_count).toBe(0);
            expect(state.entities.teams.myMembers[teamId1].msg_count).toBe(0);

            expect(state.entities.teams.myMembers[teamId2].mention_count).toBe(4);
            expect(state.entities.teams.myMembers[teamId2].msg_count).toBe(3);
        });
    });

    describe('throttled channel views', () => {
        let viewRequests: Array<{channel_id: string; prev_channel_id?: string}>;
        let testChannelIds: Set<string>;
        let systemTime = Date.now();

        // Other tests in this file leave view requests in flight, so only this test's channels are recorded
        const generateChannelId = () => {
            const channelId = TestHelper.generateId();
            testChannelIds.add(channelId);
            return channelId;
        };

        beforeEach(() => {
            jest.useFakeTimers({doNotFake: ['nextTick', 'setImmediate', 'queueMicrotask']});

            // Starts every test outside the throttle window left by earlier view requests
            systemTime += 60 * 60 * 1000;
            jest.setSystemTime(systemTime);

            viewRequests = [];
            testChannelIds = new Set();
            nock(Client4.getBaseRoute()).
                persist().
                post('/channels/members/me/view', (body) => {
                    if (testChannelIds.has(body.channel_id) || testChannelIds.has(body.prev_channel_id)) {
                        viewRequests.push(body);
                    }
                    return true;
                }).
                reply(200, OK_RESPONSE);
        });

        afterEach(async () => {
            await store.dispatch(Actions.flushPendingChannelViewOnServer());
            nock.cleanAll();
            jest.useRealTimers();
        });

        it('sends the first view immediately and folds later ones into a single trailing view', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            expect(viewRequests).toEqual([{channel_id: channelId, collapsed_threads_supported: true}]);

            for (let i = 0; i < 10; i++) {
                jest.advanceTimersByTime(Actions.CHANNEL_VIEW_THROTTLE_MS / 10 / 2);
                // eslint-disable-next-line no-await-in-loop
                await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            }
            expect(viewRequests).toHaveLength(1);

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS);
            expect(viewRequests).toEqual([
                {channel_id: channelId, collapsed_threads_supported: true},
                {channel_id: channelId, collapsed_threads_supported: true},
            ]);

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('sends at most one view per throttle interval while posts keep arriving', async () => {
            const channelId = generateChannelId();

            // 2 posts per second for 3 throttle intervals
            const posts = (Actions.CHANNEL_VIEW_THROTTLE_MS / 500) * 3;
            for (let i = 0; i < posts; i++) {
                // eslint-disable-next-line no-await-in-loop
                await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
                // eslint-disable-next-line no-await-in-loop
                await jest.advanceTimersByTimeAsync(500);
            }
            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS);

            expect(viewRequests).toHaveLength(4);
        });

        it('sends a view immediately once the throttle interval has passed', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            jest.advanceTimersByTime(Actions.CHANNEL_VIEW_THROTTLE_MS);
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));

            expect(viewRequests).toHaveLength(2);
        });

        it('sends the pending view with the next view of another channel', async () => {
            const channelId = generateChannelId();
            const otherChannelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServer(otherChannelId));

            expect(viewRequests[1]).toEqual({channel_id: otherChannelId, prev_channel_id: channelId, collapsed_threads_supported: true});

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('sends a throttled view of another channel immediately, together with the pending view', async () => {
            const channelId = generateChannelId();
            const otherChannelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(otherChannelId));

            expect(viewRequests[1]).toEqual({channel_id: otherChannelId, prev_channel_id: channelId, collapsed_threads_supported: true});

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('drops the pending view when the same channel is viewed again', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServer(channelId));

            expect(viewRequests[1]).toEqual({channel_id: channelId, collapsed_threads_supported: true});

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('sends the pending view in the same request that unsets the active channel', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.unsetActiveChannelOnServer());

            expect(viewRequests[1]).toEqual({channel_id: '', prev_channel_id: channelId, collapsed_threads_supported: true});

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('flushes the pending view immediately', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.flushPendingChannelViewOnServer());

            expect(viewRequests).toHaveLength(2);
            expect(viewRequests[1]).toEqual({channel_id: channelId, collapsed_threads_supported: true});

            await store.dispatch(Actions.flushPendingChannelViewOnServer());
            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('drops the trailing view when the channel was marked unread meanwhile', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            store.dispatch({type: ChannelTypes.ADD_MANUALLY_UNREAD, data: {channelId}});

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(1);
        });

        it('drops the flushed view when the channel was marked unread meanwhile', async () => {
            const channelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            store.dispatch({type: ChannelTypes.ADD_MANUALLY_UNREAD, data: {channelId}});
            await store.dispatch(Actions.flushPendingChannelViewOnServer());

            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(1);
        });

        it('does not send a pending view of an unread channel along with another request', async () => {
            const channelId = generateChannelId();
            const otherChannelId = generateChannelId();

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            store.dispatch({type: ChannelTypes.ADD_MANUALLY_UNREAD, data: {channelId}});
            await store.dispatch(Actions.markChannelAsViewedOnServer(otherChannelId));

            expect(viewRequests[1]).toEqual({channel_id: otherChannelId, collapsed_threads_supported: true});
            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS * 2);
            expect(viewRequests).toHaveLength(2);
        });

        it('sends only the flush asked for on page unload as a keepalive request', async () => {
            const channelId = generateChannelId();
            const fetchSpy = jest.spyOn(global, 'fetch');
            const viewKeepalives = () => fetchSpy.mock.calls.
                filter(([url]) => String(url).endsWith('/channels/members/me/view')).
                map(([, init]) => init?.keepalive);

            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await jest.advanceTimersByTimeAsync(Actions.CHANNEL_VIEW_THROTTLE_MS);
            await store.dispatch(Actions.markChannelAsViewedOnServerThrottled(channelId));
            await store.dispatch(Actions.flushPendingChannelViewOnServer(true));

            expect(viewKeepalives()).toEqual([false, false, true]);
            fetchSpy.mockRestore();
        });
    });

    it('getChannels', async () => {
        const userClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);

        await userClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userChannel = await userClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id),
        );

        nock(Client4.getTeamsRoute()).
            get(`/${TestHelper.basicTeam!.id}/channels`).
            query(true).
            reply(200, [TestHelper.basicChannel, userChannel]);

        await store.dispatch(Actions.getChannels(TestHelper.basicTeam!.id, 0));

        const moreRequest = store.getState().requests.channels.getChannels;
        if (moreRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(moreRequest.error));
        }

        const {channels, channelsInTeam, myMembers} = store.getState().entities.channels;
        const channel = channels[userChannel.id];
        const team = channelsInTeam[userChannel.team_id];

        expect(channel).toBeTruthy();
        expect(team).toBeTruthy();
        expect(team.has(userChannel.id)).toBeTruthy();
        if (myMembers[channel.id]) {
            throw new Error('unexpected myMembers[channel.id]');
        }
    });

    it('getArchivedChannels', async () => {
        const userClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);

        await userClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userChannel = await userClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id),
        );

        nock(Client4.getTeamsRoute()).
            get(`/${TestHelper.basicTeam!.id}/channels/deleted`).
            query(true).
            reply(200, [TestHelper.basicChannel, userChannel]);

        await store.dispatch(Actions.getArchivedChannels(TestHelper.basicTeam!.id, 0));

        const moreRequest = store.getState().requests.channels.getChannels;
        if (moreRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(moreRequest.error));
        }

        const {channels, channelsInTeam, myMembers} = store.getState().entities.channels;
        const channel = channels[userChannel.id];
        const team = channelsInTeam[userChannel.team_id];

        expect(channel).toBeTruthy();
        expect(team).toBeTruthy();
        expect(team.has(userChannel.id)).toBeTruthy();
        if (myMembers[channel.id]) {
            throw new Error('unexpected myMembers[channel.id]');
        }
    });

    it('getAllChannels', async () => {
        const userClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);

        await userClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userChannel = await userClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id),
        );

        nock(Client4.getBaseRoute()).
            get('/channels').
            query(true).
            reply(200, [TestHelper.basicChannel, userChannel]);

        const data = (await store.dispatch(Actions.getAllChannels(0))).data!;

        const moreRequest = store.getState().requests.channels.getAllChannels;
        if (moreRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(moreRequest.error));
        }

        expect(data.length === 2).toBeTruthy();
    });

    it('getAllChannelsWithCount', async () => {
        const userClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);

        await userClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userChannel = await userClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id),
        );

        const mockTotalCount = 84;
        const mockQuery = {
            page: 0,
            per_page: 50,
            include_total_count: true,
            include_deleted: false,
        };
        nock(Client4.getBaseRoute()).
            get('/channels').
            query(mockQuery).
            reply(200, {channels: [TestHelper.basicChannel, userChannel], total_count: mockTotalCount});

        expect(store.getState().entities.channels.totalCount === 0).toBeTruthy();

        const data = (await store.dispatch(Actions.getAllChannelsWithCount(0))).data!;

        const moreRequest = store.getState().requests.channels.getAllChannels;
        if (moreRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(moreRequest.error));
        }

        expect(data.channels.length === 2).toBeTruthy();
        expect(data.total_count === mockTotalCount).toBeTruthy();

        expect(store.getState().entities.channels.totalCount === mockTotalCount).toBeTruthy();

        mockQuery.include_deleted = true;
        nock(Client4.getBaseRoute()).
            get('/channels').
            query(mockQuery).
            reply(200, {channels: [TestHelper.basicChannel, userChannel], total_count: mockTotalCount});

        await store.dispatch(Actions.getAllChannelsWithCount(0, 50, '', false, true));

        const request = store.getState().requests.channels.getAllChannels;
        if (request.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(request.error));
        }
    });

    it('searchAllChannels', async () => {
        const userClient = TestHelper.createClient4();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users/login').
            reply(200, user);

        await userClient.login(user.email, 'password1');

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userChannel = await userClient.createChannel(
            TestHelper.fakeChannel(TestHelper.basicTeam!.id),
        );

        nock(Client4.getBaseRoute()).
            post('/channels/search?include_deleted=false&exclude_remote=false').
            reply(200, [TestHelper.basicChannel, userChannel]);

        await store.dispatch(Actions.searchAllChannels('test', {}));

        const moreRequest = store.getState().requests.channels.getAllChannels;
        if (moreRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(moreRequest.error));
        }

        nock(Client4.getBaseRoute()).
            post('/channels/search?include_deleted=false&exclude_remote=false').
            reply(200, {channels: [TestHelper.basicChannel, userChannel], total_count: 2});

        let response = await store.dispatch(Actions.searchAllChannels('test', {exclude_default_channels: false, page: 0, per_page: 100}));

        const paginatedRequest = store.getState().requests.channels.getAllChannels;
        if (paginatedRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(paginatedRequest.error));
        }

        expect(response.data!.channels.length === 2).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/channels/search?include_deleted=true&exclude_remote=false').
            reply(200, {channels: [TestHelper.basicChannel, userChannel], total_count: 2});

        response = await store.dispatch(Actions.searchAllChannels('test', {exclude_default_channels: false, page: 0, per_page: 100, include_deleted: true}));

        expect(response.data!.channels.length === 2).toBeTruthy();
    });

    it('getChannelMembers', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/members`).
            query(true).
            reply(200, [TestHelper.basicChannelMember]);

        await store.dispatch(Actions.getChannelMembers(TestHelper.basicChannel!.id));

        const {membersInChannel} = store.getState().entities.channels;

        expect(membersInChannel).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id]).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id][TestHelper.basicUser!.id]).toBeTruthy();
    });

    it('getChannelMember', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/members/${TestHelper.basicUser!.id}`).
            reply(200, TestHelper.basicChannelMember!);

        await store.dispatch(Actions.getChannelMember(TestHelper.basicChannel!.id, TestHelper.basicUser!.id));

        const {membersInChannel} = store.getState().entities.channels;

        expect(membersInChannel).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id]).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id][TestHelper.basicUser!.id]).toBeTruthy();
    });

    it('getMyChannelMember', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/members/me`).
            reply(200, TestHelper.basicChannelMember!);

        await store.dispatch(Actions.getMyChannelMember(TestHelper.basicChannel!.id));

        const {myMembers} = store.getState().entities.channels;

        expect(myMembers).toBeTruthy();
        expect(myMembers[TestHelper.basicChannel!.id]).toBeTruthy();
    });

    it('getChannelMembersByIds', async () => {
        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members/ids`).
            reply(200, [TestHelper.basicChannelMember]);

        await store.dispatch(Actions.getChannelMembersByIds(TestHelper.basicChannel!.id, [TestHelper.basicUser!.id]));

        const {membersInChannel} = store.getState().entities.channels;

        expect(membersInChannel).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id]).toBeTruthy();
        expect(membersInChannel[TestHelper.basicChannel!.id][TestHelper.basicUser!.id]).toBeTruthy();
    });

    it('getChannelStats', async () => {
        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/stats?exclude_files_count=true`).
            reply(200, {channel_id: TestHelper.basicChannel!.id, member_count: 1});

        await store.dispatch(Actions.getChannelStats(TestHelper.basicChannel!.id));

        const {stats} = store.getState().entities.channels;
        const stat = stats[TestHelper.basicChannel!.id];
        expect(stat).toBeTruthy();
        expect(stat.member_count >= 1).toBeTruthy();
    });

    it('addChannelMember', async () => {
        const channelId = TestHelper.basicChannel!.id;

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: TestHelper.basicUser!.id});

        await store.dispatch(Actions.joinChannel(TestHelper.basicUser!.id, TestHelper.basicTeam!.id, channelId));

        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/stats?exclude_files_count=true`).
            reply(200, {channel_id: TestHelper.basicChannel!.id, member_count: 1});

        await store.dispatch(Actions.getChannelStats(channelId));

        let state = store.getState();
        let {stats} = state.entities.channels;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 1).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: user.id});

        await store.dispatch(Actions.addChannelMember(channelId, user.id));

        state = store.getState();

        const {profilesInChannel, profilesNotInChannel} = state.entities.users;
        const channel = profilesInChannel[channelId];
        const notChannel = profilesNotInChannel[channelId];
        expect(channel).toBeTruthy();
        expect(notChannel).toBeTruthy();
        expect(channel.has(user.id)).toBeTruthy();

        // user should not present in profilesNotInChannel
        expect(notChannel.has(user.id)).toEqual(false);

        stats = state.entities.channels.stats;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 2).toBeTruthy();
    });

    it('addChannelMembers', async () => {
        const channelId = TestHelper.basicChannel!.id;

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: TestHelper.basicUser!.id});

        await store.dispatch(Actions.joinChannel(TestHelper.basicUser!.id, TestHelper.basicTeam!.id, channelId));

        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/stats?exclude_files_count=true`).
            reply(200, {channel_id: TestHelper.basicChannel!.id, member_count: 1});

        await store.dispatch(Actions.getChannelStats(channelId));

        let state = store.getState();
        let {stats} = state.entities.channels;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 1).toBeTruthy();

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());
        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());
        const user2 = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, [{channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: user.id},
                {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: user2.id}]);

        await store.dispatch(Actions.addChannelMembers(channelId, [user.id, user2.id]));

        state = store.getState();

        const {profilesInChannel, profilesNotInChannel} = state.entities.users;
        const channel = profilesInChannel[channelId];
        const notChannel = profilesNotInChannel[channelId];
        expect(channel).toBeTruthy();
        expect(notChannel).toBeTruthy();
        expect(channel.has(user.id)).toBeTruthy();
        expect(channel.has(user2.id)).toBeTruthy();

        // user should not present in profilesNotInChannel
        expect(notChannel.has(user.id)).toEqual(false);
        expect(notChannel.has(user2.id)).toEqual(false);

        stats = state.entities.channels.stats;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 3).toBeTruthy();
    });

    it('removeChannelMember', async () => {
        const channelId = TestHelper.basicChannel!.id;

        nock(Client4.getBaseRoute()).
            post('/users').
            query(true).
            reply(201, TestHelper.fakeUserWithId());

        const user = await TestHelper.basicClient4!.createUser(
            TestHelper.fakeUser(),
            '',
            '',
            TestHelper.basicTeam!.invite_id,
        );

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: TestHelper.basicUser!.id});

        await store.dispatch(Actions.joinChannel(TestHelper.basicUser!.id, TestHelper.basicTeam!.id, channelId));

        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/stats?exclude_files_count=true`).
            reply(200, {channel_id: TestHelper.basicChannel!.id, member_count: 1});

        await store.dispatch(Actions.getChannelStats(channelId));

        nock(Client4.getBaseRoute()).
            post(`/channels/${TestHelper.basicChannel!.id}/members`).
            reply(201, {channel_id: TestHelper.basicChannel!.id, roles: 'channel_user', user_id: user.id});

        await store.dispatch(Actions.addChannelMember(channelId, user.id));

        let state = store.getState();
        let {stats} = state.entities.channels;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 2).toBeTruthy();

        nock(Client4.getBaseRoute()).
            delete(`/channels/${TestHelper.basicChannel!.id}/members/${user.id}`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.removeChannelMember(channelId, user.id));

        state = store.getState();

        const {profilesInChannel, profilesNotInChannel} = state.entities.users;
        const channel = profilesInChannel[channelId];
        const notChannel = profilesNotInChannel[channelId];
        expect(channel).toBeTruthy();
        expect(notChannel).toBeTruthy();
        expect(notChannel.has(user.id)).toBeTruthy();

        // user should not present in profilesInChannel
        expect(channel.has(user.id)).toEqual(false);

        stats = state.entities.channels.stats;
        expect(stats).toBeTruthy();

        // stats for channel
        expect(stats[channelId]).toBeTruthy();

        // member count for channel
        expect(stats[channelId].member_count).toBeTruthy();

        // incorrect member count for channel
        expect(stats[channelId].member_count >= 1).toBeTruthy();
    });

    describe('leaveChannel', () => {
        const team = TestHelper.fakeTeam();
        const user = TestHelper.fakeUserWithId();

        test('should delete the channel member when leaving a public channel', async () => {
            const channel = {id: 'channel', team_id: team.id, type: General.OPEN_CHANNEL};

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            channel,
                        },
                        myMembers: {
                            [channel.id]: {channel_id: channel.id, user_id: user.id},
                        },
                    },
                    users: {
                        currentUserId: user.id,
                    },
                },
            });

            nock(Client4.getBaseRoute()).
                delete(`/channels/${channel.id}/members/${user.id}`).
                reply(200, OK_RESPONSE);

            await store.dispatch(Actions.leaveChannel(channel.id));

            const state = store.getState();

            expect(state.entities.channels.channels[channel.id]).not.toBeDefined();
            expect(state.entities.channels.myMembers[channel.id]).not.toBeDefined();
        });

        test('should delete the channel member and channel when leaving a private channel', async () => {
            const channel = {id: 'channel', team_id: team.id, type: General.PRIVATE_CHANNEL};

            store = configureStore({
                entities: {
                    channels: {
                        channels: {
                            channel,
                        },
                        myMembers: {
                            [channel.id]: {channel_id: channel.id, user_id: user.id},
                        },
                    },
                    users: {
                        currentUserId: user.id,
                    },
                },
            });

            nock(Client4.getBaseRoute()).
                delete(`/channels/${channel.id}/members/${user.id}`).
                reply(200, OK_RESPONSE);

            await store.dispatch(Actions.leaveChannel(channel.id));

            const state = store.getState();

            expect(state.entities.channels.channels[channel.id]).not.toBeDefined();
            expect(state.entities.channels.myMembers[channel.id]).not.toBeDefined();
        });

        test('should remove a channel from the sidebar when leaving it', async () => {
            const channel = {id: 'channel', team_id: team.id, type: General.OPEN_CHANNEL};
            const category = {id: 'category', team_id: team.id, type: CategoryTypes.CUSTOM, channel_ids: [channel.id]};

            store = configureStore({
                entities: {
                    channelCategories: {
                        byId: {
                            category,
                        },
                        orderByTeam: {
                            [team.id]: [category.id],
                        },
                    },
                    channels: {
                        channels: {
                            channel,
                        },
                        myMembers: {
                            [channel.id]: {channel_id: channel.id, user_id: user.id},
                        },
                    },
                    users: {
                        currentUserId: user.id,
                    },
                },
            });

            nock(Client4.getBaseRoute()).
                delete(`/channels/${channel.id}/members/${user.id}`).
                reply(200, OK_RESPONSE);

            await store.dispatch(Actions.leaveChannel(channel.id));

            const state = store.getState();

            expect(state.entities.channels.channels[channel.id]).not.toBeDefined();
            expect(state.entities.channels.myMembers[channel.id]).not.toBeDefined();
            expect(state.entities.channelCategories.byId[category.id].channel_ids).toEqual([]);
        });

        test('should restore a channel when failing to leave it (non-custom category)', async () => {
            const channel = {id: 'channel', team_id: team.id, type: General.OPEN_CHANNEL};
            const category = {id: 'category', team_id: team.id, type: CategoryTypes.CHANNELS, channel_ids: [channel.id]};

            store = await configureStore({
                entities: {
                    channelCategories: {
                        byId: {
                            category,
                        },
                        orderByTeam: {
                            [team.id]: [category.id],
                        },
                    },
                    channels: {
                        channels: {
                            channel,
                        },
                        myMembers: {
                            [channel.id]: {channel_id: channel.id, user_id: user.id},
                        },
                    },
                    users: {
                        currentUserId: user.id,
                    },
                },
            });

            nock(Client4.getBaseRoute()).
                delete(`/channels/${channel.id}/members/${user.id}`).
                reply(500, {});

            await store.dispatch(Actions.leaveChannel(channel.id));

            // Allow async Client4 API calls to the dispatched action to run first.
            await new Promise((resolve) => setTimeout(resolve, 500));

            const state = store.getState();

            expect(state.entities.channels.channels[channel.id]).toBeDefined();
            expect(state.entities.channels.myMembers[channel.id]).toBeDefined();
            expect(state.entities.channelCategories.byId[category.id].channel_ids).toEqual([channel.id]);
        });
    });

    test('joinChannel', async () => {
        const channel = TestHelper.basicChannel!;
        const team = TestHelper.basicTeam!;
        const user = TestHelper.basicUser!;

        const channelsCategory = {id: 'channelsCategory', team_id: team.id, type: CategoryTypes.CHANNELS, channel_ids: []};

        store = configureStore({
            entities: {
                channelCategories: {
                    byId: {
                        channelsCategory,
                    },
                    orderByTeam: {
                        [team.id]: ['channelsCategory'],
                    },
                },
                users: {
                    currentUserId: user.id,
                },
            },
        });

        nock(Client4.getBaseRoute()).
            get(`/channels/${channel.id}`).
            reply(200, channel);

        nock(Client4.getBaseRoute()).
            post(`/channels/${channel.id}/members`).
            reply(201, {channel_id: channel.id, roles: 'channel_user', user_id: user.id});

        nock(Client4.getBaseRoute()).
            put(`/users/${user.id}/teams/${team.id}/channels/categories`).
            reply(200, [{...channelsCategory, channel_ids: []}]);

        await store.dispatch(Actions.joinChannel(user.id, team.id, channel.id));

        // Allow async Client4 API calls to the dispatched action to run first.
        await new Promise((resolve) => setTimeout(resolve, 500));

        const state = store.getState();

        expect(state.entities.channels.channels[channel.id]).toBeDefined();
        expect(state.entities.channels.myMembers[channel.id]).toBeDefined();
        expect(state.entities.channelCategories.byId[channelsCategory.id].channel_ids).toEqual([channel.id]);
    });

    test('joinChannelByName', async () => {
        const channel = TestHelper.basicChannel!;
        const team = TestHelper.basicTeam!;
        const user = TestHelper.basicUser!;

        const channelsCategory = {id: 'channelsCategory', team_id: team.id, type: CategoryTypes.CHANNELS, channel_ids: []};

        store = configureStore({
            entities: {
                channelCategories: {
                    byId: {
                        channelsCategory,
                    },
                    orderByTeam: {
                        [team.id]: ['channelsCategory'],
                    },
                },
                users: {
                    currentUserId: user.id,
                },
            },
        });

        nock(Client4.getTeamsRoute()).
            get(`/${TestHelper.basicTeam!.id}/channels/name/${channel.name}?include_deleted=true`).
            reply(200, channel);

        nock(Client4.getBaseRoute()).
            post(`/channels/${channel.id}/members`).
            reply(201, {channel_id: channel.id, roles: 'channel_user', user_id: TestHelper.basicUser!.id});

        nock(Client4.getBaseRoute()).
            put(`/users/${user.id}/teams/${team.id}/channels/categories`).
            reply(200, [{...channelsCategory, channel_ids: []}]);

        await store.dispatch(Actions.joinChannel(user.id, team.id, '', channel.name));

        const state = store.getState();

        expect(state.entities.channels.channels[channel.id]).toBeDefined();
        expect(state.entities.channels.myMembers[channel.id]).toBeDefined();
        expect(state.entities.channelCategories.byId[channelsCategory.id].channel_ids).toEqual([channel.id]);
    });

    test('favoriteChannel', async () => {
        const channel = TestHelper.basicChannel!;
        const team = TestHelper.basicTeam!;
        const currentUserId = TestHelper.generateId();

        const favoritesCategory = {id: 'favoritesCategory', team_id: team.id, type: CategoryTypes.FAVORITES, channel_ids: []};
        const channelsCategory = {id: 'channelsCategory', team_id: team.id, type: CategoryTypes.CHANNELS, channel_ids: [channel.id]};

        store = configureStore({
            entities: {
                channels: {
                    channels: {
                        [channel.id]: channel,
                    },
                },
                channelCategories: {
                    byId: {
                        favoritesCategory,
                        channelsCategory,
                    },
                    orderByTeam: {
                        [team.id]: ['favoritesCategory', 'channelsCategory'],
                    },
                },
                users: {
                    currentUserId,
                },
            },
        });

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/teams/${team.id}/channels/categories`).
            reply(200, [
                {...favoritesCategory, channel_ids: [channel.id]},
                {...channelsCategory, channel_ids: []},
            ]);

        await store.dispatch(Actions.favoriteChannel(channel.id));

        // Allow async Client4 API calls to the dispatched action to run first.
        await new Promise((resolve) => setTimeout(resolve, 500));

        const state = store.getState();

        // Should favorite the channel in channel categories
        expect(state.entities.channelCategories.byId.favoritesCategory.channel_ids).toEqual([channel.id]);
        expect(state.entities.channelCategories.byId.channelsCategory.channel_ids).toEqual([]);
    });

    it('unfavoriteChannel', async () => {
        const channel = TestHelper.basicChannel!;
        const team = TestHelper.basicTeam!;
        const currentUserId = TestHelper.generateId();

        const favoritesCategory = {id: 'favoritesCategory', team_id: team.id, type: CategoryTypes.FAVORITES, channel_ids: [channel.id]};
        const channelsCategory = {id: 'channelsCategory', team_id: team.id, type: CategoryTypes.CHANNELS, channel_ids: []};

        store = configureStore({
            entities: {
                channels: {
                    channels: {
                        [channel.id]: channel,
                    },
                },
                channelCategories: {
                    byId: {
                        favoritesCategory,
                        channelsCategory,
                    },
                    orderByTeam: {
                        [team.id]: ['favoritesCategory', 'channelsCategory'],
                    },
                },
                users: {
                    currentUserId,
                },
            },
        });

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/teams/${team.id}/channels/categories`).
            reply(200, [
                {...favoritesCategory, channel_ids: []},
                {...channelsCategory, channel_ids: [channel.id]},
            ]);

        await store.dispatch(Actions.unfavoriteChannel(channel.id));

        const state = store.getState();

        // Should unfavorite the channel in channel categories
        expect(state.entities.channelCategories.byId.favoritesCategory.channel_ids).toEqual([]);
        expect(state.entities.channelCategories.byId.channelsCategory.channel_ids).toEqual([channel.id]);
    });

    it('autocompleteChannels', async () => {
        const prefix = TestHelper.basicChannel!.name.slice(0, 5);

        nock(Client4.getTeamRoute(TestHelper.basicChannel!.team_id)).
            get('/channels/autocomplete').
            query({name: prefix}).
            reply(200, [TestHelper.basicChannel]);

        const result = await store.dispatch(Actions.autocompleteChannels(
            TestHelper.basicChannel!.team_id,
            prefix,
        ));

        expect(result).toEqual({data: [TestHelper.basicChannel]});
    });

    it('autocompleteChannelsForSearch', async () => {
        const prefix = TestHelper.basicChannel!.name.slice(0, 5);

        nock(Client4.getTeamRoute(TestHelper.basicChannel!.team_id)).
            get('/channels/search_autocomplete').
            query({name: prefix}).
            reply(200, [TestHelper.basicChannel]);

        const result = await store.dispatch(Actions.autocompleteChannelsForSearch(
            TestHelper.basicChannel!.team_id,
            prefix,
        ));

        expect(result).toEqual({data: [TestHelper.basicChannel]});
    });

    it('updateChannelScheme', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(loadMe());

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        await store.dispatch(Actions.createChannel(TestHelper.fakeChannel(TestHelper.basicTeam!.id), TestHelper.basicUser!.id));

        const createRequest = store.getState().requests.channels.createChannel;

        if (createRequest.status === RequestStatus.FAILURE) {
            throw new Error(JSON.stringify(createRequest.error));
        }

        const {channels} = store.getState().entities.channels;
        const schemeId = 'xxxxxxxxxxxxxxxxxxxxxxxxxx';
        const {id} = channels[Object.keys(channels)[0]];

        nock(Client4.getBaseRoute()).
            put('/channels/' + id + '/scheme').
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateChannelScheme(id, schemeId));
        const updated = store.getState().entities.channels.channels[id];
        expect(updated).toBeTruthy();
        expect(updated.scheme_id).toEqual(schemeId);
    });

    it('updateChannelMemberSchemeRoles', async () => {
        TestHelper.mockLogin();
        store.dispatch({
            type: UserTypes.LOGIN_SUCCESS,
        });
        await store.dispatch(loadMe());

        nock(Client4.getBaseRoute()).
            post('/channels').
            reply(201, TestHelper.fakeChannelWithId(TestHelper.basicTeam!.id));

        const userId = 'asdf';

        await store.dispatch(Actions.createChannel(TestHelper.fakeChannel(TestHelper.basicTeam!.id), userId));

        const {channels} = store.getState().entities.channels;
        const channelId = channels[Object.keys(channels)[0]].id;

        nock(Client4.getBaseRoute()).
            put(`/channels/${channelId}/members/${userId}/schemeRoles`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateChannelMemberSchemeRoles(channelId, userId, true, true));
        const update1 = store.getState().entities.channels.membersInChannel[channelId][userId];
        expect(update1).toBeTruthy();
        expect(update1.scheme_admin).toEqual(true);
        expect(update1.scheme_user).toEqual(true);

        nock(Client4.getBaseRoute()).
            put(`/channels/${channelId}/members/${userId}/schemeRoles`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.updateChannelMemberSchemeRoles(channelId, userId, false, false));

        const update2 = store.getState().entities.channels.membersInChannel[channelId][userId];
        expect(update2).toBeTruthy();
        expect(update2.scheme_admin).toEqual(false);
        expect(update2.scheme_user).toEqual(false);
    });

    it('markGroupChannelOpen', async () => {
        const channelId = TestHelper.generateId();
        const now = new Date().getTime();
        const currentUserId = TestHelper.generateId();

        store = await configureStore({
            entities: {
                users: {
                    currentUserId,
                },
            },
        });

        nock(Client4.getBaseRoute()).
            put(`/users/${currentUserId}/preferences`).
            reply(200, OK_RESPONSE);

        await store.dispatch(Actions.markGroupChannelOpen(channelId));

        const state = store.getState();
        let prefKey = getPreferenceKey(Preferences.CATEGORY_GROUP_CHANNEL_SHOW, channelId);
        let preference = state.entities.preferences.myPreferences[prefKey];
        expect(preference).toBeTruthy();
        expect(preference.value === 'true').toBeTruthy();

        prefKey = getPreferenceKey(Preferences.CATEGORY_CHANNEL_OPEN_TIME, channelId);
        preference = state.entities.preferences.myPreferences[prefKey];
        expect(preference).toBeTruthy();
        expect(parseInt(preference.value, 10) >= now).toBeTruthy();
    });

    it('getChannelTimezones', async () => {
        const channelId = TestHelper.basicChannel!.id;
        const response = {
            useAutomaticTimezone: 'true',
            manualTimezone: '',
            automaticTimezone: 'xoxoxo/blablabla',
        };

        nock(Client4.getBaseRoute()).
            get(`/channels/${TestHelper.basicChannel!.id}/timezones`).
            query(true).
            reply(200, response);

        const {data} = await store.dispatch(Actions.getChannelTimezones(channelId));

        expect(response).toEqual(data);
    });

    it('membersMinusGroupMembers', async () => {
        const channelID = 'cid10000000000000000000000';
        const groupIDs = ['gid10000000000000000000000', 'gid20000000000000000000000'];
        const page = 7;
        const perPage = 63;

        nock(Client4.getBaseRoute()).get(
            `/channels/${channelID}/members_minus_group_members?group_ids=${groupIDs.join(',')}&page=${page}&per_page=${perPage}`).
            reply(200, {users: [], total_count: 0});

        const {error} = await store.dispatch(Actions.membersMinusGroupMembers(channelID, groupIDs, page, perPage));

        expect(error).toEqual(undefined);
    });

    it('getChannelModerations', async () => {
        const channelID = 'cid10000000000000000000000';

        nock(Client4.getBaseRoute()).get(
            `/channels/${channelID}/moderations`).
            reply(200, [{
                name: Permissions.CHANNEL_MODERATED_PERMISSIONS.CREATE_POST,
                roles: {
                    members: true,
                    guests: false,
                },
            }]);

        const {error} = await store.dispatch(Actions.getChannelModerations(channelID));
        const moderations = store.getState().entities.channels.channelModerations[channelID];

        expect(error).toEqual(undefined);
        expect(moderations[0].name).toEqual(Permissions.CHANNEL_MODERATED_PERMISSIONS.CREATE_POST);
        expect(moderations[0].roles.members).toEqual(true);
        expect(moderations[0].roles.guests).toEqual(false);
    });

    it('patchChannelModerations', async () => {
        const channelID = 'cid10000000000000000000000';

        nock(Client4.getBaseRoute()).put(
            `/channels/${channelID}/moderations/patch`).
            reply(200, [{
                name: Permissions.CHANNEL_MODERATED_PERMISSIONS.CREATE_REACTIONS,
                roles: {
                    members: true,
                    guests: false,
                },
            }]);

        const {error} = await store.dispatch(Actions.patchChannelModerations(channelID, []));
        const moderations = store.getState().entities.channels.channelModerations[channelID];

        expect(error).toEqual(undefined);
        expect(moderations[0].name).toEqual(Permissions.CHANNEL_MODERATED_PERMISSIONS.CREATE_REACTIONS);
        expect(moderations[0].roles.members).toEqual(true);
        expect(moderations[0].roles.guests).toEqual(false);
    });

    it('getChannelMemberCountsByGroup', async () => {
        const channelID = 'cid10000000000000000000000';

        nock(Client4.getBaseRoute()).get(
            `/channels/${channelID}/member_counts_by_group?include_timezones=true`).
            reply(200, [
                {
                    group_id: 'group-1',
                    channel_member_count: 1,
                    channel_member_timezones_count: 1,
                },
                {
                    group_id: 'group-2',
                    channel_member_count: 999,
                    channel_member_timezones_count: 131,
                },
            ]);

        await store.dispatch(Actions.getChannelMemberCountsByGroup(channelID));

        const channelMemberCounts = store.getState().entities.channels.channelMemberCountsByGroup[channelID];
        expect(channelMemberCounts['group-1'].group_id).toEqual('group-1');
        expect(channelMemberCounts['group-1'].channel_member_count).toEqual(1);
        expect(channelMemberCounts['group-1'].channel_member_timezones_count).toEqual(1);

        expect(channelMemberCounts['group-2'].group_id).toEqual('group-2');
        expect(channelMemberCounts['group-2'].channel_member_count).toEqual(999);
        expect(channelMemberCounts['group-2'].channel_member_timezones_count).toEqual(131);
    });

    it('fetchAllMyChannelMembers', async () => {
        const store = configureStore({
            entities: {
                users: {
                    currentUserId: 'some-user-id',
                },
            },
        });

        nock(Client4.getBaseRoute()).get(
            '/users/some-user-id/channel_members?page=-1&per_page=60').
            reply(200, [...Array(500).keys()].map((index) => (
                {
                    channel_id: `channel-${index}`,
                    user_id: 'some-user-id',
                    roles: 'channel_user',
                })));

        await store.dispatch(Actions.fetchAllMyChannelMembers());
        expect(Object.keys(store.getState().entities.channels.myMembers).length).toBe(500);
    });
});
