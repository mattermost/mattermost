// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {setupSearchData, randomLetters, verifyAtMentionSuggestion} from './helpers';

/**
 * @objective Verify the @mention autocomplete puts channel members before non-members when searching the database.
 */
test('MM-T4081 Users in correct in/out of channel sections', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminClient, adminUser, team, users} = await setupSearchData(pw, prefix);

    // # Create a channel and add Thor, but not Loki, to it
    const channel = await adminClient.createPublicChannel(team.id, 'New Channel', 'new-channel');
    const thor = await adminClient.getUserByUsername(users.thor.username);
    await adminClient.addToChannel(thor.id, channel.id);

    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, channel.name);
    await channelsPage.toBeVisible();

    // # Start an at mention that returns two users (they share a last name)
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}odinson`);
    await expect(postCreate.suggestionList).toBeVisible();

    // * Thor, a channel member, is listed first and selected
    await verifyAtMentionSuggestion(page, users.thor);
    await expect(postCreate.selectedSuggestion).toContainText(`@${users.thor.username}`);

    // * Loki, who is not a channel member, is listed but not selected
    await verifyAtMentionSuggestion(page, users.loki);
    await expect(postCreate.selectedSuggestion).not.toContainText(`@${users.loki.username}`);
});

/**
 * @objective Verify a DM can be opened with a user who is not on the team or in the DM sidebar, found through the database search.
 */
test(
    'MM-T4082 DM can be opened with a user not on your team or in your DM channel sidebar',
    {tag: '@autocomplete'},
    async ({pw}) => {
        const prefix = randomLetters(3);
        const {adminUser, team, users} = await setupSearchData(pw, prefix);
        const {thor} = users;

        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the direct message modal and search for Thor
        const modal = await channelsPage.openDirectChannelsModal();
        await modal.fillSearchInput(thor.username);

        // * There is only one result, with the expected name and email
        await modal.toHaveNResults(1);
        const row = modal.results.getByTestId('direct-message-row');
        await expect(row).toContainText(`@${thor.username} - ${thor.first_name} ${thor.last_name} (${thor.nickname})`);
        await expect(row).toContainText(thor.email);

        // # Select the result and click Go
        await row.click();
        await modal.goToChannel();

        // * The direct message channel with Thor opens
        await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${thor.username}$`));
        await channelsPage.centerView.header.toHaveTitle(thor.username);
    },
);
