// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Global Attributes create/edit form: Display name rendering.
 *
 * Local runs: upload or use a license with SkuShortName `enterprise`, `entry`, or `advanced`.
 */

import type {PropertyField} from '@mattermost/types/properties';

import {expect, test} from '@mattermost/playwright-lib';

import {
    createGlobalAttributeField,
    createLinkedDependentField,
    deleteGlobalAttributeFieldIfExists,
    deleteLinkedDependentField,
    requireGlobalAttributesEnabled,
} from './global_attributes_helpers';

test.describe('System Console - Global Attributes form', {tag: '@system_console'}, () => {
    // Serial so create/edit/applies-to tests on the shared server do not overlap mid-save.
    test.describe.configure({mode: 'serial'});

    test.describe('display name rendering', () => {
        /**
         * @objective Verify a Global Attributes user-linked field's display_name renders as the
         * user-facing label across the profile popover, account settings, and admin user detail.
         */
        test('renders display name across the profile popover, account settings, and admin user detail page', async ({
            pw,
        }) => {
            await pw.ensureFeatureFlag({ChannelAttributes: true, PostAttributes: true, PropertyFieldGraph: true});
            await requireGlobalAttributesEnabled(pw);
            const {adminClient, adminUser, team, user} = await pw.initSetup();

            const timestamp = Date.now();
            const name = `e2e_global_attribute_display_name_${timestamp}`;
            const displayName = `Playwright Display Name ${timestamp}`;
            const attributeValue = 'Engineering';

            let userField: PropertyField | undefined;

            try {
                const template = await createGlobalAttributeField(adminClient, name, {
                    type: 'text',
                    attrs: {display_name: displayName},
                });
                userField = await createLinkedDependentField(adminClient, name, template.id, 'text', 'user', {
                    display_name: displayName,
                    visibility: 'always',
                });

                // # Set a value for the target user directly through the CPA-compatible values route
                await adminClient.updateUserCustomProfileAttributesValues(user.id, {
                    [userField.id]: attributeValue,
                });

                // # Post a message as the user and open their own profile popover
                const {channelsPage} = await pw.testBrowser.login(user);
                await channelsPage.goto(team.name, 'town-square');
                await channelsPage.postMessage(`display-name-rendering-${timestamp}`);

                const lastPost = await channelsPage.getLastPost();
                await channelsPage.openProfilePopover(lastPost);

                // * The profile popover renders the display_name, not the internal name
                await expect(
                    channelsPage.page.locator(`#user-popover__custom_attributes-title-${userField.id}`),
                ).toHaveText(displayName);
                await channelsPage.userProfilePopover.close();

                // * Account settings (Settings > Profile) also renders the display_name, both as
                // the section heading and as the input's accessible name once in edit mode
                const profileModal = await channelsPage.openProfileModal();
                await expect(profileModal.getAttributeSection(displayName)).toBeVisible();
                await profileModal.editAttribute(displayName);
                await expect(profileModal.getAttributeInput(displayName)).toBeVisible();
                await profileModal.closeModal();

                // # Open the admin user detail page for the target user
                const {systemConsolePage} = await pw.testBrowser.login(adminUser);
                await systemConsolePage.page.goto(`/admin_console/user_management/user/${user.id}`);
                await systemConsolePage.users.userDetail.toBeVisible();

                // * The admin user detail label also uses display_name
                await expect(
                    systemConsolePage.page.getByTestId(`user-detail-custom-attribute-label-${userField.id}`),
                ).toContainText(displayName);
            } finally {
                if (userField) {
                    await deleteLinkedDependentField(adminClient, userField.id);
                }
                await deleteGlobalAttributeFieldIfExists(adminClient, name);
            }
        });
    });
});
