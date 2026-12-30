// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for live updates of team permission rules: a member's open composer
 * follows rule saves and deletes, attribute changes and team role changes without a reload.
 * @reference MM-73158
 */

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {createTeamAdmin} from './helpers';
import {
    TEAM_PERMISSION_POLICY_FLAGS,
    createClearanceUser,
    ensureClearanceField,
    expectComposerAllowed,
    expectComposerDenied,
    fillPermissionRule,
    makeTeamAdmin,
    openPermissionPoliciesTab,
    ruleRow,
    saveTeamPermissionRules,
    secretOnly,
    setClearance,
} from './team_permission_policies_helpers';

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

    const {adminClient, team} = await pw.initSetup();
    const field = await ensureClearanceField(adminClient);
    const member = await createClearanceUser(adminClient, field, 'Public', team.id);
    return {adminClient, team, field, member};
}

/** Opens Town Square as `user` in its own browser context. */
async function openTownSquare(pw: PlaywrightExtended, user: any, teamName: string) {
    const {page, channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, 'town-square');
    await channelsPage.toBeVisible();
    return {page, channelsPage};
}

/**
 * @objective Verify a member's open composer disables when the team admin saves a write rule they fail, and re-enables when the rule is deleted, without a reload.
 */
test(
    'MM-73158_30 saving and deleting a write rule flips the member composer live',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminClient, team, member} = await setup(pw);
        const teamAdmin = await createTeamAdmin(adminClient, team.id);

        // # Open Town Square as the member
        const {channelsPage: memberView} = await openTownSquare(pw, member, team.name);
        await expectComposerAllowed(memberView);

        // # Save a Members write rule requiring Secret as the team admin
        const {page: adminPage, channelsPage: adminView} = await openTownSquare(pw, teamAdmin, team.name);
        const {tab} = await openPermissionPoliciesTab(adminView);
        await tab.getByRole('button', {name: 'Add policy'}).click();
        await fillPermissionRule(tab, adminPage, {
            name: 'Channel posting',
            value: 'Secret',
            permissions: ['channel_write_access'],
        });
        await tab.getByTestId('saveSetting').click();
        await expect(ruleRow(tab, 'Channel posting')).toBeVisible({timeout: 15_000});

        // * Verify the member's composer disables without a reload
        await expectComposerDenied(memberView);

        // # Delete the rule as the team admin
        await ruleRow(tab, 'Channel posting').getByRole('button', {name: 'Policy actions menu'}).click();
        await adminPage.getByRole('menuitem', {name: 'Delete'}).click();
        await adminPage
            .locator('.modal-content')
            .filter({hasText: 'Confirm Policy Deletion'})
            .getByRole('button', {name: 'Delete Policy'})
            .click();
        await expect(tab.getByText('No permission policies found')).toBeVisible({timeout: 15_000});

        // * Verify the member's composer re-enables without a reload
        await expectComposerAllowed(memberView);
    },
);

/**
 * @objective Verify changing the member's attribute value flips the team write rule result on their open composer without a reload.
 */
test('MM-73158_31 attribute change flips the member composer live', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team, field, member} = await setup(pw);
    await saveTeamPermissionRules(adminClient, team, [
        {name: 'Channel posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
    ]);

    // # Open Town Square as the member without Secret
    const {channelsPage} = await openTownSquare(pw, member, team.name);

    // * Verify the composer is disabled
    await expectComposerDenied(channelsPage);

    // # Give the member Secret
    await setClearance(adminClient, field, member.id, 'Secret');

    // * Verify the composer enables without a reload
    await expectComposerAllowed(channelsPage);

    // # Take Secret away again
    await setClearance(adminClient, field, member.id, 'Public');

    // * Verify the composer disables without a reload
    await expectComposerDenied(channelsPage);
});

/**
 * @objective Verify promoting a member to team admin, with a Team administrators `true` write rule in place, re-enables their composer without a reload.
 */
test('MM-73158_32 promotion to team admin re-enables the composer live', {tag: '@team_settings'}, async ({pw}) => {
    const {adminClient, team, member} = await setup(pw);
    await saveTeamPermissionRules(adminClient, team, [
        {name: 'Admin posting', role: 'team_admin', expression: 'true', actions: ['channel_write_access']},
        {name: 'Channel posting', role: 'team_user', expression: secretOnly, actions: ['channel_write_access']},
    ]);

    // # Open Town Square as the member without Secret
    const {channelsPage} = await openTownSquare(pw, member, team.name);

    // * Verify the composer is disabled
    await expectComposerDenied(channelsPage);

    // # Promote the member to team admin
    await makeTeamAdmin(adminClient, team.id, member.id);

    // * Verify the composer enables without a reload
    await expectComposerAllowed(channelsPage);
});
