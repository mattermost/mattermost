// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openTownSquare} from './helpers';

/**
 * @objective Verify filtered emojis are ordered by recency, then prefix, then contains.
 */
test(
    'MM-T157 Filtered emojis are sorted by recency, then begins with, then contains (alphabetically within each)',
    {tag: '@emoji'},
    async ({pw}) => {
        const {channelsPage} = await openTownSquare(pw);
        const picker = channelsPage.emojiGifPickerPopup;

        // # Post dog and cat so cat is the newer recent emoji
        await channelsPage.postMessage(':dog:');
        await channelsPage.postMessage(':cat:');
        await channelsPage.centerView.postCreate.openEmojiPicker();
        await picker.toBeVisible();

        // * Verify the cat emoji is present
        await expect(picker.getEmoji('cat')).toBeVisible();
        await channelsPage.page.keyboard.press('Escape');
        await picker.notToBeVisible();

        // # Post two more emoji, then search for "sma"
        await channelsPage.postMessage(':guardsman:');
        await channelsPage.postMessage(':white_small_square:');
        await channelsPage.centerView.postCreate.openEmojiPicker();
        await picker.toBeVisible();
        await picker.searchEmoji('sma');

        // * Verify recency, then names that start with the query, then names that contain it
        await expect
            .poll(async () => picker.emojiImageTestIds())
            .toEqual([
                'guardsman',
                'white_small_square',
                'small_airplane',
                'small_blue_diamond',
                'small_orange_diamond',
                'small_red_triangle',
                'small_red_triangle_down',
                'arrow_down_small',
                'arrow_up_small',
                'black_medium_small_square',
                'black_small_square',
                'mostly_sunny,sun_small_cloud,sun_behind_small_cloud',
                'white_medium_small_square',
                'zany_face,grinning_face_with_one_large_and_one_small_eye',
            ]);
    },
);
