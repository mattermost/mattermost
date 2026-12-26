// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

/**
 * @objective Verify Jump in search results opens the latest matching post again after the channel has been scrolled away from it.
 */
test('MM-T1630 Jump to a conversation works every time', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const token = pw.random.id();
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

    // # Post a run of messages so the latest one is not on screen after scrolling up
    for (let i = 0; i < 25; i++) {
        await userClient.createPost({channel_id: townSquare.id, message: `seq-${token}-${i}`});
    }

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Search and jump to the first result
    await channelsPage.searchFor(`seq-${token}`);
    await channelsPage.searchResultsPanel.getResultItems().first().getByRole('link', {name: 'Jump'}).click();

    // * Verify the jump lands on the latest message
    await expect(channelsPage.centerView.container.getByText(`seq-${token}-24`, {exact: true})).toBeVisible();

    // # Scroll back to the oldest message and jump from search again
    await channelsPage.centerView.container.getByText(`seq-${token}-0`, {exact: true}).scrollIntoViewIfNeeded();
    await channelsPage.searchFor(`seq-${token}`);
    await channelsPage.searchResultsPanel.getResultItems().first().getByRole('link', {name: 'Jump'}).click();

    // * Verify the jump lands on the latest message again
    await expect(channelsPage.centerView.container.getByText(`seq-${token}-24`, {exact: true})).toBeVisible();
});

/**
 * @objective Verify channel autocomplete inserts a short link that opens the channel.
 */
test('MM-T2222 Channel shortlinking autocomplete', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # From Off-Topic, type the start of ~town-square
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage('~tow');

    // * Verify Town Square is suggested
    await expect(postCreate.suggestionList.getByText('Town Square', {exact: true})).toBeVisible();

    // # Accept the suggestion and post it with the Send button: the composer ignores Enter for 500 ms after the channel opens
    await postCreate.input.press('Enter');
    await expect(postCreate.input).toHaveValue('~town-square ');
    await postCreate.sendMessage();
    const post = await channelsPage.getLastPost();
    await post.toContainText('Town Square');

    // # Open the channel link
    await post.getLink('Town Square').click();

    // * Verify Town Square is open
    await channelsPage.centerView.header.toHaveTitle('Town Square');
});

/**
 * @objective Verify clicking a channel short link joins a public channel the user is not in.
 */
test('MM-T2224 Channel short link joins a public channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Shortlink Target');
    await adminClient.addToChannel(user.id, channel.id);
    const outsider = await pw.createNewUserProfile(adminClient, {prefix: 'notinchannel'});
    await adminClient.addToTeam(team.id, outsider.id);

    // # Post a channel mention from someone who is already in the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`~${channel.display_name}`);
    await expect(postCreate.suggestionList.getByText(channel.display_name, {exact: true})).toBeVisible();
    await postCreate.input.press('Enter');
    await expect(postCreate.input).toHaveValue(new RegExp(channel.name));
    await postCreate.sendMessage();
    await (await channelsPage.getLastPost()).toContainText(channel.display_name);

    // # Open Town Square as someone who is not in the channel and click the link
    const {channelsPage: outsiderPage} = await pw.testBrowser.login(outsider);
    await outsiderPage.goto(team.name, 'town-square');
    await outsiderPage.toBeVisible();
    const posted = await outsiderPage.getLastPost();
    await posted.toContainText(channel.display_name);
    await posted.getLink(channel.display_name).click();

    // * Verify the channel opens
    await outsiderPage.centerView.header.toHaveTitle(channel.display_name);
});

/**
 * @objective Verify a permalink to a public channel joins a teammate who was not a member and shows the post.
 */
test('MM-T2234 Permalink auto joins a public channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Permalink Join');
    await adminClient.addToChannel(user.id, channel.id);
    const outsider = await pw.createNewUserProfile(adminClient, {prefix: 'notinchannel'});
    await adminClient.addToTeam(team.id, outsider.id);
    const message = `permalink join ${pw.random.id()}`;

    // # Post in the public channel
    const created = await userClient.createPost({channel_id: channel.id, message});
    const permalink = `${testConfig.baseURL}/${team.name}/pl/${created.id}`;

    // # Visit the permalink as a teammate who is not in the channel
    const {channelsPage, page} = await pw.testBrowser.login(outsider);
    await page.goto(permalink);

    // * Verify the channel opens on that post
    await channelsPage.toBeVisible();
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expect(channelsPage.centerView.container.getByText(message)).toBeVisible();
});

/**
 * @objective Verify a permalink to a private channel does not join someone who is not a member.
 */
test('MM-T2236 Permalink does not auto join a private channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPrivateChannel(team.id, 'Private Permalink');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(adminUser.id, channel.id);
    const created = await adminClient.createPost({
        channel_id: channel.id,
        message: 'private permalink',
        user_id: adminUser.id,
    });
    const permalink = `${testConfig.baseURL}/${team.name}/pl/${created.id}`;

    // # Visit the permalink as a teammate who was never added to the private channel
    const {page} = await pw.testBrowser.login(user);
    await page.goto(permalink);

    // * Verify access is denied
    await expect(
        page.getByText('Permalink belongs to a deleted message or to a channel to which you do not have access.'),
    ).toBeVisible();
});

/**
 * @objective Verify clicking a channel URL in a post joins that public channel.
 */
test('MM-T3471 Clicking a channel URL joins a public channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'URL Join');
    await adminClient.addToChannel(user.id, channel.id);
    const visitor = await pw.createNewUserProfile(adminClient, {prefix: 'temp'});
    await adminClient.addToTeam(team.id, visitor.id);
    const channelUrl = `${testConfig.baseURL}/${team.name}/channels/${channel.name}`;

    // # Post the channel URL from someone who is already a member
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(channelUrl);

    // # Open Off-Topic as someone who is not in the channel and click the URL
    const {channelsPage: visitorPage} = await pw.testBrowser.login(visitor);
    await visitorPage.goto(team.name, 'off-topic');
    await visitorPage.toBeVisible();
    await (await visitorPage.getLastPost()).container.locator('a.markdown__link').click();

    // * Verify the channel opens
    await visitorPage.centerView.header.toHaveTitle(channel.display_name);
});

/**
 * @objective Verify a non-admin member of a private channel can open a message permalink posted in that channel.
 */
test(
    'MM-T5526 Non-channel-admin users can use message links in private channels',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await pw.initSetup();
        if (!adminUser) {
            throw new Error('Admin user was not available');
        }
        const channel = await adminClient.createPrivateChannel(team.id, 'Private Links');
        await adminClient.addToTeam(team.id, adminUser.id);
        await adminClient.addToChannel(adminUser.id, channel.id);
        const member = await pw.createNewUserProfile(adminClient, {prefix: 'member'});
        await adminClient.addToTeam(team.id, member.id);
        await adminClient.addToChannel(member.id, channel.id);

        const message = `private link ${pw.random.id()}`;
        const created = await adminClient.createPost({
            channel_id: channel.id,
            message,
            user_id: adminUser.id,
        });
        const permalink = `${testConfig.baseURL}/${team.name}/pl/${created.id}`;
        await adminClient.createPost({channel_id: channel.id, message: permalink, user_id: adminUser.id});

        // # Open the private channel as a regular member and click the posted permalink.
        // A preview card is only rendered for the server's own site URL, which this browser does not use.
        const {channelsPage, page} = await pw.testBrowser.login(member);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.container.getByRole('link', {name: permalink}).click();

        // * Verify the permalinked post is highlighted
        await expect(page).toHaveURL(new RegExp(created.id));
        await expect(page.locator(`#post_${created.id}`)).toHaveClass(/post--highlight/);
    },
);
