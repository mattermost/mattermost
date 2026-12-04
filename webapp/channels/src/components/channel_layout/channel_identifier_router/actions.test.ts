// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import {getChannelByNameAndTeamName, getChannelMember, joinChannel} from 'mattermost-redux/actions/channels';
import {getUserByEmail} from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';

import {emitChannelClickEvent} from 'actions/global_actions';
import {openModal} from 'actions/views/modals';

import {
    goToChannelByChannelName,
    goToDirectChannelByUserId,
    goToDirectChannelByUserIds,
    goToChannelByChannelId,
    goToDirectChannelByEmail,
    getPathFromIdentifier,
} from 'components/channel_layout/channel_identifier_router/actions';

import TestHelper from 'packages/mattermost-redux/test/test_helper';
import mockStore from 'tests/test_store';
import {joinPrivateChannelPrompt} from 'utils/channel_utils';
import {ModalIdentifiers} from 'utils/constants';

import type {Match} from './channel_identifier_router';

jest.mock('actions/global_actions', () => ({
    emitChannelClickEvent: jest.fn(),
}));

jest.mock('mattermost-redux/actions/channels', () => ({
    joinChannel: jest.fn(() => ({type: '', data: {channel: {id: 'channel_id3', name: 'achannel3', team_id: 'team_id1', type: 'O'}}})),
    getChannelByNameAndTeamName: jest.fn(() => ({type: '', data: {id: 'channel_id3', name: 'achannel3', team_id: 'team_id1', type: 'O'}})),
    getChannelMember: jest.fn(() => ({type: '', error: {}})),
}));

jest.mock('mattermost-redux/actions/users', () => ({
    getUserByEmail: jest.fn(() => ({type: '', data: {id: 'user_id3', email: 'user3@bladekick.com', username: 'user3'}})),
    getUser: jest.fn(() => ({type: '', data: {id: 'user_id3', email: 'user3@bladekick.com', username: 'user3'}})),
}));

jest.mock('utils/channel_utils', () => ({
    joinPrivateChannelPrompt: jest.fn(() => {
        return async () => {
            return {data: {join: true}};
        };
    }),
}));

jest.mock('actions/views/modals', () => ({
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));

describe('Actions', () => {
    const channel1 = {id: 'channel_id1', name: 'achannel', team_id: 'team_id1'};
    const channel2 = {id: 'channel_id2', name: 'achannel', team_id: 'team_id2'};
    const channel3 = {id: 'channel_id3', name: 'achannel3', team_id: 'team_id1', type: 'O' as const};
    const channel4 = {id: 'channel_id4', name: 'additional-abilities---community-systems', team_id: 'team_id1', type: 'O' as const};
    const channel5 = {id: 'channel_id5', name: 'some-group-channel', team_id: 'team_id1', type: 'G' as const};
    const channel6 = {id: 'channel_id6', name: '12345678901234567890123456', team_id: 'team_id1', type: 'O' as const};

    const initialState = {
        entities: {
            channels: {
                currentChannelId: 'channel_id1',
                channels: {channel_id1: channel1, channel_id2: channel2, channel_id3: channel3, channel_id4: channel4, channel_id5: channel5, channel_id6: channel6},
                myMembers: {channel_id1: {channel_id: 'channel_id1', user_id: 'current_user_id'}, channel_id2: {channel_id: 'channel_id2', user_id: 'current_user_id'}},
                channelsInTeam: {team_id1: new Set(['channel_id1']), team_id2: new Set(['channel_id2'])},
            },
            teams: {
                currentTeamId: 'team_id1',
                teams: {
                    team_id1: {
                        id: 'team_id1',
                        name: 'team1',
                    },
                    team_id2: {
                        id: 'team_id2',
                        name: 'team2',
                    },
                },
                myMembers: {
                    team_id1: {
                        scheme_user: true,
                    },
                },
            },
            users: {
                currentUserId: 'current_user_id',
                profiles: {user_id2: {id: 'user_id2', username: 'user2', email: 'user2@bladekick.com'}},
            },
            general: {license: {IsLicensed: 'false'}, config: {}},
            preferences: {myPreferences: {}},
        },
    };

    describe('getPathFromIdentifier', () => {
        test.each([
            {desc: 'identifier is a channel name', expected: 'channel_name', path: 'channels', identifier: 'channelName'},
            {desc: 'identifier is a space name', expected: 'channel_name', path: 'spaces', identifier: 'spaceName'},
            {desc: 'identifier is a group id', expected: 'group_channel_group_id', path: 'channels', identifier: '9c992e32cc7b3e5651f68b0ead4935fdf40d67ff'},
            {desc: 'channel exists and is type G', expected: 'group_channel_group_id', path: 'channels', identifier: 'some-group-channel'},
            {desc: 'identifier is a group id', expected: 'group_channel_group_id', path: 'messages', identifier: '9c992e32cc7b3e5651f68b0ead4935fdf40d67ff'},
            {desc: 'identifier looks like a group id but matching channel is an open channel', expected: 'channel_name', path: 'channels', identifier: 'additional-abilities--community-systems'},
            {desc: 'identifier is in the format userid--userid2', expected: 'channel_name', path: 'channels', identifier: '3y8ujrgtbfn78ja5nfms3qm5jw--3y8ujrgtbfn78ja5nfms3qm5jw'},
            {desc: 'identifier is the username', expected: 'direct_channel_username', path: 'messages', identifier: '@user1'},
            {desc: 'identifier is the user email', expected: 'direct_channel_email', path: 'messages', identifier: 'user1@bladekick.com'},
            {desc: 'identifier is the user id', expected: 'direct_channel_user_id', path: 'messages', identifier: '3y8ujrgtbfn78ja5nfms3qm5jw'},
            {desc: 'the path is not right', expected: 'error', path: 'messages', identifier: 'test'},
        ])('Should return $expected if $desc', async ({expected, path, identifier}) => {
            const res = await getPathFromIdentifier((initialState as any), path, identifier);
            expect(res).toEqual(expected);
        });

        describe('identifier is 26 char long', () => {
            beforeAll(() => {
                TestHelper.initBasic(Client4);
            });

            afterAll(() => {
                TestHelper.tearDown();
            });

            test.each([
                {desc: 'fetching a channel by id succeeds', expected: 'channel_id', statusCode: 200, identifier: 'pjz4yj7jw7nzmmo3upi4htmt1y'},
                {desc: 'fetching a channel by id fails status 404', expected: 'channel_name', statusCode: 404, identifier: 'channelnamethatis26charlon'},
                {desc: 'fetching a channel by id fails status not 404', expected: 'error', statusCode: 403, identifier: 'channelnamethatis26charlon'},
                {desc: 'identifier is a channel name stored in redux (no fetching happens)', expected: 'channel_name', identifier: '12345678901234567890123456'},
            ])('Should return $expected if $desc', async ({expected, statusCode, identifier}) => {
                const scope = nock(Client4.getBaseRoute()).
                    get(`/channels/${identifier}`).
                    reply(statusCode, {status_code: statusCode});

                const res = await getPathFromIdentifier((initialState as any), 'channels', identifier);
                expect(res).toEqual(expected);

                expect(scope.isDone()).toBe(Boolean(statusCode));
            });
        });
    });

    describe('goToChannelByChannelId', () => {
        test('switch to public channel we have locally but need to join', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToChannelByChannelId({params: {team: 'team1', identifier: 'channel_id3', path: '/'}, url: ''} as Match, history as any)));
            expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', 'channel_id3', '');
            expect(history.replace).toHaveBeenCalledWith('/team1/channels/achannel3');
        });
    });

    describe('goToChannelByChannelName', () => {
        test('switch to channel on different team with same name', async () => {
            const testStore = await mockStore(initialState);

            await testStore.dispatch((goToChannelByChannelName({params: {team: 'team2', identifier: 'achannel', path: '/'}, url: ''} as Match, {} as any)));
            expect(emitChannelClickEvent).toHaveBeenCalledWith(channel2);
        });

        test('switch to public channel we have locally but need to join', async () => {
            const testStore = await mockStore(initialState);

            await testStore.dispatch((goToChannelByChannelName({params: {team: 'team1', identifier: 'achannel3', path: '/'}, url: ''} as Match, {} as any)));
            expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', 'channel_id3', 'achannel3');
            expect(emitChannelClickEvent).toHaveBeenCalledWith(channel3);
        });

        test('switch to public channel we don\'t have locally and need to join', async () => {
            const testStore = await mockStore(initialState);

            const channel = {id: 'channel_id3a', name: 'achannel3a', team_id: 'team_id1', type: 'O'};
            (joinChannel as jest.Mock).mockReturnValueOnce({type: '', data: {channel}});
            (getChannelByNameAndTeamName as jest.Mock).mockReturnValueOnce({type: '', data: channel});
            await testStore.dispatch((goToChannelByChannelName({params: {team: 'team1', identifier: channel.name, path: '/'}, url: ''} as Match, {} as any)));
            expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', 'channel_id3a', 'achannel3a');
            expect(emitChannelClickEvent).toHaveBeenCalledWith(channel);
        });

        test('switch to private channel we don\'t have locally and get prompted if super user and then join', async () => {
            const testStore = await mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    users: {
                        ...initialState.entities.users,
                        profiles: {
                            ...initialState.entities.users.profiles,
                            current_user_id: {},
                        },
                    },
                },
            });
            const channel = {id: 'channel_id6', name: 'achannel6', team_id: 'team_id1', type: 'P'};
            (joinChannel as jest.Mock).mockReturnValueOnce({type: '', data: {channel}});
            (getChannelByNameAndTeamName as jest.Mock).mockReturnValueOnce({type: '', data: channel});
            await testStore.dispatch((goToChannelByChannelName({params: {team: 'team1', identifier: channel.name, path: '/'}, url: ''} as Match, {} as any)));
            expect(getChannelByNameAndTeamName).toHaveBeenCalledWith('team1', channel.name, true);
            expect(getChannelMember).toHaveBeenCalledWith(channel.id, 'current_user_id');
            expect(joinPrivateChannelPrompt).toHaveBeenCalled();
            expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', channel.id, channel.name);
        });

        test('switch to private channel we don\'t have locally and get prompted if team Admin user and then join', async () => {
            const testStore = await mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    users: {
                        ...initialState.entities.users,
                        profiles: {
                            ...initialState.entities.users.profiles,
                            current_user_id: {},
                        },
                    },
                    channels: {
                        ...initialState.entities.channels,
                        myMembers: {
                            privatechannelid: {channel_id: 'privatechannelid', user_id: 'current_user_id'},
                        },
                    },
                    teams: {
                        ...initialState.entities.teams,
                        myMembers: {
                            team_id1: {
                                scheme_user: true,
                                scheme_admin: true,
                            },
                        },
                    },
                },
            });

            const channel = {id: 'channel_id6', name: 'achannel6', team_id: 'team_id1', type: 'P'};
            (joinChannel as jest.Mock).mockReturnValueOnce({type: '', data: {channel}});
            (getChannelByNameAndTeamName as jest.Mock).mockReturnValueOnce({type: '', data: channel});
            await testStore.dispatch((goToChannelByChannelName({params: {team: 'team1', identifier: channel.name, path: '/'}, url: ''} as Match, {} as any)));
            expect(getChannelByNameAndTeamName).toHaveBeenCalledWith('team1', channel.name, true);
            expect(getChannelMember).toHaveBeenCalledWith(channel.id, 'current_user_id');
            expect(joinPrivateChannelPrompt).toHaveBeenCalled();
            expect(joinChannel).toHaveBeenCalledWith('current_user_id', 'team_id1', channel.id, channel.name);
        });

        test('opens the Request to Join modal for a discoverable private channel instead of the legacy join prompt', async () => {
            (joinChannel as jest.Mock).mockClear();
            (joinPrivateChannelPrompt as jest.Mock).mockClear();
            (openModal as jest.Mock).mockClear();

            const testStore = await mockStore({
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {...initialState.entities.general, config: {FeatureFlagDiscoverableChannels: 'true'}},
                    roles: {roles: {}},
                    users: {
                        ...initialState.entities.users,
                        profiles: {
                            ...initialState.entities.users.profiles,
                            current_user_id: {roles: 'system_user'},
                        },
                    },
                },
            });

            const channel = {id: 'channel_id7', name: 'disc-private', team_id: 'team_id1', type: 'P', display_name: 'Disc Private', discoverable: true};
            (getChannelByNameAndTeamName as jest.Mock).mockReturnValueOnce({type: '', data: channel});
            const history = {replace: jest.fn()};

            await testStore.dispatch(goToChannelByChannelName({params: {team: 'team1', identifier: channel.name, path: '/'}, url: ''} as Match, history as any));

            // The Request to Join modal opens; the legacy join prompt and direct
            // join are never triggered, and the user is redirected off the
            // inaccessible channel view.
            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.REQUEST_JOIN_CHANNEL,
                dialogProps: expect.objectContaining({channel: expect.objectContaining({id: 'channel_id7'})}),
            }));
            expect(joinPrivateChannelPrompt).not.toHaveBeenCalled();
            expect(joinChannel).not.toHaveBeenCalled();
            expect(history.replace).toHaveBeenCalled();
        });
    });

    describe('goToDirectChannelByUserId', () => {
        test('switch to a direct channel by user id on the same team', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByUserId({params: {team: 'team1', identifier: 'channel', path: '/'}, url: ''} as Match, history as any, 'user_id2') as any));
            expect(history.replace).toHaveBeenCalledWith('/team1/messages/@user2');
        });

        test('switch to a direct channel by user id on different team', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByUserId({params: {team: 'team2', identifier: 'channel', path: '/'}, url: ''} as Match, history as any, 'user_id2') as any));
            expect(history.replace).toHaveBeenCalledWith('/team2/messages/@user2');
        });
    });

    describe('goToDirectChannelByUserIds', () => {
        test('switch to a direct channel by name on the same team', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByUserIds({params: {team: 'team1', identifier: 'current_user_id__user_id2', path: '/'}, url: ''} as Match, history as any)));
            expect(history.replace).toHaveBeenCalledWith('/team1/messages/@user2');
        });

        test('switch to a direct channel by name on different team', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByUserIds({params: {team: 'team2', identifier: 'current_user_id__user_id2', path: '/'}, url: ''} as Match, history as any)));
            expect(history.replace).toHaveBeenCalledWith('/team2/messages/@user2');
        });
    });

    describe('space URLs', () => {
        const space = {id: 'channel_id3', name: 'achannel3', team_id: 'team_id1', type: 'O' as const};
        const summary = {id: 'channel_id3', team_id: 'team_id1', name: 'achannel3', display_name: 'A space', type: 'O' as const, purpose: '', is_member: true};

        const stateWith = (flag: string, summaries: Array<typeof summary> | undefined) => ({
            ...initialState,
            entities: {
                ...initialState.entities,
                channels: {
                    ...initialState.entities.channels,
                    myMembers: {...initialState.entities.channels.myMembers, channel_id3: {channel_id: 'channel_id3', user_id: 'current_user_id'}},
                },
                general: {...initialState.entities.general, config: {FeatureFlagSpaces: flag}},
                spaces: {byTeam: summaries ? {team_id1: summaries} : {}},
            },
        });

        const enter = async (state: ReturnType<typeof stateWith>, path: string, identifier: string) => {
            const testStore = await mockStore(state);
            const history = {replace: jest.fn()};
            const match = {params: {team: 'team1', identifier, path}, url: `/team1/${path}/${identifier}`} as Match;

            await testStore.dispatch(goToChannelByChannelName(match, history as any));

            return history;
        };

        test('a space opened at its channel URL is replaced with its space URL', async () => {
            const history = await enter(stateWith('true', [summary]), 'channels', 'achannel3');

            expect(history.replace).toHaveBeenCalledWith('/team1/spaces/achannel3');
            expect(emitChannelClickEvent).toHaveBeenCalledWith(space);
        });

        test('keeps what follows the name of the space, such as a post id', async () => {
            const testStore = await mockStore(stateWith('true', [summary]));
            const history = {replace: jest.fn()};
            const match = {params: {team: 'team1', identifier: 'achannel3', path: 'channels'}, url: '/team1/channels/achannel3/postid'} as Match;

            await testStore.dispatch(goToChannelByChannelName(match, history as any));

            expect(history.replace).toHaveBeenCalledWith('/team1/spaces/achannel3/postid');
        });

        test('a space opened at its space URL stays there', async () => {
            const history = await enter(stateWith('true', [summary]), 'spaces', 'achannel3');

            expect(history.replace).not.toHaveBeenCalled();
            expect(emitChannelClickEvent).toHaveBeenCalledWith(space);
        });

        test('a channel that is not a space opened at a space URL is replaced with its channel URL', async () => {
            const history = await enter(stateWith('true', []), 'spaces', 'achannel3');

            expect(history.replace).toHaveBeenCalledWith('/team1/channels/achannel3');
            expect(emitChannelClickEvent).toHaveBeenCalledWith(space);
        });

        test('a channel opened at its channel URL stays there', async () => {
            const history = await enter(stateWith('true', []), 'channels', 'achannel3');

            expect(history.replace).not.toHaveBeenCalled();
        });

        test('fetches the spaces of the team first when they have not loaded', async () => {
            const testStore = await mockStore(stateWith('true', undefined));
            const history = {replace: jest.fn()};
            const scope = nock(Client4.getBaseRoute()).get('/teams/team_id1/spaces').reply(200, [summary]);
            TestHelper.initBasic(Client4);

            await testStore.dispatch(goToChannelByChannelName({params: {team: 'team1', identifier: 'achannel3', path: 'channels'}, url: '/team1/channels/achannel3'} as Match, history as any));

            expect(scope.isDone()).toBe(true);
            TestHelper.tearDown();
        });

        test('with the feature off, a space URL is replaced with the channel URL and no lookup happens', async () => {
            const history = await enter(stateWith('false', [summary]), 'spaces', 'achannel3');

            expect(history.replace).toHaveBeenCalledWith('/team1/channels/achannel3');
        });
    });

    describe('goToDirectChannelByEmail', () => {
        test('switch to a direct channel by email with user already existing locally', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByEmail({params: {team: 'team1', identifier: 'user2@bladekick.com', path: '/'}, url: ''} as Match, history as any)));
            expect(getUserByEmail).not.toHaveBeenCalled();
            expect(history.replace).toHaveBeenCalledWith('/team1/messages/@user2');
        });

        test('switch to a direct channel by email with user not existing locally', async () => {
            const testStore = await mockStore(initialState);
            const history = {replace: jest.fn()};

            await testStore.dispatch((goToDirectChannelByEmail({params: {team: 'team1', identifier: 'user3@bladekick.com', path: '/'}, url: ''} as Match, history as any)));
            expect(getUserByEmail).toHaveBeenCalledWith('user3@bladekick.com');
            expect(history.replace).toHaveBeenCalledWith('/team1/messages/@user3');
        });
    });
});
