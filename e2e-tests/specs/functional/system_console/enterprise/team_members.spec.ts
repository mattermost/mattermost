// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const user2 = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, user2.id);
    await adminClient.addToTeam(team.id, adminUser!.id);
    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
    return {adminUser: adminUser!, team, user1: user, user2, systemConsolePage};
}

test.describe('Team members test', () => {
    /**
     * @objective Verify an invalid team URL in the System Console falls back to the teams listing.
     *
     * @precondition
     * Server has an enterprise license
     */
    test("Teams - can't navigate to invalid URL", {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {systemConsolePage} = await setup(pw);

        // # Visit the invalid URL
        await systemConsolePage.teams.gotoInvalid();

        // * The teams listing is shown (subroute not matched)
        await expect(systemConsolePage.teams.listHeading).toBeVisible();
    });

    /**
     * @objective Verify the team members block is hidden once team sync with groups is enabled.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'Team members block is only visible when team is not group synced',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {systemConsolePage, team} = await setup(pw);

            // # Visit the team page
            await systemConsolePage.teams.goto(team.id);

            // * The members block is visible on a non group synced team
            const members = systemConsolePage.teams.membersBlock;
            await members.toBeVisible();

            // # Click the sync group members switch
            await systemConsolePage.teamChannelConfiguration.syncGroupSwitch.set(true);

            // * The members block is no longer visible
            await expect(members.container).toHaveCount(0);
        },
    );

    /**
     * @objective Verify the team members block can search, remove and add users and modify their roles.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'Team members block can search for users, remove users, add users and modify their roles',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {adminUser, team, user1, user2, systemConsolePage} = await setup(pw);

            // # Visit the team page
            await systemConsolePage.teams.goto(team.id);
            const members = systemConsolePage.teams.membersBlock;
            await members.toBeVisible();

            // # Search for user1 and remove the only visible user
            await members.searchFor(user1.email);
            await members.removeOnlyVisibleUser();

            // # Attempt to save
            await members.saveButton.click();

            // * The confirmation modal contains the right message
            await expect(members.confirmModal.body).toContainText('1 user will be removed.');
            await expect(members.confirmModal.body).toContainText('Are you sure you wish to remove this user?');

            // # Cancel
            await members.confirmModal.cancelButton.click();

            // # Search for user2 and remove the only visible user
            await members.searchFor(user2.email);
            await members.removeOnlyVisibleUser();

            // # Attempt to save
            await members.saveButton.click();

            // * The confirmation modal contains the right message
            await expect(members.confirmModal.body).toContainText('2 users will be removed.');
            await expect(members.confirmModal.body).toContainText('Are you sure you wish to remove these users?');

            // # Confirm save
            await members.confirmModal.confirmButton.click();

            // * The members block is gone, meaning the save succeeded and the user was redirected
            await expect(members.container).toHaveCount(0);

            // # Visit the team page again and search for the removed users
            await systemConsolePage.teams.goto(team.id);
            await members.searchFor(user1.email);

            // * No matching users are found
            await expect(members.rows).toContainText('No users found');
            await members.searchFor(user2.email);
            await expect(members.rows).toContainText('No users found');

            // # Open the add members modal and add both users
            await members.addUsersThroughModal([user1, user2]);

            // # Search for user1
            await members.searchFor(user1.email);

            // * The user is added and marked as New
            await expect(members.rows).toContainText(user1.email);
            await expect(members.rows).toContainText('New');

            // # Make user1 a team admin
            await members.selectRole(user1.username, 'Make Team Admin');

            // # Search for user2
            await members.searchFor(user2.email);

            // * The user is added and marked as New
            await expect(members.rows).toContainText(user2.email);
            await expect(members.rows).toContainText('New');

            // # Search for the sysadmin
            await members.searchFor(adminUser.email);

            // * Only relevant search results are returned
            await expect(members.rows).toContainText(adminUser.email);

            // # Save
            await members.save();

            // # Visit the team page and search for user1
            await systemConsolePage.teams.goto(team.id);
            await members.searchFor(user1.email);

            // * The user is saved as a team admin
            await expect(members.rows).toContainText(user1.email);
            await expect(members.rows).not.toContainText('New');
            await expect(members.rows).toContainText('Team Admin');

            // # Make the user a regular member again
            await members.selectRole(user1.username, 'Make Team Member');

            // * The user is a regular member
            await expect(members.rows).toContainText('Member');
            await expect(members.rows).not.toContainText('Team Admin');

            // # Search for user2
            await members.searchFor(user2.email);

            // * The user is saved as a regular member
            await expect(members.rows).toContainText(user2.email);
            await expect(members.rows).not.toContainText('New');
            await expect(members.rows).toContainText('Member');

            // # Save
            await members.save();
        },
    );
});
