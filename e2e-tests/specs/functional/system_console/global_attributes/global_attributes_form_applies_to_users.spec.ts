// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Applies-to card (Users row).
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

import {expect, test} from '@mattermost/playwright-lib';

import {
    GLOBAL_ATTRIBUTES_ADMIN_PATH,
    createGlobalAttributeField,
    createLinkedDependentField,
    deleteAppliesToAttributeAndLinkedFieldsIfExists,
    fetchLinkedFieldsForTemplate,
    requireGlobalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('applies to', () => {
        /**
         * @objective Ensure a Users row added and configured in the same session bundles its
         * Profile display / Who can set the value config directly into the create request --
         * rather than creating bare and immediately patching -- and that every option of both
         * controls (all 3 Profile display values, both Who can set the value options) is
         * individually selectable and persists correctly, not just the one combination picked at
         * creation.
         */
        test('saves Profile display and Who can set the value directly on a new Users row, for every option', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            // Kept short (well under Constants.MAX_CUSTOM_ATTRIBUTE_NAME_LENGTH = 40, the
            // Display name input's maxLength) so the auto-derived unique name below isn't
            // silently truncated -- unlike sibling Applies-to tests, this one's assertions
            // depend on the exact expected name matching what's actually persisted.
            const displayName = `PW Cfg ${timestamp}`;
            const expectedName = `pw_cfg_${timestamp}`;

            try {
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await page.getByTestId('newAttributeButton').click();

                // # Fill Display name, add Users, expand the row, and set both controls to their
                // first values (Always / Member -- the picker's default and Member need an
                // explicit pick here too, not just an assumed default)
                await page.getByTestId('attributeDisplayNameInput').fill(displayName);
                await page.getByTestId('attributeAppliesToAddResourceButtonHeader').click();
                await page.getByRole('menuitem', {name: 'Users'}).click();
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToUserProfileDisplay-always').click();
                await page.getByTestId('attributeAppliesToUserWhoCanSet-member').click();

                // # Save
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const templateFields = await adminClient.getPropertyFields('access_control', 'template', {
                    targetType: 'system',
                    perPage: 200,
                });
                const templateField = templateFields.find((f) => f.name === expectedName && f.delete_at === 0);
                expect(templateField).toBeDefined();

                let linkedFields = await fetchLinkedFieldsForTemplate(adminClient, templateField!.id);
                let userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.visibility).toBe('always');
                expect(userField?.attrs?.managed).toBe('');

                // # Reopen Edit and switch Who can set the value to System Administrator -- the
                // other option not covered by the create above
                await page.getByTestId(`global-attribute-actions-${templateField!.id}`).click();
                await page.locator(`#global-attribute-actions-${templateField!.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${templateField!.id}$`));
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToUserWhoCanSet-admin').click();
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                linkedFields = await fetchLinkedFieldsForTemplate(adminClient, templateField!.id);
                userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.managed).toBe('admin');

                // * Every remaining Profile display option (When set, Hidden) is individually
                // selectable and persists correctly, one save per value
                for (const value of ['when_set', 'hidden'] as const) {
                    await page.getByTestId(`global-attribute-actions-${templateField!.id}`).click();
                    await page.locator(`#global-attribute-actions-${templateField!.id}-edit`).click();
                    await expect(page).toHaveURL(new RegExp(`attribute_details/${templateField!.id}$`));
                    await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                    await page.getByTestId(`attributeAppliesToUserProfileDisplay-${value}`).click();
                    await page.getByTestId('saveSetting').click();
                    await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                    linkedFields = await fetchLinkedFieldsForTemplate(adminClient, templateField!.id);
                    userField = linkedFields.find((f) => f.object_type === 'user');
                    expect(userField?.attrs?.visibility).toBe(value);
                    // Who can set the value is untouched by this loop -- confirms one control's
                    // save doesn't clobber the other's already-persisted value.
                    expect(userField?.attrs?.managed).toBe('admin');
                }
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, expectedName);
            }
        });

        /**
         * @objective Ensure changing config on an already-saved Users row issues its own patch
         * (rather than needing a delete-and-recreate), and that toggling Who can set the value
         * updates both attrs.managed and the field's actual permission_values in both
         * directions.
         */
        test('updates config on an already-saved Users row via patch, in both directions', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_applies_to_config_update_${timestamp}`;
            const displayName = `Playwright Applies To Config Update ${timestamp}`;

            try {
                const template = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                await createLinkedDependentField(adminClient, name, template.id, 'text', 'user', {
                    display_name: displayName,
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
                await page.getByTestId(`global-attribute-actions-${template.id}`).click();
                await page.locator(`#global-attribute-actions-${template.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${template.id}$`));

                // # Set Who can set the value to System Administrator, save
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToUserWhoCanSet-admin').click();
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                let linkedFields = await fetchLinkedFieldsForTemplate(adminClient, template.id);
                let userField = linkedFields.find((f) => f.object_type === 'user');
                expect(userField?.attrs?.managed).toBe('admin');
                expect(userField?.permission_values).toBe('sysadmin');

                // # Switch it back to Member, save again
                await page.getByTestId(`global-attribute-actions-${template.id}`).click();
                await page.locator(`#global-attribute-actions-${template.id}-edit`).click();
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToUserWhoCanSet-member').click();
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                linkedFields = await fetchLinkedFieldsForTemplate(adminClient, template.id);
                userField = linkedFields.find((f) => f.object_type === 'user');

                // * The UI-visible attrs.managed correctly round-trips to Member
                expect(userField?.attrs?.managed).toBe('');

                // * The field's actual write permission is unlocked back to member too -- not
                // just the UI-visible attrs.managed.
                expect(userField?.permission_values).toBe('member');
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Ensure a Users row on an AD/LDAP-synced attribute surfaces a Managed by
         * indicator naming that source, greyed out and impossible to interact with, carrying the
         * same sync icon the Definition block's synced chip uses, alongside helper text saying
         * the values are not editable in Mattermost.
         */
        test('shows a disabled AD/LDAP Managed by indicator on the Users row of a synced attribute', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_managed_by_ldap_${timestamp}`;
            const displayName = `Playwright Managed By Ldap ${timestamp}`;

            try {
                const template = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName, ldap: 'employeeID'},
                });
                await createLinkedDependentField(adminClient, name, template.id, 'text', 'user', {
                    display_name: displayName,
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}/attribute_details/${template.id}`);
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();

                // * The Managed by indicator names AD/LDAP, above the "not editable" helper text
                const managedBy = page.getByTestId('attributeAppliesToUserManagedBy');
                await expect(managedBy).toContainText('AD/LDAP');
                await expect(
                    page.getByTestId('attributeAppliesToRow-user-body').getByText('Not editable in Mattermost.'),
                ).toBeVisible();

                // * It carries the same glyph as the Definition block's synced chip, compared by
                // path data so the two cannot drift apart unnoticed
                const chipIcon = await page
                    .getByTestId('attributeExternalSourceChip-ldap')
                    .locator('svg path')
                    .first()
                    .getAttribute('d');
                expect(chipIcon).toBeTruthy();
                await expect(managedBy.locator('svg path').first()).toHaveAttribute('d', chipIcon!);

                // * It is greyed out and cannot be operated: it carries no chevron to suggest a
                // menu, and forcing a click past the disabled state still opens none
                await expect(managedBy).toBeDisabled();
                await expect(managedBy).toHaveAccessibleName(/^Managed by: AD\/LDAP\./);
                await expect(managedBy.locator('.AttributeSelect__value')).toHaveCSS('opacity', '0.6');
                await expect(managedBy.locator('.icon-chevron-down')).toHaveCount(0);
                await managedBy.click({force: true});
                await expect(page.getByRole('menuitemradio')).toHaveCount(0);

                // * The row's editable settings are still there -- the indicator reports the
                // source, it does not lock the rest of the card
                await expect(page.getByTestId('attributeAppliesToUserProfileDisplay-always')).toBeEnabled();
                await expect(page.getByTestId('attributeAppliesToUserWhoCanSet-admin')).toBeEnabled();
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Ensure the Managed by indicator tracks the linked source live: absent while
         * the attribute is managed in Mattermost, naming SAML once SAML is linked, and gone again
         * once the link is removed.
         */
        test('adds and removes the Managed by indicator as a source is linked and unlinked', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser} = await requireGlobalAttributesEnabled(pw);

            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;
            await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);
            await page.getByTestId('newAttributeButton').click();

            await page.getByTestId('attributeAppliesToAddResourceButtonHeader').click();
            await page.getByRole('menuitem', {name: 'Users'}).click();
            await page.getByTestId('attributeAppliesToRow-user-toggle').click();

            // * An attribute managed in Mattermost has no Managed by row at all
            await expect(page.getByTestId('attributeAppliesToRow-user-body')).toBeVisible();
            await expect(page.getByTestId('attributeAppliesToUserManagedBy')).toHaveCount(0);
            await expect(page.getByText('Not editable in Mattermost.')).toHaveCount(0);

            // # Link SAML
            await page.getByTestId('attributeExternalSourceTrigger').click();
            await page.getByRole('menuitem', {name: /^SAML/}).click();
            await page.getByPlaceholder('department').fill('position');
            await page.getByRole('button', {name: 'Save'}).click();

            // * The indicator appears naming SAML, not AD/LDAP
            const managedBy = page.getByTestId('attributeAppliesToUserManagedBy');
            await expect(managedBy).toContainText('SAML');
            await expect(managedBy).not.toContainText('AD/LDAP');

            // * ...with the same glyph the SAML chip in the Definition block carries
            const chipIcon = await page
                .getByTestId('attributeExternalSourceChip-saml')
                .locator('svg path')
                .first()
                .getAttribute('d');
            expect(chipIcon).toBeTruthy();
            await expect(managedBy.locator('svg path').first()).toHaveAttribute('d', chipIcon!);

            // # Unlink it again
            await page.getByTestId('attributeExternalSourceChip-saml-remove').click();

            // * The indicator and its helper text go away with the link
            await expect(page.getByTestId('attributeAppliesToUserManagedBy')).toHaveCount(0);
            await expect(page.getByText('Not editable in Mattermost.')).toHaveCount(0);
        });
    });
});
