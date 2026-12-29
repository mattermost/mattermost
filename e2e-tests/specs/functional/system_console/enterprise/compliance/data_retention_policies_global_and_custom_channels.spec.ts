// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    RETENTION_POST_TEXT as postText,
    addChannelsToCustomPolicy,
    clickCreatePolicy,
    createTeamWithChannel,
    daysAgo,
    editGlobalPolicyMessageRetention,
    expectCustomPolicyRow,
    fillOutCustomPolicyFields,
    gotoGlobalPolicy,
    postWithCreateDate,
    runDataRetentionAndVerifyPostDeleted,
    saveCustomPolicyAndGetResponse,
    setupDataRetention,
} from './data_retention_helpers';

/**
 * @objective Verify a custom policy of 10 days for a channel keeps a 7 day old post there while a global policy of 5 days deletes it elsewhere.
 */
test(
    'MM-T4100 - Assign Global Policy = 5 days & Custom Policy = 10 days to channels',
    {tag: ['@system_console', '@enterprise', '@data_retention']},
    async ({pw}) => {
        const {page, adminClient, user, team, channel, token, restoreConfig} = await setupDataRetention(pw);

        try {
            // # Set the global policy to 5 days
            await gotoGlobalPolicy(page);
            await editGlobalPolicyMessageRetention(page, adminClient, '5', '5 days');

            // # Create a new team with a channel
            const {team: newTeam, channel: newChannel} = await createTeamWithChannel(pw, adminClient, user.id);

            // # Create a custom policy of 10 days for the original channel
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '10');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The custom policy row is correct
            await expectCustomPolicyRow(page, policy.id, 'MyPolicy', '10 days', '0 teams, 1 channel');

            // # Create 7 day old posts in both channels
            await postWithCreateDate(newChannel.id, postText, token, daysAgo(7));
            await postWithCreateDate(channel.id, postText, token, daysAgo(7));

            // * The post in the channel under the global policy is deleted
            await runDataRetentionAndVerifyPostDeleted(page, newTeam, newChannel, postText);

            // * The post in the channel under the custom policy is kept
            await page.goto(`/${team.name}/channels/${channel.name}`);
            await expect(page.getByTestId('postView')).toHaveCount(2);
            await expect(page.getByTestId('postView').filter({hasText: postText})).toHaveCount(1);
        } finally {
            await restoreConfig();
        }
    },
);
