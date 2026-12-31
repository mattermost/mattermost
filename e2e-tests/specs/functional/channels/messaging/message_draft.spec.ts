// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify typing an unsent message shows a draft pencil on that channel after switching away.
 */
test('MM-T130 Message Draft Pencil Icon- Text', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Off-Topic
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * Verify Off-Topic has no draft pencil before a draft exists
    await expect(channelsPage.sidebarLeft.draftIcon('off-topic')).toHaveCount(0);

    // # Type a draft and switch to Town Square without sending it
    await channelsPage.centerView.postCreate.writeMessage('comm');
    await channelsPage.sidebarLeft.goToItem('town-square');

    // * Verify Town Square is open and Off-Topic shows a draft pencil
    await channelsPage.centerView.header.toHaveTitle('Town Square');
    await channelsPage.centerView.postCreate.input.hover();
    await expect(channelsPage.sidebarLeft.draftIcon('off-topic')).toBeVisible();
});
