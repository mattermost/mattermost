// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    chooseDateAndTime,
    defaultCustomStatuses,
    defaultDurations,
    emojiSelector,
    getCustomStatusModal,
    headerStatusEmoji,
    openCustomStatusModal,
    pickDateAhead,
    openModalWithStatusSelected,
} from '../custom_status_support';

const customStatus = {
    emoji: 'hamburger',
    text: 'Out for lunch',
    duration: '30 minutes',
};

const daysAhead = 8;

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page};
}

/**
 * @objective Verify the status dropdown opens from the account menu button.
 */
test('MM-T4066_1 should open status dropdown', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Open the status dropdown
    const menu = await channelsPage.openUserAccountMenu();

    // * The status dropdown opens
    await expect(menu.container).toBeVisible();
});

/**
 * @objective Verify the custom status modal opens with the 5 default statuses listed.
 */
test('MM-T4066_2 Custom status modal opens with 5 default statuses listed', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Open the custom status modal
    const modal = await openCustomStatusModal(channelsPage);

    // * All the default suggestions exist
    for (const statusText of defaultCustomStatuses) {
        await expect(modal.suggestions.getByText(statusText, {exact: true})).toBeVisible();
    }
});

/**
 * @objective Verify selecting "Out for lunch" fills the input, sets the hamburger emoji and a 30 minute duration.
 */
test(
    'MM-T4066_3 Correct custom status is selected with the correct emoji and correct duration',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const modal = await openCustomStatusModal(channelsPage);

        // * The default emoji icon is visible in the custom status input and the input is empty
        await expect(modal.emojiButton.locator('.icon--emoji')).toBeVisible();
        await expect(modal.statusInput).toHaveValue('');

        // # Select a custom status from the suggestions
        await modal.suggestion(customStatus.text).click();

        // * The emoji changed, the text is in the input and the duration is shown in the "Clear after" section
        await expect(modal.emoji(customStatus.emoji)).toBeVisible();
        await expect(modal.statusInput).toHaveValue(customStatus.text);
        await expect(modal.clearAfterButton).toContainText(customStatus.duration);
    },
);

/**
 * @objective Verify the "Clear after" menu opens with all the default durations listed.
 */
test(
    'MM-T4066_4 Clear after dropdown opens with all default durations listed',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);

        // * The expiry menu is not open
        await expect(modal.expiryMenu).not.toBeVisible();

        // # Click on the expiry menu
        await modal.clearAfterButton.click();

        // * The expiry menu opens with all the default durations
        await expect(modal.expiryMenu.locator('#expiry_menu_item_0')).toBeVisible();
        for (const [index, duration] of defaultDurations.entries()) {
            await expect(modal.expiryMenu.locator(`#expiry_menu_item_${index}`)).toHaveText(duration);
        }
    },
);

/**
 * @objective Verify the date and time inputs appear when "Choose date and time" is selected.
 */
test(
    'MM-T4066_5 should show date/time input on selecting Choose date and time',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);

        // * The date and time inputs are not present
        await expect(modal.dateTime).toHaveCount(0);

        // # Click the "Choose date and time" option from the menu
        await chooseDateAndTime(modal);

        // * The date and time inputs are present
        await expect(modal.dateTime).toBeVisible();
    },
);

/**
 * @objective Verify the selected date is shown in the date input field.
 */
test('MM-T4066_6 should show selected date in the date input field', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);
    await chooseDateAndTime(modal);

    // # Open the date picker and pick the day eight days from now
    const dateToBeSelected = await pickDateAhead(modal, daysAhead);

    // * The date input has the selected date
    await expect(modal.dateInput).toContainText(dateToBeSelected.toLocaleDateString('en-US'));
});

/**
 * @objective Verify the custom status is set and its emoji shown in the global header when "Set Status" is clicked.
 */
test('MM-T4066_7 should set custom status when click on Set Status', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);
    const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);

    // # Click on the Set Status button
    await modal.setStatusButton.click();

    // * The modal is closed
    await expect(getCustomStatusModal(page).container).not.toBeVisible();

    // * The status is set and the emoji is visible in the global header
    await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);
});

/**
 * @objective Verify the status dropdown shows the custom status with the date it expires on.
 */
test(
    'MM-T4066_8 should show the set custom status with expiry when status dropdown is opened',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw);
        const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);
        await chooseDateAndTime(modal);
        const expiryDate = await pickDateAhead(modal, daysAhead);

        // # Set the status
        await modal.setStatusButton.click();
        await expect(headerStatusEmoji(page)).toHaveAttribute('data-emoticon', customStatus.emoji);

        // # Open the status dropdown
        const menu = await channelsPage.openUserAccountMenu();
        const statusItem = menu.container.locator('.userAccountMenu_customStatusMenuItem');

        // * The custom status text, emoji and the date it is cleared on are displayed in the status dropdown
        await expect(statusItem).toContainText(customStatus.text);
        await expect(statusItem.locator(emojiSelector(customStatus.emoji))).toBeVisible();
        // (the day is zero-padded, e.g. "Jan 06, 2027", when the date is in another year)
        const month = expiryDate.toLocaleDateString('en-US', {month: 'short'});
        await expect(statusItem).toContainText(new RegExp(`${month} 0?${expiryDate.getDate()}\\b`));
    },
);

/**
 * @objective Verify the selected date is still selected when the date picker is reopened.
 */
test('should show the selected date when reopening the date picker', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const modal = await openModalWithStatusSelected(channelsPage, customStatus.text);
    await chooseDateAndTime(modal);

    // # Open the date picker and pick the day eight days from now
    const dateToBeSelected = await pickDateAhead(modal, daysAhead);

    // # Reopen the date picker
    await modal.dateInput.click();

    // * The date selected is still selected
    await expect(
        modal.datePicker
            .locator('.rdp-day_selected')
            .filter({hasText: new RegExp(`^\\s*${dateToBeSelected.getDate()}\\s*$`)}),
    ).toBeVisible();
});
