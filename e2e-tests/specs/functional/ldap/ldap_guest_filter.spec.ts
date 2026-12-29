// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';
import type {LdapUser, PlaywrightExtended} from '@mattermost/playwright-lib';

import {runLdapSyncAndWait} from '../saml/ldap_sync_wait';

import {createLinkedLdapGroup, ldapGroupTags, provisionLdapUser, requireLdapGroups} from './ldap_group_helpers';

const tags = ['@enterprise', '@ldap', '@channels'];

restoreConfigSectionsAfterEach(['GuestAccountsSettings']);

async function openLdapFilters(page: Page) {
    await page.goto('/admin_console/authentication/ldap');
    await page.getByTestId('LdapSettings.AdditionalFiltersbutton').click();
    return page.getByTestId('LdapSettings.GuestFilterinput');
}

async function saveConsole(page: Page) {
    const saveButton = page.getByTestId('saveSetting');
    await saveButton.click();
    await expect(saveButton).toHaveText('Save');
}

async function setGuestAccess(page: Page, enable: boolean) {
    await page.goto('/admin_console/authentication/guest_access');
    await page.getByTestId(`GuestAccountsSettings.Enable${enable}`).check();
    await saveConsole(page);
    if (!enable) {
        await page.locator('#confirmModalButton').click();
        await expect(page.getByTestId('saveSetting')).toHaveText('Save');
    }
}

async function loginAsLdapUser(pw: PlaywrightExtended, user: LdapUser) {
    await pw.loginPage.page.context().clearCookies();
    await pw.hasSeenLandingPage();
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();
    await pw.loginPage.submitCredentials(user.username, user.password);
    await pw.loginPage.expectNotOnLoginPage();
}

/**
 * @objective Verify an LDAP guest filter turns matching users into guests on their next login, and that emptying the
 * filter does not turn an existing guest back into a member.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort.
 */
test('MM-T1422 LDAP Guest Filter', {tag: tags}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, adminUser} = await pw.initSetup();
    await pw.ensureOpenldap();
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    // # Create two LDAP users who are members and have no team
    const {ldapUser: user1} = await provisionLdapUser(pw, 'ldapguest');
    const {ldapUser: user2} = await provisionLdapUser(pw, 'ldapmember');

    // # As admin, go to the LDAP settings and make the first user a guest through the guest filter
    const {page: adminPage} = await pw.testBrowser.login(adminUser);
    const guestFilter = await openLdapFilters(adminPage);
    await guestFilter.fill(`(uid=${user1.username})`);
    await saveConsole(adminPage);

    // # Log in as the first LDAP user
    await loginAsLdapUser(pw, user1);

    // * Verify the user lands on the select team page without any team or channel to join
    await expect(
        pw.loginPage.page.getByText('Your guest account has no channels assigned. Please contact an administrator.'),
    ).toBeVisible();

    // # As admin, empty the guest filter
    await guestFilter.fill('');
    await saveConsole(adminPage);

    // # Log in again as the first LDAP user
    await loginAsLdapUser(pw, user1);

    // * Verify the user is still a guest and cannot create a team
    await expect(
        pw.loginPage.page.getByText('Your guest account has no channels assigned. Please contact an administrator.'),
    ).toBeVisible();
    await expect(pw.loginPage.page.locator('#createNewTeamLink')).toHaveCount(0);

    // # Log in as the second LDAP user
    await loginAsLdapUser(pw, user2);

    // * Verify the second user is not a guest and can create a team
    await expect(pw.loginPage.page.locator('#createNewTeamLink')).toBeVisible();
});

/**
 * @objective Verify the LDAP and SAML guest settings are disabled once Guest Access is turned off, and an LDAP user
 * matching the guest filter then logs in as a member.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort.
 */
test('MM-T1424 LDAP Guest Filter behavior when Guest Access is disabled', {tag: tags}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    const {adminClient, adminUser} = await pw.initSetup();
    await pw.ensureOpenldap();
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    const {ldapUser: user1} = await provisionLdapUser(pw, 'ldapguest');
    const {page: adminPage} = await pw.testBrowser.login(adminUser);

    // # Set the guest filter to the LDAP user while Guest Access is enabled
    const guestFilter = await openLdapFilters(adminPage);
    await guestFilter.fill(`(uid=${user1.username})`);
    await saveConsole(adminPage);

    // # Turn off Guest Access
    await setGuestAccess(adminPage, false);

    // # Go to the LDAP settings page
    const disabledGuestFilter = await openLdapFilters(adminPage);

    // * Verify the guest filter is disabled
    await expect(disabledGuestFilter).toBeDisabled();

    // # Go to the SAML settings page
    await adminPage.goto('/admin_console/authentication/saml');

    // * Verify the SAML guest attribute is disabled
    await expect(adminPage.getByTestId('admin-console-header')).toContainText('SAML 2.0');
    await expect(adminPage.getByTestId('SamlSettings.GuestAttributeinput')).toBeDisabled();

    // # Log in again as the LDAP user
    await loginAsLdapUser(pw, user1);

    // * Verify the user is not a guest
    await expect(pw.loginPage.page.locator('#createNewTeamLink')).toBeVisible();
});

/**
 * @objective Verify the Invite Guests option is not offered to members of a team synced with an LDAP group.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T1427 Prevent Invite Guest for LDAP Group Synced Teams', {tag: ldapGroupTags}, async ({pw}) => {
    await requireLdapGroups(pw);
    const {adminClient} = await pw.initSetup();
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    // # Create an LDAP user in an LDAP group, and link the group
    const {ldapUser, profile} = await provisionLdapUser(pw, 'ldapboard');
    const {group} = await createLinkedLdapGroup(pw, adminClient, [ldapUser.username], 'board');

    // # Create a team synced with the group and sync the directory so the user becomes a member
    const team = await pw.createNewTeam(adminClient);
    await adminClient.linkGroupSyncable(group.id, team.id, 'team', {auto_add: true});
    await adminClient.patchTeam({id: team.id, group_constrained: true});
    await runLdapSyncAndWait(adminClient);
    await expect(async () => {
        const member = await adminClient.getTeamMember(team.id, profile.id);
        expect(member.team_id).toBe(team.id);
    }).toPass();

    // # Log in as the group member and open the team's invite dialog
    const {channelsPage} = await pw.testBrowser.login(profile);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.clickInvitePeople();
    const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
    await inviteModal.toBeVisible();

    // * Verify the option to invite guests is not offered
    await expect(channelsPage.page.getByTestId('inviteGuestLink')).toHaveCount(0);
});
