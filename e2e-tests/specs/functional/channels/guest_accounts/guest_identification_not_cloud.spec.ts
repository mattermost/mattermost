// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createChannelWithGuest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * @objective Verify deactivating the only guest of a channel removes the "Channel has guests" message from the channel header.
 */
test(
    'MM-T1419 Deactivating a Guest removes "Channel has guests" message from channel header',
    {tag: '@guest_account'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminClient, team, user} = await pw.initSetup();
        await setGuestConfig(adminClient);
        const {channel, guest} = await createChannelWithGuest(pw, adminClient, team, [user.id]);

        // # Log in as a regular user and visit the channel with the guest
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * The header shows 'Channel has guests'
        const guestHeader = channelsPage.page.locator('#channelHeaderDescription').getByText('Channel has guests');
        await expect(guestHeader).toBeVisible();

        // # Deactivate the guest
        await adminClient.updateUserActive(guest.id, false);

        // # Switch channels away and back to reload the header
        await channelsPage.sidebarLeft.goToItem('town-square');
        await channelsPage.sidebarLeft.goToItem(channel.name);

        // * 'Channel has guests' is removed from the header
        await expect(channelsPage.page.locator('#channelHeaderDescription')).toBeVisible();
        await expect(guestHeader).toHaveCount(0);
    },
);
