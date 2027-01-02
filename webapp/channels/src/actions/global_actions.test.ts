// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';

import type {Channel, ChannelMembership} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {DeepPartial} from '@mattermost/types/utilities';

import {flushPendingChannelViewOnServer, markChannelAsViewedOnServerThrottled} from 'mattermost-redux/actions/channels';
import {Client4} from 'mattermost-redux/client';
import {General} from 'mattermost-redux/constants';

import {emitChannelClickEvent, redirectUserToDefaultTeam, toggleSideBarRightMenuAction, getTeamRedirectChannelIfIsAccesible} from 'actions/global_actions';
import {close as closeLhs} from 'actions/views/lhs';
import {closeRightHandSide, closeMenu as closeRhsMenu} from 'actions/views/rhs';
import configureStore from 'store';
import LocalStorageStore from 'stores/local_storage_store';
import reduxStore from 'stores/redux_store';

import {waitFor} from 'tests/react_testing_utils';
import mockStore from 'tests/test_store';
import {getHistory} from 'utils/browser_history';

import type {GlobalState} from 'types/store';

const getState = jest.mocked(reduxStore.getState);

jest.mock('actions/views/rhs', () => ({
    closeMenu: jest.fn(),
    closeRightHandSide: jest.fn(),
}));

jest.mock('actions/views/lhs', () => ({
    close: jest.fn(),
}));

jest.mock('mattermost-redux/actions/users', () => ({
    loadMe: () => ({type: 'MOCK_RECEIVED_ME'}),
}));

jest.mock('stores/redux_store', () => {
    return {
        dispatch: jest.fn(),
        getState: jest.fn(),
    };
});

describe('actions/global_actions', () => {
    describe('redirectUserToDefaultTeam', () => {
        it('should redirect to /select_team when no team is available', async () => {
            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                    },
                    teams: {
                        teams: {},
                        myMembers: {},
                    },
                    channels: {
                        myMembers: {},
                        channels: {},
                        channelsInTeam: {},
                    },
                    users: {
                        currentUserId: 'user1',
                        profiles: {
                            user1: {
                                id: 'user1',
                                roles: '',
                            },
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);

            await redirectUserToDefaultTeam();
            expect(getHistory().push).toHaveBeenCalledWith('/select_team');
        });

        it('should redirect to last viewed channel in the last viewed team when the user have access to that team', async () => {
            const userId = 'user1';
            LocalStorageStore.setPreviousTeamId(userId, 'team2');
            LocalStorageStore.setPreviousChannelName(userId, 'team1', 'channel-in-team-1');
            LocalStorageStore.setPreviousChannelName(userId, 'team2', 'channel-in-team-2');

            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                        serverVersion: '5.16.0',
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'channel-in-team-1': {},
                            'channel-in-team-2': {},
                        },
                        channels: {
                            'channel-in-team-1': {
                                id: 'channel-in-team-1',
                                team_id: 'team1',
                                name: 'channel-in-team-1',
                            },
                            'channel-in-team-2': {
                                id: 'channel-in-team-2',
                                team_id: 'team2',
                                name: 'channel-in-team-2',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['channel-in-team-1']),
                            team2: new Set(['channel-in-team-2']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, roles: 'system_guest'},
                        },
                    },
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: [],
                            },
                            team_guest: {
                                permissions: [],
                            },
                            channel_guest: {
                                permissions: [],
                            },
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);

            await redirectUserToDefaultTeam();
            expect(getHistory().push).toHaveBeenCalledWith('/team2/channels/channel-in-team-2');
        });

        it('should redirect to last channel on first team with channels when the user have no channels in the current team', async () => {
            const userId = 'user1';
            LocalStorageStore.setPreviousTeamId(userId, 'team1');
            LocalStorageStore.setPreviousChannelName(userId, 'team1', 'channel-in-team-1');
            LocalStorageStore.setPreviousChannelName(userId, 'team2', 'channel-in-team-2');

            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                        serverVersion: '5.16.0',
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'channel-in-team-2': {},
                        },
                        channels: {
                            'channel-in-team-1': {
                                id: 'channel-in-team-1',
                                team_id: 'team1',
                                name: 'channel-in-team-1',
                            },
                            'channel-in-team-2': {
                                id: 'channel-in-team-2',
                                team_id: 'team2',
                                name: 'channel-in-team-2',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['channel-in-team-1']),
                            team2: new Set(['channel-in-team-2']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, roles: 'system_guest'},
                        },
                    },
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: [],
                            },
                            team_guest: {
                                permissions: [],
                            },
                            channel_guest: {
                                permissions: [],
                            },
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);

            await redirectUserToDefaultTeam();
            expect(getHistory().push).toHaveBeenCalledWith('/team2/channels/channel-in-team-2');
        });

        describe('when the user has no channel memberships in any of their teams', () => {
            const userId = 'user1';

            const townSquare = (teamId: string) => ({
                id: `town-square-in-${teamId}`,
                team_id: teamId,
                name: General.DEFAULT_CHANNEL,
                display_name: 'Town Square',
                type: General.OPEN_CHANNEL,
                delete_at: 0,
            });
            const townSquareMember = (teamId: string) => ({channel_id: townSquare(teamId).id, user_id: userId, roles: 'channel_user'});

            function setUpStore({
                previousTeamId = 'team2' as string | null,
                channels = {
                    [townSquare('team1').id]: townSquare('team1'),
                    [townSquare('team2').id]: townSquare('team2'),
                } as Record<string, Partial<Channel>>,
                myChannelMembers = {} as Record<string, Partial<ChannelMembership>>,
            } = {}) {
                const channelsInTeam: Record<string, Set<string>> = {};
                for (const channel of Object.values(channels)) {
                    channelsInTeam[channel.team_id!] = (channelsInTeam[channel.team_id!] ?? new Set()).add(channel.id!);
                }

                const store = configureStore({
                    entities: {
                        general: {config: {DefaultClientLocale: 'en'}},
                        teams: {
                            teams: {
                                team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                                team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                            },
                            myMembers: {
                                team1: {team_id: 'team1', user_id: userId},
                                team2: {team_id: 'team2', user_id: userId},
                            },
                        },
                        channels: {channels, channelsInTeam, myMembers: myChannelMembers},
                        users: {
                            currentUserId: userId,
                            profiles: {[userId]: {id: userId, roles: 'system_user'}},
                        },
                        roles: {
                            roles: {
                                system_user: {name: 'system_user', permissions: []},
                                channel_user: {name: 'channel_user', permissions: []},
                            },
                        },
                    },
                } as DeepPartial<GlobalState>);
                getState.mockImplementation(store.getState);
                jest.mocked(reduxStore.dispatch).mockImplementation(store.dispatch as typeof reduxStore.dispatch);

                localStorage.clear();
                if (previousTeamId) {
                    LocalStorageStore.setPreviousTeamId(userId, previousTeamId);
                    LocalStorageStore.setPreviousChannelName(userId, previousTeamId, General.DEFAULT_CHANNEL);
                }

                return store;
            }

            function mockLastViewedChannelLookups() {
                nock(Client4.getBaseRoute()).
                    get((path) => path.startsWith(`${new URL(Client4.getBaseRoute()).pathname}/teams/name/`)).
                    query(true).
                    reply(404, {id: 'app.channel.get_by_name.missing.app_error', status_code: 404}).
                    persist();
            }

            function mockJoin(teamId: string, status: number, getStatus = 200) {
                const channel = townSquare(teamId);
                nock(Client4.getBaseRoute()).
                    get(`/teams/${teamId}/channels/name/${General.DEFAULT_CHANNEL}`).
                    query(true).
                    reply(getStatus, getStatus === 200 ? channel : {id: 'api.context.server_error', status_code: getStatus});
                return nock(Client4.getBaseRoute()).
                    post(`/channels/${channel.id}/members`).
                    reply(status, status === 201 ? townSquareMember(teamId) : {id: 'api.context.permissions.app_error', status_code: status});
            }

            beforeAll(() => {
                Client4.setUrl('http://localhost:8065');
                nock.disableNetConnect();
            });

            afterAll(() => {
                nock.enableNetConnect();
            });

            beforeEach(() => {
                mockLastViewedChannelLookups();
            });

            afterEach(() => {
                nock.cleanAll();
                jest.mocked(reduxStore.dispatch).mockReset();
            });

            it('should join the default channel of the last viewed team and redirect there', async () => {
                const store = setUpStore();
                const team1Join = mockJoin('team1', 201);
                const team2Join = mockJoin('team2', 201);

                await redirectUserToDefaultTeam(new URLSearchParams('extra=true'));

                expect(team2Join.isDone()).toBe(true);
                expect(team1Join.isDone()).toBe(false);
                expect(store.getState().entities.channels.myMembers[townSquare('team2').id]).toMatchObject(townSquareMember('team2'));
                expect(store.getState().entities.channels.currentChannelId).toBe(townSquare('team2').id);
                expect(getHistory().push).toHaveBeenCalledWith({pathname: '/team2/channels/town-square', search: 'extra=true'});
            });

            it('should join the default channel of the first team when there is no last viewed team', async () => {
                const store = setUpStore({previousTeamId: null});
                const team1Join = mockJoin('team1', 201);

                await redirectUserToDefaultTeam();

                expect(team1Join.isDone()).toBe(true);
                expect(store.getState().entities.channels.myMembers[townSquare('team1').id]).toMatchObject(townSquareMember('team1'));
                expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/town-square');
            });

            it('should join the default channel by name when it has not been loaded', async () => {
                const store = setUpStore({channels: {}});
                nock(Client4.getBaseRoute()).
                    get(/\/users\/me\/teams\/team[12]\/channels(\/members)?$/).
                    reply(200, []).
                    persist();
                const team2Join = mockJoin('team2', 201);

                await redirectUserToDefaultTeam();

                expect(team2Join.isDone()).toBe(true);
                expect(store.getState().entities.channels.myMembers[townSquare('team2').id]).toMatchObject(townSquareMember('team2'));
                expect(getHistory().push).toHaveBeenCalledWith('/team2/channels/town-square');
            });

            it('should join the default channel of the next team when the server rejects the join in the last viewed team', async () => {
                const store = setUpStore();
                const team2Join = mockJoin('team2', 403);
                const team1Join = mockJoin('team1', 201);

                await redirectUserToDefaultTeam();

                expect(team2Join.isDone()).toBe(true);
                expect(team1Join.isDone()).toBe(true);
                expect(store.getState().entities.channels.myMembers).toEqual({[townSquare('team1').id]: expect.objectContaining(townSquareMember('team1'))});
                expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/town-square');
            });

            it('should not join the default channel of a team when it cannot be read', async () => {
                const store = setUpStore();
                const team2Join = mockJoin('team2', 201, 500);
                const team1Join = mockJoin('team1', 201);

                await redirectUserToDefaultTeam();

                expect(team2Join.isDone()).toBe(false);
                expect(team1Join.isDone()).toBe(true);
                expect(store.getState().entities.channels.myMembers).toEqual({[townSquare('team1').id]: expect.objectContaining(townSquareMember('team1'))});
                expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/town-square');
            });

            it('should redirect to /select_team without an error bar when the server rejects every join', async () => {
                const store = setUpStore();
                const team1Join = mockJoin('team1', 403);
                const team2Join = mockJoin('team2', 403);

                await redirectUserToDefaultTeam();

                expect(team1Join.isDone()).toBe(true);
                expect(team2Join.isDone()).toBe(true);
                expect(store.getState().entities.channels.myMembers).toEqual({});
                expect(store.getState().errors.filter((error: {displayable?: boolean}) => error.displayable)).toEqual([]);
                expect(getHistory().push).toHaveBeenCalledTimes(1);
                expect(getHistory().push).toHaveBeenCalledWith('/select_team');
            });

            it('should redirect to a channel the user is already a member of in another team instead of joining one', async () => {
                const memberChannel = {id: 'dev-in-team1', team_id: 'team1', name: 'dev', display_name: 'Dev', type: General.OPEN_CHANNEL, delete_at: 0};
                const store = setUpStore({
                    channels: {
                        [townSquare('team1').id]: townSquare('team1'),
                        [townSquare('team2').id]: townSquare('team2'),
                        [memberChannel.id]: memberChannel,
                    },
                    myChannelMembers: {[memberChannel.id]: {channel_id: memberChannel.id, user_id: userId, roles: 'channel_user'}},
                });
                const team1Join = mockJoin('team1', 201);
                const team2Join = mockJoin('team2', 201);

                await redirectUserToDefaultTeam();

                expect(team1Join.isDone()).toBe(false);
                expect(team2Join.isDone()).toBe(false);
                expect(Object.keys(store.getState().entities.channels.myMembers)).toEqual([memberChannel.id]);
                expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/dev');
            });
        });

        it('should do nothing if there is not current user', async () => {
            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    users: {
                        profiles: {
                            user1: {id: 'user1', roles: 'system_guest'},
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);

            await redirectUserToDefaultTeam();
            expect(getHistory().push).not.toHaveBeenCalled();
        });

        it('should redirect to direct message if that\'s the most recently used', async () => {
            const userId = 'user1';
            const teamId = 'team1';
            const user2 = 'user2';
            const directChannelId = `${userId}__${user2}`;
            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                            TeammateNameDisplay: 'username',
                        },
                        serverVersion: '5.16.0',
                    },
                    preferences: {
                        myPreferences: {},
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'channel-in-team-1': {},
                            'channel-in-team-2': {},
                            [directChannelId]: {},
                        },
                        channels: {
                            'channel-in-team-1': {
                                id: 'channel-in-team-1',
                                team_id: 'team1',
                                name: 'channel-in-team-1',
                                type: 'O',
                            },
                            'channel-in-team-2': {
                                id: 'channel-in-team-2',
                                team_id: 'team2',
                                name: 'channel-in-team-2',
                                type: 'O',
                            },
                            [directChannelId]: {
                                id: directChannelId,
                                team_id: '',
                                name: directChannelId,
                                type: 'D',
                                teammate_id: 'user2',
                            },
                            'group-channel': {
                                id: 'group-channel',
                                name: 'group-channel',
                                team_id: 'team1',
                                type: 'G',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['channel-in-team-1', directChannelId]),
                            team2: new Set(['channel-in-team-2']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, username: userId, roles: 'system_guest'},
                            [user2]: {id: user2, username: user2, roles: 'system_guest'},
                        },
                    },
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: [],
                            },
                            team_guest: {
                                permissions: [],
                            },
                            channel_guest: {
                                permissions: [],
                            },
                        },
                    },
                },
            });
            getState.mockImplementation(store.getState);
            LocalStorageStore.setPreviousTeamId(userId, teamId);
            LocalStorageStore.setPreviousChannelName(userId, teamId, directChannelId);

            const result = await getTeamRedirectChannelIfIsAccesible({id: userId} as UserProfile, {id: teamId} as Team);
            expect(result?.id).toBe(directChannelId);
        });

        it('should redirect to group message if that\'s the most recently used', async () => {
            const userId = 'user1';
            const teamId = 'team1';
            const user2 = 'user2';
            const directChannelId = `${userId}__${user2}`;
            const groupChannelId = 'group-channel';
            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                            TeammateNameDisplay: 'username',
                        },
                        serverVersion: '5.16.0',
                    },
                    preferences: {
                        myPreferences: {},
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'channel-in-team-1': {},
                            'channel-in-team-2': {},
                            [directChannelId]: {},
                            [groupChannelId]: {},
                        },
                        channels: {
                            'channel-in-team-1': {
                                id: 'channel-in-team-1',
                                team_id: 'team1',
                                name: 'channel-in-team-1',
                                type: 'O',
                            },
                            'channel-in-team-2': {
                                id: 'channel-in-team-2',
                                team_id: 'team2',
                                name: 'channel-in-team-2',
                                type: 'O',
                            },
                            [directChannelId]: {
                                id: directChannelId,
                                team_id: '',
                                name: directChannelId,
                                type: 'D',
                                teammate_id: 'user2',
                            },
                            [groupChannelId]: {
                                id: groupChannelId,
                                name: groupChannelId,
                                team_id: 'team1',
                                type: 'G',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['channel-in-team-1', directChannelId, groupChannelId]),
                            team2: new Set(['channel-in-team-2']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, username: userId, roles: 'system_guest'},
                            [user2]: {id: user2, username: user2, roles: 'system_guest'},
                        },
                    },
                    roles: {
                        roles: {
                            system_guest: {
                                permissions: [],
                            },
                            team_guest: {
                                permissions: [],
                            },
                            channel_guest: {
                                permissions: [],
                            },
                        },
                    },
                },
            });
            getState.mockImplementation(store.getState);
            LocalStorageStore.setPreviousTeamId(userId, teamId);
            LocalStorageStore.setPreviousChannelName(userId, teamId, groupChannelId);

            const result = await getTeamRedirectChannelIfIsAccesible({id: userId} as UserProfile, {id: teamId} as Team);
            expect(result?.id).toBe(groupChannelId);
        });

        it('should redirect to last channel on first team when current team is no longer available', async () => {
            const userId = 'user1';
            LocalStorageStore.setPreviousTeamId(userId, 'non-existent');
            LocalStorageStore.setPreviousChannelName(userId, 'team1', 'channel-in-team-1');
            LocalStorageStore.setPreviousChannelName(userId, 'team2', 'channel-in-team-2');

            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                            team2: {id: 'team2', display_name: 'Team 2', name: 'team2', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                            team2: {team_id: 'team2'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'channel-in-team-1': {},
                            'channel-in-team-2': {},
                        },
                        channels: {
                            'channel-in-team-1': {
                                id: 'channel-in-team-1',
                                team_id: 'team1',
                                name: 'channel-in-team-1',
                            },
                            'channel-in-team-2': {
                                id: 'channel-in-team-2',
                                team_id: 'team2',
                                name: 'channel-in-team-2',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['channel-in-team-1']),
                            team2: new Set(['channel-in-team-2']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, roles: ''},
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);

            await redirectUserToDefaultTeam();
            expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/channel-in-team-1');
        });

        it('should redirect to a readable channel rather than /select_team when town-square is hidden by a read policy', async () => {
            // The last viewed channel was just denied, and town-square is denied too: the
            // server leaves both out of the user's channels. The user can join public
            // channels, which used to send them to town-square, then to /select_team.
            const userId = 'user1';
            const store = mockStore({
                entities: {
                    general: {
                        config: {
                            DefaultClientLocale: 'en',
                        },
                    },
                    roles: {
                        roles: {
                            system_user: {name: 'system_user', permissions: ['join_public_channels']},
                        },
                    },
                    preferences: {
                        myPreferences: {},
                    },
                    teams: {
                        teams: {
                            team1: {id: 'team1', display_name: 'Team 1', name: 'team1', delete_at: 0},
                        },
                        myMembers: {
                            team1: {team_id: 'team1'},
                        },
                    },
                    channels: {
                        myMembers: {
                            'readable-channel': {},
                        },
                        channels: {
                            'readable-channel': {
                                id: 'readable-channel',
                                team_id: 'team1',
                                name: 'readable-channel',
                            },
                        },
                        channelsInTeam: {
                            team1: new Set(['readable-channel']),
                        },
                    },
                    users: {
                        currentUserId: userId,
                        profiles: {
                            [userId]: {id: userId, roles: 'system_user'},
                        },
                    },
                },
            });

            getState.mockImplementation(store.getState);
            LocalStorageStore.setPreviousTeamId(userId, 'team1');
            LocalStorageStore.setPreviousChannelName(userId, 'team1', 'denied-channel');

            await redirectUserToDefaultTeam();
            expect(getHistory().push).toHaveBeenCalledWith('/team1/channels/readable-channel');
        });
    });

    describe('emitChannelClickEvent', () => {
        const channelA = {id: 'channel_a', team_id: 'team1', name: 'channel-a', display_name: 'A', type: General.OPEN_CHANNEL, delete_at: 0} as Channel;
        const channelB = {id: 'channel_b', team_id: 'team1', name: 'channel-b', display_name: 'B', type: General.OPEN_CHANNEL, delete_at: 0} as Channel;

        let store: ReturnType<typeof configureStore>;
        let viewRequests: Array<{channel_id: string; prev_channel_id?: string}>;

        beforeAll(() => {
            Client4.setUrl('http://localhost:8065');
            nock.disableNetConnect();
        });

        afterAll(() => {
            nock.enableNetConnect();
        });

        beforeEach(() => {
            viewRequests = [];
            nock(Client4.getBaseRoute()).
                persist().
                post('/channels/members/me/view', (body) => {
                    if (body) {
                        viewRequests.push(body);
                    }
                    return true;
                }).
                reply(200, {status: 'OK'});
            nock(Client4.getBaseRoute()).
                persist().
                get(/.*/).
                query(true).
                reply(200, {});

            store = configureStore({
                entities: {
                    channels: {
                        currentChannelId: channelA.id,
                        channels: {[channelA.id]: channelA, [channelB.id]: channelB},
                    },
                    teams: {currentTeamId: 'team1'},
                    users: {currentUserId: 'user1'},
                },
            } as DeepPartial<GlobalState>);
            getState.mockImplementation(store.getState);
            jest.mocked(reduxStore.dispatch).mockImplementation(store.dispatch as typeof reduxStore.dispatch);
        });

        afterEach(async () => {
            await store.dispatch(flushPendingChannelViewOnServer());
            nock.cleanAll();
            jest.mocked(reduxStore.dispatch).mockReset();
        });

        it('should send the pending view of the channel being left straight away', async () => {
            await store.dispatch(markChannelAsViewedOnServerThrottled(channelA.id));
            await store.dispatch(markChannelAsViewedOnServerThrottled(channelA.id));
            const sentBeforeClick = viewRequests.length;

            emitChannelClickEvent(channelB);

            await waitFor(() => expect(viewRequests).toHaveLength(sentBeforeClick + 1));
            expect(viewRequests[sentBeforeClick]).toEqual({channel_id: channelA.id, collapsed_threads_supported: true});
            expect(store.getState().entities.channels.currentChannelId).toBe(channelB.id);
        });

        it('should keep the pending view when clicking the channel that is already open', async () => {
            await store.dispatch(markChannelAsViewedOnServerThrottled(channelA.id));
            await store.dispatch(markChannelAsViewedOnServerThrottled(channelA.id));

            emitChannelClickEvent(channelA);

            const {data: stillPending} = await store.dispatch(flushPendingChannelViewOnServer());
            expect(stillPending).toBe(true);
        });
    });

    test('toggleSideBarRightMenuAction', () => {
        const dispatchMock = (arg: any) => {
            if (typeof arg === 'function') {
                arg(dispatchMock);
            }
        };
        dispatchMock(toggleSideBarRightMenuAction());
        expect(closeRhsMenu).toHaveBeenCalled();
        expect(closeRightHandSide).toHaveBeenCalled();
        expect(closeLhs).toHaveBeenCalled();
    });
});
