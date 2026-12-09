// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {withoutRolePermissions} from './support';

/**
 * @objective Verify promoting the current user to channel admin shows Manage in the members list without a refresh.
 */
test(
    'MM-T4174 User role to channel admin/member updates channel member modal immediately without refresh',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'role-live', displayName: 'Role Live', type: 'O', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, false);
        const restore = await withoutRolePermissions(adminClient, 'channel_user', [
            'manage_public_channel_members',
            'manage_private_channel_members',
            'manage_public_channel_properties',
            'manage_private_channel_properties',
        ]);

        try {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            await channelsPage.page.locator('#member_rhs').click();

            // * A regular member does not see Manage
            await expect(channelsPage.sidebarRight.manageMembersButton).not.toBeVisible();

            // # Promote them to channel admin
            await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);

            // * Manage appears without reloading
            await expect(channelsPage.sidebarRight.manageMembersButton).toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify promoting a user to system admin reveals member role actions, and demoting hides them after reload.
 */
test('MM-20164 - Going from a Member to an Admin should update the modal', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);

    // # Promote the user to system admin and open members
    await adminClient.updateUserRoles(user.id, 'system_user system_admin');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await page.reload();
    await channelsPage.toBeVisible();
    await page.locator('#member_rhs').click();
    await channelsPage.sidebarRight.manageMembersButton.click();

    // * Member role actions are available
    await expect(channelsPage.sidebarRight.container.getByText('Member', {exact: true}).first()).toBeVisible();
    await channelsPage.sidebarRight.close();

    // # Demote the user and sign in again so the session roles refresh
    await adminClient.updateUserRoles(user.id, 'system_user');
    const demoted = await pw.testBrowser.login(user);
    await demoted.channelsPage.goto(team.name, 'town-square');
    await demoted.channelsPage.toBeVisible();
    await demoted.page.locator('#member_rhs').click();
    await demoted.channelsPage.sidebarRight.manageMembersButton.click();

    // * Town Square members can still open Manage, but a regular member has no role menu
    await expect(demoted.channelsPage.sidebarRight.container.getByText('Member', {exact: true})).toHaveCount(0);
});
