// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the town-square route opens Town Square.
 */
test('should go to town square channel view', {tag: '@channel'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);

    // # Open Town Square
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // * The channel header is Town Square
    await channelsPage.centerView.header.toHaveTitle('Town Square');
});

/**
 * @objective Verify a private channel route opens that channel.
 */
test('should go to private channel view', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-route',
            displayName: 'Private channel',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);

    // # Open the private channel by name
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // * The channel loads
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await adminClient.deleteChannel(channel.id);
});

/**
 * @objective Verify a self direct message can be opened by channel name, channel id, username, and email.
 */
test('should go to self direct channel using the multiple ways to go', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {userClient, team, user} = await pw.initSetup();
    const dm = await userClient.createDirectChannel([user.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const title = `${user.username} (you)`;

    // # Open the self DM by its channel name
    await channelsPage.goto(team.name, `${user.id}__${user.id}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(title);

    // # Open it by channel id
    await channelsPage.goto(team.name, dm.id);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(title);

    // # Open it by username
    await channelsPage.page.goto(`/${team.name}/messages/@${user.username}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(title);

    // # Open it by email
    await channelsPage.page.goto(`/${team.name}/messages/${user.email}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(title);
});

/**
 * @objective Verify a direct message can be opened by channel name, channel id, username, and email.
 */
test('should go to other user direct channel using multiple ways to go', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('othera'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const name = [user.id, other.id].sort().join('__');

    const {channelsPage} = await pw.testBrowser.login(user);

    // # Open the DM by its channel name
    await channelsPage.goto(team.name, name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(other.username);

    // # Open it by channel id
    await channelsPage.goto(team.name, dm.id);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(other.username);

    // # Open it by username
    await channelsPage.page.goto(`/${team.name}/messages/@${other.username}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(other.username);

    // # Open it by email
    await channelsPage.page.goto(`/${team.name}/messages/${other.email}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(other.username);
});

/**
 * @objective Verify a group message can be opened from the channels route and the messages route.
 */
test('should go group channel using group id', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('othera'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('otherb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const displayName = [otherA.username, otherB.username]
        .sort((a, b) => a.localeCompare(b, 'en', {numeric: true}))
        .join(', ');

    const {channelsPage} = await pw.testBrowser.login(user);

    // # Open the group message from the channels route
    await channelsPage.goto(team.name, gm.name);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(displayName);

    // # Open it from the messages route
    await channelsPage.page.goto(`/${team.name}/messages/${gm.name}`);
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(displayName);
});
