// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';

import {assetPath, expect, getFileFromAsset, test} from '@mattermost/playwright-lib';

async function setInitialPicture(client: Client4, user: UserProfile) {
    await client.uploadProfileImage(user.id, getFileFromAsset('mattermost-icon_128x128.png'));
}

async function getProfilePictureId(page: Page) {
    const src = await page.getByRole('button', {name: "User's account menu"}).locator('img').getAttribute('src');
    return new URL(src!, 'http://localhost').searchParams.get('_');
}

test.describe('Profile Settings > Profile Picture change', {tag: '@account_setting'}, () => {
    /**
     * @objective Verify a user can remove the old picture then choose a new one without saving in between.
     */
    test('MM-T2079 Can remove profile pic then choose different pic without saving in between', async ({pw}) => {
        const {adminClient, user} = await pw.initSetup();
        await setInitialPicture(adminClient, user);
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto();
        await channelsPage.toBeVisible();

        // # Save the id of the old picture
        await expect(page.getByRole('button', {name: "User's account menu"}).locator('img')).toHaveAttribute(
            'src',
            /image\?_=/,
        );
        const idOld = await getProfilePictureId(page);

        // # Open Profile > Profile Settings > Picture > Edit and remove the old picture without saving
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.openSection('picture');
        await profileModal.container.getByRole('button', {name: /remove profile picture/i}).click();

        // # Select a new picture and save
        await profileModal.pictureFileInput.setInputFiles(path.join(assetPath, 'png-image-file.png'));
        await profileModal.pictureSaveButton.click();
        await expect(profileModal.getSectionEditButton('picture')).toBeVisible();
        await profileModal.closeModal();

        // * The new picture id differs from the old one
        await expect.poll(() => getProfilePictureId(page)).not.toBe(idOld);
        expect(await getProfilePictureId(page)).toBeTruthy();
    });

    for (const hasInitial of [false, true]) {
        /**
         * @objective Verify cancelling the picture upload leaves the profile picture unchanged.
         */
        test(`MM-T2075_${hasInitial ? 2 : 1} Profile Picture: Cancel out of ${hasInitial ? 'changing' : 'adding'} profile picture`, async ({
            pw,
        }) => {
            // initSetup uploads a custom picture unless told not to
            const {user} = await pw.initSetup({withDefaultProfileImage: hasInitial});
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto();
            await channelsPage.toBeVisible();

            // # Save the id of the old picture
            const idOld = await getProfilePictureId(page);

            // # Select a new picture then cancel
            const profileModal = await channelsPage.openProfileModal();
            await profileModal.openSection('picture');
            await profileModal.pictureFileInput.setInputFiles(path.join(assetPath, 'png-image-file.png'));
            await profileModal.container.getByTestId('cancelSettingPicture').click();
            await profileModal.closeModal();

            // * The picture is unchanged
            expect(await getProfilePictureId(page)).toBe(idOld);
        });
    }
});
