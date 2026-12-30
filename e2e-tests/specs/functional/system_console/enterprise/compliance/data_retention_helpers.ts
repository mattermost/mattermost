// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {Post} from '@mattermost/types/posts';
import type {Team} from '@mattermost/types/teams';

import {expect, makeTokenClient, patchConfigWithRestore} from '@mattermost/playwright-lib';
import type {ChannelsPage, DataRetention, PlaywrightExtended, SystemConsolePage} from '@mattermost/playwright-lib';

export const RETENTION_POST_TEXT = 'This is testing';

const FOUR_MINUTES = 4 * 60 * 1000;

/** Epoch value for the given number of days before now. */
export function daysAgo(days: number): number {
    return new Date().setDate(new Date().getDate() - days);
}

/** Epoch value for the given number of months before now. */
export function monthsAgo(months: number): number {
    return new Date().setMonth(new Date().getMonth() - months);
}

/**
 * Creates a post with a backdated create_at, authenticated with an access token.
 * The server only honours create_at for sessions with the manage system permission,
 * so the token must belong to a system admin.
 */
export async function postWithCreateDate(channelId: string, message: string, token: string, createAt: number) {
    await makeTokenClient(token).createPost({channel_id: channelId, create_at: createAt, message} as Post);
}

/** Creates a public channel in the team through the API and adds the user to it. */
export async function createChannelWithMember(
    pw: PlaywrightExtended,
    adminClient: Client4,
    teamId: string,
    userId: string,
    name = 'channel',
    displayName = 'Channel',
): Promise<Channel> {
    const channel = await adminClient.createChannel(pw.random.channel({teamId, name, displayName, unique: true}));
    await adminClient.addToChannel(userId, channel.id);
    return channel;
}

/** Creates a team with a channel; the user is added to both. */
export async function createTeamWithChannel(
    pw: PlaywrightExtended,
    adminClient: Client4,
    userId: string,
): Promise<{team: Team; channel: Channel}> {
    const team = await adminClient.createTeam(await pw.random.team('team', 'Team1', 'O', true));
    await adminClient.addToTeam(team.id, userId);
    const channel = await createChannelWithMember(pw, adminClient, team.id, userId, 'test-channel', 'Channel-A');
    return {team, channel};
}

/** Deletes every custom retention policy so each test starts from a clean table. */
export async function deleteAllCustomRetentionPolicies(adminClient: Client4) {
    const {policies} = await adminClient.getDataRetentionCustomPolicies(0, 100);
    for (const policy of policies) {
        await adminClient.deleteDataRetentionCustomPolicy(policy.id);
    }
}

export async function expectCustomPolicyRow(
    dataRetention: DataRetention,
    policyId: string,
    description: string,
    duration: string,
    appliedTo: string,
) {
    await expect(dataRetention.customPolicyDescription(policyId)).toContainText(description);
    await expect(dataRetention.customPolicyDuration(policyId)).toContainText(duration);
    await expect(dataRetention.customPolicyAppliedTo(policyId)).toContainText(appliedTo);
}

export async function editGlobalPolicyMessageRetention(
    dataRetention: DataRetention,
    adminClient: Client4,
    input: string,
    result: string,
) {
    const policy = await adminClient.getDataRetentionPolicy();
    await dataRetention.editGlobalPolicyMessageRetention(input, policy.message_deletion_enabled);
    await expect(dataRetention.globalPolicyTable).toBeVisible();
    await expect(dataRetention.globalMessageRetentionValue).toHaveText(result);
}

/** Runs the deletion job from the Data Retention page and verifies the old post was deleted. */
export async function runDataRetentionAndVerifyPostDeleted(
    systemConsolePage: SystemConsolePage,
    channelsPage: ChannelsPage,
    team: Team,
    channel: Channel,
    postText: string,
) {
    const {dataRetention} = systemConsolePage;
    await dataRetention.goto();
    const previousRow = await dataRetention.jobTable.newestRowText();
    await dataRetention.runDeletionJobButton.click();
    await dataRetention.jobTable.expectNewestSucceeded(previousRow, FOUR_MINUTES);

    // * The old post is gone and only one post remains
    await channelsPage.goto(team.name, channel.name);
    await expect(async () => {
        await channelsPage.reload();
        await expect(channelsPage.centerView.postViews).toHaveCount(1, {timeout: 5000});
    }).toPass({timeout: 30000});
    await expect(channelsPage.centerView.postViewWithText(postText)).toHaveCount(0);
}

export async function verifyPostNotDeleted(
    channelsPage: ChannelsPage,
    team: Team,
    channel: Channel,
    postText: string,
    expectedNoOfPosts = 2,
) {
    await channelsPage.goto(team.name, channel.name);
    await expect(channelsPage.centerView.postViews).toHaveCount(expectedNoOfPosts);
    const matching = channelsPage.centerView.postViewWithText(postText);
    if (expectedNoOfPosts === 2) {
        await expect(matching).toHaveCount(1);
    } else {
        await expect(matching).toHaveCount(0);
    }
}

/**
 * Common setup of the data retention specs: licensed server, user access tokens enabled,
 * a team with a channel and a regular user, and a logged-in admin on the data retention page.
 */
export async function setupDataRetention(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, user, team} = await pw.initSetup();

    // # Start from the "keep forever" global policy; the retention values are listed so restoreConfig puts back
    // what the specs change through the console
    const found = (await adminClient.getConfig()).DataRetentionSettings;
    const restoreConfig = await patchConfigWithRestore(adminClient, {
        ServiceSettings: {EnableUserAccessTokens: true},
        DataRetentionSettings: {
            EnableMessageDeletion: false,
            EnableFileDeletion: false,
            MessageRetentionDays: found.MessageRetentionDays,
            MessageRetentionHours: found.MessageRetentionHours,
            FileRetentionDays: found.FileRetentionDays,
            FileRetentionHours: found.FileRetentionHours,
        },
    });

    try {
        const channel = await createChannelWithMember(pw, adminClient, team.id, user.id);
        const {token} = await adminClient.createUserAccessToken(adminUser.id, 'data retention e2e');
        if (!token) {
            throw new Error('Expected a token secret from createUserAccessToken');
        }

        await deleteAllCustomRetentionPolicies(adminClient);

        const {channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {dataRetention} = systemConsolePage;
        await dataRetention.goto();

        return {adminClient, user, team, channel, token, channelsPage, systemConsolePage, dataRetention, restoreConfig};
    } catch (error) {
        await restoreConfig();
        throw error;
    }
}

/** Clicks Save on the custom policy form and returns the created policy from the API response. */
export async function saveCustomPolicyAndGetResponse(dataRetention: DataRetention) {
    const created = dataRetention.waitForCreatePolicy();
    await dataRetention.saveCustomPolicy();
    const body = await (await created).json();
    return body as {
        id: string;
        display_name: string;
        post_duration: number;
        team_count: number;
        channel_count: number;
    };
}

export function expectPolicyResponse(
    body: {id: string; display_name: string; post_duration: number; team_count: number; channel_count: number},
    teamCount: number,
    channelCount: number,
    duration: number,
    displayName: string,
) {
    expect(body.id).toBeTruthy();
    expect(body.team_count).toBe(teamCount);
    expect(body.channel_count).toBe(channelCount);
    expect(body.post_duration).toBe(duration);
    expect(body.display_name).toBe(displayName);
}
