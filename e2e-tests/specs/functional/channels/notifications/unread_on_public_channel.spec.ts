// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the new message bar reports a reply posted by another user while the user is scrolled up in the channel.
 */
test(
    'MM-T563 New message bar - Reply posted while scrolled up in same channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, user, userClient} = await pw.initSetup();

        // # Show replies in the center channel
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        const [otherUser] = await adminClient.createUsers(team.id, 1, 'replier');
        const {client: otherClient} = await pw.makeClient(otherUser);
        const channel = await adminClient.createPublicChannel(team.id, 'Channel Test');
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(otherUser.id, channel.id);

        // # Post a page of multi-line messages so the channel is taller than the window and can be scrolled up
        let lastPostId = '';
        for (let i = 0; i < 40; i++) {
            ({id: lastPostId} = await userClient.createPost({
                channel_id: channel.id,
                message: `test${i}\n\nsecond line\n\nthird line`,
            }));
        }

        // # The user opens the channel and scrolls up
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.waitUntilLastPostContains('test39');
        const postList = channelsPage.centerView.container.locator('.post-list__dynamic');
        await expect(async () => {
            await postList.evaluate((element: HTMLElement) => element.scrollTo({top: 0}));
            expect(await postList.evaluate((element: HTMLElement) => element.scrollTop)).toBe(0);
        }).toPass();

        // # Another user replies to the last post
        await otherClient.createPost({
            channel_id: channel.id,
            root_id: lastPostId,
            message: 'A reply to an older post',
        });

        // * The toast is visible with the correct message
        await channelsPage.centerView.toast.toBeVisible();
        await channelsPage.centerView.toast.toContainText('1 new message');
    },
);
