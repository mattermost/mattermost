// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {addTeamToScheme, deleteExistingTeamSchemes} from './scheme_helpers';

const PERMISSIONS_URL = '/admin_console/user_management/permissions';

test.describe('Team Scheme', () => {
    test.beforeEach(async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensurePhase2MigrationCompleted();
    });

    /**
     * @objective Verify a team override scheme can be created with a name, description, team and modified permissions.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('MM-T2855 Create a Team Override Scheme', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        await deleteExistingTeamSchemes(adminClient);
        const schemeName = `Test Team Scheme ${pw.random.id()}`;
        const {page} = await pw.testBrowser.login(adminUser!);
        await page.goto(PERMISSIONS_URL);

        // # Click New Team Override Scheme and enter the name and description
        await page.getByTestId('team-override-schemes-link').click();
        await page.locator('#scheme-name').fill(schemeName);
        await page.locator('#scheme-description').fill('Description');

        // # Add the test team
        await addTeamToScheme(page, team.display_name);

        // # Modify the permissions scheme
        const checkbox = page.getByTestId('all_users-public_channel-create_public_channel-checkbox');
        await checkbox.click();

        // # Save the scheme
        await page.locator('#saveSetting').click();

        // * The user is returned to the permission schemes page
        await expect(page).toHaveURL(/\/admin_console\/user_management\/permissions$/);

        // * The newly created scheme is visible
        const summary = page.getByTestId('permissions-scheme-summary');
        await expect(summary.locator('.permissions-scheme-summary--header')).toContainText(schemeName);
        await expect(summary.locator('.permissions-scheme-summary--teams')).toContainText(team.display_name);

        // * The permission change was saved
        await page.getByTestId(`${schemeName}-edit`).click();
        await expect(checkbox).not.toHaveClass(/checked/);
    });

    /**
     * @objective Verify deleting a team override scheme can be cancelled and then confirmed.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('MM-T2857 Delete Scheme', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        await deleteExistingTeamSchemes(adminClient);
        const schemeName = `Test Team Scheme ${pw.random.id()}`;
        const scheme = await adminClient.createScheme({display_name: schemeName, scope: 'team'});
        await adminClient.updateTeamScheme(team.id, scheme.id);

        const {page} = await pw.testBrowser.login(adminUser!);
        await page.goto(PERMISSIONS_URL);

        // # Click Delete and cancel the confirmation dialog
        await page.getByTestId(`${schemeName}-delete`).click();
        await page.locator('#cancelModalButton').click();

        // * The scheme is still visible
        const summary = page.getByTestId('permissions-scheme-summary');
        await expect(summary.locator('.permissions-scheme-summary--header')).toContainText(schemeName);
        await expect(summary.locator('.permissions-scheme-summary--teams')).toContainText(team.display_name);

        // # Click Delete and confirm
        await page.getByTestId(`${schemeName}-delete`).click();
        await page.locator('#confirmModalButton').click();

        // * The scheme is no longer visible
        await expect(summary).toHaveCount(0);
    });
});
