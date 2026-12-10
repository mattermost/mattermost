// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a file-only draft, with no message text, shows a draft pencil after switching channels.
 */
test('MM-T129 Message Draft Pencil Icon - No text, only file attachment', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const origin = await adminClient.createPublicChannel(team.id, `File draft ${pw.random.id()}`);
    const destination = await adminClient.createPublicChannel(team.id, `Other ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, origin.id);
    await adminClient.addToChannel(user.id, destination.id);
    const fileName = 'mattermost-icon_128x128.png';

    // # Open the origin channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, origin.name);
    await channelsPage.toBeVisible();

    // * Verify the origin channel has no draft pencil yet
    await expect(channelsPage.sidebarLeft.draftIcon(origin.name)).toHaveCount(0);

    // # Attach a file and do not send it
    const fileInput = channelsPage.centerView.postCreate.container.locator('input[type="file"]');
    await fileInput.setInputFiles(path.join(assetPath, fileName));
    await channelsPage.centerView.postCreate.waitUntilFilePreviewContains([fileName]);

    // # Switch to the other channel without sending the attachment
    await channelsPage.sidebarLeft.goToItem(destination.name);
    await channelsPage.centerView.header.toHaveTitle(destination.display_name);

    // * Verify the origin channel shows a draft pencil
    await channelsPage.centerView.postCreate.input.hover();
    await expect(channelsPage.sidebarLeft.draftIcon(origin.name)).toBeVisible();
});
