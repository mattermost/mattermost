// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user who joins the channel is rendered as an at-mention link in the join system message.
 */
test('loads a user who joins the channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Loading');
    await adminClient.addToChannel(user.id, channel.id);

    // # Open the channel, then have another user join it
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'joiner'});
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, channel.id);

    // * Verify the join message at-mentions the new user as a link
    const mention = channelsPage.centerView.container.getByRole('button', {name: `@${otherUser.username}`});
    await expect(mention).toBeVisible();
});

/**
 * @objective Verify a user who posts in the channel for the first time is rendered with their username.
 */
test('loads a user who posts in the channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Poster');
    await adminClient.addToChannel(user.id, channel.id);

    // # Open the channel before the other user has ever appeared there
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Promote the other user so they can post without a join message loading them first
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'poster'});
    await adminClient.updateUserRoles(otherUser.id, 'system_user system_admin');
    const {client: otherClient} = await pw.makeClient(otherUser);
    const message = `first post ${pw.random.id()}`;
    await otherClient.createPost({channel_id: channel.id, message});

    // * Verify the post and the author's username are shown
    await expect(channelsPage.centerView.container.locator('p', {hasText: message})).toBeVisible();
    await expect(
        channelsPage.centerView.container.getByRole('button', {name: otherUser.username}).first(),
    ).toBeVisible();
});

/**
 * @objective Verify an at-mention in a post message renders as a link for a user the viewer has not seen before.
 */
test('loads a user at-mentioned in a post', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Post');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Have another account at-mention a brand-new user
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'mentioned'});
    await adminClient.createPost({
        channel_id: channel.id,
        message: `Created @${otherUser.username}`,
        user_id: adminUser.id,
    });

    // * Verify the at-mention renders as a link
    await expect(channelsPage.centerView.container.getByRole('button', {name: `@${otherUser.username}`})).toBeVisible();
});

/**
 * @objective Verify an at-mention in an attachment's text renders as a link.
 */
test('loads a user at-mentioned in an attachment text', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Attachment Text');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel and post an attachment whose text at-mentions a new user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'attachtext'});
    await adminClient.createPost({
        channel_id: channel.id,
        message: '',
        user_id: adminUser.id,
        props: {attachments: [{text: `Ticket updated by @${otherUser.username}`}]},
    });

    // * Verify the at-mention in the attachment text renders as a link
    await expect(channelsPage.centerView.container.getByRole('button', {name: `@${otherUser.username}`})).toBeVisible();
});

/**
 * @objective Verify an at-mention in an attachment's pretext renders as a link.
 */
test('loads a user at-mentioned in an attachment pretext', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Attachment Pretext');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel and post an attachment whose pretext at-mentions a new user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'pretext'});
    await adminClient.createPost({
        channel_id: channel.id,
        message: '',
        user_id: adminUser.id,
        props: {
            attachments: [{pretext: `@${otherUser.username} created a ticket`, text: 'Ticket #123 - Fix some bug'}],
        },
    });

    // * Verify the at-mention in the pretext renders as a link
    await expect(channelsPage.centerView.container.getByRole('button', {name: `@${otherUser.username}`})).toBeVisible();
});

/**
 * @objective Verify an at-mention in an attachment title stays plain text and is not turned into a link.
 */
test('does not link a user at-mentioned in an attachment title', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Attachment Title');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel and post an attachment whose title at-mentions a new user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'title'});
    const title = `@${otherUser.username}'s ticket`;
    await adminClient.createPost({
        channel_id: channel.id,
        message: '',
        user_id: adminUser.id,
        props: {attachments: [{title, text: 'TODO'}]},
    });

    // * Verify the title is visible and is not a link
    const heading = channelsPage.centerView.container.locator('strong', {hasText: title});
    await expect(heading).toBeVisible();
    await expect(heading.locator('a, button')).toHaveCount(0);
});

/**
 * @objective Verify an at-mention in an attachment field title stays plain text and is not turned into a link.
 */
test('does not link a user at-mentioned in an attachment field title', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Field Title');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel and post an attachment whose field title at-mentions a new user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'fieldtitle'});
    const fieldTitle = `Note from @${otherUser.username}`;
    await adminClient.createPost({
        channel_id: channel.id,
        message: '',
        user_id: adminUser.id,
        props: {
            attachments: [{title: 'Ticket created', fields: [{title: fieldTitle, value: 'Something happened'}]}],
        },
    });

    // * Verify the field title is visible and is not a link
    const cell = channelsPage.centerView.container.locator('p', {hasText: fieldTitle});
    await expect(cell).toBeVisible();
    await expect(cell.locator('a, button')).toHaveCount(0);
});

/**
 * @objective Verify an at-mention in an attachment field value renders as a link.
 */
test('loads a user at-mentioned in an attachment field value', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user was not available');
    }
    const channel = await adminClient.createPublicChannel(team.id, 'Mention Field Value');
    await adminClient.addToTeam(team.id, adminUser.id);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(adminUser.id, channel.id);

    // # Open the channel and post an attachment whose field value at-mentions a new user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const otherUser = await pw.createNewUserProfile(adminClient, {prefix: 'fieldvalue'});
    await adminClient.createPost({
        channel_id: channel.id,
        message: '',
        user_id: adminUser.id,
        props: {
            attachments: [
                {title: 'Ticket created', fields: [{title: 'Assignee', value: `Created @${otherUser.username}`}]},
            ],
        },
    });

    // * Verify the at-mention in the field value renders as a link
    await expect(channelsPage.centerView.container.getByRole('button', {name: `@${otherUser.username}`})).toBeVisible();
});
