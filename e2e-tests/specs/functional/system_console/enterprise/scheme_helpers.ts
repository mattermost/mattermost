// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {Locator, Page} from '@playwright/test';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect} from '@mattermost/playwright-lib';

export type PermissionCheck = (
    pw: PlaywrightExtended,
    user: UserProfile,
    team: Team,
    channel: Channel,
) => Promise<void>;

/**
 * Sets the user as a regular system user with the given team and channel scheme roles.
 */
export async function setUserTeamAndChannelMemberships(
    adminClient: Client4,
    user: UserProfile,
    team: Team,
    channel: Channel,
    {channelAdmin = false, teamAdmin = false}: {channelAdmin?: boolean; teamAdmin?: boolean} = {},
) {
    await adminClient.updateUserRoles(user.id, 'system_user');
    await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, teamAdmin);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, channelAdmin);
}

export function permissionCheckbox(page: Page, testId: string): Locator {
    return page.getByTestId(testId);
}

export async function expectPermission(page: Page, testId: string, checked: boolean) {
    const checkbox = permissionCheckbox(page, testId);
    if (checked) {
        await expect(checkbox).toHaveClass(/(^|\s)checked(\s|$)/);
    } else {
        await expect(checkbox).not.toHaveClass(/(^|\s)checked(\s|$)/);
    }
}

/**
 * Clicks the permission checkbox only when it is not already in the wanted state.
 */
export async function setPermission(page: Page, testId: string, checked: boolean) {
    const checkbox = permissionCheckbox(page, testId);
    await expect(checkbox).toBeVisible();
    const isChecked = /(^|\s)checked(\s|$)/.test((await checkbox.getAttribute('class')) ?? '');
    if (isChecked !== checked) {
        await checkbox.click();
    }
    await expectPermission(page, testId, checked);
}

/**
 * Posts "@here " as the logged-in user and verifies whether the channel-mentions
 * system warning is shown.
 */
export async function checkChannelMentionsPermission(
    pw: PlaywrightExtended,
    user: UserProfile,
    team: Team,
    channel: Channel,
    enabled: boolean,
) {
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Type @here and post it to the channel
    await channelsPage.postMessage('@here ');

    const lastPost = await channelsPage.getLastPost();
    if (enabled) {
        // * The last post is not a system message about disabled channel notifications
        await expect(lastPost.container).not.toContainText('Channel notifications are disabled');
    } else {
        // * The last post is the system message informing the user that channel mentions are not allowed
        await expect(channelsPage.centerView.container.getByTestId('postView').last()).toContainText(
            'Channel notifications are disabled',
        );
    }
}

/**
 * Verifies the post textbox is enabled (and posting works) or disabled.
 */
export async function checkCreatePostPermission(
    pw: PlaywrightExtended,
    user: UserProfile,
    team: Team,
    channel: Channel,
    enabled: boolean,
) {
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    const input = channelsPage.centerView.postCreate.input;
    if (enabled) {
        // # Post a message
        await expect(input).toBeEnabled();
        await channelsPage.postMessage('test');
        const lastPost = await channelsPage.getLastPost();

        // * The message is posted
        await expect(lastPost.container).toContainText('test');
    } else {
        // * The post textbox is disabled
        await expect(input).toBeDisabled();
    }
}

/**
 * Deletes every existing team override scheme so a test starts from a known state.
 */
export async function deleteExistingTeamSchemes(adminClient: Client4) {
    const schemes = await adminClient.getSchemes('team', 0, 200);
    for (const scheme of schemes) {
        await adminClient.deleteScheme(scheme.id);
    }
}

/**
 * Assigns a team to the team override scheme being edited, using the "Add Teams" modal.
 */
export async function addTeamToScheme(page: Page, teamDisplayName: string) {
    await page.getByTestId('add-teams').click();
    await page.locator('#selectItems input').fill(teamDisplayName);
    await page.locator('#multiSelectList .more-modal__row').filter({hasText: teamDisplayName}).first().click();
    await page.locator('#saveItems').click();
}
