// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the mobile send button posts the draft and does not open the file attachment modal.
 */
test(
    'MM-T73 Mobile view: Clicking on airplane icon does not open file attachment modal but sends the message',
    {tag: '@messaging'},
    async ({pw}) => {
        const {user, team} = await pw.initSetup();
        const message = 'Lorem ipsum dolor sit amet, consectetur adipiscing elit. ';

        // # Open Off-Topic at a phone size and type a message
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 375, height: 667});
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postCreate.writeMessage(message);

        // # Send with the mobile send button
        await channelsPage.centerView.postCreate.sendMessageButton.click();

        // * The message is posted and no attachment popup opens
        const post = await channelsPage.getLastPost();
        await expect(post.container.locator('.post-message__text')).toHaveText(message);
        await expect(page.locator('.a11y__popup')).toHaveCount(0);
        await expect(page.locator('.file-preview-modal.modal')).toHaveCount(0);
    },
);
