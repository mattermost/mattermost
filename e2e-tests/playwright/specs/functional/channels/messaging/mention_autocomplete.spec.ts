// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

function profileLabel(person: {first_name: string; last_name: string; nickname: string}) {
    return `${person.first_name} ${person.last_name} (${person.nickname})`;
}

/**
 * @objective Verify @ autocomplete matches a username and posts that mention.
 */
test('MM-T2199 @ autocomplete matches a username', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Type the current user's username after @
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${user.username}`);

    // * Verify only that user is suggested
    await expect(postCreate.suggestionList.getByText(profileLabel(user), {exact: true})).toBeVisible();
    await expect(postCreate.suggestionList.getByText(profileLabel(otherUser), {exact: true})).toHaveCount(0);

    // # Post the mention
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the username was posted
    const post = await channelsPage.getLastPost();
    await post.toContainText(user.username);
});

/**
 * @objective Verify @ autocomplete matches a nickname and posts that user's username.
 */
test('MM-T2200 @ autocomplete matches a nickname', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Type the current user's nickname after @
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${user.nickname}`);

    // * Verify only that user is suggested
    await expect(postCreate.suggestionList.getByText(profileLabel(user), {exact: true})).toBeVisible();
    await expect(postCreate.suggestionList.getByText(profileLabel(otherUser), {exact: true})).toHaveCount(0);

    // # Accept the suggestion and post it
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the username was posted
    await (await channelsPage.getLastPost()).toContainText(user.username);
});

/**
 * @objective Verify @ autocomplete matches a first name and posts that user's username.
 */
test('MM-T2201 @ autocomplete matches a first name', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Type the current user's first name after @
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${user.first_name}`);

    // * Verify only that user is suggested
    await expect(postCreate.suggestionList.getByText(profileLabel(user), {exact: true})).toBeVisible();
    await expect(postCreate.suggestionList.getByText(profileLabel(otherUser), {exact: true})).toHaveCount(0);

    // # Accept the suggestion and post it
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the username was posted
    await (await channelsPage.getLastPost()).toContainText(user.username);
});

/**
 * @objective Verify @ autocomplete does not match an email address.
 */
test('MM-T2203 @ autocomplete does not match an email', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Type the user's email after @
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.centerView.postCreate.writeMessage(`@${user.email}`);

    // * Verify no suggestion list is shown
    await expect(channelsPage.centerView.postCreate.suggestionList).not.toBeVisible();
});

/**
 * @objective Verify mentioning someone who is not in a public channel offers to add them, and adding them posts a system message.
 */
test('MM-T2206 @ autocomplete can add a user who is not in the public channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Add From Mention');
    await adminClient.addToChannel(user.id, channel.id);
    const outsider = await pw.createNewUserProfile(adminClient, {prefix: 'notinchannel'});
    await adminClient.addToTeam(team.id, outsider.id);

    // # Mention the user who is on the team but not in the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${outsider.username}`);
    await expect(postCreate.suggestionList).toBeVisible();
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the prompt to add them is shown
    const prompt = `@${outsider.username} did not get notified by this mention because they are not in the channel. Would you like to add them to the channel? They will have access to all message history.`;
    await expect(channelsPage.centerView.container.getByText(prompt)).toBeVisible();

    // # Add them from the mention
    await channelsPage.centerView.container.locator('a.PostBody_addChannelMemberLink').click();

    // * Verify the system message says you added them
    await expect(
        channelsPage.centerView.container.getByText(`@${outsider.username} added to the channel by you`),
    ).toBeVisible();
});

/**
 * @objective Verify a user added from an @ mention sees the mention badge and the system message that they were added.
 */
test('MM-T2207 Added to channel from autocomplete not in channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Added From Mention');
    await adminClient.addToChannel(user.id, channel.id);
    const tempUser = await pw.createNewUserProfile(adminClient, {prefix: 'temp'});
    await adminClient.addToTeam(team.id, tempUser.id);

    // # Mention the temporary user and add them to the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.writeMessage(`@${tempUser.username}`);
    await expect(postCreate.suggestionList).toBeVisible();
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');
    await expect(
        channelsPage.centerView.container.getByText('They will have access to all message history.'),
    ).toBeVisible();
    await channelsPage.centerView.container.locator('a.PostBody_addChannelMemberLink').click();
    await expect(channelsPage.centerView.container.getByText('added to the channel by you')).toBeVisible();

    // # Sign in as the user who was added
    const {channelsPage: addedPage} = await pw.testBrowser.login(tempUser);
    await addedPage.goto(team.name, 'town-square');
    await addedPage.toBeVisible();

    // * Verify the channel shows one unread mention
    await expect(addedPage.sidebarLeft.unreadMentionsBadge(channel.name)).toHaveText('1');

    // # Open the channel
    await addedPage.sidebarLeft.goToItem(channel.name);

    // * Verify the system message names the person who added them
    await expect(
        addedPage.centerView.container.getByText(`You were added to the channel by @${user.username}`),
    ).toBeVisible();
});

/**
 * @objective Verify mentioning someone outside a group message or direct message posts a link and does not offer to add them.
 */
test('MM-T2209 @ autocomplete in a DM or GM does not offer to add the user', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
    const thirdUser = await pw.createNewUserProfile(adminClient, {prefix: 'third'});
    const outsider = await pw.createNewUserProfile(adminClient, {prefix: 'notinchannel'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToTeam(team.id, thirdUser.id);
    await adminClient.addToTeam(team.id, outsider.id);
    const groupChannel = await userClient.createGroupChannel([user.id, otherUser.id, thirdUser.id]);

    // # Mention the outsider in the group message
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, groupChannel.name);
    await channelsPage.toBeVisible();
    let postCreate = channelsPage.centerView.postCreate;
    await postCreate.writeMessage(`@${outsider.username}`);
    await expect(postCreate.suggestionList).toBeVisible();
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the mention is a link and there is no add-to-channel prompt
    let post = await channelsPage.getLastPost();
    await post.toContainText(outsider.username);
    await expect(post.container.locator('.mention-link')).toBeVisible();
    await post.toNotContainText('Would you like to add them to the channel?');

    // # Mention the same outsider in a direct message
    await userClient.createDirectChannel([user.id, otherUser.id]);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
    postCreate = channelsPage.centerView.postCreate;
    await postCreate.writeMessage(`@${outsider.username}`);
    await expect(postCreate.suggestionList).toBeVisible();
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * Verify the mention is a link and there is no add-to-channel prompt
    post = await channelsPage.getLastPost();
    await post.toContainText(outsider.username);
    await expect(post.container.locator('.mention-link')).toBeVisible();
    await post.toNotContainText('Would you like to add them to the channel?');
});

/**
 * @objective Verify a mention of the current user stays highlighted when it is immediately followed by a dot or underscore.
 */
test('MM-T2212 @ mention followed by a dot or underscore is highlighted', {tag: '@messaging'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Open Town Square
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    for (const suffix of ['.', '_']) {
        // # Post the mention with the suffix, dismissing autocomplete so the character is kept
        const {postCreate} = channelsPage.centerView;
        await postCreate.writeMessage(`@${user.username}${suffix}`);
        await postCreate.input.press('Escape');
        await postCreate.input.press('Enter');

        // * Verify the mention link is highlighted
        const post = await channelsPage.getLastPost();
        await post.toContainText(user.username);
        const mention = post.container.locator('a.mention-link', {hasText: `@${user.username}`});
        await expect(mention).toBeVisible();
        await expect(mention.locator('xpath=..')).toHaveClass(/mention--highlight/);
    }
});
