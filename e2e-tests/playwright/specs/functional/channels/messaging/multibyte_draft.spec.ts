// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a post made only of multibyte characters is sent and does not linger as a draft.
 */
test('MM-T1667 A post of only multibyte characters does not stay as a draft', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Multibyte Draft');
    await adminClient.addToChannel(user.id, channel.id);

    // # Post a message that is only multibyte characters
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('휴');

    // * Verify the message was posted
    await (await channelsPage.getLastPost()).toContainText('휴');

    // # Switch to Town Square
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * Verify the channel has no draft icon
    await expect(channelsPage.sidebarLeft.draftIcon(channel.name)).toHaveCount(0);

    // # Return to the channel
    await channelsPage.sidebarLeft.goToItem(channel.name);

    // * Verify the composer is empty
    await expect(channelsPage.centerView.postCreate.input).toHaveValue('');
});
