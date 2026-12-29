// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a new team for the user, opens its Off-Topic channel and returns what the removal specs need.
 */
async function createTeamAndMoveToOffTopic(pw: PlaywrightExtended) {
    const {adminClient, user, userClient} = await pw.initSetup();

    // # Start with a new team
    const team = await userClient.createTeam(await pw.random.team('team', 'Team', 'O', true));
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);

    // # Click on Off Topic
    await channelsPage.sidebarLeft.goToItem('off-topic');

    // * The channel changed
    await channelsPage.expectOnTeamChannel(team.name, 'off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

    return {adminClient, team, user, offTopic, channelsPage, page};
}

/**
 * Dismisses the removed-from-channel modal and verifies the user landed back in Town Square.
 */
async function verifyRedirectedToTownSquare(
    {channelsPage, page}: Awaited<ReturnType<typeof createTeamAndMoveToOffTopic>>,
    teamName: string,
) {
    // # Dismiss the modal informing the user they were removed
    await page.locator('#removedChannelBtn').click();

    // * The channel changed back to Town Square
    await channelsPage.expectOnTeamChannel(teamName, 'town-square');
    await channelsPage.centerView.header.toHaveTitle('Town Square');

    // * Off-Topic has been removed from the sidebar
    await expect(channelsPage.sidebarLeft.container.locator('#sidebarItem_off-topic')).toHaveCount(0);
}

/**
 * @objective Verify the user is redirected to the last channel when removed from the channel they are viewing.
 */
test(
    'should be redirected to last channel when a user is removed from their current channel',
    {tag: '@websocket'},
    async ({pw}) => {
        const {adminClient, team, user, offTopic, channelsPage} = await createTeamAndMoveToOffTopic(pw);

        // # Remove the user from the current channel
        await adminClient.removeFromChannel(user.id, offTopic.id);

        // * The channel changed back to Town Square
        await channelsPage.expectOnTeamChannel(team.name, 'town-square');
        await channelsPage.centerView.header.toHaveTitle('Town Square');
    },
);

/**
 * @objective Verify recent mentions of a channel are removed from the right-hand side when the user is removed from that channel.
 */
test('should remove mentions from RHS', {tag: '@websocket'}, async ({pw}) => {
    const setup = await createTeamAndMoveToOffTopic(pw);
    const {adminClient, team, user, offTopic, channelsPage} = setup;

    // # Post a unique message with a mention of the user
    const message = `${Date.now()} - mention to @${user.username}`;
    await channelsPage.postMessage(message);
    await channelsPage.centerView.waitUntilLastPostContains(message);

    // # Open the recent mentions in the right-hand side
    await channelsPage.globalHeader.openRecentMentions();

    // * The message is shown in the right-hand side
    await expect(channelsPage.sidebarRight.container.getByText(message)).toBeVisible();

    // # Remove the user from the channel
    await adminClient.removeFromChannel(user.id, offTopic.id);
    await verifyRedirectedToTownSquare(setup, team.name);

    // * The message is no longer in the right-hand side
    await expect(channelsPage.sidebarRight.container.getByText(message)).toHaveCount(0);
});

/**
 * @objective Verify saved posts of a channel are removed from the right-hand side when the user is removed from that channel.
 */
test('should remove saved posts from RHS', {tag: '@websocket'}, async ({pw}) => {
    const setup = await createTeamAndMoveToOffTopic(pw);
    const {adminClient, team, user, offTopic, channelsPage} = setup;

    // # Post a unique message and save it
    const message = `${Date.now()} - post to save`;
    await channelsPage.postMessage(message);
    const post = await channelsPage.centerView.getPostByText(message);
    await post.hover();
    await post.postMenu.saveButton.click();

    // # Open the saved messages in the right-hand side
    await channelsPage.globalHeader.openSavedMessages();

    // * The message is shown in the right-hand side
    await expect(channelsPage.sidebarRight.container.getByText(message)).toBeVisible();

    // # Remove the user from the channel
    await adminClient.removeFromChannel(user.id, offTopic.id);
    await verifyRedirectedToTownSquare(setup, team.name);

    // * The message is no longer in the right-hand side
    await expect(channelsPage.sidebarRight.container.getByText(message)).toHaveCount(0);
});
