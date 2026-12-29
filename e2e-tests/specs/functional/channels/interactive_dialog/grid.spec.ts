// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {appsModal, closeAppsModal, loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
import {waitForDialogExecute, waitForDialogSubmitApi} from './dialog_network';

// The width each tier resolves to on a window wide enough to hold it.
const TIER_WIDTHS = {small: 600, medium: 700, large: 900};

async function openGridDialog(
    pw: PlaywrightExtended,
    request: APIRequestContext,
    viewport?: {width: number; height: number},
) {
    const {user, team, command} = await setupDialogCommand(pw, request, {
        trigger: 'grid_dialog',
        requestPath: '/dialog/grid',
        description: 'Test for grid layout in interactive dialogs',
        displayName: 'Grid Dialog Test',
    });
    const {channelsPage, page} = await loginAndOpenTeam(pw, user, team.name);
    if (viewport) {
        await page.setViewportSize(viewport);
    }
    await postSlashCommand(channelsPage, `/${command.trigger} `);
    const modal = appsModal(page);
    await expect(modal).toBeVisible();
    await expect(modal.locator('.apps-form-grid table')).toBeVisible();
    return {channelsPage, page, modal};
}

const gridRows = (page: Page) => appsModal(page).locator('.apps-form-grid tbody tr');

async function expectTierWidth(page: Page, tier: keyof typeof TIER_WIDTHS) {
    // Poll for the width to settle on the tier: a resize is animated, and an earlier, wider width must not pass
    await expect
        .poll(
            async () => {
                const box = await page.locator('.modal-dialog.apps-form-modal-dialog').boundingBox();
                return Math.abs(Math.round(box?.width ?? 0) - TIER_WIDTHS[tier]);
            },
            {message: `${tier} tier width`},
        )
        .toBeLessThanOrEqual(2);
}

async function chooseWidth(page: Page, label: string) {
    const modal = appsModal(page);
    await modal.locator('.form-group').filter({hasText: 'Dialog width'}).locator("[id^='MultiInput_']").click();
    const refreshed = waitForDialogSubmitApi(page);
    await page.locator('.react-select__option').filter({hasText: label}).click();
    expect((await refreshed).status()).toBe(200);
}

/**
 * @objective Verify a grid container renders its child sections as table rows with one header per column
 */
test('Grid container renders child sections as table rows', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the grid dialog
    const {page, modal} = await openGridDialog(pw, request);

    await expect(modal.locator('#appsModalLabel')).toContainText('Order Queue');

    // * The container's display_name is the section heading above the table
    await expect(modal.locator('.apps-form-collapsible-section__title')).toContainText('Orders');

    // * Column headers come from the first row, so each appears once
    const headers = modal.locator('.apps-form-grid table thead th');
    await expect(headers).toHaveCount(4);
    await expect(headers.nth(0)).toContainText('Order #');
    await expect(headers.nth(1)).toContainText('Weight (kg)');
    await expect(headers.nth(2)).toContainText('Status');
    await expect(headers.nth(3)).toContainText('Details');
    await expect(headers.nth(0)).toHaveClass(/apps-form-grid__corner/);

    // * One row per record, each with a cell per column
    const rows = gridRows(page);
    await expect(rows).toHaveCount(2);
    for (let i = 0; i < 2; i++) {
        await expect(rows.nth(i).locator('th, td')).toHaveCount(4);
    }

    await closeAppsModal(page);
});

/**
 * @objective Verify the row header column stays pinned while the rest of the row scrolls, and remains editable
 */
test(
    'Row header column stays put while the rest of the row scrolls, and stays editable',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Narrow the window until the grid genuinely overflows, then open the dialog
        const {page, modal} = await openGridDialog(pw, request, {width: 500, height: 900});

        // * The first cell of each row is a pinned row header
        const rowHeader = gridRows(page).first().locator('th[scope="row"]');
        await expect(rowHeader).toHaveCount(1);
        await expect(rowHeader).toHaveClass(/apps-form-grid__row-header/);
        await expect(rowHeader).toHaveCSS('position', 'sticky');

        // * The table is genuinely wider than the box it sits in
        const scroll = modal.locator('.apps-form-grid__scroll');
        await expect.poll(() => scroll.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);

        // # Record where the row header and the first data cell start
        const firstCell = gridRows(page).first().locator('td').first();
        const headerLeft = (await rowHeader.boundingBox())!.x;
        const cellLeft = (await firstCell.boundingBox())!.x;

        // # Scroll the table sideways
        await scroll.evaluate((el) => {
            el.scrollLeft = el.scrollWidth;
        });

        // * The data cell moved, so the table really scrolled
        await expect.poll(async () => (await firstCell.boundingBox())!.x).toBeLessThan(cellLeft);

        // * The row header did not move
        expect(Math.abs((await rowHeader.boundingBox())!.x - headerLeft)).toBeLessThanOrEqual(1);

        // * It holds a real input that can be edited
        const headerInput = rowHeader.locator('input');
        await expect(headerInput).toHaveValue('SO-1042');
        await headerInput.fill('SO-9999');
        await expect(headerInput).toHaveValue('SO-9999');

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify cell labels are visually clipped but kept for assistive technology
 */
test(
    'Cell labels are clipped but kept for assistive technology',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Open the grid dialog
        const {page, modal} = await openGridDialog(pw, request);

        // * Per-cell labels are clipped (not shown a second time in every row) rather than hidden
        const labels = modal.locator('.apps-form-grid tbody .form-group > label');
        expect(await labels.count()).toBeGreaterThan(0);
        const clipped = await labels.evaluateAll((els) =>
            els.map((el) => {
                const rect = el.getBoundingClientRect();
                return {width: rect.width, height: rect.height, position: getComputedStyle(el).position};
            }),
        );
        for (const label of clipped) {
            expect(label.width).toBeLessThan(2);
            expect(label.height).toBeLessThan(2);
            expect(label.position).toBe('absolute');
        }

        // * The table and each row are named for a screen reader
        const caption = modal.locator('.apps-form-grid table caption');
        await expect(caption).toHaveClass(/sr-only/);
        await expect(caption).toContainText('Orders');
        await expect(gridRows(page).first().locator('th[scope="row"] .sr-only')).toContainText('SO-1042');

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify adding a row through a refresh-enabled field grows the table in place and keeps typed values
 */
test(
    'Adding a row grows the table in place and keeps typed values',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await openGridDialog(pw, request);

        // # Type a whole number into a cell of the first row (decimals are truncated by number inputs)
        await gridRows(page).first().locator('td input').first().fill('12');

        // # Toggle the refresh-enabled add-row field
        const refreshed = waitForDialogSubmitApi(page);
        await modal
            .locator('.form-group')
            .filter({hasText: 'Add an order'})
            .locator('input[type="checkbox"]')
            .check({force: true});
        expect((await refreshed).status()).toBe(200);

        // * The modal stays open on the same dialog and the table grew by one row
        await expect(modal.locator('#appsModalLabel')).toContainText('Order Queue');
        await expect(gridRows(page)).toHaveCount(3);

        // * Half-finished input survives the refresh
        await expect(gridRows(page).first().locator('td input').first()).toHaveValue('12');
        await expect(gridRows(page).first().locator('th[scope="row"] input')).toHaveValue('SO-1042');

        // * The added row is blank and sits under the same columns
        await expect(gridRows(page).nth(2).locator('th[scope="row"] input')).toHaveValue('');
        await expect(modal.locator('.apps-form-grid thead th')).toHaveCount(4);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify a server-side validation error lands on the one offending cell
 */
test('A server error lands on the one offending cell', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await openGridDialog(pw, request);

    // # Enter a negative weight, which the client accepts and the server rejects
    await gridRows(page).nth(1).locator('td input').first().fill('-5');

    // # Submit the whole table
    const submitted = waitForDialogSubmitApi(page);
    await modal.locator('#appsModalSubmit').click();
    expect((await submitted).status()).toBe(200);

    // * The modal stays open with every value intact
    await expect(modal.locator('#appsModalLabel')).toContainText('Order Queue');
    await expect(gridRows(page).nth(1).locator('td input').first()).toHaveValue('-5');

    // * The error is rendered in that cell and nowhere else
    await expect(gridRows(page).nth(1).getByText('Enter a weight of 0 or more')).toHaveCount(1);
    await expect(gridRows(page).nth(0).getByText('Enter a weight of 0 or more')).toHaveCount(0);

    await closeAppsModal(page);
});

/**
 * @objective Verify the dialog width tier sizes the modal and a refresh resizes it without losing input
 */
test(
    'Dialog width tier sizes the modal, and a refresh resizes it without losing input',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page} = await openGridDialog(pw, request);

        // * The dialog asked for the large tier
        await expectTierWidth(page, 'large');

        // # Type into a cell, then change the width
        await gridRows(page).first().locator('td input').first().fill('7');
        await chooseWidth(page, 'Medium');

        // * The same modal is now one tier narrower
        await expectTierWidth(page, 'medium');
        await expect(page.locator('#appsModalLabel')).toContainText('Order Queue');

        await chooseWidth(page, 'Small');

        // * ...and down to the historical width
        await expectTierWidth(page, 'small');

        // * Typed values survive both resizes
        await expect(gridRows(page).first().locator('td input').first()).toHaveValue('7');

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify a wide tier shrinks to the window rather than forcing the page sideways
 */
test(
    'A wide tier shrinks to the window rather than forcing the page sideways',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Use a window narrower than the large tier
        const {page} = await openGridDialog(pw, request, {width: 700, height: 900});

        // * The tier is capped to the window instead of overflowing it
        const dialog = page.locator('.modal-dialog.apps-form-modal-dialog');
        await expect(dialog).toHaveClass(/apps-form-modal--large/);
        await expect.poll(async () => (await dialog.boundingBox())!.width).toBeLessThan(700);

        // * Nothing pushed the page itself sideways
        const noOverflow = await page.evaluate(
            () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        );
        expect(noOverflow).toBe(true);

        await closeAppsModal(page);
    },
);

/**
 * @objective Verify a button cell opens a child dialog named for its own row
 */
test('A button cell opens a child dialog for its own row', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page} = await openGridDialog(pw, request);

    // # Click the Details button in the second row
    const executed = waitForDialogExecute(page);
    await gridRows(page).nth(1).locator('td').last().getByRole('button').click();
    expect((await executed).status()).toBe(200);

    // * A child dialog stacks on top, named for the row whose button was clicked
    await expect(page.locator('[id="appsModalLabel"]').filter({hasText: 'r2 Dialog'})).toBeVisible();
    await expect(page.locator('.apps-form-modal')).toHaveCount(2);

    // * The parent grid is still mounted underneath
    await expect(page.locator('.apps-form-modal .modal-title').filter({hasText: 'Order Queue'})).toHaveCount(1);
});

/**
 * @objective Verify a valid grid submits every cell as an ordinary flat value
 */
test(
    'A valid grid submits every cell as an ordinary flat value',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {channelsPage, page, modal} = await openGridDialog(pw, request);

        // # Fill in both rows
        await gridRows(page).nth(0).locator('td input').first().fill('10');
        await gridRows(page).nth(1).locator('td input').first().fill('20');

        // # Submit the whole table at once
        const submitted = waitForDialogSubmitApi(page);
        await modal.locator('#appsModalSubmit').click();
        expect((await submitted).status()).toBe(200);

        // * The modal closes and the server received the cells keyed by their own names
        await expect(modal).toHaveCount(0);
        const lastPost = (await channelsPage.getLastPost()).container;
        await expect(lastPost).toContainText('Grid submitted');
        await expect(lastPost).toContainText('"weight":"10"');
        await expect(lastPost).toContainText('"weight":"20"');
    },
);
