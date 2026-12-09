// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import * as UserAgent from '@mattermost/shared/utils/user_agent';
import type {Channel} from '@mattermost/types/channels';
import type {CommandArgs} from '@mattermost/types/integrations';

import {IntegrationTypes} from 'mattermost-redux/action_types';
import {Client4} from 'mattermost-redux/client';
import {Permissions} from 'mattermost-redux/constants';
import {AppCallResponseTypes} from 'mattermost-redux/constants/apps';
import * as Channels from 'mattermost-redux/selectors/entities/channels';
import * as Teams from 'mattermost-redux/selectors/entities/teams';

import * as GlobalActions from 'actions/global_actions';

import UserSettingsModal from 'components/user_settings/modal';

import mockStore from 'tests/test_store';
import {ActionTypes, Constants, ModalIdentifiers} from 'utils/constants';
import * as Utils from 'utils/utils';

import type {ActionFuncAsync, GlobalState} from 'types/store';

import {executeCommand} from './command';

const currentChannelId = '123';
const currentTeamId = '321';
const currentUserId = 'user123';
const initialState = {
    entities: {
        admin: {
            pluginStatuses: {
                'com.mattermost.apps': {
                    state: 2,
                },
            },
        },
        posts: {
            posts: {
                root_id: {id: 'root_id', channel_id: '123'},
            },
        },
        channels: {
            currentChannelId,
            channels: {
                123: {id: '123', team_id: '456'},
            },
        },
        preferences: {
            myPreferences: {},
        },
        roles: {
            roles: {
                custom_role: {
                    permissions: [Permissions.SYSCONSOLE_WRITE_PLUGINS],
                },
            },
        },
        teams: {
            currentTeamId,
        },
        users: {
            currentUserId,
            profiles: {
                user123: {
                    roles: 'custom_role',
                    timezone: {
                        useAutomaticTimezone: true,
                        automaticTimezone: '',
                        manualTimezone: '',
                    },
                },
            },
        },
        apps: {
            main: {
                bindings: [
                    {
                        location: '/command',
                        bindings: [
                            {
                                location: '/command/appid',
                                app_id: 'appid',
                                label: 'appid',
                                bindings: [
                                    {
                                        location: '/command/appid/custom',
                                        app_id: 'appid',
                                        label: 'custom',
                                        description: 'Run the command.',
                                        form: {
                                            submit: {
                                                path: 'https://someserver.com/command',
                                            },
                                            fields: [
                                                {
                                                    name: 'key1',
                                                    label: 'key1',
                                                    type: 'text',
                                                    position: 1,
                                                },
                                                {
                                                    name: 'key2',
                                                    label: 'key2',
                                                    type: 'static_select',
                                                    options: [
                                                        {
                                                            label: 'Value 2',
                                                            value: 'value2',
                                                        },
                                                    ],
                                                },
                                            ],
                                        },
                                    },
                                ],
                            },
                        ],
                    },
                ],
                forms: {},
            },
            pluginEnabled: true,
        },
        general: {
            config: {
                EnableFileAttachments: 'true',
                EnableFileSearch: 'true',
            },
        },
    },
    views: {
        rhs: {
            rhsState: null,
            searchTerms: '',
            searchType: '',
        },
    },
} as unknown as GlobalState;

const isMobileMock = jest.mocked(UserAgent.isMobile);
jest.mock('@mattermost/shared/utils/user_agent', () => ({
    isDesktopApp: jest.fn(),
    isMobile: jest.fn(),
}));
jest.mock('actions/global_actions');

describe('executeCommand', () => {
    let store: ReturnType<typeof mockStore>;
    beforeEach(async () => {
        store = await mockStore(initialState);
    });

    describe('search', () => {
        test('should fire the UPDATE_RHS_SEARCH_TERMS with the terms', async () => {
            store.dispatch(executeCommand('/search foo bar', [] as unknown as CommandArgs));

            expect(store.getActions()).toEqual([
                {type: 'UPDATE_RHS_SEARCH_TERMS', terms: 'foo bar'},
                {type: 'UPDATE_RHS_STATE', state: 'search'},
                {type: 'UPDATE_RHS_SEARCH_RESULTS_TERMS', terms: ''},
                {type: 'UPDATE_RHS_SEARCH_RESULTS_TYPE', searchType: ''},
                {type: 'SEARCH_POSTS_REQUEST', isGettingMore: false},
                {data: {firstInaccessiblePostTime: 0, searchType: 'posts'}, type: 'RECEIVED_SEARCH_TRUNCATION_INFO'},
                {type: 'SEARCH_FILES_REQUEST', isGettingMore: false},
                {data: {firstInaccessiblePostTime: 0, searchType: 'files'}, type: 'RECEIVED_SEARCH_TRUNCATION_INFO'},
            ]);
        });
    });

    describe('shortcuts', () => {
        test('should return error in case of mobile', async () => {
            isMobileMock.mockReturnValueOnce(true);

            const result = await store.dispatch(executeCommand('/shortcuts', [] as unknown as CommandArgs));

            expect(result).toEqual({
                error: {
                    message: 'Keyboard shortcuts are not supported on your device.',
                },
            });
        });

        test('should open shortcut modal in case of no mobile', async () => {
            isMobileMock.mockReturnValueOnce(false);

            const result = await store.dispatch(executeCommand('/shortcuts', [] as unknown as CommandArgs));

            const actionDispatch = store.getActions()[0];

            expect(actionDispatch).toMatchObject({
                type: ActionTypes.MODAL_OPEN,
                modalId: ModalIdentifiers.KEYBOARD_SHORTCUTS_MODAL,
            });

            expect(result.data).toBeDefined();
        });
    });

    describe('settings', () => {
        test('should pass right modal params', async () => {
            const result = await store.dispatch(executeCommand('/settings', {} as CommandArgs));
            expect(store.getActions()).toEqual([
                {
                    type: ActionTypes.MODAL_OPEN,
                    dialogProps: {isContentProductSettings: true},
                    dialogType: UserSettingsModal,
                    modalId: 'user_settings',
                },
            ]);
            expect(result.data).toBeDefined();
        });
    });

    describe('collapse', () => {
        test('call executeCommand with right params', async () => {
            Client4.executeCommand = jest.fn().mockResolvedValue({});
            await store.dispatch(executeCommand('/collapse', [] as unknown as CommandArgs));
            expect(Client4.executeCommand).toHaveBeenCalledWith('/collapse ', []);
        });
    });

    // MM-70251: the server mints the dialog's trigger against the channel sent here, so
    // this is where a dialog's channel originates — the composer's channel, which is the
    // thread's channel in the RHS rather than whichever channel is centre stage.
    describe('dialog trigger', () => {
        test('sends the command channel to the server', async () => {
            Client4.executeCommand = jest.fn().mockResolvedValue({trigger_id: 'trigger123'});

            await store.dispatch(executeCommand('/somecommand', {channel_id: 'command_channel_id'}));

            expect(Client4.executeCommand).toHaveBeenCalledWith('/somecommand ', expect.objectContaining({channel_id: 'command_channel_id'}));
        });

        test('announces the trigger returned by the server', async () => {
            Client4.executeCommand = jest.fn().mockResolvedValue({trigger_id: 'trigger123'});

            await store.dispatch(executeCommand('/somecommand', {channel_id: 'command_channel_id'}));

            expect(store.getActions()).toContainEqual({
                type: IntegrationTypes.RECEIVED_DIALOG_TRIGGER_ID,
                data: 'trigger123',
            });
        });

        test('announces nothing when the command returns no trigger_id', async () => {
            Client4.executeCommand = jest.fn().mockResolvedValue({});

            await store.dispatch(executeCommand('/somecommand', {channel_id: 'command_channel_id'}));

            const triggerAction = store.getActions().find((a) => a.type === IntegrationTypes.RECEIVED_DIALOG_TRIGGER_ID);
            expect(triggerAction).toBeUndefined();
        });
    });

    describe('leave', () => {
        test('should send message when command typed in reply threads', async () => {
            jest.mocked(GlobalActions.sendEphemeralPost).mockReturnValue({type: 'someaction'} as unknown as ActionFuncAsync<boolean>);

            const result = await store.dispatch(executeCommand('/leave', {channel_id: 'channel_id', root_id: 'root_id'}));

            expect(GlobalActions.sendEphemeralPost).toHaveBeenCalledWith(
                '/leave is not supported in reply threads. Use it in the center channel instead.',
                'channel_id',
                'root_id',
            );

            expect(result.data).toBeDefined();
        });

        test('should show private modal if channel is private', async () => {
            jest.spyOn(Channels, 'getCurrentChannel').mockImplementation(() => ({type: Constants.PRIVATE_CHANNEL}) as Channel);

            const result = await store.dispatch(executeCommand('/leave', {} as CommandArgs));

            const actionDispatch = store.getActions()[0];

            expect(actionDispatch).toMatchObject({
                type: ActionTypes.MODAL_OPEN,
                modalId: ModalIdentifiers.LEAVE_PRIVATE_CHANNEL_MODAL,
                dialogProps: {channel: {type: Constants.PRIVATE_CHANNEL}},
            });

            expect(result.data).toBeDefined();
        });

        test('should use user id as name if channel is dm', async () => {
            jest.spyOn(Utils, 'getUserIdFromChannelName').mockImplementation(() => 'userId');
            jest.spyOn(Channels, 'getRedirectChannelNameForTeam').mockImplementation(() => 'channel1');
            jest.spyOn(Teams, 'getCurrentRelativeTeamUrl').mockImplementation(() => '/team1');
            jest.spyOn(Channels, 'getCurrentChannel').mockImplementation(() => ({type: Constants.DM_CHANNEL}) as Channel);

            const result = await store.dispatch(executeCommand('/leave', {} as CommandArgs));
            expect(store.getActions()[0].data).toEqual([{category: 'direct_channel_show', name: 'userId', user_id: 'user123', value: 'false'}]);

            expect(result.data).toBeDefined();
        });

        test('should use channel id as name if channel is gm', async () => {
            jest.spyOn(Utils, 'getUserIdFromChannelName').mockImplementation(() => 'userId');
            jest.spyOn(Channels, 'getRedirectChannelNameForTeam').mockImplementation(() => 'channel1');
            jest.spyOn(Teams, 'getCurrentRelativeTeamUrl').mockImplementation(() => '/team1');
            jest.spyOn(Channels, 'getCurrentChannel').mockImplementation(() => ({type: Constants.GM_CHANNEL, id: 'channelId'}) as Channel);

            const result = await store.dispatch(executeCommand('/leave', {} as CommandArgs));
            expect(store.getActions()[0].data).toEqual([{category: 'group_channel_show', name: 'channelId', user_id: 'user123', value: 'false'}]);

            expect(result.data).toBeDefined();
        });
    });

    describe('marketplace command', () => {
        test('it is a local command, it should not call the server', async () => {
            const state = {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {
                        ...initialState.entities.general,
                        config: {
                            ...initialState.entities.general.config,
                            EnableMarketplace: 'true',
                            PluginsEnabled: 'true',
                        },
                    },
                },
            };

            store = await mockStore(state);

            Client4.executeCommand = jest.fn().mockResolvedValue({});
            const result = await store.dispatch(executeCommand('/marketplace', [] as unknown as CommandArgs));

            // Make sure the server was not called
            expect(Client4.executeCommand).not.toHaveBeenCalled();

            // Make sure we opened the modal
            const actionDispatch = store.getActions()[0];
            expect(actionDispatch).toMatchObject({
                type: ActionTypes.MODAL_OPEN,
                modalId: ModalIdentifiers.PLUGIN_MARKETPLACE,
            });
            expect(result.data).toBeDefined();
        });

        test('should show error when marketpace is not enabled', async () => {
            const state = {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {
                        ...initialState.entities.general,
                        config: {
                            ...initialState.entities.general.config,
                            EnableMarketplace: 'false',
                            PluginsEnabled: 'false',
                        },
                    },
                },
            };

            store = await mockStore(state);
            const res = await store.dispatch(executeCommand('/marketplace', [] as unknown as CommandArgs));
            expect(res.error).not.toBeUndefined();
        });

        test('should show error when user does not have permission', async () => {
            const state = {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {
                        ...initialState.entities.general,
                        config: {
                            ...initialState.entities.general.config,
                            EnableMarketplace: 'true',
                            PluginsEnabled: 'true',
                        },
                    },
                    roles: {
                        ...initialState.entities.roles,
                        roles: {
                            ...initialState.entities.roles.roles,
                            custom_role: {
                                permissions: [],
                            },
                        },
                    },
                },
            };

            store = await mockStore(state);
            const res = await store.dispatch(executeCommand('/marketplace', [] as unknown as CommandArgs));
            expect(res.error).not.toBeUndefined();
        });
    });

    describe('app command', () => {
        test('should call executeAppCall', async () => {
            const state = {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {
                        ...initialState.entities.general,
                        config: {
                            ...initialState.entities.general.config,
                            FeatureFlagAppsEnabled: 'true',
                        },
                    },
                },
            };
            store = await mockStore(state);
            const f = Client4.executeAppCall;
            const mocked = jest.fn().mockResolvedValue(
                Promise.resolve({
                    type: AppCallResponseTypes.OK,
                    markdown: 'Success',
                }),
            );
            Client4.executeAppCall = mocked;

            const result = await store.dispatch(executeCommand('/appid custom value1 --key2 value2', {channel_id: '123'}));
            Client4.executeAppCall = f;

            expect(mocked).toHaveBeenCalledWith(
                {
                    context: {
                        app_id: 'appid',
                        channel_id: '123',
                        location: '/command/appid/custom',
                        root_id: '',
                        team_id: '456',
                        track_as_submit: true,
                    },
                    raw_command: '/appid custom value1 --key2 value2',
                    path: 'https://someserver.com/command',
                    values: {
                        key1: 'value1',
                        key2: {label: 'Value 2', value: 'value2'},
                    },
                    expand: {},
                    query: undefined,
                    selected_field: undefined,
                },
                true,
            );
            expect(result.data).toBeDefined();
        });
    });
});
