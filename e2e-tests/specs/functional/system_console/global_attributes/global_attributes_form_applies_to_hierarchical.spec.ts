// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Applies-to card (Hierarchical attributes).
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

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
                const {page, globalAttributes} = systemConsolePage;
                const {graph} = globalAttributes;
                await globalAttributes.openNewAttributeForm();
                await expect(page).toHaveURL(/attribute_details/);

                await globalAttributes.displayNameInput.fill(displayName);
                await expect(globalAttributes.uniqueNameValue).toHaveText(expectedName);

                // # Switch type to Hierarchical
                await globalAttributes.typeMenuButton.click();
                await globalAttributes.typeOption('Hierarchical').click();

                // * Empty canvas, no extra required-options copy, External source hidden, Save disabled
                await expect(globalAttributes.typeMenuButton).toContainText('Hierarchical');
                await expect(graph.emptyState).toBeVisible();
                await expect(globalAttributes.externalSource.section).toHaveCount(0);
                await expect(globalAttributes.optionsRequiredError).toHaveCount(0);
                await expect(globalAttributes.optionsRequiredText).toHaveCount(0);
                await expect(globalAttributes.saveButton).toBeDisabled();

                // # Add a root, then a child from its row menu
                await graph.emptyNameInput.fill('Air');
                await graph.emptyAddButton.click();
                await expect(graph.row('Air')).toBeVisible();
                await expect(globalAttributes.saveButton).toBeEnabled();

                await graph.openAddChild('Air');
                await graph.childNameInput.fill('Fighter');
                await graph.childAddButton.click();

                await expect(graph.row('Fighter', 'Air')).toBeVisible();
                await expect(graph.row('Fighter', 'Air')).toHaveAttribute('data-depth', '1');

                await globalAttributes.saveButton.click();

                // * List shows Hierarchical with two options
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                await expect(globalAttributes.typeCell(displayName)).toContainText('Hierarchical');
                await expect(globalAttributes.optionsCell(displayName)).toContainText('2 options');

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
            const {globalAttributes} = systemConsolePage;
            const {graph} = globalAttributes;
            await globalAttributes.openNewAttributeForm();

            await globalAttributes.displayNameInput.fill(displayName);
            await expect(globalAttributes.uniqueNameValue).toHaveText(expectedName);

            await globalAttributes.typeMenuButton.click();
            await globalAttributes.typeOption('Hierarchical').click();

            await graph.emptyNameInput.fill('Engineering');
            await graph.emptyAddButton.click();
            await expect(graph.row('Engineering')).toBeVisible();
            await expect(globalAttributes.saveButton).toBeEnabled();

            // # Try to add the same name again (case-insensitive)
            await graph.addTopNameInput.fill('engineering');
            await graph.addTopNameInput.press('Enter');

            // * Duplicate is refused; the unique-name alert is shown; Save stays enabled
            await expect(globalAttributes.alert).toContainText('"engineering" already exists in this field.');
            await expect(graph.addTopNameInput).toHaveAttribute('aria-invalid', 'true');
            await expect(graph.row('Engineering')).toHaveCount(1);
            await expect(globalAttributes.saveButton).toBeEnabled();
        });

        /**
         * @objective Ensure switching to Hierarchical drops Select options, and switching away
         * from Hierarchical drops graph values.
         */
        test('clears options when switching to Hierarchical and when switching away', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireHierarchicalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {globalAttributes} = systemConsolePage;
            const {graph} = globalAttributes;
            await globalAttributes.openNewAttributeForm();

            await globalAttributes.typeMenuButton.click();
            await globalAttributes.typeOption('Select').click();
            const selectInput = globalAttributes.optionsInput;
            await selectInput.fill('Engineering');
            await selectInput.press('Enter');
            await expect(globalAttributes.optionChipLabels).toHaveText('Engineering');

            await globalAttributes.typeMenuButton.click();
            await globalAttributes.typeOption('Hierarchical').click();
            await expect(globalAttributes.pageText('Engineering')).toHaveCount(0);
            await expect(graph.emptyState).toBeVisible();

            await graph.emptyNameInput.fill('Root');
            await graph.emptyAddButton.click();
            await expect(graph.row('Root')).toBeVisible();

            await globalAttributes.typeMenuButton.click();
            await globalAttributes.typeOption('Select').click();
            await expect(graph.row('Root')).toHaveCount(0);
            await expect(globalAttributes.optionChipLabels).toHaveCount(0);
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
                const {globalAttributes} = systemConsolePage;
                const {graph} = globalAttributes;
                await globalAttributes.openNewAttributeForm();
                await globalAttributes.displayNameInput.fill(displayName);

                await globalAttributes.typeMenuButton.click();
                await globalAttributes.typeOption('Hierarchical').click();

                // # Air and Maritime as sibling roots
                await graph.emptyNameInput.fill('Air');
                await graph.emptyAddButton.click();
                await graph.addTopNameInput.fill('Maritime');
                await graph.addTopAddButton.click();

                // # Open Air's Parents pane and focus the search field
                await graph.openParents('Air');
                const valueMenu = graph.valueMenu('Air');
                await expect(graph.parentsPaneBack).toHaveText('Parents of Air');
                await expect(valueMenu).toBeVisible();

                // Measure the pane, not role=menu. Nested MUI Modal aria-hides the
                // parent menu paper; its getBoundingClientRect can shift ~16px even
                // when the suggestion list is portaled.
                //
                // The menu itself mounts with a grow transition, so read the height only
                // once that has settled — otherwise this baseline lands mid-animation
                // and every later reading looks like unrelated growth.
                const pane = graph.parentsPane;
                const heightBeforeSearch = await graph.waitForStableHeight(pane);
                await graph.parentsPaneSearch.click();

                const suggestions = graph.parentsPaneSuggestions;
                await expect(suggestions).toBeVisible();
                await expect(graph.parentCandidate('Maritime')).toBeVisible();

                // * Suggestions live in a portal below the field, not inside the pane
                const suggestionsAreInsideMenu = await graph.suggestionsAreInsidePane();
                expect(suggestionsAreInsideMenu).toBe(false);

                const listBox = await suggestions.boundingBox();
                const searchBox = await graph.parentsPaneSearch.boundingBox();
                expect(listBox).toBeTruthy();
                expect(searchBox).toBeTruthy();
                expect(listBox!.height).toBeGreaterThan(0);
                expect(listBox!.y).toBeGreaterThan(searchBox!.y);

                // offsetWidth is the value we assign to the paper. boundingBox can
                // disagree by 8–18px once the list is portaled onto document.body.
                const widthDelta = await graph.suggestionsWidthDelta();
                expect(widthDelta).toBeLessThan(1);

                // Nested MUI popover aria-hides the parent menu, so getByRole without
                // includeHidden (and boundingBox visibility checks) cannot resolve it.
                const mountedValueMenu = graph.valueMenu('Air', {includeHidden: true});

                // * Pane does not grow by a suggestion row (~36px). Focus and the
                // nested modal can still shift getBoundingClientRect by ~6–16px. Read the
                // height only once the focus/modal transition has stopped moving it —
                // sampling mid-transition is what made this assertion flaky.
                const heightAfterSearch = await graph.waitForStableHeight(pane);
                expect(Math.abs(heightAfterSearch - heightBeforeSearch)).toBeLessThan(24);
                await expect(mountedValueMenu).toBeAttached();

                await graph.parentCandidate('Maritime').click();
                await expect(graph.row('Air', 'Maritime')).toBeVisible();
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
                const {page, globalAttributes} = systemConsolePage;
                const {graph} = globalAttributes;
                await globalAttributes.openNewAttributeForm();
                await globalAttributes.displayNameInput.fill(displayName);

                await globalAttributes.typeMenuButton.click();
                await globalAttributes.typeOption('Hierarchical').click();

                // # Maritime (root), Air (root) with child Fighter
                await graph.emptyNameInput.fill('Maritime');
                await graph.emptyAddButton.click();
                await graph.addTopNameInput.fill('Air');
                await graph.addTopAddButton.click();
                await graph.openAddChild('Air');
                await graph.childNameInput.fill('Fighter');
                await graph.childAddButton.click();

                // # Open Air's Parents pane and grant Maritime as a parent (newly reaches Fighter)
                await graph.openParents('Air');
                await expect(graph.parentsPaneBack).toHaveText('Parents of Air');
                await graph.parentsPaneSearch.click();
                await graph.parentCandidate('Maritime').click();

                await expect(graph.grantConfirmModal).toBeVisible();
                await expect(graph.grantConfirmHeading('Maritime')).toBeVisible();
                await expect(graph.grantConfirmMessage('Air', 'Maritime')).toBeVisible();
                await expect(graph.valueMenu('Air')).toHaveCount(0);
                await expect(graph.menuBackdrop).toHaveCount(0);

                await graph.grantConfirmAddButton.click();

                // * Air now sits under Maritime as well as at the root of Fighter
                await expect(graph.row('Air', 'Maritime')).toBeVisible();
                await expect(graph.row('Fighter', 'Air')).toBeVisible();

                await globalAttributes.saveButton.click();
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
                const {page, globalAttributes} = systemConsolePage;
                const {graph} = globalAttributes;
                await globalAttributes.openNewAttributeForm();
                await globalAttributes.displayNameInput.fill(displayName);

                await globalAttributes.typeMenuButton.click();
                await globalAttributes.typeOption('Hierarchical').click();

                await graph.emptyNameInput.fill('Air');
                await graph.emptyAddButton.click();
                await graph.openAddChild('Air');
                await graph.childNameInput.fill('Fighter');
                await graph.childAddButton.click();

                // # Delete Air — blocked because Fighter would be orphaned
                await graph.openDelete('Air');
                await expect(graph.cannotDeleteHeading('Air')).toBeVisible();
                await expect(graph.cannotDeleteMessage('Air')).toBeVisible();
                await graph.cannotDeleteGoToButton('Fighter').click();

                // * Air and Fighter are both still on the canvas, and Go to flashes Fighter
                await expect(graph.row('Air')).toBeVisible();
                await expect(graph.row('Fighter', 'Air')).toBeVisible();
                await expect(graph.row('Fighter', 'Air')).toHaveClass(/attribute-options-graph-values__row--highlight/);

                // # Delete the leaf — no confirm; the row is removed immediately
                await graph.openDelete('Fighter', 'Air');

                await expect(graph.row('Fighter', 'Air')).toHaveCount(0);
                await expect(graph.row('Air')).toBeVisible();

                await globalAttributes.saveButton.click();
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
