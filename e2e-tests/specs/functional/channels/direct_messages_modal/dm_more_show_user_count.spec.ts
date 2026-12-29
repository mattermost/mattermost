// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the Direct Messages modal shows the filtered and total member counts after searching.
 */
test('MM-T444 DM More... show user count', {tag: '@direct_messages'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const unique = pw.random.id(4);

    // # Create 4 users with prefix 'common' and 2 users with a unique prefix
    await adminClient.createUsers(team.id, 4, 'common');
    await adminClient.createUsers(team.id, 2, unique);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the Direct Messages modal and grab the total number of users before filtering
    const modal = await channelsPage.openDirectChannelsModal();
    await expect(modal.memberLimitHelpText).toContainText(/of \d+ members/);
    const helpText = (await modal.memberLimitHelpText.textContent()) ?? '';
    const totalUsers = helpText.match(/of (\d+) members/)?.[1];

    // # Filter the list by the unique prefix
    await modal.fillSearchInput(unique);

    // * Verify 2 unique users are displayed
    await modal.toHaveNResults(2);

    // * Verify the help text shows the remaining people and the filtered/total member counts
    await expect(modal.memberLimitHelpText).toContainText('You can add 7 more people');
    await expect(modal.memberLimitHelpText).toContainText(`2 of ${totalUsers} members`);
});
