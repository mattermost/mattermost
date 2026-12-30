// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * @objective E2E coverage for enforcing team permission rules: posting in the team's public and
 * private channels, other teams and DMs, file downloads, guests under a Members-only rule, and
 * channel read access.
 * @reference MM-73158
 */

import type {Client4} from '@mattermost/client';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {createPrivateChannel, createTeamAdmin} from './helpers';
import {
    TEAM_PERMISSION_POLICY_FLAGS,
    createClearanceUser,
    ensureClearanceField,
    expectComposerAllowed,
    expectComposerDenied,
    expectPostAllowed,
    expectPostDenied,
    loginClient,
    saveTeamPermissionRules,
    secretOnly,
} from './team_permission_policies_helpers';

const postingRules = [
    {name: 'Admin posting', role: 'team_admin' as const, expression: 'true', actions: ['channel_write_access']},
    {name: 'Channel posting', role: 'team_user' as const, expression: secretOnly, actions: ['channel_write_access']},
];

/**
 * Creates a team with the two posting rules, a private channel, a team admin, and members with
 * and without the Secret clearance, all in the private channel.
 */
async function setupPostingRules(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

    const {adminUser, adminClient, team} = await pw.initSetup();
    const field = await ensureClearanceField(adminClient);
    const publicMember = await createClearanceUser(adminClient, field, 'Public', team.id);
    const secretMember = await createClearanceUser(adminClient, field, 'Secret', team.id);
    const teamAdmin = await createTeamAdmin(adminClient, team.id);
    const privateChannel = await createPrivateChannel(adminClient, team.id);
    for (const user of [publicMember, secretMember, teamAdmin]) {
        await adminClient.addToChannel(user.id, privateChannel.id);
    }
    await saveTeamPermissionRules(adminClient, team, postingRules);
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');

    return {adminUser, adminClient, team, field, publicMember, secretMember, teamAdmin, privateChannel, townSquare};
}

/** Enables guest accounts and returns a function that puts back the value found. */
async function enableGuestAccounts(adminClient: Client4) {
    const config = await adminClient.getConfig();
    const previous = config.GuestAccountsSettings?.Enable ?? false;
    await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}} as any);
    return () => adminClient.patchConfig({GuestAccountsSettings: {Enable: previous}} as any);
}

/**
 * @objective Verify a member without the Secret clearance can't post in Town Square or a private team channel: the composer is disabled and an API post returns 403.
 */
test(
    'MM-73158_10 member failing the write rule cannot post in the team channels',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {team, publicMember, privateChannel, townSquare} = await setupPostingRules(pw);

        // # Open Town Square and the private channel as the member without Secret
        const {channelsPage} = await pw.testBrowser.login(publicMember);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the composer is disabled in Town Square
        await expectComposerDenied(channelsPage);

        // # Switch to the private channel
        await channelsPage.goto(team.name, privateChannel.name);
        await channelsPage.toBeVisible();

        // * Verify the composer is disabled there too
        await expectComposerDenied(channelsPage);

        // * Verify posting through the API is refused in both
        const client = await loginClient(pw, publicMember);
        await expectPostDenied(client, townSquare.id);
        await expectPostDenied(client, privateChannel.id);
    },
);

/**
 * @objective Verify a member with the Secret clearance and the team admin can post in Town Square and a private team channel.
 */
test(
    'MM-73158_11 matching member and team admin can post in the team channels',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {team, secretMember, teamAdmin, privateChannel, townSquare} = await setupPostingRules(pw);

        for (const user of [secretMember, teamAdmin]) {
            // # Open Town Square and the private channel
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify the composer is enabled in both
            await expectComposerAllowed(channelsPage);
            await channelsPage.goto(team.name, privateChannel.name);
            await channelsPage.toBeVisible();
            await expectComposerAllowed(channelsPage);

            // * Verify posting through the API works in both
            const client = await loginClient(pw, user);
            await expectPostAllowed(client, townSquare.id);
            await expectPostAllowed(client, privateChannel.id);
        }
    },
);

/**
 * @objective Verify the team's write rules don't apply to the same member in another team or in a DM.
 */
test(
    'MM-73158_12 member failing the write rule can post in another team and in a DM',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, adminClient, publicMember} = await setupPostingRules(pw);
        const otherTeam = await adminClient.createTeam({...(await pw.random.team()), type: 'O'} as any);
        await adminClient.addToTeam(otherTeam.id, publicMember.id);
        const otherTownSquare = await adminClient.getChannelByName(otherTeam.id, 'town-square');

        // # Open Town Square of the other team as the member without Secret
        const {channelsPage} = await pw.testBrowser.login(publicMember);
        await channelsPage.goto(otherTeam.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the composer is enabled
        await expectComposerAllowed(channelsPage);

        // * Verify posting in the other team and in a DM works
        const client = await loginClient(pw, publicMember);
        await expectPostAllowed(client, otherTownSquare.id);
        const dm = await client.createDirectChannel([publicMember.id, adminUser.id]);
        await expectPostAllowed(client, dm.id);
    },
);

/**
 * @objective Verify a team Download Files rule shows an attachment in a team channel as restricted to a member who doesn't match it.
 */
test(
    'MM-73158_13 download rule restricts an attachment for a non-matching member',
    {tag: '@team_settings'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

        const {adminClient, team} = await pw.initSetup();
        const field = await ensureClearanceField(adminClient);
        const member = await createClearanceUser(adminClient, field, 'Public', team.id);

        // # Post a file in Town Square with ABAC off, so a permission policy left on the server can't block
        // # the upload, then add a Members Download Files rule requiring Secret
        const abacWas = (await adminClient.getConfig()).AccessControlSettings?.EnableAttributeBasedAccessControl;
        await adminClient.patchConfig({AccessControlSettings: {EnableAttributeBasedAccessControl: false}} as any);
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const formData = new FormData();
        formData.set('channel_id', townSquare.id);
        formData.set('files', new Blob(['team file contents'], {type: 'text/plain'}), 'team_file.txt');
        const upload = await adminClient.uploadFile(formData);
        await adminClient.createPost({
            channel_id: townSquare.id,
            message: 'Team file',
            file_ids: [upload.file_infos[0].id],
        } as any);
        await adminClient.patchConfig({AccessControlSettings: {EnableAttributeBasedAccessControl: abacWas}} as any);
        await saveTeamPermissionRules(adminClient, team, [
            {
                name: 'Secret downloads',
                role: 'team_user',
                expression: secretOnly,
                actions: ['download_file_attachment'],
            },
        ]);

        // # Open Town Square as the member without Secret
        const {channelsPage} = await pw.testBrowser.login(member);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the attachment is shown as restricted
        const post = await channelsPage.centerView.getLastPost();
        await expect(post.container).toContainText('Team file');
        await post.toHaveFilesRedacted();
    },
);

/**
 * @objective Verify a guest in the team can't post when the team has only a Members write rule, even when the guest meets its condition.
 */
test('MM-73158_14 guest is denied posting under a Members-only write rule', {tag: '@team_settings'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

    const {adminClient, team} = await pw.initSetup();
    const restoreGuests = await enableGuestAccounts(adminClient);
    try {
        const field = await ensureClearanceField(adminClient);
        const guest = await createClearanceUser(adminClient, field, 'Secret', team.id);
        await adminClient.demoteUserToGuest(guest.id);
        const channel = await createPrivateChannel(adminClient, team.id);
        await adminClient.addToChannel(guest.id, channel.id);

        // # Add a Members-only write rule the guest's attribute satisfies
        await saveTeamPermissionRules(adminClient, team, [postingRules[1]]);

        // # Open the channel as the guest
        const {channelsPage} = await pw.testBrowser.login(guest);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the composer is disabled and an API post is refused
        await expectComposerDenied(channelsPage);
        await expectPostDenied(await loginClient(pw, guest), channel.id);
    } finally {
        await restoreGuests();
    }
});

/**
 * @objective Verify a team Channel Read Access rule removes a private team channel from a non-matching member's sidebar and denies its permalink.
 */
test(
    'MM-73158_15 read rule hides a private team channel and its permalink from a non-matching member',
    {tag: '@team_settings'},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensureFeatureFlag(TEAM_PERMISSION_POLICY_FLAGS);

        const {adminUser, adminClient, team} = await pw.initSetup();
        const field = await ensureClearanceField(adminClient);
        const member = await createClearanceUser(adminClient, field, 'Public', team.id);
        const channel = await createPrivateChannel(adminClient, team.id);
        await adminClient.addToChannel(member.id, channel.id);
        const post = await adminClient.createPost({channel_id: channel.id, message: 'Secret plans'} as any);

        // # Open the private channel as the member without Secret
        const {page, channelsPage} = await pw.testBrowser.login(member);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelLink = channelsPage.sidebarLeft.container.getByText(channel.display_name);
        await expect(channelLink).toBeVisible();

        // # Add a Members Channel Read Access rule requiring Secret, with team admins always allowed
        await saveTeamPermissionRules(adminClient, team, [
            {name: 'Admin reading', role: 'team_admin', expression: 'true', actions: ['channel_read_access']},
            {name: 'Secret reading', role: 'team_user', expression: secretOnly, actions: ['channel_read_access']},
        ]);

        // # Reload into a DM in the team, since the rule covers every team channel including Town Square
        await (await loginClient(pw, member)).createDirectChannel([member.id, adminUser.id]);
        await page.goto(`/${team.name}/messages/@${adminUser.username}`);
        await channelsPage.toBeVisible();

        // * Verify the private channel is gone from the sidebar
        await expect(channelsPage.sidebarLeft.container.getByText(adminUser.username).first()).toBeVisible();
        await expect(channelLink).toHaveCount(0);

        // # Open the permalink of a post in the private channel
        await page.goto(`/${team.name}/pl/${post.id}`);

        // * Verify the permalink shows no access
        await expect(
            page.getByText('Permalink belongs to a deleted message or to a channel to which you do not have access.'),
        ).toBeVisible({timeout: 15_000});
    },
);
