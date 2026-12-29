// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the "Jump to New Messages" toast appears when messages arrive while the user is scrolled up, and jumping to the new messages dismisses it.
 */
test(
    'MM-T562 New message bar - Message posted while scrolled up in same channel',
    {tag: '@notifications'},
    async ({pw}) => {
        const {adminClient, team, userClient} = await pw.initSetup();
        const viewer = await pw.createNewUserProfile(adminClient, {prefix: 'viewer'});
        await adminClient.addToTeam(team.id, viewer.id);
        const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');

        // # Another user posts 30 multi-line messages in off-topic, so the channel is taller than the window
        for (let i = 0; i < 30; i++) {
            await userClient.createPost({
                channel_id: offTopic.id,
                message: `${i} ${pw.random.id()}\n\nsecond line\n\nthird line`,
            });
        }

        // # The viewer opens off-topic and scrolls to the top of the channel
        const {channelsPage} = await pw.testBrowser.login(viewer);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const postList = channelsPage.centerView.container.locator('.post-list__dynamic');
        await expect(async () => {
            await postList.evaluate((element: HTMLElement) => element.scrollTo({top: 0}));
            expect(await postList.evaluate((element: HTMLElement) => element.scrollTop)).toBe(0);
        }).toPass();

        // # The other user posts two new messages
        await userClient.createPost({channel_id: offTopic.id, message: 'Random Message'});
        await userClient.createPost({channel_id: offTopic.id, message: 'Last Message'});

        // * The last message is not in view and the new message bar is shown
        const lastMessage = channelsPage.centerView.container.getByText('Last Message', {exact: true});
        await expect(lastMessage).not.toBeInViewport();
        await channelsPage.centerView.toast.toBeVisible();

        // # Click on the "Jump to New Messages" toast
        await channelsPage.centerView.toast.container.click();

        // * The last message is now in view and the toast is gone
        await expect(lastMessage).toBeInViewport();
        await channelsPage.centerView.toast.notToBeVisible();
    },
);
