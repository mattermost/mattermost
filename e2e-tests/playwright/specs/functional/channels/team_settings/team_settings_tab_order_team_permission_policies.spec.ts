// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for the five-tab Team Settings layout when team permission policies are on.
 * team_settings_tab_order.spec.ts covers the four-tab layout with the flag off.
 * @reference MM-73158
 */

import {expect, test} from '@mattermost/playwright-lib';

import {TEAM_PERMISSION_POLICY_FLAGS} from './team_permission_policies_helpers';

/**
 * @objective Verify Team Settings shows five tabs in order, ending with Permission Policies, when team permission policies are on.
 */
test(
    'MM-73158_50 five tabs in order: Info, Access, Team Membership, Channel Membership, Permission Policies',
    {tag: '@team_settings'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);
        const {adminUser, team} = await pw.initSetup();

        // # Open Team Settings as a system admin
        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const teamSettings = await channelsPage.openTeamSettings();

        // * Verify five tabs in the expected order
        const tabButtons = teamSettings.container.locator('[data-testid$="-tab-button"]');
        await expect(tabButtons).toHaveCount(5);
        await expect(tabButtons.nth(0)).toContainText('Info');
        await expect(tabButtons.nth(1)).toContainText('Access');
        await expect(tabButtons.nth(2)).toContainText('Team Membership');
        await expect(tabButtons.nth(3)).toContainText('Channel Membership');
        await expect(tabButtons.nth(4)).toContainText('Permission Policies');
        await expect(tabButtons.nth(4)).toHaveAttribute('data-testid', 'permission_policies-tab-button');

        await teamSettings.close();
    },
);
