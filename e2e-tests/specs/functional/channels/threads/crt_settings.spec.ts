// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {setupCrt} from './crt_helpers';

/**
 * @objective Verify Collapsed Reply Threads can be toggled on and off from Display settings and the Threads view
 * follows the setting.
 */
test('MM-T4140 should be able to toggle CRT on/off', {tag: '@collapsed_reply_threads'}, async ({pw}) => {
    const {adminClient, team, user, channel} = await setupCrt(pw, {otherUsers: 0});

    // # Let each user choose whether Collapsed Reply Threads are on (CollapsedThreads is reset before each test)
    await adminClient.patchConfig({
        ServiceSettings: {ThreadAutoFollow: true, CollapsedThreads: CollapsedThreads.DEFAULT_OFF},
    });

    // # Log in and visit the channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    const threadsItem = channelsPage.sidebarLeft.container.locator('#sidebarItem_threads');

    // # Set CRT to off
    await setCollapsedReplyThreads(channelsPage, 'Off');

    // * Verify the Threads item is not in the sidebar
    await expect(threadsItem).toHaveCount(0);

    // # Set CRT to on
    await setCollapsedReplyThreads(channelsPage, 'On');

    // * Verify the Threads item is in the sidebar
    await expect(threadsItem).toBeVisible();

    // # Visit global threads
    await page.goto(`/${team.name}/threads`);

    // * Verify the "No followed threads yet" title is shown
    await expect(page.getByTestId('no-results-title')).toHaveText('No followed threads yet');
});

async function setCollapsedReplyThreads(channelsPage: ChannelsPage, value: 'On' | 'Off') {
    const settingsModal = await channelsPage.openSettings();
    const displaySettings = await settingsModal.openDisplayTab();
    await displaySettings.container.locator('#collapsed_reply_threadsEdit').click();
    await displaySettings.container.getByRole('radio', {name: value, exact: true}).check();
    await displaySettings.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(displaySettings.container.locator('#collapsed_reply_threadsDesc')).toHaveText(value);
    await settingsModal.closeButton.click();
}
