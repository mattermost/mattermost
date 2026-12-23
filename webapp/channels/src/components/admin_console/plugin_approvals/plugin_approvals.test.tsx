// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import fs from 'fs';
import path from 'path';

import {createMemoryHistory} from 'history';
import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';
import type {PluginV2ApprovalEvent, PluginV2ApprovalStatus, PluginV2Permission} from '@mattermost/types/plugins';
import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import AdminDefinition from 'components/admin_console/admin_definition';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import {permissionMessages} from './permission_messages';
import PluginApprovals from './plugin_approvals';

jest.mock('mattermost-redux/client', () => ({
    Client4: {
        getPluginV2Approvals: jest.fn(),
        getPluginV2ApprovalHistory: jest.fn(),
        approvePluginV2Permissions: jest.fn(),
        revokePluginV2Permissions: jest.fn(),
    },
}));

const client = jest.mocked(Client4);

const postsRead: PluginV2Permission = {
    key: 'posts:read',
    tier: 'elevated',
    justification: 'Looks up a message when someone attaches it to an issue.',
};

const allTables: PluginV2Permission = {
    key: 'database_access',
    tier: 'privileged',
    values: ['all_tables'],
    justification: 'Builds compliance reports from message history.',
};

const makePlugin = (overrides: Partial<PluginV2ApprovalStatus> = {}): PluginV2ApprovalStatus => ({
    plugin_id: 'com.example.tracker',
    name: 'Tracker',
    version: '1.0.0',
    installed: true,
    enabled: false,
    active: false,
    risk_tier: 'elevated',
    permissions_sha256: 'a'.repeat(64),
    permissions: [postsRead, {key: 'channels:read', tier: 'standard'}],
    state: 'pending',
    allowed: false,
    review_digest: 'digest-1',
    history_count: 0,
    ...overrides,
});

const approved: Partial<PluginV2ApprovalStatus> = {
    state: 'approved',
    state_source: 'admin',
    allowed: true,
    approved_by: 'user1',
    approved_by_username: 'maria',
    approved_at: 1766000000000,
};

const renderPage = async (plugins: PluginV2ApprovalStatus[], props = {}, search = '') => {
    client.getPluginV2Approvals.mockResolvedValue(plugins);
    const history = createMemoryHistory({initialEntries: [`/admin_console/plugins/approvals${search}`]});
    renderWithContext(<PluginApprovals {...props}/>, {}, {history});
    await waitFor(() => expect(screen.getByRole('button', {name: 'Refresh'})).toBeEnabled());
};

const openApproveDialog = async () => {
    await userEvent.click(screen.getByRole('button', {name: /^Approve /}));
    return screen.findByRole('dialog');
};

describe('admin_console/plugin_approvals', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test.each<[string, Partial<PluginV2ApprovalStatus>, string, RegExp]>([
        ['pending', {}, 'Pending', /can't run until you approve it/],
        ['approved by an admin', approved, 'Approved', /Approved by @maria on/],
        ['approved with a command', {...approved, state_source: 'local'}, 'Approved', /from the server's command line/],
        ['approved in the registry', {...approved, state_source: 'registry'}, 'Approved', /registry/],
        ['approved automatically', {...approved, state_source: 'automatic', risk_tier: 'standard'}, 'Approved automatically', /don't need approval/],
        ['covered', {...approved, state_source: 'covered'}, 'Approved', /Covered by an earlier approval/],
        ['revoked', {state: 'revoked', revoked_at: 1766000000000, revoked_source: 'admin', revoked_by_username: 'joe'}, 'Revoked', /revoked by @joe on .* The plugin can't run/],
        ['expired', {state: 'expired', expires_at: 1766000000000}, 'Expired', /Approval expired on/],
    ])('shows a version that is %s', async (_, overrides, tag, line) => {
        await renderPage([makePlugin(overrides)]);

        const version = screen.getByTestId('plugin-approval-com.example.tracker-1.0.0');
        expect(within(version).getByText(tag)).toBeInTheDocument();
        expect(version).toHaveTextContent(line);
    });

    test('explains each permission and shows the author statement as plain text', async () => {
        const justification = 'Reads **everything** <b>now</b> https://example.com';
        await renderPage([makePlugin({permissions: [{...postsRead, justification}]})]);

        const permission = screen.getByTestId('plugin-permission-posts:read');
        expect(permission).toHaveTextContent('Read all messages');
        expect(permission).toHaveTextContent('including private channels and direct messages');
        expect(permission).toHaveTextContent(`Plugin author's statement: “${justification}”`);
        expect(within(permission).queryByRole('link')).not.toBeInTheDocument();
    });

    test('marks what an upgrade adds and removes', async () => {
        await renderPage([
            makePlugin({
                ...approved,
                version: '1.0.0',
                permissions_sha256: 'b'.repeat(64),
            }),
            makePlugin({
                version: '1.1.0',
                installed: false,
                compared_to_version: '1.0.0',
                permissions: [
                    {...postsRead, change: 'unchanged'},
                    {...postsRead, key: 'posts:delete', change: 'added'},
                    {...postsRead, key: 'users:write', change: 'removed'},
                ],
            }),
        ]);

        const upgrade = screen.getByTestId('plugin-approval-com.example.tracker-1.1.0');
        expect(upgrade).toHaveTextContent('Version 1.0.0 stays installed.');
        expect(upgrade).toHaveTextContent('Since version 1.0.0: 1 added, 0 changed, 1 removed');
        expect(within(upgrade).getByTestId('plugin-permission-posts:delete')).toHaveTextContent('Added');
        expect(within(upgrade).getByTestId('plugin-permission-users:write')).toHaveTextContent('Removed');
        expect(within(upgrade).getByTestId('plugin-permission-posts:read')).not.toHaveTextContent('Added');

        expect(screen.getByRole('button', {name: 'Approve Tracker 1.1.0'})).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Revoke approval for Tracker 1.0.0'})).toBeInTheDocument();
    });

    test('puts plugins that wait for approval first, Privileged before Elevated', async () => {
        await renderPage([
            makePlugin({plugin_id: 'a', name: 'A', ...approved}),
            makePlugin({plugin_id: 'b', name: 'B'}),
            makePlugin({plugin_id: 'c', name: 'C', risk_tier: 'privileged', permissions: [allTables]}),
        ]);

        expect(screen.getAllByRole('heading', {level: 3}).map((h) => h.textContent)).toEqual(['C', 'B', 'A']);
        expect(screen.getByText('2 plugins need your approval')).toBeInTheDocument();
    });

    test('approves with the hash and digest that the admin reviewed', async () => {
        await renderPage([makePlugin({enabled: true})]);
        const dialog = await openApproveDialog();

        expect(dialog).toHaveTextContent('Approve Tracker 1.0.0?');
        expect(within(dialog).getByTestId('plugin-permission-posts:read')).toHaveTextContent(postsRead.justification!);
        expect(dialog).toHaveTextContent('The plugin restarts on all servers after you approve.');
        expect(within(dialog).queryByRole('textbox')).not.toBeInTheDocument();

        client.approvePluginV2Permissions.mockResolvedValue(makePlugin(approved));
        client.getPluginV2Approvals.mockResolvedValue([makePlugin(approved)]);
        await userEvent.click(within(dialog).getByRole('button', {name: 'Approve plugin'}));

        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        expect(client.approvePluginV2Permissions).toHaveBeenCalledWith('com.example.tracker', {
            permissions_sha256: 'a'.repeat(64),
            review_digest: 'digest-1',
        });
        expect(screen.getByRole('status')).toHaveTextContent('Tracker 1.0.0 approved.');
        expect(screen.getByTestId('plugin-approval-card-com.example.tracker')).toHaveFocus();
    });

    test('a Privileged plugin needs its ID typed exactly', async () => {
        await renderPage([makePlugin({risk_tier: 'privileged', permissions: [allTables]})]);
        const dialog = await openApproveDialog();
        const button = within(dialog).getByRole('button', {name: 'Approve plugin'});
        const field = within(dialog).getByRole('textbox', {name: /Plugin ID/});

        expect(dialog).toHaveTextContent('This plugin gets full control of the server');
        expect(button).toBeDisabled();

        await userEvent.type(field, 'com.example');
        expect(dialog).not.toHaveTextContent('The plugin ID doesn\'t match');
        await userEvent.tab();
        expect(dialog).toHaveTextContent('The plugin ID doesn\'t match. Type com.example.tracker.');
        expect(button).toBeDisabled();

        client.approvePluginV2Permissions.mockResolvedValue(makePlugin(approved));
        await userEvent.type(field, '.tracker');
        expect(button).toBeEnabled();
        await userEvent.click(button);

        await waitFor(() => expect(client.approvePluginV2Permissions).toHaveBeenCalledWith(
            'com.example.tracker',
            expect.objectContaining({confirm_plugin_id: 'com.example.tracker'}),
        ));
    });

    test('names the permissions when a Privileged plugin does not get full control', async () => {
        await renderPage([makePlugin({
            risk_tier: 'privileged',
            permissions: [postsRead, {...postsRead, key: 'hook:UserWillLogIn', tier: 'privileged'}],
        })]);
        const dialog = await openApproveDialog();

        expect(dialog).not.toHaveTextContent('full control');
        expect(dialog).toHaveTextContent('Approve it only if you trust its author with: Check every login.');
    });

    test('shows the server error in the dialog and loads the changed plugin', async () => {
        await renderPage([makePlugin()]);
        const dialog = await openApproveDialog();

        client.approvePluginV2Permissions.mockRejectedValueOnce({message: 'This plugin changed.', status_code: 409});
        client.getPluginV2Approvals.mockResolvedValue([makePlugin({
            review_digest: 'digest-2',
            permissions: [{...postsRead, justification: 'A different statement.'}],
        })]);
        await userEvent.click(within(dialog).getByRole('button', {name: 'Approve plugin'}));

        expect(await within(dialog).findByRole('alert')).toHaveTextContent('This plugin changed.');
        expect(dialog).toHaveTextContent('A different statement.');

        client.approvePluginV2Permissions.mockResolvedValue(makePlugin(approved));
        await userEvent.click(within(dialog).getByRole('button', {name: 'Approve plugin'}));
        await waitFor(() => expect(client.approvePluginV2Permissions).toHaveBeenLastCalledWith(
            'com.example.tracker',
            expect.objectContaining({review_digest: 'digest-2'}),
        ));
    });

    test('cannot approve a version that no longer waits', async () => {
        await renderPage([makePlugin()]);
        const dialog = await openApproveDialog();

        client.approvePluginV2Permissions.mockRejectedValueOnce({message: 'No longer waiting.', status_code: 404});
        client.getPluginV2Approvals.mockResolvedValue([]);
        await userEvent.click(within(dialog).getByRole('button', {name: 'Approve plugin'}));

        expect(await within(dialog).findByRole('alert')).toHaveTextContent('No longer waiting.');
        expect(within(dialog).getByRole('button', {name: 'Approve plugin'})).toBeDisabled();
    });

    test('revokes the approval of one version', async () => {
        await renderPage([makePlugin(approved)]);
        client.revokePluginV2Permissions.mockResolvedValue({status: 'OK'});

        await userEvent.click(screen.getByRole('button', {name: 'Revoke approval for Tracker 1.0.0'}));
        const dialog = await screen.findByRole('dialog');
        expect(dialog).toHaveTextContent('Tracker stops on all servers');
        await userEvent.click(within(dialog).getByRole('button', {name: 'Revoke approval'}));

        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        expect(client.revokePluginV2Permissions).toHaveBeenCalledWith('com.example.tracker', 'a'.repeat(64));
    });

    test('explains why a Privileged plugin cannot be approved while they are turned off', async () => {
        await renderPage([makePlugin({risk_tier: 'privileged', permissions: [allTables], blocked_reason: 'privileged_disabled'})]);

        expect(screen.getByRole('button', {name: 'Approve Tracker 1.0.0'})).toBeDisabled();
        expect(screen.getByText('PluginSettings.AllowPrivilegedPlugins')).toBeInTheDocument();
    });

    test('says plainly that a v1 plugin outside the server gets all secrets', async () => {
        const permissions: PluginV2Permission[] = [{key: 'legacy_full', tier: 'privileged'}, {key: 'database_access', tier: 'privileged', values: ['all_tables']}];
        await renderPage([makePlugin({risk_tier: 'privileged', enabled: true, active: true, permissions})]);

        expect(screen.getByText(/It moves to its own pod after you approve it/)).toBeInTheDocument();
        expect(screen.queryByText('The plugin author gave no statement.')).not.toBeInTheDocument();
        const dialog = await openApproveDialog();
        expect(within(dialog).getByText('This plugin gets all secrets and full control of the server')).toBeInTheDocument();
        expect(within(dialog).getAllByText(/database address and password, the S3 keys and all other secrets/)).toHaveLength(2);
        expect(within(dialog).getByRole('button', {name: 'Approve plugin'})).toBeDisabled();
    });

    test('says what happens when a plugin that checks logins or settings is down', async () => {
        const hook = (name: string, value: string): PluginV2Permission => ({key: `hook:${name}`, tier: 'privileged', values: [value], change: 'changed', added_values: [value]});
        await renderPage([makePlugin({risk_tier: 'privileged', permissions: [hook('OnSAMLLogin', 'fail_closed'), hook('ConfigurationWillBeSaved', 'fail_open')]})]);

        expect(screen.getByText(/nobody can log in with SAML/)).toBeInTheDocument();
        expect(screen.getByText(/server settings are saved without this check/)).toBeInTheDocument();
        expect(screen.queryByText(/fail_/)).not.toBeInTheDocument();
    });

    test('an approved Privileged plugin stays approved while they are turned off', async () => {
        await renderPage([makePlugin({risk_tier: 'privileged', permissions: [allTables], state: 'approved', state_source: 'admin', approved_at: 1, blocked_reason: 'privileged_disabled'})]);

        expect(screen.getByText(/so this plugin can't run/)).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Revoke approval for Tracker 1.0.0'})).toBeEnabled();
        expect(screen.queryByRole('button', {name: /^Approve/})).not.toBeInTheDocument();
    });

    test('a read-only admin sees no actions', async () => {
        await renderPage([makePlugin()], {isDisabled: true});

        expect(screen.getByText('Read all messages')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: /^Approve/})).not.toBeInTheDocument();
    });

    test('keeps the list when a refresh fails', async () => {
        await renderPage([makePlugin()]);

        client.getPluginV2Approvals.mockRejectedValueOnce({message: 'The database is down.'});
        await userEvent.click(screen.getByRole('button', {name: 'Refresh'}));

        expect(await screen.findByRole('alert')).toHaveTextContent('The database is down.');
        expect(screen.getByRole('heading', {name: 'Tracker'})).toBeInTheDocument();
    });

    test('moves focus to the plugin in the link', async () => {
        await renderPage([
            makePlugin({plugin_id: 'first', name: 'First'}),
            makePlugin({plugin_id: 'second', name: 'Second'}),
        ], {}, '?plugin=second');

        expect(screen.getByTestId('plugin-approval-card-second')).toHaveFocus();
    });

    test('loads the history in pages', async () => {
        const events = Array.from({length: 21}, (_, i): PluginV2ApprovalEvent => ({
            id: `event${i}`,
            plugin_id: 'com.example.tracker',
            name: 'Tracker',
            version: `1.0.${i}`,
            permissions_sha256: 'a'.repeat(64),
            event: i % 2 ? 'revoked' : 'approved',
            source: 'admin',
            actor_username: 'maria',
            created_at: 1766000000000,
            risk_tier: 'elevated',
            permissions: [postsRead],
        }));
        client.getPluginV2ApprovalHistory.mockResolvedValueOnce(events.slice(0, 20)).mockResolvedValueOnce(events.slice(20));
        await renderPage([makePlugin({...approved, history_count: 21})]);
        expect(client.getPluginV2ApprovalHistory).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: /History/}));
        expect(await screen.findByText('Version 1.0.0 approved by @maria')).toBeInTheDocument();
        expect(screen.getByText('Version 1.0.1 revoked by @maria')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Load more'}));
        expect(await screen.findByText('Version 1.0.20 approved by @maria')).toBeInTheDocument();
        expect(client.getPluginV2ApprovalHistory).toHaveBeenLastCalledWith('com.example.tracker', 'event19', 20);
        expect(screen.queryByRole('button', {name: 'Load more'})).not.toBeInTheDocument();
    });

    test('every scope in the server registry has a name and description', () => {
        const registry = fs.readFileSync(path.resolve(__dirname, '../../../../../../server/platform/services/pluginv2/contract/risk_registry.go'), 'utf8');
        const body = registry.slice(registry.indexOf('var ScopeRisk'), registry.indexOf('\n}'));
        const scopes = [...body.matchAll(/^\t"([^"]+)":/gm)].map((match) => match[1]);
        const notShown = ['kv:own', 'lifecycle:register'];

        expect(scopes.length).toBeGreaterThan(30);
        expect(scopes.filter((scope) => !notShown.includes(scope) && !permissionMessages[scope])).toEqual([]);
    });
});

test('the page is hidden while Plugin v2 is off', () => {
    const isHidden = AdminDefinition.plugins.subsections.plugin_approvals.isHidden as (config: DeepPartial<AdminConfig>) => boolean;
    expect(isHidden({PluginSettings: {EnablePluginV2: false}})).toBe(true);
    expect(isHidden({PluginSettings: {EnablePluginV2: true}})).toBe(false);
});
