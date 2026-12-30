// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, guestBadge, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {createChannelWithGuest, useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * Creates a team with a channel holding a regular user and a guest, then logs in as the regular user and visits the channel.
 */
async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user} = await pw.initSetup();
    await setGuestConfig(adminClient);
    const {channel, guest} = await createChannelWithGuest(pw, adminClient, team, [user.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    return {adminClient, adminUser: adminUser!, team, user, channel, guest, channelsPage};
}

/**
 * @objective Verify the Guest badge is displayed next to a guest in the channel members list.
 */
test('MM-T1370 Verify Guest Badge in Channel Members dropdown and dialog', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Open the channel members RHS
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.members.click();

    // * The guest member line has the Guest badge
    const memberLine = channelsPage.sidebarRight.memberLine(guest.id);
    await expect(guestBadge(memberLine)).toBeVisible();
});

/**
 * @objective Verify the Guest badge is displayed next to a guest in the Team Members dialog.
 */
test('Verify Guest Badge in Team Members dialog', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Open the team menu and click 'View members'
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await channelsPage.teamMenu.viewOrManageMembers.click();

    // * The guest has the Guest badge in the list
    const modal = channelsPage.teamMembersModal;
    await modal.toBeVisible();
    const guestItem = modal.userItem(guest.username);
    await expect(guestBadge(guestItem)).toBeVisible();

    // # Close the dialog
    await modal.closeButton.click();
    await expect(modal.container).not.toBeVisible();
});

/**
 * @objective Verify the Guest badge is displayed for a guest's posts in the center channel and RHS, and in their profile popover.
 */
test(
    'MM-T1372 Verify Guest Badge in Posts in Center Channel, RHS and User Profile Popovers',
    {tag: '@guest_account'},
    async ({pw}) => {
        const {channelsPage, channel, guest} = await setup(pw);

        // # The guest posts a message
        const {client: guestClient} = await pw.makeClient(guest);
        const guestPostData = await guestClient.createPost({channel_id: channel.id, message: 'Hello from the guest'});
        const post = await channelsPage.centerView.getPostById(guestPostData.id);
        await post.toBeVisible();

        // * The post in the center channel has the Guest badge
        await expect(guestBadge(post.container)).toBeVisible();

        // # Open the profile popover of the guest
        const popover = await channelsPage.openProfilePopover(post);

        // * The popover shows the Guest badge
        await expect(guestBadge(popover.container)).toBeVisible();

        // # Close the popover and open the thread in the RHS
        await popover.close();
        await expect(popover.container).not.toBeVisible();
        await post.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * The post in the RHS has the Guest badge
        const rhsPost = await channelsPage.sidebarRight.getPostById(guestPostData.id);
        await expect(guestBadge(rhsPost.container)).toBeVisible();
    },
);

/**
 * @objective Verify the Guest badge is displayed for a guest in the channel switcher.
 */
test('Verify Guest Badge in Switch Channel Dialog', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Open Find Channels and type the guest's username
    await channelsPage.sidebarLeft.findChannelButton.click();
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(guest.username);

    // * The guest has the Guest badge in the results
    await expect(guestBadge(channelsPage.findChannelsModal.getResult(guest.username))).toBeVisible();

    // # Close the dialog
    await channelsPage.findChannelsModal.closeButton.click();
    await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
});

/**
 * @objective Verify the Guest badge is displayed for a guest in the Direct Messages dialog search.
 */
test('MM-T1377 Verify Guest Badge in DM Search dialog', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Open the Direct Messages dialog and search for the guest
    const modal = await channelsPage.openDirectChannelsModal();
    await modal.fillSearchInput(guest.username);

    // * The guest has the Guest badge in the search results
    await expect(guestBadge(modal.results)).toBeVisible();

    // # Close the dialog
    await modal.closeButton.click();
    await expect(modal.container).not.toBeVisible();
});

/**
 * @objective Verify the Guest badge and the "has guests" description are displayed in the header of a DM and a GM with a guest.
 */
test('Verify Guest Badge in DM header and GM header', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest, adminUser} = await setup(pw);

    // # Open a DM with the guest
    let modal = await channelsPage.openDirectChannelsModal();
    await modal.selectUser(guest);
    await modal.goToChannel();

    // * The DM header shows the Guest badge and the "has guests" description
    await expect(guestBadge(channelsPage.centerView.header.title)).toBeVisible();
    await expect(channelsPage.centerView.header.getDescriptionText('Channel has guests')).toBeVisible();

    // # Open a GM with the guest and the sysadmin
    modal = await channelsPage.openDirectChannelsModal();
    await modal.selectUser(guest);
    await modal.selectUser(adminUser);
    await modal.goToChannel();

    // * The GM header shows the Guest badge and the "has guests" description
    await expect(guestBadge(channelsPage.centerView.header.title)).toBeVisible();
    await expect(channelsPage.centerView.header.getDescriptionText('This group message has guests')).toBeVisible();
});

/**
 * @objective Verify the Guest badge is displayed for a guest in the @mention autocomplete.
 */
test('Verify Guest Badge in @mentions Autocomplete', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Start a draft containing the guest's @username
    await channelsPage.centerView.postCreate.input.pressSequentially(`@${guest.username}`);

    // * The guest has the Guest badge in the autocomplete
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();
    await expect(guestBadge(channelsPage.centerView.postCreate.mentionSuggestion(guest.username))).toBeVisible();
});

/**
 * @objective Verify the Guest badge is not displayed in the search autocomplete.
 */
test('Verify Guest Badge not displayed in Search Autocomplete', {tag: '@guest_account'}, async ({pw}) => {
    const {channelsPage, guest} = await setup(pw);

    // # Start a search with "from:"
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.toBeVisible();
    await channelsPage.searchBox.searchInput.fill('from:');

    // * The guest is suggested without the Guest badge
    const suggestion = channelsPage.searchBox.suggestionOption(guest.username);
    await expect(suggestion).toBeVisible();
    await expect(guestBadge(suggestion)).toHaveCount(0);
});
