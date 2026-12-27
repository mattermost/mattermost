// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {emojiName, openTownSquare} from './helpers';

/**
 * @objective Verify a custom emoji cannot reuse a system emoji name.
 */
test('MM-T3668 User cant add custom emoji with the same name as a system one', {tag: '@emoji'}, async ({pw}) => {
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Open the custom emoji page from the emoji picker
    await channelsPage.centerView.postCreate.openEmojiPicker();
    await channelsPage.emojiGifPickerPopup.toBeVisible();
    await channelsPage.emojiGifPickerPopup.customEmojiLink.click();
    await customEmojiPage.toBeOnList(team.name);

    // # Try to save a system emoji name
    await customEmojiPage.openAddForm();
    await customEmojiPage.nameInput.fill('croissant');
    await customEmojiPage.saveButton.click();

    // * Verify the system-emoji name is rejected
    await customEmojiPage.expectError('This name is already in use by a system emoji. Please choose another name.');
});

/**
 * @objective Verify cancelling the add-emoji form does not create the emoji.
 */
test('MM-T2180 Custom emoji - cancel out of add', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, channelsPage, customEmojiPage} = await openTownSquare(pw);

    // # Fill the add form, then cancel
    await customEmojiPage.goto(team.name);
    await customEmojiPage.openAddForm();
    await customEmojiPage.nameInput.fill(name);
    await customEmojiPage.selectImage('small-image.png');
    await customEmojiPage.cancelLink.click();
    await customEmojiPage.toBeOnList(team.name);

    // # Search the emoji picker for the cancelled name
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.openEmojiPicker();
    await channelsPage.emojiGifPickerPopup.toBeVisible();
    await channelsPage.emojiGifPickerPopup.searchEmoji(name);

    // * Verify the cancelled emoji is not in the picker
    await channelsPage.emojiGifPickerPopup.toHaveNoResults(name);
});

/**
 * @objective Verify an image over the size limit is rejected.
 */
test('MM-T2183 Custom emoji - try to add too large', {tag: '@emoji'}, async ({pw}) => {
    const name = emojiName(pw);
    const {team, customEmojiPage} = await openTownSquare(pw);

    // # Submit an image larger than 512 KiB
    await customEmojiPage.goto(team.name);
    await customEmojiPage.openAddForm();
    await customEmojiPage.nameInput.fill(`:${name}:`);
    await customEmojiPage.selectImage('huge-image.jpg');
    await customEmojiPage.saveButton.click();

    // * Verify the size error is shown
    await customEmojiPage.expectError('Unable to create emoji. Image must be less than 512 KiB in size.');
});
