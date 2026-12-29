// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the profile popover of a user removed from the team does not offer to add them to a channel.
 */
test('MM-T5 User A & User B (removed from team)', {tag: '@profile_popover'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, team, user: testUser} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Remove the user from the team
    await adminClient.removeFromTeam(team.id, testUser.id);

    // # Log in as the other user and mention the removed user
    const {channelsPage, page} = await pw.testBrowser.login(otherUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`Hi there @${testUser.username} `);

    // # Click on the @ mention
    const lastPost = await channelsPage.getLastPost();
    const mention = lastPost.container.locator(`[data-mention="${testUser.username}"]`);
    await expect(mention).toBeVisible();
    await mention.click();

    // * "Add to a Channel" is not shown
    await expect(page.getByText('Add to a Channel')).toHaveCount(0);
});

/**
 * @objective Verify the profile popover of a user who is not on the current team does not offer to add them to a channel.
 */
test('MM-T8 Add User - UserA & UserB (not on team)', {tag: '@profile_popover'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, user: testUser} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});

    // # Create a new team that only the test user belongs to
    const team = await adminClient.createTeam(await pw.random.team('team', 'Test NoMember'));
    await adminClient.addToTeam(team.id, testUser.id);

    // # Log in as the test user and mention the user who is not on the team
    const {channelsPage, page} = await pw.testBrowser.login(testUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`Hi there @${otherUser.username} `);

    // # Click on the @ mention
    const lastPost = await channelsPage.getLastPost();
    const mention = lastPost.container.locator(`[data-mention="${otherUser.username}"]`);
    await expect(mention).toBeVisible();
    await mention.click();

    // * The profile popover is displayed without "Add to a Channel"
    await channelsPage.userProfilePopover.toBeVisible();
    await expect(page.getByText('Add to a Channel')).toHaveCount(0);
});
