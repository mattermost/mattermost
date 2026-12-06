// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    basicOptions,
    chooseOption,
    disableCollapsedThreads,
    distinctOptions,
    expectEphemeral,
    expectSelectTruncates,
    menuAttachment,
    openChannel,
    openMenu,
    postIncomingWebhook,
    requireWebhook,
    selectInput,
    setupMenuChannel,
    suggestionList,
    typeIntoMenu,
} from './menu_helpers';

/**
 * @objective Verify a reply to an interactive message is shown in the channel and in the thread.
 */
test(
    'MM-T1737 Reply is displayed in the center with the commented-on line',
    {tag: '@interactive_menu'},
    async ({pw}) => {
        const {user, team, adminClient, admin, channel, webhook, token} = await setupMenuChannel(pw);
        await disableCollapsedThreads(adminClient);
        const other = await pw.createNewUserProfile(adminClient, {prefix: 'menu'});
        await adminClient.addToTeam(team.id, other.id);
        await adminClient.addToChannel(other.id, channel.id);
        const {client: otherClient} = await pw.makeClient(other);
        const menu = menuAttachment(`${token}-reply`, basicOptions);

        // # Post the menu, another channel message, and open the menu's thread
        const {channelsPage} = await openChannel(pw, user, team.name, channel.name);
        await postIncomingWebhook(webhook.id, menu.payload);
        const webhookPost = await channelsPage.centerView.getPostByText(menu.pretext);
        const webhookPostId = await webhookPost.getId();
        await otherClient.createPost({channel_id: channel.id, message: 'Just another message'});
        await webhookPost.reply();

        // * Verify the thread is open
        await channelsPage.sidebarRight.toBeVisible();

        // # Reply to the menu post
        const reply = await otherClient.createPost({
            channel_id: channel.id,
            message: 'Reply to webhook',
            root_id: webhookPostId,
        });

        // * Verify the center shows who was replied to, and the thread shows the reply text
        const centerReply = await channelsPage.centerView.getPostById(reply.id);
        await expect(centerReply.container.locator('.post__link')).toContainText(
            `Commented on ${admin.username}'s message: ${menu.pretext}`,
        );
        await expect(centerReply.container).toContainText('Reply to webhook');
        const rhsReply = await channelsPage.sidebarRight.getPostById(reply.id);
        await expect(rhsReply.container.locator('.post__link')).toHaveCount(0);
        await expect(rhsReply.container).toContainText('Reply to webhook');

        // # Close the thread
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify a menu selection is shown on the same post in the thread.
 */
test('MM-T1747 Selection is mirrored in the message thread', {tag: '@interactive_menu'}, async ({pw, request}) => {
    await requireWebhook(request);
    const selected = distinctOptions[2];
    const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
    await disableCollapsedThreads(adminClient);

    // # Post a menu and select Banana from the first few letters
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const menu = menuAttachment(`${token}-mirror`, distinctOptions);
    await postIncomingWebhook(webhook.id, menu.payload);
    const post = await channelsPage.centerView.getPostByText(menu.pretext);
    const input = selectInput(post.container);
    await typeIntoMenu(input, selected.text.slice(0, 3));
    await expect(suggestionList(page).getByRole('option', {name: selected.text, exact: true})).toBeVisible();
    await input.press('Enter');

    // * Verify the field and the ephemeral message
    await expect(input).toHaveValue(selected.text);
    await expectEphemeral(channelsPage, 'Ephemeral | select option: banana');

    // # Open the thread
    await post.reply();

    // * Verify the thread shows the same selection
    await channelsPage.sidebarRight.toBeVisible();
    const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());
    await expect(selectInput(rhsPost.container)).toHaveValue(selected.text);
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify changing a menu selection in the thread updates the center post and the ephemeral message.
 */
test('MM-T1748 Change selection in the message thread', {tag: '@interactive_menu'}, async ({pw, request}) => {
    await requireWebhook(request);
    const first = distinctOptions[2];
    const second = distinctOptions[7];
    const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
    await disableCollapsedThreads(adminClient);

    // # Select Banana in the center
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const menu = menuAttachment(`${token}-change`, distinctOptions);
    await postIncomingWebhook(webhook.id, menu.payload);
    const post = await channelsPage.centerView.getPostByText(menu.pretext);
    const input = selectInput(post.container);
    await openMenu(input, page);
    await chooseOption(page, first.text);

    // * Verify the first selection
    await expect(input).toHaveValue(first.text);
    await expectEphemeral(channelsPage, 'Ephemeral | select option: banana');

    // # Open the thread and choose Avocado there
    await post.reply();
    await channelsPage.sidebarRight.toBeVisible();
    const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());
    const rhsInput = selectInput(rhsPost.container);
    await expect(rhsInput).toHaveValue(first.text);
    await openMenu(rhsInput, page);
    await chooseOption(page, second.text);

    // * Verify both copies of the post show Avocado and the ephemeral updates
    await expect(rhsInput).toHaveValue(second.text);
    await expect(input).toHaveValue(second.text);
    await expectEphemeral(channelsPage, 'Ephemeral | select option: avocado');
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify a long username selected in a menu stays complete in the thread and truncates with an ellipsis.
 */
test(
    'MM-T1738 Selected options with long usernames are not cut off in the thread',
    {tag: '@interactive_menu'},
    async ({pw, request}) => {
        await requireWebhook(request);
        const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
        const longUser = await pw.createNewUserProfile(adminClient, {
            prefix: 'with-long-username-abcdefghijklmnopqrstuvwxyz-123456789',
        });
        await adminClient.addToTeam(team.id, longUser.id);
        await adminClient.addToChannel(longUser.id, channel.id);

        // # Post a user menu and select the long username
        const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
        const menu = menuAttachment(`${token}-long-user`, undefined, 'users');
        await postIncomingWebhook(webhook.id, menu.payload);
        const post = await channelsPage.centerView.getPostByText(menu.pretext);
        const input = selectInput(post.container);
        await typeIntoMenu(input, longUser.username);
        const match = suggestionList(page).getByText(`@${longUser.username}`, {exact: true});
        await expect(match).toBeVisible();
        await match.click();

        // * Verify the field keeps the full username
        await expect(input).toHaveValue(longUser.username);

        // # Open the thread
        await post.reply();
        const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());

        // * Verify the thread field has the full username and ellipsis overflow
        const rhsInput = selectInput(rhsPost.container);
        await expect(rhsInput).toHaveValue(longUser.username);
        await expect(rhsInput).toHaveCSS('text-overflow', 'ellipsis');
        await channelsPage.sidebarRight.close();
    },
);

/**
 * @objective Verify a long basic option is truncated with an ellipsis in the channel and the thread.
 */
test('Long basic menu option is truncated with an ellipsis', {tag: '@interactive_menu'}, async ({pw, request}) => {
    await requireWebhook(request);
    const longOption = {text: 'Option 0 - This is with very long option', value: 'option0'};
    const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
    await disableCollapsedThreads(adminClient);

    // # Post a menu and select the long option
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const menu = menuAttachment(`${token}-long-basic`, [longOption, ...basicOptions]);
    await postIncomingWebhook(webhook.id, menu.payload);
    const post = await channelsPage.centerView.getPostByText(menu.pretext);
    await openMenu(selectInput(post.container), page);
    await chooseOption(page, longOption.text);

    // * Verify the channel field truncates that value
    await expectSelectTruncates(selectInput(post.container), longOption.text);

    // # Open the thread
    await post.reply();
    const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());

    // * Verify the thread field shows the same truncated value
    await expectSelectTruncates(selectInput(rhsPost.container), longOption.text);
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify a long username selected from the user menu is truncated with an ellipsis in the thread.
 */
test('Long username menu option is truncated with an ellipsis', {tag: '@interactive_menu'}, async ({pw, request}) => {
    await requireWebhook(request);
    const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
    await disableCollapsedThreads(adminClient);
    const longUser = await pw.createNewUserProfile(adminClient, {
        prefix: 'with-long-username-abcdefghijklmnopqrstuvwxyz-123456789',
    });
    await adminClient.addToTeam(team.id, longUser.id);
    await adminClient.addToChannel(longUser.id, channel.id);

    // # Select the long username
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    const menu = menuAttachment(`${token}-long-name`, undefined, 'users');
    await postIncomingWebhook(webhook.id, menu.payload);
    const post = await channelsPage.centerView.getPostByText(menu.pretext);
    const input = selectInput(post.container);
    await typeIntoMenu(input, longUser.username);
    const match = suggestionList(page).getByText(`@${longUser.username}`, {exact: true});
    await expect(match).toBeVisible();
    await match.click();

    // * Verify the channel field truncates the full username
    await expectSelectTruncates(input, longUser.username);

    // # Open the thread
    await post.reply();
    const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());

    // * Verify the thread field matches
    await expectSelectTruncates(selectInput(rhsPost.container), longUser.username);
    await channelsPage.sidebarRight.close();
});

/**
 * @objective Verify a long channel display name selected from a channel menu is truncated with an ellipsis in the thread.
 */
test(
    'Long channel display name menu option is truncated with an ellipsis',
    {tag: '@interactive_menu'},
    async ({pw, request}) => {
        await requireWebhook(request);
        const {user, team, adminClient, channel, webhook, token} = await setupMenuChannel(pw);
        await disableCollapsedThreads(adminClient);
        const displayName = `AAAA Very Long Display Name ${token}`;
        await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `long-ch-${token}`,
                displayName,
                type: 'O',
            }),
        );

        // # Select that channel from the menu
        const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
        const menu = menuAttachment(`${token}-long-channel`, undefined, 'channels');
        await postIncomingWebhook(webhook.id, menu.payload);
        const post = await channelsPage.centerView.getPostByText(menu.pretext);
        const input = selectInput(post.container);
        await typeIntoMenu(input, displayName);
        const match = suggestionList(page).getByRole('option', {name: displayName});
        await expect(match).toBeVisible();
        await match.click();

        // * Verify the channel field truncates the full display name
        await expectSelectTruncates(input, displayName);

        // # Open the thread
        await post.reply();
        const rhsPost = await channelsPage.sidebarRight.getPostById(await post.getId());

        // * Verify the thread field matches
        await expectSelectTruncates(selectInput(rhsPost.container), displayName);
        await channelsPage.sidebarRight.close();
    },
);
