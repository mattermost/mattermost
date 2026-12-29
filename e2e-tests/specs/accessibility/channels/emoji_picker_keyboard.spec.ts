// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const categories = [
    'Smileys & Emotion',
    'People & Body',
    'Animals & Nature',
    'Food & Drink',
    'Travel & Places',
    'Activities',
    'Objects',
    'Symbols',
    'Flags',
];

/**
 * @objective Verify the emoji picker opened from the reaction button labels its search input and categories,
 * and supports keyboard navigation across categories and emojis.
 */
test(
    'MM-T1489 Accessibility Support in Emoji Popover on click of Emoji Reaction button',
    {tag: ['@accessibility', '@emoji_picker']},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post a message and open the emoji picker from its reaction button
        await channelsPage.postMessage(`hello from test user: ${pw.random.id()}`);
        const lastPost = await channelsPage.getLastPost();
        await lastPost.hover();
        await lastPost.postMenu.addReactionButton.click();

        // * The emoji search input is labelled
        await expect(page.locator('#emojiPickerSearch')).toHaveAttribute('aria-label', 'Search for an emoji');

        const categoryButtons = page.locator('#emojiPickerCategories .emoji-picker__category');
        const previewName = page.locator('.emoji-picker__preview-name');
        let previousEmoji = 'grinning';

        // # Move focus off the first emoji category and back onto it with the keyboard
        await categoryButtons.first().focus();
        await page.keyboard.press('Shift+Tab');
        await page.keyboard.press('Tab');

        for (let index = 0; index < categories.length; index++) {
            const category = categoryButtons.nth(index);

            // * The category button is focused and labelled
            await expect(category).toBeFocused();
            await expect(category).toHaveAttribute('aria-label', categories[index]);
            await expect(category).toHaveClass(/a11y--active/);
            await expect(category).toHaveClass(/a11y--focused/);

            // # Activate the category
            await category.press('Enter');

            // * The corresponding section is displayed
            await expect(
                page.locator('.emoji-picker__category-header').filter({hasText: categories[index]}),
            ).toBeVisible();

            // * Arrow keys move through emojis, changing the preview each time
            for (const key of ['ArrowRight', 'ArrowRight', 'ArrowRight', 'ArrowLeft', 'ArrowLeft']) {
                await page.keyboard.press(key);
                await expect(previewName).not.toHaveText(previousEmoji);
                previousEmoji = (await previewName.textContent()) ?? '';
            }

            // # Return to the category and move to the next one
            await category.focus();
            await page.keyboard.press('Tab');
        }

        // # Close the emoji picker by clicking outside of it
        await page.locator('body').click({position: {x: 1, y: 1}});
        await expect(page.locator('#emojiPickerSearch')).toHaveCount(0);
    },
);
