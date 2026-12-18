// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';

import {expect, test} from '@mattermost/playwright-lib';

async function elementPostId(container: {getAttribute: (name: string) => Promise<string | null>}) {
    let id = '';
    await expect
        .poll(async () => {
            const raw = (await container.getAttribute('id')) ?? '';
            id = raw.slice(raw.indexOf('_') + 1);
            return /^[a-z0-9]{26}$/.test(id);
        })
        .toBe(true);
    return id;
}

/**
 * @objective Verify a reply in an existing group message is shown to the author and to another participant.
 */
test('MM-T470 Reply in existing GM', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const otherA = await pw.createNewUserProfile(adminClient, {prefix: 'otherA'});
    const otherB = await pw.createNewUserProfile(adminClient, {prefix: 'otherB'});
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const {client: otherClient} = await pw.makeClient(otherA);
    const patched = await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

    try {
        const groupChannel = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
        const rootMessage = `gm-root-${pw.random.id()}`;
        const replyMessage = `A reply ${pw.random.id()}`;

        // # Post a group-message root as another participant
        const root = await otherClient.createPost({channel_id: groupChannel.id, message: rootMessage});

        // # Open the group message and reply
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.gotoMessage(team.name, groupChannel.name);
        await channelsPage.toBeVisible();
        const rootPost = await channelsPage.centerView.getPostById(root.id);
        await rootPost.reply();
        await channelsPage.sidebarRight.toBeVisible();
        await expect(channelsPage.sidebarRight.container.locator(`#rhsPostMessageText_${root.id}`)).toHaveText(
            rootMessage,
        );
        await channelsPage.sidebarRight.postMessage(replyMessage);
        const rhsReply = await channelsPage.sidebarRight.getLastPost();

        // * Verify the reply is in the RHS and in the center
        await rhsReply.toContainText(replyMessage);
        const replyId = await elementPostId(rhsReply.container);
        await (await channelsPage.centerView.getPostById(replyId)).toContainText(replyMessage);

        // # Open the group message as the participant who wrote the root
        const member = await pw.testBrowser.login(otherA);
        await member.channelsPage.gotoMessage(team.name, groupChannel.name);
        await member.channelsPage.toBeVisible();

        // * Verify that participant sees the reply
        await (await member.channelsPage.centerView.getPostById(replyId)).toContainText(replyMessage);
    } finally {
        await patched.restore();
    }
});
