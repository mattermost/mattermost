// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';

import {expect, test, type ChannelsPage} from '@mattermost/playwright-lib';

import {withoutRolePermissions} from './support';

async function openInfo(channelsPage: ChannelsPage, teamName: string, channelName: string) {
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    return channelsPage.openChannelInfo();
}

async function togglePressed(channelsPage: ChannelsPage, name: string) {
    const button = channelsPage.sidebarRight.container.getByRole('button', {name, exact: true});
    await expect(button).toHaveAttribute('aria-pressed', 'false');
    await button.click();
    await expect(button).toHaveAttribute('aria-pressed', 'true');
    await button.click();
    await expect(button).toHaveAttribute('aria-pressed', 'false');
}

/**
 * @objective Verify the channel info panel opens and shows the channel name.
 */
test('should be able to open the RHS', {tag: '@channel'}, async ({pw}) => {
    // # should be able to open the RHS
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-open', displayName: 'Info Open', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);

    // * Info is open for this channel
    await expect(rhs.container.getByText('Info', {exact: true}).first()).toBeVisible();
    await expect(rhs.container.getByText(channel.display_name).first()).toBeVisible();
});

/**
 * @objective Verify the channel info actions show their tooltips.
 */
test('should show correct tooltips for all buttons', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-tips', displayName: 'Info Tips', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    const tips: Array<[string, string]> = [
        ['Favorite', 'Add this channel to favorites'],
        ['Mute', 'Mute notifications for this channel'],
        ['Add People', 'Add team members to this channel'],
        ['Copy Link', 'Copy link to this channel'],
    ];

    for (const [label, tip] of tips) {
        // # Hover each action
        await rhs.container.getByText(label, {exact: true}).hover();

        // * Its tooltip is shown
        await expect(page.getByText(tip)).toBeVisible();
        await rhs.container.getByText('Info', {exact: true}).hover();
    }
});

/**
 * @objective Verify favorite can be toggled from channel info.
 */
test('should be able to toggle favorite on a channel', {tag: '@channel'}, async ({pw}) => {
    // # should be able to toggle favorite on a channel
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'info-favorite',
            displayName: 'Info Favorite',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openInfo(channelsPage, team.name, channel.name);
    await togglePressed(channelsPage, 'Favorite');
});

/**
 * @objective Verify mute can be toggled from channel info.
 */
test('should be able to toggle mute on a channel', {tag: '@channel'}, async ({pw}) => {
    // # should be able to toggle mute on a channel
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-mute', displayName: 'Info Mute', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openInfo(channelsPage, team.name, channel.name);
    await togglePressed(channelsPage, 'Mute');
});

/**
 * @objective Verify Add People from channel info opens the invite dialog.
 */
test('should be able to add people', {tag: '@channel'}, async ({pw}) => {
    // # should be able to add people
    // * Verify the outcome
    const {adminClient, adminUser, team} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-add', displayName: 'Info Add', type: 'O', unique: true}),
    );
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByText('Add People', {exact: true}).click();
    await channelsPage.getAddPeopleToChannelModal().toBeVisible();
});

/**
 * @objective Verify Add People is hidden when the user cannot manage channel members.
 */
test('should NOT be able to add people without permission', {tag: '@channel'}, async ({pw}) => {
    // # should NOT be able to add people without permission
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-no-add', displayName: 'Info No Add', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const restore = await withoutRolePermissions(adminClient, 'channel_user', [
        'manage_public_channel_members',
        'manage_private_channel_members',
    ]);

    try {
        const {channelsPage} = await pw.testBrowser.login(user);
        const rhs = await openInfo(channelsPage, team.name, channel.name);
        await expect(rhs.container.getByText('Add People', {exact: true})).not.toBeVisible();
    } finally {
        await restore();
    }
});

/**
 * @objective Verify Copy Link in channel info copies the channel URL and shows Copied.
 */
test('should be able to copy link', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-copy', displayName: 'Info Copy', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
    const rhs = await openInfo(channelsPage, team.name, channel.name);

    // # Copy the channel link
    await rhs.container.getByText('Copy Link', {exact: true}).click();

    // * The action confirms the copy and the clipboard holds the channel URL
    await expect(rhs.container.getByText('Copied', {exact: true})).toBeVisible();
    const copied = await page.evaluate(() => navigator.clipboard.readText());
    expect(copied).toContain(`/${team.name}/channels/${channel.name}`);
});

/**
 * @objective Verify channel info shows the channel purpose.
 */
test('should display purpose', {tag: '@channel'}, async ({pw}) => {
    // # should display purpose
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'info-purpose',
            displayName: 'Info Purpose',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.patchChannel(channel.id, {purpose: 'purpose for the tests'});

    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await expect(rhs.container.getByText('purpose for the tests')).toBeVisible();
});

/**
 * @objective Verify channel info shows the channel header.
 */
test('should display header', {tag: '@channel'}, async ({pw}) => {
    // # should display header
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-header', displayName: 'Info Header', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.patchChannel(channel.id, {header: 'header for the tests'});

    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await expect(rhs.container.getByText('header for the tests')).toBeVisible();
});

/**
 * @objective Verify a channel can be renamed from the About area of channel info.
 */
test('should be able to rename channel from About area', {tag: '@channel'}, async ({pw}) => {
    // # should be able to rename channel from About area
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-rename', displayName: 'Info Rename', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.updateChannelMemberSchemeRoles(channel.id, user.id, true, true);
    const nextUrl = `renamed-${pw.random.id()}`;

    const {channelsPage, page} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByRole('button', {name: 'Edit'}).first().click();
    const dialog = page.getByRole('dialog', {name: /rename channel/i});
    await expect(dialog.getByRole('heading', {name: /rename channel/i})).toBeVisible();
    await dialog.getByPlaceholder(/enter display name/i).fill('Renamed Channel');
    await dialog.getByRole('button', {name: 'Edit'}).click();
    await dialog.getByTestId('channelURLInput').fill(nextUrl);
    await dialog.getByRole('button', {name: 'Done'}).click();
    await dialog.getByRole('button', {name: /save/i}).click();

    // * The channel URL and header use the new name
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${nextUrl}`));
    await channelsPage.centerView.header.toHaveTitle('Renamed Channel');
});

function aboutAreaEditButton(rhs: Locator, content: string) {
    return rhs
        .locator('div')
        .filter({has: rhs.page().getByText(content, {exact: true})})
        .filter({has: rhs.page().getByRole('button', {name: 'Edit'})})
        .last()
        .getByRole('button', {name: 'Edit'});
}

for (const {field, input} of [
    {field: 'purpose', input: 'purposeInput'},
    {field: 'header', input: 'headerInput'},
] as const) {
    /**
     * @objective Verify editing the channel purpose or header from channel info opens Channel Settings
     * with that field focused, and that saving there updates channel info.
     */
    test(`should edit channel ${field} from About area in Channel Settings`, {tag: '@channel'}, async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: `info-edit-${field}`,
                displayName: `Info Edit ${field}`,
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.patchChannel(channel.id, {purpose: 'old purpose', header: 'old header'});

        const {channelsPage} = await pw.testBrowser.login(user);
        const rhs = await openInfo(channelsPage, team.name, channel.name);

        // # Click Edit next to the current value
        await aboutAreaEditButton(rhs.container, `old ${field}`).click();

        // * Channel Settings opens on the Info tab with the field focused and the caret at the end
        const modal = channelsPage.channelSettingsModal;
        await modal.toBeVisible();
        await expect(modal.infoTab).toHaveAttribute('aria-selected', 'true');
        const textbox = modal.infoSettings[input];
        await expect(textbox).toBeFocused();
        expect(await textbox.evaluate((el: HTMLTextAreaElement) => el.selectionStart)).toBe(`old ${field}`.length);

        // # Type a new value straight away and save
        await textbox.pressSequentially(' updated');
        await modal.infoSettings.save();
        await modal.close();

        // * Channel info shows the new value
        await expect(rhs.container.getByText(`old ${field} updated`, {exact: true})).toBeVisible();
    });
}

/**
 * @objective Verify editing a direct message header from channel info still uses the header modal,
 * since Channel Settings is not offered for direct messages.
 */
test('direct channel should edit header from About area in the header modal', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await userClient.createDirectChannel([user.id, other.id]);
    await userClient.patchChannel(dm.id, {header: 'old dm header'});

    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, dm);

    // # Click Edit next to the header
    await aboutAreaEditButton(rhs.container, 'old dm header').click();

    // * The header modal opens, not Channel Settings, and saving updates channel info
    await channelsPage.editChannelHeaderModal.toBeVisible();
    await expect(channelsPage.channelSettingsModal.container).not.toBeVisible();
    await channelsPage.editChannelHeaderModal.setHeader('new dm header');
    await expect(rhs.container.getByText('new dm header', {exact: true})).toBeVisible();
});

/**
 * @objective Verify Notification Preferences opens from channel info.
 */
test('should be able to manage notifications', {tag: '@channel'}, async ({pw}) => {
    // # should be able to manage notifications
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-notify', displayName: 'Info Notify', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Notification Preferences').click();
    await channelsPage.channelNotificationPreferencesModal.toBeVisible();
});

/**
 * @objective Verify Channel Settings opens from the channel info menu.
 */
test('should open Channel Settings from RHS menu', {tag: '@channel'}, async ({pw}) => {
    // # should open Channel Settings from RHS menu
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'info-settings',
            displayName: 'Info Settings',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Channel Settings').click();
    await channelsPage.channelSettingsModal.toBeVisible();
});

/**
 * @objective Verify Files in channel info opens the empty files list and Back returns to info.
 */
test('should be able to view files and come back', {tag: '@channel'}, async ({pw}) => {
    // # should be able to view files and come back
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-files', displayName: 'Info Files', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Files', {exact: true}).click();
    await expect(rhs.container.getByText('No files yet')).toBeVisible();
    await rhs.container.getByRole('button', {name: 'Back Icon'}).click();
    await expect(rhs.container.getByText('Info', {exact: true}).first()).toBeVisible();
    await expect(rhs.container.getByText(channel.display_name).first()).toBeVisible();
});

/**
 * @objective Verify pinned messages open from channel info and Back returns to info.
 */
test('should be able to view pinned message and come back', {tag: '@channel'}, async ({pw}) => {
    // # should be able to view pinned message and come back
    // * Verify the outcome
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'info-pinned', displayName: 'Info Pinned', type: 'O', unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const message = 'Hello channel info rhs spec';
    const post = await userClient.createPost({channel_id: channel.id, message});
    await userClient.pinPost(post.id);

    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Pinned messages').click();
    await expect(rhs.container.getByText(message).first()).toBeVisible();
    await rhs.container.getByRole('button', {name: 'Back Icon'}).click();
    await expect(rhs.container.getByText('Info', {exact: true}).first()).toBeVisible();
});

/**
 * @objective Verify members open from channel info and Back returns to info.
 */
test('should be able to view channel members and come back', {tag: '@channel'}, async ({pw}) => {
    // # should be able to view channel members and come back
    // * Verify the outcome
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'info-members',
            displayName: 'Info Members',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    const rhs = await openInfo(channelsPage, team.name, channel.name);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Members', {exact: true}).click();
    await expect(rhs.container.getByText(adminUser.username).first()).toBeVisible();
    await rhs.container.getByRole('button', {name: 'Back Icon'}).click();
    await expect(rhs.container.getByText('Info', {exact: true}).first()).toBeVisible();
    await expect(rhs.container.getByText(channel.display_name).first()).toBeVisible();
});

async function openConversationInfo(channelsPage: ChannelsPage, team: Team, channel: Channel) {
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();
    return channelsPage.openChannelInfo();
}

/**
 * @objective Verify favorite can be toggled on a group message.
 */
test('group channel should be able to toggle favorite', {tag: '@channel'}, async ({pw}) => {
    // # group channel should be able to toggle favorite
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openConversationInfo(channelsPage, team, gm);
    await togglePressed(channelsPage, 'Favorite');
});

/**
 * @objective Verify mute can be toggled on a group message.
 */
test('group channel should be able to toggle mute', {tag: '@channel'}, async ({pw}) => {
    // # group channel should be able to toggle mute
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openConversationInfo(channelsPage, team, gm);
    await togglePressed(channelsPage, 'Mute');
});

/**
 * @objective Verify Add People on a group message opens the direct-message dialog.
 */
test('group channel should be able to add people', {tag: '@channel'}, async ({pw}) => {
    // # group channel should be able to add people
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, gm);
    await rhs.container.getByText('Add People', {exact: true}).click();
    await channelsPage.directChannelsModal.toBeVisible();
});

/**
 * @objective Verify a group message does not offer Copy Link.
 */
test('group channel should NOT be able to copy link', {tag: '@channel'}, async ({pw}) => {
    // # group channel should NOT be able to copy link
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, gm);
    await expect(rhs.container.getByText('Copy Link', {exact: true})).not.toBeVisible();
});

/**
 * @objective Verify group message info lists the other participants.
 */
test('group channel should display other users', {tag: '@channel'}, async ({pw}) => {
    // # group channel should display other users
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, gm);
    await expect(rhs.container.getByText(otherA.username).first()).toBeVisible();
    await expect(rhs.container.getByText(otherB.username).first()).toBeVisible();
});

/**
 * @objective Verify group message info shows the conversation header.
 */
test('group channel should display header', {tag: '@channel'}, async ({pw}) => {
    // # group channel should display header
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    await adminClient.patchChannel(gm.id, {header: 'header for the tests'});
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, gm);
    await expect(rhs.container.getByText('header for the tests')).toBeVisible();
});

/**
 * @objective Verify Notification Preferences opens from group message info.
 */
test('group channel should be able to manage notifications', {tag: '@channel'}, async ({pw}) => {
    // # group channel should be able to manage notifications
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const otherA = await adminClient.createUser(await pw.random.user('gma'), '', '');
    const otherB = await adminClient.createUser(await pw.random.user('gmb'), '', '');
    await adminClient.addToTeam(team.id, otherA.id);
    await adminClient.addToTeam(team.id, otherB.id);
    const gm = await adminClient.createGroupChannel([user.id, otherA.id, otherB.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, gm);
    await rhs.container.getByTestId('channel_info_rhs-menu').getByText('Notification Preferences').click();
    await channelsPage.channelNotificationPreferencesModal.toBeVisible();
});

/**
 * @objective Verify favorite can be toggled on a direct message.
 */
test('direct channel should be able to toggle favorite', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should be able to toggle favorite
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openConversationInfo(channelsPage, team, dm);
    await togglePressed(channelsPage, 'Favorite');
});

/**
 * @objective Verify mute can be toggled on a direct message.
 */
test('direct channel should be able to toggle mute', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should be able to toggle mute
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await openConversationInfo(channelsPage, team, dm);
    await togglePressed(channelsPage, 'Mute');
});

/**
 * @objective Verify a direct message does not offer Add People.
 */
test('direct channel should NOT be able to add people', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should NOT be able to add people
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, dm);
    await expect(rhs.container.getByText('Add People', {exact: true})).not.toBeVisible();
});

/**
 * @objective Verify a direct message does not offer Copy Link.
 */
test('direct channel should NOT be able to copy link', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should NOT be able to copy link
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, dm);
    await expect(rhs.container.getByText('Copy Link', {exact: true})).not.toBeVisible();
});

/**
 * @objective Verify direct message info shows the other person's username and position.
 */
test('direct channel should display other user name and position', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should display other user name and position
    // * Verify the outcome
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.patchUser({id: other.id, position: 'Upside down'});
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, dm);
    await expect(rhs.container.getByText(other.username).first()).toBeVisible();
    await expect(rhs.container.getByText('Upside down')).toBeVisible();
});

/**
 * @objective Verify direct message info shows the conversation header.
 */
test('direct channel should display header', {tag: '@channel'}, async ({pw}) => {
    // # direct channel should display header
    // * Verify the outcome
    const {adminClient, userClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('dm'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await userClient.createDirectChannel([user.id, other.id]);
    await userClient.patchChannel(dm.id, {header: 'header for the tests'});
    const {channelsPage} = await pw.testBrowser.login(user);
    const rhs = await openConversationInfo(channelsPage, team, dm);
    await expect(rhs.container.getByText('header for the tests')).toBeVisible();
});
