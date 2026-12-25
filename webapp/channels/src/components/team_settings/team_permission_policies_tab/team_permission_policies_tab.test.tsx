// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';

import {getTeamAccessControlPolicy} from 'mattermost-redux/actions/access_control';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import TeamPermissionPoliciesTab from './team_permission_policies_tab';

jest.mock('mattermost-redux/actions/access_control', () => ({
    ...jest.requireActual('mattermost-redux/actions/access_control'),
    getTeamAccessControlPolicy: jest.fn(),
}));

const mockGetTeamPolicy = getTeamAccessControlPolicy as jest.MockedFunction<typeof getTeamAccessControlPolicy>;

const team = TestHelper.getTeamMock({id: 'team1', display_name: 'Program ALPHA'});

const membershipRule: AccessControlPolicyRule = {
    actions: ['membership'],
    expression: 'user.attributes.Program == "alpha"',
    metadata: {auto_add: 'always'},
};

function permissionRule(name: string, role = 'team_user', actions = ['channel_write_access']): AccessControlPolicyRule {
    return {name, role, actions, expression: 'user.attributes.Clearance == "Secret"'};
}

function teamPolicy(rules: AccessControlPolicyRule[], imports: string[] = []): AccessControlPolicy {
    return {id: team.id, name: team.display_name, type: 'team', version: 'v0.4', rules, imports};
}

function mockStoredPolicy(policy: AccessControlPolicy | null) {
    mockGetTeamPolicy.mockImplementation(() => (() => Promise.resolve({data: {policy, enforced: false}})) as never);
}

const baseState = {
    entities: {
        general: {
            config: {
                EnableAttributeBasedAccessControl: 'true',
                FeatureFlagPermissionPolicies: 'true',
                FeatureFlagTeamPermissionPolicies: 'true',
                FeatureFlagChannelPermissionActions: 'true',
                FeatureFlagPolicySimulation: 'true',
            },
        },
        users: {
            currentUserId: 'admin',
            profiles: {admin: TestHelper.getUserMock({id: 'admin', roles: 'system_user'})},
        },
    },
};

function renderTab() {
    return renderWithContext(<TeamPermissionPoliciesTab team={team}/>, baseState);
}

describe('components/team_settings/TeamPermissionPoliciesTab', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    describe('list', () => {
        test('shows only the permission rules, never the membership rule', async () => {
            mockStoredPolicy(teamPolicy([membershipRule, permissionRule('Channel posting'), permissionRule('Admin posting', 'team_admin')]));

            renderTab();

            expect(await screen.findByText('Channel posting')).toBeInTheDocument();
            expect(screen.getByText('Admin posting')).toBeInTheDocument();
            expect(screen.getByText('Team administrators')).toBeInTheDocument();
            expect(screen.getAllByText('Channel Write Access')).toHaveLength(2);
            expect(screen.queryByText(/Program == "alpha"/)).not.toBeInTheDocument();
            expect(screen.getByText('1 - 2 of 2')).toBeInTheDocument();
        });

        test('shows the team description with the team name and the heading', async () => {
            mockStoredPolicy(null);

            renderTab();

            expect(await screen.findByText('These policies can restrict permissions across all channels in Program ALPHA. They can\'t grant permissions.')).toBeInTheDocument();
            expect(screen.getByRole('heading', {name: 'Permission Policies'})).toBeInTheDocument();
        });

        test('shows "No permission policies found" for a team with only a membership rule', async () => {
            mockStoredPolicy(teamPolicy([membershipRule]));

            renderTab();

            expect(await screen.findByText('No permission policies found')).toBeInTheDocument();
        });

        test('shows the load error when the team policy fails to load', async () => {
            mockGetTeamPolicy.mockImplementation(() => (() => Promise.resolve({error: {message: 'boom'}})) as never);

            renderTab();

            expect(await screen.findByText('Something went wrong. Try again')).toBeInTheDocument();
        });

        test('searches by name', async () => {
            mockStoredPolicy(teamPolicy([permissionRule('Channel posting'), permissionRule('Uploads', 'team_user', ['upload_file_attachment'])]));

            renderTab();
            await screen.findByText('Uploads');

            await userEvent.type(screen.getByRole('textbox'), 'upload');

            await waitFor(() => expect(screen.queryByText('Channel posting')).not.toBeInTheDocument());
            expect(screen.getByText('Uploads')).toBeInTheDocument();
            expect(screen.getByText('1 - 1 of 1')).toBeInTheDocument();
        });

        test('pages ten rules at a time', async () => {
            const rules = Array.from({length: 12}, (_, i) => permissionRule(`Rule ${String(i + 1).padStart(2, '0')}`));
            mockStoredPolicy(teamPolicy(rules));

            renderTab();
            await screen.findByText('Rule 01');
            expect(screen.getByText('1 - 10 of 12')).toBeInTheDocument();
            expect(screen.queryByText('Rule 11')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: /next page/i}));

            expect(await screen.findByText('Rule 11')).toBeInTheDocument();
            expect(screen.getByText('Rule 12')).toBeInTheDocument();
            expect(screen.getByText('11 - 12 of 12')).toBeInTheDocument();
            expect(screen.queryByText('Rule 01')).not.toBeInTheDocument();
        });
    });
});
