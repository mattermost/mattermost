// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {duration, expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

import {runLdapSyncAndWait} from '../../saml/ldap_sync_wait';
import {createLinkedLdapGroup, ldapGroupTags, provisionLdapUser, requireLdapGroups} from '../ldap_group_helpers';

async function setup(pw: PlaywrightExtended) {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, user, team} = await pw.initSetup();

    // # Create an LDAP user in a linked group, which does not allow mentions yet
    const {ldapUser, profile: boardUser} = await provisionLdapUser(pw, 'ldapboard');
    const board = await createLinkedLdapGroup(pw, adminClient, [ldapUser.username], 'board');
    await adminClient.patchGroup(board.group.id, {allow_reference: false});

    // # Add the group member to the team and its off-topic channel, then sync so the group has its member
    await adminClient.addToTeam(team.id, boardUser.id);
    const offTopic = await adminClient.getChannelByName(team.id, 'off-topic');
    await adminClient.addToChannel(boardUser.id, offTopic.id);
    await pw.setDefaultOnboardingPreferences(adminClient, boardUser.id);
    await runLdapSyncAndWait(adminClient);

    return {adminClient, adminUser, user, boardUser, ldapUser, team, group: board.group};
}

/** Saves the System Console page if there is something to save, and waits for the save to finish. */
async function saveConfig(page: Page) {
    const saveButton = page.locator('#saveSetting');
    if (await saveButton.isEnabled()) {
        await saveButton.click();
    }
    await expect(saveButton).toHaveText('Save');
}

/** Waits until the server reports the group's mention setting, so the page is not left before the save is stored. */
async function expectGroupReference(adminClient: PlaywrightClient4, groupId: string, allowReference: boolean) {
    await expect
        .poll(async () => (await adminClient.getGroup(groupId)).allow_reference, {timeout: duration.half_min})
        .toBe(allowReference);
}

async function openGroupPage(page: Page, groupId: string, memberEmail: string) {
    await page.goto(`/admin_console/user_management/groups/${groupId}`);

    // # Scroll the users list into view and wait for the member to load
    await page.locator('#group_users').scrollIntoViewIfNeeded();
    await expect(page.getByText(memberEmail)).toBeVisible();

    // * The page has finished loading the group, which resets the mention switch and name to their saved values
    await page.locator('#group_teams_and_channels').scrollIntoViewIfNeeded();
    await expect(page.locator('#group_teams_and_channels .group-teams-and-channels')).toBeVisible();
    await expect(page.locator('.group-teams-and-channels-loading')).toHaveCount(0);
    await page.locator('#group_profile').scrollIntoViewIfNeeded();
}

async function mentionGroup(channelsPage: ChannelsPage, teamName: string, groupName: string) {
    await channelsPage.goto(teamName, 'off-topic');
    await channelsPage.toBeVisible();
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.fill(`@${groupName}`);
    await postCreate.sendMessage();
}

/**
 * Types the start of the group's name and posts a mention of it, then checks what the mentioning user and a member of
 * the group see: with mentions enabled, the group is suggested and the mention renders as a link for the mentioner and
 * as a highlighted mention for the member.
 */
async function assertGroupMentionEnabled(
    mentioner: ChannelsPage,
    member: ChannelsPage,
    teamName: string,
    groupName: string,
) {
    const suggestion = groupName.substring(0, groupName.length - 1);

    // # Type the start of the group name in the message box
    await mentioner.goto(teamName, 'off-topic');
    await mentioner.toBeVisible();
    const {postCreate} = mentioner.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${suggestion}`);

    // * Verify the group is suggested under Group Mentions
    await expect(postCreate.suggestionList).toBeVisible();
    await expect(postCreate.suggestionList).toContainText('Group Mentions');
    await expect(postCreate.suggestionList).toContainText(`@${groupName}`);

    // # Post a mention of the group
    await mentionGroup(mentioner, teamName, groupName);

    // * Verify the post shows the mention as a group mention link
    const lastPost = await mentioner.getLastPost();
    await expect(lastPost.container.locator('.group-mention-link')).toBeVisible();
    await expect(lastPost.container.locator('.group-mention-link')).toContainText(`@${groupName}`);

    // # As a member of the group, open the channel
    await member.goto(teamName, 'off-topic');
    await member.toBeVisible();

    // * Verify the mention is highlighted for the member
    const memberLastPost = await member.getLastPost();
    await expect(memberLastPost.container.locator('.mention--highlight')).toBeVisible();
    await expect(memberLastPost.container.locator('.mention--highlight')).toContainText(`@${groupName}`);
}

/**
 * The counterpart of assertGroupMentionEnabled: the group is not suggested, and the posted `@name` is plain text for
 * both the mentioner and a member of the group.
 */
async function assertGroupMentionDisabled(
    mentioner: ChannelsPage,
    member: ChannelsPage,
    teamName: string,
    groupName: string,
) {
    const suggestion = groupName.substring(0, groupName.length - 1);

    // # Type the start of the group name in the message box
    await mentioner.goto(teamName, 'off-topic');
    await mentioner.toBeVisible();
    const {postCreate} = mentioner.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${suggestion}`);

    // * Verify the group is not suggested
    await expect(postCreate.suggestionList).toHaveCount(0);

    // # Post a mention of the group
    await mentionGroup(mentioner, teamName, groupName);

    // * Verify the post shows the text without a group mention link
    const lastPost = await mentioner.getLastPost();
    await expect(lastPost.container).toContainText(`@${groupName}`);
    await expect(lastPost.container.locator('.group-mention-link')).toHaveCount(0);

    // # As a member of the group, open the channel
    await member.goto(teamName, 'off-topic');
    await member.toBeVisible();

    // * Verify the mention is not highlighted for the member
    const memberLastPost = await member.getLastPost();
    await expect(memberLastPost.container).toContainText(`@${groupName}`);
    await expect(memberLastPost.container.locator('.mention--highlight')).toHaveCount(0);
}

/**
 * @objective Verify group mentions can be enabled and disabled, with a custom mention name, from the group page.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Can enable and disable group mentions with a custom name for a group', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, adminUser, boardUser, ldapUser, team, group} = await setup(pw);
    const groupName = `board_test_case_${Date.now()}`;
    const admin = await pw.testBrowser.login(adminUser);
    const member = await pw.testBrowser.login(boardUser);

    // # As admin, open the group page and enable group mentions
    await openGroupPage(admin.page, group.id, ldapUser.email);
    const mentionSwitch = admin.page.getByTestId('allowReferenceSwitch-button');
    // The switch input is hidden behind its track, so it is toggled from the keyboard instead of by a click
    await expect(mentionSwitch).not.toBeChecked();
    await mentionSwitch.press('Space');
    await expect(mentionSwitch).toBeChecked();

    // # Give the group a custom name different from its display name, and save
    await admin.page.locator('#groupMention').getByRole('textbox').fill(groupName);
    await saveConfig(admin.page);
    await expectGroupReference(adminClient, group.id, true);

    // * Verify the mention works, since the group is enabled and a sysadmin may always mention it
    await assertGroupMentionEnabled(admin.channelsPage, member.channelsPage, team.name, groupName);

    // # As admin, open the group page and disable group mentions
    await openGroupPage(admin.page, group.id, ldapUser.email);

    // * The saved setting is shown before the switch is turned off
    await expect(mentionSwitch).toBeChecked();
    await mentionSwitch.press('Space');
    await expect(mentionSwitch).not.toBeChecked();
    await saveConfig(admin.page);
    await expectGroupReference(adminClient, group.id, false);

    // * Verify the mention does nothing since the group is disabled, even though the sysadmin may mention groups
    await assertGroupMentionDisabled(admin.channelsPage, member.channelsPage, team.name, groupName);
});

/**
 * @objective Verify a regular user can only mention a group while the use_group_mentions permission is granted.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Can restrict users from mentioning a group through the use_group_mentions permission',
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {adminClient, user, boardUser, team, group} = await setup(pw);
        const groupName = `board_test_case_${Date.now()}`;

        // # Allow mentions of the group by name
        await adminClient.patchGroup(group.id, {allow_reference: true, name: groupName});

        const regular = await pw.testBrowser.login(user);
        const member = await pw.testBrowser.login(boardUser);

        // * Verify the mention works, since the group is enabled and the user has the permission (roles are reset
        // before every test, which grants it to every channel member)
        await assertGroupMentionEnabled(regular.channelsPage, member.channelsPage, team.name, groupName);

        // # Take the permission to mention groups away from all channel members
        const channelUserRole = await adminClient.getRoleByName('channel_user');
        await adminClient.patchRole(channelUserRole.id, {
            permissions: channelUserRole.permissions.filter((permission) => permission !== 'use_group_mentions'),
        });

        // * Verify the mention does nothing since the user lacks the permission
        await assertGroupMentionDisabled(regular.channelsPage, member.channelsPage, team.name, groupName);
    },
);
