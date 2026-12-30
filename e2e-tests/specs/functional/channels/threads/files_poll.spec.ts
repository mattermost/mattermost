// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {readFileSync} from 'fs';

import {
    downloadPluginBundle,
    expect,
    expectPluginStatus,
    MatterpollPlugin,
    removePluginIfInstalled,
    test,
} from '@mattermost/playwright-lib';

import {postAs} from '../mark_as_unread/helpers';

import {setupCrt} from './crt_helpers';

const matterpollPluginId = 'com.github.matterpoll.matterpoll';
const matterpollPluginUrl =
    'https://github.com/matterpoll/matterpoll/releases/download/v1.10.0/com.github.matterpoll.matterpoll-1.10.0.tar.gz';

/**
 * @objective Verify a poll root post is shown as plain text, with its vote count and end state, in the threads list.
 *
 * @precondition
 * The test runner must be able to download the matterpoll plugin bundle, and the server must allow plugin uploads.
 */
test(
    'MM-T4776 should display poll text without Markdown in the threads list',
    {tag: ['@collapsed_reply_threads', '@plugin']},
    async ({pw}) => {
        const {adminClient, team, user, channel} = await setupCrt(pw, {otherUsers: 0});

        // # Enable plugins, then upload and enable the matterpoll plugin
        await adminClient.patchConfig({PluginSettings: {Enable: true, EnableUploads: true}});
        try {
            const bundlePath = await downloadPluginBundle({url: matterpollPluginUrl});
            await adminClient.uploadPlugin(new File([readFileSync(bundlePath)], 'matterpoll.tar.gz'), true);
            await adminClient.enablePlugin(matterpollPluginId);
            await expectPluginStatus(adminClient, matterpollPluginId, {isInstalled: true, isActive: true});

            const {channelsPage, page, threadsPage} = await pw.testBrowser.login(user);
            const matterpoll = new MatterpollPlugin(page);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Post a poll in the center channel
            const question = 'Do you like https://mattermost.com?';
            await channelsPage.postMessage(`/poll "${question}"`);
            const pollId = await channelsPage.centerView.getLastPostID();
            const poll = await channelsPage.centerView.getPostById(pollId);
            const threadAuthorName = user.nickname || user.username;

            // # Post a reply on the poll to create a thread and follow it
            await postAs(pw, user, channel, 'a reply from the author', pollId);

            // # Vote "Yes" on the poll
            await matterpoll.answer(poll.container, 'Yes').click();

            // # Visit global threads
            await channelsPage.sidebarLeft.goToItem('threads');

            // * Verify the thread item shows the poll text without Markdown and the vote count
            const threadItem = threadsPage.threadItems.last();
            await expect(threadItem).toContainText(`${threadAuthorName}: ${question}`);
            await expect(threadItem).toContainText('Total votes: 1');

            // # Open the thread and go back to the channel
            await threadItem.click();
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # End the poll
            const pollPost = await channelsPage.centerView.getPostById(pollId);
            await matterpoll.endPoll(pollPost.container).click();
            await matterpoll.endConfirmButton.click();

            // # Visit global threads
            await channelsPage.sidebarLeft.goToItem('threads');

            // * Verify the thread item shows the poll text and that the poll has ended
            const endedThreadItem = threadsPage.threadItems.last();
            await expect(endedThreadItem).toContainText(`${threadAuthorName}: ${question}`);
            await expect(endedThreadItem).toContainText('This poll has ended. The results are:');
        } finally {
            await removePluginIfInstalled(adminClient, matterpollPluginId);
        }
    },
);
