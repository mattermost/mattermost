// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    return {adminClient, channelsPage, page, team, user, userClient};
}

async function openTeamMembersAndSearch(
    channelsPage: Awaited<ReturnType<typeof setup>>['channelsPage'],
    firstName: string,
) {
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.container.getByRole('menuitem', {name: 'View members'}).click();
    const modal = channelsPage.page.locator('#teamMembersModal');
    await expect(modal).toBeVisible();
    await modal.locator('#searchUsersInput').fill(firstName);
    return modal;
}

test.describe('Profile Settings > Nickname', {tag: '@account_setting'}, () => {
    /**
     * @objective Verify a user without a nickname shows no nickname in the team members list.
     */
    test('MM-T3848 No nickname is present', async ({pw}) => {
        const {channelsPage, user} = await setup(pw);

        // # Clear the nickname and save
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Nickname'}).click();
        await profileModal.container.getByRole('textbox', {name: 'Nickname'}).clear();
        await profileModal.saveButton.click();
        await profileModal.closeModal();

        // # Open the team members modal and search for the user
        const modal = await openTeamMembersAndSearch(channelsPage, user.first_name);

        // * No nickname is shown
        await expect(modal.getByTestId('userListItemDetails').locator('.more-modal__name')).toHaveText(
            `@${user.username} - ${user.first_name} ${user.last_name}`,
        );
    });

    /**
     * @objective Verify a nickname added in Profile Settings shows in the team members list.
     */
    test('MM-T268 Profile > Profile Settings > Add Nickname', async ({pw}) => {
        const {channelsPage, user} = await setup(pw);
        const newNickname = 'victor_nick';

        // # Set the nickname and save
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Nickname'}).click();
        await profileModal.container.getByRole('textbox', {name: 'Nickname'}).fill(newNickname);
        await profileModal.saveButton.click();
        await profileModal.closeModal();

        // # Open the team members modal and search for the user
        const modal = await openTeamMembersAndSearch(channelsPage, user.first_name);

        // * The nickname is shown
        await expect(modal.getByTestId('userListItemDetails').locator('.more-modal__name')).toHaveText(
            `@${user.username} - ${user.first_name} ${user.last_name} (${newNickname})`,
        );
    });

    /**
     * @objective Verify usernames in member pickers are prefixed with @ and use the dark text colour when full names are shown.
     */
    test('MM-T2060 Nickname and username styles', async ({pw}) => {
        const {adminClient, channelsPage, team, user, userClient} = await setup(pw);
        const channel = await userClient.createChannel({
            team_id: team.id,
            name: `channel-test-${pw.random.id()}`,
            display_name: 'Channel',
            type: 'O',
        } as Parameters<typeof userClient.createChannel>[0]);
        const other = await adminClient.createUser(await pw.random.user('other'), '', '');
        await adminClient.addToTeam(team.id, other.id);

        // # Set Teammate Name Display to full name
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'display_settings', name: 'name_format', value: 'full_name'},
        ]);

        // # Go to the new channel and open the Add people modal
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();
        await channelsPage.sidebarRight.addMembersButton.click();
        const addModal = channelsPage.getAddPeopleToChannelModal();
        await addModal.toBeVisible();

        // # Search for a user
        await addModal.search(other.username);

        // * The username has the @ symbol and the dark colour
        const name = addModal.container.locator('.more-modal__name').first();
        await expect(name).toContainText('@');
        await expect(name).toHaveCSS('color', 'rgb(63, 67, 80)');
        await channelsPage.page.keyboard.press('Escape');

        // # Open the Direct Messages modal from the sidebar
        await channelsPage.sidebarLeft.openDirectMessageButton.click();
        const dmModal = channelsPage.directChannelsModal;
        await dmModal.toBeVisible();
        await dmModal.fillSearchInput('@');

        // * The username has the @ symbol and the dark colour
        const dmName = dmModal.container.locator('.more-modal__name').first();
        await expect(dmName).toContainText('@');
        await expect(dmName).toHaveCSS('color', 'rgb(63, 67, 80)');
    });

    /**
     * @objective Verify cancelling a nickname edit discards the typed value.
     */
    test('MM-T2061 Nickname should reset on cancel of edit', async ({pw}) => {
        const {channelsPage, user} = await setup(pw);

        // # Start editing the nickname, type a value and cancel
        const profileModal = await channelsPage.openProfileModal();
        const heading = profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Nickname'});
        const input = profileModal.container.getByRole('textbox', {name: 'Nickname'});
        await heading.click();
        await input.fill('nickname_edit');
        await profileModal.closeSection();

        // # Edit the nickname again
        await heading.click();

        // * The input holds the old nickname, not the discarded value
        await expect(input).toHaveValue(user.nickname);
    });

    /**
     * @objective Verify clearing the nickname and saving shows the help text.
     */
    test('MM-T2062 Clear nickname and save', async ({pw}) => {
        const {channelsPage} = await setup(pw);

        // # Clear the nickname and save
        const profileModal = await channelsPage.openProfileModal();
        await profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Nickname'}).click();
        const input = profileModal.container.getByRole('textbox', {name: 'Nickname'});
        await input.clear();
        await expect(input).toHaveValue('');
        await profileModal.saveButton.click();

        // * The help text is shown
        await expect(profileModal.container.locator('#nicknameDesc')).toContainText("Click 'Edit' to add a nickname");
    });
});
