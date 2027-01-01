// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, getRandomId, test} from '@mattermost/playwright-lib';

const usernameRule =
    "Username must begin with a letter, and contain between 3 to 22 lowercase characters made up of numbers, letters, and the symbols '.', '-', and '_'.";

/**
 * @objective Verify a blank username is rejected.
 */
test('MM-T2050 Username cannot be blank', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Clear the username
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    await replaceUsername(profile.usernameInput, '');

    // * The username rule is shown
    await expect(profile.container.locator('#error_username')).toContainText(usernameRule);
    await profile.closeModal();
});

/**
 * @objective Verify a username shorter than three characters is rejected.
 */
test('MM-T2051 Username min 3 characters', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Enter a two-character username
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    await replaceUsername(profile.usernameInput, 'te');

    // * The username rule is shown
    await expect(profile.container.locator('#error_username')).toContainText(usernameRule);
    await profile.closeModal();
});

/**
 * @objective Verify a username that another account already uses is rejected.
 */
test('MM-T2052 Username already taken', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'taken'});

    // # Save the other account's username
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    await replaceUsername(profile.usernameInput, otherUser.username);
    await profile.saveButton.click();

    // * The server reports that the username exists
    await expect(profile.container.locator('#serverError')).toContainText(
        'An account with that username already exists.',
    );
    await profile.closeModal();
});

/**
 * @objective Verify a username cannot start with a dot, dash, or underscore.
 */
test('MM-T2054 Username cannot start with dot, dash, or underscore', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Try each forbidden first character
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    for (const prefix of ['.', '-', '_']) {
        await replaceUsername(profile.usernameInput, `${prefix}username`);

        // * The username rule is shown
        await expect(profile.container.locator('#error_username')).toContainText(usernameRule);
    }
    await profile.closeModal();
});

/**
 * @objective Verify reserved usernames are rejected.
 */
test('MM-T2055 Usernames that are reserved', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Try each reserved username
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    for (const username of ['all', 'channel', 'here', 'matterbot']) {
        await replaceUsername(profile.usernameInput, username);

        // * The reserved-name error is shown
        await expect(profile.container.locator('#error_username')).toContainText(
            'This username is reserved, please choose a new one.',
        );
    }
    await profile.closeModal();
});

/**
 * @objective Verify another member sees a username change on an existing post.
 */
test('MM-T2056 Username changes when viewed by other user', {tag: '@account_settings'}, async ({pw}) => {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'reader'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(otherUser.id, offTopic.id);
    const message = 'Testing username update';
    await userClient.createPost({channel_id: offTopic.id, message});
    const nextUsername = `a${getRandomId()}`;

    // # The other member opens the author's profile from the post
    const otherSession = await pw.testBrowser.login(otherUser);
    await otherSession.channelsPage.goto(team.name, 'off-topic');
    await otherSession.channelsPage.toBeVisible();
    const before = await otherSession.channelsPage.openProfilePopover(
        await otherSession.channelsPage.centerView.getPostByText(message),
    );

    // * The popover shows the current username
    await expect(before.container.locator('#userPopoverUsername')).toContainText(user.username);
    await before.close();

    // # The author saves a new username
    const authorSession = await pw.testBrowser.login(user);
    await authorSession.channelsPage.goto(team.name, 'off-topic');
    await authorSession.channelsPage.toBeVisible();
    const profile = await authorSession.channelsPage.openProfileModal();
    await profile.openSection('username');
    await replaceUsername(profile.usernameInput, nextUsername);
    await profile.saveButton.click();
    await expect(profile.container.locator('#usernameDesc')).toHaveText(nextUsername);
    await profile.closeModal();

    // * The other member sees the new username on the same post
    const again = await pw.testBrowser.login(otherUser);
    await again.channelsPage.goto(team.name, 'off-topic');
    await again.channelsPage.toBeVisible();
    const after = await again.channelsPage.openProfilePopover(
        await again.channelsPage.centerView.getPostByText(message),
    );
    await expect(after.container.locator('#userPopoverUsername')).toContainText(nextUsername);
});

/**
 * @objective Verify a username that contains a dash is shown in the account menu and in recent mentions.
 */
test('MM-T2053 a dashed username still shows in recent mentions', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const nextUsername = `a-${user.username}`;
    const message = `${nextUsername} test message!`;

    // # Save a username that contains a dash, then post that username
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('username');
    await replaceUsername(profile.usernameInput, nextUsername);
    await profile.saveButton.click();
    await expect(profile.container.locator('#usernameDesc')).toHaveText(nextUsername);
    await profile.closeModal();
    await page.reload();
    await channelsPage.toBeVisible();
    const menu = await channelsPage.openUserAccountMenu();
    await expect(menu.container.getByText(`@${nextUsername}`)).toBeVisible();
    await page.keyboard.press('Escape');
    await channelsPage.postMessage(message);
    await channelsPage.globalHeader.recentMentionsButton.click();

    // * Recent mentions shows the username and the message, then the panel closes
    await channelsPage.searchResultsPanel.toBeVisible();
    await expect(channelsPage.searchResultsPanel.getResultByText(message)).toBeVisible();
    await expect(channelsPage.searchResultsPanel.getResultByText(message).locator('.user-popover')).toHaveText(
        nextUsername,
    );
    await channelsPage.globalHeader.recentMentionsButton.click();
    await channelsPage.searchResultsPanel.notToBeVisible();
});

// The username field moves the caret to the end on focus, so fill() can append instead of replace.
async function replaceUsername(input: Locator, value: string) {
    await input.click();
    await input.press('Control+A');
    await input.press('Backspace');
    if (value) {
        await input.pressSequentially(value);
    }
    await expect(input).toHaveValue(value);
    await input.blur();
}
