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
    const {channelsPage, threadsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    const threadsItem = channelsPage.sidebarLeft.threadsLink;

    // # Set CRT to off
    await setCollapsedReplyThreads(channelsPage, 'Off');

    // * Verify the Threads item is not in the sidebar
    await expect(threadsItem).toHaveCount(0);

    // # Set CRT to on
    await setCollapsedReplyThreads(channelsPage, 'On');

    // * Verify the Threads item is in the sidebar
    await expect(threadsItem).toBeVisible();

    // # Visit global threads
    await threadsPage.goto(team.name);

    // * Verify the "No followed threads yet" title is shown
    await expect(threadsPage.noResultsTitle).toHaveText('No followed threads yet');
});

async function setCollapsedReplyThreads(channelsPage: ChannelsPage, value: 'On' | 'Off') {
    const settingsModal = await channelsPage.openSettings();
    const displaySettings = await settingsModal.openDisplayTab();
    await displaySettings.sectionEditButton('collapsed_reply_threads').click();
    await displaySettings.exactRadio(value).check();
    await displaySettings.saveButton.click();
    await expect(displaySettings.sectionDescription('collapsed_reply_threads')).toHaveText(value);
    await settingsModal.closeButton.click();
}
