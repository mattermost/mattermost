// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {Post} from '@mattermost/types/posts';
import type {Team} from '@mattermost/types/teams';

import {expect, makeTokenClient, patchConfigWithRestore, type PlaywrightExtended} from '@mattermost/playwright-lib';

export const RETENTION_POST_TEXT = 'This is testing';

const FOUR_MINUTES = 4 * 60 * 1000;
const TWO_MINUTES = 2 * 60 * 1000;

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

export async function gotoDataRetentionPage(page: Page) {
    await page.goto('/admin_console/compliance/data_retention_settings');
    await expect(page.locator('.DataRetentionSettings .admin-console__header')).toContainText(
        'Data Retention Policies',
        {timeout: TWO_MINUTES},
    );
}

/** Starts listening for the create-policy request; await the returned promise after clicking Save. */
export function waitForCreatePolicy(page: Page) {
    return page.waitForResponse(
        (response) =>
            response.request().method() === 'POST' &&
            new URL(response.url()).pathname.endsWith('/api/v4/data_retention/policies'),
    );
}

export async function clickCreatePolicy(page: Page) {
    await page.getByRole('button', {name: 'Add policy'}).click();
    await expect(page.locator('.DataRetentionSettings .admin-console__header')).toContainText(
        'Custom Retention Policy',
        {timeout: TWO_MINUTES},
    );
}

export async function fillOutCustomPolicyFields(
    page: Page,
    name: string,
    durationOption: 'days' | 'years' | 'forever',
    durationText = '',
) {
    await page.getByRole('textbox', {name: 'Policy name'}).fill(name);

    await page.locator('.CustomPolicy__fields #DropdownInput_message_retention').click();
    await page.locator(`.message_retention__menu .message_retention__option span.option_${durationOption}`).click();
    if (durationText) {
        await page.locator('.CustomPolicy__fields input#message_retention_input').fill(durationText);
    }
}

async function submitSelectorModal(page: Page) {
    await page.getByRole('dialog').getByRole('button', {name: 'Add', exact: true}).click();
}

/** Selects named teams in the "Add teams" modal. */
export async function addTeamsToCustomPolicy(page: Page, teamNames: string[]) {
    await page.getByRole('button', {name: 'Add teams'}).click();
    for (const teamName of teamNames) {
        await page.getByRole('combobox', {name: 'Search and add teams'}).fill(teamName);
        await page.locator('.team-info-block').filter({hasText: teamName}).first().click();
    }
    await submitSelectorModal(page);
}

/** Selects named channels in the "Add channels" modal. */
export async function addChannelsToCustomPolicy(page: Page, channelNames: string[]) {
    await page.getByRole('button', {name: 'Add channels'}).click();
    for (const channelName of channelNames) {
        await page.getByRole('combobox', {name: 'Search and add channels'}).fill(channelName);
        await page.locator('.channel-info-block').filter({hasText: channelName}).first().click();
    }
    await submitSelectorModal(page);
}

async function addFirstOptions(page: Page, openButton: string, blockSelector: string, count: number) {
    await page.getByRole('button', {name: openButton}).click();
    const blocks = page.locator(blockSelector);
    for (let i = 0; i < count; i++) {
        // The picked entry leaves the list, so the first entry changes after every pick
        const picked = await blocks.first().innerText();
        await blocks.first().click();
        if (i < count - 1) {
            await expect(blocks.first()).not.toHaveText(picked);
        }
    }
    await submitSelectorModal(page);
}

export async function addRandomTeamToCustomPolicy(page: Page, numberOfTeams = 1) {
    await addFirstOptions(page, 'Add teams', '.team-info-block', numberOfTeams);
}

export async function addRandomChannelToCustomPolicy(page: Page, numberOfChannels = 1) {
    await addFirstOptions(page, 'Add channels', '.channel-info-block', numberOfChannels);
}

/** Saves the custom policy and waits for the editor to close, so the policy list is showing again. */
export async function saveCustomPolicy(page: Page) {
    const saveButton = page.getByRole('button', {name: 'Save'});
    await saveButton.click();
    await expect(saveButton).toBeHidden({timeout: TWO_MINUTES});
}

export async function expectCustomPolicyRow(
    page: Page,
    policyId: string,
    description: string,
    duration: string,
    appliedTo: string,
) {
    await expect(page.locator(`#customDescription-${policyId}`)).toContainText(description);
    await expect(page.locator(`#customDuration-${policyId}`)).toContainText(duration);
    await expect(page.locator(`#customAppliedTo-${policyId}`)).toContainText(appliedTo);
}

/** Reveals the hover-only row menu of a custom policy and opens it. */
export async function openCustomPolicyRowMenu(page: Page, policyId: string) {
    await page.locator(`#customWrapper-${policyId}`).hover();
    await page.locator(`#custom-retention-policy-menu-${policyId}`).click();
}

export async function clickEditCustomPolicyRow(page: Page, policyId: string) {
    await openCustomPolicyRowMenu(page, policyId);
    await page.getByRole('menuitem', {name: /edit/i}).click();
    await expect(page.locator('.DataRetentionSettings .admin-console__header')).toContainText(
        'Custom Retention Policy',
        {timeout: TWO_MINUTES},
    );
}

export async function gotoGlobalPolicy(page: Page) {
    await page.locator('#global_policy_table .DataGrid_row').first().hover();
    await page.locator('#global-retention-policy-menu').click();
    await page.locator('#global-retention-policy-menu-edit').click();
    await expect(page).toHaveURL(/data_retention_settings\/global_policy/, {timeout: TWO_MINUTES});
    await expect(page.locator('.DataRetentionSettings .admin-console__header')).toContainText(
        'Global Retention Policy',
    );
}

export async function editGlobalPolicyMessageRetention(
    page: Page,
    adminClient: Client4,
    input: string,
    result: string,
) {
    const dropDown = page.locator(
        '.DataRetentionSettings #global_direct_message_dropdown #DropdownInput_channel_message_retention',
    );

    // Switch to "Keep forever" first when a global policy is already enabled, so the Days option is re-picked
    const policy = await adminClient.getDataRetentionPolicy();
    if (policy.message_deletion_enabled) {
        await dropDown.click();
        await page
            .locator('.channel_message_retention_dropdown__menu .channel_message_retention_dropdown__option')
            .locator('span.option_forever')
            .click();
    }

    await dropDown.click();
    await page
        .locator('.channel_message_retention_dropdown__menu .channel_message_retention_dropdown__option')
        .locator('span.option_days')
        .click();
    await page
        .locator('.DataRetentionSettings #global_direct_message_dropdown input#channel_message_retention_input')
        .fill(input);

    await page.getByRole('button', {name: 'Save'}).click();

    await expect(page.locator('#global_policy_table .DataGrid')).toBeVisible();
    await expect(page.getByTestId('global_message_retention_cell').locator('span')).toHaveText(result);
}

/** Waits for the newest job row to finish successfully; ignores a finished row left by an earlier run. */
export async function expectNewestJobSucceeded(page: Page, previousRowText: string) {
    const firstRow = page.locator('.job-table__table tbody tr').first();
    if (previousRowText) {
        await expect(firstRow).not.toHaveText(previousRowText, {timeout: FOUR_MINUTES});
    }
    await expect(firstRow.locator('td').first()).toHaveText('Success', {timeout: FOUR_MINUTES});
}

export async function newestJobRowText(page: Page): Promise<string> {
    const rows = page.locator('.job-table__table tbody tr');
    return (await rows.count()) > 0 ? rows.first().innerText() : '';
}

export async function runDataRetentionAndVerifyPostDeleted(page: Page, team: Team, channel: Channel, postText: string) {
    await gotoDataRetentionPage(page);

    const previousRow = await newestJobRowText(page);
    await page.getByRole('button', {name: 'Run Deletion Job Now'}).click();
    await expectNewestJobSucceeded(page, previousRow);

    // * The old post is gone and only one post remains
    await page.goto(`/${team.name}/channels/${channel.name}`);
    await page.reload();
    await expect(page.getByTestId('postView')).toHaveCount(1);
    await expect(page.getByTestId('postView').filter({hasText: postText})).toHaveCount(0);
}

export async function verifyPostNotDeleted(
    page: Page,
    team: Team,
    channel: Channel,
    postText: string,
    expectedNoOfPosts = 2,
) {
    await page.goto(`/${team.name}/channels/${channel.name}`);
    await expect(page.getByTestId('postView')).toHaveCount(expectedNoOfPosts);
    const matching = page.getByTestId('postView').filter({hasText: postText});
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
    const restoreConfig = await patchConfigWithRestore(adminClient, {ServiceSettings: {EnableUserAccessTokens: true}});

    const channel = await createChannelWithMember(pw, adminClient, team.id, user.id);
    const {token} = await adminClient.createUserAccessToken(adminUser.id, 'data retention e2e');
    if (!token) {
        throw new Error('Expected a token secret from createUserAccessToken');
    }

    await deleteAllCustomRetentionPolicies(adminClient);

    const {page} = await pw.testBrowser.login(adminUser);
    await gotoDataRetentionPage(page);

    return {adminClient, user, team, channel, token, page, restoreConfig};
}

/** Clicks Save on the custom policy form and returns the created policy from the API response. */
export async function saveCustomPolicyAndGetResponse(page: Page) {
    const created = waitForCreatePolicy(page);
    await saveCustomPolicy(page);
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
