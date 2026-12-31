// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4, ClientError} from '@mattermost/client';

import {ChannelsPage, expect, test, enableABAC} from '@mattermost/playwright-lib';

import {
    activatePolicy,
    createPermissionPolicy,
    deletePermissionPolicyByName,
    ensureUserAttributes,
    getPolicyIdByName,
    putPolicyStatus,
} from '../support';

async function findPolicyByExactName(client: Client4, policyName: string): Promise<string | null> {
    const result = await client.searchPermissionPolicies(policyName, '', 100);
    const policies: any[] = Array.isArray(result) ? result : result?.policies || [];
    return policies.find((policy: any) => policy.name === policyName)?.id ?? null;
}

test.describe(
    'Channel policy administration - channel access actions',
    {tag: ['@abac', '@abac_permission_policies']},
    () => {
        let createdPolicyName = '';
        let createdPolicyClient: Client4 | null = null;

        test.afterEach(async () => {
            if (!createdPolicyName || !createdPolicyClient) {
                return;
            }

            const client = createdPolicyClient;
            const policyName = createdPolicyName;
            createdPolicyName = '';
            createdPolicyClient = null;

            await deletePermissionPolicyByName(client, policyName);

            expect(
                await findPolicyByExactName(client, policyName),
                `leaked the system-scoped policy "${policyName}"; later tests in this shard would lose channel access`,
            ).toBeNull();
        });

        test('a channel admin denied channel_management_access sees the policy tabs read-only', async ({pw}) => {
            test.setTimeout(180000);
            await pw.skipIfNoLicense();

            // Every test in this file requests the same combination, so the server restarts at most once.
            await pw.ensureFeatureFlag({
                PermissionPolicies: true,
                ChannelPermissionPolicies: true,
                ChannelPermissionActions: true,
            });

            const {adminUser, adminClient, userClient, user, team} = await pw.initSetup();

            await ensureUserAttributes(adminClient);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `cma-${pw.random.id()}`.toLowerCase(),
                display_name: `Manage Channel ${pw.random.id()}`,
                type: 'P',
                purpose: '',
                header: '',
            } as any);
            await adminClient.addToChannel(user.id, channel.id);
            await adminClient.updateChannelMemberRoles(channel.id, user.id, 'channel_user channel_admin');

            // # Something for the channel admin to still be able to read once management is denied
            const readableMessage = `readable under a management denial ${pw.random.id()}`;
            await adminClient.createPost({channel_id: channel.id, message: readableMessage} as any);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await enableABAC(systemConsolePage.page);
            await adminClient.patchConfig({AccessControlSettings: {EnableAttributeBasedAccessControl: true}});

            const policyName = `PP Manage Deny ${pw.random.id()}`;
            createdPolicyName = policyName;
            createdPolicyClient = adminClient;

            await createPermissionPolicy(systemConsolePage.page, {
                name: policyName,
                celExpression: 'user.attributes.Department == "NoSuchDepartment"',
                permissions: ['Manage Channel'],
                adminClient,
            });

            const policyId = await getPolicyIdByName(adminClient, policyName);
            expect(policyId).toBeTruthy();
            await activatePolicy(adminClient, policyId!);

            const {page} = await pw.testBrowser.login(user);
            const channelsPage = new ChannelsPage(page);
            await page.goto(`/${team.name}/channels/${channel.name}`);
            await channelsPage.toBeVisible();

            await expect(page.locator(`#sidebarItem_${channel.name}`)).toBeVisible();
            await expect((await channelsPage.getLastPost()).body).toContainText(readableMessage);

            const channelSettings = await channelsPage.openChannelSettings();

            const membershipPolicyTab = channelSettings.container.getByRole('tab', {name: /membership policy/i});
            const permissionsPolicyTab = channelSettings.container.getByRole('tab', {name: /permissions policy/i});
            await expect(membershipPolicyTab).toBeVisible();
            await expect(permissionsPolicyTab).toBeVisible();

            await expect(channelSettings.container.getByText('Editing is restricted')).toBeVisible();

            await permissionsPolicyTab.click();
            await expect(channelSettings.container.getByTestId('permissions-policy-read-only')).toBeVisible();
            await expect(channelSettings.container.getByTestId('permissions-policy-add-rule')).toHaveCount(0);

            const channelAdminStatus = await putPolicyStatus(userClient, {
                id: channel.id,
                type: 'channel',
                version: 'v0.3',
                revision: 1,
                rules: [{actions: ['membership'], expression: 'true'}],
            });
            expect(channelAdminStatus).toBe(403);

            const repaired = await adminClient.updateOrCreateAccessControlPolicy({
                id: channel.id,
                type: 'channel',
                version: 'v0.3',
                revision: 1,
                rules: [{actions: ['membership'], expression: 'true'}],
            } as any);
            expect(repaired?.id).toBe(channel.id);
        });

        test('a channel admin denied channel_read_access loses the channel itself, not just its tabs', async ({pw}) => {
            test.setTimeout(180000);
            await pw.skipIfNoLicense();

            // Every test in this file requests the same combination, so the server restarts at most once.
            await pw.ensureFeatureFlag({
                PermissionPolicies: true,
                ChannelPermissionPolicies: true,
                ChannelPermissionActions: true,
            });

            const {adminUser, adminClient, userClient, user, team} = await pw.initSetup();

            await ensureUserAttributes(adminClient);

            const channel = await adminClient.createChannel({
                team_id: team.id,
                name: `cra-${pw.random.id()}`.toLowerCase(),
                display_name: `Channel Read Access ${pw.random.id()}`,
                type: 'P',
                purpose: '',
                header: '',
            } as any);
            await adminClient.addToChannel(user.id, channel.id);
            await adminClient.updateChannelMemberRoles(channel.id, user.id, 'channel_user channel_admin');

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await enableABAC(systemConsolePage.page);
            await adminClient.patchConfig({AccessControlSettings: {EnableAttributeBasedAccessControl: true}});

            const policyName = `PP Read Deny ${pw.random.id()}`;
            createdPolicyName = policyName;
            createdPolicyClient = adminClient;
            await createPermissionPolicy(systemConsolePage.page, {
                name: policyName,
                celExpression: 'user.attributes.Department == "NoSuchDepartment"',
                permissions: ['Channel Read Access'],
                adminClient,
            });

            const policyId = await getPolicyIdByName(adminClient, policyName);
            expect(policyId).toBeTruthy();
            await activatePolicy(adminClient, policyId!);

            const {page} = await pw.testBrowser.login(user);
            await page.goto('/', {waitUntil: 'domcontentloaded'});

            const denied = await userClient.getChannel(channel.id).then(
                () => ({status: 200, id: undefined as string | undefined}),
                (error: ClientError) => ({status: error.status_code, id: error.server_error_id}),
            );
            const mine = await userClient.getMyChannels(team.id);
            const listHasChannel = mine.some((c) => c.id === channel.id);

            expect(denied.status).toBe(403);
            expect(denied.id).toBe('api.channel.channel_read_access.abac_denied.app_error');

            expect(listHasChannel).toBe(false);

            await deletePermissionPolicyByName(adminClient, policyName);

            await expect
                .poll(
                    async () =>
                        userClient.getChannel(channel.id).then(
                            () => 200,
                            (error: ClientError) => error.status_code,
                        ),
                    {timeout: 30000},
                )
                .toBe(200);

            const member = await adminClient.getChannelMember(channel.id, user.id);
            expect(member?.roles).toContain('channel_admin');
        });
    },
);
