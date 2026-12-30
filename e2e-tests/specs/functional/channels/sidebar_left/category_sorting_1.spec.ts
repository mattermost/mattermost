// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

// Distinct display names, deliberately not in alphabetical order of creation, so the sort modes give different results
const displayNames = ['Echo', 'Delta', 'Charlie', 'Bravo', 'Alpha', 'Zulu', 'Yankee', 'Xray'];

async function createChannelAndAddToCategory(
    pw: PlaywrightExtended,
    adminClient: PlaywrightClient4,
    channelsPage: ChannelsPage,
    teamId: string,
    userId: string,
    categoryName: string,
    index: number,
) {
    const channelName = `channel-${pw.random.id()}`;

    // # Create a channel and add the user to it
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId, name: channelName, displayName: displayNames[index], type: 'O'}),
    );
    await adminClient.addToChannel(userId, channel.id);

    // # Move it to the category
    await expect(channelsPage.sidebarLeft.item(channelName)).toBeVisible();
    await channelsPage.sidebarLeft.moveChannelToCategory(channelName, categoryName);
    await expect(channelsPage.sidebarLeft.categoryItem(categoryName, channelName)).toBeVisible();

    return channelName;
}

async function expectChannelOrder(channelsPage: ChannelsPage, categoryName: string, channelNames: string[]) {
    const links = channelsPage.sidebarLeft.categoryChannelLinks(categoryName);
    await expect(links).toHaveCount(channelNames.length);
    for (const [index, channelName] of channelNames.entries()) {
        await expect(links.nth(index)).toHaveAttribute('id', `sidebarItem_${channelName}`);
    }
}

async function expectAlphabeticalOrder(channelsPage: ChannelsPage, categoryName: string, length: number) {
    const labels = channelsPage.sidebarLeft.categoryChannelLabels(categoryName);
    await expect(labels).toHaveCount(length);

    // * Verify the order in the sidebar matches the alphabetical order
    const names = await labels.allTextContents();
    expect(names).toEqual([...names].sort((a, b) => a.localeCompare(b, 'en', {numeric: true})));
}

/**
 * @objective Verify channels in a custom category can be sorted alphabetically, by recent activity and manually.
 */
test('MM-T3834 Category sorting', {tag: '@channel_sidebar'}, async ({pw}) => {
    test.slow();

    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    const categoryName = await channelsPage.sidebarLeft.createCategoryFromSidebarMenu(`category-${pw.random.id()}`);
    await expect(channelsPage.sidebarLeft.categoryGroup(categoryName)).toBeVisible();

    // # Create 5 channels and add them to the custom category
    const channelNames: string[] = [];
    for (let i = 0; i < 5; i++) {
        channelNames.push(
            await createChannelAndAddToCategory(
                pw,
                adminClient,
                channelsPage,
                team.id,
                user.id,
                categoryName,
                channelNames.length,
            ),
        );
    }

    // # Sort alphabetically
    await channelsPage.sidebarLeft.clickSortCategoryMenuItem(categoryName, 'Alphabetically');

    // * Verify channels are sorted alphabetically
    await expectAlphabeticalOrder(channelsPage, categoryName, channelNames.length);

    // # Add another channel
    channelNames.push(
        await createChannelAndAddToCategory(
            pw,
            adminClient,
            channelsPage,
            team.id,
            user.id,
            categoryName,
            channelNames.length,
        ),
    );

    // * Verify channels are still sorted alphabetically
    await expectAlphabeticalOrder(channelsPage, categoryName, channelNames.length);

    // # Sort by recency
    await channelsPage.sidebarLeft.clickSortCategoryMenuItem(categoryName, 'Recent activity');

    // * Verify the channels are in the reverse order that they were created (most recent first)
    await expectChannelOrder(channelsPage, categoryName, [...channelNames].reverse());

    // # Add another channel
    channelNames.push(
        await createChannelAndAddToCategory(
            pw,
            adminClient,
            channelsPage,
            team.id,
            user.id,
            categoryName,
            channelNames.length,
        ),
    );

    // * Verify the channels are still in the reverse order that they were created
    await expectChannelOrder(channelsPage, categoryName, [...channelNames].reverse());

    // # Move the oldest channel of the category to Favorites from its channel menu
    await channelsPage.sidebarLeft.moveChannelToCategory(channelNames[0], 'Favorites');

    // * Verify the channel is now in Favorites
    await expect(channelsPage.sidebarLeft.categoryItem('FAVORITES', channelNames[0])).toBeVisible();
    channelNames.shift();

    // # Sort manually
    await channelsPage.sidebarLeft.clickSortCategoryMenuItem(categoryName, 'Manually');

    // # Add another channel
    channelNames.push(
        await createChannelAndAddToCategory(
            pw,
            adminClient,
            channelsPage,
            team.id,
            user.id,
            categoryName,
            channelNames.length,
        ),
    );

    // * Verify the channel has been placed first in the category
    await expect(channelsPage.sidebarLeft.categoryChannelLinks(categoryName).first()).toHaveAttribute(
        'id',
        `sidebarItem_${channelNames[channelNames.length - 1]}`,
    );
});
