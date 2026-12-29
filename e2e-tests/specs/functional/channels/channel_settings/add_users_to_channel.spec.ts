// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {
    expect,
    test,
    type ChannelsPage,
    type PlaywrightClient4,
    type PlaywrightExtended,
} from '@mattermost/playwright-lib';

/**
 * Prepares a licensed team with 10 extra users, a custom group of the first two, and a public channel.
 * Regular users are also prevented from adding members to the team.
 */
async function setup(pw: PlaywrightExtended) {
    // # Groups require a license
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user, userClient} = await pw.initSetup();
    const users = await adminClient.createUsers(team.id, 10);
    const channel = await adminClient.createPublicChannel(team.id, 'Channel', 'channel-test');

    // # Regular users can't add team members
    const [role] = await adminClient.getRolesByNames(['team_user']);
    const permissions = role.permissions.filter((permission) => permission !== 'add_user_to_team');
    if (permissions.length !== role.permissions.length) {
        await adminClient.patchRole(role.id, {permissions});
    }

    const groupId = pw.random.id();
    await adminClient.createGroupWithUserIds({
        name: `group${groupId}`,
        display_name: `group${groupId}`,
        source: 'custom',
        allow_reference: true,
        user_ids: [users[0].id, users[1].id],
    });

    return {adminClient, adminUser, channel, groupId, team, user, userClient, users};
}

async function openAddMembersModal(channelsPage: ChannelsPage) {
    // # Open the channel menu, choose Members and click Add
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.members.click();
    await channelsPage.sidebarRight.addMembersButton.click();

    // * The modal appears
    const modal = channelsPage.getAddPeopleToChannelModal();
    await modal.toBeVisible();
    return modal;
}

function lastPostText(page: Page) {
    return page.getByTestId('post-message-text').last();
}

async function addUsersViaModal(channelsPage: ChannelsPage, usernames: string[]) {
    const modal = await openAddMembersModal(channelsPage);
    for (const username of usernames) {
        // # Search for the user and select the matching row
        await modal.search(username);
        await modal.container.locator('#multiSelectList > *').filter({hasText: username}).click();
    }

    // # Click Add
    await modal.addButton.click();
    await expect(modal.container).not.toBeVisible();
}

function createChannelAs(client: PlaywrightClient4, teamId: string, displayName: string) {
    return client.createChannel({
        team_id: teamId,
        name: `${displayName.toLowerCase().replace(/\s+/g, '-')}-${Date.now()}`,
        display_name: displayName,
        type: 'O',
        purpose: '',
        header: '',
    } as Parameters<PlaywrightClient4['createChannel']>[0]);
}

async function selectFirstRow(modal: ReturnType<ChannelsPage['getAddPeopleToChannelModal']>, searchTerm: string) {
    // # Type into the input box to search
    await modal.search(searchTerm);

    // # Click the first row
    await modal.container.locator('#multiSelectList > *').first().click();
}

async function expectProfilePopoversForMentions(channelsPage: ChannelsPage) {
    const mentions = lastPostText(channelsPage.page).locator('.mention-link');
    const count = await mentions.count();
    expect(count).toBeGreaterThan(0);

    for (let i = 0; i < count; i++) {
        const mention = mentions.nth(i);
        const userName = (await mention.innerText()).replace(/^@/, '');

        // # Click each username link
        await mention.click();

        // * The profile popover is visible and shows the same username
        await channelsPage.userProfilePopover.toBeVisible();
        await expect(channelsPage.userProfilePopover.container).toContainText(userName);

        // # Close the popover
        await channelsPage.page.keyboard.press('Escape');
        await expect(channelsPage.userProfilePopover.container).not.toBeVisible();
    }
}

/**
 * @objective Verify existing users can be added to a public channel from the channel menu > Members > Add.
 */
test(
    'MM-T856_1 Add existing users to public channel from drop-down > Add Members',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {channel, team, user, users} = await setup(pw);
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the Add members modal and search for a user
        const modal = await openAddMembersModal(channelsPage);
        await modal.search(users[0].username);

        // * The user is listed
        const row = modal.container.locator('#multiSelectList > *').filter({hasText: users[0].username});
        await expect(row).toBeVisible();

        // # Click to add the user
        await row.click();

        // * The users list is gone
        await expect(modal.container.locator('#multiSelectList')).toHaveCount(0);

        // # Click Add
        await modal.addButton.click();
        await expect(modal.container).not.toBeVisible();

        // * The last system post contains the username
        await expect(lastPostText(page)).toContainText(`${users[0].username} added to the channel by you.`);

        // # Add two more users
        await addUsersViaModal(channelsPage, [users[2].username, users[3].username]);

        // * The system post reflects the added users
        await expect(lastPostText(page)).toContainText('added to the channel by you');
    },
);

/**
 * @objective Verify a single added user's username is a link that opens a profile popover.
 */
test(
    'MM-T859_1 Single User: Usernames are links, open profile popovers',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {team, user, userClient, users} = await setup(pw);

        // # Create and visit a new channel as the regular user
        const channel = await createChannelAs(userClient, team.id, 'Single User');
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Add one user to the channel
        await addUsersViaModal(channelsPage, [users[4].username]);

        // * The system message says the user was added by you
        await expect(lastPostText(page)).toContainText(`${users[4].username} added to the channel by you.`);

        // * The username link opens a profile popover
        await expectProfilePopoversForMentions(channelsPage);
    },
);

/**
 * @objective Verify combined added users expand into username links that open profile popovers.
 */
test(
    'MM-T859_2 Combined Users: Usernames are links, open profile popovers',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {team, user, userClient, users} = await setup(pw);

        // # Create and visit a new channel as the regular user
        const channel = await createChannelAs(userClient, team.id, 'Combined Users');
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Add three users to the channel
        await addUsersViaModal(channelsPage, [users[4].username, users[5].username, users[6].username]);

        // * The system message is combined
        const post = lastPostText(page);
        await expect(post).toContainText('2 others were added to the channel by you');

        // # Click "2 others" to expand the users
        await post.getByText('2 others').click();

        // * All three usernames are shown as links that open profile popovers
        await expect(post.locator('.mention-link')).toHaveCount(3);
        await expectProfilePopoversForMentions(channelsPage);
    },
);

/**
 * @objective Verify users who are already members of a channel are marked as such in the Add members modal.
 */
test(
    'MM-T856_2 Existing users cannot be added to public channel from drop-down > Add Members',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {adminUser, channel, team, user, userClient, users} = await setup(pw);

        // # A regular user adds other users to the channel
        await userClient.addToChannel(user.id, channel.id);
        await userClient.addToChannel(users[0].id, channel.id);

        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * The system message for adding users displays who added them
        await expect(lastPostText(page)).toContainText(`added to the channel by @${user.username}`);

        // # Visit Off-Topic, where all users are members, and open the Add members modal
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        const modal = await openAddMembersModal(channelsPage);

        // # Search for a user who is already in the channel
        await modal.search(user.username);

        // * The user list shows the user as already in the channel
        await expect(modal.container.locator('#multiSelectList')).toBeVisible();
        await expect(modal.alreadyInChannelLabel).toBeVisible();
    },
);

/**
 * @objective Verify a custom group's members can be added to a channel and are linked to profile popovers.
 */
test('Add group members to channel', {tag: ['@channel', '@channel_settings']}, async ({pw}) => {
    const {groupId, team, user, userClient} = await setup(pw);

    // # Create a new channel as the regular user
    const channel = await createChannelAs(userClient, team.id, 'New Channel');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the Add members modal, select the group and add it
    const modal = await openAddMembersModal(channelsPage);
    await selectFirstRow(modal, `group${groupId}`);
    await modal.addButton.click();
    await expect(modal.container).not.toBeVisible();

    // * The system message says the users were added by you, and mentions open profile popovers
    await expect(lastPostText(page)).toContainText('added to the channel by you');
    await expectProfilePopoversForMentions(channelsPage);

    // * The channel has 3 members
    await expect(page.locator('#channelMemberCountText')).toHaveText('3');
});

/**
 * @objective Verify adding a group whose members are not on the team shows a team warning and adds no one.
 */
test('Add group members that are not team members', {tag: ['@channel', '@channel_settings']}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);

    // # Create a user who is not on the team and a group containing them
    const newUser = await adminClient.createUser(await pw.random.user('nonmember'), '', '');
    const id = pw.random.id();
    await adminClient.createGroupWithUserIds({
        name: `newgroup${id}`,
        display_name: `newgroup${id}`,
        source: 'custom',
        allow_reference: true,
        user_ids: [newUser.id],
    });
    const channel = await adminClient.createPublicChannel(team.id, 'New Group Channel');

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the Add members modal and select the group
    const modal = await openAddMembersModal(channelsPage);
    await selectFirstRow(modal, `newgroup${id}`);

    // * A warning mentions the non-team member
    const banner = page.getByTestId('teamWarningBanner');
    await expect(banner).toContainText('1 user was not selected because they are not a part of this team');
    await expect(banner).toContainText(`@${newUser.username}`);

    // # Cancel
    await modal.container.getByRole('button', {name: 'Cancel'}).click();

    // * The modal closes
    await expect(modal.container).not.toBeVisible();
});

/**
 * @objective Verify adding a group with a guest and a non-team member warns about both.
 */
test(
    'Add group members and guests that are not team members',
    {tag: ['@channel', '@channel_settings']},
    async ({pw}) => {
        const {adminClient, adminUser, team} = await setup(pw);

        // # Enable guest accounts, restoring the original value afterwards
        const {restore} = await adminClient.patchConfig({GuestAccountsSettings: {Enable: true}});

        try {
            // # Create a non-team user, a guest, and a group containing both
            const newUser = await adminClient.createUser(await pw.random.user('nonmember'), '', '');
            const guest = await adminClient.createUser(await pw.random.user('guest'), '', '');
            await adminClient.demoteUserToGuest(guest.id);
            const id = pw.random.id();
            await adminClient.createGroupWithUserIds({
                name: `guestgroup${id}`,
                display_name: `guestgroup${id}`,
                source: 'custom',
                allow_reference: true,
                user_ids: [guest.id, newUser.id],
            });
            const channel = await adminClient.createPublicChannel(team.id, 'Channel');

            const {channelsPage, page} = await pw.testBrowser.login(adminUser);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Open the Add members modal and select the group
            const modal = await openAddMembersModal(channelsPage);
            await selectFirstRow(modal, `guestgroup${id}`);

            // * A warning lists both users, and notes the guest can't be added to the team
            const banner = page.getByTestId('teamWarningBanner');
            await expect(banner).toContainText('2 users were not selected because they are not a part of this team');
            await expect(banner).toContainText(`@${newUser.username}`);
            await expect(banner).toContainText(`@${guest.username} is a guest user`);

            // # Cancel
            await modal.container.getByRole('button', {name: 'Cancel'}).click();

            // * The modal closes
            await expect(modal.container).not.toBeVisible();
        } finally {
            await restore();
        }
    },
);

/**
 * @objective Verify a user without permission to add team members still gets the team warning when adding a group of non-team users.
 */
test("User doesn't have permission to add user to team", {tag: ['@channel', '@channel_settings']}, async ({pw}) => {
    const {adminClient, team, user} = await setup(pw);

    // # Create a non-team user and a group containing them
    const newUser = await adminClient.createUser(await pw.random.user('nonmember'), '', '');
    const id = pw.random.id();
    await adminClient.createGroupWithUserIds({
        name: `newgroup${id}`,
        display_name: `newgroup${id}`,
        source: 'custom',
        allow_reference: true,
        user_ids: [newUser.id],
    });
    const channel = await adminClient.createPublicChannel(team.id, 'Channel');

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Open the Add members modal and select the group
    const modal = await openAddMembersModal(channelsPage);
    await selectFirstRow(modal, `newgroup${id}`);

    // * A warning mentions the non-team member
    const banner = page.getByTestId('teamWarningBanner');
    await expect(banner).toContainText('1 user was not selected because they are not a part of this team');
    await expect(banner).toContainText(`@${newUser.username}`);
});
