// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Applies-to card (Hierarchical attributes).
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

import type {Locator, Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {
    GLOBAL_ATTRIBUTES_ADMIN_PATH,
    deleteGlobalAttributeFieldIfExists,
    getGlobalAttributeFieldByName,
    getGlobalAttributeFieldOptions,
    requireHierarchicalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('applies to', () => {
        /**
         * @objective Ensure Hierarchical is a first-class type on New attribute: the empty
         * canvas disables Save without extra copy, External source is hidden, and a parent/child
         * graph saves with named parents and shows Hierarchical in the list.
         */
        test('creates a Hierarchical attribute with a parent and child and persists named parents', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireHierarchicalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Graph ${timestamp}`;
            const expectedName = `playwright_graph_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId('newAttributeButton').click();
                await expect(page).toHaveURL(/attribute_details/);

                await page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

                // # Switch type to Hierarchical
                await page.getByTestId('attributeTypeMenuButton').click();
                await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();

                // * Empty canvas, no extra required-options copy, External source hidden, Save disabled
                await expect(page.getByTestId('attributeTypeMenuButton')).toContainText('Hierarchical');
                await expect(page.getByTestId('attributeOptionsGraphEmpty')).toBeVisible();
                await expect(page.getByTestId('attributeExternalSource')).toHaveCount(0);
                await expect(page.getByTestId('attributeOptionsRequiredError')).toHaveCount(0);
                await expect(page.getByText('At least one option is required')).toHaveCount(0);
                await expect(page.getByTestId('saveSetting')).toBeDisabled();

                // # Add a root, then a child from its row menu
                await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Air');
                await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
                await expect(graphRow(page, 'Air')).toBeVisible();
                await expect(page.getByTestId('saveSetting')).toBeEnabled();

                await openGraphRowAddChild(page, 'Air');
                await page.getByTestId('attributeOptionsGraphRow__childNameInput').fill('Fighter');
                await page.getByTestId('attributeOptionsGraphRow__childAddButton').click();

                await expect(graphRow(page, 'Fighter', 'Air')).toBeVisible();
                await expect(graphRow(page, 'Fighter', 'Air')).toHaveAttribute('data-depth', '1');

                await page.getByTestId('saveSetting').click();

                // * List shows Hierarchical with two options
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = page.locator('tr', {
                    has: page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-type')).toContainText('Hierarchical');
                await expect(row.getByTestId('global-attribute-options')).toContainText('2 options');

                // * Saved payload is a graph field; named parents live on the options route
                const field = await getGlobalAttributeFieldByName(adminClient, expectedName);
                expect(field?.type).toBe('graph');
                expect(field?.id).toBeTruthy();
                const options = await getGlobalAttributeFieldOptions(adminClient, field!.id);
                expect(options.find((option) => option.name === 'Air')?.parents ?? []).toEqual([]);
                expect(options.find((option) => option.name === 'Fighter')?.parents).toEqual(['Air']);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure a duplicate graph value is rejected in the canvas and does not
         * disable Save on the already-valid graph.
         */
        test('rejects a duplicate graph value name and leaves Save enabled for the existing graph', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireHierarchicalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Graph ${timestamp}`;
            const expectedName = `playwright_graph_${timestamp}`;

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;
            await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await page.getByTestId('newAttributeButton').click();

            await page.getByTestId('attributeDisplayNameInput').fill(displayName);
            await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

            await page.getByTestId('attributeTypeMenuButton').click();
            await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();

            await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Engineering');
            await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
            await expect(graphRow(page, 'Engineering')).toBeVisible();
            await expect(page.getByTestId('saveSetting')).toBeEnabled();

            // # Try to add the same name again (case-insensitive)
            await page.getByTestId('attributeOptionsGraphAddTop__nameInput').fill('engineering');
            await page.getByTestId('attributeOptionsGraphAddTop__nameInput').press('Enter');

            // * Duplicate is refused; the unique-name alert is shown; Save stays enabled
            await expect(page.getByRole('alert')).toContainText('"engineering" already exists in this field.');
            await expect(page.getByTestId('attributeOptionsGraphAddTop__nameInput')).toHaveAttribute(
                'aria-invalid',
                'true',
            );
            await expect(graphRow(page, 'Engineering')).toHaveCount(1);
            await expect(page.getByTestId('saveSetting')).toBeEnabled();
        });

        /**
         * @objective Ensure switching to Hierarchical drops Select options, and switching away
         * from Hierarchical drops graph values.
         */
        test('clears options when switching to Hierarchical and when switching away', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireHierarchicalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;
            await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await page.getByTestId('newAttributeButton').click();

            await page.getByTestId('attributeTypeMenuButton').click();
            await page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();
            const selectInput = page.getByTestId('attributeOptionsValues__addInput');
            await selectInput.fill('Engineering');
            await selectInput.press('Enter');
            await expect(page.getByTestId('attributeOptionsValues__chipLabel')).toHaveText('Engineering');

            await page.getByTestId('attributeTypeMenuButton').click();
            await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();
            await expect(page.getByText('Engineering')).toHaveCount(0);
            await expect(page.getByTestId('attributeOptionsGraphEmpty')).toBeVisible();

            await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Root');
            await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
            await expect(graphRow(page, 'Root')).toBeVisible();

            await page.getByTestId('attributeTypeMenuButton').click();
            await page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();
            await expect(graphRow(page, 'Root')).toHaveCount(0);
            await expect(page.getByTestId('attributeOptionsValues__chipLabel')).toHaveCount(0);
        });

        /**
         * @objective Ensure Parents-of search suggestions float in their own popover so the
         * value menu stays a fixed-height list, the candidate list is not clipped, and picking
         * a candidate still applies.
         */
        test('keeps the Parents of menu fixed-height when search suggestions open', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireHierarchicalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Suggest ${timestamp}`;
            const expectedName = `playwright_suggest_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await page.getByTestId('newAttributeButton').click();
                await page.getByTestId('attributeDisplayNameInput').fill(displayName);

                await page.getByTestId('attributeTypeMenuButton').click();
                await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();

                // # Air and Maritime as sibling roots
                await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Air');
                await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
                await page.getByTestId('attributeOptionsGraphAddTop__nameInput').fill('Maritime');
                await page.getByTestId('attributeOptionsGraphAddTop__addButton').click();

                // # Open Air's Parents pane and focus the search field
                await openGraphRowParents(page, 'Air');
                const valueMenu = page.getByRole('menu', {name: 'Edit Air'});
                await expect(page.getByTestId('attributeGraphParentsPane__back')).toHaveText('Parents of Air');
                await expect(valueMenu).toBeVisible();

                // Measure the pane, not role=menu. Nested MUI Modal aria-hides the
                // parent menu paper; its getBoundingClientRect can shift ~16px even
                // when the suggestion list is portaled.
                //
                // The menu itself mounts with a grow transition, so read the height only
                // once that has settled — otherwise this baseline lands mid-animation
                // and every later reading looks like unrelated growth.
                const pane = page.locator('.attribute-graph-parents-pane');
                const heightBeforeSearch = await waitForStableRectHeight(pane);
                await page.getByTestId('attributeGraphParentsPane__search').click();

                const suggestions = page.getByTestId('attributeGraphParentsPane__suggestions');
                await expect(suggestions).toBeVisible();
                await expect(page.getByTestId('attributeGraphParentsPane__candidate-Maritime')).toBeVisible();

                // * Suggestions live in a portal below the field, not inside the pane
                const suggestionsAreInsideMenu = await suggestions.evaluate((el) =>
                    Boolean(el.closest('.attribute-graph-parents-pane')),
                );
                expect(suggestionsAreInsideMenu).toBe(false);

                const listBox = await suggestions.boundingBox();
                const searchBox = await page.getByTestId('attributeGraphParentsPane__search').boundingBox();
                expect(listBox).toBeTruthy();
                expect(searchBox).toBeTruthy();
                expect(listBox!.height).toBeGreaterThan(0);
                expect(listBox!.y).toBeGreaterThan(searchBox!.y);

                // offsetWidth is the value we assign to the paper. boundingBox can
                // disagree by 8–18px once the list is portaled onto document.body.
                const widthDelta = await page.evaluate(() => {
                    const field = document.querySelector('.attribute-graph-parents-pane__search-field');
                    const paper = document.querySelector('.attribute-graph-parents-pane__suggestions-paper');
                    if (!(field instanceof HTMLElement) || !(paper instanceof HTMLElement)) {
                        return Number.POSITIVE_INFINITY;
                    }
                    return Math.abs(paper.offsetWidth - field.offsetWidth);
                });
                expect(widthDelta).toBeLessThan(1);

                // Nested MUI popover aria-hides the parent menu, so getByRole without
                // includeHidden (and boundingBox visibility checks) cannot resolve it.
                const mountedValueMenu = page.getByRole('menu', {name: 'Edit Air', includeHidden: true});

                // * Pane does not grow by a suggestion row (~36px). Focus and the
                // nested modal can still shift getBoundingClientRect by ~6–16px. Read the
                // height only once the focus/modal transition has stopped moving it —
                // sampling mid-transition is what made this assertion flaky.
                const heightAfterSearch = await waitForStableRectHeight(pane);
                expect(Math.abs(heightAfterSearch - heightBeforeSearch)).toBeLessThan(24);
                await expect(mountedValueMenu).toBeAttached();

                await page.getByTestId('attributeGraphParentsPane__candidate-Maritime').click();
                await expect(graphRow(page, 'Air', 'Maritime')).toBeVisible();
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure adding a second parent through the Parents pane asks Add
         * {parent} as a parent? and, once confirmed with Add, records both parent names.
         */
        test('confirms a parent grant from the Parents pane and records both parents', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireHierarchicalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Grant ${timestamp}`;
            const expectedName = `playwright_grant_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await page.getByTestId('newAttributeButton').click();
                await page.getByTestId('attributeDisplayNameInput').fill(displayName);

                await page.getByTestId('attributeTypeMenuButton').click();
                await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();

                // # Maritime (root), Air (root) with child Fighter
                await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Maritime');
                await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
                await page.getByTestId('attributeOptionsGraphAddTop__nameInput').fill('Air');
                await page.getByTestId('attributeOptionsGraphAddTop__addButton').click();
                await openGraphRowAddChild(page, 'Air');
                await page.getByTestId('attributeOptionsGraphRow__childNameInput').fill('Fighter');
                await page.getByTestId('attributeOptionsGraphRow__childAddButton').click();

                // # Open Air's Parents pane and grant Maritime as a parent (newly reaches Fighter)
                await openGraphRowParents(page, 'Air');
                await expect(page.getByTestId('attributeGraphParentsPane__back')).toHaveText('Parents of Air');
                await page.getByTestId('attributeGraphParentsPane__search').click();
                await page.getByTestId('attributeGraphParentsPane__candidate-Maritime').click();

                await expect(page.getByTestId('attributeGraphGrantConfirmModal')).toBeVisible();
                await expect(page.getByRole('heading', {name: 'Add Maritime as a parent?'})).toBeVisible();
                await expect(
                    page.getByText(
                        'Air and all of its child values will also sit under Maritime. Are you sure you want to add this parent?',
                    ),
                ).toBeVisible();
                await expect(page.getByRole('menu', {name: 'Edit Air'})).toHaveCount(0);
                await expect(page.locator('#backdropForMenuComponent')).toHaveCount(0);

                await page.getByTestId('attributeGraphGrantConfirmModal').getByRole('button', {name: /^add$/i}).click();

                // * Air now sits under Maritime as well as at the root of Fighter
                await expect(graphRow(page, 'Air', 'Maritime')).toBeVisible();
                await expect(graphRow(page, 'Fighter', 'Air')).toBeVisible();

                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const field = await getGlobalAttributeFieldByName(adminClient, expectedName);
                expect(field?.id).toBeTruthy();
                const options = await getGlobalAttributeFieldOptions(adminClient, field!.id);
                expect(options.find((option) => option.name === 'Air')?.parents).toEqual(
                    expect.arrayContaining(['Maritime']),
                );
                expect(options.find((option) => option.name === 'Fighter')?.parents).toEqual(['Air']);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure Delete this value blocks when it would orphan a child
         * (Can't delete {name} + Go to first orphan), then deletes the leaf immediately
         * and saves the remaining root.
         */
        test('blocks deleting a parent that would orphan a child, then deletes the leaf', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireHierarchicalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Del ${timestamp}`;
            const expectedName = `playwright_del_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await page.getByTestId('newAttributeButton').click();
                await page.getByTestId('attributeDisplayNameInput').fill(displayName);

                await page.getByTestId('attributeTypeMenuButton').click();
                await page.getByRole('menuitemradio', {name: 'Hierarchical'}).click();

                await page.getByTestId('attributeOptionsGraphEmpty__nameInput').fill('Air');
                await page.getByTestId('attributeOptionsGraphEmpty__addButton').click();
                await openGraphRowAddChild(page, 'Air');
                await page.getByTestId('attributeOptionsGraphRow__childNameInput').fill('Fighter');
                await page.getByTestId('attributeOptionsGraphRow__childAddButton').click();

                // # Delete Air — blocked because Fighter would be orphaned
                await openGraphRowDelete(page, 'Air');
                await expect(page.getByRole('heading', {name: "Can't delete Air"})).toBeVisible();
                await expect(
                    page.getByText(/Child values need a parent\. Air is the only parent of 1 child value/),
                ).toBeVisible();
                await page.getByRole('button', {name: 'Go to Fighter'}).click();

                // * Air and Fighter are both still on the canvas, and Go to flashes Fighter
                await expect(graphRow(page, 'Air')).toBeVisible();
                await expect(graphRow(page, 'Fighter', 'Air')).toBeVisible();
                await expect(graphRow(page, 'Fighter', 'Air')).toHaveClass(
                    /attribute-options-graph-values__row--highlight/,
                );

                // # Delete the leaf — no confirm; the row is removed immediately
                await openGraphRowDelete(page, 'Fighter', 'Air');

                await expect(graphRow(page, 'Fighter', 'Air')).toHaveCount(0);
                await expect(graphRow(page, 'Air')).toBeVisible();

                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const field = await getGlobalAttributeFieldByName(adminClient, expectedName);
                expect(field?.id).toBeTruthy();
                const options = await getGlobalAttributeFieldOptions(adminClient, field!.id);
                expect(options.map((option) => option.name)).toEqual(['Air']);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });
    });
});

function graphRow(page: Page, optionName: string, parentName = '') {
    return page.locator(
        `[data-testid="attributeOptionsGraphRow"][data-option-name="${optionName}"][data-parent-name="${parentName}"]`,
    );
}

async function openGraphRowAddChild(page: Page, optionName: string, parentName = '') {
    const row = graphRow(page, optionName, parentName);
    await row.hover();
    await row.getByTestId('attributeOptionsGraphRow__addChild').click();
}

async function openGraphRowParents(page: Page, optionName: string, parentName = '') {
    const row = graphRow(page, optionName, parentName);
    await row.hover();
    await row.getByTestId('attributeOptionsGraphRow__parents').click();
}

async function openGraphRowDelete(page: Page, optionName: string, parentName = '') {
    const row = graphRow(page, optionName, parentName);
    await row.hover();
    await row.getByTestId('attributeOptionsGraphRow__delete').click();
}

// Polls getBoundingClientRect().height until two consecutive reads agree, so callers
// don't sample a value mid CSS-transition (e.g. a focus ring or nested modal mount).
// expect.poll runs the first probe immediately, so that reading is only a baseline;
// compare only after a later probe that has waited for the poll interval.
async function waitForStableRectHeight(locator: Locator): Promise<number> {
    let lastHeight: number | undefined;

    await expect
        .poll(
            async () => {
                const height = await locator.evaluate((el) => el.getBoundingClientRect().height);
                const isStable = lastHeight !== undefined && height === lastHeight;
                lastHeight = height;
                return isStable;
            },
            {timeout: 2000, intervals: [50, 100, 150, 300]},
        )
        .toBe(true);

    return lastHeight!;
}
