// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

async function hoverSidebarItem(channelsPage: ChannelsPage, slug: string) {
    const item = channelsPage.sidebarLeft.container.locator(`#sidebarItem_${slug}`);
    await item.hover();
    return item;
}

async function expectTooltip(channelsPage: ChannelsPage, channel: Channel, shown: boolean) {
    await hoverSidebarItem(channelsPage, channel.name);
    const tooltip = channelsPage.page.getByRole('tooltip');
    if (shown) {
        await expect(tooltip).toBeVisible();
        await expect(tooltip).toHaveText(channel.display_name);
    } else {
        await expect(tooltip).not.toBeVisible();
    }
    await channelsPage.centerView.header.title.hover();
}

/**
 * @objective Verify a long public channel name shows a tooltip on sidebar hover.
 */
test('Should show tooltip on hover - open/public channel with long name', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'long-public',
            displayName: 'Public channel with a long name that does not fit',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Hover the long public channel
    await expectTooltip(channelsPage, channel, true);
});

/**
 * @objective Verify a long private channel name shows a tooltip on sidebar hover.
 */
test('Should show tooltip on hover - private channel with long name', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'long-private',
            displayName: 'Private channel with a long name that does not fit',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Hover the long private channel
    await expectTooltip(channelsPage, channel, true);
});

/**
 * @objective Verify a short public channel name does not show a tooltip on sidebar hover.
 */
test('Should not show tooltip on hover - open/public channel with short name', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const id = pw.random.id().slice(0, 4);
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `pub-${id}`, displayName: 'Public', type: 'O', unique: false}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Hover the short public channel
    await expectTooltip(channelsPage, channel, false);
});

/**
 * @objective Verify a short private channel name does not show a tooltip on sidebar hover.
 */
test('Should not show tooltip on hover - private channel with short name', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const id = pw.random.id().slice(0, 4);
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: `priv-${id}`, displayName: 'Private', type: 'P', unique: false}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Hover the short private channel
    await expectTooltip(channelsPage, channel, false);
});

/**
 * @objective Verify hovering a direct message with a long username shows a tooltip.
 */
test('Should show tooltip on hover - user with a long username', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const longUser = await pw.createNewUserProfile(adminClient, {prefix: 'thisisareallylongusernamethatoverflows'});
    await adminClient.addToTeam(team.id, longUser.id);
    const dm = await userClient.createDirectChannel([user.id, longUser.id]);
    await userClient.createPost({channel_id: dm.id, message: 'hello'});

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${longUser.username}`);
    await channelsPage.toBeVisible();

    // # Hover the direct message in the sidebar
    await hoverSidebarItem(channelsPage, dm.name);

    // * A tooltip is shown
    await expect(channelsPage.page.getByRole('tooltip')).toBeVisible();
});
