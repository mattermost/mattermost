// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlPolicyRule} from '@mattermost/types/access_control';

import {renderWithContext, screen, userEvent, within} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import TeamPermissionPolicies from './team_permission_policies';

const mockPush = jest.fn();
jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: mockPush}),
}));

jest.mock('actions/views/modals', () => ({
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));

const {openModal: mockOpenModal} = jest.requireMock('actions/views/modals');

describe('TeamPermissionPolicies', () => {
    const team = TestHelper.getTeamMock({id: 'team1', name: 'program-alpha', display_name: 'Program ALPHA'});

    const rules: AccessControlPolicyRule[] = [
        {actions: ['membership'], expression: 'user.attributes.clearance in ["Secret", "Public"]', metadata: {auto_add: ''}},
        {name: 'Admin posting', role: 'team_admin', actions: ['channel_write_access'], expression: 'true'},
        {name: 'Channel files', role: 'team_user', actions: ['upload_file_attachment', 'download_file_attachment'], expression: 'true'},
    ];

    const enabledState = {
        entities: {
            general: {
                config: {FeatureFlagPermissionPolicies: 'true', FeatureFlagTeamPermissionPolicies: 'true'},
            },
            teams: {
                myMembers: {team1: {team_id: 'team1', user_id: 'admin', roles: 'team_user'}},
            },
        },
    };

    beforeEach(() => {
        mockPush.mockClear();
        mockOpenModal.mockClear();
    });

    test('lists only the permission rules, with role and permission labels', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            enabledState,
        );

        expect(screen.getByText('Permission Policies')).toBeInTheDocument();
        expect(screen.getByText('These policies can restrict permissions for people in Program ALPHA. Manage them in Team Settings.')).toBeInTheDocument();

        const adminRow = screen.getByText('Admin posting').closest('.team-policy-list__row') as HTMLElement;
        expect(within(adminRow).getByText('Team administrators')).toBeInTheDocument();
        expect(within(adminRow).getByText('Channel Write Access')).toBeInTheDocument();

        const filesRow = screen.getByText('Channel files').closest('.team-policy-list__row') as HTMLElement;
        expect(within(filesRow).getByText('Members')).toBeInTheDocument();
        expect(within(filesRow).getByText('Upload Files, Download Files')).toBeInTheDocument();

        // The membership rule is not a permission policy.
        expect(document.querySelectorAll('.team-policy-list__row')).toHaveLength(2);
        expect(screen.queryByText(/clearance/)).not.toBeInTheDocument();
    });

    test('shows the empty text when the team has no permission rules', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={[rules[0]]}
            />,
            enabledState,
        );

        expect(screen.getByText('No permission policies found')).toBeInTheDocument();
    });

    test.each([
        ['the TeamPermissionPolicies flag is off', {FeatureFlagPermissionPolicies: 'true', FeatureFlagTeamPermissionPolicies: 'false'}],
        ['the PermissionPolicies flag is off', {FeatureFlagPermissionPolicies: 'false', FeatureFlagTeamPermissionPolicies: 'true'}],
    ])('renders nothing when %s', (_, config) => {
        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            {entities: {general: {config}}},
        );

        expect(container).toBeEmptyDOMElement();
    });

    test('renders no editing controls', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            enabledState,
        );

        expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
        expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
        expect(screen.queryByRole('menu')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('Policy actions menu')).not.toBeInTheDocument();
        expect(screen.getAllByRole('button').map((b) => b.textContent)).toEqual(['Open Team Settings']);
    });

    test('Open Team Settings goes to the team and opens Team Settings on the Permission Policies tab', async () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            enabledState,
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open Team Settings'}));

        expect(mockPush).toHaveBeenCalledWith('/program-alpha');
        expect(mockOpenModal).toHaveBeenCalledWith(expect.objectContaining({
            modalId: ModalIdentifiers.TEAM_SETTINGS,
            dialogProps: expect.objectContaining({isOpen: true, initialTab: 'permission_policies'}),
        }));
    });

    test('disables Open Team Settings with a tooltip for a system admin who is not a team member', async () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            {entities: {...enabledState.entities, teams: {myMembers: {}}}},
        );

        const button = screen.getByRole('button', {name: 'Open Team Settings'});
        expect(button).toBeDisabled();

        await userEvent.hover(button);
        expect(await screen.findByText('Join this team to manage its permission policies.')).toBeInTheDocument();

        await userEvent.click(button);
        expect(mockPush).not.toHaveBeenCalled();
        expect(mockOpenModal).not.toHaveBeenCalled();
    });
});
