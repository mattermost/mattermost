// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

test.describe('Account Settings', {tag: ['@account_settings', '@email_verification_required']}, () => {
    /**
     * @objective Verify the Profile Settings modal opens from the user account menu.
     */
    test('MM-T2049 Account Settings link in own popover', async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');

        // # Open the Profile modal from the account menu
        const profileModal = await channelsPage.openProfileModal();

        // * The profile settings modal is open
        await expect(page.locator('#accountSettingsModal')).toBeVisible();
        await profileModal.closeModal();
    });

    /**
     * @objective Verify Save is disabled when the password fields are blank.
     */
    test('MM-T2081 Password: Save should be disabled on blank', async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Go to Profile > Security and edit Password
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.openSecurityTab();
        await profileModal.container.locator('#passwordEdit').click();

        // * Save is disabled
        await expect(profileModal.saveButton).toBeDisabled();
    });

    /**
     * @objective Verify a new, unconfirmed email is not visible to other users.
     */
    test('MM-T2074 New email not visible to other users until it has been confirmed', async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const {restore} = await adminClient.patchConfig({EmailSettings: {RequireEmailVerification: true}});
        try {
            await adminClient.verifyUserEmailById(user.id);
            const newUser = await pw.createNewUserProfile(adminClient, {prefix: 'test'});
            await adminClient.addToTeam(team.id, newUser.id);
            await adminClient.verifyUserEmailById(newUser.id);
            await adminClient.createDirectChannel([user.id, newUser.id]);

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('hello');

            // # Update the email
            const oldEmail = user.email;
            const newEmail = `new-${user.username}@example.com`;
            const profileModal = await channelsPage.openProfileModal();
            await profileModal.changeEmail(newEmail, user.password);
            await expect(profileModal.getSectionEditButton('email')).toBeVisible();
            await profileModal.closeModal();

            // # Send a DM to the other user
            await channelsPage.gotoMessage(team.name, `@${newUser.username}`);
            await channelsPage.postMessage(`@${newUser.username}`);

            // # Log in as the other user and open the first user's DM
            const other = await pw.testBrowser.login(newUser);
            await other.channelsPage.gotoMessage(team.name, `@${user.username}`);
            await other.channelsPage.toBeVisible();

            // # Open the profile popover from the channel intro
            await other.page.locator('#channelIntro').getByRole('button').first().click();

            // * The popover still shows the old email
            await expect(other.channelsPage.userProfilePopover.container).toContainText(oldEmail);
        } finally {
            await restore();
        }
    });
});
