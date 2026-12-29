// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the new message bar does not appear when the user posts a reply from the right-hand side while scrolled up in the channel.
 */
test(
    'MM-T564 New message bar - Own user posts a reply while scrolled up in a channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, userClient} = await pw.initSetup();

        // # Show replies in the center channel
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        const viewer = await pw.createNewUserProfile(adminClient, {prefix: 'viewer'});
        await adminClient.addToTeam(team.id, viewer.id);
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Another user posts 30 messages in off-topic
        for (let i = 0; i < 30; i++) {
            await userClient.createPost({channel_id: offTopic.id, message: `${i} ${pw.random.id()}`});
        }

        const {channelsPage} = await pw.testBrowser.login(viewer);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the reply thread of the last message
        const lastPost = await channelsPage.getLastPost();
        await lastPost.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // # Scroll to the top of the channel
        await channelsPage.centerView.container
            .locator('.post-list__dynamic')
            .evaluate((element: HTMLElement) => element.scrollTo({top: 0}));

        // # Post a reply in the right-hand side
        const message = 'This is a test message';
        await channelsPage.sidebarRight.postMessage(message);
        await channelsPage.sidebarRight.toContainText(message);

        // * The new message bar is not visible
        await channelsPage.centerView.toast.notToBeVisible();

        // * The message is posted in off-topic
        await channelsPage.centerView.waitUntilLastPostContains(message);
    },
);
