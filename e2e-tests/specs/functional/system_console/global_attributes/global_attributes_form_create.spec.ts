// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Create form (Definition, Unique name, types, options).
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

import {expect, test} from '@mattermost/playwright-lib';

import {
    GLOBAL_ATTRIBUTES_ADMIN_PATH,
    deleteGlobalAttributeFieldIfExists,
    getGlobalAttributeFieldByName,
    requireGlobalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('create attribute', () => {
        /**
         * @objective Ensure the full create flow works end-to-end: the "New attribute" button
         * navigates to the create page, the Unique name live-updates from Display name, the
         * Edit/Done toggle round-trips correctly, and Save creates a real bare Text template
         * that shows up back in the Attribute Management list.
         */
        test('creates a bare Text attribute via the New attribute page and shows it in the list', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            // Avoids an "E2E" prefix: slugifyForCEL's camelCase/digit-boundary regex
            // (webapp/channels/src/utils/properties.ts) inserts an underscore between
            // any lowercase-or-digit character immediately followed by an uppercase
            // one, so "E2E ..." would actually slugify to "e2_e_..." (verified against
            // slugifyForCEL directly), not the naively-expected "e2e_...". "Playwright"
            // has no internal case/digit boundary, so its derived slug is unambiguous.
            // The prefix is kept short on purpose: the Unique name input is capped at
            // Constants.MAX_CUSTOM_ATTRIBUTE_NAME_LENGTH (40), and a 13-digit Date.now()
            // leaves only 27 characters for everything before it. A longer prefix derives
            // a silently truncated slug that no longer matches the expectation below.
            const timestamp = Date.now();
            const displayName = `Playwright Attr ${timestamp}`;
            const expectedName = `playwright_attr_${timestamp}`;

            try {
                // # Log in and open the Attribute Management page
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                // # Click "New attribute" to open the create page
                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

                // # Fill in the Display name; the Unique name caption auto-derives live
                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

                // # Exercise the Edit/Done round-trip once, confirming the input is focused
                // and seeded, then revert back to static display without changing the value
                await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
                const nameInput = systemConsolePage.page.getByTestId('attributeNameInput');
                await expect(nameInput).toBeFocused();
                await expect(nameInput).toHaveValue(expectedName);
                await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

                // # Save
                await systemConsolePage.page.getByTestId('saveSetting').click();

                // * Redirected back to the Attribute Management list
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                // * The new attribute renders with the expected Display name, Type, and Source
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-name')).toHaveText(displayName);
                await expect(row.getByTestId('global-attribute-type')).toContainText('Text');
                await expect(row.getByTestId('global-attribute-source')).toContainText('Managed here');
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure a Display name that auto-slugs straight to a reserved CEL word shows
         * a specific inline error, disables Save, and does not navigate away — without the admin
         * ever clicking "Edit" to reach the manual Name input.
         */
        test('shows an inline error and does not navigate away when the auto-derived Name is a reserved word', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            // # Log in and open the Attribute Management page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

            // # Open the create page
            await systemConsolePage.page.getByTestId('newAttributeButton').click();
            await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

            // # Type a Display name that auto-slugs straight to a reserved CEL keyword
            await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill('For');

            // * Inline validation error is shown without ever clicking "Edit"
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toContainText('reserved word');
            // * Save is disabled
            await expect(systemConsolePage.page.getByTestId('saveSetting')).toBeDisabled();

            // * No navigation occurred
            await expect(systemConsolePage.page).toHaveURL(/attribute_details/);
        });

        /**
         * @objective Ensure "Done", Enter, and blur all refuse to commit an invalid manual Unique
         * name, so a reserved word can never be left sitting in the field, and that correcting the
         * value unblocks the commit and lets the attribute save for real.
         */
        test('blocks Done, Enter, and blur while the manual Unique name is a reserved word, then commits once corrected', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // The prefix is kept short deliberately: the Unique name input is capped at
            // Constants.MAX_CUSTOM_ATTRIBUTE_NAME_LENGTH (40), and a 13-digit Date.now() leaves
            // only 27 characters ahead of it. A longer prefix derives a silently truncated slug
            // that no longer matches the expectations below.
            const displayName = `Playwright Resv ${timestamp}`;
            const autoDerivedName = `playwright_resv_${timestamp}`;
            // The corrected value -- typed by appending to the rejected "for", which is how an
            // admin would actually fix it. Still starts with a letter, so it stays a valid
            // CEL identifier, and the timestamp keeps it unique across runs.
            const correctedName = `for_${timestamp}`;

            try {
                // # Log in and open the create page
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(
                    autoDerivedName,
                );

                // # Open the manual Name editor and replace the auto-derived slug with a reserved word
                await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
                const nameInput = systemConsolePage.page.getByTestId('attributeNameInput');
                await nameInput.fill('for');

                // * The inline error appears and Done reports itself as unavailable, while staying
                // focusable (aria-disabled, not the disabled attribute) and pointing at the reason
                const doneLink = systemConsolePage.page.getByTestId('attributeNameEditLink');
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toContainText(
                    'reserved word',
                );
                await expect(doneLink).toHaveAttribute('aria-disabled', 'true');
                await expect(doneLink).toHaveAttribute('aria-describedby', 'attribute-unique-name-error');

                // * Still reachable by keyboard -- this is the whole reason the block is expressed
                // as aria-disabled rather than the disabled attribute, which would drop Done out
                // of the tab order and leave a keyboard user with no way to discover why
                await nameInput.press('Tab');
                await expect(doneLink).toBeFocused();

                // # Click Done anyway. `force` skips Playwright's own actionability checks, which
                // treat aria-disabled as disabled and would otherwise refuse to dispatch the click
                // -- the point of this step is that the click really does reach the handler and is
                // rejected there, not that Playwright declined to send it.
                await doneLink.click({force: true});

                // * Rejected -- the editor is still open with the reserved word still in it,
                // rather than the value being committed into the field behind a lingering error
                await expect(nameInput).toBeVisible();
                await expect(nameInput).toHaveValue('for');
                await expect(doneLink).toHaveText('Done');

                // # Press Enter, which routes through the same commit path
                await nameInput.press('Enter');

                // * Also rejected
                await expect(nameInput).toBeVisible();
                await expect(nameInput).toHaveValue('for');
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toContainText(
                    'reserved word',
                );

                // # Click away onto the Display name field (blur), same commit path as Done/Enter
                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').click();

                // * Also rejected -- the editor stays open rather than committing on click-away
                await expect(nameInput).toBeVisible();
                await expect(nameInput).toHaveValue('for');
                await expect(doneLink).toHaveText('Done');

                // # Correct the value by typing the rest of the identifier
                await nameInput.click();
                await nameInput.press('End');
                await nameInput.pressSequentially(`_${timestamp}`);

                // * The error clears and Done is live again
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toHaveCount(0);
                await expect(doneLink).not.toHaveAttribute('aria-disabled', 'true');

                // # Commit with Enter this time
                await nameInput.press('Enter');

                // * Committed -- the editor closed and the corrected Name is shown
                await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toHaveCount(0);
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(correctedName);

                // # Save
                await systemConsolePage.page.getByTestId('saveSetting').click();

                // * The attribute was created with the corrected Name
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-name')).toHaveText(displayName);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, correctedName);
            }
        });

        /**
         * @objective Ensure the blocked Done is not a dead end: an admin who has typed an invalid
         * Unique name can still get out by clearing the field (which reverts) or by pressing
         * Escape (which discards), without ever having to fix the value first.
         */
        test('leaves both escape hatches open when the manual Unique name is invalid', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the reserved-word test above
            const displayName = `Playwright Esc ${timestamp}`;
            const autoDerivedName = `playwright_esc_${timestamp}`;

            // # Log in and open the create page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await systemConsolePage.page.getByTestId('newAttributeButton').click();
            await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

            await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);

            // # Escape hatch 1: clear the field. An empty Name has no validation error, so Done
            // goes live again and applies its usual revert.
            await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
            const nameInput = systemConsolePage.page.getByTestId('attributeNameInput');
            await nameInput.fill('for');

            const doneLink = systemConsolePage.page.getByTestId('attributeNameEditLink');
            await expect(doneLink).toHaveAttribute('aria-disabled', 'true');

            await nameInput.fill('');
            await expect(doneLink).not.toHaveAttribute('aria-disabled', 'true');
            await doneLink.click();

            // * Exited edit mode, reverted to the auto-derived slug, no error left behind
            await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toHaveCount(0);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(autoDerivedName);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toHaveCount(0);

            // # Escape hatch 2: press Escape while the field is invalid, discarding the edit
            await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
            await systemConsolePage.page.getByTestId('attributeNameInput').fill('for');
            await expect(systemConsolePage.page.getByTestId('attributeNameEditLink')).toHaveAttribute(
                'aria-disabled',
                'true',
            );
            await systemConsolePage.page.getByTestId('attributeNameInput').press('Escape');

            // * Exited edit mode with the reserved word discarded
            await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toHaveCount(0);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(autoDerivedName);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameError')).toHaveCount(0);

            // * Save is available again, since the Name is back to a valid auto-derived slug
            await expect(systemConsolePage.page.getByTestId('saveSetting')).toBeEnabled();
        });

        /**
         * @objective Ensure clicking away from the Unique name input is the same as Done: an
         * unchanged seed keeps auto-derivation live, and an actual edit pins the Name so further
         * Display name changes no longer rewrite it. Mirrors the channel URL field in create/settings.
         */
        test('treats clicking away from Unique name as Done: no-op keeps derivation, an edit pins', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the reserved-word test above
            const displayName = `Playwright Blur ${timestamp}`;
            const autoDerivedName = `playwright_blur_${timestamp}`;
            const extendedDisplayName = `${displayName} Two`;
            const extendedAutoDerivedName = `${autoDerivedName}_two`;
            const pinnedName = `custom_blur_${timestamp}`;

            // # Log in and open the create page
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await systemConsolePage.page.getByTestId('newAttributeButton').click();
            await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

            const displayNameInput = systemConsolePage.page.getByTestId('attributeDisplayNameInput');
            await displayNameInput.fill(displayName);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(autoDerivedName);

            // # Open the editor and click away without changing the seeded value
            await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
            await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toBeFocused();
            await displayNameInput.click();

            // * Exited edit mode, still showing the auto-derived slug
            await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toHaveCount(0);
            await expect(systemConsolePage.page.getByTestId('attributeNameEditLink')).toHaveText('Edit');
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(autoDerivedName);

            // * Auto-derivation is still live
            await displayNameInput.fill(extendedDisplayName);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(
                extendedAutoDerivedName,
            );

            // # Open the editor, type a different Name, and click away
            await systemConsolePage.page.getByTestId('attributeNameEditLink').click();
            await systemConsolePage.page.getByTestId('attributeNameInput').fill(pinnedName);
            await displayNameInput.click();

            // * Committed -- the editor closed and the typed Name is shown
            await expect(systemConsolePage.page.getByTestId('attributeNameInput')).toHaveCount(0);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(pinnedName);

            // * Manual override stays in effect -- further Display name edits do not overwrite it
            await displayNameInput.fill(`${extendedDisplayName} Three`);
            await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(pinnedName);
        });

        /**
         * @objective Ensure a Select attribute can be created end-to-end with a real options
         * editor: type switch, add two options via Enter, Save is blocked until an option exists,
         * and the saved attribute shows the correct type/option count back in the list.
         */
        test('creates a Select attribute with two options via the options editor', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the bare-Text test above
            const displayName = `Playwright Select ${timestamp}`;
            const expectedName = `playwright_select_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

                // # Switch type to Select
                await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
                await systemConsolePage.page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();

                // * Save is disabled with zero options, with an inline reason shown
                await expect(systemConsolePage.page.getByTestId('attributeOptionsRequiredError')).toContainText(
                    'At least one option is required',
                );
                await expect(systemConsolePage.page.getByTestId('saveSetting')).toBeDisabled();

                // # Add two options via Enter
                const optionsInput = systemConsolePage.page.getByTestId('attributeOptionsValues__addInput');
                await optionsInput.fill('Engineering');
                await optionsInput.press('Enter');
                await optionsInput.fill('Sales');
                await optionsInput.press('Enter');

                // * Save is now enabled
                await expect(systemConsolePage.page.getByTestId('saveSetting')).toBeEnabled();
                await systemConsolePage.page.getByTestId('saveSetting').click();

                // * Redirected back to the list, showing the correct type and option count
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-type')).toContainText('Select');
                await expect(row.getByTestId('global-attribute-options')).toContainText('2 options');
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure a Rank attribute can be created end-to-end, including reordering an
         * option via the keyboard-accessible "Rank" popover before Save, and that the saved
         * attribute shows the correct type/option count in the list.
         */
        test('creates a Rank attribute, reorders an option via the Rank popover, and saves', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the bare-Text test above
            const displayName = `Playwright Ranked ${timestamp}`;
            const expectedName = `playwright_ranked_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(expectedName);

                await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
                await systemConsolePage.page.getByRole('menuitemradio', {name: /Ranked/}).click();

                const optionsInput = systemConsolePage.page.getByTestId('attributeOptionsRankValues__addInput');
                await optionsInput.fill('Low');
                await optionsInput.press('Enter');
                await optionsInput.fill('High');
                await optionsInput.press('Enter');

                // * Chips render in ascending rank order
                const chipLabels = systemConsolePage.page.getByTestId('attributeOptionsRankValues__chipLabel');
                await expect(chipLabels).toHaveText(['Low', 'High']);

                // # Reorder "High" to position 1 via its popover's Rank submenu.
                // The submenu opens on hover (components/menu/sub_menu.tsx) and closes
                // as soon as the pointer leaves the "Rank" trigger -- a second .click()
                // on the nested item would move the mouse off the trigger first, racing
                // the close and detaching the item mid-click. Hover to open, then select
                // with the keyboard so the pointer never leaves the trigger.
                await chipLabels.filter({hasText: 'High'}).click();
                const rankTrigger = systemConsolePage.page.getByText('Rank', {exact: true});
                await rankTrigger.hover();
                const rankOneOption = systemConsolePage.page.getByRole('menuitemradio', {name: '1'});
                await rankOneOption.waitFor();
                await rankOneOption.focus();
                await systemConsolePage.page.keyboard.press('Enter');

                // * Reordered — "High" now renders first
                await expect(chipLabels).toHaveText(['High', 'Low']);

                await systemConsolePage.page.getByTestId('saveSetting').click();

                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-type')).toContainText('Ranked');
                await expect(row.getByTestId('global-attribute-options')).toContainText('2 options');
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure the Type menu lists Phone and URL alongside the other createable
         * types, defaults to Text, and hides Email (CPA already hid it; the server still
         * accepts value_type email via the API).
         */
        test('type menu lists Text, Phone, URL, Select, Multiselect, and Ranked, with Text checked and Email hidden', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await systemConsolePage.page.getByTestId('newAttributeButton').click();
            await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

            await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();

            for (const label of ['Text', 'Phone', 'URL', 'Select', 'Multiselect', 'Ranked']) {
                await expect(
                    systemConsolePage.page.getByRole('menuitemradio', {name: label, exact: true}),
                ).toBeVisible();
            }
            await expect(
                systemConsolePage.page.getByRole('menuitemradio', {name: 'Text', exact: true}),
            ).toHaveAttribute('aria-checked', 'true');
            await expect(systemConsolePage.page.getByRole('menuitemradio', {name: 'Email', exact: true})).toHaveCount(
                0,
            );
        });

        for (const {uiType, valueType, displayPrefix, expectedNamePrefix} of [
            {
                uiType: 'Phone',
                valueType: 'phone',
                displayPrefix: 'Playwright Phone',
                expectedNamePrefix: 'playwright_phone',
            },
            {uiType: 'URL', valueType: 'url', displayPrefix: 'Playwright Url', expectedNamePrefix: 'playwright_url'},
        ] as const) {
            /**
             * @objective Ensure a Phone or URL attribute can be created end-to-end as type
             * text with the matching attrs.value_type, and the list Type column shows that
             * subtype rather than Text.
             */
            test(`creates a ${uiType} attribute as type text with attrs.value_type ${valueType}`, async ({pw}) => {
                await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
                const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

                const timestamp = Date.now();
                // Short prefix: see the 40-char Unique name cap noted in the bare-Text test above
                const displayName = `${displayPrefix} ${timestamp}`;
                const expectedName = `${expectedNamePrefix}_${timestamp}`;

                try {
                    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                    await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                    await systemConsolePage.page.getByTestId('newAttributeButton').click();
                    await expect(systemConsolePage.page).toHaveURL(/attribute_details/);

                    await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);
                    await expect(systemConsolePage.page.getByTestId('attributeUniqueNameValue')).toHaveText(
                        expectedName,
                    );

                    await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
                    await systemConsolePage.page.getByRole('menuitemradio', {name: uiType, exact: true}).click();

                    // * Phone/URL keep the free-text options help — they are text subtypes,
                    // not option lists
                    await expect(systemConsolePage.page.getByTestId('attributeOptionsHelp')).toBeVisible();
                    await expect(systemConsolePage.page.getByTestId('attributeOptionsValues')).toHaveCount(0);
                    await expect(systemConsolePage.page.getByTestId('attributeTypeMenuButton')).toContainText(uiType);

                    await systemConsolePage.page.getByTestId('saveSetting').click();

                    await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                    const row = systemConsolePage.page.locator('tr', {
                        has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                    });
                    await expect(row.getByTestId('global-attribute-type')).toContainText(uiType);
                    await expect(row.getByTestId('global-attribute-options')).toContainText('Free Text');

                    const field = await getGlobalAttributeFieldByName(adminClient, expectedName);
                    expect(field?.type).toBe('text');
                    expect(field?.attrs?.value_type).toBe(valueType);
                } finally {
                    await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
                }
            });
        }

        /**
         * @objective Ensure switching type mid-form preserves already-entered options rather than
         * discarding them, per the ticket's "freely switch types" requirement.
         */
        test('preserves already-entered options when switching type away and back', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

            await systemConsolePage.page.getByTestId('newAttributeButton').click();

            await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
            await systemConsolePage.page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();
            const optionsInput = systemConsolePage.page.getByTestId('attributeOptionsValues__addInput');
            await optionsInput.fill('Engineering');
            await optionsInput.press('Enter');

            // # Switch to Text (options editor unmounts) and back to Select
            await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
            await systemConsolePage.page.getByRole('menuitemradio', {name: 'Text', exact: true}).click();
            await expect(systemConsolePage.page.getByTestId('attributeOptionsValues')).toHaveCount(0);

            await systemConsolePage.page.getByTestId('attributeTypeMenuButton').click();
            await systemConsolePage.page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();

            // * The previously-entered option is still there, not discarded
            await expect(systemConsolePage.page.getByTestId('attributeOptionsValues__chipLabel')).toHaveText(
                'Engineering',
            );
        });
    });
});
