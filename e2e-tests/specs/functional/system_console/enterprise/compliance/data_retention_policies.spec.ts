// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    expectCustomPolicyRow,
    expectPolicyResponse,
    saveCustomPolicyAndGetResponse,
    setupDataRetention,
} from './data_retention_helpers';

const tags = ['@system_console', '@enterprise', '@data_retention'];

test.describe('Data Retention', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    test.describe('Custom policy creation', () => {
        /**
         * @objective Verify a custom retention policy with a team and a channel can be created and appears in the table.
         */
        test('MM-T4005 - Create custom policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, team} = setup;

            // # Go to create custom data retention page and fill out the policy details
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'days', '60');

            // # Add a team and one channel to the policy
            await dataRetention.addTeams([team.display_name]);
            await dataRetention.addRandomChannels(1);

            // # Save the policy
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The custom policy table is visible and the response and row are correct
            await expect(dataRetention.customPolicyTable).toBeVisible();
            expectPolicyResponse(policy, 1, 1, 60, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '60 days', '1 team, 1 channel');
        });

        /**
         * @objective Verify the policies table pagination and the API total count reflect the number of created policies.
         */
        test('MM-T4006 - Policies count', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, adminClient} = setup;

            const policies = [
                {name: 'Policy 1', days: '60'},
                {name: 'Policy 2', days: '160'},
                {name: 'Policy 3', days: '100'},
            ];
            for (const policy of policies) {
                // # Create a policy with one channel
                await dataRetention.clickCreatePolicy();
                await dataRetention.fillOutCustomPolicyFields(policy.name, 'days', policy.days);
                await dataRetention.addRandomChannels();
                await dataRetention.saveCustomPolicy();
                await expect(dataRetention.customPolicyTable).toBeVisible();
            }

            // * The pagination shows all three policies
            await expect(dataRetention.rangeLabel('1 - 3 of 3')).toBeVisible();

            // * The API reports three policies
            const result = await adminClient.getDataRetentionCustomPolicies(0, 100);
            expect(result.total_count).toBe(3);
        });

        /**
         * @objective Verify a created policy is listed in the custom policy table.
         */
        test('MM-T4007 - show policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, team} = setup;

            // # Create a policy with a team and a channel
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'days', '60');
            await dataRetention.addTeams([team.display_name]);
            await dataRetention.addRandomChannels(1);
            await dataRetention.saveCustomPolicy();

            // * The table shows a single policy
            await expect(dataRetention.rangeLabel('1 - 1 of 1')).toBeVisible();
        });

        /**
         * @objective Verify a custom policy can be edited to swap its team for a channel.
         */
        test('MM-T4008 - Update custom policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, adminClient} = setup;

            // # Create a policy with one team
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 2', 'years', '2');
            await dataRetention.addRandomTeams();
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            await expect(dataRetention.customPolicyTable).toBeVisible();
            expectPolicyResponse(policy, 1, 0, 730, 'Policy 2');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 2', '2 years', '1 team, 0 channels');

            // # Open the policy for editing
            await dataRetention.clickEditCustomPolicyRow(policy.id);

            // # Remove the team and add a channel
            await dataRetention.removeTeamLinks.click();
            await dataRetention.addRandomChannels();
            await dataRetention.saveCustomPolicy();

            // * The row shows the updated counts
            await expect(dataRetention.customPolicyTable).toBeVisible();
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 2', '2 years', '0 teams, 1 channel');

            // * The API returns the updated policy
            const updated = await adminClient.getDataRetentionCustomPolicy(policy.id);
            expect(updated.team_count).toBe(0);
            expect(updated.channel_count).toBe(1);
            expect(updated.post_duration).toBe(730);
            expect(updated.display_name).toBe('Policy 2');
        });

        /**
         * @objective Verify a custom policy can be deleted from the row menu.
         */
        test('MM-T4009 - Delete a custom policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention} = setup;

            // # Create a keep-forever policy with one channel
            await dataRetention.clickCreatePolicy();
            await dataRetention.policyNameInput.fill('Policy 3');
            await dataRetention.addRandomChannels();
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            await expect(dataRetention.customPolicyTable).toBeVisible();
            expectPolicyResponse(policy, 0, 1, -1, 'Policy 3');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 3', 'Keep forever', '0 teams, 1 channel');

            // # Delete the policy from the row menu
            await dataRetention.clickDeleteCustomPolicyRow(policy.id);

            // * The policy row no longer exists
            await expect(dataRetention.customPolicyDescription(policy.id)).toHaveCount(0);
        });
    });

    test.describe('Teams in a custom Policy', () => {
        /**
         * @objective Verify the teams list of a custom policy can be searched.
         */
        test('MM-T4012 - Search teams in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, team, adminClient} = setup;

            // # Create a policy with two teams
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '2');
            await dataRetention.addTeams([team.display_name]);
            await dataRetention.addRandomTeams();
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 2, 0, 730, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '2 years', '2 teams, 0 channels');

            // # Open the policy for editing and search for the team
            await dataRetention.clickEditCustomPolicyRow(policy.id);
            await dataRetention.policyTeamsSearchInput.fill(team.name);

            // * The team is found
            await expect(dataRetention.teamNameCell(team.id)).toContainText(team.display_name);

            // * The API search finds the same team
            const result = (await adminClient.searchDataRetentionCustomPolicyTeams(
                policy.id,
                team.display_name,
                {},
            )) as unknown as Array<{id: string}>;
            expect(result[0].id).toBe(team.id);
        });

        /**
         * @objective Verify the number of teams in a policy is shown in the table and returned by the API.
         */
        test('MM-T4018 - Number of teams in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, team, adminClient} = setup;

            // # Create a policy with three teams
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '2');
            await dataRetention.addTeams([team.display_name]);
            await dataRetention.addRandomTeams(2);
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 3, 0, 730, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '2 years', '3 teams, 0 channels');

            // # Open the policy for editing
            await dataRetention.clickEditCustomPolicyRow(policy.id);

            // * The teams table shows three teams
            await expect(dataRetention.teamsRangeLabel('1 - 3 of 3')).toBeVisible();

            // * The API returns three teams
            const result = (await adminClient.getDataRetentionCustomPolicyTeams(policy.id)) as unknown as {
                teams: Array<{id: string}>;
            };
            expect(result.teams).toHaveLength(3);
        });
    });

    test.describe('Channels in a custom Policy', () => {
        /**
         * @objective Verify the total number of channels in a policy is shown on the edit page and returned by the API.
         */
        test('MM-T4017 - Total channels in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, channel, adminClient} = setup;

            // # Create a policy with three channels
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '2');
            await dataRetention.addChannels([channel.display_name]);
            await dataRetention.addRandomChannels(2);
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 3, 730, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '2 years', '0 teams, 3 channels');

            // # Open the policy for editing
            await dataRetention.clickEditCustomPolicyRow(policy.id);

            // * The channels table shows three channels
            await expect(dataRetention.channelsRangeLabel('1 - 3 of 3')).toBeVisible();

            // * The API returns three channels
            const result = await adminClient.getDataRetentionCustomPolicyChannels(policy.id);
            expect(result.channels).toHaveLength(3);
        });

        /**
         * @objective Verify a channel can be added to a custom policy.
         */
        test('MM-T4014 - Add channel in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, channel, adminClient} = setup;

            // # Create a policy with one channel
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '2');
            await dataRetention.addChannels([channel.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 1, 730, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '2 years', '0 teams, 1 channel');

            // * The API returns the channel of the policy
            const result = await adminClient.getDataRetentionCustomPolicyChannels(policy.id);
            expect(result.channels[0].id).toBe(channel.id);
        });

        /**
         * @objective Verify a channel can be removed from a custom policy.
         */
        test('MM-T4015 - Delete channel in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, channel, adminClient} = setup;

            // # Create a policy with three channels
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '1');
            await dataRetention.addChannels([channel.display_name]);
            await dataRetention.addRandomChannels(2);
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 3, 365, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '1 year', '0 teams, 3 channels');

            // # Open the policy for editing and remove one channel
            await dataRetention.clickEditCustomPolicyRow(policy.id);
            await dataRetention.removeChannelLinks.first().click();
            await dataRetention.saveCustomPolicy();

            // * The row shows two channels
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '1 year', '0 teams, 2 channels');

            // * The API returns two channels
            const result = await adminClient.getDataRetentionCustomPolicyChannels(policy.id);
            expect(result.channels).toHaveLength(2);
        });

        /**
         * @objective Verify the channels list of a custom policy can be searched.
         */
        test('MM-T4016 - Search channels in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {dataRetention, channel, adminClient} = setup;

            // # Create a policy with two channels
            await dataRetention.clickCreatePolicy();
            await dataRetention.fillOutCustomPolicyFields('Policy 1', 'years', '2');
            await dataRetention.addChannels([channel.display_name]);
            await dataRetention.addRandomChannels();
            const policy = await saveCustomPolicyAndGetResponse(dataRetention);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 2, 730, 'Policy 1');
            await expectCustomPolicyRow(dataRetention, policy.id, 'Policy 1', '2 years', '0 teams, 2 channels');

            // # Open the policy for editing and search for the channel by name
            await dataRetention.clickEditCustomPolicyRow(policy.id);
            await dataRetention.policyChannelsList.scrollIntoViewIfNeeded();
            await dataRetention.policyChannelsSearchInput.fill(channel.name);

            // * The channel is found
            await expect(dataRetention.channelNameCell(channel.id)).toContainText(channel.display_name);

            // * The API search finds the same channel
            const result = (await adminClient.searchDataRetentionCustomPolicyChannels(
                policy.id,
                channel.display_name,
                {},
            )) as unknown as Array<{id: string}>;
            expect(result[0].id).toBe(channel.id);
        });
    });
});
