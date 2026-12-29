// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {
    categoryHeaderRow,
    clickCategoryMenuItem,
    createCategoryFromSidebarMenu,
    expectChannelMuted,
    moveChannelToCategory,
} from './sidebar_helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post any message
    await channelsPage.postMessage('hello');

    return {adminClient, team, user, channelsPage};
}

/**
 * @objective Verify muting and unmuting a category mutes and unmutes its header and channels.
 */
test('MM-T3488 category headers should be muted and unmuted correctly', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // * Verify the Channels category and its channels start unmuted
    await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).toBeVisible();
    await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).not.toHaveClass(/muted/);
    await expectChannelMuted(channelsPage, 'town-square', false);
    await expectChannelMuted(channelsPage, 'off-topic', false);

    // # Mute the category
    await clickCategoryMenuItem(channelsPage, {
        headerName: 'CHANNELS',
        itemName: 'Mute Category',
        menuButtonName: 'Channels',
    });

    // * Verify the category has been muted
    await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).toHaveClass(/muted/);
    await expectChannelMuted(channelsPage, 'town-square', true);
    await expectChannelMuted(channelsPage, 'off-topic', true);

    // # Unmute the category
    await clickCategoryMenuItem(channelsPage, {
        headerName: 'CHANNELS',
        itemName: 'Unmute Category',
        menuButtonName: 'Channels',
    });

    // * Verify the category is no longer muted
    await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).not.toHaveClass(/muted/);
    await expectChannelMuted(channelsPage, 'town-square', false);
    await expectChannelMuted(channelsPage, 'off-topic', false);
});

/**
 * @objective Verify moving a channel into a muted category mutes it and moving it out unmutes it.
 */
test('MM-T3489_1 moving a channel into a muted category should mute it', {tag: '@channel_sidebar'}, async ({pw}) => {
    const {channelsPage} = await setup(pw);

    // # Create a new category and mute it
    const categoryName = await createCategoryFromSidebarMenu(pw, channelsPage);
    await clickCategoryMenuItem(channelsPage, {
        headerName: categoryName,
        itemName: 'Mute Category',
    });

    // * Verify Town Square starts unmuted and the new category is muted
    await expectChannelMuted(channelsPage, 'town-square', false);
    await expect(categoryHeaderRow(channelsPage, categoryName)).toHaveClass(/muted/);

    // # Move Town Square into the custom category
    await moveChannelToCategory(channelsPage, 'town-square', categoryName);

    // * Verify Town Square is now muted
    await expectChannelMuted(channelsPage, 'town-square', true);

    // # Move Town Square back to Channels
    await moveChannelToCategory(channelsPage, 'town-square', 'Channels');

    // * Verify Town Square is now unmuted
    await expectChannelMuted(channelsPage, 'town-square', false);
});

/**
 * @objective Verify being added to a new channel does not mute it, even if the Channels category is muted.
 */
test(
    'MM-T3489_2 being added to a new channel should not mute it, even if the Channels category is muted',
    {tag: '@channel_sidebar'},
    async ({pw}) => {
        const {adminClient, team, user, channelsPage} = await setup(pw);

        // * Verify the Channels category starts unmuted
        await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).not.toHaveClass(/muted/);

        // # Mute Channels
        await clickCategoryMenuItem(channelsPage, {
            headerName: 'CHANNELS',
            itemName: 'Mute Category',
            menuButtonName: 'Channels',
        });
        await expect(categoryHeaderRow(channelsPage, 'CHANNELS')).toHaveClass(/muted/);

        // # Have another user create a channel and then invite the user to it
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `channel${pw.random.id()}`,
                displayName: 'New channel',
                type: 'O',
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        // * Verify the new channel appears in the sidebar and is unmuted
        await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
        await expectChannelMuted(channelsPage, channel.name, false);
    },
);
