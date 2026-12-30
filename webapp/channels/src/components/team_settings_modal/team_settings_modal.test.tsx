// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Permissions} from 'mattermost-redux/constants';

import TeamSettingsModal from 'components/team_settings_modal/team_settings_modal';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

// Passes through to the real tabs, recording the props the modal hands them.
jest.mock('components/team_settings', () => {
    const reactLib = require('react');
    const actual = jest.requireActual('components/team_settings');
    return {
        __esModule: true,
        default: jest.fn((props) => reactLib.createElement(actual.default, props)),
    };
});

const MockedTeamSettings = jest.requireMock('components/team_settings').default as jest.Mock;
const lastTeamSettingsProps = () => MockedTeamSettings.mock.calls[MockedTeamSettings.mock.calls.length - 1][0];

// Mock Redux actions
jest.mock('mattermost-redux/actions/teams', () => ({
    patchTeam: jest.fn(() => async () => ({data: {}, error: null})),
    getTeam: jest.fn(() => async () => ({data: {}, error: null})),
    removeTeamIcon: jest.fn(() => async () => ({data: {}, error: null})),
    setTeamIcon: jest.fn(() => async () => ({data: {}, error: null})),
}));

describe('components/team_settings_modal', () => {
    const baseProps = {
        isOpen: true,
        onExited: jest.fn(),
    };

    const baseState = {
        entities: {
            teams: {
                currentTeamId: 'team-id',
                teams: {
                    'team-id': {
                        id: 'team-id',
                        display_name: 'Team Name',
                        description: 'Team Description',
                        name: 'team-name',
                    },
                },
                myMembers: {
                    'team-id': {
                        team_id: 'team-id',
                        user_id: 'user-id',
                        roles: 'team_user',
                    },
                },
            },
            roles: {
                roles: {
                    team_user: {
                        permissions: [Permissions.INVITE_USER],
                    },
                },
            },
            users: {
                currentUserId: 'user-id',
                profiles: {
                    'user-id': {
                        id: 'user-id',
                        roles: 'team_user',
                    },
                },
            },
        },
    };

    test('should hide the modal when the close button is clicked', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );
        const modal = screen.getByRole('dialog', {name: 'Team Settings'});
        expect(modal).toBeInTheDocument();
        const closeButton = screen.getByLabelText('Close');
        await userEvent.click(closeButton);

        await waitFor(() => {
            expect(baseProps.onExited).toHaveBeenCalled();
        });
    });

    test('should display access tab when can invite users', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );
        const infoButton = screen.getByRole('tab', {name: 'info'});
        expect(infoButton).toBeDefined();
        const accessButton = screen.getByRole('tab', {name: 'access'});
        expect(accessButton).toBeDefined();
    });

    test('should not display access tab when can not invite users', async () => {
        const stateWithoutPermission = {
            ...baseState,
            entities: {
                ...baseState.entities,
                roles: {
                    roles: {
                        team_user: {
                            permissions: [],
                        },
                    },
                },
            },
        };

        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            stateWithoutPermission,
        );
        const tabs = screen.getAllByRole('tab');
        expect(tabs.length).toEqual(1);
        const infoButton = screen.getByRole('tab', {name: 'info'});
        expect(infoButton).toBeDefined();
    });

    test('should warn on first close attempt with unsaved changes and stay open', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );

        const modal = screen.getByRole('dialog', {name: 'Team Settings'});
        expect(modal).toBeInTheDocument();

        // Create unsaved changes by modifying team name
        const nameInput = screen.getByDisplayValue('Team Name');
        await userEvent.clear(nameInput);
        await userEvent.type(nameInput, 'Modified Team Name');

        // Attempt to close modal with unsaved changes
        const closeButton = screen.getByLabelText('Close');
        await userEvent.click(closeButton);

        // Verify modal remains open
        expect(modal).toBeInTheDocument();
        expect(modal).toBeVisible();

        // Verify warning message is displayed
        expect(screen.getByText('You have unsaved changes')).toBeInTheDocument();

        // Verify close was prevented
        expect(baseProps.onExited).not.toHaveBeenCalled();
    });

    test('should allow close on second attempt with unsaved changes (warn-once behavior)', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );

        // Create unsaved changes
        const nameInput = screen.getByDisplayValue('Team Name');
        await userEvent.clear(nameInput);
        await userEvent.type(nameInput, 'Modified Team Name');

        const closeButton = screen.getByLabelText('Close');

        // First close attempt triggers warning
        await userEvent.click(closeButton);

        // Verify warning is displayed
        expect(screen.getByText('You have unsaved changes')).toBeInTheDocument();

        // Second close attempt closes modal
        await userEvent.click(closeButton);

        // Verify modal closes successfully
        await waitFor(() => {
            expect(baseProps.onExited).toHaveBeenCalled();
        });
    });

    test('should close modal normally when no unsaved changes', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );

        const modal = screen.getByRole('dialog', {name: 'Team Settings'});
        expect(modal).toBeInTheDocument();

        // Close modal with no unsaved changes
        const closeButton = screen.getByLabelText('Close');
        await userEvent.click(closeButton);

        // Verify modal closes normally
        await waitFor(() => {
            expect(baseProps.onExited).toHaveBeenCalled();
        });
    });

    test('should reset warning state when changes are saved', async () => {
        renderWithContext(
            <TeamSettingsModal
                {...baseProps}
            />,
            baseState,
        );

        // Create unsaved changes
        const nameInput = screen.getByDisplayValue('Team Name');
        await userEvent.clear(nameInput);
        await userEvent.type(nameInput, 'Modified Team Name');

        // Save changes immediately (without triggering warning first)
        const saveButton = screen.getByText('Save');
        await userEvent.click(saveButton);

        // Wait for save to complete and "Settings saved" message
        await waitFor(() => {
            expect(screen.getByText('Settings saved')).toBeInTheDocument();
        });

        // After saving, close modal - should work immediately (single click)
        const closeButton = screen.getByLabelText('Close');
        await userEvent.click(closeButton);

        // Verify modal closes successfully without warning
        await waitFor(() => {
            expect(baseProps.onExited).toHaveBeenCalled();
        });
    });

    describe('Permission Policies tab', () => {
        const gatesOn = {
            config: {FeatureFlagPermissionPolicies: 'true', FeatureFlagTeamPermissionPolicies: 'true', FeatureFlagTeamMembershipAccessControl: 'true', EnableAttributeBasedAccessControl: 'true'},
            license: {IsLicensed: 'true', SkuShortName: 'advanced'},
            permissions: [Permissions.INVITE_USER, Permissions.MANAGE_TEAM_ACCESS_RULES],
        };

        function stateWith({config, license, permissions}: typeof gatesOn) {
            return {
                entities: {
                    ...baseState.entities,
                    general: {config, license},
                    roles: {roles: {team_user: {permissions}}},
                },
            };
        }

        test('shows the tab last, after Channel Membership, when every gate is on', () => {
            renderWithContext(<TeamSettingsModal {...baseProps}/>, stateWith(gatesOn));

            expect(screen.getAllByRole('tab').map((tab) => tab.getAttribute('aria-label'))).toEqual([
                'info',
                'access',
                'team membership',
                'channel membership',
                'permission policies',
            ]);
        });

        test.each([
            ['the TeamPermissionPolicies flag is off', {...gatesOn, config: {...gatesOn.config, FeatureFlagTeamPermissionPolicies: 'false'}}],
            ['the PermissionPolicies flag is off', {...gatesOn, config: {...gatesOn.config, FeatureFlagPermissionPolicies: 'false'}}],
            ['ABAC is disabled', {...gatesOn, config: {...gatesOn.config, EnableAttributeBasedAccessControl: 'false'}}],
            ['team membership access control is off', {...gatesOn, config: {...gatesOn.config, FeatureFlagTeamMembershipAccessControl: 'false'}}],
            ['the licence is below Enterprise Advanced', {...gatesOn, license: {IsLicensed: 'true', SkuShortName: 'enterprise'}}],
            ['the viewer lacks manage_team_access_rules', {...gatesOn, permissions: [Permissions.INVITE_USER]}],
        ])('hides the tab when %s', (_, gates) => {
            renderWithContext(<TeamSettingsModal {...baseProps}/>, stateWith(gates));

            expect(screen.getByRole('tab', {name: 'info'})).toBeInTheDocument();
            expect(screen.queryByRole('tab', {name: 'permission policies'})).not.toBeInTheDocument();
        });

        test('opens on the tab named by initialTab', () => {
            renderWithContext(
                <TeamSettingsModal
                    {...baseProps}
                    initialTab='permission_policies'
                />,
                stateWith(gatesOn),
            );

            expect(screen.getByRole('tab', {name: 'permission policies'})).toHaveAttribute('aria-selected', 'true');
            expect(screen.getByRole('tab', {name: 'info'})).toHaveAttribute('aria-selected', 'false');
        });

        test.each([
            ['an unknown tab', 'no_such_tab', gatesOn],
            ['a hidden tab', 'permission_policies', {...gatesOn, config: {...gatesOn.config, FeatureFlagTeamPermissionPolicies: 'false'}}],
        ])('falls back to Info when initialTab names %s', (_, initialTab, gates) => {
            renderWithContext(
                <TeamSettingsModal
                    {...baseProps}
                    initialTab={initialTab}
                />,
                stateWith(gates),
            );

            expect(screen.getByRole('tab', {name: 'info'})).toHaveAttribute('aria-selected', 'true');
        });

        test('hands the policy named by initialPermissionPolicy to the tab, until another tab is chosen', async () => {
            renderWithContext(
                <TeamSettingsModal
                    {...baseProps}
                    initialTab='permission_policies'
                    initialPermissionPolicy='Admin posting'
                />,
                stateWith(gatesOn),
            );

            expect(lastTeamSettingsProps()).toEqual(expect.objectContaining({activeTab: 'permission_policies', initialPermissionPolicy: 'Admin posting'}));

            await userEvent.click(screen.getByRole('tab', {name: 'info'}));
            await userEvent.click(screen.getByRole('tab', {name: 'permission policies'}));

            expect(lastTeamSettingsProps()).toEqual(expect.objectContaining({activeTab: 'permission_policies', initialPermissionPolicy: undefined}));
        });

        test('stays hidden until the team named by forTeamId is the current team', () => {
            const {unmount} = renderWithContext(
                <TeamSettingsModal
                    {...baseProps}
                    forTeamId='other-team-id'
                />,
                stateWith(gatesOn),
            );
            expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
            unmount();

            renderWithContext(
                <TeamSettingsModal
                    {...baseProps}
                    forTeamId='team-id'
                />,
                stateWith(gatesOn),
            );
            expect(screen.getByRole('dialog')).toBeInTheDocument();
        });

        test('shows the tab to a system admin without the team permission', () => {
            const state = stateWith({...gatesOn, permissions: []});
            state.entities.users = {
                currentUserId: 'user-id',
                profiles: {'user-id': {id: 'user-id', roles: 'system_admin system_user'}},
            } as typeof state.entities.users;
            state.entities.roles = {roles: {
                team_user: {permissions: []},
                system_admin: {permissions: [Permissions.MANAGE_SYSTEM]},
            }} as unknown as typeof state.entities.roles;

            renderWithContext(<TeamSettingsModal {...baseProps}/>, state);

            expect(screen.getByRole('tab', {name: 'permission policies'})).toBeInTheDocument();
        });
    });
});
