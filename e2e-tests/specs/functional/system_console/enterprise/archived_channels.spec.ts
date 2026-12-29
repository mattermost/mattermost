// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

const CHANNELS_URL = '/admin_console/user_management/channels';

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

    const {page} = await pw.testBrowser.login(adminUser!);
    return {adminClient, channel, page};
}

test.describe('Archived channels', () => {
    /**
     * @objective Verify archived channels are listed in the channels list view with the archive icon.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('are present in the channels list view', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {channel, page} = await setup(pw);

        // # Go to the channels list view
        await page.goto(CHANNELS_URL);

        // * The archived channel is visible
        await expect(page.getByText(channel.display_name, {exact: true})).toBeVisible();

        // * The archive icon is displayed
        await expect(page.getByTestId(`${channel.name}-archive-icon`)).toBeVisible();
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
            const {channel, page} = await setup(pw);

            // # Go to the channels list view and search for the archived channel
            await page.goto(CHANNELS_URL);
            await page.getByTestId('searchInput').fill(channel.display_name);
            await page.getByTestId('searchInput').press('Enter');

            // * The archived channel is in the results
            await expect(page.getByText(channel.display_name, {exact: true})).toBeVisible();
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
            const {channel, page} = await setup(pw);

            // # Go to the channel details view
            await page.goto(`${CHANNELS_URL}/${channel.id}`);

            // * The Unarchive Channel button is visible and enabled
            await expect(page.getByRole('button', {name: 'Unarchive Channel'})).toBeEnabled();

            // * Only one widget is visible
            await expect(page.locator('.AdminPanel')).toHaveCount(1);
        },
    );

    /**
     * @objective Verify an archived channel can be unarchived from the System Console.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('can be unarchived', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, channel, page} = await setup(pw);

        // # Go to the channel details view and click Unarchive Channel
        await page.goto(`${CHANNELS_URL}/${channel.id}`);
        await page.getByRole('button', {name: 'Unarchive Channel'}).click();

        // * The Archive Channel button is visible
        await expect(page.getByRole('button', {name: 'Archive Channel'})).toBeVisible();

        // * The other widgets appear
        await expect(page.locator('.AdminPanel')).toHaveCount(5);

        // # Save and wait for the redirect
        await page.getByTestId('saveSetting').click();
        await expect(page.locator('.DataGrid').first()).toBeVisible();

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
            const {channel, page} = await setup(pw, 'O');

            // # Go to the channels list view
            await page.goto(CHANNELS_URL);

            // * The archived public channel is visible with the archive icon
            await expect(page.getByText(channel.display_name, {exact: true})).toBeVisible();
            await expect(page.getByTestId(`${channel.name}-archive-icon`)).toBeVisible();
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
            const {channel, page} = await setup(pw, 'P');

            // # Go to the channels list view
            await page.goto(CHANNELS_URL);

            // * The archived private channel is visible with the archive icon
            await expect(page.getByText(channel.display_name, {exact: true})).toBeVisible();
            await expect(page.getByTestId(`${channel.name}-archive-icon`)).toBeVisible();
        },
    );
});
