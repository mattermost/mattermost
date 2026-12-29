// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify adding the first user to a new group message: matching users are listed alphabetically, the
 * selected user is removed from the list, the search is cleared and focused, and the remaining count is updated.
 */
test('MM-T459 Group Messaging: Add first user', {tag: '@direct_messages'}, async ({pw}) => {
    const searchTerm = '0aa';
    const {adminClient, team, user} = await pw.initSetup();

    // # Add 3 users to the team that should be alphabetically sorted
    for (const prefix of ['0aadam', '0aabadam', 'beatrice']) {
        await adminClient.createUsers(team.id, 1, prefix);
    }

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the Direct Messages modal and type part of a username matching the created users
    const modal = await channelsPage.openDirectChannelsModal();
    await modal.fillSearchInput(searchTerm);

    // * Verify the list only contains users matching the query, sorted alphabetically
    const userNames = modal.results.locator('[id*="displayedUserName"]');
    await expect(userNames).toHaveCount(2);
    const matching = (await userNames.allTextContents()).map((name: string) => name.trim());
    for (const name of matching) {
        expect(name).toContain(searchTerm);
    }
    expect(matching).toEqual([...matching].sort((a, b) => a.localeCompare(b, 'en')));

    // # Select the first matching user with the keyboard
    await modal.searchInput.press('ArrowDown');
    await modal.searchInput.press('Enter');

    // * Verify the selected user is displayed as a selected value with a remove button
    const selected = modal.container.locator('.react-select__multi-value');
    await expect(selected).toHaveCount(1);
    await expect(modal.container.locator('.react-select__multi-value__remove')).toHaveCount(1);
    const selectedName = ((await selected.textContent()) ?? '').trim();

    // * Verify the remaining list no longer contains the selected user and is still sorted
    await expect(userNames.filter({hasText: selectedName})).toHaveCount(0);
    const remaining = (await userNames.allTextContents()).map((name: string) => name.trim());
    expect(remaining.length).toBeGreaterThan(0);
    expect(remaining).toEqual([...remaining].sort((a, b) => a.localeCompare(b, 'en')));

    // * Verify the search input is focused and cleared
    await expect(modal.searchInput).toBeFocused();
    await expect(modal.searchInput).toHaveValue('');

    // * Verify the help text shows 6 more people can be added
    await expect(modal.memberLimitHelpText).toContainText('You can add 6 more people');
});
