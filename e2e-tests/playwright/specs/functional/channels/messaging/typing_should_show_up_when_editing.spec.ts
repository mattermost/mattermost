// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the up arrow opens the latest post for editing and accepts more text immediately.
 */
test(
    'MM-T98 - Typing should show up right away when editing a message using the up arrow',
    {tag: '@messaging'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Post a message and press the up arrow in the empty composer
        await channelsPage.postMessage('test post 1');
        await channelsPage.centerView.postCreate.input.press('ArrowUp');
        const edit = channelsPage.centerView.postEdit;
        await edit.toBeVisible();

        // # Type more text as soon as the editor opens
        await edit.input.pressSequentially(' and test post 2');

        // * Verify the editor contains the original text plus what was just typed
        await expect(edit.input).toHaveValue('test post 1 and test post 2');

        // # Save
        await edit.input.press('Enter');

        // * Verify the saved post keeps the full edited text
        const post = await channelsPage.getLastPost();
        await post.toContainText('test post 1 and test post 2');
        await post.toBeEdited();
    },
);
