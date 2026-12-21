// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {PluginV2ApprovalStatus} from '@mattermost/types/plugins';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import PluginApprovals from './plugin_approvals';

jest.mock('mattermost-redux/client', () => ({
    Client4: {
        getPluginV2Approvals: jest.fn(),
        approvePluginV2Permissions: jest.fn(),
        revokePluginV2Permissions: jest.fn(),
    },
}));

const mockedClient4 = jest.mocked(Client4);

const privilegedWarningText = 'WARNING: This plugin is privileged and can read and write all Core database tables. Explicit administrator acknowledgement is required before installation.';

const sampleApprovals: PluginV2ApprovalStatus[] = [
    {
        plugin_id: 'com.example.elevated',
        name: 'Elevated Plugin',
        version: '1.2.0',
        installed: true,
        active: false,
        risk_tier: 'elevated',
        permissions_sha256: '1'.repeat(64),
        database_tier: 'own_tables',
        isolation_level: 'isolated',
        scopes: ['posts:write', 'lifecycle:register'],
        privileged: false,
        approval_state: 'pending',
        allowed: false,
        requires_reapproval: true,
        revoked: false,
        privileged_acknowledged: false,
    },
    {
        plugin_id: 'com.example.privileged',
        name: 'Privileged Plugin',
        version: '2.0.0',
        installed: true,
        active: false,
        risk_tier: 'critical',
        permissions_sha256: '2'.repeat(64),
        database_tier: 'privileged',
        isolation_level: 'shared',
        scopes: ['db:privileged', 'lifecycle:register'],
        privileged: true,
        privileged_warning: privilegedWarningText,
        approval_state: 'pending',
        allowed: false,
        requires_reapproval: true,
        revoked: false,
        privileged_acknowledged: false,
    },
    {
        plugin_id: 'com.example.approved',
        name: 'Approved Plugin',
        version: '3.1.0',
        installed: true,
        active: true,
        risk_tier: 'elevated',
        permissions_sha256: '3'.repeat(64),
        database_tier: 'own_tables',
        isolation_level: 'isolated',
        scopes: ['commands:write'],
        privileged: false,
        approval_state: 'approved',
        allowed: true,
        requires_reapproval: false,
        approved_by: 'admin-user-1',
        revoked: false,
        privileged_acknowledged: false,
    },
];

describe('PluginApprovals', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('renders empty state when there are no approvals', async () => {
        mockedClient4.getPluginV2Approvals.mockResolvedValue([]);

        renderWithContext(<PluginApprovals/>);

        expect(await screen.findByText('No Plugin v2 approvals')).toBeInTheDocument();
    });

    test('renders stable error notice when loading fails', async () => {
        mockedClient4.getPluginV2Approvals.mockRejectedValue(new Error('raw internal stack trace'));

        renderWithContext(<PluginApprovals/>);

        expect(await screen.findByText('Unable to load plugin approvals')).toBeInTheDocument();
        expect(screen.queryByText(/raw internal stack trace/)).not.toBeInTheDocument();
    });

    test('renders pluginsDisabled notice when plugins are turned off', async () => {
        mockedClient4.getPluginV2Approvals.mockRejectedValue({
            server_error_id: 'app.plugin.disabled.app_error',
        });

        renderWithContext(<PluginApprovals/>);

        expect(await screen.findByText('Plugins are disabled')).toBeInTheDocument();
    });

    test('renders risk tiers, truncated SHA, approval states, and privileged warnings', async () => {
        mockedClient4.getPluginV2Approvals.mockResolvedValue(sampleApprovals);

        renderWithContext(<PluginApprovals/>);

        expect(await screen.findByText('Elevated Plugin')).toBeInTheDocument();
        expect(screen.getByText('Privileged Plugin')).toBeInTheDocument();
        expect(screen.getByText('Approved Plugin')).toBeInTheDocument();

        expect(screen.getByText('Critical or privileged plugins awaiting approval')).toBeInTheDocument();
        expect(screen.getByText('Privileged database access')).toBeInTheDocument();
        expect(screen.getByText(privilegedWarningText)).toBeInTheDocument();

        expect(screen.getByTestId('plugin-approval-sha-com.example.elevated')).toHaveTextContent('111111111111…');
        expect(screen.getByTestId('plugin-approval-sha-com.example.privileged')).toHaveTextContent('222222222222…');
    });

    test('approving a privileged plugin requires explicit acknowledgement checkbox', async () => {
        mockedClient4.getPluginV2Approvals.mockResolvedValue(sampleApprovals);
        mockedClient4.approvePluginV2Permissions.mockResolvedValue({
            ...sampleApprovals[1],
            approval_state: 'approved',
            allowed: true,
            privileged_acknowledged: true,
        });

        renderWithContext(<PluginApprovals/>);

        const privilegedRow = await screen.findByTestId('plugin-approval-row-com.example.privileged');
        const approveButton = privilegedRow.querySelector('button:last-of-type') as HTMLButtonElement;
        await userEvent.click(approveButton);

        const confirmBtn = await screen.findByRole('button', {name: 'Approve permissions'});
        expect(confirmBtn).toBeDisabled();

        const ackCheckbox = screen.getByRole('checkbox');
        await userEvent.click(ackCheckbox);
        expect(confirmBtn).toBeEnabled();

        await userEvent.click(confirmBtn);

        await waitFor(() => {
            expect(mockedClient4.approvePluginV2Permissions).toHaveBeenCalledWith('com.example.privileged', {
                permissions_sha256: '2'.repeat(64),
                tier: 'critical',
                isolation_level: 'shared',
                privileged_acknowledged: true,
            });
        });
    });

    test('revoking an approved plugin calls revokePluginV2Permissions', async () => {
        mockedClient4.getPluginV2Approvals.mockResolvedValue(sampleApprovals);
        mockedClient4.revokePluginV2Permissions.mockResolvedValue({status: 'OK'});

        renderWithContext(<PluginApprovals/>);

        const approvedRow = await screen.findByTestId('plugin-approval-row-com.example.approved');
        const revokeButton = approvedRow.querySelector('button:last-of-type') as HTMLButtonElement;
        await userEvent.click(revokeButton);

        const confirmBtn = await screen.findByRole('button', {name: 'Revoke approval'});
        await userEvent.click(confirmBtn);

        await waitFor(() => {
            expect(mockedClient4.revokePluginV2Permissions).toHaveBeenCalledWith('com.example.approved', '3'.repeat(64));
        });
    });

    test('disables approve and revoke buttons when read-only', async () => {
        mockedClient4.getPluginV2Approvals.mockResolvedValue(sampleApprovals);

        renderWithContext(<PluginApprovals isDisabled={true}/>);

        await screen.findByText('Elevated Plugin');

        const approveButtons = screen.getAllByRole('button', {name: 'Approve'});
        approveButtons.forEach((btn) => expect(btn).toBeDisabled());

        const revokeButton = screen.getByRole('button', {name: 'Revoke'});
        expect(revokeButton).toBeDisabled();
    });
});
