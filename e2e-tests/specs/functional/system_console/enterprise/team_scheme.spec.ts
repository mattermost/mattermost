// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {deleteExistingTeamSchemes} from './scheme_helpers';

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
        const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
        const {permissionsSchemes} = systemConsolePage;
        await permissionsSchemes.goto();

        // # Click New Team Override Scheme and enter the name and description
        await permissionsSchemes.startTeamOverrideScheme(schemeName, 'Description');

        // # Add the test team
        await permissionsSchemes.addTeam(team.display_name);

        // # Modify the permissions scheme
        const checkbox = permissionsSchemes.permission('all_users-public_channel-create_public_channel-checkbox');
        await checkbox.click();

        // # Save the scheme
        await permissionsSchemes.saveScheme();

        // * The user is returned to the permission schemes page
        await permissionsSchemes.toBeOnOverview();

        // * The newly created scheme is visible
        await expect(permissionsSchemes.schemeSummaryHeader()).toContainText(schemeName);
        await expect(permissionsSchemes.schemeSummaryTeams()).toContainText(team.display_name);

        // * The permission change was saved
        await permissionsSchemes.editSchemeLink(schemeName).click();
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

        const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
        const {permissionsSchemes} = systemConsolePage;
        await permissionsSchemes.goto();

        // # Click Delete and cancel the confirmation dialog
        await permissionsSchemes.deleteSchemeLink(schemeName).click();
        await permissionsSchemes.confirmModal.cancelButton.click();

        // * The scheme is still visible
        await expect(permissionsSchemes.schemeSummaryHeader()).toContainText(schemeName);
        await expect(permissionsSchemes.schemeSummaryTeams()).toContainText(team.display_name);

        // # Click Delete and confirm
        await permissionsSchemes.deleteSchemeLink(schemeName).click();
        await permissionsSchemes.confirmModal.confirmButton.click();

        // * The scheme is no longer visible
        await expect(permissionsSchemes.schemeSummary()).toHaveCount(0);
    });
});
