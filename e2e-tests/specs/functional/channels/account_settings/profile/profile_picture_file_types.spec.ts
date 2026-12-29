// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

const fileTypes = [
    {extension: 'PNG', fileName: 'profile_picture.png'},
    {extension: 'JPG', fileName: 'profile_picture.jpg'},
    {extension: 'JPEG', fileName: 'profile_picture.jpeg'},
    {extension: 'BMP', fileName: 'profile_picture.bmp'},
];

test.describe('Profile Settings > Profile Picture file types', {tag: '@account_setting'}, () => {
    fileTypes.forEach((fileType, index) => {
        /**
         * @objective Verify the profile picture upload accepts the given image file type.
         */
        test(`MM-T2078_${index + 1} Profile picture: file ${fileType.extension} type accepted`, async ({pw}) => {
            const {user} = await pw.initSetup();
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto();
            await channelsPage.toBeVisible();

            const avatar = channelsPage.userAccountMenuButton.locator('img');
            const defaultSrc = await avatar.getAttribute('src');

            // # Open Profile > Profile Picture > Edit
            const profileModal = await channelsPage.openProfileModal();
            await profileModal.openSection('picture');

            // * Save is blocked when no picture is selected
            await expect(profileModal.pictureSaveButton).toBeDisabled();

            // # Select the file and save
            await profileModal.pictureFileInput.setInputFiles(path.join(assetPath, fileType.fileName));
            await expect(profileModal.pictureSaveButton).toBeEnabled();
            await profileModal.pictureSaveButton.click();

            // * The section returns with an updated description
            await expect(profileModal.container.locator('#pictureDesc')).toContainText('Image last updated');
            await expect(profileModal.getSectionEditButton('picture')).toBeVisible();
            await profileModal.closeModal();

            // * The avatar changed and points to a custom image
            await expect(avatar).toHaveAttribute('src', /image\?_=\d+$/);
            expect(await avatar.getAttribute('src')).not.toBe(defaultSrc);
        });
    });
});
