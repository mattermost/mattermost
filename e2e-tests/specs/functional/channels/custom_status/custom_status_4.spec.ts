// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    emojiSelector,
    headerStatusEmoji,
    openCustomStatusModal,
    setCustomStatusThroughModal,
} from './custom_status_support';

const customStatus = {
    emoji: 'grinning',
    text: 'Busy',
};

const defaultStatus = {
    emoji: 'calendar',
    text: 'In a meeting',
};

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page};
}

/**
 * @objective Verify a custom status can be set with text and an emoji from the picker.
 */
test('MM-T3847_1 set a status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);

    // # Set a custom status with text and an emoji from the emoji picker
    await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);

    // * The custom status emoji is visible in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
});

/**
 * @objective Verify the status that was set is at the top of the Recents list after clearing the modal input.
 */
test('MM-T3847_2 should show status in the top in the Recents list', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);

    // # Open the custom status modal and click on the clear button
    const modal = await openCustomStatusModal(channelsPage, customStatus.text);
    await modal.clearInputButton.click();

    // * The custom status modal input is empty
    await expect(modal.statusInput).toHaveValue('');

    // * The set status is first in the Recents list
    await expect(modal.recentRows.first()).toContainText(customStatus.text);
});

/**
 * @objective Verify a status is removed from the Recents list when its clear button is clicked.
 */
test(
    'MM-T3847_3 should remove the status from Recents list when corresponding clear button is clicked',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        await setCustomStatusThroughModal(channelsPage, customStatus.emoji, customStatus.text);
        const modal = await openCustomStatusModal(channelsPage, customStatus.text);
        await modal.clearInputButton.click();

        // # Hover on the first suggestion in the Recents list
        const firstRecentRow = modal.recents.locator('.statusSuggestion__row').first();
        await firstRecentRow.hover();

        // * The clear button is visible
        const clearButton = firstRecentRow.locator('.suggestion-clear button');
        await expect(clearButton).toBeVisible();

        // # Click on the clear button of the suggestion
        await clearButton.click();

        // * The custom status is removed from the Recents
        await expect(modal.container.locator('.statusSuggestion__content')).not.toContainText(customStatus.text);
    },
);

/**
 * @objective Verify a default status can be set by clicking on a suggestion.
 */
test('MM-T3847_4 should set default status when clicked on the status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const modal = await openCustomStatusModal(channelsPage);

    // # Set a custom status from the suggestions by clicking on it and then clicking the "Set Status" button
    await modal.suggestion(defaultStatus.text).click();
    await modal.setStatusButton.click();

    // * The custom status is set, shown by the emoji in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', defaultStatus.emoji);
});

/**
 * @objective Verify a status set from the suggestions is at the top of the Recents list.
 */
test(
    'MM-T3847_5 should show status set in step 4 in the top in the Recents list',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const firstModal = await openCustomStatusModal(channelsPage);
        await firstModal.suggestion(defaultStatus.text).click();
        await firstModal.setStatusButton.click();
        await expect(headerStatusEmoji(channelsPage.page)).toHaveAttribute('data-emoticon', defaultStatus.emoji);

        // # Open the custom status modal and click on the clear button in the input
        const modal = await openCustomStatusModal(channelsPage, defaultStatus.text);
        await modal.clearInputButton.click();

        // * The custom status modal input is empty
        await expect(modal.statusInput).toHaveValue('');

        // * The set status is at the top of the Recents list
        await expect(modal.recentRows.first()).toContainText(defaultStatus.text);
    },
);

/**
 * @objective Verify clearing a default status from the Recents list moves it back to the Suggestions list.
 */
test(
    'MM-T3847_6 should remove the default status from Recents and show in the Suggestions',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const firstModal = await openCustomStatusModal(channelsPage);
        await firstModal.suggestion(defaultStatus.text).click();
        await firstModal.setStatusButton.click();
        await expect(headerStatusEmoji(channelsPage.page)).toHaveAttribute('data-emoticon', defaultStatus.emoji);
        const modal = await openCustomStatusModal(channelsPage, defaultStatus.text);
        await modal.clearInputButton.click();

        // # Hover on the topmost suggestion in the Recents list
        const firstRecentRow = modal.recents.locator('.statusSuggestion__row').first();
        await firstRecentRow.hover();
        const clearButton = firstRecentRow.locator('.suggestion-clear button');
        await expect(clearButton).toBeVisible();

        // * The set status is in the Recents list and not in the Suggestions list
        await expect(modal.recents).toContainText(defaultStatus.text);
        await expect(modal.suggestions).not.toContainText(defaultStatus.text);
        await expect(firstRecentRow.locator(emojiSelector(defaultStatus.emoji))).toBeVisible();

        // # Click on the clear button of the topmost suggestion
        await clearButton.click();

        // * The status moved from the Recents list to the Suggestions list
        await expect(modal.recents).toHaveCount(0);
        await expect(modal.suggestions).toContainText(defaultStatus.text);
    },
);
