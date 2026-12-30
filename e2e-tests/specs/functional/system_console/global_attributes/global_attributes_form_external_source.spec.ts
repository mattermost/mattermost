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
                await systemConsolePage.globalAttributes.openNewAttributeForm();
                await systemConsolePage.globalAttributes.displayNameInput.fill(displayName);

                // # Open the external source picker and link AD/LDAP.
                // A bare getByRole('textbox') is ambiguous -- it also matches the
                // admin sidebar's "Find settings" filter and the Display name input
                // already on the page -- so scope to the AttributeModal dialog once
                // it's open, rather than the whole page.
                await systemConsolePage.globalAttributes.externalSource.trigger.click();
                await systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP').click();
                await expect(systemConsolePage.globalAttributes.externalSource.dialog).toBeVisible();
                await systemConsolePage.globalAttributes.externalSource.dialogInput.fill('employeeID');
                await systemConsolePage.globalAttributes.externalSource.dialogSaveButton.click();

                // * A chip for AD/LDAP now appears on the Options line, prefixed by Synced with, and Type shows Text
                await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toBeVisible();
                await expect(systemConsolePage.globalAttributes.typeMenuButton).toContainText('Text');
                await expect(systemConsolePage.globalAttributes.externalSource.synced).toContainText('Synced with');

                await systemConsolePage.globalAttributes.saveButton.click();

                // * The new attribute shows "AD/LDAP" in the Source column
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                await expect(systemConsolePage.globalAttributes.sourceCell(displayName)).toContainText('AD/LDAP');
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
                await systemConsolePage.globalAttributes.openNewAttributeForm();
                await systemConsolePage.globalAttributes.displayNameInput.fill(displayName);

                // # Before anything is linked, the menu offers both sources
                await systemConsolePage.globalAttributes.externalSource.trigger.click();
                await expect(systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP')).toBeVisible();
                await expect(systemConsolePage.globalAttributes.externalSource.menuItem('SAML')).toBeVisible();

                // # Link AD/LDAP
                await systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP').click();
                await systemConsolePage.globalAttributes.externalSource.valueInput.fill('employeeID');
                await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();

                // * The chip shows the source and the value that was actually typed
                await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveText(
                    'AD/LDAP: employeeID',
                );

                // # Reopen the trigger -- AD/LDAP is no longer offered, only SAML
                await systemConsolePage.globalAttributes.externalSource.trigger.click();
                await expect(systemConsolePage.globalAttributes.externalSource.menuItem('SAML')).toBeVisible();
                await expect(systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP')).not.toBeVisible();

                // # Link SAML too
                await systemConsolePage.globalAttributes.externalSource.menuItem('SAML').click();
                await systemConsolePage.globalAttributes.externalSource.valueInput.fill('position');
                await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();

                // * Both chips are shown with their own values
                await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveText(
                    'AD/LDAP: employeeID',
                );
                await expect(systemConsolePage.globalAttributes.externalSource.chip('saml')).toHaveText(
                    'SAML: position',
                );

                // * Only OpenID Connect is left, disabled because it can't be combined with them
                await systemConsolePage.globalAttributes.externalSource.trigger.click();
                await expect(systemConsolePage.globalAttributes.externalSource.menuItems).toHaveCount(1);
                const openIdItem = systemConsolePage.globalAttributes.externalSource.menuItem('OpenID Connect');
                await expect(openIdItem).toBeDisabled();
                await expect(openIdItem).toContainText("Can't be combined with AD/LDAP and SAML");
                await systemConsolePage.globalAttributes.externalSource.closeMenu();

                await systemConsolePage.globalAttributes.saveButton.click();

                // * With both linked, the list's Source column shows both sources together
                await expect(systemConsolePage.page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                await expect(systemConsolePage.globalAttributes.sourceCell(displayName)).toContainText('AD/LDAP, SAML');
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
                await systemConsolePage.globalAttributes.gotoEdit(template.id);

                // # Edit the AD/LDAP chip to a new directory attribute and save
                await systemConsolePage.globalAttributes.externalSource.chipEditButton('ldap').click();
                const input = systemConsolePage.globalAttributes.externalSource.valueInput;
                await expect(input).toHaveValue('oldDept');
                await input.fill('newDept');
                await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();
                await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveText(
                    'AD/LDAP: newDept',
                );

                await systemConsolePage.globalAttributes.saveButton.click();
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
                await systemConsolePage.globalAttributes.gotoEdit(template.id);

                // # Remove the AD/LDAP link and save
                await systemConsolePage.globalAttributes.externalSource.chipRemoveButton('ldap').click();
                await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveCount(0);
                await systemConsolePage.globalAttributes.saveButton.click();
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
            await systemConsolePage.globalAttributes.openNewAttributeForm();

            // # Link AD/LDAP
            await systemConsolePage.globalAttributes.externalSource.trigger.click();
            await systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP').click();
            await systemConsolePage.globalAttributes.externalSource.valueInput.fill('employeeID');
            await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();
            await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveText(
                'AD/LDAP: employeeID',
            );

            // # Click the chip's edit action -- the modal reopens pre-filled with the current value
            await systemConsolePage.globalAttributes.externalSource.chipEditButton('ldap').click();
            await expect(systemConsolePage.globalAttributes.externalSource.valueInput).toHaveValue('employeeID');

            // # Change the value and save
            await systemConsolePage.globalAttributes.externalSource.valueInput.fill('newEmployeeID');
            await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();
            await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toHaveText(
                'AD/LDAP: newEmployeeID',
            );

            // # Click the chip's remove action -- the link clears immediately, no modal opens
            await systemConsolePage.globalAttributes.externalSource.chipRemoveButton('ldap').click();
            await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).not.toBeVisible();
            await expect(systemConsolePage.globalAttributes.externalSource.valueInput).not.toBeVisible();

            // * The trigger is back, offering AD/LDAP again since nothing is linked anymore
            await expect(systemConsolePage.globalAttributes.externalSource.trigger).toBeVisible();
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
            await systemConsolePage.globalAttributes.openNewAttributeForm();
            await systemConsolePage.globalAttributes.displayNameInput.fill(`Playwright Synced Select ${Date.now()}`);

            // # Switch to Select, then link AD/LDAP
            const typeButton = systemConsolePage.globalAttributes.typeMenuButton;
            await typeButton.click();
            await systemConsolePage.globalAttributes.typeOption('Select').click();
            await systemConsolePage.globalAttributes.externalSource.trigger.click();
            await systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP').click();

            // * The source can populate a Select, so the modal warns of no conversion
            await expect(systemConsolePage.globalAttributes.externalSource.valueInput).toBeVisible();
            await expect(systemConsolePage.globalAttributes.externalSource.convertedToTextNotice).not.toBeVisible();

            await systemConsolePage.globalAttributes.externalSource.valueInput.fill('departmentNumber');
            await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();

            // * Type stays Select and is locked, and the sync owns the options
            await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toBeVisible();
            await expect(typeButton).toContainText('Select');
            await expect(typeButton).toBeDisabled();
            await expect(systemConsolePage.globalAttributes.optionsSyncedHelp).toContainText(
                'Options are managed by the AD/LDAP sync.',
            );

            // * Save waits for Users, whose sync provides the options
            await expect(systemConsolePage.globalAttributes.optionsNeedUsersError).toBeVisible();
            await expect(systemConsolePage.globalAttributes.saveButton).toBeDisabled();

            // # Apply it to Users
            await systemConsolePage.globalAttributes.addResource('Users');

            // * Save is available
            await expect(systemConsolePage.globalAttributes.optionsNeedUsersError).not.toBeVisible();
            await expect(systemConsolePage.globalAttributes.saveButton).toBeEnabled();

            // # Remove the chip and switch to Ranked, a type the source cannot populate
            await systemConsolePage.globalAttributes.externalSource.chipRemoveButton('ldap').click();
            await expect(typeButton).toBeEnabled();
            await typeButton.click();
            await systemConsolePage.globalAttributes.typeOption('Ranked').click();
            await systemConsolePage.globalAttributes.externalSource.trigger.click();
            await systemConsolePage.globalAttributes.externalSource.menuItem('AD/LDAP').click();

            // * The modal warns the field will convert to Text
            await expect(systemConsolePage.globalAttributes.externalSource.convertedToTextNotice).toBeVisible();

            // # Save the link anyway
            await systemConsolePage.globalAttributes.externalSource.valueInput.fill('employeeID');
            await systemConsolePage.globalAttributes.externalSource.valueSaveButton.click();

            // * Type switched to Text and is locked
            await expect(systemConsolePage.globalAttributes.externalSource.chip('ldap')).toBeVisible();
            await expect(typeButton).toContainText('Text');
            await expect(typeButton).toBeDisabled();

            // # Remove the chip
            await systemConsolePage.globalAttributes.externalSource.chipRemoveButton('ldap').click();

            // * Type is editable again
            await expect(typeButton).toBeEnabled();
        });
    });
});
