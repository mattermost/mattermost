// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    RETENTION_POST_TEXT as postText,
    addChannelsToCustomPolicy,
    addTeamsToCustomPolicy,
    clickCreatePolicy,
    createChannelWithMember,
    createTeamWithChannel,
    daysAgo,
    editGlobalPolicyMessageRetention,
    expectCustomPolicyRow,
    fillOutCustomPolicyFields,
    gotoGlobalPolicy,
    monthsAgo,
    postWithCreateDate,
    runDataRetentionAndVerifyPostDeleted,
    saveCustomPolicyAndGetResponse,
    setupDataRetention,
    verifyPostNotDeleted,
} from './data_retention_helpers';

const tags = ['@system_console', '@enterprise', '@data_retention'];

test.describe('Data Retention - Custom Policy Only', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a custom policy of 10 days for a channel deletes only that channel's 12 day old post when the global policy is forever.
     */
    test(
        'MM-T4097 - Assign Global Policy = Forever & Custom Policy = 10 days to Channel',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, adminClient, user, team, channel, token} = setup;

            // # Create a custom policy of 10 days for the channel
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '10');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The custom policy row is correct
            await expectCustomPolicyRow(page, policy.id, 'MyPolicy', '10 days', '0 teams, 1 channel');

            // # Create another channel and 12 day old posts in both channels
            const channelB = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'test-channel',
                'channelB',
            );
            await postWithCreateDate(channel.id, postText, token, daysAgo(12));
            await postWithCreateDate(channelB.id, postText, token, daysAgo(12));

            // * The post in the policy channel is deleted
            await runDataRetentionAndVerifyPostDeleted(page, team, channel, postText);

            // * The post in the other channel is kept
            await verifyPostNotDeleted(page, team, channelB, postText);
        },
    );

    /**
     * @objective Verify a custom policy of 1 year for a channel deletes only that channel's 14 month old post when the global policy is forever.
     */
    test(
        'MM-T4098 - Assign Global Policy = Forever & Custom Policy = 1 year to Channels',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, adminClient, user, team, channel, token} = setup;

            // # Create a custom policy of 365 days for the channel
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '365');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The custom policy row is correct
            await expectCustomPolicyRow(page, policy.id, 'MyPolicy', '1 year', '0 teams, 1 channel');

            // # Create another channel and 14 month old posts in both channels
            const channelB = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'test-channel',
                'channelB',
            );
            await postWithCreateDate(channel.id, postText, token, monthsAgo(14));
            await postWithCreateDate(channelB.id, postText, token, monthsAgo(14));

            // * The post in the policy channel is deleted
            await runDataRetentionAndVerifyPostDeleted(page, team, channel, postText);

            // * The post in the other channel is kept
            await verifyPostNotDeleted(page, team, channelB, postText);
        },
    );

    /**
     * @objective Verify a custom policy of 1 year for a team deletes only that team's 14 month old post when the global policy is forever.
     */
    test('MM-T4105 - Assign Global Policy = Forever & Custom Policy = 1 year to Teams', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {page, adminClient, user, team, channel, token} = setup;

        // # Create a custom policy of 365 days for the team
        await clickCreatePolicy(page);
        await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '365');
        await addTeamsToCustomPolicy(page, [team.display_name]);
        const policy = await saveCustomPolicyAndGetResponse(page);

        // * The custom policy row is correct
        await expectCustomPolicyRow(page, policy.id, 'MyPolicy', '1 year', '1 team, 0 channels');

        // # Create a new team with a channel and 14 month old posts in both teams
        const {team: newTeam, channel: channelB} = await createTeamWithChannel(pw, adminClient, user.id);
        await postWithCreateDate(channel.id, postText, token, monthsAgo(14));
        await postWithCreateDate(channelB.id, postText, token, monthsAgo(14));

        // * The post in the policy team is deleted
        await runDataRetentionAndVerifyPostDeleted(page, team, channel, postText);

        // * The post in the other team is kept
        await verifyPostNotDeleted(page, newTeam, channelB, postText);
    });

    /**
     * @objective Verify a custom policy of 30 days for a team deletes only that team's 32 day old post when the global policy is forever.
     */
    test('MM-T4102 - Assign Global Policy = Forever & Custom Policy = 30 days to Teams', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {page, adminClient, user, team, channel, token} = setup;

        // # Create a custom policy of 30 days for the team
        await clickCreatePolicy(page);
        await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '30');
        await addTeamsToCustomPolicy(page, [team.display_name]);
        const policy = await saveCustomPolicyAndGetResponse(page);

        // * The custom policy row is correct
        await expectCustomPolicyRow(page, policy.id, 'MyPolicy', '30 days', '1 team, 0 channels');

        // # Create a new team with a channel and 32 day old posts in both teams
        const {team: newTeam, channel: channelB} = await createTeamWithChannel(pw, adminClient, user.id);
        await postWithCreateDate(channel.id, postText, token, daysAgo(32));
        await postWithCreateDate(channelB.id, postText, token, daysAgo(32));

        // * The post in the policy team is deleted
        await runDataRetentionAndVerifyPostDeleted(page, team, channel, postText);

        // * The post in the other team is kept
        await verifyPostNotDeleted(page, newTeam, channelB, postText);
    });

    /**
     * @objective Verify two custom policies of 5 and 10 days for two teams each delete only their own team's expired posts.
     */
    test(
        'MM-T4104 - Assign Global policy = Forever & Custom Policy = 5 and 10 days to Teams',
        {tag: tags},
        async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, adminClient, user, team, channel, token} = setup;

            // # Create a second channel in the team
            const channel2 = await createChannelWithMember(
                pw,
                adminClient,
                team.id,
                user.id,
                'test-channel',
                'TestChannel2',
            );

            // # Create a custom policy of 5 days for the team
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '5');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            const firstPolicy = await saveCustomPolicyAndGetResponse(page);

            // * The custom policy row is correct
            await expectCustomPolicyRow(page, firstPolicy.id, 'MyPolicy', '5 days', '1 team, 0 channels');

            // # Create a new team with two channels
            const {team: newTeam, channel: channelA} = await createTeamWithChannel(pw, adminClient, user.id);
            const channelB = await createChannelWithMember(
                pw,
                adminClient,
                newTeam.id,
                user.id,
                'test-channel',
                'test_channelC',
            );

            // # Create a custom policy of 10 days for the new team
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy1', 'days', '10');
            await addTeamsToCustomPolicy(page, [newTeam.display_name]);
            const secondPolicy = await saveCustomPolicyAndGetResponse(page);

            // * The second custom policy row is correct
            await expectCustomPolicyRow(page, secondPolicy.id, 'MyPolicy1', '10 days', '1 team, 0 channels');

            // # Create posts that are 7, 3 and 12 days old
            await postWithCreateDate(channel.id, postText, token, daysAgo(7));
            await postWithCreateDate(channel2.id, postText, token, daysAgo(3));
            await postWithCreateDate(channelA.id, postText, token, daysAgo(12));
            await postWithCreateDate(channelB.id, postText, token, daysAgo(3));

            // * The 7 day old post in the 5 day team is deleted
            await runDataRetentionAndVerifyPostDeleted(page, team, channel, postText);

            // * The 3 day old post in the 5 day team is kept
            await verifyPostNotDeleted(page, team, channel2, postText);

            // * The 12 day old post in the 10 day team is deleted
            await page.goto(`/${newTeam.name}/channels/${channelA.name}`);
            await expect(page.getByTestId('postView')).toHaveCount(1);
            await expect(page.getByTestId('postView').filter({hasText: postText})).toHaveCount(0);

            // * The 3 day old post in the 10 day team is kept
            await verifyPostNotDeleted(page, newTeam, channelB, postText);
        },
    );

    /**
     * @objective Verify the global policy message retention shows years or days depending on the entered number of days.
     */
    test('MM-T4019 - Global Data Retention policy', {tag: tags}, async ({pw}) => {
        const setup = await setupDataRetention(pw);
        restoreConfig = setup.restoreConfig;
        const {page, adminClient} = setup;

        const cases = [
            {input: '365', result: '1 year'},
            {input: '700', result: '700 days'},
            {input: '730', result: '2 years'},
            {input: '600', result: '600 days'},
        ];
        for (const {input, result} of cases) {
            // # Edit the global policy message retention
            await gotoGlobalPolicy(page);
            await editGlobalPolicyMessageRetention(page, adminClient, input, result);
        }
    });
});
