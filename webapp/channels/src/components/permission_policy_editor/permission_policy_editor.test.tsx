// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlSettings} from '@mattermost/types/config';

import TableEditor from 'components/admin_console/access_control/editors/table_editor/table_editor';
import {AVAILABLE_ROLES, TEAM_ROLES} from 'components/admin_console/permission_policies/roles';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import PermissionPolicyEditor, {type PermissionPolicyEditorProps} from './permission_policy_editor';

jest.mock('utils/browser_history', () => ({
    getHistory: () => ({push: jest.fn()}),
}));

jest.mock('hooks/useEnabledSessionAttributeFields', () => ({
    useEnabledSessionAttributeFields: jest.fn(() => []),
}));

// The real TableEditor parses CEL through an async action; the real CELEditor boots Monaco.
jest.mock('components/admin_console/access_control/editors/table_editor/table_editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'table-editor'}));
});

jest.mock('components/admin_console/access_control/editors/cel_editor/editor', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'cel-editor'}));
});

jest.mock('components/admin_console/access_control/modals/simulate_access/simulate_access_modal', () => {
    const reactLib = require('react');
    return jest.fn(() => reactLib.createElement('div', {'data-testid': 'simulate-modal'}));
});

jest.mock('hooks/useChannelAccessControlActions', () => ({
    useChannelAccessControlActions: jest.fn(),
}));

const MockedTableEditor = TableEditor as jest.MockedFunction<typeof TableEditor>;
const mockUseChannelAccessControlActions = useChannelAccessControlActions as jest.MockedFunction<typeof useChannelAccessControlActions>;

const E = 'user.attributes.teams == "engineering"';

const accessControlSettings: AccessControlSettings = {
    EnableAttributeBasedAccessControl: true,
    EnableUserManagedAttributes: false,
    EnableChannelPolicyIndicators: true,
    TrustProxyDeviceIdentityHeader: false,
    EnforceDeviceIDConsistency: false,
    EnableAccessControlAuditLogging: false,
    SyncJobIntervalSeconds: 3600,
    AttributeRefreshIntervalSeconds: 30,
};

const flagsOnState = {
    entities: {
        general: {
            config: {
                FeatureFlagPermissionPolicies: 'true',
                FeatureFlagChannelPermissionActions: 'true',
                FeatureFlagPolicySimulation: 'true',
            },
        },
    },
};

describe('components/permission_policy_editor/PermissionPolicyEditor', () => {
    const onSave = jest.fn();
    const onDelete = jest.fn();
    const onDeleted = jest.fn();
    const onBack = jest.fn();
    const onDirtyChange = jest.fn();

    const systemProps = (): PermissionPolicyEditorProps => ({
        ownerScope: {type: 'system'},
        roles: AVAILABLE_ROLES,
        accessControlSettings,
        sessionAttributesEnabled: false,
        onSave,
        onDelete,
        onDeleted,
        onBack,
        onDirtyChange,
    });

    const lastTableProps = () => MockedTableEditor.mock.calls[MockedTableEditor.mock.calls.length - 1][0];
    const editTable = (value: string) => act(() => lastTableProps().onChange(value));
    const clickSave = () => userEvent.click(screen.getByTestId('saveSetting'));

    beforeEach(() => {
        onSave.mockResolvedValue({data: true});
        onDelete.mockResolvedValue({data: true});
        mockUseChannelAccessControlActions.mockReturnValue({
            getAccessControlFields: jest.fn().mockResolvedValue({data: [{id: 'u1', name: 'teams', attrs: {ldap: 'teams'}}]}),
            getVisualAST: jest.fn(),
            searchUsers: jest.fn(),
            getChannelPolicy: jest.fn(),
            saveChannelPolicy: jest.fn(),
            deleteChannelPolicy: jest.fn(),
            getChannelMembers: jest.fn(),
            createJob: jest.fn(),
            createAccessControlSyncJob: jest.fn(),
            validateExpressionAgainstRequester: jest.fn(),
            simulatePolicyForUsers: jest.fn(),
            updateAccessControlPoliciesActive: jest.fn(),
        } as unknown as ReturnType<typeof useChannelAccessControlActions>);
    });

    afterEach(() => {
        jest.clearAllMocks();
    });

    describe('persistence is the caller\'s job', () => {
        test('passes the edited rule to onSave, then clears the dirty state and leaves', async () => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...systemProps()}
                    policyId='policy1'
                    initialRule={{name: 'Policy 1', role: 'system_bot', expression: E, actions: ['download_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(`${E} && user.attributes.teams != "sales"`);
            expect(onDirtyChange).toHaveBeenLastCalledWith(true);

            await clickSave();

            await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
            expect(onSave).toHaveBeenCalledWith({
                name: 'Policy 1',
                role: 'system_bot',
                expression: `${E} && user.attributes.teams != "sales"`,
                actions: ['download_file_attachment'],
            });
            await waitFor(() => expect(onBack).toHaveBeenCalledTimes(1));
            expect(onDirtyChange).toHaveBeenLastCalledWith(false);
        });

        test('shows an onSave error in the save bar and stays open', async () => {
            onSave.mockResolvedValue({error: {message: 'Invalid expression'}});
            renderWithContext(
                <PermissionPolicyEditor
                    {...systemProps()}
                    initialRule={{name: 'Policy 1', role: 'system_user', expression: E, actions: ['download_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(E);

            await clickSave();

            expect(await screen.findByText(/There are errors in the form above: Invalid expression/)).toBeInTheDocument();
            expect(onBack).not.toHaveBeenCalled();
        });

        test('maps the duplicate-name server error to the name-exists message', async () => {
            onSave.mockResolvedValue({error: {message: 'exists', server_error_id: 'app.pap.save_policy.name_exists.app_error'}});
            renderWithContext(
                <PermissionPolicyEditor
                    {...systemProps()}
                    initialRule={{name: 'Policy 1', role: 'system_user', expression: E, actions: ['download_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(E);

            await clickSave();

            expect(await screen.findByText(/A policy with this name already exists/)).toBeInTheDocument();
        });

        test('deletes through onDelete and calls onDeleted after the confirmation', async () => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...systemProps()}
                    policyId='policy1'
                    initialRule={{name: 'Policy 1', role: 'system_user', expression: E, actions: ['download_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');

            await userEvent.click(screen.getByRole('button', {name: 'Delete'}));
            expect(await screen.findByText('Confirm Policy Deletion')).toBeInTheDocument();
            await userEvent.click(screen.getByRole('button', {name: 'Delete Policy'}));

            await waitFor(() => expect(onDeleted).toHaveBeenCalledTimes(1));
            expect(onDelete).toHaveBeenCalledTimes(1);
            expect(onDirtyChange).toHaveBeenLastCalledWith(false);
        });

        test('a new rule has no delete section', async () => {
            renderWithContext(<PermissionPolicyEditor {...systemProps()}/>, flagsOnState);
            await screen.findByTestId('table-editor');

            expect(screen.queryByText('Delete policy')).not.toBeInTheDocument();
        });
    });

    describe('team scope', () => {
        const teamProps = (): PermissionPolicyEditorProps => ({
            ...systemProps(),
            ownerScope: {type: 'team', teamId: 'team1', teamName: 'Engineering'},
            roles: TEAM_ROLES,
        });

        const ALL_ACTIONS = [
            'download_file_attachment',
            'upload_file_attachment',
            'channel_read_access',
            'channel_write_access',
            'channel_management_access',
            'create_burn_on_read_post',
        ];

        const openAddPermissionMenu = async () => {
            await userEvent.click(document.getElementById('pp-add-permission-btn')!);
            return document.getElementById('pp-add-permission-menu')!;
        };

        const offeredActions = (menu: HTMLElement) => Array.from(menu.querySelectorAll('[id^="pp-add-permission-"]')).
            map((el) => el.id.replace('pp-add-permission-', ''));

        test('shows the team roles with their descriptions, the team texts and never the override texts', async () => {
            renderWithContext(<PermissionPolicyEditor {...teamProps()}/>, flagsOnState);
            await screen.findByTestId('table-editor');

            expect(screen.getByText('Select a role from the predefined list of team roles')).toBeInTheDocument();
            expect(screen.getByText('People who don\'t meet the conditions lose these permissions. A policy can\'t grant a permission that the scheme doesn\'t allow.')).toBeInTheDocument();
            expect(screen.getByText('System and team permission schemes are checked first. System, team and channel policies can only restrict what the schemes allow.')).toBeInTheDocument();
            expect(document.querySelector('#pp-role-selector-btn')!.textContent).toContain('Members');

            await userEvent.click(document.querySelector('#pp-role-selector-btn')!);
            const options = Array.from(document.querySelectorAll('[id^="pp-role-option-"]')).map((el) => el.id.replace('pp-role-option-', ''));
            expect(options).toEqual(['team_user', 'team_admin', 'team_guest', 'system_bot']);
            expect(screen.getByText('Applies to regular members, including bot accounts. Team administrators and bot accounts fall back to this rule if no role specific policy with the same permission exists')).toBeInTheDocument();
            expect(screen.getByText('Team administrators')).toBeInTheDocument();
            expect(screen.getByText('Applies only to team administrators')).toBeInTheDocument();
            expect(screen.getByText('Guest users')).toBeInTheDocument();
            expect(screen.getByText('Applies only to guest users')).toBeInTheDocument();
            expect(screen.getByText('Bot accounts')).toBeInTheDocument();
            expect(screen.getByText('Applies only to bot accounts')).toBeInTheDocument();

            expect(screen.queryByText(/override/)).not.toBeInTheDocument();
            expect(screen.queryByText(/system roles/)).not.toBeInTheDocument();
            expect(screen.queryByText(/Permissions evaluation order/)).not.toBeInTheDocument();
        });

        test('the system scope keeps the System Console texts', async () => {
            renderWithContext(<PermissionPolicyEditor {...systemProps()}/>, flagsOnState);
            await screen.findByTestId('table-editor');

            expect(screen.getByText('Select a role from the predefined list of system roles')).toBeInTheDocument();
            expect(screen.getByText('These permissions override the default system permission scheme when policy conditions are met')).toBeInTheDocument();
            expect(screen.getByText(/Permissions evaluation order/)).toBeInTheDocument();
            expect(screen.queryByText(/System and team permission schemes are checked first/)).not.toBeInTheDocument();
        });

        test.each([
            ['no name', {name: '', role: 'team_user', expression: E, actions: ['upload_file_attachment']}, 'Please add a name to the policy'],
            ['no expression', {name: 'R', role: 'team_user', expression: '  ', actions: ['upload_file_attachment']}, 'Please add an expression to the policy'],
            ['a system role', {name: 'R', role: 'system_user', expression: E, actions: ['upload_file_attachment']}, 'Please select a role'],
            ['no permission', {name: 'R', role: 'team_user', expression: E, actions: []}, 'Please select at least one permission'],
        ])('blocks save with %s', async (_, initialRule, message) => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={initialRule}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(initialRule.expression);

            await clickSave();

            expect(await screen.findByText(new RegExp(message))).toBeInTheDocument();
            expect(onSave).not.toHaveBeenCalled();
        });

        test('checks the role against the roles it is given: a team role saves', async () => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={{name: 'Admins upload', role: 'team_admin', expression: E, actions: ['upload_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(E);

            await clickSave();

            await waitFor(() => expect(onSave).toHaveBeenCalledWith({name: 'Admins upload', role: 'team_admin', expression: E, actions: ['upload_file_attachment']}));
        });

        test('true is a valid expression', async () => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={{name: 'Always', role: 'team_user', expression: '', actions: ['upload_file_attachment']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable('true');

            await clickSave();

            await waitFor(() => expect(onSave).toHaveBeenCalledWith({name: 'Always', role: 'team_user', expression: 'true', actions: ['upload_file_attachment']}));
        });

        test.each(['team_user', 'team_admin', 'team_guest', 'system_bot'])('offers exactly the six channel permission actions to %s', async (role) => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={{name: 'R', role, expression: E, actions: []}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');

            const menu = await openAddPermissionMenu();

            expect(offeredActions(menu)).toEqual(ALL_ACTIONS);
        });

        test('offers the channel actions only while ChannelPermissionActions is on', async () => {
            const flagOffState = {entities: {general: {config: {FeatureFlagPermissionPolicies: 'true'}}}};
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={{name: 'R', role: 'system_bot', expression: E, actions: []}}
                />,
                flagOffState,
            );
            await screen.findByTestId('table-editor');

            const menu = await openAddPermissionMenu();

            expect(offeredActions(menu)).toEqual(['download_file_attachment', 'upload_file_attachment', 'create_burn_on_read_post']);
        });

        test('confirms a Channel Read Access save with the team sentence, then saves', async () => {
            renderWithContext(
                <PermissionPolicyEditor
                    {...teamProps()}
                    initialRule={{name: 'Read', role: 'team_user', expression: E, actions: ['channel_read_access']}}
                />,
                flagsOnState,
            );
            await screen.findByTestId('table-editor');
            await editTable(E);

            await clickSave();

            expect(await screen.findByText('This policy controls Channel Read Access across every channel in Engineering.')).toBeInTheDocument();
            expect(screen.queryByText(/workspace/)).not.toBeInTheDocument();
            expect(onSave).not.toHaveBeenCalled();

            await userEvent.click(screen.getByRole('button', {name: 'Save policy'}));

            await waitFor(() => expect(onSave).toHaveBeenCalledTimes(1));
        });

        test('sends the team ID with its access control requests; the system scope sends none', async () => {
            renderWithContext(<PermissionPolicyEditor {...teamProps()}/>, flagsOnState);
            await screen.findByTestId('table-editor');
            expect(mockUseChannelAccessControlActions).toHaveBeenLastCalledWith(undefined, 'team1');

            mockUseChannelAccessControlActions.mockClear();
            renderWithContext(<PermissionPolicyEditor {...systemProps()}/>, flagsOnState);
            await screen.findAllByTestId('table-editor');
            expect(mockUseChannelAccessControlActions).toHaveBeenLastCalledWith(undefined, undefined);
        });

        test('Cancel calls onBack', async () => {
            renderWithContext(<PermissionPolicyEditor {...teamProps()}/>, flagsOnState);
            await screen.findByTestId('table-editor');

            await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));

            expect(onBack).toHaveBeenCalledTimes(1);
        });
    });
});
