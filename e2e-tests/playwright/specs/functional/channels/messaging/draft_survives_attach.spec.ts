// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify opening the attach-files chooser leaves an unsent draft in the composer.
 */
test('M17448 does not post a draft when opening attach files', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const draft = `Draft message ${pw.random.id()}`;

    // # Type a draft
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.writeMessage(draft);

    // # Open Attach files and dismiss the chooser without selecting a file
    const fileChooser = page.waitForEvent('filechooser');
    await channelsPage.centerView.postCreate.openPlusMenu();
    await channelsPage.centerView.postCreate.attachFilesItem.click();
    await (await fileChooser).setFiles([]);

    // * The draft is still in the composer and was not posted
    await expect(channelsPage.centerView.postCreate.input).toHaveValue(draft);
    await expect(channelsPage.centerView.container.getByTestId('postView').filter({hasText: draft})).toHaveCount(0);
});
