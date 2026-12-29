// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Create form (external source linking).
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

import {expect, test} from '@mattermost/playwright-lib';

import {
    GLOBAL_ATTRIBUTES_ADMIN_PATH,
    createGlobalAttributeField,
    createLinkedDependentField,
    deleteAppliesToAttributeAndLinkedFieldsIfExists,
    deleteGlobalAttributeFieldIfExists,
    fetchLinkedFieldsForTemplate,
    requireGlobalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('create attribute', () => {
        /**
         * @objective Ensure a Text attribute can be linked to AD/LDAP via the external source
         * picker end-to-end, and that the Attribute Management list picks up the new attrs.ldap
         * value with no further changes needed on that page.
         */
        test('creates a Text attribute linked to AD/LDAP via the external source picker', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the bare-Text test above.
            // This one only uses expectedName for cleanup, so an over-long prefix leaked the
            // created field onto the shared server instead of failing loudly.
            const displayName = `Playwright Ldap ${timestamp}`;
            const expectedName = `playwright_ldap_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);

                // # Open the external source picker and link AD/LDAP.
                // A bare getByRole('textbox') is ambiguous -- it also matches the
                // admin sidebar's "Find settings" filter and the Display name input
                // already on the page -- so scope to the AttributeModal dialog once
                // it's open, rather than the whole page.
                await systemConsolePage.page.getByTestId('attributeExternalSourceTrigger').click();
                await systemConsolePage.page.getByRole('menuitem', {name: /^AD\/LDAP/}).click();
                const ldapDialog = systemConsolePage.page.getByRole('dialog');
                await expect(ldapDialog).toBeVisible();
                await ldapDialog.getByRole('textbox').fill('employeeID');
                await ldapDialog.getByRole('button', {name: 'Save'}).click();

                // * A chip for AD/LDAP now appears on the Options line, prefixed by Synced with, and Type shows Text
                await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).toBeVisible();
                await expect(systemConsolePage.page.getByTestId('attributeTypeMenuButton')).toContainText('Text');
                await expect(systemConsolePage.page.getByTestId('attributeExternalSourceSynced')).toContainText(
                    'Synced with',
                );

                await systemConsolePage.page.getByTestId('saveSetting').click();

                // * The new attribute shows "AD/LDAP" in the Source column
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-source')).toContainText('AD/LDAP');
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure both AD/LDAP and SAML can be linked on the same attribute, that an
         * already-linked source is excluded from the "add" menu (once both are linked, only
         * OpenID Connect is left, disabled because it can't be combined with them), and that
         * each chip shows the actual linked value, not just the source name.
         */
        test('links both AD/LDAP and SAML, excludes an already-linked source from the menu, and shows the linked value in each chip', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Short prefix: see the 40-char Unique name cap noted in the bare-Text test above
            const displayName = `Playwright Dual ${timestamp}`;
            const expectedName = `playwright_dual_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await systemConsolePage.page.getByTestId('newAttributeButton').click();
                await systemConsolePage.page.getByTestId('attributeDisplayNameInput').fill(displayName);

                // # Before anything is linked, the menu offers both sources
                await systemConsolePage.page.getByTestId('attributeExternalSourceTrigger').click();
                await expect(systemConsolePage.page.getByRole('menuitem', {name: /^AD\/LDAP/})).toBeVisible();
                await expect(systemConsolePage.page.getByRole('menuitem', {name: /^SAML/})).toBeVisible();

                // # Link AD/LDAP
                await systemConsolePage.page.getByRole('menuitem', {name: /^AD\/LDAP/}).click();
                await systemConsolePage.page.getByPlaceholder('department').fill('employeeID');
                await systemConsolePage.page.getByRole('button', {name: 'Save'}).click();

                // * The chip shows the source and the value that was actually typed
                await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).toHaveText(
                    'AD/LDAP: employeeID',
                );

                // # Reopen the trigger -- AD/LDAP is no longer offered, only SAML
                await systemConsolePage.page.getByTestId('attributeExternalSourceTrigger').click();
                await expect(systemConsolePage.page.getByRole('menuitem', {name: /^SAML/})).toBeVisible();
                await expect(systemConsolePage.page.getByRole('menuitem', {name: /^AD\/LDAP/})).not.toBeVisible();

                // # Link SAML too
                await systemConsolePage.page.getByRole('menuitem', {name: /^SAML/}).click();
                await systemConsolePage.page.getByPlaceholder('department').fill('position');
                await systemConsolePage.page.getByRole('button', {name: 'Save'}).click();

                // * Both chips are shown with their own values
                await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).toHaveText(
                    'AD/LDAP: employeeID',
                );
                await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-saml')).toHaveText(
                    'SAML: position',
                );

                // * Only OpenID Connect is left, disabled because it can't be combined with them
                await systemConsolePage.page.getByTestId('attributeExternalSourceTrigger').click();
                await expect(systemConsolePage.page.getByRole('menuitem')).toHaveCount(1);
                const openIdItem = systemConsolePage.page.getByRole('menuitem', {name: /^OpenID Connect/});
                await expect(openIdItem).toBeDisabled();
                await expect(openIdItem).toContainText("Can't be combined with AD/LDAP and SAML");
                await systemConsolePage.page.keyboard.press('Escape');

                await systemConsolePage.page.getByTestId('saveSetting').click();

                // * With both linked, the list's Source column shows both sources together
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                const row = systemConsolePage.page.locator('tr', {
                    has: systemConsolePage.page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-source')).toContainText('AD/LDAP, SAML');
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure changing a template's AD/LDAP sync source on Save also updates the
         * already-linked Users field. LDAP sync reads attrs.ldap on the Users field (copied only
         * at create), so a template-only edit would otherwise leave sync on the stale mapping.
         */
        test('cascades an edited AD/LDAP sync source onto an already-linked Users field on Save', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_sync_cascade_${timestamp}`;
            const displayName = `Playwright Sync Cascade ${timestamp}`;

            try {
                const template = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName, ldap: 'oldDept'},
                });
                await createLinkedDependentField(adminClient, name, template.id, 'text', 'user', {
                    display_name: displayName,
                });

                // * Create copied ldap onto the Users field (the sync mapping LDAP actually reads)
                let linkedFields = await fetchLinkedFieldsForTemplate(adminClient, template.id);
                let userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.ldap).toBe('oldDept');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}/attribute_details/${template.id}`);

                // # Edit the AD/LDAP chip to a new directory attribute and save
                await page.getByTestId('attributeExternalSourceChip-ldap-edit').click();
                const input = page.getByPlaceholder('department');
                await expect(input).toHaveValue('oldDept');
                await input.fill('newDept');
                await page.getByRole('button', {name: 'Save'}).click();
                await expect(page.getByTestId('attributeExternalSourceChip-ldap')).toHaveText('AD/LDAP: newDept');

                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                // * The linked Users field's attrs.ldap moved with the template — not left at oldDept
                linkedFields = await fetchLinkedFieldsForTemplate(adminClient, template.id);
                userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.ldap).toBe('newDept');
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Ensure clearing a template's AD/LDAP sync source on Save also clears it on
         * the already-linked Users field, so LDAP sync stops writing that field.
         */
        test('clears ldap on an already-linked Users field when the template sync source is removed', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_sync_clear_${timestamp}`;
            const displayName = `Playwright Sync Clear ${timestamp}`;

            try {
                const template = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName, ldap: 'oldDept'},
                });
                await createLinkedDependentField(adminClient, name, template.id, 'text', 'user', {
                    display_name: displayName,
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}/attribute_details/${template.id}`);

                // # Remove the AD/LDAP link and save
                await page.getByTestId('attributeExternalSourceChip-ldap-remove').click();
                await expect(page.getByTestId('attributeExternalSourceChip-ldap')).toHaveCount(0);
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                // * Users field no longer carries attrs.ldap (empty/absent — sync will skip it)
                const linkedFields = await fetchLinkedFieldsForTemplate(adminClient, template.id);
                const userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.ldap || '').toBe('');
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Ensure a linked chip's edit action reopens the modal pre-filled and commits
         * a changed value, and that its remove action clears the link immediately with no modal.
         */
        test("edits a linked chip's value via its edit action, and removes a link via its remove action with no modal", async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            await systemConsolePage.page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

            await systemConsolePage.page.getByTestId('newAttributeButton').click();

            // # Link AD/LDAP
            await systemConsolePage.page.getByTestId('attributeExternalSourceTrigger').click();
            await systemConsolePage.page.getByRole('menuitem', {name: /^AD\/LDAP/}).click();
            await systemConsolePage.page.getByPlaceholder('department').fill('employeeID');
            await systemConsolePage.page.getByRole('button', {name: 'Save'}).click();
            await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).toHaveText(
                'AD/LDAP: employeeID',
            );

            // # Click the chip's edit action -- the modal reopens pre-filled with the current value
            await systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap-edit').click();
            await expect(systemConsolePage.page.getByPlaceholder('department')).toHaveValue('employeeID');

            // # Change the value and save
            await systemConsolePage.page.getByPlaceholder('department').fill('newEmployeeID');
            await systemConsolePage.page.getByRole('button', {name: 'Save'}).click();
            await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).toHaveText(
                'AD/LDAP: newEmployeeID',
            );

            // # Click the chip's remove action -- the link clears immediately, no modal opens
            await systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap-remove').click();
            await expect(systemConsolePage.page.getByTestId('attributeExternalSourceChip-ldap')).not.toBeVisible();
            await expect(systemConsolePage.page.getByPlaceholder('department')).not.toBeVisible();

            // * The trigger is back, offering AD/LDAP again since nothing is linked anymore
            await expect(systemConsolePage.page.getByTestId('attributeExternalSourceTrigger')).toBeVisible();
        });

        /**
         * @objective Ensure linking a source keeps a Select, hands its options to the sync and holds
         * Save until the attribute applies to Users, whose sync provides them, while a type the source
         * cannot populate is converted to Text after a warning. Either way Type stays locked until
         * the last chip is removed.
         */
        test('keeps a Select linked to a source, and warns before converting a type the source cannot populate', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const page = systemConsolePage.page;
            await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

            await page.getByTestId('newAttributeButton').click();
            await page.getByTestId('attributeDisplayNameInput').fill(`Playwright Synced Select ${Date.now()}`);

            // # Switch to Select, then link AD/LDAP
            const typeButton = page.getByTestId('attributeTypeMenuButton');
            await typeButton.click();
            await page.getByRole('menuitemradio', {name: 'Select', exact: true}).click();
            await page.getByTestId('attributeExternalSourceTrigger').click();
            await page.getByRole('menuitem', {name: /^AD\/LDAP/}).click();

            // * The source can populate a Select, so the modal warns of no conversion
            await expect(page.getByPlaceholder('department')).toBeVisible();
            await expect(page.getByText(/converted to a TEXT attribute/i)).not.toBeVisible();

            await page.getByPlaceholder('department').fill('departmentNumber');
            await page.getByRole('button', {name: 'Save'}).click();

            // * Type stays Select and is locked, and the sync owns the options
            await expect(page.getByTestId('attributeExternalSourceChip-ldap')).toBeVisible();
            await expect(typeButton).toContainText('Select');
            await expect(typeButton).toBeDisabled();
            await expect(page.getByTestId('attributeOptionsSyncedHelp')).toContainText(
                'Options are managed by the AD/LDAP sync.',
            );

            // * Save waits for Users, whose sync provides the options
            await expect(page.getByTestId('attributeOptionsNeedUsersError')).toBeVisible();
            await expect(page.getByTestId('saveSetting')).toBeDisabled();

            // # Apply it to Users
            await page.getByTestId('attributeAppliesToAddResourceButtonHeader').click();
            await page.getByRole('menuitem', {name: 'Users'}).click();

            // * Save is available
            await expect(page.getByTestId('attributeOptionsNeedUsersError')).not.toBeVisible();
            await expect(page.getByTestId('saveSetting')).toBeEnabled();

            // # Remove the chip and switch to Ranked, a type the source cannot populate
            await page.getByTestId('attributeExternalSourceChip-ldap-remove').click();
            await expect(typeButton).toBeEnabled();
            await typeButton.click();
            await page.getByRole('menuitemradio', {name: 'Ranked', exact: true}).click();
            await page.getByTestId('attributeExternalSourceTrigger').click();
            await page.getByRole('menuitem', {name: /^AD\/LDAP/}).click();

            // * The modal warns the field will convert to Text
            await expect(page.getByText(/converted to a TEXT attribute/i)).toBeVisible();

            // # Save the link anyway
            await page.getByPlaceholder('department').fill('employeeID');
            await page.getByRole('button', {name: 'Save'}).click();

            // * Type switched to Text and is locked
            await expect(page.getByTestId('attributeExternalSourceChip-ldap')).toBeVisible();
            await expect(typeButton).toContainText('Text');
            await expect(typeButton).toBeDisabled();

            // # Remove the chip
            await page.getByTestId('attributeExternalSourceChip-ldap-remove').click();

            // * Type is editable again
            await expect(typeButton).toBeEnabled();
        });
    });
});
