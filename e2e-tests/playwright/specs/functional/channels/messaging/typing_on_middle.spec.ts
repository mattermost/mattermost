// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {duration, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify typing in the middle of the message box leaves the cursor there instead of jumping to the end.
 */
test(
    'MM-T96 Trying to type in middle of text should not send the cursor to end of textbox',
    {tag: '@messaging'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Type two characters, move left, and insert another character
        const box = channelsPage.centerView.postCreate.input;
        await box.click();
        await box.pressSequentially('aa');
        await box.press('ArrowLeft');
        await box.press('b');

        // # Wait, then type once more where the cursor was left
        await pw.wait(duration.four_sec);
        await pw.wait(duration.one_sec);
        await box.press('c');

        // * Verify the text is abca, with the last character inserted beside the previous one
        await expect(box).toHaveValue('abca');
    },
);
