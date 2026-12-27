// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective Channel Settings tells a channel admin, in one line and without naming
 *   any policy, that team or system permission policies also apply to the channel:
 *   - in the Permissions Policy tab of a private channel,
 *   - in the Info tab where the Permissions Policy tab is hidden (Town Square),
 *   - for a system permission policy alone,
 *   - and not at all when neither applies, or to a member without channel admin rights.
 *
 * @reference Team permission policies, Channel Settings notice
 *
 * Every test runs with TeamPermissionPolicies on. System permission policies are
 * server-wide, so the one test that creates one removes it in a finally block.
 */

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';

import {ChannelsPage, expect, test} from '@mattermost/playwright-lib';

const CHANNEL_LINE = 'System and team permission policies may also influence access decisions for this channel.';
const FLAGS = {PermissionPolicies: true, ChannelPermissionPolicies: true, TeamPermissionPolicies: true};
const EXPRESSION = 'user.attributes.Department == "Engineering"';

async function enableABAC(client: Client4) {
    await client.patchConfig({
        AccessControlSettings: {EnableAttributeBasedAccessControl: true, EnableUserManagedAttributes: true},
    });
}

async function putPolicy(client: Client4, policy: Record<string, unknown>) {
    return (client as any).doFetch(`${client.getBaseRoute()}/access_control_policies`, {
        method: 'put',
        body: JSON.stringify(policy),
    });
}

async function deletePolicy(client: Client4, policyId: string) {
    await (client as any).doFetch(`${client.getBaseRoute()}/access_control_policies/${policyId}`, {method: 'delete'});
}

async function addTeamPermissionRule(client: Client4, teamId: string) {
    await putPolicy(client, {
        id: teamId,
        type: 'team',
        revision: 0,
        version: 'v0.4',
        imports: [],
        rules: [
            {name: 'Members upload', role: 'team_user', actions: ['upload_file_attachment'], expression: EXPRESSION},
        ],
    });
}

async function addSystemPermissionPolicy(client: Client4, name: string) {
    return putPolicy(client, {
        type: 'permission',
        name,
        revision: 0,
        version: 'v0.3',
        roles: ['system_user'],
        imports: [],
        rules: [{actions: ['upload_file_attachment'], expression: EXPRESSION}],
    });
}

async function setupChannelAdmin(pw: any) {
    const {adminClient, team, user} = await pw.initSetup();
    await enableABAC(adminClient);

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'ops', displayName: 'Ops', type: 'P', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    await adminClient.updateChannelMemberSchemeRoles(townSquare.id, user.id, true, true);

    return {adminClient, team, user, channel, townSquare};
}

// Resolves with the endpoint's answer, so a check that the line is absent cannot
// pass while the request is still pending.
function waitForParentPolicies(page: Page, channelId: string) {
    return page
        .waitForResponse(
            (response) =>
                response.request().method() === 'GET' &&
                response.url().endsWith(`/channels/${channelId}/access_control/parent_permission_policies`),
        )
        .then((response) => response.json());
}

async function openChannelSettings(pw: any, user: UserProfile, teamName: string, channelName: string) {
    const {page} = await pw.testBrowser.login(user);
    return openChannelSettingsOnPage(page, teamName, channelName);
}

async function openChannelSettingsOnPage(page: Page, teamName: string, channelName: string) {
    const channelsPage = new ChannelsPage(page);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    return channelsPage.openChannelSettings();
}

async function openPermissionsPolicyTab(channelSettings: any) {
    const permissionsTab = channelSettings.container.getByTestId('permissions_policy-tab-button');
    await expect(permissionsTab).toBeVisible();
    await permissionsTab.click();
    const tab = channelSettings.container.locator('.ChannelSettingsModal__permissionsPolicyTab');
    await expect(tab).toBeVisible({timeout: 10000});
    await expect(tab.getByTestId('permissions-policy-add-rule')).toBeVisible();
    return tab;
}

test.describe('Channel Settings - team and system permission policies line', () => {
    /**
     * @objective Verify a channel admin sees "System and team permission policies may also influence access decisions for this channel." in the Permissions Policy tab of a private channel, and at the bottom of the Info tab on Town Square, when the team has a permission rule.
     */
    test(
        'a channel admin sees the line in the Permissions Policy tab and on Town Square when a team permission rule applies',
        {tag: '@channel_settings'},
        async ({pw}) => {
            await pw.ensureLicense();
            await pw.skipIfNoLicense();
            await pw.ensureFeatureFlag(FLAGS);

            const {adminClient, team, user, channel} = await setupChannelAdmin(pw);

            // # A team permission rule applies to every channel of the team
            await addTeamPermissionRule(adminClient, team.id);

            // # As the channel admin, open the Permissions Policy tab of the private channel
            let channelSettings = await openChannelSettings(pw, user, team.name, channel.name);
            const tab = await openPermissionsPolicyTab(channelSettings);

            // * The line shows, naming no policy
            await expect(tab.getByTestId('parent-permission-policies-notice')).toHaveText(CHANNEL_LINE);
            await channelSettings.close();

            // # Open Channel Settings on Town Square, which has no Permissions Policy tab
            channelSettings = await openChannelSettings(pw, user, team.name, 'town-square');
            await expect(channelSettings.container.getByTestId('permissions_policy-tab-button')).toHaveCount(0);

            // * The same line shows at the bottom of the Info tab
            await expect(channelSettings.container.getByTestId('parent-permission-policies-notice')).toHaveText(
                CHANNEL_LINE,
            );
            await channelSettings.close();
        },
    );

    /**
     * @objective Verify the line shows in the Permissions Policy tab when the only permission policy is a system one.
     */
    test('the line shows when only a system permission policy applies', {tag: '@channel_settings'}, async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureFeatureFlag(FLAGS);

        const {adminClient, team, user, channel} = await setupChannelAdmin(pw);

        // # Add a system permission policy (server-wide, so always removed)
        const policy = await addSystemPermissionPolicy(adminClient, `PPN system ${pw.random.id()}`);
        try {
            // # As the channel admin, open the Permissions Policy tab
            const channelSettings = await openChannelSettings(pw, user, team.name, channel.name);
            const tab = await openPermissionsPolicyTab(channelSettings);

            // * The line shows
            await expect(tab.getByTestId('parent-permission-policies-notice')).toHaveText(CHANNEL_LINE);
            await channelSettings.close();
        } finally {
            await deletePolicy(adminClient, policy.id);
        }
    });

    /**
     * @objective Verify neither the line nor the old "System-wide" line shows when no team or system permission policy exists.
     */
    test(
        'the line does not show when no team or system permission policy applies',
        {tag: '@channel_settings'},
        async ({pw}) => {
            await pw.ensureLicense();
            await pw.skipIfNoLicense();
            await pw.ensureFeatureFlag(FLAGS);

            const {team, user, channel, townSquare} = await setupChannelAdmin(pw);

            // # As the channel admin, open the Permissions Policy tab
            const {page} = await pw.testBrowser.login(user);
            let channelSettings = await openChannelSettingsOnPage(page, team.name, channel.name);
            const channelAnswer = waitForParentPolicies(page, channel.id);
            const tab = await openPermissionsPolicyTab(channelSettings);

            // * The endpoint answered no, and there is no line nor the old "System-wide" line
            expect(await channelAnswer).toEqual({applies: false});
            await expect(tab.getByTestId('parent-permission-policies-notice')).toHaveCount(0);
            await expect(tab.getByText(/System-wide permission policies/)).toHaveCount(0);
            await channelSettings.close();

            // * No line on Town Square either, once its answer is in
            const townSquareAnswer = waitForParentPolicies(page, townSquare.id);
            channelSettings = await openChannelSettingsOnPage(page, team.name, 'town-square');
            expect(await townSquareAnswer).toEqual({applies: false});
            await expect(channelSettings.container.getByRole('textbox', {name: 'Channel name'})).toBeVisible();
            await expect(channelSettings.container.getByTestId('parent-permission-policies-notice')).toHaveCount(0);
            await channelSettings.close();
        },
    );

    /**
     * @objective Verify a channel member without manage_channel_access_rules sees no Permissions Policy tab and no line in Channel Settings, even when a team permission rule applies.
     */
    test('a member without channel admin rights does not see the line', {tag: '@channel_settings'}, async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureFeatureFlag(FLAGS);

        const {adminClient, team, channel} = await setupChannelAdmin(pw);

        // # Add a plain member to the private channel
        const randomUser = await pw.random.user();
        const member = {...(await adminClient.createUser(randomUser, '', '')), password: randomUser.password};
        await adminClient.addToTeam(team.id, member.id);
        await adminClient.addToChannel(member.id, channel.id);

        // # A team permission rule applies
        await addTeamPermissionRule(adminClient, team.id);

        // # As the member, open Channel Settings
        const channelSettings = await openChannelSettings(pw, member, team.name, channel.name);

        // * No Permissions Policy tab and no line in the Info tab
        await expect(channelSettings.container.getByRole('textbox', {name: 'Channel name'})).toBeVisible();
        await expect(channelSettings.container.getByTestId('permissions_policy-tab-button')).toHaveCount(0);
        await expect(channelSettings.container.getByTestId('parent-permission-policies-notice')).toHaveCount(0);
        await channelSettings.close();
    });
});
