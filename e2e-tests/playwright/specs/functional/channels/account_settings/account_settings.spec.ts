// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Profile in the account menu opens Account Settings.
 */
test('MM-T2049 Account Settings opens from the account menu', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Account Settings from the account menu
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();

    // * Account Settings is open
    await expect(profile.container).toHaveId('accountSettingsModal');
    await profile.closeModal();
});

/**
 * @objective Verify Save stays disabled until a password is entered.
 */
test('MM-T2081 password save stays disabled when blank', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Security and edit Password without typing one
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSecurityTab();
    await profile.container.locator('#passwordEdit').click();

    // * Save is disabled
    await expect(profile.saveButton).toBeDisabled();
    await profile.closeModal();
});

/**
 * @objective Verify a new email stays hidden from other users until it is confirmed.
 */
test('MM-T2074 unconfirmed email stays hidden from other users', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'reader'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.createDirectChannel([user.id, otherUser.id]);
    const pendingEmail = `pending-${user.id}@example.com`;

    // # Require email verification. Existing accounts must be marked verified or login is blocked.
    const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
    try {
        await adminClient.verifyUserEmailById(user.id);
        await adminClient.verifyUserEmailById(otherUser.id);

        // # Submit a new address
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const profile = await channelsPage.openProfileModal();
        await profile.changeEmail(pendingEmail, user.password);
        await expect(profile.getSectionEditButton('email')).toBeVisible();
        await profile.closeModal();

        // * The other user still sees the confirmed address
        const otherSession = await pw.testBrowser.login(otherUser);
        await otherSession.channelsPage.goto(team.name, `@${user.username}`);
        await otherSession.channelsPage.toBeVisible();
        await otherSession.page.locator('#channelIntro .user-popover').click();
        const popover = otherSession.channelsPage.userProfilePopover.container;
        await expect(popover).toBeVisible();
        await expect(popover).toContainText(user.email);
        await expect(popover).not.toContainText(pendingEmail);
    } finally {
        await restore();
    }
});
