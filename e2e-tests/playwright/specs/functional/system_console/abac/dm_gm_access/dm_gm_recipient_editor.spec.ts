// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * Recipient rules in the permission policy editor: a direct and group message policy can
 * compare the user with the other person in the conversation (context.other_user), built
 * in simple mode from the "Recipient" submenu, and the editor then rules out the channel
 * permissions.
 */

import {expect, getRandomId, test} from '@mattermost/playwright-lib';

import {
    ensureUserAttributes,
    getPolicyIdByName,
    getUserAttributeFieldByName,
    navigateToPermissionPoliciesPage,
} from '../support';

import {DM_GM_WRITE_ACCESS, deletePolicyById, ensureABACEnabled, prepareDmGmTest} from './helpers';

// The same flags as the other DM/GM editor specs, so consecutive files share a server.
const FLAGS = {PermissionPolicies: true, ChannelPermissionPolicies: true, ChannelPermissionActions: true};

let policyId: string | null = null;
let savedAdminClient: any;

test.afterEach(async () => {
    if (savedAdminClient && policyId) {
        await deletePolicyById(savedAdminClient, policyId);
    }
    policyId = null;
});

/**
 * @objective Verify a rule comparing the recipient's attribute with the user's can be built
 * in simple mode and saved with a direct and group message permission, and that the channel
 * permissions are then listed as not available.
 *
 * @precondition
 * PermissionPolicies, ChannelPermissionPolicies and ChannelPermissionActions feature flags on, an Enterprise Advanced
 * licence, and attribute-based access control enabled.
 */
test('builds and saves a recipient rule in simple mode', {tag: '@abac_dm_gm'}, async ({pw}) => {
    await prepareDmGmTest(pw, FLAGS);
    test.setTimeout(pw.duration.two_min);

    const {adminUser, adminClient} = await pw.initSetup();
    savedAdminClient = adminClient;
    await ensureABACEnabled(adminClient);
    await ensureUserAttributes(adminClient);
    const department = await getUserAttributeFieldByName(adminClient, 'Department');

    // # Open a new permission policy and name it
    const {page} = await pw.testBrowser.login(adminUser);
    await navigateToPermissionPoliciesPage(page);
    await page.getByRole('button', {name: 'Add policy'}).click();
    await page.waitForLoadState('networkidle');
    const name = `Recipient rule ${getRandomId()}`;
    await page.getByPlaceholder('Add a unique policy name').fill(name);

    // # Add Write Direct and Group Messages
    await page.getByRole('button', {name: 'Add permission'}).click();
    await page.locator(`#pp-add-permission-${DM_GM_WRITE_ACCESS}`).click();
    await expect(page.locator('.pp-permissions-table')).toContainText('Write Direct and Group Messages');

    // # Add a row and pick the recipient's Department from the Recipient submenu
    await page.getByRole('button', {name: 'Add attribute'}).click();
    const attributeMenu = page.locator('#attribute-selector-menu-0');
    await expect(attributeMenu).toBeVisible();
    await attributeMenu.locator('#attribute-recipient').hover();
    await page.locator(`#recipient-attribute-${department.id}`).click();

    // * Verify the row reads the recipient
    await expect(page.locator('#attribute-selector-button-0')).toContainText('Recipient: Department');

    // # Compare it with the user's Department
    await page.getByTestId('valueSelectorMenuButton').first().click();
    await page.locator(`#user-attr-${department.id}`).click();

    // * Verify the value is the user's attribute, the operator reads as a comparison, and the group message notice shows
    await expect(page.getByTestId('valueSelectorMenuButton').first()).toContainText('User: Department');
    await expect(page.getByTestId('operatorSelectorMenuButton').first()).toContainText('is same as');
    await expect(page.getByText('Recipient rules check everyone in the conversation')).toBeVisible();

    // # Open the add-permission menu
    await page.getByRole('button', {name: 'Add permission'}).click();
    const permissionMenu = page.locator('#pp-add-permission-menu');

    // * Verify the other direct and group message permissions are offered and the rest are not
    await expect(permissionMenu.locator('#pp-add-permission-dm_gm_start')).toBeVisible();
    await expect(permissionMenu.locator('#pp-add-permission-channel_read_access')).toHaveCount(0);
    await expect(permissionMenu.getByText(/^Not available \(\d+\)$/)).toBeVisible();
    await page.keyboard.press('Escape');

    // # Save
    await page.getByRole('button', {name: 'Save'}).last().click();
    await page.waitForLoadState('networkidle');

    // * Verify the saved rule compares the two people
    await expect
        .poll(
            async () => {
                policyId = await getPolicyIdByName(adminClient, name, 1);
                return policyId;
            },
            {timeout: 30000},
        )
        .toBeTruthy();
    const saved: any = await (adminClient as any).doFetch(
        `${adminClient.getBaseRoute()}/access_control_policies/${policyId}`,
        {method: 'GET'},
    );
    expect(saved.rules[0].actions).toEqual([DM_GM_WRITE_ACCESS]);
    expect(saved.rules[0].expression).toBe('context.other_user.attributes.Department == user.attributes.Department');
});
