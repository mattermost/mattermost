// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AccessControlSettings} from '@mattermost/types/config';

import TableEditor from 'components/admin_console/access_control/editors/table_editor/table_editor';
import {AVAILABLE_ROLES} from 'components/admin_console/permission_policies/roles';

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
});
