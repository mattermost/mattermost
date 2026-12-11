// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {expect, test} from '@mattermost/playwright-lib';

const pictureFiles = [
    {extension: 'PNG', fileName: 'profile_picture.png'},
    {extension: 'JPG', fileName: 'profile_picture.jpg'},
    {extension: 'JPEG', fileName: 'profile_picture.jpeg'},
    {extension: 'BMP', fileName: 'profile_picture.bmp'},
];

/**
 * @objective Verify cancelling a full-name edit leaves the saved name unchanged.
 */
test('MM-T2044 Clear fields, values revert', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const savedName = `${user.first_name} ${user.last_name}`;

    // # Open Full Name, type a new name, and cancel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('name');
    await profile.firstNameInput.fill('newFirstName');
    await profile.lastNameInput.fill('newLastName');
    await profile.closeSection();

    // * The saved full name is unchanged
    await expect(profile.container.getByText(savedName, {exact: true})).toBeVisible();
    await profile.closeModal();
});

/**
 * @objective Verify PNG, JPG, JPEG, and BMP profile pictures are accepted.
 */
test('MM-T2078 Profile picture file types are accepted', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Off-Topic
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    for (const picture of pictureFiles) {
        const avatar = page.locator('#userAccountMenuButton img');
        const before = await avatar.getAttribute('src');

        // # Upload this picture type and save
        const profile = await channelsPage.openProfileModal();
        const filePath = path.resolve(process.cwd(), '../cypress/tests/fixtures', picture.fileName);
        await profile.uploadProfilePhoto(filePath);
        await expect(profile.container.getByText('Image last updated')).toBeVisible();
        await profile.closeModal();

        // * The account-menu picture URL changed and carries a cache-busting query
        await expect.poll(async () => avatar.getAttribute('src')).not.toBe(before);
        await expect(avatar).toHaveAttribute('src', /image\?_=\d+$/);
    }
});
