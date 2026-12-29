// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {ldapGroupTags, requireLdapGroups} from '../ldap_group_helpers';

/**
 * @objective Verify a system admin can change a channel's privacy with the toggle on the Channel Configuration page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T4003_1 Verify that System Admin can change channel privacy using toggle',
    {tag: ldapGroupTags},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
        );
        expect(channel.type).toBe('O');
        const {page} = await pw.testBrowser.login(adminUser);

        // # Make the channel private
        await page.goto(`/admin_console/user_management/channels/${channel.id}`);
        await expect(page.locator('#channel_profile')).toContainText(channel.display_name);
        await page.getByTestId('allow-all-toggle-private').click({force: true});
        await page.locator('#saveSetting').click();
        await page.locator('#confirmModalButton').click();

        // * Verify the channel is private
        await expect.poll(async () => (await adminClient.getChannel(channel.id)).type).toBe('P');

        // # Make the channel public again
        await page.goto(`/admin_console/user_management/channels/${channel.id}`);
        await expect(page.locator('#channel_profile')).toContainText(channel.display_name);
        await page.getByTestId('allow-all-toggle-public').click({force: true});
        await page.locator('#saveSetting').click();
        await page.locator('#confirmModalButton').click();

        // * Verify the channel is public
        await expect.poll(async () => (await adminClient.getChannel(channel.id)).type).toBe('O');
    },
);

/**
 * @objective Verify toggling group sync off and on does not change the channel privacy toggle.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    "MM-T4003_2 Verify that resetting sync toggle doesn't alter channel privacy toggle",
    {tag: ldapGroupTags},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
        );
        expect(channel.type).toBe('O');
        const {page} = await pw.testBrowser.login(adminUser);

        await page.goto(`/admin_console/user_management/channels/${channel.id}`);
        await expect(page.locator('#channel_profile')).toContainText(channel.display_name);
        const syncSwitch = page.getByTestId('syncGroupSwitch-button');
        const allowAll = page.getByTestId('allow-all-toggle');

        // # Turn group sync on and off
        await syncSwitch.click({force: true});
        await syncSwitch.click({force: true});

        // * Verify the channel is still public
        await expect(allowAll.getByText('Public channel or private channel')).toBeVisible();
        await expect(page.getByTestId('allow-all-toggle-public')).toHaveAttribute('aria-pressed', 'true');

        // # Make the channel private, then turn group sync on and off
        await page.getByTestId('allow-all-toggle-private').click({force: true});
        await syncSwitch.click({force: true});
        await syncSwitch.click({force: true});

        // * Verify the channel is still private
        await expect(allowAll.getByText('Public channel or private channel')).toBeVisible();
        await expect(page.getByTestId('allow-all-toggle-public')).toHaveAttribute('aria-pressed', 'false');
        await expect(page.getByTestId('allow-all-toggle-private')).toHaveAttribute('aria-pressed', 'true');
    },
);

/**
 * @objective Verify the group sync and privacy toggles are disabled for the default channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('MM-T4003_3 Verify that toggles are disabled for default channel', {tag: ldapGroupTags}, async ({pw}) => {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const {page} = await pw.testBrowser.login(adminUser);

    // # Open the channel configuration page of the default channel
    await page.goto(`/admin_console/user_management/channels/${townSquare.id}`);
    await expect(page.locator('#channel_profile')).toContainText('Town Square');

    // * Verify the toggles are disabled
    const manage = page.locator('#channel_manage');
    await manage.scrollIntoViewIfNeeded();
    await expect(manage).toBeVisible();
    await expect(manage.getByTestId('syncGroupSwitch').getByText('Sync Group Members')).toBeVisible();
    await expect(manage.getByTestId('syncGroupSwitch-button')).toBeDisabled();
    await expect(manage.getByTestId('allow-all-toggle').getByText('Public channel or private channel')).toBeVisible();
    await expect(manage.getByTestId('allow-all-toggle-public')).toBeDisabled();
    await expect(manage.getByTestId('allow-all-toggle-private')).toBeDisabled();
});
