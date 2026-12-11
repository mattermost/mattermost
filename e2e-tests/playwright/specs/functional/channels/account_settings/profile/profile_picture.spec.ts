// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {expect, getFileFromAsset, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

const customImage = /image\?_=/;
const icon = path.resolve(process.cwd(), '../cypress/tests/fixtures/mattermost-icon.png');
const png = path.resolve(process.cwd(), '../cypress/tests/fixtures/png-image-file.png');
const notAnImage = path.resolve(process.cwd(), '../cypress/tests/fixtures/txt-changed-as-png.png');

/**
 * @objective Verify a profile picture can be added and then removed.
 */
test('MM-T2080 Can remove profile picture', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup({withDefaultProfileImage: false});

    // # Start from the default picture, upload one, then remove it
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const avatar = page.locator('#userAccountMenuButton img');
    await expect(avatar).not.toHaveAttribute('src', customImage);

    let profile = await channelsPage.openProfileModal();
    await profile.uploadProfilePhoto(icon);
    await profile.closeModal();
    await expect(avatar).toHaveAttribute('src', customImage);

    profile = await channelsPage.openProfileModal();
    await profile.openSection('picture');
    await profile.pictureRemoveButton.click();
    await profile.pictureSaveButton.click();
    await expect(profile.getSectionEditButton('picture')).toBeVisible();
    await profile.closeModal();

    // * The account menu is back to the default picture
    await expect(avatar).not.toHaveAttribute('src', customImage);
});

/**
 * @objective Verify a file that is not a usable image is rejected.
 */
test('MM-T2077 a non-image profile picture shows an error', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup({withDefaultProfileImage: false});

    // # Choose a text file renamed as a PNG and save
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('picture');
    await profile.pictureFileInput.setInputFiles(notAnImage);
    await profile.pictureSaveButton.click();

    // * The picture is rejected
    await expect(profile.container.locator('#serverError, .has-error').first()).toContainText(
        'Image limits check failed. Resolution is too high.',
    );
    await profile.closeModal();
});

/**
 * @objective Verify removing a picture and choosing another before save keeps the new picture.
 */
test('MM-T2079 remove then choose a different picture before saving', {tag: '@account_settings'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup({withDefaultProfileImage: false});
    await userClient.uploadProfileImage(user.id, getFileFromAsset('mattermost-icon_128x128.png'));

    // # Remove the current picture, choose another, and save once
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const before = await pictureCacheId(channelsPage);
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('picture');
    await profile.pictureRemoveButton.click();
    await profile.pictureFileInput.setInputFiles(png);
    await profile.pictureSaveButton.click();
    await expect(profile.getSectionEditButton('picture')).toBeVisible();
    await profile.closeModal();

    // * The account picture changed
    await expect.poll(async () => pictureCacheId(channelsPage)).not.toBe(before);
    expect(await pictureCacheId(channelsPage)).toBeTruthy();
    await expect(page.locator('#userAccountMenuButton img')).toHaveAttribute('src', customImage);
});

/**
 * @objective Verify cancelling a new profile picture leaves the default picture in place.
 */
test('MM-T2075_1 cancel adding a profile picture', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup({withDefaultProfileImage: false});

    // # Choose a picture and cancel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const before = await pictureCacheId(channelsPage);
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('picture');
    await profile.pictureFileInput.setInputFiles(png);
    await profile.container.getByTestId('cancelSettingPicture').click();
    await expect(profile.getSectionEditButton('picture')).toBeVisible();
    await profile.closeModal();

    // * The picture is unchanged
    await expect.poll(async () => pictureCacheId(channelsPage)).toBe(before);
});

/**
 * @objective Verify cancelling a replacement leaves the saved profile picture in place.
 */
test('MM-T2075_2 cancel changing a profile picture', {tag: '@account_settings'}, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup({withDefaultProfileImage: false});
    await userClient.uploadProfileImage(user.id, getFileFromAsset('mattermost-icon_128x128.png'));

    // # Choose a different picture and cancel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const before = await pictureCacheId(channelsPage);
    const profile = await channelsPage.openProfileModal();
    await profile.openSection('picture');
    await profile.pictureFileInput.setInputFiles(png);
    await profile.container.getByTestId('cancelSettingPicture').click();
    await expect(profile.getSectionEditButton('picture')).toBeVisible();
    await profile.closeModal();

    // * The saved picture is unchanged
    await expect.poll(async () => pictureCacheId(channelsPage)).toBe(before);
});

async function pictureCacheId(channelsPage: ChannelsPage) {
    const src = await channelsPage.page.locator('#userAccountMenuButton img').getAttribute('src');
    if (!src) {
        return null;
    }
    return new URL(src, 'http://localhost').searchParams.get('_');
}
