// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    emojiSelector,
    getCustomStatusModal,
    headerStatusEmoji,
    openCustomStatusModal,
    setCustomStatusThroughApi,
    setCustomStatusThroughModal,
} from './custom_status_support';

const customStatus = {
    emoji: 'grinning',
    text: 'Busy',
};

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page, userClient};
}

/**
 * @objective Verify typing a status text changes the emoji to the speech balloon.
 */
test(
    'MM-T3846_1 should change the emoji to speech balloon when typed in the input',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const modal = await openCustomStatusModal(channelsPage);

        // * The default emoji icon is visible in the custom status input
        await expect(modal.emojiButton.locator('.icon--emoji')).toBeVisible();

        // # Type the status text in the input
        await modal.statusInput.fill(customStatus.text);

        // * The speech balloon emoji is now visible in the custom status input
        await expect(modal.emoji('speech_balloon')).toBeVisible();
    },
);

/**
 * @objective Verify the emoji picker opens when the emoji button is clicked.
 */
test(
    'MM-T3846_2 should display the emoji picker when clicked on the emoji button',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const modal = await openCustomStatusModal(channelsPage);

        // # Click on the emoji button in the custom status input
        await modal.emojiButton.click();

        // * The emoji picker overlay opens
        await expect(modal.emojiPicker).toBeVisible();
    },
);

/**
 * @objective Verify selecting an emoji from the emoji picker closes the picker and sets the emoji in the input.
 */
test('MM-T3846_3 should select the emoji from the emoji picker', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);
    await modal.emojiButton.click();

    // * The emoji picker is open
    await expect(modal.emojiPicker).toBeVisible();

    // # Select the emoji from the emoji picker overlay
    await modal.emojiPickerItem(customStatus.emoji).click();

    // * The emoji picker is closed
    await expect(modal.emojiPicker).not.toBeVisible();

    // * The selected emoji is set in the custom status input emoji button
    await expect(modal.emoji(customStatus.emoji)).toBeVisible();
});

/**
 * @objective Verify the custom status is set and its emoji shown in the global header when "Set Status" is clicked.
 */
test('MM-T3846_4 should set custom status when click on Set Status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);
    await modal.statusInput.fill(customStatus.text);
    await modal.emojiButton.click();
    await modal.emojiPickerItem(customStatus.emoji).click();

    // # Click on the Set Status button
    await modal.setStatusButton.click();

    // * The custom status modal is closed
    await expect(modal.container).not.toBeVisible();

    // * The correct custom status emoji is displayed in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
});

/**
 * @objective Verify the custom status text and emoji are shown in the status dropdown.
 */
test(
    'MM-T3846_5 should show custom status with emoji in the status dropdown',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, userClient} = await setup(pw);
        await setCustomStatusThroughApi(userClient, customStatus);
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        // # Open the account menu
        const menu = await channelsPage.openUserAccountMenu();

        // * The correct custom status text and emoji are displayed in the status dropdown
        await expect(menu.container.getByText(customStatus.text)).toBeVisible();
        await expect(menu.container.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    },
);

/**
 * @objective Verify a previously set status is first in the Recents list of the custom status modal.
 */
test(
    'MM-T3846_6 should show previously set status in the first position in Recents list',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);

        // # Click on the custom status in the status dropdown
        const modal = await openCustomStatusModal(channelsPage, customStatus.text);

        // * The previously set status is first in the Recents list along with the correct emoji
        const firstRecent = modal.recentRows.first();
        await expect(firstRecent).toContainText(customStatus.text);
        await expect(firstRecent.locator(emojiSelector(customStatus.emoji))).toBeVisible();
    },
);

/**
 * @objective Verify selecting the first Recents entry and clicking "Set Status" sets the same status again.
 */
test(
    'MM-T3846_7 should set the same status again when clicked on the Set status',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);
        await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);
        const modal = await openCustomStatusModal(channelsPage, customStatus.text);

        // # Select the first suggestion from the Recents list and set the status
        await modal.recentRows.first().click();
        await modal.setStatusButton.click();

        // * The custom status modal is closed
        await expect(modal.container).not.toBeVisible();

        // * The correct custom status emoji is displayed in the global header
        await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
    },
);

/**
 * @objective Verify the custom status is cleared when "Clear Status" is clicked.
 */
test(
    'MM-T3846_8 should clear the status when clicked on Clear status button',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);
        await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);

        // # Open the custom status modal from the status dropdown and click on "Clear Status"
        const modal = await openCustomStatusModal(channelsPage, customStatus.text);
        await expect(page.getByRole('dialog', {name: 'Set a status'})).toBeVisible();
        await modal.clearStatusButton.click();
        await expect(getCustomStatusModal(page).container).not.toBeVisible();

        // # Open the account menu
        const menu = await channelsPage.openUserAccountMenu();

        // * The custom status text is not displayed in the status dropdown
        await expect(menu.container.getByText(customStatus.text)).toHaveCount(0);
        await expect(headerStatusEmoji(page)).toHaveCount(0);
    },
);
