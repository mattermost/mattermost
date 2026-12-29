// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, withPatchedConfig} from '@mattermost/playwright-lib';

import {createTeamUsers, expectEphemeralMessage, gotoChannelAs} from './helpers';

/**
 * @objective Verify the slash command autocomplete list scrolls from the first command to the last.
 */
test('MM-T573 / autocomplete list can scroll', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await gotoChannelAs(pw, user, team.name, 'town-square');
    const input = channelsPage.centerView.postCreate.input;

    // # Type "/" in the post textbox
    await input.fill('/');

    // * The suggestion list is visible
    const list = page.locator('#suggestionList');
    await expect(list).toBeVisible();
    const away = list.getByText('/away', {exact: false}).first();
    const shrug = list.getByText('/shrug [message]');

    // # Scroll to the bottom of the list
    await list.evaluate((el) => {
        el.scrollTop = el.scrollHeight;
    });

    // * The last command is visible and the first is scrolled out of view
    await expect(shrug).toBeInViewport();
    await expect(away).not.toBeInViewport();

    // # Scroll to the top of the list
    await list.evaluate((el) => {
        el.scrollTop = 0;
    });

    // * The first command is visible and the last is scrolled out of view
    await expect(away).toBeInViewport();
    await expect(shrug).not.toBeInViewport();
});

/**
 * @objective Verify /code posts the text as code without rendering markdown and errors when no text is given.
 */
test('MM-T678 /code', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');
    const message = '1. Not a list item, **not bolded**, http://notalink.com, ~off-topic is not a link to the channel.';

    // # Use /code with a message
    await channelsPage.centerView.postMessage(`/code ${message} `);

    // * Markdown is not rendered and the post is from the current user
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(user.username);
    await expect(lastPost.container.locator('code')).toContainText(message);

    // # Use /code with no text
    await channelsPage.centerView.postMessage('/code ');

    // * An error message is shown
    await expectEphemeralMessage(channelsPage, 'A message must be provided with the /code command.');
});

/**
 * @objective Verify /echo posts the message after the requested delay.
 */
test('MM-T679 /echo', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');
    const message = pw.random.id();

    // # Type "/echo message 3"
    await channelsPage.centerView.postMessage(`/echo ${message} 3`);

    // * The message is not shown right away
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toHaveCount(0);

    // * The message is posted after the delay by the current user
    await expect(channelsPage.centerView.container.getByText(message, {exact: true})).toBeVisible({timeout: 15000});
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(user.username);
    await expect(lastPost.container).toContainText(message);
});

/**
 * @objective Verify /help posts an ephemeral message with the product description.
 */
test('MM-T680 /help', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');

    // # Type "/help"
    await channelsPage.centerView.postMessage('/help ');

    // * An ephemeral message with the product description is shown
    await expectEphemeralMessage(channelsPage, 'Mattermost is an open source platform for secure communication');
});

/**
 * @objective Verify /invite_people with an invalid email address shows an error.
 */
test(
    'MM-T681 /invite_people error message with no text or text that is not an email address',
    {tag: '@integrations'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');

        await withPatchedConfig(adminClient, {ServiceSettings: {EnableEmailInvitations: true}}, async () => {
            // # Type "/invite_people 123"
            await channelsPage.centerView.postMessage('/invite_people 123');

            // * An error asks for one or more valid email addresses
            await expectEphemeralMessage(channelsPage, 'Please specify one or more valid email addresses');
        });
    },
);

/**
 * @objective Verify /leave leaves the current channel and redirects to Town Square.
 */
test('MM-T682 /leave', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Type "/leave"
    await channelsPage.centerView.postMessage('/leave ');

    // * Off-Topic is no longer in the sidebar
    await expect(channelsPage.sidebarLeft.container.locator('#sidebarItem_off-topic')).toHaveCount(0);

    // * The user is redirected to Town Square
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
    await expect(channelsPage.centerView.header.title).toContainText('Town Square');
});

/**
 * @objective Verify /shrug appends the shrug emoticon and the post is seen the same way by another user.
 */
test('MM-T574 /shrug test', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const [otherUser] = await createTeamUsers(pw, adminClient, team, 1, 'other');
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    await adminClient.addToChannel(otherUser.id, townSquare.id);

    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');

    // # Another user posts a message first
    await adminClient.createPost({channel_id: townSquare.id, message: 'hello from other'});
    const message = pw.random.id();

    // # Post "/shrug message" as the test user
    await channelsPage.centerView.postMessage(`/shrug ${message} `);

    // * The message is posted by the test user with the shrug
    const shrug = `${message} ¯\\_(ツ)_/¯`;
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(user.username);
    await expect(lastPost.messageText).toHaveText(shrug);

    // # Log in as the other user
    const {channelsPage: otherPage} = await gotoChannelAs(pw, otherUser, team.name, 'town-square');

    // * The other user sees the same message from the test user
    const otherLastPost = await otherPage.getLastPost();
    await expect(otherLastPost.container).toContainText(user.username);
    await expect(otherLastPost.messageText).toHaveText(shrug);
});

/**
 * @objective Verify /marketplace opens the App Marketplace for a system admin.
 */
test('MM-T5100 /marketplace test', {tag: '@integrations'}, async ({pw}) => {
    const {adminUser, team} = await pw.initSetup();
    const {channelsPage, page} = await gotoChannelAs(pw, adminUser!, team.name, 'town-square');

    // # Post "/marketplace" as system admin
    await channelsPage.centerView.postMessage('/marketplace ');

    // * The App Marketplace is shown
    await expect(page.getByRole('heading', {name: 'App Marketplace'})).toBeVisible();
});
