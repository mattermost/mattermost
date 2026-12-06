// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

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
    await channelsPage.openDirectChannelsModal();
    const modal = page.locator('#moreDmModal');
    const list = page.locator('#multiSelectList');
    await expect(list).toBeVisible();

    // The search box owns keyboard focus and swallows arrow keys. The list listens on the modal.
    const overflowIndex = await list.evaluate((element) => {
        const bottom = element.getBoundingClientRect().bottom;
        return Array.from(element.children).findIndex((item) => item.getBoundingClientRect().bottom > bottom + 1);
    });
    expect(overflowIndex).toBeGreaterThan(0);

    // # Move down to the first row that starts below the list
    for (let i = 0; i <= overflowIndex; i++) {
        await modal.dispatchEvent('keydown', {key: 'ArrowDown'});
    }

    // * Verify that row is selected and scrolled into the list
    const selected = modal.locator('.more-modal__row--selected');
    await expect(selected).toBeVisible();
    await expect.poll(async () => rowInsideList(selected)).toBe(true);

    // # Move back up
    for (let i = 0; i <= overflowIndex; i++) {
        await modal.dispatchEvent('keydown', {key: 'ArrowUp'});
    }

    // * Verify the first row is back inside the list
    await expect.poll(async () => rowInsideList(list.locator('> div').first())).toBe(true);
});

async function rowInsideList(row: Locator) {
    return row.evaluate((item, listId) => {
        const scroller = document.getElementById(listId);
        if (!scroller) {
            return false;
        }
        const itemBox = item.getBoundingClientRect();
        const listBox = scroller.getBoundingClientRect();
        return itemBox.top >= listBox.top - 1 && itemBox.bottom <= listBox.bottom + 1;
    }, 'multiSelectList');
}
