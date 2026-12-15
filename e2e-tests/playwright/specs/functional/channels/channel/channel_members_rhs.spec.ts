// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

import {withoutRolePermissions} from './support';

const memberPermissions = [
    'manage_public_channel_members',
    'manage_private_channel_members',
    'manage_public_channel_properties',
    'manage_private_channel_properties',
];

async function openMembersFromInfo(channelsPage: ChannelsPage, team: Team, channel: Channel) {
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.openChannelInfo();
    await channelsPage.sidebarRight.container.getByRole('button', {name: 'Members'}).click();
    await expect(channelsPage.sidebarRight.container.getByText('Members', {exact: true}).first()).toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText(channel.display_name).first()).toBeVisible();
}

/**
 * @objective Verify the members list opens from channel info.
 */
test('should be able to open the RHS from channel info', {tag: '@channel'}, async ({pw}) => {
    // # should be able to open the RHS from channel info
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-info',
            displayName: 'Members Info',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);
});

/**
 * @objective Verify the members list opens from the member count in the channel header.
 */
test('should be able to open the RHS from the members icon', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-icon',
            displayName: 'Members Icon',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open members from the header
    await channelsPage.page.locator('#member_rhs').click();

    // * The members list shows the channel
    await expect(channelsPage.sidebarRight.container.getByText('Members', {exact: true}).first()).toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText(channel.display_name).first()).toBeVisible();
});

/**
 * @objective Verify the members list shows how many people are in the channel.
 */
test('should display the number of members', {tag: '@channel'}, async ({pw}) => {
    // # should display the number of members
    const {adminClient, team, user} = await pw.initSetup();
    const extra = await adminClient.createUser(await pw.random.user('extra'), '', '');
    await adminClient.addToTeam(team.id, extra.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-count',
            displayName: 'Members Count',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(extra.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);

    // * Creator plus the two added members
    await expect(channelsPage.sidebarRight.container.getByText('3 members')).toBeVisible();
});

/**
 * @objective Verify opening a direct message from the members list closes the members RHS.
 */
test('should go back to previous RHS when switching from a channel to a DM', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dmback'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-back',
            displayName: 'Members Back',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createDirectChannel([user.id, other.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);

    // # Open the direct message
    await channelsPage.goto(team.name, `@${other.username}`);

    // * The members RHS closes when the conversation changes
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
});

/**
 * @objective Verify opening a direct message from the header member button closes the RHS.
 */
test('should close the RHS when switching from a channel to a DM', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dmclose'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-close',
            displayName: 'Members Close',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.createDirectChannel([user.id, other.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.page.locator('#member_rhs').click();
    await expect(channelsPage.sidebarRight.container.getByText('Members', {exact: true}).first()).toBeVisible();

    // # Open the direct message
    await channelsPage.goto(team.name, `@${other.username}`);

    // * The RHS closes
    await expect(channelsPage.sidebarRight.container).not.toBeVisible();
});

/**
 * @objective Verify member search appears once a channel has 20 or more members and filters the list.
 */
test('should display search when number of members is 20 or above', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-search',
            displayName: 'Members Search',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const people = [];
    for (let i = 0; i < 20; i++) {
        people.push(adminClient.createUser(await pw.random.user(`m${i}`), '', ''));
    }
    const created = await Promise.all(people);
    for (const person of created) {
        await adminClient.addToTeam(team.id, person.id);
        await adminClient.addToChannel(person.id, channel.id);
    }

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);
    const search = channelsPage.sidebarRight.container.getByTestId('channel-member-rhs-search');

    // # Search for one member
    await expect(search).toBeVisible();
    await search.fill(created[0].username);

    // * That member is shown and another member is not
    await expect(channelsPage.sidebarRight.container.getByText(created[0].username).first()).toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText(created[1].username)).toHaveCount(0);

    // # Clear the search
    await channelsPage.sidebarRight.container.getByLabel('cancel members search').click();
    await expect(channelsPage.sidebarRight.container.getByText(created[0].username).first()).toBeVisible();
});

/**
 * @objective Verify a deactivated member disappears from the members list.
 */
test('should hide deactivated members', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-hide',
            displayName: 'Members Hide',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const extra = await adminClient.createUser(await pw.random.user('gone'), '', '');
    await adminClient.addToTeam(team.id, extra.id);
    await adminClient.addToChannel(extra.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);
    await expect(channelsPage.sidebarRight.container.getByText(extra.username).first()).toBeVisible();

    // # Deactivate the member
    await adminClient.updateUserActive(extra.id, false);

    // * They are no longer listed
    await expect(channelsPage.sidebarRight.container.getByText(extra.username)).toHaveCount(0);
});

/**
 * @objective Verify an admin can open the members list from the channel menu.
 */
test('should be able to open the RHS from the channel menu as an admin', {tag: '@channel'}, async ({pw}) => {
    // # should be able to open the RHS from the channel menu as an admin
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-menu-admin',
            displayName: 'Members Menu Admin',
            type: 'O',
            unique: true,
        }),
    );

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.members.click();

    // * The members list shows the channel
    await expect(channelsPage.sidebarRight.container.getByText('Members', {exact: true}).first()).toBeVisible();
    await expect(channelsPage.sidebarRight.container.getByText(channel.display_name).first()).toBeVisible();
});

/**
 * @objective Verify an admin can open the invite dialog from the members list.
 */
test('should be able to invite new members', {tag: '@channel'}, async ({pw}) => {
    // # should be able to invite new members
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-invite',
            displayName: 'Members Invite',
            type: 'O',
            unique: true,
        }),
    );

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await openMembersFromInfo(channelsPage, team, channel);
    await channelsPage.sidebarRight.addMembersButton.click();

    // * The add-people dialog opens
    await channelsPage.getAddPeopleToChannelModal().toBeVisible();
});

/**
 * @objective Verify an admin can promote and demote a channel member from the members list.
 */
test('should be able to manage members', {tag: '@channel'}, async ({pw}) => {
    // * Verify the outcome
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-manage',
            displayName: 'Members Manage',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await openMembersFromInfo(channelsPage, team, channel);
    await channelsPage.sidebarRight.manageMembersButton.click();
    const row = channelsPage.sidebarRight.container.getByTestId(`memberline-${user.id}`);

    // # Promote the member
    await row.getByText('Member', {exact: true}).click();
    await page.getByRole('menuitem', {name: 'Make Channel Admin'}).click();

    // # Demote them again
    await expect(row.getByText('Admin', {exact: true})).toBeVisible();
    await row.getByText('Admin', {exact: true}).click();
    await page.getByRole('menuitem', {name: 'Make Channel Member'}).click();
    await expect(row.getByText('Member', {exact: true})).toBeVisible();
});

/**
 * @objective Verify a member can open the members list from the channel menu.
 */
test('should be able to open the RHS from the channel menu as a non-admin', {tag: '@channel'}, async ({pw}) => {
    // # should be able to open the RHS from the channel menu as a non-admin
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-menu-user',
            displayName: 'Members Menu User',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const restore = await withoutRolePermissions(adminClient, 'channel_user', memberPermissions);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        await expect(channelsPage.sidebarRight.container.getByText('Members', {exact: true}).first()).toBeVisible();
        await expect(channelsPage.sidebarRight.container.getByText(channel.display_name).first()).toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a member without manage-members permission cannot invite people.
 */
test('should not be able to invite new members', {tag: '@channel'}, async ({pw}) => {
    // # should not be able to invite new members
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-no-invite',
            displayName: 'Members No Invite',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const restore = await withoutRolePermissions(adminClient, 'channel_user', memberPermissions);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await openMembersFromInfo(channelsPage, team, channel);
        await expect(channelsPage.sidebarRight.addMembersButton).not.toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify a member without manage-members permission cannot manage roles.
 */
test('should not be able to manage members', {tag: '@channel'}, async ({pw}) => {
    // # should not be able to manage members
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-no-manage',
            displayName: 'Members No Manage',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const restore = await withoutRolePermissions(adminClient, 'channel_user', memberPermissions);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        await openMembersFromInfo(channelsPage, team, channel);
        await expect(channelsPage.sidebarRight.manageMembersButton).not.toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify member search finds a user who is not in the initially rendered list.
 */
test('should be able to find users not in the initial list', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'members-deep-search',
            displayName: 'Members Deep Search',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    // The members list loads 100 profiles per page, so the last username stays off the first page.
    const created = [];
    for (let start = 0; start < 101; start += 20) {
        const chunk = [];
        for (let i = start; i < Math.min(start + 20, 101); i++) {
            chunk.push(adminClient.createUser(await pw.random.user(`deep${i}`), '', ''));
        }
        created.push(...(await Promise.all(chunk)));
    }
    for (const person of created) {
        await adminClient.addToTeam(team.id, person.id);
        await adminClient.addToChannel(person.id, channel.id);
    }
    const last = await adminClient.createUser(await pw.random.user('zzzzzzz'), '', '');
    await adminClient.addToTeam(team.id, last.id);
    await adminClient.addToChannel(last.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    await openMembersFromInfo(channelsPage, team, channel);

    // * The last username is not in the first page of members
    await expect(channelsPage.sidebarRight.container.getByText(last.username)).toHaveCount(0);

    // # Search for them
    await channelsPage.sidebarRight.container.getByTestId('channel-member-rhs-search').fill(last.username);

    // * The search finds them
    await expect(channelsPage.sidebarRight.container.getByText(last.username).first()).toBeVisible();
});
