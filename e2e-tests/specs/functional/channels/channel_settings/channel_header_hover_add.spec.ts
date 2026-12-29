// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

async function addHeaderFromHoverAndVerify(pw: PlaywrightExtended, channelsPage: ChannelsPage) {
    const headerText = `test description ${pw.random.id()}`;
    await channelsPage.toBeVisible();

    // # Hover the channel header and click the add-header affordance
    await channelsPage.centerView.header.openAddChannelHeader();

    // # Enter a channel header in the Edit Header modal and save
    await channelsPage.editChannelHeaderModal.toBeVisible();
    await channelsPage.editChannelHeaderModal.setHeader(headerText);

    // * The new header is shown
    const header = channelsPage.centerView.header.getHeaderText(headerText);
    await expect(header).toBeVisible();

    // # Click the header
    await header.click();

    // * Clicking it does not open the edit modal again
    await expect(channelsPage.editChannelHeaderModal.container).not.toBeVisible();
}

/**
 * @objective Verify a hover affordance to add a channel header exists (when none is set) for public, private, direct
 * and group message channels.
 */
test(
    'MM-T1808 Hover effect exists to add a channel description / header (when not already present)',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {adminClient, adminUser, team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(adminUser);

        // # Create a public and a private channel, and add the admin
        for (const type of ['O', 'P'] as const) {
            const channel = await adminClient.createChannel(
                pw.random.channel({teamId: team.id, name: 'chan', displayName: 'chan', type, unique: true}),
            );
            await adminClient.addToChannel(adminUser.id, channel.id);

            // # Go to the channel
            await channelsPage.goto(team.name, channel.name);

            // * The header can be added by hovering the header (public and private channels)
            await addHeaderFromHoverAndVerify(pw, channelsPage);
        }

        // # Create a DM between the admin and the user and go to it
        await adminClient.createDirectChannel([adminUser.id, user.id]);
        await channelsPage.goto(team.name, `@${user.username}`);

        // * The header can be added by hovering the header (DM)
        await addHeaderFromHoverAndVerify(pw, channelsPage);

        // # Create a GM with the admin, the user and a third user, and go to it
        const [user2] = await adminClient.createUsers(team.id, 1);
        const gm = await adminClient.createGroupChannel([user2.id, user.id, adminUser.id]);
        await channelsPage.gotoMessage(team.name, gm.name);

        // * The header can be added by hovering the header (GM)
        await addHeaderFromHoverAndVerify(pw, channelsPage);
    },
);
