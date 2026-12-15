// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective Saving a rule change on a parent membership policy re-syncs the
 * teams that import it right away, the same as its channels.
 *
 * @reference MM-72126
 */

import type {Client4} from '@mattermost/client';
import type {Page} from '@playwright/test';

import {expect, newTestPassword, test, verifyUserInChannel} from '@mattermost/playwright-lib';

import {
    assignChannelsToPolicy,
    assignTeamToParentPolicy,
    createParentMembershipPolicy,
    createPrivateChannel,
    createPrivateTeam,
    ensureDepartmentAttribute,
    setUserAttribute,
    waitForAttributeViewToInclude,
} from '../../../channels/team_settings/helpers';

const ENGINEERING_OR_SALES = 'user.attributes.Department == "Engineering" || user.attributes.Department == "Sales"';
const ENGINEERING_ONLY = 'user.attributes.Department == "Engineering"';
const TEAM_SYNC_JOB = 'access_control_team_sync';

async function getTeamMemberIds(client: Client4, teamId: string): Promise<string[]> {
    const members = await client.getTeamMembers(teamId);
    return members.filter((m) => !m.delete_at).map((m) => m.user_id);
}

async function getTeamSyncJobIds(client: Client4, policyId: string): Promise<string[]> {
    const jobs: any[] = await (client as any).doFetch(
        `${client.getBaseRoute()}/jobs/type/${TEAM_SYNC_JOB}?page=0&per_page=200&policy_id=${policyId}`,
        {method: 'GET'},
    );
    return jobs.map((job) => job.id);
}

async function getNewTeamSyncJobIds(client: Client4, policyId: string, before: string[]): Promise<string[]> {
    return (await getTeamSyncJobIds(client, policyId)).filter((id) => !before.includes(id));
}

/**
 * Replaces the policy's rule in the advanced editor, saves, confirms "Apply
 * policy", and resolves once the sync request the save sends has returned.
 */
async function saveRuleAndApply(page: Page, policyId: string, expression: string): Promise<void> {
    await page.goto(`/admin_console/system_attributes/membership_policies/edit_policy/${policyId}`);

    const editorLines = page.locator('.monaco-editor .view-lines').first();
    await expect(editorLines).toContainText('Department', {timeout: 15_000});
    await editorLines.click({force: true});
    await page.keyboard.press(process.platform === 'darwin' ? 'Meta+a' : 'Control+a');
    await page.keyboard.type(expression);
    await expect(editorLines).toHaveText(expression);

    await page.getByRole('button', {name: 'Save', exact: true}).click();

    const dialog = page.getByRole('dialog', {name: 'Save membership policy'});
    await expect(dialog.getByRole('checkbox', {name: 'Enforce policy immediately'})).toBeChecked();

    const syncRequest = page.waitForResponse(
        (r) => r.url().endsWith('/api/v4/jobs') && r.request().method() === 'POST',
        {timeout: 15_000},
    );
    await dialog.getByRole('button', {name: 'Apply policy'}).click();
    expect((await syncRequest).ok()).toBe(true);
}

test.describe('ABAC - Parent policy apply re-syncs teams', {tag: ['@abac', '@team_membership']}, () => {
    test.setTimeout(240_000);

    let createdTeamIds: string[] = [];
    let createdUserIds: string[] = [];

    test.afterEach(async ({pw}) => {
        const {adminClient} = await pw.getAdminClient();
        for (const id of createdTeamIds) {
            await adminClient.deleteTeam(id).catch(() => {});
        }
        createdTeamIds = [];
        for (const id of createdUserIds) {
            await adminClient.updateUserActive(id, false).catch(() => {});
        }
        createdUserIds = [];
    });

    test('MM-72126 saving a tightened parent rule removes non-qualifying members from its teams right away', async ({
        pw,
    }) => {
        await pw.ensureFeatureFlag('TeamMembershipAccessControl', true);
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        const {adminClient, adminUser} = await pw.getAdminClient();
        if (!adminClient || !adminUser) {
            throw new Error('Admin client not available');
        }
        const suffix = await pw.random.id();

        await ensureDepartmentAttribute(adminClient);

        // # Team T and private channel C, both governed by parent policy P
        const team = await createPrivateTeam(adminClient, suffix);
        createdTeamIds.push(team.id);
        const channel = await createPrivateChannel(adminClient, team.id);

        // # User A (Engineering) and user B (Sales) are members of both T and C
        const userA = await adminClient.createUser(
            {email: `eng${suffix}@sample.mattermost.com`, username: `eng${suffix}`, password: newTestPassword()} as any,
            '',
            '',
        );
        const userB = await adminClient.createUser(
            {
                email: `sales${suffix}@sample.mattermost.com`,
                username: `sales${suffix}`,
                password: newTestPassword(),
            } as any,
            '',
            '',
        );
        createdUserIds.push(userA.id, userB.id);
        await setUserAttribute(adminClient, userA.id, 'Department', 'Engineering');
        await setUserAttribute(adminClient, userB.id, 'Department', 'Sales');
        for (const user of [userA, userB]) {
            await adminClient.addToTeam(team.id, user.id);
            await adminClient.addToChannel(user.id, channel.id);
        }
        await waitForAttributeViewToInclude(adminClient, ENGINEERING_OR_SALES, [userA.id, userB.id]);

        const policy = await createParentMembershipPolicy(adminClient, `Parent P ${suffix}`, ENGINEERING_OR_SALES);
        await assignChannelsToPolicy(adminClient, policy.id, [channel.id]);
        await assignTeamToParentPolicy(adminClient, policy.id, team.id);

        // # The admin has no Department, so take them out of T to keep the sync's
        // # removals to B alone.
        await adminClient.removeFromTeam(team.id, adminUser.id);
        expect(await getTeamMemberIds(adminClient, team.id)).toEqual(expect.arrayContaining([userA.id, userB.id]));

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const page = systemConsolePage.page;

        // # Edit P to Engineering only, then save and apply
        const teamJobsBefore = await getTeamSyncJobIds(adminClient, team.id);
        await saveRuleAndApply(page, policy.id, ENGINEERING_ONLY);

        // * A team sync for T was started by the save
        expect(await getNewTeamSyncJobIds(adminClient, team.id, teamJobsBefore)).toHaveLength(1);

        // * B is removed from channel C
        await expect
            .poll(() => verifyUserInChannel(adminClient, userB.id, channel.id), {
                timeout: 60_000,
                message: 'B should be removed from channel C',
            })
            .toBe(false);

        // * B is removed from team T well before the next periodic team sync; A stays
        await expect
            .poll(() => getTeamMemberIds(adminClient, team.id), {
                timeout: 60_000,
                message: 'B should be removed from team T',
            })
            .not.toContain(userB.id);
        expect(await getTeamMemberIds(adminClient, team.id)).toContain(userA.id);

        // * The team's page shows the sync run
        await page.goto(`/admin_console/user_management/teams/${team.id}`);
        await expect(page.getByText('Last synced just now.')).toBeVisible({timeout: 15_000});
    });

    test('MM-72126 saving a parent rule used only by channels starts no team sync', async ({pw}) => {
        await pw.ensureFeatureFlag('TeamMembershipAccessControl', true);
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        const {adminClient, adminUser} = await pw.getAdminClient();
        if (!adminClient || !adminUser) {
            throw new Error('Admin client not available');
        }
        const suffix = await pw.random.id();

        await ensureDepartmentAttribute(adminClient);

        const team = await createPrivateTeam(adminClient, suffix);
        createdTeamIds.push(team.id);
        const channel = await createPrivateChannel(adminClient, team.id);

        const policy = await createParentMembershipPolicy(
            adminClient,
            `Channel-only P ${suffix}`,
            ENGINEERING_OR_SALES,
        );
        await assignChannelsToPolicy(adminClient, policy.id, [channel.id]);

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Save a rule change on a policy that only channels use
        const policyJobsBefore = await getTeamSyncJobIds(adminClient, policy.id);
        const teamJobsBefore = await getTeamSyncJobIds(adminClient, team.id);
        const channelJobsBefore = await getTeamSyncJobIds(adminClient, channel.id);
        await saveRuleAndApply(systemConsolePage.page, policy.id, ENGINEERING_ONLY);

        // * No team sync is created, for the policy, the channel or the channel's team
        expect(await getNewTeamSyncJobIds(adminClient, policy.id, policyJobsBefore)).toHaveLength(0);
        expect(await getNewTeamSyncJobIds(adminClient, team.id, teamJobsBefore)).toHaveLength(0);
        expect(await getNewTeamSyncJobIds(adminClient, channel.id, channelJobsBefore)).toHaveLength(0);
    });
});
