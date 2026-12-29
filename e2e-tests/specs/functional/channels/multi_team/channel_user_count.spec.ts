// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the channel member count in the header updates when a user is added to the channel.
 */
test('MM-T481 User count is updated if user automatically joins channel', {tag: '@multi_team'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * Verify the channel user count displays 2 (system admin + main user)
    const memberCount = channelsPage.page.locator('#channelMemberCountText');
    await expect(memberCount).toBeVisible();
    await expect(memberCount).toHaveText('2');

    // # Create another user, add them to the team and to the 'off-topic' channel
    const [secondUser] = await adminClient.createUsers(team.id, 1, 'second');
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(secondUser.id, offTopic.id);

    // * Verify the channel user count now displays 3
    await expect(memberCount).toHaveText('3');
});
