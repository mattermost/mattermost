// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openTownSquare} from './helpers';

/**
 * @objective Verify recently used emoji reactions are listed with the newest first.
 */
test('MM-T155 Recently used emoji reactions are shown first', {tag: '@emoji'}, async ({pw}) => {
    const {channelsPage} = await openTownSquare(pw);

    // # React with joy, then with grin
    await channelsPage.postMessage('hi');
    const post = await channelsPage.getLastPost();
    await post.toContainText('hi');
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.clickEmoji('joy');
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.clickEmoji('grin');

    // # Open the emoji picker
    await channelsPage.centerView.postCreate.openEmojiPicker();
    const picker = channelsPage.emojiGifPickerPopup;
    await picker.toBeVisible();

    // * Verify Recently Used lists grin before joy
    await expect(picker.container.getByText('Recently Used')).toBeVisible();
    const labels = await picker.container.evaluate((root: HTMLElement) => {
        const nodes = [...root.querySelectorAll('.emoji-picker__category-header, [data-testid="emojiItem"]')];
        const start = nodes.findIndex(
            (node) =>
                node.classList.contains('emoji-picker__category-header') &&
                (node.textContent || '').includes('Recently Used'),
        );
        if (start < 0) {
            return [];
        }
        const labels: Array<string | null> = [];
        for (const node of nodes.slice(start + 1)) {
            if (node.classList.contains('emoji-picker__category-header')) {
                break;
            }
            labels.push(node.getAttribute('aria-label'));
        }
        return labels;
    });
    const grinIdx = labels.indexOf('grin emoji');
    const joyIdx = labels.indexOf('joy emoji');
    expect(grinIdx).toBeGreaterThan(-1);
    expect(joyIdx).toBeGreaterThan(-1);
    expect(grinIdx).toBeLessThan(joyIdx);
});
