// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

const nameTakenError = 'A channel with that URL already exists';

async function createChannelWithName(channelsPage: ChannelsPage, name: string, isPrivate: boolean) {
    const modal = await channelsPage.openNewChannelModal();
    await (isPrivate ? modal.privateTypeButton : modal.publicTypeButton).click();
    await modal.displayNameInput.fill(name);
    await modal.displayNameInput.press('Enter');

    // * Verify the user gets an error saying the channel URL is taken and cannot create the channel
    await expect(modal.container.getByText(nameTakenError)).toBeVisible();
    await expect(modal.createButton).toBeDisabled();

    return modal;
}

async function verifyChannelNameIsTaken(channelsPage: ChannelsPage, channel: Channel) {
    const channelItems = channelsPage.sidebarLeft.container.locator('.SidebarChannel');
    await expect(channelsPage.sidebarLeft.item(channel.name)).toBeVisible();
    const originalCount = await channelItems.count();

    // * Verify a new public channel cannot be created with the existing name
    let modal = await createChannelWithName(channelsPage, channel.name, false);
    await modal.cancel();
    await expect(modal.container).not.toBeVisible();

    // * Verify a new private channel cannot be created with the existing name
    modal = await createChannelWithName(channelsPage, channel.name, true);
    await modal.cancel();
    await expect(modal.container).not.toBeVisible();

    // * Verify the number of channels in the sidebar is unchanged
    await expect(channelItems).toHaveCount(originalCount);
}

/**
 * @objective Verify a channel cannot be created with the name of an existing public channel.
 */
test('MM-T422_1 Channel name already taken for public channel', {tag: '@multi_team'}, async ({pw}) => {
    // # Create a public channel, add the user and log in
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'unique-public',
            displayName: 'unique-public',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify channels cannot be created with the existing public channel name
    await verifyChannelNameIsTaken(channelsPage, channel);
});

/**
 * @objective Verify a channel cannot be created with the name of an existing private channel.
 */
test('MM-T422_2 Channel name already taken for private channel', {tag: '@multi_team'}, async ({pw}) => {
    // # Create a private channel, add the user and log in
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'unique-private',
            displayName: 'unique-private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * Verify channels cannot be created with the existing private channel name
    await verifyChannelNameIsTaken(channelsPage, channel);
});

/**
 * @objective Verify the "name already taken" error is cleared and creating is enabled again once the channel name is changed.
 */
test(
    'Channel name already taken for public channel and changed allows to create',
    {tag: '@multi_team'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'other-public',
                displayName: 'other-public',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Try to create a public channel with the existing channel name
        const modal = await createChannelWithName(channelsPage, channel.name, false);

        // # Change the channel name by appending to it
        await modal.displayNameInput.pressSequentially('1');

        // * Verify the error is removed and the Create channel button is enabled
        await expect(modal.container.getByText(nameTakenError)).not.toBeVisible();
        await expect(modal.createButton).toBeEnabled();

        // # Cancel the modal
        await modal.cancel();
        await expect(modal.container).not.toBeVisible();
    },
);
