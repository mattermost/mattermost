// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a team admin can page through the Manage Members list with the Next and Previous buttons.
 */
test(
    'MM-T384 Team Admin can use Next button to page through list in Manage Members',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const requiredMembersCount = 60;

        // # Add enough users to the team to have exactly 60 members (admin-created users plus the test user)
        const current = await adminClient.getTeamMembers(team.id, 0, 200);
        const missing = requiredMembersCount - current.length;
        const newUserIds: string[] = [];
        for (let i = 0; i < missing; i += 10) {
            const batch = await Promise.all(
                Array.from({length: Math.min(10, missing - i)}, async () => {
                    const created = await adminClient.createUser(await pw.random.user(), '', '');
                    return created.id;
                }),
            );
            newUserIds.push(...batch);
        }
        for (let i = 0; i < newUserIds.length; i += 20) {
            await adminClient.addUsersToTeam(team.id, newUserIds.slice(i, i + 20));
        }

        // # Promote the test user to team admin
        await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the team menu and click 'Manage members'
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickManageMembers();

        // * The Manage Members modal is shown with the first page of members
        const modal = page.locator('#teamMembersModal');
        await expect(modal).toBeVisible();
        const total = modal.locator('#searchableUserListTotal');
        await expect(total).toContainText('1 - 50 members of 60 total');

        // # Click Next
        await modal.locator('#searchableUserListNextBtn').click();

        // * The list advances by one page
        await expect(total).toContainText('51 - 60 members of 60 total');

        // # Click Previous
        await modal.locator('#searchableUserListPrevBtn').click();

        // * The list goes back by one page
        await expect(total).toContainText('1 - 50 members of 60 total');
    },
);
