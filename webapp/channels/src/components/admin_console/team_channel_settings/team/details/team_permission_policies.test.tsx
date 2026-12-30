// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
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

jest.mock('mattermost-redux/actions/access_control', () => ({
    getTeamAccessControlPolicy: jest.fn(),
    validateExpressionAgainstRequester: jest.fn(),
}));

const {openModal: mockOpenModal} = jest.requireMock('actions/views/modals');
const {
    getTeamAccessControlPolicy: mockGetTeamPolicy,
    validateExpressionAgainstRequester: mockValidate,
} = jest.requireMock('mattermost-redux/actions/access_control');

describe('TeamPermissionPolicies', () => {
    const team = TestHelper.getTeamMock({id: 'team1', name: 'program-alpha', display_name: 'Program ALPHA', allow_open_invite: false});

    const membershipRule: AccessControlPolicyRule = {actions: ['membership'], expression: 'user.attributes.clearance == "Secret"', metadata: {auto_add: ''}};
    const rules: AccessControlPolicyRule[] = [
        membershipRule,
        {name: 'Admin posting', role: 'team_admin', actions: ['channel_write_access'], expression: 'true'},
        {name: 'Channel files', role: 'team_user', actions: ['upload_file_attachment', 'download_file_attachment'], expression: 'true'},
    ];

    const parent = {id: 'parent1', type: 'parent', rules: [{actions: ['membership'], expression: 'user.attributes.program == "Alpha"'}]} as AccessControlPolicy;

    const config = {
        FeatureFlagPermissionPolicies: 'true',
        FeatureFlagTeamPermissionPolicies: 'true',
        FeatureFlagTeamMembershipAccessControl: 'true',
    };

    const member = {team1: {team_id: 'team1', user_id: 'admin', roles: 'team_user'}};

    function state(myMembers: Record<string, unknown> = member, generalConfig: Record<string, string> = config) {
        return {
            entities: {
                admin: {config: {AccessControlSettings: {EnableAttributeBasedAccessControl: true}}},
                general: {config: generalConfig},
                teams: {myMembers},
            },
        } as unknown as Parameters<typeof renderWithContext>[1];
    }

    function mockTeamPolicy(policy: Partial<AccessControlPolicy> | null, parentPolicies: AccessControlPolicy[] = []) {
        mockGetTeamPolicy.mockReturnValue(() => Promise.resolve({data: {policy, parent_policies: parentPolicies}}));
    }

    function mockRequesterMatches(matches: boolean) {
        mockValidate.mockReturnValue(() => Promise.resolve({data: {requester_matches: matches}}));
    }

    // Lets the pending policy check finish, so a hidden section is not just not shown yet.
    const settle = () => act(() => new Promise((resolve) => setTimeout(resolve, 0)));

    beforeEach(() => {
        mockPush.mockClear();
        mockOpenModal.mockClear();
        mockGetTeamPolicy.mockReset();
        mockValidate.mockReset();
    });

    test('lists only the permission rules, with role and permission labels', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state(),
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
                rules={[membershipRule]}
            />,
            state(),
        );

        expect(screen.getByText('No permission policies found')).toBeInTheDocument();
    });

    test.each([
        ['the TeamPermissionPolicies flag is off', {...config, FeatureFlagTeamPermissionPolicies: 'false'}],
        ['the PermissionPolicies flag is off', {...config, FeatureFlagPermissionPolicies: 'false'}],
        ['team membership access control is off', {...config, FeatureFlagTeamMembershipAccessControl: 'false'}],
    ])('renders nothing when %s', (_, generalConfig) => {
        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state(member, generalConfig),
        );

        expect(container).toBeEmptyDOMElement();
    });

    test('renders nothing, and asks nothing, until the team has loaded', () => {
        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={{display_name: '', id: ''} as typeof team}
                rules={[]}
            />,
            state({}),
        );

        expect(container).toBeEmptyDOMElement();
        expect(mockGetTeamPolicy).not.toHaveBeenCalled();
    });

    test('Open Team Settings goes to the team and opens Team Settings on the Permission Policies tab for that team', async () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state(),
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open Team Settings'}));

        expect(mockPush).toHaveBeenCalledWith('/program-alpha');
        expect(mockOpenModal).toHaveBeenCalledWith(expect.objectContaining({
            modalId: ModalIdentifiers.TEAM_SETTINGS,
            dialogProps: {isOpen: true, initialTab: 'permission_policies', initialPermissionPolicy: undefined, forTeamId: 'team1'},
        }));
    });

    test('a policy row\'s edit button opens that policy in Team Settings', async () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state(),
        );

        await userEvent.click(screen.getByRole('button', {name: 'Edit Channel files'}));

        expect(mockPush).toHaveBeenCalledWith('/program-alpha');
        expect(mockOpenModal).toHaveBeenCalledWith(expect.objectContaining({
            dialogProps: expect.objectContaining({initialTab: 'permission_policies', initialPermissionPolicy: 'Channel files', forTeamId: 'team1'}),
        }));
    });

    test('a team member sees the section without a membership policy check', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state(),
        );

        expect(screen.getByRole('button', {name: 'Open Team Settings'})).toBeEnabled();
        expect(mockGetTeamPolicy).not.toHaveBeenCalled();
    });

    test('a non-member sees the section of a public team, which admits anyone', () => {
        renderWithContext(
            <TeamPermissionPolicies
                team={{...team, allow_open_invite: true}}
                rules={rules}
            />,
            state({}),
        );

        expect(screen.getByRole('button', {name: 'Open Team Settings'})).toBeEnabled();
        expect(mockGetTeamPolicy).not.toHaveBeenCalled();
    });

    test('a non-member sees the section of a private team without a membership policy', async () => {
        mockTeamPolicy({id: 'team1', rules: rules.slice(1), imports: []});

        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules.slice(1)}
            />,
            state({}),
        );

        expect(await screen.findByRole('button', {name: 'Open Team Settings'})).toBeEnabled();
        expect(mockValidate).not.toHaveBeenCalled();
    });

    test('a non-member who meets the private team\'s membership policy, with its imports, sees the section', async () => {
        mockTeamPolicy({id: 'team1', rules, imports: ['parent1']}, [parent]);
        mockRequesterMatches(true);

        renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state({}),
        );

        expect(await screen.findByRole('button', {name: 'Open Team Settings'})).toBeEnabled();
        expect(mockValidate).toHaveBeenCalledWith(expect.stringContaining('user.attributes.clearance == "Secret"'), undefined, 'team1');
        expect(mockValidate).toHaveBeenCalledWith(expect.stringContaining('user.attributes.program == "Alpha"'), undefined, 'team1');
    });

    test('a non-member who fails the private team\'s membership policy sees nothing', async () => {
        mockTeamPolicy({id: 'team1', rules, imports: []});
        mockRequesterMatches(false);

        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state({}),
        );

        await waitFor(() => expect(mockValidate).toHaveBeenCalled());
        await settle();
        expect(container).toBeEmptyDOMElement();
    });

    test('a non-member sees nothing when an imported policy can\'t be read', async () => {
        mockTeamPolicy({id: 'team1', rules, imports: ['parent1']}, []);

        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state({}),
        );

        await waitFor(() => expect(mockGetTeamPolicy).toHaveBeenCalled());
        await settle();
        expect(mockValidate).not.toHaveBeenCalled();
        expect(container).toBeEmptyDOMElement();
    });

    test('a non-member sees nothing when the membership policy check fails', async () => {
        mockTeamPolicy({id: 'team1', rules, imports: []});
        mockValidate.mockReturnValue(() => Promise.resolve({error: {message: 'boom'}}));

        const {container} = renderWithContext(
            <TeamPermissionPolicies
                team={team}
                rules={rules}
            />,
            state({}),
        );

        await waitFor(() => expect(mockValidate).toHaveBeenCalled());
        await settle();
        expect(container).toBeEmptyDOMElement();
    });
});
