// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

// A custom picture is served with a positive last-update stamp (`image?_=123`); a user without one has no
// stamp, and a removed one gets a negative stamp (`image?_=-123`)
const customImageMatch = /image\?_=\d/;

/**
 * @objective Verify a user can upload and then remove a profile picture.
 */
test('MM-T2080 Can remove profile pic', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup({withDefaultProfileImage: false});
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const avatar = channelsPage.userAccountMenuButton.locator('img');

    // * The default profile image is shown first
    await expect(avatar).not.toHaveAttribute('src', customImageMatch);

    // # Upload and save a profile picture
    let profileModal = await channelsPage.openProfileModal();
    await profileModal.uploadProfilePhoto(path.join(assetPath, 'mattermost-icon.png'));
    await profileModal.closeModal();

    // * The profile picture is updated
    await expect(avatar).toHaveAttribute('src', customImageMatch);

    // # Remove the profile picture
    profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('picture');
    await profileModal.pictureRemoveButton.click();
    await profileModal.saveButton.click();

    // * We are back in the general section of the Profile modal
    await expect(profileModal.getSectionEditButton('picture')).toBeVisible();
    await profileModal.closeModal();

    // * The default profile image is shown again
    await expect(avatar).not.toHaveAttribute('src', customImageMatch);
});

/**
 * @objective Verify uploading a non-image file as profile picture shows an error.
 */
test('MM-T2077 Profile picture: non image file shows error', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Try to upload a text file renamed as png
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('picture');
    await profileModal.pictureFileInput.setInputFiles(path.join(assetPath, 'txt-changed-as-png.png'));
    await profileModal.pictureSaveButton.click();

    // * An error is shown
    await expect(profileModal.container.getByText('Image limits check failed. Resolution is too high.')).toBeVisible();
});
