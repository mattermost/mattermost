// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, setupFileServer, test, sendMessageToChannelUrl} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const tags = ['@integrations'];

let imageUrl: string;
let fileServerHostname: string;
setupFileServer().then((serverUrl) => {
    imageUrl = `${serverUrl}/png-image-file.png`;
    fileServerHostname = new URL(serverUrl).hostname;
});

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team, user, userClient} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);
    return {adminClient, adminUser, team, user, userClient, otherUser};
}

async function expectLastPostContains(page: Page, ...texts: string[]) {
    const lastPost = page.getByTestId('postView').last();
    for (const text of texts) {
        await expect(lastPost).toContainText(text);
    }
}

for (const command of ['join', 'open']) {
    const id = command === 'join' ? 'MM-T662' : 'MM-T663';

    /**
     * @objective Verify the /join and /open commands open a private channel for its members, with or without a tilde,
     * and show an error to a user who is not a member.
     */
    test(`${id} /${command} command for private channels`, {tag: tags}, async ({pw}) => {
        const {team, user, userClient, otherUser} = await setup(pw);

        // # User 1 creates a private channel
        const privateChannel = await userClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'private-channel',
                displayName: 'Private Channel',
                type: 'P',
                unique: true,
            }),
        );

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        for (const arg of [privateChannel.name, `~${privateChannel.name}`]) {
            // # The member goes to off-topic and runs the command
            await channelsPage.sidebarLeft.goToItem('off-topic');
            await expect(page).toHaveURL(/\/channels\/off-topic/);
            await channelsPage.postMessage(`/${command} ${arg} `);

            // * The private channel becomes active
            await expect(page).toHaveURL(new RegExp(`/channels/${privateChannel.name}`));
        }

        // # A user who is not a member runs the command
        const other = await pw.testBrowser.login(otherUser);
        await other.channelsPage.goto(team.name, 'off-topic');
        await other.channelsPage.toBeVisible();
        for (const arg of [privateChannel.name, `~${privateChannel.name}`]) {
            await other.channelsPage.sidebarLeft.goToItem('off-topic');
            await other.channelsPage.postMessage(`/${command} ${arg} `);

            // * An error message from System is shown
            await expectLastPostContains(other.page, 'An error occurred while joining the channel.', 'System');
        }
    });
}

/**
 * @objective Verify /msg sends a direct message and keeps the user in the same team, in two different teams.
 */
test('MM-T687 /msg', {tag: tags}, async ({pw}) => {
    const {adminClient, team, user, otherUser} = await setup(pw);
    const team2 = await adminClient.createTeam(await pw.random.team('test-team', 'Test Team', 'O', true));
    await adminClient.addToTeam(team2.id, user.id);
    await adminClient.addToTeam(team2.id, otherUser.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    const dmItemId = [user.id, otherUser.id].sort().join('__');

    for (const [index, currentTeam] of [team, team2].entries()) {
        const message = index === 0 ? 'First message' : 'Second message';
        await channelsPage.goto(currentTeam.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post the /msg command
        await channelsPage.postMessage(`/msg @${otherUser.username} ${message} `);

        // * The user stays in the same team, in the DM channel with the other user
        await expect(page).toHaveURL(new RegExp(`/${currentTeam.name}/messages/@${otherUser.username}`));
        await expect(
            page.locator('.SidebarChannel.active').filter({has: page.locator(`#sidebarItem_${dmItemId}`)}),
        ).toBeVisible();

        // * The last message is written by user 1 and has the correct text
        await expectLastPostContains(page, message, user.username);
    }
});

/**
 * @objective Verify /expand makes image link previews expand by default.
 */
test('MM-T688 /expand', {tag: tags}, async ({pw}) => {
    const {adminClient, team, user} = await setup(pw);
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {EnableLinkPreviews: true, AllowedUntrustedInternalConnections: fileServerHostname},
    });
    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post the command
        await channelsPage.postMessage('/expand ');

        // * A system post confirms the new setting
        await expectLastPostContains(page, 'Image links now expand by default', 'System');

        // # Post an image link
        await channelsPage.postMessage(imageUrl);
        const post = await channelsPage.centerView.getPostByText(imageUrl);

        // * The preview is expanded and visible
        await expect(post.container.getByLabel('Toggle Embed Visibility')).toHaveAttribute('data-expanded', 'true');
        await expect(post.container.getByLabel('file thumbnail')).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify the slash autocomplete matches a capital letter and /collapse collapses image previews.
 */
test('MM-T689 capital letter autocomplete, /collapse', {tag: tags}, async ({pw}) => {
    const {adminClient, team, user} = await setup(pw);
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {EnableLinkPreviews: true, AllowedUntrustedInternalConnections: fileServerHostname},
    });
    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post an image link and open its thread in the RHS
        await channelsPage.postMessage(imageUrl);
        const post = await channelsPage.centerView.getPostByText(imageUrl);
        await post.reply();
        const rhs = channelsPage.sidebarRight;
        await rhs.toBeVisible();

        // # Type an uppercase letter in the reply box
        await rhs.postCreate.input.fill('/C');

        // * The collapse option exists in the autocomplete; select it
        await rhs.postCreate.suggestionList.getByText('collapse').first().click();

        // # Send the command
        await rhs.postCreate.input.press('Enter');

        // * The RHS preview is collapsed and its thumbnail hidden
        const rhsPost = rhs.container.getByTestId('rhsPostView').first();
        await expect(rhsPost.getByLabel('Toggle Embed Visibility')).toHaveAttribute('data-expanded', 'false');
        await expect(rhsPost.getByLabel('file thumbnail')).toHaveCount(0);

        // * A system post confirms the new setting
        await expect(page.getByText('Image links now collapse by default').first()).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a slash command that responds with an ephemeral message shows it from the webhook bot.
 */
test('MM-T705 Ephemeral message', {tag: tags}, async ({pw, request}) => {
    await pw.requireWebhook(request);
    const {adminClient, adminUser, team} = await setup(pw);
    const offTopic = (await adminClient.getMyChannels(team.id)).find((ch) => ch.name === 'off-topic')!;
    await adminClient.addToTeam(team.id, adminUser.id).catch(() => undefined);
    const trigger = 'test-ephemeral';
    const commandUrl = sendMessageToChannelUrl(offTopic.id);

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # Create the slash command through the integrations pages
    await page.goto(`/${team.name}/integrations/commands/add`);
    await page.locator('#displayName').fill(`Test${pw.random.id()}`);
    await page.locator('#trigger').fill(trigger);
    await page.locator('#url').fill(commandUrl);
    await page.locator('#saveCommand').click();
    await page.locator('#doneButton').click();
    await page.getByText('Back to Mattermost').click();
    await channelsPage.toBeVisible();

    // # Post the slash command
    await channelsPage.postMessage(`/${trigger} `);

    // * The response comes from the bot and contains "Hello World"
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText('BOT', {exact: true})).toBeVisible();
    await expect(lastPost.container.getByText('Hello World')).toBeVisible();
});
