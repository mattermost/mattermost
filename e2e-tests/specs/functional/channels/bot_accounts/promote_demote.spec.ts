// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createBot} from './bot_helpers2';

/**
 * @objective Verify a bot that is a team member can be promoted to team admin from the Manage Members modal.
 */
test('MM-T1819 Promote a BOT to team admin', {tag: ['@bot_accounts', '@domain_restriction']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await pw.initSetup();

    // # Restrict account creation domains as the original scenario does, and restore it afterwards
    const patched = await adminClient.patchConfig({TeamSettings: {RestrictCreationToDomains: 'sample.mattermost.com'}});
    try {
        // # Add a bot to the team
        const bot = await createBot(adminClient, pw.random.id());
        await adminClient.addToTeam(team.id, bot.user_id);

        // # Log in as an admin, open the team menu and click Manage members
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.manageMembers.click();

        // # Find the bot
        const modal = page.locator('#teamMembersModal');
        await expect(modal.locator('.more-modal__row').first()).toBeVisible();
        await modal.locator('#searchUsersInput').fill(bot.username);
        await expect(modal.locator('.more-modal__row')).toHaveCount(1);

        // # Open the bot member dropdown and promote the bot to team admin. The list re-renders while the member roles
        // load, which can detach the menu, so open it again until the item is clicked.
        const memberDropdown = modal.locator(`#teamMembersDropdown_${bot.username}`);
        await expect(memberDropdown).toContainText('Member');
        const makeTeamAdmin = page.getByRole('menuitem', {name: 'Make Team Admin'});
        await expect(async () => {
            if (!(await makeTeamAdmin.isVisible())) {
                await memberDropdown.click();
            }
            await makeTeamAdmin.click({timeout: 2000});
        }).toPass();

        // * Verify the bot was promoted
        await expect(memberDropdown).toContainText('Team Admin');
    } finally {
        await patched.restore();
    }
});
