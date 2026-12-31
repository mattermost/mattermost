// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createTeamUsers, expectLastPostText, gotoChannelAs} from './helpers';

/**
 * @objective Verify /groupmsg creates or opens a group message with the listed users, in regular and irregular
 * username formats, with and without a message.
 */
test('MM-T664 /groupmsg initial tests', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const group = await createTeamUsers(pw, adminClient, team, 8);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const header = channelsPage.centerView.header.container;

    const expectHeaderHas = async (usernames: string[]) => {
        for (const username of usernames) {
            await expect(header).toContainText(username);
        }
    };

    const usernames1 = group.slice(0, 4).map((u) => u.username);
    const formats1 = [
        `@${usernames1[0]},@${usernames1[1]},@${usernames1[2]},@${usernames1[3]}`,
        `${usernames1[0]}, @${usernames1[1]} , ${usernames1[2]} , @${usernames1[3]}`,
    ];

    for (const users of formats1) {
        const message = pw.random.id();

        // # Use /groupmsg to send a group message
        await channelsPage.centerView.postMessage(`/groupmsg ${users} ${message}`);

        // * It redirects to the GM channel with the new message posted
        await expectHeaderHas(usernames1);
        await expectLastPostText(channelsPage, message);
        await channelsPage.sidebarLeft.goToItem('off-topic');

        // # Use /groupmsg with the users only
        await channelsPage.centerView.postMessage(`/groupmsg ${users} `);

        // * It redirects to the existing GM without posting a new message
        await expectHeaderHas(usernames1);
        await expectLastPostText(channelsPage, message);
        await channelsPage.sidebarLeft.goToItem('off-topic');
    }

    const usernames2 = group.slice(1, 5).map((u) => u.username);
    const formats2 = [
        `@${usernames2[0]}, @${usernames2[1]}, @${usernames2[2]}, @${usernames2[3]}`,
        `${usernames2[0]}, @${usernames2[1]} , ${usernames2[2]} , @${usernames2[3]}`,
    ];

    for (const users of formats2) {
        // # Use /groupmsg to create a GM with no message
        await channelsPage.centerView.postMessage(`/groupmsg ${users} `);

        // * The channel header contains each group member
        await expectHeaderHas(usernames2);
    }
});

/**
 * @objective Verify /groupmsg with users only and no message opens the group message.
 */
test('MM-T665 /groupmsg with users only and without message', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const group = await createTeamUsers(pw, adminClient, team, 3);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Use /groupmsg with the usernames only
    const usernames = group.map((u) => u.username);
    await channelsPage.centerView.postMessage(`/groupmsg @${usernames.join(', @')} `);

    // * The channel header contains each group member
    for (const username of usernames) {
        await expect(channelsPage.centerView.header.container).toContainText(username);
    }
});

/**
 * @objective Verify /groupmsg returns errors for more than 7 users and for users that cannot be found.
 */
test('MM-T666 /groupmsg error if messaging more than 7 users', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const group = await createTeamUsers(pw, adminClient, team, 8);
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const usernames = group.map((u) => u.username);

    // # Include more than 7 valid users in the command
    await channelsPage.centerView.postMessage(`/groupmsg @${usernames.join(', @')} hello`);

    // * A system message states the limit
    await expectLastPostText(channelsPage, 'Group messages are limited to a maximum of 7 users.');

    // # Include one invalid user in the command
    await channelsPage.centerView.postMessage(`/groupmsg @${usernames.slice(0, 2).join(', @')}, @hello again`);

    // * An error says the user could not be found
    await expectLastPostText(channelsPage, 'Unable to find the user: @hello');

    // # Include more than one invalid user in the command
    await channelsPage.centerView.postMessage(`/groupmsg @${usernames.slice(0, 2).join(', @')}, @hello, @world again`);

    // * An error says the users could not be found
    await expectLastPostText(channelsPage, 'Unable to find the users: @hello, @world');
});
