// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify searching in the Direct Messages modal while on page 2 of the user list narrows the list to the
 * matching user and removes the pagination controls.
 */
test('MM-T446 DM More... searching from page 2 of user list', {tag: '@direct_messages'}, async ({pw}) => {
    const prefix = 'testuser';
    const {adminClient, team, user} = await pw.initSetup();

    // # Create 52 users so the user must page forward in the DM list
    await adminClient.createUsers(team.id, 52, prefix);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the Direct Messages modal and move to the next page of users
    const modal = await channelsPage.openDirectChannelsModal();
    await modal.nextButton.click();
    await expect(modal.previousButton).toBeVisible();

    // # Search for the current user
    await modal.fillSearchInput(user.username);

    // * Verify the previous / next links do not appear since only 1 record is displayed
    await expect(modal.nextButton).not.toBeVisible();
    await expect(modal.previousButton).not.toBeVisible();

    // * Verify the search does not return wrong users and returns the correct one
    await expect(modal.text(prefix, true)).toHaveCount(0);
    await expect(modal.text(`${user.username}@sample.mattermost.com`)).toBeVisible();
});
