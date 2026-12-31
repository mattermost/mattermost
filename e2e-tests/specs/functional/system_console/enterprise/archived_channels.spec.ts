// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended, type: 'O' | 'P' = 'O') {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team} = await pw.initSetup();

    // Prefix the name so the archived channel sorts to the first page of the channels list
    const suffix = pw.random.id();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `000-archive-${suffix}`,
            displayName: `000 Archive Test ${suffix}`,
            type,
        }),
    );
    await adminClient.deleteChannel(channel.id);

    const {systemConsolePage} = await pw.testBrowser.login(adminUser!);
    return {
        adminClient,
        channel,
        channelsList: systemConsolePage.channelsList,
        channelDetail: systemConsolePage.channelDetail,
    };
}

test.describe('Archived channels', () => {
    /**
     * @objective Verify archived channels are listed in the channels list view with the archive icon.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('are present in the channels list view', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {channel, channelsList} = await setup(pw);

        // # Go to the channels list view
        await channelsList.goto();

        // * The archived channel is visible
        await expect(channelsList.channelName(channel.display_name)).toBeVisible();

        // * The archive icon is displayed
        await expect(channelsList.archiveIcon(channel.name)).toBeVisible();
    });

    /**
     * @objective Verify archived channels appear in the search results of the channels list view.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'appear in the search results of the channels list view',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {channel, channelsList} = await setup(pw);

            // # Go to the channels list view and search for the archived channel
            await channelsList.goto();
            await channelsList.search(channel.display_name);

            // * The archived channel is in the results
            await expect(channelsList.channelName(channel.display_name)).toBeVisible();
        },
    );

    /**
     * @objective Verify an archived channel's details view shows an Unarchive button and a limited set of other UI elements.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'display an unarchive button and a limited set of other UI elements',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {channel, channelDetail} = await setup(pw);

            // # Go to the channel details view
            await channelDetail.goto(channel.id);

            // * The Unarchive Channel button is visible and enabled
            await expect(channelDetail.unarchiveButton).toBeEnabled();

            // * Only one widget is visible
            await expect(channelDetail.adminPanels).toHaveCount(1);
        },
    );

    /**
     * @objective Verify an archived channel can be unarchived from the System Console.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('can be unarchived', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, channel, channelsList, channelDetail} = await setup(pw);

        // # Go to the channel details view and click Unarchive Channel
        await channelDetail.goto(channel.id);
        await channelDetail.unarchiveButton.click();

        // * The Archive Channel button is visible
        await expect(channelDetail.archiveButton).toBeVisible();

        // * The other widgets appear
        await expect(channelDetail.adminPanels).toHaveCount(5);

        // # Save and wait for the redirect
        await channelDetail.saveButton.click();
        await expect(channelsList.dataGrid).toBeVisible();

        // * The channel is unarchived according to the API
        await expect.poll(async () => (await adminClient.getChannel(channel.id)).delete_at).toBe(0);
    });

    /**
     * @objective Verify archived public channels show the archive icon in the channels list.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'display archive icon for public archived channels in channel list',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {channel, channelsList} = await setup(pw, 'O');

            // # Go to the channels list view
            await channelsList.goto();

            // * The archived public channel is visible with the archive icon
            await expect(channelsList.channelName(channel.display_name)).toBeVisible();
            await expect(channelsList.archiveIcon(channel.name)).toBeVisible();
        },
    );

    /**
     * @objective Verify archived private channels show the archive icon in the channels list.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'display archive-lock icon for private archived channels in channel list',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {channel, channelsList} = await setup(pw, 'P');

            // # Go to the channels list view
            await channelsList.goto();

            // * The archived private channel is visible with the archive icon
            await expect(channelsList.channelName(channel.display_name)).toBeVisible();
            await expect(channelsList.archiveIcon(channel.name)).toBeVisible();
        },
    );
});
