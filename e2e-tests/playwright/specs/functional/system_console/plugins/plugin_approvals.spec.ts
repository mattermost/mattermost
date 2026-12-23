// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {buildWebappPluginBundle, expect, getAdminClient, getRandomId, test} from '@mattermost/playwright-lib';

const version = '1.0.0';

let installedPluginId = '';

async function uploadV2Plugin(client: Client4, permissions: Record<string, unknown>) {
    const id = `com.mattermost.e2e-approval-${getRandomId()}`;
    const name = `E2E Approval ${id.slice(-6)}`;
    const bundle = buildWebappPluginBundle({id, version, manifest: {name, protocol_version: 2, permissions}});
    await client.uploadPlugin(bundle, true);
    installedPluginId = id;
    return {id, name};
}

test.afterEach(async () => {
    if (installedPluginId) {
        const {adminClient} = await getAdminClient();
        await adminClient.removePlugin(installedPluginId);
        installedPluginId = '';
    }
});

/**
 * @objective Verify an admin can follow the notice on Plugin Management to a plugin's permissions, approve and revoke them, and see both in the history
 *
 * @precondition The server can run Plugin v2: PluginSettings.EnablePluginV2 is true and PluginSettings.PluginV2GatewayTLSDir is set
 */
test(
    'approves and revokes a plugin with Elevated permissions and keeps the history',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('PluginV2Gateway', true);

        const {adminUser, adminClient} = await pw.getAdminClient();
        const reason = 'Attaches messages to issues.';
        const {id, name} = await uploadV2Plugin(adminClient, {
            api_scopes: ['posts:read'],
            justifications: {'posts:read': reason},
        });

        // # Try to enable the plugin and follow the link in the notice
        const {systemConsolePage, page} = await pw.testBrowser.login(adminUser!);
        await systemConsolePage.gotoPluginManagement();
        await page.getByTestId(id).getByText('Enable', {exact: true}).click();
        await page.getByRole('link', {name: 'Review permissions'}).click();

        // * Verify the plugin's permission is shown with the author's statement
        const card = page.getByRole('region', {name});
        await expect(card).toBeFocused();
        await expect(card.getByText('Pending', {exact: true})).toBeVisible();
        await expect(card.getByText('Read all messages')).toBeVisible();
        await expect(card.getByText(reason)).toBeVisible();

        // # Approve the plugin
        await card.getByRole('button', {name: `Approve ${name} ${version}`}).click();
        const dialog = page.getByRole('dialog');
        await expect(dialog.getByText('Read all messages')).toBeVisible();
        await dialog.getByRole('button', {name: 'Approve plugin'}).click();

        // * Verify it is approved
        await expect(dialog).toBeHidden();
        await expect(card.getByText('Approved', {exact: true})).toBeVisible();

        // # Revoke the approval
        await card.getByRole('button', {name: `Revoke approval for ${name} ${version}`}).click();
        await dialog.getByRole('button', {name: 'Revoke approval'}).click();

        // * Verify the plugin is revoked and the history lists both decisions
        await expect(dialog).toBeHidden();
        await expect(card.getByText('Revoked', {exact: true})).toBeVisible();
        await card.getByRole('button', {name: /^History/}).click();
        await expect(card.getByText(`Version ${version} approved by @${adminUser!.username}`)).toBeVisible();
        await expect(card.getByText(`Version ${version} revoked by @${adminUser!.username}`)).toBeVisible();
    },
);

/**
 * @objective Verify a plugin with Privileged permissions can only be approved after its plugin ID is typed
 *
 * @precondition The server can run Plugin v2: PluginSettings.EnablePluginV2 is true and PluginSettings.PluginV2GatewayTLSDir is set
 */
test(
    'requires the plugin ID before approving a plugin with Privileged permissions',
    {tag: '@system_console'},
    async ({pw}) => {
        await pw.ensureFeatureFlag('PluginV2Gateway', true);

        const {adminUser, adminClient} = await pw.getAdminClient();
        const {restore} = await adminClient.patchConfig({PluginSettings: {AllowPrivilegedPlugins: true}});
        try {
            const {id, name} = await uploadV2Plugin(adminClient, {
                api_scopes: ['files:read_all_bypass_membership'],
                justifications: {'files:read_all_bypass_membership': 'Scans files for malware.'},
            });

            // # Open the approval dialog
            const {page} = await pw.testBrowser.login(adminUser!);
            await page.goto('/admin_console/plugins/approvals');
            const card = page.getByRole('region', {name});
            await card.getByRole('button', {name: `Approve ${name} ${version}`}).click();
            const dialog = page.getByRole('dialog');
            const approve = dialog.getByRole('button', {name: 'Approve plugin'});

            // * Verify the plugin can't be approved yet
            await expect(dialog.getByText('This plugin asks for Privileged permissions')).toBeVisible();
            await expect(approve).toBeDisabled();

            // # Type another plugin's ID
            const field = dialog.getByRole('textbox', {name: 'Plugin ID'});
            await field.fill('com.example.other');
            await field.blur();

            // * Verify the field explains the mismatch and the plugin still can't be approved
            await expect(dialog.getByText(`The plugin ID doesn't match. Type ${id}.`)).toBeVisible();
            await expect(approve).toBeDisabled();

            // # Type the right ID and approve
            await field.fill(id);
            await approve.click();

            // * Verify the plugin is approved
            await expect(dialog).toBeHidden();
            await expect(card.getByText('Approved', {exact: true})).toBeVisible();
        } finally {
            await restore();
        }
    },
);
