// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {
    addChannelsToCustomPolicy,
    addRandomChannelToCustomPolicy,
    addRandomTeamToCustomPolicy,
    addTeamsToCustomPolicy,
    clickCreatePolicy,
    clickEditCustomPolicyRow,
    expectCustomPolicyRow,
    expectPolicyResponse,
    fillOutCustomPolicyFields,
    openCustomPolicyRowMenu,
    saveCustomPolicy,
    saveCustomPolicyAndGetResponse,
    setupDataRetention,
} from './data_retention_helpers';

const teamListEmpty =
    'Server bug: SqlRetentionPolicyStore.GetTeams selects teamSliceColumns(true), which omits RetentionPoliciesTeams.PolicyId ' +
    'as PolicyID, and the policy editor only lists teams whose policy_id matches, so its assigned teams list is always empty';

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
            const {page, team} = setup;

            // # Go to create custom data retention page and fill out the policy details
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'days', '60');

            // # Add a team and one channel to the policy
            await addTeamsToCustomPolicy(page, [team.display_name]);
            await addRandomChannelToCustomPolicy(page, 1);

            // # Save the policy
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The custom policy table is visible and the response and row are correct
            await expect(page.locator('#custom_policy_table .DataGrid')).toBeVisible();
            expectPolicyResponse(policy, 1, 1, 60, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '60 days', '1 team, 1 channel');
        });

        /**
         * @objective Verify the policies table pagination and the API total count reflect the number of created policies.
         */
        test('MM-T4006 - Policies count', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, adminClient} = setup;

            const policies = [
                {name: 'Policy 1', days: '60'},
                {name: 'Policy 2', days: '160'},
                {name: 'Policy 3', days: '100'},
            ];
            for (const policy of policies) {
                // # Create a policy with one channel
                await clickCreatePolicy(page);
                await fillOutCustomPolicyFields(page, policy.name, 'days', policy.days);
                await addRandomChannelToCustomPolicy(page);
                await saveCustomPolicy(page);
                await expect(page.locator('#custom_policy_table .DataGrid')).toBeVisible();
            }

            // * The pagination shows all three policies
            await expect(page.getByText('1 - 3 of 3')).toBeVisible();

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
            const {page, team} = setup;

            // # Create a policy with a team and a channel
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'days', '60');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            await addRandomChannelToCustomPolicy(page, 1);
            await saveCustomPolicy(page);

            // * The table shows a single policy
            await expect(page.getByText('1 - 1 of 1')).toBeVisible();
        });

        /**
         * @objective Verify a custom policy can be edited to swap its team for a channel.
         */
        test('MM-T4008 - Update custom policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, adminClient} = setup;

            // # Create a policy with one team
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 2', 'years', '2');
            await addRandomTeamToCustomPolicy(page);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            await expect(page.locator('#custom_policy_table .DataGrid')).toBeVisible();
            expectPolicyResponse(policy, 1, 0, 730, 'Policy 2');
            await expectCustomPolicyRow(page, policy.id, 'Policy 2', '2 years', '1 team, 0 channels');

            // # Open the policy for editing
            await clickEditCustomPolicyRow(page, policy.id);

            // # Remove the team and add a channel
            await page.locator('.PolicyTeamsList .DataGrid').getByRole('link', {name: 'Remove'}).click();
            await addRandomChannelToCustomPolicy(page);
            await saveCustomPolicy(page);

            // * The row shows the updated counts
            await expect(page.locator('#custom_policy_table .DataGrid')).toBeVisible();
            await expectCustomPolicyRow(page, policy.id, 'Policy 2', '2 years', '0 teams, 1 channel');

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
            const {page} = setup;

            // # Create a keep-forever policy with one channel
            await clickCreatePolicy(page);
            await page.getByRole('textbox', {name: 'Policy name'}).fill('Policy 3');
            await addRandomChannelToCustomPolicy(page);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            await expect(page.locator('#custom_policy_table .DataGrid')).toBeVisible();
            expectPolicyResponse(policy, 0, 1, -1, 'Policy 3');
            await expectCustomPolicyRow(page, policy.id, 'Policy 3', 'Keep forever', '0 teams, 1 channel');

            // # Delete the policy from the row menu
            await openCustomPolicyRowMenu(page, policy.id);
            await page.getByRole('menuitem', {name: 'Delete'}).click();

            // * The policy row no longer exists
            await expect(page.locator(`#customDescription-${policy.id}`)).toHaveCount(0);
        });
    });

    test.describe('Teams in a custom Policy', () => {
        /**
         * @objective Verify the teams of a custom policy are shown on the edit page and returned by the API.
         */
        test('MM-T4010 - Show policy teams information', {tag: tags}, async ({pw}) => {
            test.fixme(true, teamListEmpty);
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, team, adminClient} = setup;

            // # Create a policy with one team
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 1, 0, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '1 team, 0 channels');

            // # Open the policy for editing
            await clickEditCustomPolicyRow(page, policy.id);

            // * The team is listed
            await expect(page.locator('.PolicyTeamsList .DataGrid').locator(`#team-name-${team.id}`)).toBeVisible({
                timeout: 30000,
            });

            // * The API returns the team of the policy
            const result = (await adminClient.getDataRetentionCustomPolicyTeams(policy.id)) as unknown as {
                teams: Array<{id: string}>;
            };
            expect(result.teams[0].id).toBe(team.id);
        });

        /**
         * @objective Verify the teams list of a custom policy can be searched.
         */
        test('MM-T4012 - Search teams in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, team, adminClient} = setup;

            // # Create a policy with two teams
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            await addRandomTeamToCustomPolicy(page);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 2, 0, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '2 teams, 0 channels');

            // # Open the policy for editing and search for the team
            await clickEditCustomPolicyRow(page, policy.id);
            const teamsList = page.locator('.PolicyTeamsList .DataGrid');
            await teamsList.getByRole('textbox').fill(team.name);

            // * The team is found
            await expect(teamsList.locator(`#team-name-${team.id}`)).toContainText(team.display_name);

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
            const {page, team, adminClient} = setup;

            // # Create a policy with three teams
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            await addRandomTeamToCustomPolicy(page, 2);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 3, 0, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '3 teams, 0 channels');

            // # Open the policy for editing
            await clickEditCustomPolicyRow(page, policy.id);

            // * The teams table shows three teams
            await expect(page.locator('.PolicyTeamsList .DataGrid').getByText('1 - 3 of 3')).toBeVisible();

            // * The API returns three teams
            const result = (await adminClient.getDataRetentionCustomPolicyTeams(policy.id)) as unknown as {
                teams: Array<{id: string}>;
            };
            expect(result.teams).toHaveLength(3);
        });

        /**
         * @objective Verify the team of a policy is shown when the policy row is expanded.
         */
        test('MM-T4011 - Add team in policy', {tag: tags}, async ({pw}) => {
            test.fixme(true, teamListEmpty);
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, team} = setup;

            // # Create a policy with one team
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'MyPolicy', 'days', '60');
            await addTeamsToCustomPolicy(page, [team.display_name]);
            await saveCustomPolicy(page);

            // # Open the policy from the table
            const firstCell = page.locator('#custom_policy_table .DataGrid .DataGrid_rows .DataGrid_cell').first();
            await expect(firstCell).toContainText('MyPolicy');
            await firstCell.click();

            // * The team of the policy is listed
            await expect(page.locator('.DataGrid_row .DataGrid_cell').first()).toContainText(team.display_name);
        });
    });

    test.describe('Channels in a custom Policy', () => {
        /**
         * @objective Verify the total number of channels in a policy is shown on the edit page and returned by the API.
         */
        test('MM-T4017 - Total channels in policy', {tag: tags}, async ({pw}) => {
            const setup = await setupDataRetention(pw);
            restoreConfig = setup.restoreConfig;
            const {page, channel, adminClient} = setup;

            // # Create a policy with three channels
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            await addRandomChannelToCustomPolicy(page, 2);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 3, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '0 teams, 3 channels');

            // # Open the policy for editing
            await clickEditCustomPolicyRow(page, policy.id);

            // * The channels table shows three channels
            await expect(page.locator('.PolicyChannelsList .DataGrid').getByText('1 - 3 of 3')).toBeVisible();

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
            const {page, channel, adminClient} = setup;

            // # Create a policy with one channel
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 1, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '0 teams, 1 channel');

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
            const {page, channel, adminClient} = setup;

            // # Create a policy with three channels
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '1');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            await addRandomChannelToCustomPolicy(page, 2);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 3, 365, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '1 year', '0 teams, 3 channels');

            // # Open the policy for editing and remove one channel
            await clickEditCustomPolicyRow(page, policy.id);
            await page.locator('.PolicyChannelsList .DataGrid').getByRole('link', {name: 'Remove'}).first().click();
            await saveCustomPolicy(page);

            // * The row shows two channels
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '1 year', '0 teams, 2 channels');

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
            const {page, channel, adminClient} = setup;

            // # Create a policy with two channels
            await clickCreatePolicy(page);
            await fillOutCustomPolicyFields(page, 'Policy 1', 'years', '2');
            await addChannelsToCustomPolicy(page, [channel.display_name]);
            await addRandomChannelToCustomPolicy(page);
            const policy = await saveCustomPolicyAndGetResponse(page);

            // * The response and row are correct
            expectPolicyResponse(policy, 0, 2, 730, 'Policy 1');
            await expectCustomPolicyRow(page, policy.id, 'Policy 1', '2 years', '0 teams, 2 channels');

            // # Open the policy for editing and search for the channel by name
            await clickEditCustomPolicyRow(page, policy.id);
            const channelsList = page.locator('.PolicyChannelsList .DataGrid');
            await channelsList.scrollIntoViewIfNeeded();
            await channelsList.getByRole('textbox').fill(channel.name);

            // * The channel is found
            await expect(channelsList.locator(`#channel-name-${channel.id}`)).toContainText(channel.display_name);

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
