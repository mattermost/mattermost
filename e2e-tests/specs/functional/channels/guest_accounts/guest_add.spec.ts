// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {useGuestConfig} from './guest_helpers';

const setGuestConfig = useGuestConfig();

/**
 * @objective Verify the system message posted when a guest is added to a channel specifies their guest status.
 */
test('MM-T1369 System message when user is added specifies the guest status', {tag: '@guest_account'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, team, user: guestUser} = await pw.initSetup({userOptions: {prefix: 'guest'}});
    await setGuestConfig(adminClient);

    // # Demote the user to a guest and add them to a second team
    await adminClient.demoteUserToGuest(guestUser.id);
    const teamTwo = await adminClient.createTeam(await pw.random.team('test-team2', 'Test Team2'));
    await adminClient.addToTeam(teamTwo.id, guestUser.id);

    // # A sysadmin creates a private channel and adds the guest
    const privateChannel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'private-guest',
            displayName: 'Private Guest',
            type: 'P',
            unique: true,
        }),
    );
    await adminClient.addToChannel(guestUser.id, privateChannel.id);

    // # Log in as the guest and visit the channel
    const {channelsPage} = await pw.testBrowser.login(guestUser);
    await channelsPage.goto(team.name, privateChannel.name);
    await channelsPage.toBeVisible();

    // * The system message contains 'added to the channel as a guest'
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(`@${guestUser.username} added to the channel as a guest`);
});

/**
 * @objective Verify the guest tag is not displayed in the "in:" search autocomplete.
 */
test('MM-T1397 Guest tag in search in:', {tag: '@guest_account'}, async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminClient, adminUser, team, user: guestUser} = await pw.initSetup({userOptions: {prefix: 'guest'}});
    await setGuestConfig(adminClient);
    await adminClient.demoteUserToGuest(guestUser.id);

    // # Log in as the sysadmin and send a direct message to the guest
    const {channelsPage, page} = await pw.testBrowser.login(adminUser!);
    const dm = await adminClient.createDirectChannel([adminUser!.id, guestUser.id]);
    await adminClient.createPost({channel_id: dm.id, message: 'hello'});
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Search for the guest user with the "in:" modifier
    await channelsPage.globalHeader.openSearch();
    await channelsPage.searchBox.toBeVisible();
    await channelsPage.searchBox.searchInput.fill(`in:${guestUser.username}`);

    // * The guest user is suggested without a Guest tag
    const suggestion = page.locator('.suggestion-list__item').filter({hasText: guestUser.username});
    await expect(suggestion).toBeVisible();
    await expect(suggestion.getByText('GUEST', {exact: true})).toHaveCount(0);
});
