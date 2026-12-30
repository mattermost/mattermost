// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const invalidUsernameError =
    "Username must begin with a letter, and contain between 3 to 22 lowercase characters made up of numbers, letters, and the symbols '.', '-', and '_'.";

async function openUsernameEditor(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('username');
    return {adminClient, channelsPage, otherUser, profileModal, team, user};
}

test.describe('Profile Settings > Username', {tag: '@account_setting'}, () => {
    /**
     * @objective Verify the username cannot be blank.
     */
    test('MM-T2050 Username cannot be blank', async ({pw}) => {
        const {profileModal} = await openUsernameEditor(pw);

        // # Clear the username and blur
        await profileModal.usernameInput.clear();
        await profileModal.usernameInput.blur();

        // * Error is shown
        await expect(profileModal.fieldError('username')).toContainText(invalidUsernameError);
    });

    /**
     * @objective Verify the username needs at least 3 characters.
     */
    test('MM-T2051 Username min 3 characters', async ({pw}) => {
        const {profileModal} = await openUsernameEditor(pw);

        // # Enter a 2 character username and blur
        await profileModal.usernameInput.fill('te');
        await profileModal.usernameInput.blur();

        // * Error is shown
        await expect(profileModal.fieldError('username')).toContainText(invalidUsernameError);
    });

    /**
     * @objective Verify a username already in use cannot be chosen.
     */
    test('MM-T2052 Username already taken', async ({pw}) => {
        const {otherUser, profileModal} = await openUsernameEditor(pw);

        // # Enter the other user's username and save
        await profileModal.usernameInput.fill(otherUser.username);
        await profileModal.saveButton.click();

        // * Error is shown
        await expect(profileModal.serverError).toContainText('An account with that username already exists.');
    });

    /**
     * @objective Verify a username containing dash still shows up in mention search results.
     */
    test('MM-T2053 Username w/ dot, dash, underscore still searches', async ({pw}) => {
        const {channelsPage, profileModal, team, user} = await openUsernameEditor(pw);

        // # Change the username to one with a dash prefix
        const newUsername = `a-${user.username}`;
        await profileModal.usernameInput.fill(newUsername);
        await profileModal.saveButton.click();
        await expect(profileModal.getSectionEditButton('username')).toBeVisible();
        await profileModal.closeModal();

        // * The new username is shown in the account menu
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.accountMenuButton.click();
        await expect(channelsPage.userAccountMenu.handle(newUsername)).toBeVisible();
        await channelsPage.pressEscape();

        // # Post a message mentioning the new username
        const text = `${newUsername} test message!`;
        await channelsPage.postMessage(text);

        // # Open recent mentions
        await channelsPage.globalHeader.openRecentMentions();

        // * The mention shows in the RHS
        await expect(channelsPage.sidebarRight.searchItemsContainer).toBeVisible();
        await expect(channelsPage.searchResultsPanel.getResultByText(text)).toBeVisible();
    });

    /**
     * @objective Verify a username cannot start with dot, dash or underscore.
     */
    test('MM-T2054 Username cannot start with dot, dash, or underscore', async ({pw}) => {
        const {otherUser, profileModal} = await openUsernameEditor(pw);

        for (const prefix of ['.', '-', '_']) {
            // # Enter a valid username first so the previous iteration's error is cleared. Focus first: the input
            // moves the caret to the end when it gains focus, which would turn fill()'s select-all into an append.
            await profileModal.usernameInput.focus();
            await profileModal.usernameInput.fill(`valid${pw.random.id()}`);
            await profileModal.usernameInput.blur();
            await expect(profileModal.fieldError('username')).toBeHidden();

            // # Enter a username starting with the prefix
            await profileModal.usernameInput.focus();
            await profileModal.usernameInput.fill(`${prefix}.${otherUser.username}`);
            await expect(profileModal.usernameInput).toHaveValue(`${prefix}.${otherUser.username}`);
            await profileModal.usernameInput.blur();

            // * Error is shown
            await expect(profileModal.fieldError('username')).toContainText(invalidUsernameError);
        }
    });

    /**
     * @objective Verify reserved usernames are rejected.
     */
    test('MM-T2055 Usernames that are reserved', async ({pw}) => {
        const {profileModal} = await openUsernameEditor(pw);

        for (const username of ['all', 'channel', 'here', 'matterbot']) {
            // # Enter a valid username first so the previous iteration's error is cleared
            await profileModal.usernameInput.focus();
            await profileModal.usernameInput.fill(`valid${pw.random.id()}`);
            await profileModal.usernameInput.blur();
            await expect(profileModal.fieldError('username')).toBeHidden();

            // # Enter a reserved username. Focus first: the input moves the caret to the end when it gains
            // focus, which would turn fill()'s select-all into an append on later iterations.
            await profileModal.usernameInput.focus();
            await profileModal.usernameInput.fill(username);
            await expect(profileModal.usernameInput).toHaveValue(username);
            await profileModal.usernameInput.blur();

            // * Error is shown
            await expect(profileModal.fieldError('username')).toContainText(
                'This username is reserved, please choose a new one.',
            );
        }
    });

    /**
     * @objective Verify another user sees the updated username in the profile popover after it changes.
     */
    test('MM-T2056 Username changes when viewed by other user', async ({pw}) => {
        const {channelsPage, otherUser, profileModal, team, user} = await openUsernameEditor(pw);
        await profileModal.closeModal();

        // # Test user posts a message
        await channelsPage.postMessage('Testing username update');

        // # Other user views the post and opens the popover
        const other = await pw.testBrowser.login(otherUser);
        await other.channelsPage.goto(team.name, 'off-topic');
        await other.channelsPage.toBeVisible();
        let post = await other.channelsPage.getLastPost();
        await other.channelsPage.openProfilePopover(post);

        // * The popover shows the original username
        await expect(other.channelsPage.userProfilePopover.usernameText).toContainText(user.username);

        // # Test user changes their username
        const newUsername = `${user.username}-${pw.random.id()}`;
        const modal = await channelsPage.openProfileModal();
        await modal.openSection('username');
        await modal.usernameInput.fill(newUsername);
        await modal.saveButton.click();
        await expect(modal.getSectionEditButton('username')).toBeVisible();

        // # Other user reloads
        await other.channelsPage.reload();
        await other.channelsPage.toBeVisible();
        post = await other.channelsPage.getLastPost();
        await other.channelsPage.openProfilePopover(post);

        // * The popover shows the new username
        await expect(other.channelsPage.userProfilePopover.usernameText).toContainText(newUsername);
    });
});
