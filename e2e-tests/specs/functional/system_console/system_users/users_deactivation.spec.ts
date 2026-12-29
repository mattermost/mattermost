// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const SMALL_MESSAGE = 'Hello, this is a small message';

/**
 * Sets up a team, a second system admin to work as, and logs them in on the team.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team} = await pw.initSetup();
    const otherAdmin = await pw.createNewUserProfile(adminClient, {prefix: 'admin'});
    await adminClient.updateUserRoles(otherAdmin.id, 'system_user system_admin');
    await adminClient.addToTeam(team.id, otherAdmin.id);

    const {page, channelsPage, systemConsolePage} = await pw.testBrowser.login(otherAdmin);

    return {adminClient, team, otherAdmin, page, channelsPage, systemConsolePage};
}

/**
 * @objective Verify a user deactivated in the System Console keeps their email address in the Users list
 *
 * @precondition
 * Not applicable to Cloud
 */
test(
    'MM-T947 When deactivating users in the System Console, email address should not disappear',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminUser, user: testUser} = await pw.initSetup();

        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {users} = systemConsolePage;

        // # Go to User Management > Users
        await systemConsolePage.goto();
        await systemConsolePage.sidebar.users.click();
        await users.toBeVisible();

        // # Search for the newly created user
        await users.searchUsers(testUser.email);
        const row = users.usersTable.getRowByIndex(0);

        // * Verify the user is listed and the email is visible before deactivation
        await expect(row.container.getByText(testUser.username, {exact: true})).toBeVisible();
        await expect(row.emailCell).toHaveText(testUser.email);

        // # Deactivate the user and confirm
        await expect(row.actionMenuButton).toHaveText('Member');
        const actionMenu = await row.openActionMenu();
        await expect(actionMenu.getMenuItem('Deactivate')).toHaveText('Deactivate');
        await actionMenu.clickDeactivate();
        await users.confirmModal.confirm();

        // * Verify the user is shown as deactivated and the email is still visible
        await expect(row.actionMenuButton).toHaveText('Deactivated');
        await expect(row.emailCell).toHaveText(testUser.email);
        await expect(row.container.getByText(testUser.email)).toBeVisible();
    },
);

/**
 * @objective Verify a group message with a user deactivated in the System Console still shows in the sidebar in the
 * same order, and its messages can still be searched
 */
test('MM-T946 GM: User deactivated in System Console still displays', {tag: '@system_console'}, async ({pw}) => {
    const {adminClient, team, otherAdmin, channelsPage} = await setup(pw);
    const user1 = await pw.createNewUserProfile(adminClient, {prefix: 'first'});
    const user2 = await pw.createNewUserProfile(adminClient, {prefix: 'second'});
    const message = `${SMALL_MESSAGE} ${pw.random.id()}`;

    // # Send a GM to the two users
    const gm = await adminClient.createGroupChannel([otherAdmin.id, user1.id, user2.id]);
    await adminClient.createPost({channel_id: gm.id, message});
    await channelsPage.goto(team.name, gm.name);
    await channelsPage.toBeVisible();

    // * Verify the names in the sidebar are ordered alphabetically
    const gmName = `${user1.username}, ${user2.username}`;
    const sidebarItem = channelsPage.sidebarLeft.item(gmName);

    // The current channel is marked "active" on the sidebar row wrapping the link
    const sidebarRow = sidebarItem.locator(
        'xpath=ancestor::*[contains(concat(" ", normalize-space(@class), " "), " SidebarChannel ")]',
    );
    await expect(sidebarItem).toBeVisible();
    await expect(sidebarRow).toHaveClass(/active/);

    // # Deactivate the first user
    await adminClient.updateUserActive(user1.id, false);

    // * Verify the names in the sidebar are still ordered alphabetically
    await expect(sidebarItem).toBeVisible();
    await expect(sidebarRow).toHaveClass(/active/);

    // # Search for the message sent in the GM
    await channelsPage.searchFor(message);

    // * Verify the GM message is returned in the RHS
    const results = channelsPage.searchResultsPanel.container.getByTestId('search-item-container');
    await expect(results).toHaveCount(1);
    await expect(results.first()).toContainText(message);
});

/**
 * @objective Verify a deactivated user's DM stays reachable from Find Channels and the Direct Messages modal, marked
 * as deactivated
 */
test(
    'MM-T948 DM posts searchable in DM More... and channel switcher DM channel re-openable',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, team, otherAdmin, channelsPage} = await setup(pw);
        const other = await pw.createNewUserProfile(adminClient, {prefix: 'other'});

        // # Open a DM with the user
        const dm = await adminClient.createDirectChannel([otherAdmin.id, other.id]);
        await adminClient.createPost({channel_id: dm.id, message: SMALL_MESSAGE});
        await channelsPage.goto(team.name, dm.name);
        await channelsPage.toBeVisible();

        // # Close the DM
        await channelsPage.sidebarLeft.closeConversationAndWait(dm.name);

        // # Deactivate the user
        await adminClient.updateUserActive(other.id, false);

        // # Open Find Channels and type the user name
        await channelsPage.sidebarLeft.findChannelButton.click();
        await channelsPage.findChannelsModal.toBeVisible();
        await channelsPage.findChannelsModal.input.fill(other.username);

        // * Verify the user is marked as deactivated
        await expect(channelsPage.findChannelsModal.getResult(other.username)).toContainText('Deactivated');

        // # Close Find Channels
        await channelsPage.page.keyboard.press('Escape');
        await expect(channelsPage.findChannelsModal.container).not.toBeVisible();

        // # Open the Direct Messages modal and search for the user
        const dmModal = await channelsPage.openDirectChannelsModal();
        await dmModal.fillSearchInput(other.username);

        // * Verify the user is marked as deactivated
        const row = dmModal.results.getByTestId('direct-message-row').filter({hasText: other.username});
        await expect(row).toContainText('Deactivated');

        // # Click on the user
        await row.click();

        // * Verify the Direct Messages modal is closed
        await expect(dmModal.container).not.toBeVisible();
    },
);

/**
 * @objective Verify a deactivated user still shows in the Direct Messages modal after selecting an active user
 */
test(
    'MM-T949 If an active user is selected in DM More... or channel switcher, deactivated users should be shown in the DM more or channel switcher',
    {tag: '@system_console'},
    async ({pw}) => {
        const {adminClient, team, otherAdmin, channelsPage} = await setup(pw);
        const user1 = await pw.createNewUserProfile(adminClient, {prefix: 'first'});
        const user2 = await pw.createNewUserProfile(adminClient, {prefix: 'second_'});

        // # Send a DM to both users so they show up in the DM modal
        for (const user of [user1, user2]) {
            const dm = await adminClient.createDirectChannel([otherAdmin.id, user.id]);
            await adminClient.createPost({channel_id: dm.id, message: SMALL_MESSAGE});
        }

        // # Deactivate the second user
        await adminClient.updateUserActive(user2.id, false);

        // # Open the Direct Messages modal and select the first user
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const dmModal = await channelsPage.openDirectChannelsModal();
        await dmModal.selectUser(user1);

        // # Search for the deactivated user
        await dmModal.fillSearchInput(user2.username);

        // * Verify the deactivated user is shown in the list
        await expect(dmModal.results.getByTestId('direct-message-row').filter({hasText: user2.username})).toBeVisible();
    },
);

/**
 * @objective Verify a reopened DM with a deactivated user shows an archived icon, no status indicator and a warning
 * instead of the message box in the center channel and RHS
 */
test(
    'MM-T951 Reopened DM shows archived icon in LHS, no status indicator in channel header, message box replaced with warning in center and RHS',
    {tag: '@system_console'},
    async ({pw}) => {
        // The channel header renders the status badge for any DM user, deactivated or not (ChannelHeaderTitle passes
        // channel.status to ProfilePicture without checking dmUser.delete_at), so the badge stays after deactivation.
        test.fixme(true, 'Product change: the DM channel header still shows a status badge for a deactivated user');

        const {adminClient, team, otherAdmin, page, channelsPage} = await setup(pw);
        const other = await pw.createNewUserProfile(adminClient, {prefix: 'other'});
        const warning = 'You are viewing an archived channel with a deactivated user. New messages cannot be posted.';

        // # Send a DM to the other user
        const dm = await adminClient.createDirectChannel([otherAdmin.id, other.id]);
        await adminClient.createPost({channel_id: dm.id, message: SMALL_MESSAGE});
        await channelsPage.goto(team.name, dm.name);
        await channelsPage.toBeVisible();

        // # Open the RHS on the post
        const lastPost = await channelsPage.getLastPost();
        await lastPost.reply();
        await expect(channelsPage.sidebarRight.container).toBeVisible();

        // * Verify the status indicator is shown in the channel header
        const status = page.locator('.channel-header__top .user-status-badge');
        await expect(status).toBeVisible();

        // # Deactivate the other user
        await adminClient.updateUserActive(other.id, false);

        // * Verify the center channel message box is replaced with the warning
        await expect(page.locator('.channel-archived__message')).toContainText(warning);

        // * Verify the RHS message box is replaced with the warning
        await expect(channelsPage.sidebarRight.container.getByText(warning)).toBeVisible();

        // * Verify the status indicator is not shown in the channel header
        await expect(status).toHaveCount(0);

        // * Verify the archived icon is shown in the sidebar
        await expect(channelsPage.sidebarLeft.item(other.username).locator('.icon-archive-outline')).toBeVisible();
    },
);
