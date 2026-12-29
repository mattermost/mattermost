// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    emojiSelector,
    getCustomStatusModal,
    headerStatusEmoji,
    openCustomStatusModal,
    setCustomStatusThroughApi,
} from './custom_status_support';

const customStatus = {
    emoji: 'grinning',
    text: 'Busy',
};

/**
 * Logs in a user with the "Busy" custom status already set and opens town square.
 */
async function setup(pw: PlaywrightExtended, {withStatus = true} = {}) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});
    if (withStatus) {
        await setCustomStatusThroughApi(userClient, customStatus);
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page, user};
}

async function postHelloWorld(channelsPage: Awaited<ReturnType<typeof setup>>['channelsPage']) {
    await channelsPage.postMessage('Hello World!');
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('Hello World!');

    return lastPost;
}

/**
 * @objective Verify a custom status can be set through the modal.
 */
test('MM-T3850_1 set a status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw, {withStatus: false});
    const modal = await openCustomStatusModal(channelsPage);

    // # Type the custom status text in the custom status modal input
    await modal.statusInput.fill(customStatus.text);

    // # Select an emoji from the emoji picker and set the status
    await modal.emojiButton.click();
    await modal.emojiPickerItem(customStatus.emoji).click();
    await modal.setStatusButton.click();

    // * The custom status modal is closed
    await expect(getCustomStatusModal(channelsPage.page).container).not.toBeVisible();
});

/**
 * @objective Verify the custom status emoji shows in the global header.
 */
test('MM-T3850_2 should display the custom status emoji in LHS header', {tag: '@custom_status'}, async ({pw}) => {
    const {page} = await setup(pw);

    // # Look at the global header

    // * The custom status emoji is visible in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
});

/**
 * @objective Verify the custom status emoji shows in the post header of the user's own posts.
 */
test('MM-T3850_3 should show custom status emoji in the post header', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Post a message in the current channel
    const lastPost = await postHelloWorld(channelsPage);

    // * The custom status emoji is visible in the post header
    await expect(lastPost.container.locator(emojiSelector(customStatus.emoji))).toBeVisible();
});

/**
 * @objective Verify the custom status emoji shows in the header of the root post in the right-hand side.
 */
test('MM-T3850_4 should show custom status emoji in the RHS post header', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const lastPost = await postHelloWorld(channelsPage);

    // # Hover on the last post by the current user and click on the Reply button
    await lastPost.reply();
    await channelsPage.sidebarRight.toBeVisible();

    // * The custom status emoji is visible in the RHS post header
    await expect(channelsPage.sidebarRight.container.locator(emojiSelector(customStatus.emoji)).first()).toBeVisible();
});

/**
 * @objective Verify the profile popover shows the full custom status with its emoji.
 */
test('MM-T3850_5 should show full custom status in the user popover', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const lastPost = await postHelloWorld(channelsPage);

    // # Open the profile popover from the post header of the last post
    const popover = await channelsPage.openProfilePopover(lastPost);

    // * The profile popover contains the custom status text and emoji
    const status = popover.container.locator('#user-popover-status');
    await expect(status).toContainText(customStatus.text);
    await expect(status.locator(emojiSelector(customStatus.emoji))).toBeVisible();
});

/**
 * @objective Verify the custom status emoji shows next to the user in the channel members list.
 */
test(
    'MM-T3850_6 should show custom status emoji next to username in the channel members list',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);

        // # Open the channel members in the right-hand side
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        await channelsPage.sidebarRight.toBeVisible();

        // * The custom status emoji is visible next to the username of the current user
        await expect(
            channelsPage.sidebarRight.container.locator(emojiSelector(customStatus.emoji)).first(),
        ).toBeVisible();
    },
);

/**
 * @objective Verify the custom status emoji shows next to the user in the channel members list opened from the channel header.
 */
test(
    'MM-T3850_7 should show custom status emoji next to username in the channel members list opened from the header',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, user} = await setup(pw);

        // # Click the members button in the channel header to open the channel members in the right-hand side
        await channelsPage.centerView.header.container.locator('#member_rhs').click();
        await channelsPage.sidebarRight.toBeVisible();

        // * The custom status emoji is visible next to the username of the current user in the members list
        const member = channelsPage.sidebarRight.container.getByTestId(/^memberline-/).filter({hasText: user.username});
        await expect(member.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    },
);

/**
 * @objective Verify the custom status emoji shows next to the user in the team members modal.
 */
test(
    'MM-T3850_8 should show custom status emoji next to username in the team members modal',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page, user} = await setup(pw);

        // # Open the team menu and click on the members item ("View members" for a team member, "Manage members" for an admin)
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.container.getByRole('menuitem', {name: /^(View|Manage) members$/}).click();
        const modal = page.locator('#teamMembersModal');
        await expect(modal).toBeVisible();

        // # Search for the current user's username
        await modal.locator('#searchUsersInput').fill(user.username);

        // * The custom status emoji is visible next to the username of the current user
        await expect(modal.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    },
);

/**
 * @objective Verify the custom status emoji shows next to the user in the direct messages modal.
 */
test(
    'MM-T3850_9 should show custom status emoji next to username in the more direct messages modal',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, user} = await setup(pw);

        // # Click on the + button for Direct messages and search for the current user's username
        await channelsPage.sidebarLeft.openDirectMessageButton.click();
        const modal = channelsPage.directChannelsModal;
        await modal.toBeVisible();
        await modal.fillSearchInput(user.username);

        // * The custom status emoji is visible next to the username of the current user
        await expect(modal.getUserResult(user.username)).toBeVisible();
        await expect(modal.results.locator(emojiSelector(customStatus.emoji)).first()).toBeVisible();
    },
);

/**
 * @objective Verify the custom status shows in the channel header and the sidebar of a direct message with oneself.
 */
test(
    'MM-T3850_10 should show custom status emoji next to username in DM in LHS Direct Messages section and full custom status in channel header',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, user} = await setup(pw);

        // # Open the direct message with oneself from the Direct Messages modal
        await channelsPage.sidebarLeft.openDirectMessageButton.click();
        await channelsPage.directChannelsModal.toBeVisible();
        await channelsPage.directChannelsModal.openSelfDirectMessage(user.username);

        // * The custom status text and emoji are displayed in the channel header
        const headerStatus = channelsPage.centerView.header.container.locator('.header-status__text');
        await expect(headerStatus).toContainText(customStatus.text);
        await expect(headerStatus.locator(emojiSelector(customStatus.emoji))).toBeVisible();

        // * The custom status emoji is visible along with the username in the sidebar Direct Messages section
        const selfDm = channelsPage.sidebarLeft.container.locator('.SidebarLink').filter({hasText: '(you)'});
        await expect(selfDm.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    },
);

/**
 * @objective Verify the custom status emoji shows next to the user in the slash command autocomplete.
 */
test('MM-T3850_11 should show custom status emoji at autocomplete', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, user} = await setup(pw);
    const postCreate = channelsPage.centerView.postCreate;

    // # Type /message @[username]
    await postCreate.input.pressSequentially(`/message @${user.username}`);

    // * The autocomplete shows the user along with the custom status emoji
    const firstSuggestion = postCreate.suggestionOptions.first();
    await expect(firstSuggestion).toContainText(`@${user.username}`);
    await expect(firstSuggestion.locator(emojiSelector(customStatus.emoji))).toBeVisible();
});

/**
 * @objective Verify the custom status emoji shows next to the user in the channel switcher.
 */
test('MM-T3850_12 should show custom status emoji at channel switcher', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, user} = await setup(pw);

    // # Open Find Channels and type the username
    await channelsPage.sidebarLeft.findChannelButton.click();
    const modal = channelsPage.findChannelsModal;
    await modal.toBeVisible();
    await modal.input.fill(user.username);

    // * The custom status is shown next to the username in the channel switcher
    const result = modal.getResult(user.username);
    await expect(result).toBeVisible();
    await expect(result.locator(emojiSelector(customStatus.emoji))).toBeVisible();
});
