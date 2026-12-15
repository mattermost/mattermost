// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {DeepPartial} from '@mattermost/types/utilities';

import {Permissions} from 'mattermost-redux/constants';

import type {GlobalState} from 'types/store';
import type {ChannelSettingsTabComponent} from 'types/store/plugins';

import {canAccessChannelSettings} from './channel_settings';

describe('Selectors.Views.ChannelSettings', () => {
    const teamId = 'team1';
    const channelId = 'channel1';
    const defaultChannelId = 'default_channel';
    const privateChannelId = 'private_channel1';
    const dmChannelId = 'dm_channel1';
    const gmChannelId = 'gm_channel1';
    const DummyChannelSettingsTab = () => null;

    function createPluginTab(shouldRender = jest.fn(() => true)): ChannelSettingsTabComponent {
        return {
            id: 'plugin-tab',
            pluginId: 'plugin-id',
            kind: 'custom',
            uiName: 'Plugin Tab',
            shouldRender,
            component: DummyChannelSettingsTab,
        };
    }

    function getBaseState(): GlobalState {
        const state: DeepPartial<GlobalState> = {
            entities: {
                channels: {
                    channels: {
                        [channelId]: {
                            id: channelId,
                            team_id: teamId,
                            name: 'test-channel',
                            type: 'O', // Constants.OPEN_CHANNEL
                        },
                        [defaultChannelId]: {
                            id: defaultChannelId,
                            team_id: teamId,
                            name: 'town-square', // Constants.DEFAULT_CHANNEL
                            type: 'O', // Constants.OPEN_CHANNEL
                        },
                        [privateChannelId]: {
                            id: privateChannelId,
                            team_id: teamId,
                            name: 'private-channel',
                            type: 'P', // Constants.PRIVATE_CHANNEL
                        },
                        [dmChannelId]: {
                            id: dmChannelId,
                            team_id: teamId,
                            name: 'user1__user2',
                            type: 'D', // Constants.DM_CHANNEL
                        },
                        [gmChannelId]: {
                            id: gmChannelId,
                            team_id: teamId,
                            name: 'group-channel',
                            type: 'G', // Constants.GM_CHANNEL
                        },
                    },
                },
                roles: {
                    roles: {},
                },
                general: {
                    config: {},
                },
                users: {
                    currentUserId: 'current_user_id',
                    profiles: {
                        current_user_id: {
                            id: 'current_user_id',
                            roles: 'system_user',
                        },
                    },
                },
                teams: {
                    currentTeamId: teamId,
                    teams: {
                        [teamId]: {
                            id: teamId,
                            name: 'test-team',
                        },
                    },
                },
            },
            plugins: {
                channelSettingsTabs: [],
            },
        };
        return state as GlobalState;
    }

    // Mock the dependencies directly
    beforeEach(() => {
        // Create a spy on the original function
        jest.spyOn(require('mattermost-redux/selectors/entities/roles'), 'haveIChannelPermission').mockImplementation(() => false);
        jest.spyOn(require('mattermost-redux/selectors/entities/roles'), 'haveISystemPermission').mockImplementation(() => false);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    // Helper to set permission check results for specific tests
    const setPermissionCheckResults = (permissionResults: Record<string, boolean>) => {
        const mockFunction = require('mattermost-redux/selectors/entities/roles').haveIChannelPermission as jest.Mock;
        mockFunction.mockImplementation(
            (_state: GlobalState, _teamId: string, _channelId: string, permission: string) => {
                return permissionResults[permission] || false;
            },
        );
    };

    it('should return false when channel does not exist', () => {
        const result = canAccessChannelSettings(getBaseState(), 'nonexistent_channel');
        expect(result).toBe(false);
    });

    it('should return true when user has info tab permission for public channel', () => {
        setPermissionCheckResults({
            [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]: true,
            [Permissions.MANAGE_PUBLIC_CHANNEL_BANNER]: false,
            [Permissions.DELETE_PUBLIC_CHANNEL]: false,
        });
        const result = canAccessChannelSettings(getBaseState(), channelId);
        expect(result).toBe(true);
    });

    it('should return true when user has info tab permission for private channel', () => {
        setPermissionCheckResults({
            [Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES]: true,
            [Permissions.MANAGE_PRIVATE_CHANNEL_BANNER]: false,
            [Permissions.DELETE_PRIVATE_CHANNEL]: false,
        });
        const result = canAccessChannelSettings(getBaseState(), privateChannelId);
        expect(result).toBe(true);
    });

    it('should return false when user has banner permission but not manage channel settings permission', () => {
        setPermissionCheckResults({
            [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]: false,
            [Permissions.MANAGE_PUBLIC_CHANNEL_BANNER]: true,
            [Permissions.DELETE_PUBLIC_CHANNEL]: false,
        });
        const result = canAccessChannelSettings(getBaseState(), channelId);
        expect(result).toBe(false);
    });

    it('should return true when user has archive tab permission', () => {
        setPermissionCheckResults({
            [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]: false,
            [Permissions.MANAGE_PUBLIC_CHANNEL_BANNER]: false,
            [Permissions.DELETE_PUBLIC_CHANNEL]: true,
        });
        const result = canAccessChannelSettings(getBaseState(), channelId);
        expect(result).toBe(true);
    });

    it('should return false when user has no permissions', () => {
        const result = canAccessChannelSettings(getBaseState(), channelId);
        expect(result).toBe(false);
    });

    it('should return false for default channel with only archive permission', () => {
        setPermissionCheckResults({
            [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]: false,
            [Permissions.MANAGE_PUBLIC_CHANNEL_BANNER]: false,
            [Permissions.DELETE_PUBLIC_CHANNEL]: true, // This should be ignored for default channel
        });
        const result = canAccessChannelSettings(getBaseState(), defaultChannelId);
        expect(result).toBe(false);
    });

    describe('DM and GM channels with RestrictDMAndGMAutotranslation', () => {
        it('should return false when autotranslation is not enabled for DM', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'false';
            const result = canAccessChannelSettings(state, dmChannelId);
            expect(result).toBe(false);
        });

        it('should return false when autotranslation is not enabled for GM', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'false';
            const result = canAccessChannelSettings(state, gmChannelId);
            expect(result).toBe(false);
        });

        it('should return true for DM channel when RestrictDMAndGMAutotranslation is not enabled', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'true';
            const result = canAccessChannelSettings(state, dmChannelId);
            expect(result).toBe(true);
        });

        it('should return true for GM channel when RestrictDMAndGMAutotranslation is not enabled', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'true';
            const result = canAccessChannelSettings(state, gmChannelId);
            expect(result).toBe(true);
        });

        it('should return false for DM channel when RestrictDMAndGMAutotranslation is enabled', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'true';
            state.entities.general.config.RestrictDMAndGMAutotranslation = 'true';
            const result = canAccessChannelSettings(state, dmChannelId);
            expect(result).toBe(false);
        });

        it('should return false for GM channel when RestrictDMAndGMAutotranslation is enabled', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'true';
            state.entities.general.config.RestrictDMAndGMAutotranslation = 'true';
            const result = canAccessChannelSettings(state, gmChannelId);
            expect(result).toBe(false);
        });
    });

    describe('plugin-driven access', () => {
        it('returns true when a visible plugin tab exists and built-in public-channel permissions are all false', () => {
            const state = getBaseState();
            state.plugins.channelSettingsTabs = [createPluginTab(jest.fn(() => true))];

            expect(canAccessChannelSettings(state, channelId)).toBe(true);
        });

        it('returns true for a default channel when only a visible plugin tab exists', () => {
            const state = getBaseState();
            state.plugins.channelSettingsTabs = [createPluginTab(jest.fn(() => true))];

            expect(canAccessChannelSettings(state, defaultChannelId)).toBe(true);
        });

        it('returns true for a DM channel when built-in auto-translation access is false but a visible plugin tab exists', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'false';
            state.plugins.channelSettingsTabs = [createPluginTab(jest.fn(() => true))];

            expect(canAccessChannelSettings(state, dmChannelId)).toBe(true);
        });

        it('returns true for a GM channel when built-in auto-translation access is false but a visible plugin tab exists', () => {
            const state = getBaseState();
            state.entities.general.config.EnableAutoTranslation = 'false';
            state.plugins.channelSettingsTabs = [createPluginTab(jest.fn(() => true))];

            expect(canAccessChannelSettings(state, gmChannelId)).toBe(true);
        });

        it('returns false when plugin tabs are hidden and built-in access is absent', () => {
            const state = getBaseState();
            state.plugins.channelSettingsTabs = [createPluginTab(jest.fn(() => false))];

            expect(canAccessChannelSettings(state, channelId)).toBe(false);
        });
    });

    it('should return true when user has only shared channels permission', () => {
        const state = getBaseState();
        state.entities.general.config.ExperimentalSharedChannels = 'true';
        setPermissionCheckResults({
            [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]: false,
            [Permissions.MANAGE_PUBLIC_CHANNEL_BANNER]: false,
            [Permissions.DELETE_PUBLIC_CHANNEL]: false,
        });
        const haveISystemPermissionMock = require('mattermost-redux/selectors/entities/roles').haveISystemPermission as jest.Mock;
        haveISystemPermissionMock.mockImplementation((_state: GlobalState, {permission}: {permission: string}) =>
            permission === Permissions.MANAGE_SHARED_CHANNELS,
        );
        const result = canAccessChannelSettings(state, channelId);
        expect(result).toBe(true);
    });

    describe('access rules permission', () => {
        function getAbacState(enabled = true): GlobalState {
            const state = getBaseState();
            (state.entities as any).admin = {config: {AccessControlSettings: {EnableAttributeBasedAccessControl: enabled}}};
            return state;
        }

        it('should return true on manage_channel_access_rules alone so a self-denying policy stays fixable', () => {
            setPermissionCheckResults({[Permissions.MANAGE_CHANNEL_ACCESS_RULES]: true});

            expect(canAccessChannelSettings(getAbacState(), channelId)).toBe(true);
        });

        it('should return false when attribute based access control is disabled', () => {
            setPermissionCheckResults({[Permissions.MANAGE_CHANNEL_ACCESS_RULES]: true});

            expect(canAccessChannelSettings(getAbacState(false), channelId)).toBe(false);
        });

        it('should return false for channels that cannot carry a policy', () => {
            setPermissionCheckResults({[Permissions.MANAGE_CHANNEL_ACCESS_RULES]: true});

            expect(canAccessChannelSettings(getAbacState(), defaultChannelId)).toBe(false);
        });
    });
});
