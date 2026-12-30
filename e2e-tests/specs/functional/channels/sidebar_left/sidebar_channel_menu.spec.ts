// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle('Town Square');

    return {adminClient, team, user, channelsPage, page};
}

/**
 * @objective Verify a channel can be marked as read from the sidebar channel menu.
 */
test('MM-T3349_1 should be able to mark a channel as read', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {adminClient, team, channelsPage} = await setup(pw);

    // # Switch to the Off-Topic channel
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.centerView.header.toHaveTitle('Off-Topic');

    // # Have another user send a message in Town Square
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    await adminClient.createPost({channel_id: townSquare.id, message: 'post1'});

    // * Verify Town Square is now unread
    await channelsPage.sidebarLeft.assertItemUnread('town-square');

    // # Open the channel menu and select Mark as Read
    const menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Mark as Read').click();

    // * Verify Town Square is now read
    await channelsPage.sidebarLeft.assertItemRead('town-square');
});

/**
 * @objective Verify a channel can be favorited and unfavorited from the sidebar channel menu.
 */
test('MM-T3349_2 should be able to favorite/unfavorite a channel', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const inCategory = (header: string) => channelsPage.sidebarLeft.categoryItem(header, 'town-square');

    // * Verify the channel starts in the CHANNELS category
    await expect(inCategory('CHANNELS')).toBeVisible();

    // # Open the channel menu and select Favorite
    let menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Favorite').click();

    // * Verify the channel has moved to the FAVORITES category
    await expect(inCategory('FAVORITES')).toBeVisible();

    // # Open the channel menu and select Unfavorite
    menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Unfavorite').click();

    // * Verify the channel has moved back to the CHANNELS category
    await expect(inCategory('CHANNELS')).toBeVisible();
});

/**
 * @objective Verify a channel can be muted and unmuted from the sidebar channel menu.
 */
test('MM-T3349_3 should be able to mute/unmute a channel', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // * Verify the channel starts unmuted
    await channelsPage.sidebarLeft.expectChannelMuted('town-square', false);

    // # Open the channel menu and select Mute Channel
    let menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Mute Channel').click();

    // * Verify the channel is now muted
    await channelsPage.sidebarLeft.expectChannelMuted('town-square', true);

    // # Open the channel menu and select Unmute Channel
    menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Unmute Channel').click();

    // * Verify the channel is no longer muted
    await channelsPage.sidebarLeft.expectChannelMuted('town-square', false);
});

/**
 * @objective Verify a channel can be moved between categories from the sidebar channel menu.
 */
test('MM-T3349_4 should be able to move channels between categories', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);
    const categoryName = `new-${pw.random.id()}`;
    const townSquareIn = (header: string) => channelsPage.sidebarLeft.categoryItem(header, 'town-square');

    // * Verify the channel starts in the CHANNELS category
    await expect(townSquareIn('CHANNELS')).toBeVisible();

    // # Move the channel into a new category
    await channelsPage.sidebarLeft.moveChannelToCategory('town-square', categoryName, true);

    // * Verify Town Square has moved into the new category
    await expect(townSquareIn(categoryName)).toBeVisible();
    await expect(townSquareIn('CHANNELS')).toHaveCount(0);

    // # Move the channel back to Channels
    await channelsPage.sidebarLeft.moveChannelToCategory('town-square', 'Channels');

    // * Verify Town Square has moved back to Channels
    await expect(townSquareIn(categoryName)).toHaveCount(0);
    await expect(townSquareIn('CHANNELS')).toBeVisible();
});

/**
 * @objective Verify the channel link can be copied from the sidebar channel menu.
 */
test('MM-T3349_5 should be able to copy the channel link', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {team, channelsPage, page} = await setup(pw);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);

    // # Open the channel menu and select Copy Link
    const menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
    await channelsPage.sidebarLeft.menuItem(menu, 'Copy Link').click();

    // * Verify the clipboard contents are the channel link
    const origin = new URL(page.url()).origin;
    await expect
        .poll(() => page.evaluate(() => navigator.clipboard.readText()))
        .toBe(`${origin}/${team.name}/channels/town-square`);
});

/**
 * @objective Verify the Add Members option of the sidebar channel menu opens the add people modal.
 */
test(
    'MM-T3349_6 should be able to open the add other users to the channel',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {channelsPage} = await setup(pw);

        // # Open the channel menu and select Add Members
        const menu = await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');
        await channelsPage.sidebarLeft.menuItem(menu, 'Add Members').click();

        // * Verify the modal appears
        const modal = channelsPage.getAddPeopleToChannelModal();
        await expect(modal.container).toBeVisible();
        await expect(modal.title('Town Square')).toBeVisible();

        // # Close the modal
        await modal.closeWithEscape();
        await expect(modal.container).not.toBeVisible();
    },
);

/**
 * @objective Verify the mention badge of a channel stays hidden while its sidebar menu is open.
 */
test(
    'MM-T3350 Mention badge should remain hidden as long as the channel/dm/gm menu is open',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, user, channelsPage} = await setup(pw);

        // # Switch to the Off-Topic channel
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await channelsPage.centerView.header.toHaveTitle('Off-Topic');

        // # Have another user mention the user in Town Square
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        await adminClient.createPost({channel_id: townSquare.id, message: `@${user.username} post1`});

        // * Verify a mention badge appears
        const badge = channelsPage.sidebarLeft.badge('town-square');
        await expect(badge).toBeVisible();

        // # Open the channel menu
        await channelsPage.sidebarLeft.openChannelOptionsMenu('town-square');

        // * Verify the mention badge disappears
        await expect(badge).not.toBeVisible();
    },
);
