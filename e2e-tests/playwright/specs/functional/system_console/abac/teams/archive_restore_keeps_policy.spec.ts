// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective Archiving a team keeps its membership policy, so a restored team comes back
 *            under the same rule and auto-add setting; only a permanent delete removes the policy.
 * @reference MM-72128
 */

import type {Client4} from '@mattermost/client';

import {expect, newTestPassword, test} from '@mattermost/playwright-lib';

import {
    createPrivateTeam,
    createTeamMembershipPolicy,
    enableTeamMembershipABACConfig,
    ensureDepartmentAttribute,
    getTeamAutoAddMode,
    setUserAttribute,
    waitForAttributeViewToInclude,
} from '../../../channels/team_settings/helpers';

import {addTeamMemberRaw, openTeamConfig, triggerSyncJobAndPoll} from './helpers';

const ENGINEERING = 'user.attributes.Department == "Engineering"';

async function getPolicyStatus(client: Client4, teamId: string): Promise<{status: number; body: any}> {
    const res = await fetch(`${client.getBaseRoute()}/access_control_policies/${teamId}`, {
        headers: {Authorization: `Bearer ${client.getToken()}`},
    });
    let body: any = {};
    try {
        body = await res.json();
    } catch {
        // empty body is fine
    }
    return {status: res.status, body};
}

test.describe('ABAC - Team archive keeps the membership policy', {tag: ['@abac', '@team_membership']}, () => {
    test.setTimeout(180000);

    let createdTeamIds: string[] = [];
    let createdUserIds: string[] = [];

    test.afterEach(async ({pw}) => {
        const {adminClient} = await pw.getAdminClient();
        for (const id of createdTeamIds) {
            try {
                await adminClient.deleteTeam(id);
            } catch {
                // ignore
            }
        }
        createdTeamIds = [];
        for (const id of createdUserIds) {
            try {
                await adminClient.updateUserActive(id, false);
            } catch {
                // ignore
            }
        }
        createdUserIds = [];
    });

    test('MM-72128-T1 a restored team comes back under its membership policy', async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        const {adminClient, adminUser} = await pw.getAdminClient();
        if (!adminUser) {
            throw new Error('Admin user not found');
        }
        const suffix = pw.random.id();

        await enableTeamMembershipABACConfig(adminClient);
        await ensureDepartmentAttribute(adminClient);

        // # Private team T governed by "Department is Engineering" with auto-add on. The creator
        // # leaves so the sync below works on a known member set.
        const team = await createPrivateTeam(adminClient, suffix);
        createdTeamIds.push(team.id);
        await adminClient.removeFromTeam(team.id, adminUser.id);

        const makeUser = async (dept: string, label: string) => {
            const uid = `${label}${suffix}`;
            const user = await adminClient.createUser(
                {email: `${uid}@sample.mattermost.com`, username: uid, password: newTestPassword()} as any,
                '',
                '',
            );
            await setUserAttribute(adminClient, user.id, 'Department', dept);
            createdUserIds.push(user.id);
            return user;
        };
        const eng = await makeUser('Engineering', 'engarch');
        const mkt = await makeUser('Marketing', 'mktarch');
        await waitForAttributeViewToInclude(adminClient, ENGINEERING, [eng.id]);

        await createTeamMembershipPolicy(adminClient, team.id, ENGINEERING, true);

        // # Archive T, then restore it
        await adminClient.deleteTeam(team.id);
        expect((await adminClient.getTeam(team.id)).delete_at).toBeGreaterThan(0);
        await adminClient.unarchiveTeam(team.id);

        // * The policy is still there, with the same rule and auto-add
        const restored = await getPolicyStatus(adminClient, team.id);
        expect(restored.status).toBe(200);
        expect(restored.body.rules?.find((r: any) => r.actions?.includes('membership'))?.expression).toBe(ENGINEERING);
        expect(await getTeamAutoAddMode(adminClient, team.id)).toBe('always');
        expect((await adminClient.getTeam(team.id)).policy_enforced).toBe(true);

        // * System Console shows the team still under the policy
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {page} = systemConsolePage;
        await openTeamConfig(page, team.display_name);
        await expect(page.locator('[data-testid="policy-enforce-toggle-button"]')).toBeChecked({timeout: 15000});

        // * The policy is enforced: a non-qualifying user can't join
        const rejected = await addTeamMemberRaw(adminClient.getToken(), adminClient.getBaseRoute(), team.id, mkt.id);
        expect(rejected.status).toBe(403);

        // * A sync auto-adds the qualifying user
        await triggerSyncJobAndPoll(adminClient, team.id);
        await expect
            .poll(async () => (await adminClient.getTeamMembers(team.id, 0, 100)).map((m: any) => m.user_id), {
                timeout: 30000,
                message: 'the qualifying user should be auto-added to the restored team',
            })
            .toContain(eng.id);
    });

    test('MM-72128-T2 permanently deleting a team removes its membership policy', async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        const {adminClient} = await pw.getAdminClient();
        const suffix = pw.random.id();

        await enableTeamMembershipABACConfig(adminClient);
        await ensureDepartmentAttribute(adminClient);

        // # Archived team with a membership policy
        const team = await createPrivateTeam(adminClient, suffix);
        createdTeamIds.push(team.id);
        await createTeamMembershipPolicy(adminClient, team.id, ENGINEERING, true);
        await adminClient.deleteTeam(team.id);
        expect((await getPolicyStatus(adminClient, team.id)).status).toBe(200);

        // # Permanently delete it
        const patched = await adminClient.patchConfig({ServiceSettings: {EnableAPITeamDeletion: true}});
        try {
            const res = await fetch(`${adminClient.getBaseRoute()}/teams/${team.id}?permanent=true`, {
                method: 'DELETE',
                headers: {Authorization: `Bearer ${adminClient.getToken()}`},
            });
            expect(res.status).toBe(200);
        } finally {
            await patched.restore();
        }
        createdTeamIds = createdTeamIds.filter((id) => id !== team.id);

        // * The policy row is gone
        expect((await getPolicyStatus(adminClient, team.id)).status).toBe(404);
    });
});
