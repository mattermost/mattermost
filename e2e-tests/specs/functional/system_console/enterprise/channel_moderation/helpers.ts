// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {addTeamToScheme} from '../scheme_helpers';

export const checkboxesTitleToIdMap = {
    ALL_USERS_MANAGE_PUBLIC_CHANNEL_MEMBERS:
        'all_users-public_channel-manage_public_channel_members_and_read_groups-checkbox',
    ALL_USERS_MANAGE_PRIVATE_CHANNEL_MEMBERS:
        'all_users-private_channel-manage_private_channel_members_and_read_groups-checkbox',
    CREATE_POSTS_GUESTS: 'create_post-guests',
    CREATE_POSTS_MEMBERS: 'create_post-members',
    POST_REACTIONS_GUESTS: 'create_reactions-guests',
    POST_REACTIONS_MEMBERS: 'create_reactions-members',
    MANAGE_MEMBERS_GUESTS: 'manage_members-guests',
    MANAGE_MEMBERS_MEMBERS: 'manage_members-members',
    CHANNEL_MENTIONS_MEMBERS: 'use_channel_mentions-members',
    CHANNEL_MENTIONS_GUESTS: 'use_channel_mentions-guests',
};

export const checkBoxes = [
    checkboxesTitleToIdMap.CREATE_POSTS_GUESTS,
    checkboxesTitleToIdMap.CREATE_POSTS_MEMBERS,
    checkboxesTitleToIdMap.POST_REACTIONS_GUESTS,
    checkboxesTitleToIdMap.POST_REACTIONS_MEMBERS,
    checkboxesTitleToIdMap.MANAGE_MEMBERS_MEMBERS,
    checkboxesTitleToIdMap.CHANNEL_MENTIONS_GUESTS,
    checkboxesTitleToIdMap.CHANNEL_MENTIONS_MEMBERS,
];

export const READ_ONLY_PLACEHOLDER = 'This channel is read-only. Only members with permission can post here.';

const CHANNELS_LIST_URL = /\/admin_console\/user_management\/channels$/;
const PERMISSIONS_URL = /\/admin_console\/user_management\/permissions\/?$/;

/**
 * Requires a license, enables guest accounts and builds a team with a channel, a member and a guest.
 * Returns a `restore` that puts the guest-accounts setting back.
 */
export async function setupChannelModeration(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    if (!adminUser) {
        throw new Error('Admin user not available');
    }

    const patched = await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'moderation', displayName: 'Moderation', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const guest = await pw.createNewUserProfile(adminClient, {prefix: 'guest'});
    await adminClient.addToTeam(team.id, guest.id);
    await adminClient.demoteUserToGuest(guest.id);
    await adminClient.addToChannel(guest.id, channel.id);

    return {adminClient, adminUser, team, channel, user, guest, restore: () => patched.restore()};
}

/** Logs in as the given user in a fresh browser context and opens the channel. */
export async function visitChannel(pw: PlaywrightExtended, user: UserProfile, channel: Channel, team: Team) {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

/** Searches the System Console channel list for the channel and opens its configuration page. */
export async function openChannelConfig(page: Page, channelName: string) {
    const search = page.locator('.DataGrid_searchBar').getByPlaceholder('Search');
    await search.fill(channelName);
    await search.press('Enter');
    await page.getByText('Edit', {exact: true}).click();
    await expect(page.getByTestId(checkboxesTitleToIdMap.CREATE_POSTS_MEMBERS)).toBeVisible();
}

/** Visits the channel configuration page of a channel in the System Console. */
export async function visitChannelConfigPage(page: Page, channel: Channel) {
    await page.goto('/admin_console/user_management/channels');
    await openChannelConfig(page, channel.name);
}

async function isCheckedPermission(page: Page, permission: string) {
    return page.getByTestId(permission).evaluate((el) => {
        if (el instanceof HTMLInputElement) {
            return el.checked || el.indeterminate;
        }
        return el.classList.contains('checked') || el.classList.contains('intermediate');
    });
}

async function isNativeCheckbox(page: Page, permission: string) {
    return page.getByTestId(permission).evaluate((el) => el instanceof HTMLInputElement);
}

/** Unchecks a permission; works for the native moderation checkboxes and the scheme permission widgets. */
export async function disablePermission(page: Page, permission: string) {
    const target = page.getByTestId(permission);
    await target.scrollIntoViewIfNeeded();
    if (await isCheckedPermission(page, permission)) {
        await target.click({force: true});
    }
    if (await isNativeCheckbox(page, permission)) {
        await expect(target).not.toBeChecked();
    } else {
        await expect(target).not.toHaveClass(/checked/);
    }
}

/** Checks a permission; works for the native moderation checkboxes and the scheme permission widgets. */
export async function enablePermission(page: Page, permission: string) {
    const target = page.getByTestId(permission);
    await target.scrollIntoViewIfNeeded();
    if (!(await isCheckedPermission(page, permission))) {
        await target.click({force: true});
    }
    if (await isNativeCheckbox(page, permission)) {
        await expect(target).toBeChecked();
    } else {
        await expect(target).toHaveClass(/checked/);
    }
}

export async function enableAllChannelModeratedPermissions(page: Page) {
    for (const id of checkBoxes) {
        const target = page.getByTestId(id);
        if (!(await target.isChecked())) {
            await target.click({force: true});
        }
    }
}

export async function disableAllChannelModeratedPermissions(page: Page) {
    for (const id of checkBoxes) {
        const target = page.getByTestId(id);
        if (await target.isChecked()) {
            await target.click({force: true});
        }
    }
}

/**
 * Saves the channel configuration and waits for the redirect to the channel list.
 * When `channelName` is given, reopens that channel's configuration afterwards.
 */
export async function saveConfigForChannel(page: Page, channelName: string | null = null, confirm = false) {
    const saveButton = page.getByTestId('saveSetting');
    if (!(await saveButton.isEnabled())) {
        return;
    }
    await saveButton.click();
    if (confirm) {
        await page.locator('#confirmModalButton').click();
    }
    await expect(page).toHaveURL(CHANNELS_LIST_URL);
    await expect(page.locator('.DataGrid_searchBar').getByPlaceholder('Search')).toBeVisible();

    if (channelName) {
        await openChannelConfig(page, channelName);
    }
}

/**
 * Saves a scheme. System scheme stays on the page and the button turns back to "Save";
 * team override schemes redirect to the permissions page (waitUntilConfigSaved = false).
 */
export async function saveConfigForScheme(page: Page, waitUntilConfigSaved = true, confirm = false) {
    // The team scheme page also renders the "Add" button of its team selector with the same test id
    const saveButton = page.locator('#saveSetting');
    if (await saveButton.isEnabled()) {
        await saveButton.click();
    }
    if (confirm) {
        await page.locator('#confirmModalButton').click();
    }
    if (waitUntilConfigSaved) {
        await expect(saveButton).toHaveText('Save');
    } else {
        await expect(page).toHaveURL(PERMISSIONS_URL);
    }
}

export async function goToSystemScheme(page: Page) {
    await page.goto('/admin_console/user_management/permissions/system_scheme');
    await expect(page.locator('.admin-console__header')).toHaveText('System Scheme');
}

/** Creates a team override scheme that applies to the team. */
export async function goToPermissionsAndCreateTeamOverrideScheme(page: Page, schemeName: string, team: Team) {
    await page.goto('/admin_console/user_management/permissions');
    await page.getByTestId('team-override-schemes-link').click();
    await page.locator('#scheme-name').fill(schemeName);
    await addTeamToScheme(page, team.display_name);
    await saveConfigForScheme(page, false);
}

/** Opens the permissions page and clicks edit or delete for a team override scheme. */
export async function deleteOrEditTeamScheme(page: Page, schemeDisplayName: string, editOrDelete: 'edit' | 'delete') {
    await page.goto('/admin_console/user_management/permissions');
    await page.getByTestId(`${schemeDisplayName}-${editOrDelete}`).click();
    if (editOrDelete === 'delete') {
        await page.locator('#confirmModalButton').click();
    }
}

/** Opens the channel members RHS from the channel header. */
export async function viewManageChannelMembersRHS(channelsPage: ChannelsPage) {
    await channelsPage.page.locator('.member-rhs__trigger').click();
    await expect(channelsPage.sidebarRight.container).toBeVisible();
}

/** Turns every channel-moderated permission on or off through the API. */
export async function enableDisableAllChannelModeratedPermissionsViaAPI(
    adminClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['adminClient'],
    channel: Channel,
    enable = true,
) {
    await adminClient.patchChannelModerations(channel.id, [
        {name: 'create_post', roles: {members: enable, guests: enable}},
        {name: 'create_reactions', roles: {members: enable, guests: enable}},
        {name: 'manage_members', roles: {members: enable}},
        {name: 'use_channel_mentions', roles: {members: enable, guests: enable}},
        {name: 'manage_bookmarks', roles: {members: enable}},
    ]);
}

/**
 * Posts @all, @here and @channel and checks whether the "notifications are disabled" system message
 * follows each one.
 */
export async function postChannelMentionsAndVerifySystemMessage(
    channelsPage: ChannelsPage,
    channelName: string,
    expectMessage: boolean,
) {
    for (const mention of ['@all', '@here', '@channel']) {
        const systemMessage = `Channel notifications are disabled in ${channelName}. The ${mention} did not trigger any notifications.`;
        await channelsPage.postMessage(`${mention} `);
        const lastPost = await channelsPage.getLastPost();

        if (expectMessage) {
            // * The last post is the system message informing the mention was not allowed
            await expect(lastPost.container).toContainText(systemMessage);
        } else {
            // * The mention is posted as typed and no system message is shown
            await expect(lastPost.container).toContainText(mention);
            await expect(lastPost.container).not.toContainText(systemMessage);
        }
    }
}

/** Hovers the last post and checks whether the add-reaction icon is offered. */
export async function expectReactionIconOnLastPost(channelsPage: ChannelsPage, visible: boolean) {
    const lastPost = await channelsPage.getLastPost();
    await lastPost.hover();
    const icon = lastPost.container.getByTestId('post-reaction-emoji-icon');
    if (visible) {
        await expect(icon).toBeVisible();
    } else {
        await expect(icon).toHaveCount(0);
    }
}

/** Creates a few posts in the channel so reactions have something to attach to. */
export async function seedPosts(
    adminClient: Awaited<ReturnType<PlaywrightExtended['initSetup']>>['adminClient'],
    channel: Channel,
    count = 3,
) {
    for (let i = 0; i < count; i++) {
        await adminClient.createPost({channel_id: channel.id, message: `test message ${i} ${Date.now()}`} as never);
    }
}
