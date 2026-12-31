// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    RETENTION_POST_TEXT as postText,
    createChannelWithMember,
    createTeamWithChannel,
    daysAgo,
    editGlobalPolicyMessageRetention,
    expectCustomPolicyRow,
    monthsAgo,
    postWithCreateDate,
    runDataRetentionAndVerifyPostDeleted,
    saveCustomPolicyAndGetResponse,
    setupDataRetention,
    verifyPostNotDeleted,
} from './data_retention_helpers';

const tags = ['@system_console', '@enterprise', '@data_retention'];

const noCustomPoliciesText = 'No items found';

test.describe('Data Retention - Global and Custom Policy Only', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a global policy of 10 days deletes a 13 day old post and keeps a 7 day old post when no custom policy exists.
     */
    test('MM-T4093 - Assign Global Policy = 10 Days & Custom Policy = None to channel', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {channelsPage, systemConsolePage, dataRetention, adminClient, user, team, channel, token} = setup;

        // # Set the global policy message retention to 10 days
        await dataRetention.gotoGlobalPolicy();
        await editGlobalPolicyMessageRetention(dataRetention, adminClient, '10', '10 days');

        // * No custom policy is assigned
        await expect(dataRetention.customPolicyTableEmpty).toContainText(noCustomPoliciesText);

        // # Create a second channel and posts that are 13 and 7 days old
        const channel2 = await createChannelWithMember(
            pw,
            adminClient,
            team.id,
            user.id,
            'test-channel',
            'testChannel2',
        );
        await postWithCreateDate(channel.id, postText, token, daysAgo(13));
        await postWithCreateDate(channel2.id, postText, token, daysAgo(7));

        // * The job deletes the 13 day old post
        await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel, postText);

        // * The 7 day old post is kept
        await verifyPostNotDeleted(channelsPage, team, channel2, postText);
    });

    /**
     * @objective Verify a custom policy of 5 days for a team overrides a global policy of 10 days for the team's channels.
     */
    test(
        'MM-T4099 - Assign Global Policy = 10 Days & Custom Policy = 5 days to Channels',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {channelsPage, systemConsolePage, dataRetention, adminClient, user, team, channel, token} = setup;

            // # Set the global policy to 10 days
            await dataRetention.gotoGlobalPolicy();
            await editGlobalPolicyMessageRetention(dataRetention, adminClient, '10', '10 days');

            // # Create a custom policy of 5 days for the team
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('MyPolicy', 'days', '5');
            await dataRetention.addTeams([team.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            const channelA = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'channel-test',
                'GlobalChannel-1',
            );
            const channelB = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'channel-test',
                'Custom-Channel1',
            );
            const channelC = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'channel-test',
                'Global-Channel-2',
            );

            // * The custom policy row is correct
            await expectCustomPolicyRow(dataRetention, policy.id, 'MyPolicy', '5 days', '1 team, 0 channels');

            // # Create posts that are 7, 3 and 12 days old
            await postWithCreateDate(channel.id, postText, token, daysAgo(7));
            await postWithCreateDate(channelA.id, postText, token, daysAgo(3));
            await postWithCreateDate(channelB.id, postText, token, daysAgo(3));
            await postWithCreateDate(channelC.id, postText, token, daysAgo(12));

            // * The 7 day old post is deleted
            await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel, postText);

            // * The 3 day old posts are kept
            await verifyPostNotDeleted(channelsPage, team, channelA, postText);
            await verifyPostNotDeleted(channelsPage, team, channelB, postText);

            // * The 12 day old post is deleted
            await verifyPostNotDeleted(channelsPage, team, channelC, postText, 1);
        },
    );

    /**
     * @objective Verify a global policy of 5 days deletes 7 day old posts across teams and keeps a 3 day old post.
     */
    test('MM-T4101 - Assign Global Policy = 5 days & Custom Policy = None to Teams', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {channelsPage, systemConsolePage, dataRetention, adminClient, user, team, channel, token} = setup;

        // # Set the global policy to 5 days
        await dataRetention.gotoGlobalPolicy();
        await editGlobalPolicyMessageRetention(dataRetention, adminClient, '5', '5 days');

        // * No custom policy is assigned
        await expect(dataRetention.customPolicyTableEmpty).toContainText(noCustomPoliciesText);

        // # Create another channel and a new team with a channel
        const channel2 = await createChannelWithMember(
            pw,
            adminClient,
            team.id,
            user.id,
            'channel-test',
            'OtherChannel',
        );
        const {team: newTeam, channel: channelA} = await createTeamWithChannel(pw, adminClient, user.id);

        // # Create posts that are 7 and 3 days old
        await postWithCreateDate(channel.id, postText, token, daysAgo(7));
        await postWithCreateDate(channel2.id, postText, token, daysAgo(7));
        await postWithCreateDate(channelA.id, postText, token, daysAgo(3));

        // * The 7 day old posts are deleted
        await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel, postText);
        await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel2, postText);

        // * The 3 day old post is kept
        await verifyPostNotDeleted(channelsPage, newTeam, channelA, postText);
    });

    /**
     * @objective Verify a custom policy of 5 days for a team overrides a global policy of 10 days, while other teams follow the global policy.
     */
    test('MM-T4103 - Assign Global Policy = 10 days & Custom Policy = 5 days to Team', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {channelsPage, systemConsolePage, dataRetention, adminClient, user, team, channel, token} = setup;

        // # Set the global policy to 10 days
        await dataRetention.gotoGlobalPolicy();
        await editGlobalPolicyMessageRetention(dataRetention, adminClient, '10', '10 days');

        // # Create a custom policy of 5 days for the team
        await dataRetention.clickCreatePolicy();
        await dataRetention.fillOutCustomPolicyFields('MyPolicy', 'days', '5');
        await dataRetention.addTeams([team.display_name]);
        const policy = await saveCustomPolicyAndGetResponse(dataRetention);

        // * The custom policy row is correct
        await expectCustomPolicyRow(dataRetention, policy.id, 'MyPolicy', '5 days', '1 team, 0 channels');

        // # Create a channel in the team, and a new team with two channels
        const channelA = await createChannelWithMember(
            pw,
            adminClient,
            team.id,
            user.id,
            'channel-test',
            'GlobalChannel-1',
        );
        const {team: newTeam, channel: channelB} = await createTeamWithChannel(pw, adminClient, user.id);
        const channelC = await createChannelWithMember(
            pw,
            adminClient,
            newTeam.id,
            user.id,
            'channel-test',
            'Global-Channel-2',
        );

        // # Create posts that are 7, 3 and 12 days old
        await postWithCreateDate(channel.id, postText, token, daysAgo(7));
        await postWithCreateDate(channelA.id, postText, token, daysAgo(3));
        await postWithCreateDate(channelB.id, postText, token, daysAgo(7));
        await postWithCreateDate(channelC.id, postText, token, daysAgo(12));

        // * The 7 day old post in the custom policy team is deleted
        await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel, postText);

        // * The 3 day old post in the custom policy team is kept
        await verifyPostNotDeleted(channelsPage, team, channelA, postText);

        // * The 7 day old post in the other team is kept (global policy is 10 days)
        await verifyPostNotDeleted(channelsPage, newTeam, channelB, postText);

        // * The 12 day old post in the other team is deleted
        await verifyPostNotDeleted(channelsPage, newTeam, channelC, postText, 1);
    });

    /**
     * @objective Verify a global policy of 1 year deletes a 14 month old post and keeps a 10 month old post.
     */
    test('MM-T4096 - Assign Global Policy = 1 Year & Custom Policy = None to channel', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {channelsPage, systemConsolePage, dataRetention, adminClient, user, team, channel, token} = setup;

        // # Set the global policy to 1 year
        await dataRetention.gotoGlobalPolicy();
        await editGlobalPolicyMessageRetention(dataRetention, adminClient, '365', '1 year');

        // * No custom policy is assigned
        await expect(dataRetention.customPolicyTableEmpty).toContainText(noCustomPoliciesText);

        // # Create a new channel and posts that are 14 and 10 months old
        const channelA = await createChannelWithMember(
            pw,
            adminClient,
            team.id,
            user.id,
            'channel-test',
            'GlobalChannel',
        );
        await postWithCreateDate(channel.id, postText, token, monthsAgo(14));
        await postWithCreateDate(channelA.id, postText, token, monthsAgo(10));

        // * The 14 month old post is deleted
        await runDataRetentionAndVerifyPostDeleted(systemConsolePage, channelsPage, team, channel, postText);

        // * The 10 month old post is kept
        await verifyPostNotDeleted(channelsPage, team, channelA, postText);
    });
});
