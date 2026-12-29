// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CustomStatusDuration} from '@mattermost/types/users';

import {expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    defaultCustomStatuses,
    expiryRegExp,
    getCustomStatusModal,
    headerStatusEmoji,
    openCustomStatusModal,
    setCustomStatusThroughApi,
} from '../custom_status_support';

const customStatus = {
    emoji: 'hamburger',
    emojiAriaLabel: ':hamburger:',
    text: 'Out for lunch',
    duration: '30 minutes',
};

const waitingTimeMinutes = 30;

async function setup(pw: PlaywrightExtended, {useClock = false} = {}) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await adminClient.patchConfig({TeamSettings: {EnableCustomUserStatuses: true}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    if (useClock) {
        await page.clock.install();
    }
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page, userClient};
}

/**
 * Sets the "Out for lunch" status (cleared after 30 minutes) through the modal.
 * @returns the time the status is expected to expire at
 */
async function setOutForLunchStatus(channelsPage: ChannelsPage) {
    const modal = await openCustomStatusModal(channelsPage);
    await modal.suggestion(customStatus.text).click();
    await modal.setStatusButton.click();
    await expect(modal.container).not.toBeVisible();
    const expiresAt = new Date(Date.now() + waitingTimeMinutes * 60 * 1000);
    await expect(headerStatusEmoji(channelsPage.page)).toHaveAttribute('data-emoticon', customStatus.emoji);

    return expiresAt;
}

/**
 * @objective Verify the status dropdown opens from the account menu button.
 */
test('MM-T4063_1 should open status dropdown', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage, page} = await setup(pw);

    // # Open the status dropdown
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
test('MM-T4063_2 Custom status modal opens with 5 default statuses listed', {tag: '@custom_status'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Open the custom status modal
    const modal = await openCustomStatusModal(channelsPage);

    // * All the default suggestions exist
    for (const statusText of defaultCustomStatuses) {
        await expect(modal.container.getByText(statusText, {exact: true})).toBeVisible();
    }
});

/**
 * @objective Verify selecting "Out for lunch" fills the input, sets the hamburger emoji and a 30 minute duration.
 */
test(
    'MM-T4063_3 Correct custom status is selected with the correct emoji and correct duration',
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
 * @objective Verify the custom status is set and its emoji shown in the global header when "Set Status" is clicked.
 */
test('MM-T4063_4 should set custom status when click on Set Status', {tag: '@custom_status'}, async ({pw}) => {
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
 * @objective Verify the status dropdown shows the custom status with its expiry time.
 */
test(
    'MM-T4063_5 should show the set custom status with expiry when status dropdown is opened',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);
        const expiresAt = await setOutForLunchStatus(channelsPage);

        // # Open the status dropdown
        const menu = await channelsPage.openUserAccountMenu();

        // * The correct custom status text and emoji are displayed
        await expect(menu.container.getByText(customStatus.text)).toBeVisible();
        await expect(menu.container.getByLabel(customStatus.emojiAriaLabel)).toBeVisible();

        // * The correct clear time is displayed
        await expect(menu.container.getByText(expiryRegExp(expiresAt))).toBeVisible();
    },
);

/**
 * @objective Verify the custom status is cleared once its duration has elapsed.
 */
test(
    'MM-T4063_6 custom status should be cleared after duration of set custom status',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw, {useClock: true});
        const expiresAt = await setOutForLunchStatus(channelsPage);

        // # Forward the time by the duration of the custom status
        await page.clock.fastForward(waitingTimeMinutes * 60 * 1000);

        // # Open the status dropdown
        const menu = await channelsPage.openUserAccountMenu();

        // * The clear time and the status text are no longer displayed
        await expect(menu.container.getByText(expiryRegExp(expiresAt))).toHaveCount(0);
        await expect(menu.container.getByText(customStatus.text)).toHaveCount(0);
    },
);

/**
 * @objective Verify the current custom status shows its expiry time in the custom status modal.
 */
test(
    'MM-T4063_7 current custom status should display expiry time in custom status modal',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page, userClient} = await setup(pw);
        const expiresAt = new Date(Date.now() + waitingTimeMinutes * 60 * 1000);
        await setCustomStatusThroughApi(userClient, {
            emoji: customStatus.emoji,
            text: customStatus.text,
            duration: CustomStatusDuration.THIRTY_MINUTES,
            expiresAt,
        });
        await page.reload();
        await channelsPage.toBeVisible();

        // # Open the custom status modal and select the current status
        const modal = await openCustomStatusModal(channelsPage, customStatus.text);
        await modal.suggestion(customStatus.text).click();

        // * The expiry time of the status is shown
        await expect(modal.clearAfterButton).toContainText(expiryRegExp(expiresAt));

        // # Close the custom status modal
        await modal.closeButton.click();
        await expect(getCustomStatusModal(page).container).not.toBeVisible();
    },
);

/**
 * @objective Verify the duration of a previous custom status is reset once the status has expired.
 */
test(
    'MM-T4063_8 previous custom status duration should be reset if custom status is expired',
    {tag: '@custom_status'},
    async ({pw}) => {
        const {channelsPage, page} = await setup(pw, {useClock: true});
        await setOutForLunchStatus(channelsPage);

        // # Forward the time by the duration of the custom status
        await page.clock.fastForward(waitingTimeMinutes * 60 * 1000);

        // # Open the status dropdown
        const menu = await channelsPage.openUserAccountMenu();

        // * There is no custom status in the dropdown
        await expect(menu.container.getByText('Set custom status')).toBeVisible();
    },
);
