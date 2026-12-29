// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {categoryHeaderButton} from './sidebar_helpers';

/**
 * @objective Verify the Create Category modal rejects names over the character limit and accepts a name once it is
 * shortened.
 */
test('MM-T3916 Create Category character limit', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Click on the sidebar menu dropdown and select Create Category
    await channelsPage.sidebarLeft.browseOrCreateChannelButton.click();
    await page.getByRole('menuitem', {name: 'Create new category'}).click();

    // # Enter a category name 26 characters in length
    const modal = page.locator('#editCategoryModal');
    await expect(modal).toBeVisible();
    await expect(modal.getByText('Create New Category', {exact: true})).toBeVisible();
    const input = modal.getByPlaceholder('Name your category');
    await input.fill('abcdefghijklmnopqrstuvwxyz');

    // * Verify the error state and the negative character count at the end of the textbox
    await expect(modal.locator('.MaxLengthInput.has-error')).toBeVisible();
    await expect(modal.locator('.MaxLengthInput__validation')).toContainText('-4');

    // * Verify the Create button is disabled
    const createButton = modal.getByRole('button', {name: 'Create', exact: true});
    await expect(createButton).toBeDisabled();

    // # Use backspace to remove 4 characters
    for (let i = 0; i < 4; i++) {
        await input.press('Backspace');
    }

    // * Verify the error state and the negative character count are no longer displayed
    await expect(modal.locator('.MaxLengthInput.has-error')).toHaveCount(0);
    await expect(modal.locator('.MaxLengthInput__validation')).toHaveCount(0);

    // * Verify the Create button is enabled
    await expect(createButton).toBeEnabled();

    // # Click Create
    await createButton.click();

    // * Verify the new category is created
    await expect(categoryHeaderButton(channelsPage, 'abcdefghijklmnopqrstuv')).toBeVisible();
});

/**
 * @objective Verify category headers are not sticky: while the list is scrolled, the "More Unreads" indicator stays
 * visible but the Favorites header scrolls out of view with its channels.
 */
test('MM-T3864 Sticky category headers', {tag: '@channel_sidebar'}, async ({pw}) => {
    test.slow();

    const {adminClient, userClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);
    const {client: otherUserClient} = await pw.makeClient({username: otherUser.username, password: otherUser.password});

    // # Create 25 channels with a post from another user, so each one is unread
    const channelIds: string[] = [];
    for (let i = 0; i < 25; i++) {
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `channel-${pw.random.id()}`,
                displayName: `Channel ${i}`,
                type: 'O',
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(otherUser.id, channel.id);
        await otherUserClient.createPost({channel_id: channel.id, message: `unread in ${channel.name}`});
        channelIds.push(channel.id);
    }

    // # Put 10 of them in Favorites and 15 in a custom category
    const {categories} = await userClient.getChannelCategories(user.id, team.id);
    const favorites = categories.find((category) => category.type === 'favorites');
    if (!favorites) {
        throw new Error('Favorites category not found');
    }
    await userClient.updateChannelCategories(user.id, team.id, [{...favorites, channel_ids: channelIds.slice(0, 10)}]);
    await userClient.createChannelCategory(user.id, team.id, {
        user_id: user.id,
        team_id: team.id,
        type: 'custom',
        display_name: 'Custom',
        channel_ids: channelIds.slice(10),
    });

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const scroller = channelsPage.sidebarLeft.container.locator('.simplebar-content-wrapper');
    const favoritesHeader = categoryHeaderButton(channelsPage, 'FAVORITES');

    // * Verify the Favorites header is visible while the list is at the top
    await expect(favoritesHeader).toBeInViewport();

    // # Scroll to the bottom of the list
    await scroller.evaluate((element: HTMLElement) => element.scrollTo(0, element.scrollHeight));

    // * Verify the "More Unreads" indicator is visible but the Favorites header scrolled out of view
    await expect(page.locator('#unreadIndicatorTop')).toBeVisible();
    await expect(favoritesHeader).not.toBeInViewport();
});
