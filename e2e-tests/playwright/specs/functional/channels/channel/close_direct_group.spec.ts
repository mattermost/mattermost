// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify Close Direct Message from the channel menu leaves the conversation and returns to Town Square.
 */
test('Close direct messages through channel header dropdown menu', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, dm.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(dm.display_name);

    // # Close the direct message from the channel menu
    await channelsPage.closeGroupMessage();

    // * Town Square is showing and the conversation is gone from the sidebar
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await expect(channelsPage.sidebarLeft.container.locator(`#sidebarItem_${dm.name}`)).not.toBeVisible();
});

/**
 * @objective Verify Close Group Message from the channel menu leaves the conversation and returns to Town Square.
 */
test('Close group messages through channel header dropdown menu', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('aaa'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('bbb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const displayName = [otherA.username, otherB.username]
        .sort((a, b) => a.localeCompare(b, 'en', {numeric: true}))
        .join(', ');

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, gm.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(displayName);

    // # Close the group message from the channel menu
    await channelsPage.closeGroupMessage();

    // * Town Square is showing and the conversation is gone from the sidebar
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await expect(channelsPage.sidebarLeft.container.locator(`#sidebarItem_${gm.name}`)).not.toBeVisible();
});
