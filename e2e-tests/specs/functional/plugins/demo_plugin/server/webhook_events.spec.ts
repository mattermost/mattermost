// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {demoPluginId, duration, expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

type Pw = PlaywrightExtended;

/**
 * Enables the demo plugin's webhook events for a fresh team and returns what the tests need: a viewer
 * who reads the private demo_plugin channel and another user who triggers the events.
 */
async function setupWebhookEvents(pw: Pw) {
    const {adminClient, team, user} = await pw.initSetup();
    await pw.ensureDemoPlugin();

    // # Re-activate the plugin so it creates its demo_plugin channel for this new team
    await adminClient.disablePlugin(demoPluginId);
    await adminClient.enablePlugin(demoPluginId);
    await expect.poll(() => pw.isPluginActive(adminClient, demoPluginId), {timeout: duration.half_min}).toBe(true);
    await expect
        .poll(
            () =>
                adminClient.getChannelByName(team.id, 'demo_plugin').then(
                    (c) => c.id,
                    () => '',
                ),
            {
                timeout: duration.half_min,
                intervals: [duration.two_sec],
            },
        )
        .not.toBe('');
    const demoChannel = await adminClient.getChannelByName(team.id, 'demo_plugin');
    await adminClient.addToChannel(user.id, demoChannel.id);

    // # Enable webhook events
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(user.id, offTopic.id).catch(() => undefined);
    const {client: viewerClient} = await pw.makeClient(user, {useCache: false});
    // (the plugin confirms with an ephemeral message that the posts API does not return; the tests assert on the
    // events themselves, which only arrive once the hooks are enabled)
    await viewerClient.executeCommand('/demo_plugin true', {channel_id: offTopic.id, team_id: team.id});

    // # Create another user, add them to the team and the demo channel, and log them in
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);
    await adminClient.addToChannel(otherUser.id, demoChannel.id);
    const {client: otherClient} = await pw.makeClient(otherUser, {useCache: false});

    return {adminClient, otherClient, otherUser, team, user, offTopic};
}

async function openDemoChannel(pw: Pw, user: Parameters<Pw['testBrowser']['login']>[0], teamName: string) {
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, 'demo_plugin');
    await channelsPage.toBeVisible();
    return channelsPage;
}

// A channel the viewer has not joined is shown by its name (not its display name) in the plugin's event posts.
async function expectDemoEvent(
    channelsPage: Awaited<ReturnType<typeof openDemoChannel>>,
    text: string | RegExp,
    ...more: Array<string | RegExp>
) {
    const posts = channelsPage.centerView.container.getByTestId('postView');
    for (const expected of [text, ...more]) {
        await expect(posts.filter({hasText: expected}).first()).toBeVisible({timeout: duration.half_min});
    }
}

test.describe('Demo plugin - Webhook events', () => {
    /**
     * @objective Verify the demo plugin posts a MessageHasBeenPosted event when a user posts a message.
     */
    test('MM-T2408_1 User posts a message Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {otherClient, otherUser, team, user, offTopic} = await setupWebhookEvents(pw);

        // # Another user posts a message
        await otherClient.addToChannel(otherUser.id, offTopic.id).catch(() => undefined);
        await otherClient.createPost({channel_id: offTopic.id, message: 'MM-T2408_1'});

        // * The message event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(
            channelsPage,
            new RegExp(`MessageHasBeenPosted: @${otherUser.username}, ~(Off-Topic|Town Square)`),
        );
    });

    /**
     * @objective Verify the demo plugin posts a UserHasJoinedChannel event when a user joins a channel.
     */
    test('MM-T2408_2 User joined a channel Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {adminClient, otherClient, otherUser, team, user} = await setupWebhookEvents(pw);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'my-test-channel', displayName: 'my_test_channel', unique: true}),
        );

        // # Another user joins the channel
        await otherClient.addToChannel(otherUser.id, channel.id);

        // * The join event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `UserHasJoinedChannel: @${otherUser.username}, ~${channel.name}`);
    });

    /**
     * @objective Verify the demo plugin posts a UserHasLeftChannel event when a user leaves a channel.
     */
    test('MM-T2408_3 User left a channel Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {adminClient, otherClient, otherUser, team, user} = await setupWebhookEvents(pw);
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'my-test-channel', displayName: 'my_test_channel', unique: true}),
        );
        await otherClient.addToChannel(otherUser.id, channel.id);

        // # Another user leaves the channel
        await otherClient.removeFromChannel(otherUser.id, channel.id);

        // * The leave event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `UserHasLeftChannel: @${otherUser.username}, ~${channel.name}`);
    });

    /**
     * @objective Verify the demo plugin posts a MessageHasBeenUpdated event when a user edits a message.
     */
    test('MM-T2408_4 User edited a message Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {otherClient, otherUser, team, user, offTopic} = await setupWebhookEvents(pw);

        // # Another user posts a message and edits it
        await otherClient.addToChannel(otherUser.id, offTopic.id).catch(() => undefined);
        const post = await otherClient.createPost({channel_id: offTopic.id, message: 'MM-T2408_4'});
        await otherClient.patchPost({id: post.id, message: 'MM-T2408_4 edited'});

        // * The update event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `MessageHasBeenUpdated: @${otherUser.username}, ~Off-Topic`);
    });

    /**
     * @objective Verify the demo plugin posts a ReactionHasBeenAdded event when a user reacts to a message.
     */
    test(
        'MM-T2408_5 User adds a reaction to a message Webhook event',
        {tag: ['@channels', '@plugins']},
        async ({pw}) => {
            const {otherClient, otherUser, team, user, offTopic} = await setupWebhookEvents(pw);

            // # Another user posts a message and reacts to it
            await otherClient.addToChannel(otherUser.id, offTopic.id).catch(() => undefined);
            const post = await otherClient.createPost({channel_id: offTopic.id, message: 'MM-T2408_5'});
            await otherClient.addReaction(otherUser.id, post.id, 'slightly_frowning_face');

            // * The reaction event is posted in the demo channel
            const channelsPage = await openDemoChannel(pw, user, team.name);
            await expectDemoEvent(
                channelsPage,
                `ReactionHasBeenAdded: @${otherUser.username}, `,
                ':slightly_frowning_face:',
            );
        },
    );

    /**
     * @objective Verify the demo plugin posts a UserHasJoinedTeam event when a user joins a team.
     */
    test('MM-T2408_6 User joined the team Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {adminClient, otherUser, user} = await setupWebhookEvents(pw);

        // # Create a second team after the demo plugin is active, then add the user to it
        const team2 = await adminClient.createTeam(await pw.random.team('team', 'Team', 'O', true));
        await adminClient.addToTeam(team2.id, user.id);
        await adminClient.disablePlugin(demoPluginId);
        await adminClient.enablePlugin(demoPluginId);
        await expect
            .poll(
                () =>
                    adminClient.getChannelByName(team2.id, 'demo_plugin').then(
                        (c) => c.id,
                        () => '',
                    ),
                {
                    timeout: duration.half_min,
                    intervals: [duration.two_sec],
                },
            )
            .not.toBe('');
        const demoChannel2 = await adminClient.getChannelByName(team2.id, 'demo_plugin');
        await adminClient.addToChannel(user.id, demoChannel2.id);
        await adminClient.addToTeam(team2.id, otherUser.id);

        // * The join event is posted in the second team's demo channel
        const channelsPage = await openDemoChannel(pw, user, team2.name);
        await expectDemoEvent(channelsPage, `UserHasJoinedTeam: @${otherUser.username}`);
    });

    /**
     * @objective Verify the demo plugin posts a UserHasLeftTeam event when a user leaves a team.
     */
    test('MM-T2408_7 User left a team Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {adminClient, otherUser, team, user} = await setupWebhookEvents(pw);

        // # Remove the other user from the team
        await adminClient.removeFromTeam(team.id, otherUser.id);

        // * The leave event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `UserHasLeftTeam: @${otherUser.username}`);
    });

    /**
     * @objective Verify the demo plugin posts a login event when a user logs in.
     */
    test('MM-T2408_8 User login Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {otherUser, team, user} = await setupWebhookEvents(pw);

        // # Another user logs in
        await pw.makeClient(otherUser, {useCache: false});

        // * The login event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `@${otherUser.username} has logged in`);
    });

    /**
     * @objective Verify the demo plugin posts a user-created event when an admin creates a user.
     */
    test('MM-T2408_9 User created Webhook event', {tag: ['@channels', '@plugins']}, async ({pw}) => {
        const {adminClient, team, user} = await setupWebhookEvents(pw);

        // # Create another user
        const newUser = await pw.createNewUserProfile(adminClient);

        // * The user-created event is posted in the demo channel
        const channelsPage = await openDemoChannel(pw, user, team.name);
        await expectDemoEvent(channelsPage, `@${newUser.username} has been created. ID: ${newUser.id}`);
    });
});
