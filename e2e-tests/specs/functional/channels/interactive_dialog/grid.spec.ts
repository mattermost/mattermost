// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {InteractiveDialog, PlaywrightExtended} from '@mattermost/playwright-lib';

import {loginAndOpenTeam, postSlashCommand, setupDialogCommand} from './dialog_helpers';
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
    const modal = channelsPage.appsModal;
    await expect(modal.container).toBeVisible();
    await expect(modal.gridTable).toBeVisible();
    return {channelsPage, page, modal};
}

async function expectTierWidth(modal: InteractiveDialog, tier: keyof typeof TIER_WIDTHS) {
    // Poll for the width to settle on the tier: a resize is animated, and an earlier, wider width must not pass
    await expect
        .poll(
            async () => {
                const box = await modal.dialogBox.boundingBox();
                return Math.abs(Math.round(box?.width ?? 0) - TIER_WIDTHS[tier]);
            },
            {message: `${tier} tier width`},
        )
        .toBeLessThanOrEqual(2);
}

async function chooseWidth(page: Page, modal: InteractiveDialog, label: string) {
    await modal.openSelectOfField('Dialog width');
    const refreshed = waitForDialogSubmitApi(page);
    await modal.selectOptionWithText(label).click();
    expect((await refreshed).status()).toBe(200);
}

/**
 * @objective Verify a grid container renders its child sections as table rows with one header per column
 */
test('Grid container renders child sections as table rows', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    // # Open the grid dialog
    const {modal} = await openGridDialog(pw, request);

    await expect(modal.title).toContainText('Order Queue');

    // * The container's display_name is the section heading above the table
    await expect(modal.gridSectionTitle).toContainText('Orders');

    // * Column headers come from the first row, so each appears once
    const headers = modal.gridHeaders;
    await expect(headers).toHaveCount(4);
    await expect(headers.nth(0)).toContainText('Order #');
    await expect(headers.nth(1)).toContainText('Weight (kg)');
    await expect(headers.nth(2)).toContainText('Status');
    await expect(headers.nth(3)).toContainText('Details');
    await expect(headers.nth(0)).toHaveClass(/apps-form-grid__corner/);

    // * One row per record, each with a cell per column
    await expect(modal.gridRows).toHaveCount(2);
    for (let i = 0; i < 2; i++) {
        await expect(modal.gridRowCells(i)).toHaveCount(4);
    }

    await modal.close();
});

/**
 * @objective Verify the row header column stays pinned while the rest of the row scrolls, and remains editable
 */
test(
    'Row header column stays put while the rest of the row scrolls, and stays editable',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        // # Narrow the window until the grid genuinely overflows, then open the dialog
        const {modal} = await openGridDialog(pw, request, {width: 500, height: 900});

        // * The first cell of each row is a pinned row header
        const rowHeader = modal.gridRowHeader(0);
        await expect(rowHeader).toHaveCount(1);
        await expect(rowHeader).toHaveClass(/apps-form-grid__row-header/);
        await expect(rowHeader).toHaveCSS('position', 'sticky');

        // * The table is genuinely wider than the box it sits in
        const scroll = modal.gridScroll;
        await expect.poll(() => scroll.evaluate((el: Element) => el.scrollWidth > el.clientWidth)).toBe(true);

        // # Record where the row header and the first data cell start
        const firstCell = modal.gridFirstDataCell(0);
        const headerLeft = (await rowHeader.boundingBox())!.x;
        const cellLeft = (await firstCell.boundingBox())!.x;

        // # Scroll the table sideways
        await scroll.evaluate((el: Element) => {
            el.scrollLeft = el.scrollWidth;
        });

        // * The data cell moved, so the table really scrolled
        await expect.poll(async () => (await firstCell.boundingBox())!.x).toBeLessThan(cellLeft);

        // * The row header did not move
        expect(Math.abs((await rowHeader.boundingBox())!.x - headerLeft)).toBeLessThanOrEqual(1);

        // * It holds a real input that can be edited
        const headerInput = modal.gridRowHeaderInput(0);
        await expect(headerInput).toHaveValue('SO-1042');
        await headerInput.fill('SO-9999');
        await expect(headerInput).toHaveValue('SO-9999');

        await modal.close();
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
        const {modal} = await openGridDialog(pw, request);

        // * Per-cell labels are clipped (not shown a second time in every row) rather than hidden
        const labels = modal.gridCellLabels;
        expect(await labels.count()).toBeGreaterThan(0);
        const clipped = await labels.evaluateAll((els: Element[]) =>
            els.map((el: Element) => {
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
        await expect(modal.gridCaption).toHaveClass(/sr-only/);
        await expect(modal.gridCaption).toContainText('Orders');
        await expect(modal.gridRowHeaderScreenReaderText(0)).toContainText('SO-1042');

        await modal.close();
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
        await modal.gridCellInput(0).fill('12');

        // # Toggle the refresh-enabled add-row field by its label (a click, since the refresh resets it and a check would not see
        // it change; the label click waits for the dialog to settle, which a forced click on the hidden input does not)
        const refreshed = waitForDialogSubmitApi(page);
        await modal.field('Add an order').choiceLabels.click();
        expect((await refreshed).status()).toBe(200);

        // * The modal stays open on the same dialog and the table grew by one row
        await expect(modal.title).toContainText('Order Queue');
        await expect(modal.gridRows).toHaveCount(3);

        // * Half-finished input survives the refresh
        await expect(modal.gridCellInput(0)).toHaveValue('12');
        await expect(modal.gridRowHeaderInput(0)).toHaveValue('SO-1042');

        // * The added row is blank and sits under the same columns
        await expect(modal.gridRowHeaderInput(2)).toHaveValue('');
        await expect(modal.gridHeaders).toHaveCount(4);

        await modal.close();
    },
);

/**
 * @objective Verify a server-side validation error lands on the one offending cell
 */
test('A server error lands on the one offending cell', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await openGridDialog(pw, request);

    // # Enter a negative weight, which the client accepts and the server rejects
    await modal.gridCellInput(1).fill('-5');

    // # Submit the whole table
    const submitted = waitForDialogSubmitApi(page);
    await modal.submit();
    expect((await submitted).status()).toBe(200);

    // * The modal stays open with every value intact
    await expect(modal.title).toContainText('Order Queue');
    await expect(modal.gridCellInput(1)).toHaveValue('-5');

    // * The error is rendered in that cell and nowhere else
    await expect(modal.gridRowText(1, 'Enter a weight of 0 or more')).toHaveCount(1);
    await expect(modal.gridRowText(0, 'Enter a weight of 0 or more')).toHaveCount(0);

    await modal.close();
});

/**
 * @objective Verify the dialog width tier sizes the modal and a refresh resizes it without losing input
 */
test(
    'Dialog width tier sizes the modal, and a refresh resizes it without losing input',
    {tag: '@interactive_dialog'},
    async ({pw, request}) => {
        const {page, modal} = await openGridDialog(pw, request);

        // * The dialog asked for the large tier
        await expectTierWidth(modal, 'large');

        // # Type into a cell, then change the width
        await modal.gridCellInput(0).fill('7');
        await chooseWidth(page, modal, 'Medium');

        // * The same modal is now one tier narrower
        await expectTierWidth(modal, 'medium');
        await expect(modal.title).toContainText('Order Queue');

        await chooseWidth(page, modal, 'Small');

        // * ...and down to the historical width
        await expectTierWidth(modal, 'small');

        // * Typed values survive both resizes
        await expect(modal.gridCellInput(0)).toHaveValue('7');

        await modal.close();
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
        const {modal} = await openGridDialog(pw, request, {width: 700, height: 900});

        // * The tier is capped to the window instead of overflowing it
        await expect(modal.dialogBox).toHaveClass(/apps-form-modal--large/);
        await expect.poll(async () => (await modal.dialogBox.boundingBox())!.width).toBeLessThan(700);

        // * Nothing pushed the page itself sideways
        expect(await modal.hasNoHorizontalPageOverflow()).toBe(true);

        await modal.close();
    },
);

/**
 * @objective Verify a button cell opens a child dialog named for its own row
 */
test('A button cell opens a child dialog for its own row', {tag: '@interactive_dialog'}, async ({pw, request}) => {
    const {page, modal} = await openGridDialog(pw, request);

    // # Click the Details button in the second row
    const executed = waitForDialogExecute(page);
    await modal.gridRowButton(1).click();
    expect((await executed).status()).toBe(200);

    // * A child dialog stacks on top, named for the row whose button was clicked
    await expect(modal.titleWithText('r2 Dialog')).toBeVisible();
    await expect(modal.modals).toHaveCount(2);

    // * The parent grid is still mounted underneath
    await expect(modal.modalTitle('Order Queue')).toHaveCount(1);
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
        await modal.gridCellInput(0).fill('10');
        await modal.gridCellInput(1).fill('20');

        // # Submit the whole table at once
        const submitted = waitForDialogSubmitApi(page);
        await modal.submit();
        expect((await submitted).status()).toBe(200);

        // * The modal closes and the server received the cells keyed by their own names
        await expect(modal.container).toHaveCount(0);
        const lastPost = (await channelsPage.getLastPost()).container;
        await expect(lastPost).toContainText('Grid submitted');
        await expect(lastPost).toContainText('"weight":"10"');
        await expect(lastPost).toContainText('"weight":"20"');
    },
);
