// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Edit form.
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
    getGlobalAttributeFieldByName,
    requireGlobalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('edit attribute', () => {
        /**
         * @objective Opening Edit on a managed attribute prefills the Definition form and Save
         * PATCHes the existing template rather than creating a second one.
         */
        test('opens an existing attribute, PATCHes a display-name change, and shows it in the list', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_${timestamp}`;
            const displayName = `Playwright Edit ${timestamp}`;
            const updatedDisplayName = `${displayName} Updated`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));
                // Heading is "Edit {name} Attribute" (attribute_details.tsx's editTitle), not
                // a static "Edit attribute" -- it includes the attribute's own display name.
                await expect(page.getByRole('heading', {name: `Edit ${displayName} Attribute`})).toBeVisible();
                await expect(page.getByTestId('attributeDisplayNameInput')).toHaveValue(displayName);
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);

                await page.getByTestId('attributeDisplayNameInput').fill(updatedDisplayName);
                await page.getByTestId('saveSetting').click();

                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));
                await expect(
                    page.getByTestId('global-attribute-name').filter({hasText: updatedDisplayName}),
                ).toBeVisible();
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, name);
            }
        });

        /**
         * @objective Renaming a template's display_name also renames a linked channel
         * field that still shares that label -- Channel Info reads the linked field's
         * display_name, and the Save path cascades only when it still matches.
         */
        test('renames a matching linked channel display_name when the template display name changes', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `business_unit_${timestamp}`;
            const displayName = `Business Unit ${timestamp}`;
            const updatedDisplayName = `Cost Center ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                await createLinkedDependentField(adminClient, name, field.id, 'text', 'channel', {
                    display_name: displayName,
                    actions: ['display_label_info'],
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));
                await expect(page.getByTestId('attributeAppliesToRow-channel')).toBeVisible();

                await page.getByTestId('attributeDisplayNameInput').fill(updatedDisplayName);
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const linkedFields = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                const channelField = linkedFields.find((f) => f.object_type === 'channel');
                expect(channelField?.attrs?.display_name).toBe(updatedDisplayName);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective A linked field whose display_name already diverged from the template
         * must keep that custom label when the template is renamed.
         */
        test('does not overwrite a diverged linked channel display_name when renaming the template', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `department_${timestamp}`;
            const displayName = `Department ${timestamp}`;
            const customLinkedDisplayName = `Org Unit ${timestamp}`;
            const updatedDisplayName = `Division ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                await createLinkedDependentField(adminClient, name, field.id, 'text', 'channel', {
                    display_name: customLinkedDisplayName,
                    actions: ['display_label_info'],
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));

                await page.getByTestId('attributeDisplayNameInput').fill(updatedDisplayName);
                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const linkedFields = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                const channelField = linkedFields.find((f) => f.object_type === 'channel');
                expect(channelField?.attrs?.display_name).toBe(customLinkedDisplayName);

                const template = await getGlobalAttributeFieldByName(adminClient, name);
                expect(template?.attrs?.display_name).toBe(updatedDisplayName);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Regression test: a no-op Edit/Done round-trip on the Unique name must not
         * unpin it, even when the loaded name happens to equal the current auto-slug of the
         * Display name -- Done's "did the committed value change from the auto-slug" check
         * previously mistook that coincidence for "not manually set" and re-enabled live
         * derivation, so a later Display name edit silently changed the persisted Unique name.
         */
        test('does not unpin Unique name after a no-op Edit/Done round-trip, even when the loaded name matches the current auto-slug', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Pin ${timestamp}`;

            // Matches the auto-slug of displayName exactly -- the coincidence that triggered
            // the regression (see slugifyForCEL: lowercase, spaces to underscores).
            const name = `playwright_pin_${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);

                // # No-op Edit/Done round-trip -- open Edit, change nothing, click Done
                await page.getByTestId('attributeNameEditLink').click();
                await page.getByTestId('attributeNameEditLink').click();
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);

                // * Changing Display name afterward must not re-slug the pinned Unique name
                await page.getByTestId('attributeDisplayNameInput').fill(`${displayName} Updated`);
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, name);
            }
        });

        /**
         * @objective Same regression, via the Escape-only variant of a no-op edit session --
         * confirms Escape (which never touches the pin) was never the problem, only Done was.
         */
        test('does not unpin Unique name after a no-op Edit/Escape round-trip', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const displayName = `Playwright Pin Escape ${timestamp}`;
            const name = `playwright_pin_escape_${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);

                await page.getByTestId('attributeNameEditLink').click();
                await page.getByTestId('attributeNameInput').press('Escape');
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);

                await page.getByTestId('attributeDisplayNameInput').fill(`${displayName} Updated`);
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(name);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, name);
            }
        });

        /**
         * @objective Type is locked while a persisted Applies-to resource is on the form.
         * Remove is local until Save, which DELETEs the linked field and leaves the template.
         */
        test('locks Type while a resource is applied, and Save deletes a removed linked field', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_remove_${timestamp}`;
            const displayName = `Playwright Remove ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                await createLinkedDependentField(adminClient, name, field.id, 'text', 'user');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await expect(page.getByTestId('attributeAppliesToRow-user')).toBeVisible();
                await expect(page.getByTestId('attributeTypeMenuButton')).toBeDisabled();

                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToRow-user-remove').click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);
                await expect(page.getByTestId('attributeTypeMenuButton')).toBeEnabled();

                await page.getByTestId('saveSetting').click();

                // # Removing a resource with stored values warns before deleting it
                await expect(page.getByRole('dialog')).toBeVisible();
                await page.getByRole('button', {name: 'Remove and save', exact: true}).click();

                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const remaining = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                expect(remaining).toHaveLength(0);
                const templates = await adminClient.getPropertyFields('access_control', 'template', {
                    targetType: 'system',
                    perPage: 200,
                });
                expect(templates.some((template) => template.id === field.id && template.delete_at === 0)).toBe(true);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Removing then re-adding the same resource before Save must not delete the
         * persisted linked field (and therefore must not wipe stored values).
         */
        test('does not delete a linked field that is removed then re-added before Save', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_readd_${timestamp}`;
            const displayName = `Playwright Readd ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                const linked = await createLinkedDependentField(adminClient, name, field.id, 'text', 'user');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToRow-user-remove').click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);

                await page.getByTestId('attributeAppliesToAddResourceButtonHeader').click();
                await page.getByRole('menuitem', {name: 'Users'}).click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toBeVisible();

                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                const remaining = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                expect(remaining).toHaveLength(1);
                expect(remaining[0].id).toBe(linked.id);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Locks the Unique name while any Applies-to resource is persisted -- renaming
         * would leave those linked fields on the old identifier, since the server does not
         * propagate a template rename onto them.
         */
        test('locks Unique name editing while a resource is applied, and unlocks only once Save persists its removal', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_name_lock_${timestamp}`;
            const displayName = `Playwright Name Lock ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                await createLinkedDependentField(adminClient, name, field.id, 'text', 'user');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await expect(page.getByTestId('attributeAppliesToRow-user')).toBeVisible();
                await expect(page.getByTestId('attributeNameEditLink')).toBeDisabled();

                // # A pending local removal does not unlock the Name -- the dependent field is
                // still live on the server until Save actually removes it
                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToRow-user-remove').click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);
                await expect(page.getByTestId('attributeNameEditLink')).toBeDisabled();

                await page.getByTestId('saveSetting').click();
                await expect(page.getByRole('dialog')).toBeVisible();
                await page.getByRole('button', {name: 'Remove and save', exact: true}).click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                // * Only once the removal is actually persisted does re-opening the attribute
                // show the Name as editable
                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);
                await expect(page.getByTestId('attributeNameEditLink')).toBeEnabled();
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Declining the remove-applies-to warning aborts the save entirely -- no PATCH,
         * no DELETE, and the admin stays on the form with the persisted linked field untouched.
         */
        test('cancelling the remove-applies-to warning leaves the linked field untouched', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_cancel_remove_${timestamp}`;
            const displayName = `Playwright Cancel Remove ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                const linked = await createLinkedDependentField(adminClient, name, field.id, 'text', 'user');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToRow-user-remove').click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);

                await page.getByTestId('saveSetting').click();
                await expect(page.getByRole('dialog')).toBeVisible();
                await page.getByRole('button', {name: 'Cancel', exact: true}).click();

                // * Still on the form, Save re-clickable, nothing sent to the server
                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));
                await expect(page.getByTestId('saveSetting')).toBeEnabled();

                const remaining = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                expect(remaining).toHaveLength(1);
                expect(remaining[0].id).toBe(linked.id);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Regression guard for the ordering bug: when the type is not changing, a
         * failed PATCH (e.g. a name conflict) must abort the save before the confirmed removal's
         * DELETE ever runs -- otherwise the linked field's stored values are lost even though
         * Save reported failure.
         */
        test('does not delete a confirmed-removed linked field when the PATCH fails and type is unchanged', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_patch_fail_${timestamp}`;
            const displayName = `Playwright Patch Fail ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                const linked = await createLinkedDependentField(adminClient, name, field.id, 'text', 'user');

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();

                await page.getByTestId('attributeAppliesToRow-user-toggle').click();
                await page.getByTestId('attributeAppliesToRow-user-remove').click();
                await expect(page.getByTestId('attributeAppliesToRow-user')).toHaveCount(0);

                // # Force the template PATCH to fail for a reason unrelated to type (e.g. a
                // name conflict), without touching the DELETE/POST linked-field requests
                await page.route(
                    `**/api/v4/properties/groups/access_control/template/fields/${field.id}`,
                    async (route) => {
                        if (route.request().method() === 'PATCH') {
                            await route.fulfill({
                                status: 400,
                                contentType: 'application/json',
                                body: JSON.stringify({
                                    id: 'app.property_field.update.name_conflict.app_error',
                                    message: 'forced name conflict',
                                }),
                            });
                        } else {
                            await route.continue();
                        }
                    },
                );

                await page.getByTestId('saveSetting').click();
                await expect(page.getByRole('dialog')).toBeVisible();
                await page.getByRole('button', {name: 'Remove and save', exact: true}).click();

                // * Save reports failure and stays on the form
                await expect(page.getByTestId('attributeSaveError')).toBeVisible();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));

                // * The linked field survives -- PATCH ran (and failed) before any DELETE could
                const remaining = await fetchLinkedFieldsForTemplate(adminClient, field.id);
                expect(remaining).toHaveLength(1);
                expect(remaining[0].id).toBe(linked.id);
            } finally {
                await deleteAppliesToAttributeAndLinkedFieldsIfExists(adminClient, name);
            }
        });

        /**
         * @objective Ensure renaming an attribute to a name already taken by another surfaces the
         * real server name_conflict error (not stubbed) and leaves the rename uncommitted.
         */
        test('shows the real server name_conflict error when renaming to a name already taken by another attribute', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const takenName = `e2e_global_attribute_name_taken_${timestamp}`;
            const takenDisplayName = `Playwright Name Taken ${timestamp}`;
            const renamingName = `e2e_global_attribute_renaming_${timestamp}`;
            const renamingDisplayName = `Playwright Renaming ${timestamp}`;

            try {
                await createGlobalAttributeField(adminClient, takenName, {
                    type: 'text',
                    attrs: {display_name: takenDisplayName},
                });
                const renamingField = await createGlobalAttributeField(adminClient, renamingName, {
                    type: 'text',
                    attrs: {display_name: renamingDisplayName},
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${renamingField.id}`).click();
                await page.locator(`#global-attribute-actions-${renamingField.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${renamingField.id}$`));

                // # Rename the second attribute's Unique Name to the first attribute's Unique Name
                await page.getByTestId('attributeNameEditLink').click();
                const nameInput = page.getByTestId('attributeNameInput');
                await nameInput.fill(takenName);
                await nameInput.press('Enter');
                await expect(page.getByTestId('attributeUniqueNameValue')).toHaveText(takenName);

                await page.getByTestId('saveSetting').click();

                // * The real server 409 surfaces via the Save error banner, naming the conflicting
                // attribute, and the admin stays on the form with Save re-clickable
                const banner = page.getByTestId('attributeSaveError');
                await expect(banner).toBeVisible();
                await expect(banner).toContainText(takenName);
                await expect(banner).toContainText('already exists');
                await expect(page).toHaveURL(new RegExp(`attribute_details/${renamingField.id}$`));
                await expect(page.getByTestId('saveSetting')).toBeEnabled();

                // * The rename was never persisted
                const templates = await adminClient.getPropertyFields('access_control', 'template', {
                    targetType: 'system',
                    perPage: 200,
                });
                const stillRenaming = templates.find((f) => f.id === renamingField.id);
                expect(stillRenaming?.name).toBe(renamingName);
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, takenName);
                await deleteGlobalAttributeFieldIfExists(adminClient, renamingName);
            }
        });

        /**
         * @objective Ensure the options editor on an already-persisted Select attribute supports
         * adding an option, renaming one via its chip popover, and rejects a duplicate label.
         */
        test('adds, renames, and rejects a duplicate option on an already-persisted Select attribute', async ({pw}) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);

            const timestamp = Date.now();
            const name = `e2e_global_attribute_edit_options_${timestamp}`;
            const displayName = `Playwright Edit Options ${timestamp}`;

            try {
                const field = await createGlobalAttributeField(adminClient, name, {
                    type: 'select',
                    attrs: {
                        display_name: displayName,
                        options: [
                            {id: '', name: 'Engineering'},
                            {id: '', name: 'Sales'},
                        ],
                    },
                });

                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                const {page} = systemConsolePage;
                await page.goto(GLOBAL_ATTRIBUTES_ADMIN_PATH);

                await page.getByTestId(`global-attribute-actions-${field.id}`).click();
                await page.locator(`#global-attribute-actions-${field.id}-edit`).click();
                await expect(page).toHaveURL(new RegExp(`attribute_details/${field.id}$`));

                const chipLabels = page.getByTestId('attributeOptionsValues__chipLabel');
                await expect(chipLabels).toHaveText(['Engineering', 'Sales']);

                // # Add a new option to the already-persisted field
                const optionsInput = page.getByTestId('attributeOptionsValues__addInput');
                await optionsInput.fill('Marketing');
                await optionsInput.press('Enter');
                await expect(chipLabels).toHaveText(['Engineering', 'Sales', 'Marketing']);

                // # Rename the existing "Sales" option (index 1) via its chip's popover
                await page.getByTestId('attribute-option-chip-1').click();
                const labelInput = page.getByRole('textbox', {name: 'Option label'});
                await expect(labelInput).toHaveValue('Sales');
                await labelInput.fill('Retail');
                await labelInput.press('Enter');
                await expect(chipLabels).toHaveText(['Engineering', 'Retail', 'Marketing']);

                // # Close the chip's popover (the rename already committed above)
                await labelInput.press('Escape');

                // # Attempt to add a value that duplicates an existing option's label
                await optionsInput.fill('Retail');
                await optionsInput.press('Enter');

                // * Rejected -- a "Values must be unique." error appears and no fourth chip commits
                await expect(page.getByRole('alert').filter({hasText: 'Values must be unique.'})).toBeVisible();
                await expect(chipLabels).toHaveText(['Engineering', 'Retail', 'Marketing']);
                await optionsInput.fill('');

                await page.getByTestId('saveSetting').click();
                await expect(page).toHaveURL(new RegExp(`${GLOBAL_ATTRIBUTES_ADMIN_PATH}$`));

                // * The saved attribute reflects the edited options, both in the list and via the API
                const row = page.locator('tr', {
                    has: page.getByTestId('global-attribute-name').filter({hasText: displayName}),
                });
                await expect(row.getByTestId('global-attribute-options')).toContainText('3 options');

                const templates = await adminClient.getPropertyFields('access_control', 'template', {
                    targetType: 'system',
                    perPage: 200,
                });
                const updated = templates.find((f) => f.id === field.id);
                const optionNames = (updated?.attrs?.options as Array<{name: string}> | undefined)
                    ?.map((option) => option.name)
                    .sort();
                expect(optionNames).toEqual(['Engineering', 'Marketing', 'Retail'].sort());
            } finally {
                await deleteGlobalAttributeFieldIfExists(adminClient, name);
            }
        });
    });
});
