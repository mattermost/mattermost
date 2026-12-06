// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

async function elementPostId(container: {getAttribute: (name: string) => Promise<string | null>}) {
    let id = '';
    await expect
        .poll(async () => {
            const raw = (await container.getAttribute('id')) ?? '';
            id = raw.slice(raw.indexOf('_') + 1);
            return /^[a-z0-9]{26}$/.test(id);
        })
        .toBe(true);
    return id;
}

/**
 * @objective Verify pressing Enter sends a plain text message into the channel.
 */
test('MM-T2132 - Message sends: just text', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, `Send ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    const message = 'Hello';

    // # Open the channel and send a text message with Enter
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const composer = channelsPage.centerView.postCreate;
    await composer.typeMessage(message);
    await expect(composer.input).toContainText(message);
    const editable = composer.input.locator('[contenteditable="true"]');
    const target = (await editable.count()) > 0 ? editable : composer.input;
    await target.press('Enter');

    // * Verify the message is in the channel. The editor can send the previous draft if Enter lands first.
    await expect(channelsPage.centerView.container.getByTestId('postView').filter({hasText: message})).toBeVisible();
});

/**
 * @objective Verify the reply button stays disabled until the reply box has text.
 */
test(
    'MM-T2133 - Reply arrow opens RHS with Reply button disabled until text entered',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, `Reply button ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);

        // # Post a message and open Reply from the post menu
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`root ${pw.random.id()}`);
        const root = await channelsPage.getLastPost();
        await root.hover();
        await root.postMenu.openDotMenu();
        await channelsPage.postDotMenu.replyMenuItem.click();

        // * Verify the RHS is open and Reply is disabled
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.postCreate.sendMessageButton).toBeDisabled();

        // # Type one character
        await channelsPage.sidebarRight.postCreate.writeMessage('A');

        // * Verify Reply is enabled
        await expect(channelsPage.sidebarRight.postCreate.sendMessageButton).toBeEnabled();

        // # Clear the reply box and close the RHS
        await channelsPage.sidebarRight.postCreate.input.fill('');
        await expect(channelsPage.sidebarRight.postCreate.sendMessageButton).toBeDisabled();
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify a sent reply shows in the RHS and the center and increments the reply count.
 */
test(
    'MM-T2134 - Reply to message displays in RHS and center and shows reply count',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const patched = await adminClient.patchConfig({
            ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED},
        });

        try {
            const channel = await adminClient.createPublicChannel(team.id, `Reply count ${pw.random.id()}`);
            await adminClient.addToChannel(user.id, channel.id);
            const message = 'reply1';

            // # Post a root message and reply from the thread
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage(`root ${pw.random.id()}`);
            const root = await channelsPage.getLastPost();
            const rootId = await root.getId();
            await root.reply();
            await channelsPage.sidebarRight.toBeVisible();
            await channelsPage.sidebarRight.postCreate.writeMessage(message);
            await channelsPage.sidebarRight.postCreate.sendMessage();
            const rhsReply = await channelsPage.sidebarRight.getLastPost();
            const replyId = await elementPostId(rhsReply.container);

            // * Verify the reply is in the center, the RHS, and the reply count is 1
            await (await channelsPage.centerView.getPostById(replyId)).toContainText(message);
            await expect(page.locator(`#rhsPostMessageText_${replyId}`)).toHaveText(message);
            await expect(page.locator(`#CENTER_commentIcon_${rootId}`)).toContainText('1');
            await channelsPage.sidebarRight.close();
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify a thread opened from the reply icon accepts another reply in the center and the RHS.
 */
test('MM-T2135 - Can open reply thread from reply count arrow and reply', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, user, team} = await pw.initSetup();
    const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

    try {
        const channel = await adminClient.createPublicChannel(team.id, `Reply arrow ${pw.random.id()}`);
        await adminClient.addToChannel(user.id, channel.id);
        const root = await userClient.createPost({channel_id: channel.id, message: `root ${pw.random.id()}`});
        await userClient.createPost({channel_id: channel.id, message: 'reply1', root_id: root.id});
        const message = 'reply2';

        // # Open the thread from the reply icon and send another reply with Enter
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await page.locator(`#CENTER_commentIcon_${root.id}`).click();
        await channelsPage.sidebarRight.toBeVisible();
        await channelsPage.sidebarRight.postCreate.writeMessage(message);
        await channelsPage.sidebarRight.postCreate.input.press('Enter');
        const rhsReply = await channelsPage.sidebarRight.getLastPost();
        const replyId = await elementPostId(rhsReply.container);

        // * Verify the new reply is in the center and the RHS
        await (await channelsPage.centerView.getPostById(replyId)).toContainText(message);
        await expect(page.locator(`#rhsPostMessageText_${replyId}`)).toHaveText(message);
        await channelsPage.sidebarRight.close();
    } finally {
        await patched.restore();
    }
});

/**
 * @objective Verify a reply sent from the RHS while another channel is in the center stays on that channel and leaves the original read.
 */
test('MM-T2136 - Reply in RHS with different channel open in center', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const main = await adminClient.createPublicChannel(team.id, `Main ${pw.random.id()}`);
    const other = await adminClient.createPublicChannel(team.id, `Other ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, main.id);
    await adminClient.addToChannel(user.id, other.id);

    // # Open a reply thread, then switch the center channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, main.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`root ${pw.random.id()}`);
    const root = await channelsPage.getLastPost();
    await root.hover();
    await root.postMenu.openDotMenu();
    await channelsPage.postDotMenu.replyMenuItem.click();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarLeft.goToItem(other.name);
    await channelsPage.centerView.header.toHaveTitle(other.display_name);

    // # Send the reply from the RHS
    await channelsPage.sidebarRight.postMessage('reply3');

    // * Verify the center channel is unchanged and the original channel is not unread
    await channelsPage.centerView.header.toHaveTitle(other.display_name);
    await channelsPage.sidebarLeft.assertItemRead(main.name);
    await channelsPage.sidebarRight.close();
});
