// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify Alt+Up moves to the previous sidebar channel and wraps from the top to the direct message.
 */
test('MM-T1229 moves to the previous channel with Alt+Up', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, adminUser, user, userClient, team} = await pw.initSetup();
    const config = await adminClient.getConfig();
    const previousThreads = config.ServiceSettings.CollapsedThreads;
    const channels = await sidebarChannels(adminClient, userClient, user.id, adminUser.id, team.id);

    try {
        // # Hide the threads link so the sidebar is only channels and the direct message
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, `@${adminUser.username}`);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle(adminUser.username);

        // # Walk up the sidebar: Town Square, Off-Topic, private, then the public channel at the top
        await moveTo(page, channelsPage, team.name, channels.townSquare, 'Alt+ArrowUp');
        await moveTo(page, channelsPage, team.name, channels.offTopic, 'Alt+ArrowUp');
        await moveTo(page, channelsPage, team.name, channels.privateChannel, 'Alt+ArrowUp');
        await moveTo(page, channelsPage, team.name, channels.publicChannel, 'Alt+ArrowUp');

        // * Verify the shortcut wraps to the direct message at the bottom
        await page.keyboard.press('Alt+ArrowUp');
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${adminUser.username}`));
        await expectActive(channelsPage, adminUser.username);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: previousThreads}});
    }
});

/**
 * @objective Verify Alt+Down moves to the next sidebar channel from the top of the list through the direct message.
 */
test('MM-T1230 moves to the next channel with Alt+Down', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {adminClient, adminUser, user, userClient, team} = await pw.initSetup();
    const config = await adminClient.getConfig();
    const previousThreads = config.ServiceSettings.CollapsedThreads;
    const channels = await sidebarChannels(adminClient, userClient, user.id, adminUser.id, team.id);

    try {
        // # Hide the threads link and start at the top channel
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channels.publicChannel.name);
        await channelsPage.toBeVisible();
        await channelsPage.centerView.header.toHaveTitle(channels.publicChannel.display_name);

        // # Walk down the sidebar: private, Off-Topic, Town Square, then the direct message
        await moveTo(page, channelsPage, team.name, channels.privateChannel, 'Alt+ArrowDown');
        await moveTo(page, channelsPage, team.name, channels.offTopic, 'Alt+ArrowDown');
        await moveTo(page, channelsPage, team.name, channels.townSquare, 'Alt+ArrowDown');

        // * Verify the shortcut lands on the direct message
        await page.keyboard.press('Alt+ArrowDown');
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${adminUser.username}`));
        await expectActive(channelsPage, adminUser.username);
    } finally {
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: previousThreads}});
    }
});

/**
 * @objective Verify Alt+Shift+Up moves through unread channels toward the top of the sidebar and stays there when none remain.
 *
 * The Cypress spec also walked unread favorites. That half is skipped in Cypress and is not ported here.
 */
test('MM-T1231 moves to the previous unread channel with Alt+Shift+Up', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {channelsPage, page, channels} = await unreadChannels(pw);

    // # Start on the lowest unread channel, which marks it read
    await channelsPage.goto(channels.bottom.teamName, channels.bottom.channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.assertItemRead(channels.bottom.channel.name);

    // # Move to the previous unread channels
    await page.keyboard.press('Alt+Shift+ArrowUp');
    await channelsPage.centerView.header.toHaveTitle(channels.middle.display_name);
    await channelsPage.sidebarLeft.assertItemRead(channels.middle.name);
    await page.keyboard.press('Alt+Shift+ArrowUp');
    await channelsPage.centerView.header.toHaveTitle(channels.top.display_name);
    await channelsPage.sidebarLeft.assertItemRead(channels.top.name);

    // * Verify another press stays on the top unread channel
    await page.keyboard.press('Alt+Shift+ArrowUp');
    await channelsPage.centerView.header.toHaveTitle(channels.top.display_name);
});

/**
 * @objective Verify Alt+Shift+Down moves through unread channels toward the bottom of the sidebar and stays there when none remain.
 *
 * The Cypress spec also walked unread favorites. That half is skipped in Cypress and is not ported here.
 */
test('MM-T1232 moves to the next unread channel with Alt+Shift+Down', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {channelsPage, page, channels} = await unreadChannels(pw);

    // # Start on the highest unread channel, which marks it read
    await channelsPage.goto(channels.top.teamName, channels.top.channel.name);
    await channelsPage.toBeVisible();
    await channelsPage.sidebarLeft.assertItemRead(channels.top.channel.name);

    // # Move to the next unread channels
    await page.keyboard.press('Alt+Shift+ArrowDown');
    await channelsPage.centerView.header.toHaveTitle(channels.middle.display_name);
    await channelsPage.sidebarLeft.assertItemRead(channels.middle.name);
    await page.keyboard.press('Alt+Shift+ArrowDown');
    await channelsPage.centerView.header.toHaveTitle(channels.bottom.display_name);
    await channelsPage.sidebarLeft.assertItemRead(channels.bottom.name);

    // * Verify another press stays on the bottom unread channel
    await page.keyboard.press('Alt+Shift+ArrowDown');
    await channelsPage.centerView.header.toHaveTitle(channels.bottom.display_name);
});

/**
 * @objective Verify Ctrl+Alt+Up, Ctrl+Alt+Down, and Ctrl+Alt+1 through 5 switch teams.
 *
 * On Linux the previous-team and next-team rows are omitted from the shortcuts modal, so this checks team switching and the specific-team row that stays visible.
 */
test('MM-T1575 switches teams with Ctrl+Alt and the number keys', {tag: '@keyboard_shortcuts'}, async ({pw}) => {
    const {
        adminClient,
        user,
        team: firstTeam,
    } = await pw.initSetup({
        teamsOptions: {name: 'a1575', displayName: 'A1575', type: 'O', unique: true},
    });
    const letters = ['B', 'C', 'D', 'E'];
    const teams: Team[] = [firstTeam];
    const channels: Channel[] = [];

    // # Create five teams in display-name order, each with its own channel
    for (const letter of letters) {
        const created = await adminClient.createTeam(
            await pw.random.team(`${letter.toLowerCase()}1575`, `${letter}1575`, 'O', true),
        );
        await adminClient.addToTeam(created.id, user.id);
        teams.push(created);
    }
    teams.sort((left, right) => left.display_name.localeCompare(right.display_name));
    for (const team of teams) {
        const channel = await adminClient.createPublicChannel(team.id, `Chan ${team.display_name}`);
        await adminClient.addToChannel(user.id, channel.id);
        channels.push(channel);
    }

    // # Visit each team's channel, ending on the last team
    const {channelsPage, page} = await pw.testBrowser.login(user);
    for (let index = 0; index < teams.length; index++) {
        await channelsPage.goto(teams[index].name, channels[index].name);
        await channelsPage.toBeVisible();
        await channelsPage.postMessage('hello');
    }

    // # Move to the previous team until the list wraps
    for (let index = teams.length - 1; index >= 0; index--) {
        await expectTeam(channelsPage, teams[index], channels[index]);
        await page.keyboard.press('Control+Alt+ArrowUp');
    }

    // # Move to the next team across the list
    for (let index = 0; index < teams.length; index++) {
        await page.keyboard.press('Control+Alt+ArrowDown');
        await expectTeam(channelsPage, teams[index], channels[index]);
    }

    // # Jump to each team by number
    const digits = ['Digit1', 'Digit2', 'Digit3', 'Digit4', 'Digit5'];
    for (let index = 0; index < teams.length; index++) {
        await page.keyboard.press(`Control+Alt+${digits[index]}`);
        await expectTeam(channelsPage, teams[index], channels[index]);
    }

    // * Verify the shortcuts modal lists specific-team navigation
    await channelsPage.globalHeader.openKeyboardShortcuts();
    const modal = channelsPage.keyboardShortcutsModal;
    await expect(modal).toBeVisible();
    await expect(modal.getByText('Navigation', {exact: true})).toBeVisible();
    await expect(modal.getByText('Navigate to a specific team:')).toBeVisible();
});

/**
 * @objective Verify Backspace does not leave the current page when no text input is focused.
 */
test(
    'MM-T3421 does not navigate back when Backspace is pressed outside an input',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const channel = await adminClient.createPublicChannel(team.id, 'History');
        await adminClient.addToChannel(user.id, channel.id);

        // # Visit several channels, then a direct message with yourself
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.goto(team.name, `@${user.username}`);
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${user.username}`));

        // # Edit the draft, then move focus off the message box
        const input = channelsPage.centerView.postCreate.input;
        await input.fill('This is a normal sentence.');
        await page.keyboard.press('Backspace');
        await page.keyboard.press('Backspace');
        await expect(input).toHaveValue('This is a normal sentenc');
        await page.locator('#postListContent').click();
        await expect(input).not.toBeFocused();

        // # Press Backspace with nothing focused
        await page.keyboard.press('Backspace');
        await page.keyboard.press('Backspace');

        // * Verify the draft and the URL are unchanged
        await expect(input).toHaveValue('This is a normal sentenc');
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${user.username}`));
    },
);

async function sidebarChannels(
    adminClient: PlaywrightClient4,
    userClient: PlaywrightClient4,
    userId: string,
    adminId: string,
    teamId: string,
) {
    const publicChannel = await adminClient.createPublicChannel(teamId, 'A Public');
    const privateChannel = await adminClient.createPrivateChannel(teamId, 'B Private');
    await adminClient.addToChannel(userId, publicChannel.id);
    await adminClient.addToChannel(userId, privateChannel.id);
    const dm = await adminClient.createDirectChannel([userId, adminId]);
    await adminClient.createPost({channel_id: dm.id, user_id: userId, message: 'hello dm'});
    await userClient.savePreferences(userId, [
        {user_id: userId, category: 'direct_channel_show', name: adminId, value: 'true'},
    ]);
    return {
        publicChannel,
        privateChannel,
        offTopic: await adminClient.getChannelByName(teamId, 'off-topic'),
        townSquare: await adminClient.getChannelByName(teamId, 'town-square'),
    };
}

async function moveTo(page: Page, channelsPage: ChannelsPage, teamName: string, channel: Channel, key: string) {
    await page.keyboard.press(key);
    await expect(page).toHaveURL(new RegExp(`/${teamName}/channels/${channel.name}`));
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
    await expectActive(channelsPage, channel.display_name);
}

async function expectActive(channelsPage: ChannelsPage, title: string) {
    await expect(channelsPage.sidebarLeft.container.locator('.SidebarChannel.active')).toContainText(title);
}

async function expectTeam(channelsPage: ChannelsPage, team: Team, channel: Channel) {
    await expect(channelsPage.sidebarLeft.teamMenuButton).toContainText(team.display_name);
    await channelsPage.centerView.header.toHaveTitle(channel.display_name);
}

async function unreadChannels(pw: PlaywrightExtended) {
    const {adminClient, user, team} = await pw.initSetup();
    const [other] = await adminClient.createUsers(team.id, 1, 'unread');
    const names = ['Q A Unread', 'Q M Unread', 'Q Z Unread'];
    const created: Channel[] = [];
    for (const displayName of names) {
        const channel = await adminClient.createPublicChannel(team.id, displayName);
        await adminClient.addToChannel(user.id, channel.id);
        await adminClient.addToChannel(other.id, channel.id);
        created.push(channel);
    }
    const [top, middle, bottom] = created;

    // # Read the default channels, then receive a new post in each test channel
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.goto(team.name, 'town-square');
    for (const channel of created) {
        await channelsPage.goto(team.name, channel.name);
    }
    await channelsPage.goto(team.name, 'town-square');
    for (const channel of created) {
        await adminClient.createPost({
            channel_id: channel.id,
            user_id: other.id,
            message: `unread ${channel.display_name}`,
        });
    }
    await channelsPage.sidebarLeft.assertItemUnread(top.name);
    await channelsPage.sidebarLeft.assertItemUnread(middle.name);
    await channelsPage.sidebarLeft.assertItemUnread(bottom.name);
    await channelsPage.sidebarLeft.assertItemRead('town-square');
    await channelsPage.sidebarLeft.assertItemRead('off-topic');

    return {
        channelsPage,
        page,
        channels: {
            top: {channel: top, display_name: top.display_name, name: top.name, teamName: team.name},
            middle: {channel: middle, display_name: middle.display_name, name: middle.name, teamName: team.name},
            bottom: {channel: bottom, display_name: bottom.display_name, name: bottom.name, teamName: team.name},
        },
    };
}
