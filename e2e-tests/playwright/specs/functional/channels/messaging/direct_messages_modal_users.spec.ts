// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a deactivated user with no previous conversation is omitted from the direct messages modal.
 */
test(
    'MM-T1665_1 Deactivated user is hidden in the direct messages modal without a previous conversation',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const deactivated = await pw.createNewUserProfile(adminClient, {prefix: 'inactive'});
        await adminClient.addToTeam(team.id, deactivated.id);
        await adminClient.updateUserActive(deactivated.id, false);

        // # Open the direct messages modal and search for the deactivated user
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.fillSearchInput(deactivated.email);

        // * Verify there is no match
        await expect(modal.container.getByText('No results found matching')).toBeVisible();
    },
);

/**
 * @objective Verify a deactivated user who already has a conversation is still listed in the direct messages modal.
 */
test(
    'MM-T1665_2 Deactivated user stays in the direct messages modal after a conversation',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const deactivated = await pw.createNewUserProfile(adminClient, {prefix: 'inactive'});
        await adminClient.addToTeam(team.id, deactivated.id);

        // # Start a direct message, then deactivate that user
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${deactivated.username}`);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage(`Hello ${deactivated.username}`);
        await adminClient.updateUserActive(deactivated.id, false);

        // # Search for them in the direct messages modal
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.fillSearchInput(deactivated.email);

        // * Verify the deactivated user is still listed
        const row = modal.results.getByTestId('direct-message-row').filter({hasText: deactivated.username});
        await expect(row).toBeVisible();
        await expect(row).toContainText('Deactivated');
    },
);

/**
 * @objective Verify the arrow keys scroll the direct messages list.
 */
test('MM-T5669 Arrow keys scroll the direct messages list', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    // # Add enough teammates for the list to overflow
    for (let i = 0; i < 25; i++) {
        const teammate = await pw.createNewUserProfile(adminClient, {prefix: 'scroll'});
        await adminClient.addToTeam(team.id, teammate.id);
    }

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const modal = await channelsPage.openDirectChannelsModal();
    const list = modal.results;

    const scrollTop = () => {
        return list.evaluate((element: HTMLElement) => {
            const scroller = element.scrollHeight > element.clientHeight + 1 ? element : element.parentElement;
            return scroller ? scroller.scrollTop : 0;
        });
    };

    // # Move down the list
    const before = await scrollTop();
    for (let i = 0; i < 12; i++) {
        await page.keyboard.press('ArrowDown');
    }

    // * Verify the list scrolled down and the selected row is visible
    await expect.poll(scrollTop).toBeGreaterThan(before);
    await expect(modal.container.locator('.more-modal__row--selected')).toBeVisible();

    // # Move back up
    for (let i = 0; i < 12; i++) {
        await page.keyboard.press('ArrowUp');
    }

    // * Verify the list scrolled back toward the top
    await expect.poll(scrollTop).toBeLessThanOrEqual(before + 1);
});
