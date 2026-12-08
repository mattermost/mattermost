// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

import {withRolePermissions, withoutRolePermissions} from './support';

const convertPermission = 'convert_public_channel_to_private';

async function openInfo(channelsPage: ChannelsPage) {
    const settings = await channelsPage.openChannelSettings();
    const info = await settings.openInfoTab();
    return {settings, info};
}

function privateButton(channelsPage: ChannelsPage) {
    return channelsPage.channelSettingsModal.container.locator('#public-private-selector-button-P');
}

function publicButton(channelsPage: ChannelsPage) {
    return channelsPage.channelSettingsModal.container.locator('#public-private-selector-button-O');
}

async function convertToPrivate(channelsPage: ChannelsPage) {
    const {settings, info} = await openInfo(channelsPage);
    await expect(privateButton(channelsPage)).not.toHaveClass(/disabled/);
    await info.selectPrivate();
    await info.save();
    await info.convertConfirmModal.toBeVisible();
    await info.convertConfirmModal.confirm();
    await expect(info.saveChangesPanel).toContainText('Settings saved');
    await settings.close();
}

async function expectPrivateInSidebar(channelsPage: ChannelsPage, channel: Channel) {
    await expect(channelsPage.sidebarLeft.item(channel.name).locator('.icon-lock-outline')).toBeVisible();
}

/**
 * @objective Verify a member with permission can convert a public channel to private.
 */
test('MM-T3348-1 - Can convert a public channel to private', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const restore = await withRolePermissions(adminClient, 'channel_user', [convertPermission]);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'public-to-private',
            displayName: 'Public To Private',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Convert the channel to private
        await convertToPrivate(channelsPage);

        // * The sidebar shows the private icon
        await expectPrivateInSidebar(channelsPage, channel);
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a channel that was converted to private cannot be converted back to public.
 */
test('MM-T3348-5 - Cannot convert a private channel back to public', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const restore = await withRolePermissions(adminClient, 'channel_user', [convertPermission]);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'stays-private',
            displayName: 'Stays Private',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Convert the channel to private
        await convertToPrivate(channelsPage);
        await expectPrivateInSidebar(channelsPage, channel);

        // # Reopen channel settings
        const {settings} = await openInfo(channelsPage);

        // * The public option is disabled
        await expect(publicButton(channelsPage)).toHaveClass(/disabled/);
        await settings.close();
    } finally {
        await restore();
    }
});

async function expectPublicDisabled(
    login: (person: UserProfile) => Promise<{channelsPage: ChannelsPage}>,
    user: UserProfile,
    teamName: string,
    channel: Channel,
) {
    const {channelsPage} = await login(user);
    await channelsPage.goto(teamName, channel.name);
    await channelsPage.toBeVisible();
    const {settings} = await openInfo(channelsPage);
    await expect(publicButton(channelsPage)).toHaveClass(/disabled/);
    await settings.close();
}

/**
 * @objective Verify a system admin cannot convert a private channel back to public.
 */
test('MM-T3350-1 - System admin cannot convert a private channel to public', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'sysadmin-private',
            displayName: 'Sysadmin Private',
            type: 'P',
            unique: true,
        }),
    );

    // # Open the private channel as the system admin
    await expectPublicDisabled((person) => pw.testBrowser.login(person), adminUser, team.name, channel);
});

/**
 * @objective Verify a channel admin cannot convert a private channel back to public.
 */
test('MM-T3350-2 - Channel admin cannot convert a private channel to public', {tag: '@channel'}, async ({pw}) => {
    // # Channel admin cannot convert a private channel to public
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'channel-admin-private',
            displayName: 'Channel Admin Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

    await expectPublicDisabled((person) => pw.testBrowser.login(person), user, team.name, channel);
});

/**
 * @objective Verify a team admin cannot convert a private channel back to public.
 */
test('MM-T3350-3 - Team admin cannot convert a private channel to public', {tag: '@channel'}, async ({pw}) => {
    // # Team admin cannot convert a private channel to public
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'team-admin-private',
            displayName: 'Team Admin Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    await expectPublicDisabled((person) => pw.testBrowser.login(person), user, team.name, channel);
});

/**
 * @objective Verify a regular member cannot convert a private channel back to public.
 */
test('MM-T3350-4 - Regular user cannot convert a private channel to public', {tag: '@channel'}, async ({pw}) => {
    // # Regular user cannot convert a private channel to public
    // * Verify the outcome
    const {adminClient, team} = await pw.initSetup();
    const regular = await pw.createNewUserProfile(adminClient, {prefix: 'regular'});
    await adminClient.addToTeam(team.id, regular.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'regular-private',
            displayName: 'Regular Private',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(regular.id, channel.id);

    await expectPublicDisabled((person) => pw.testBrowser.login(person), regular, team.name, channel);
});

/**
 * @objective Verify a regular member cannot convert a public channel to private without that permission.
 */
test(
    'MM-T3348-2 - Regular user without permission cannot convert public to private',
    {tag: '@channel'},
    async ({pw}) => {
        // # Regular user without permission cannot convert public to private
        const {adminClient, team} = await pw.initSetup();
        const restore = await withoutRolePermissions(adminClient, 'channel_user', [convertPermission]);
        const regular = await pw.createNewUserProfile(adminClient, {prefix: 'regular'});
        await adminClient.addToTeam(team.id, regular.id);
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'no-convert',
                displayName: 'No Convert',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(regular.id, channel.id);

        try {
            const {channelsPage} = await pw.testBrowser.login(regular);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            const {settings} = await openInfo(channelsPage);

            // * The private option is disabled
            await expect(privateButton(channelsPage)).toHaveClass(/disabled/);
            await settings.close();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a team admin can convert a public channel to private with the default team-admin permission.
 */
test('MM-T3348-3 - Team admin can convert public to private by default', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'team-admin-convert',
            displayName: 'Team Admin Convert',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Convert the channel
    await convertToPrivate(channelsPage);

    // * The sidebar shows the private icon
    await expectPrivateInSidebar(channelsPage, channel);
});

/**
 * @objective Verify a team admin cannot convert a public channel to private after that permission is removed.
 */
test('MM-T3348-4 - Team admin cannot convert when permission is removed', {tag: '@channel'}, async ({pw}) => {
    // # Team admin cannot convert when permission is removed
    const {adminClient, team, user} = await pw.initSetup();
    const restore = await withoutRolePermissions(adminClient, 'team_admin', [convertPermission]);
    await adminClient.updateTeamMemberSchemeRoles(team.id, user.id, true, true);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'team-admin-blocked',
            displayName: 'Team Admin Blocked',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const {settings} = await openInfo(channelsPage);

        // * The private option is disabled
        await expect(privateButton(channelsPage)).toHaveClass(/disabled/);
        await settings.close();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a channel admin can convert a public channel to private when members have that permission.
 */
test(
    'MM-T3349-1 - Channel admin can convert public to private when permission is enabled',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const restore = await withRolePermissions(adminClient, 'channel_user', [convertPermission]);
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'channel-admin-convert',
                displayName: 'Channel Admin Convert',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

        try {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Convert the channel
            await convertToPrivate(channelsPage);

            // * The sidebar shows the private icon
            await expectPrivateInSidebar(channelsPage, channel);
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a channel admin cannot convert a public channel to private when that permission is removed.
 */
test(
    'MM-T3349-2 - Channel admin cannot convert public to private when permission is removed',
    {tag: '@channel'},
    async ({pw}) => {
        // # Channel admin cannot convert public to private when permission is removed
        const {adminClient, team, user} = await pw.initSetup();
        const restoreUser = await withoutRolePermissions(adminClient, 'channel_user', [convertPermission]);
        const restoreTeam = await withoutRolePermissions(adminClient, 'team_admin', [convertPermission]);
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'channel-admin-blocked',
                displayName: 'Channel Admin Blocked',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

        try {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            const {settings} = await openInfo(channelsPage);

            // * The private option is disabled
            await expect(privateButton(channelsPage)).toHaveClass(/disabled/);
            await settings.close();
        } finally {
            await restoreUser();
            await restoreTeam();
        }
    },
);
