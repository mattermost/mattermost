// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a group message can be started from the direct messages dialog, excluding yourself, and is offered again.
 */
test('MM-T3319 Add GM', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser1 = await pw.createNewUserProfile(adminClient, {prefix: 'gm-a'});
    const otherUser2 = await pw.createNewUserProfile(adminClient, {prefix: 'gm-b'});
    await adminClient.addToTeam(team.id, otherUser1.id);
    await adminClient.addToTeam(team.id, otherUser2.id);

    // # Open the direct messages dialog from Town Square
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    const modal = await channelsPage.openDirectChannelsModal();

    // # Add two other people
    await modal.selectUser(otherUser1);
    await modal.selectUser(otherUser2);

    // * Searching yourself shows your row and does not add you to the group
    await modal.fillSearchInput(user.username);
    await expect(modal.results.getByText('(you)')).toBeVisible();
    await expect(modal.getRemoveButton(user.username)).toHaveCount(0);
    await expect(modal.getRemoveButton(otherUser1.username)).toBeVisible();
    await expect(modal.getRemoveButton(otherUser2.username)).toBeVisible();

    // # Start the group message and post in it
    await modal.goToChannel();
    await channelsPage.postMessage('Hi!');
    await (await channelsPage.getLastPost()).toContainText('Hi!');

    // # Open the dialog again and search for one member
    const again = await channelsPage.openDirectChannelsModal();
    await again.fillSearchInput(otherUser2.username);

    // * The existing group message lists both other members
    const row = again.results.getByTestId('group-message-row').filter({hasText: otherUser2.username});
    await expect(row).toBeVisible();
    await expect(row).toContainText(otherUser1.username);
    await expect(row).toContainText(otherUser2.username);
});
