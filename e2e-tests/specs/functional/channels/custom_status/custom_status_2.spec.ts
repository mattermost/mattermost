// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    defaultCustomStatuses,
    emojiSelector,
    getCustomStatusModal,
    headerStatusEmoji,
    openCustomStatusModal,
    setCustomStatusThroughApi,
} from './custom_status_support';

const customStatus = {
    emoji: 'calendar',
    text: 'In a meeting',
};

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page, team, user, userClient};
}

/**
 * @objective Verify the status dropdown opens from the account menu button.
 */
test('MM-T3836_1 should open status dropdown', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);

    // # Click on the account menu button to open the status dropdown
    const menu = await channelsPage.openUserAccountMenu();

    // * The status dropdown opens
    await expect(menu.container).toBeVisible();

    // # Close the status dropdown
    await page.keyboard.press('Escape');
    await expect(menu.container).not.toBeVisible();
});

/**
 * @objective Verify the custom status modal opens with the 5 default statuses listed.
 */
test('MM-T3836_2 Custom status modal opens with 5 default statuses listed', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Open the custom status modal from the status dropdown
    const modal = await openCustomStatusModal(channelsPage);

    // * All the default suggestions exist
    for (const statusText of defaultCustomStatuses) {
        await expect(modal.suggestions.getByText(statusText, {exact: true})).toBeVisible();
    }
});

/**
 * @objective Verify selecting the "In a meeting" suggestion fills the input and sets the calendar emoji.
 */
test('MM-T3836_3 "In a meeting" is selected with the calendar emoji', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);

    // * The default emoji icon is visible in the custom status input and the input is empty
    await expect(modal.emojiButton.locator('.icon--emoji')).toBeVisible();
    await expect(modal.statusInput).toHaveValue('');

    // # Select a custom status from the suggestions
    await modal.suggestion(customStatus.text).click();

    // * The emoji in the custom status input changed and the selected text is in the input
    await expect(modal.emoji(customStatus.emoji)).toBeVisible();
    await expect(modal.statusInput).toHaveValue(customStatus.text);
});

/**
 * @objective Verify clearing the input removes the selected suggestion and shows all suggestions again.
 */
test('MM-T3836_4 In a meeting is cleared when clicked on "x" in the input', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);
    await modal.suggestion(customStatus.text).click();

    // * The suggestions are not visible
    await expect(modal.suggestions).toHaveCount(0);

    // # Click on the clear button
    await modal.clearInputButton.click();

    // * The input is empty and all the suggestions are visible again
    await expect(modal.statusInput).toHaveValue('');
    for (const statusText of defaultCustomStatuses) {
        await expect(modal.suggestions.getByText(statusText, {exact: true})).toBeVisible();
    }
});

/**
 * @objective Verify selecting the "In a meeting" suggestion again fills the input and sets the calendar emoji.
 */
test('MM-T3836_5 "In a meeting" is selected with the calendar emoji', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);
    await modal.suggestion(customStatus.text).click();
    await modal.clearInputButton.click();

    // * The default emoji icon is visible in the custom status input and the input is empty
    await expect(modal.emojiButton.locator('.icon--emoji')).toBeVisible();
    await expect(modal.statusInput).toHaveValue('');

    // # Select a custom status from the suggestions
    await modal.suggestion(customStatus.text).click();

    // * The emoji in the custom status input changed and the selected text is in the input
    await expect(modal.emoji(customStatus.emoji)).toBeVisible();
    await expect(modal.statusInput).toHaveValue(customStatus.text);
});

/**
 * @objective Verify the custom status is set and its emoji shown in the global header when "Set Status" is clicked.
 */
test('MM-T3836_6 should set custom status when click on Set Status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);
    await modal.suggestion(customStatus.text).click();

    // # Click on the Set Status button
    await modal.setStatusButton.click();

    // * The modal is closed
    await expect(modal.container).not.toBeVisible();

    // * The status is set and the emoji is visible in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
});

/**
 * @objective Verify hovering over the custom status emoji in the global header shows a tooltip with the emoji and text.
 */
test(
    'MM-T3836_7 should display the custom status tooltip when hover on the emoji in LHS header',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page, team, userClient} = await setup(pw);
        await setCustomStatusThroughApi(userClient, customStatus);
        await channelsPage.goto(team.name, 'town-square');

        // # Hover on the custom status emoji in the global header
        await headerStatusEmoji(page).hover();

        // * The custom status tooltip is visible and contains the emoji and text
        const tooltip = page.getByRole('tooltip');
        await expect(tooltip).toBeVisible();
        await expect(tooltip.locator(emojiSelector(customStatus.emoji))).toBeVisible();
        await expect(tooltip).toContainText(customStatus.text);
    },
);

/**
 * @objective Verify clicking the custom status emoji in the global header opens the custom status modal.
 */
test(
    'MM-T3836_8 should open custom status modal when emoji in LHS header is clicked',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page, team, userClient} = await setup(pw);
        await setCustomStatusThroughApi(userClient, customStatus);
        await channelsPage.goto(team.name, 'town-square');

        // * The custom status modal is not open
        const modal = getCustomStatusModal(page);
        await expect(modal.container).not.toBeVisible();

        // # Click on the custom status emoji in the global header
        await headerStatusEmoji(page).click();

        // * The custom status modal is open
        await expect(modal.container).toBeVisible();
    },
);
