// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openTownSquare} from './helpers';

/**
 * @objective Verify a skin-tone change updates the same emoji in Recently Used.
 */
test(
    'MM-T4438 Changing the skin of emojis should apply the same skin to emojis in recent section',
    {tag: '@emoji'},
    async ({pw}) => {
        const {channelsPage} = await openTownSquare(pw);

        // # React with the default thumbsup skin
        await channelsPage.postMessage('Hello');
        const post = await channelsPage.getLastPost();
        await post.openReactionPicker();
        const reactionPicker = channelsPage.reactionEmojiPicker;
        await reactionPicker.toBeVisible();
        await reactionPicker.openSkinTones();
        await reactionPicker.pickSkinTone('skin-pick-default');
        await reactionPicker.searchEmoji('thumbsup');
        await reactionPicker.clickEmoji('+1');

        // # Open the picker and confirm the recent thumbsup uses the default skin
        await channelsPage.centerView.postCreate.openEmojiPicker();
        const picker = channelsPage.emojiGifPickerPopup;
        await picker.toBeVisible();
        await expect(picker.container.getByText('Recently Used')).toBeVisible();
        await expect(picker.emojiItems.nth(0)).toHaveAttribute('aria-label', '+1 emoji');

        // # Switch to the dark skin tone
        await picker.openSkinTones();
        await picker.pickSkinTone('skin-pick-1F3FF');

        // * Verify the recent thumbsup now uses the dark skin tone
        await expect(picker.emojiItems.nth(0)).toHaveAttribute('aria-label', '+1 dark skin tone emoji');
        await channelsPage.page.keyboard.press('Escape');
        await picker.notToBeVisible();
    },
);
