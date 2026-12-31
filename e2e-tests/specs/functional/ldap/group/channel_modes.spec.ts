// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {requireLdapGroups} from '../ldap_group_helpers';

/**
 * @objective Verify a system admin can change a channel's privacy with the toggle on the Channel Configuration page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T4003_1 Verify that System Admin can change channel privacy using toggle',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
        );
        expect(channel.type).toBe('O');
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config} = systemConsolePage;

        // # Make the channel private
        await systemConsolePage.gotoChannelConfiguration(channel.id);
        await expect(config.channelProfile).toContainText(channel.display_name);
        await config.pressChannelPrivacyToggle('private');
        await systemConsolePage.saveButton.click();
        await systemConsolePage.confirmModal.confirmButton.click();

        // * Verify the channel is private
        await expect.poll(async () => (await adminClient.getChannel(channel.id)).type).toBe('P');

        // # Make the channel public again
        await systemConsolePage.gotoChannelConfiguration(channel.id);
        await expect(config.channelProfile).toContainText(channel.display_name);
        await config.pressChannelPrivacyToggle('public');
        await systemConsolePage.saveButton.click();
        await systemConsolePage.confirmModal.confirmButton.click();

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
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'test-channel', displayName: 'Test Channel', unique: true}),
        );
        expect(channel.type).toBe('O');
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config} = systemConsolePage;

        await systemConsolePage.gotoChannelConfiguration(channel.id);
        await expect(config.channelProfile).toContainText(channel.display_name);

        // # Turn group sync on and off
        await config.toggleSyncGroupMembers();
        await config.toggleSyncGroupMembers();

        // * Verify the channel is still public
        await expect(config.allowAllToggleLabel).toBeVisible();
        await expect(config.publicButton).toHaveAttribute('aria-pressed', 'true');

        // # Make the channel private, then turn group sync on and off
        await config.pressChannelPrivacyToggle('private');
        await config.toggleSyncGroupMembers();
        await config.toggleSyncGroupMembers();

        // * Verify the channel is still private
        await expect(config.allowAllToggleLabel).toBeVisible();
        await expect(config.publicButton).toHaveAttribute('aria-pressed', 'false');
        await expect(config.privateButton).toHaveAttribute('aria-pressed', 'true');
    },
);

/**
 * @objective Verify the group sync and privacy toggles are disabled for the default channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'MM-T4003_3 Verify that toggles are disabled for default channel',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        await requireLdapGroups(pw);
        const {adminClient, adminUser, team} = await pw.initSetup();
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {teamChannelConfiguration: config} = systemConsolePage;

        // # Open the channel configuration page of the default channel
        await systemConsolePage.gotoChannelConfiguration(townSquare.id);
        await expect(config.channelProfile).toContainText('Town Square');

        // * Verify the toggles are disabled
        await config.channelManage.scrollIntoViewIfNeeded();
        await expect(config.channelManage).toBeVisible();
        await expect(config.syncGroupLabel).toBeVisible();
        await expect(config.manageSyncGroupSwitch).toBeDisabled();
        await expect(config.manageAllowAllToggleLabel).toBeVisible();
        await expect(config.managePublicButton).toBeDisabled();
        await expect(config.managePrivateButton).toBeDisabled();
    },
);
