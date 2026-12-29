// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();
    const [userOne] = await adminClient.createUsers(team.id, 1, 'aaa');
    const [userTwo] = await adminClient.createUsers(team.id, 1, 'bbb');
    const [userThree] = await adminClient.createUsers(team.id, 1, 'ccc');
    const members = [user, userOne, userTwo, userThree];
    const channel = await adminClient.createGroupChannel(members.map((member) => member.id));

    const usernames = members
        .map((member) => member.username)
        .sort((a, b) => a.localeCompare(b, 'en', {numeric: true}));
    const otherUsernames = usernames.filter((username) => username !== user.username);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.gotoMessage(team.name, channel.name);
    await channelsPage.toBeVisible();

    return {channelsPage, otherUsernames};
}

/**
 * @objective Verify searching with in:[group message members] returns posts from that group message.
 */
test('S14673 Search "in:[username]" returns results in GMs', {tag: ['@search', '@filesearch']}, async ({pw}) => {
    const {channelsPage, otherUsernames} = await setup(pw);
    const {searchBox} = channelsPage;
    const {searchInput} = searchBox;

    // # Post a message
    const message = `hello${pw.random.id()}`;
    await channelsPage.postMessage(message);

    // # Type "in:" in the search input
    await channelsPage.globalHeader.openSearch();
    await searchInput.pressSequentially('in:');

    // # Select the group message from the suggestions
    // The suggestion names the group by its members, and whether the current user is listed is up to the webapp
    let groupOption = searchBox.container.getByRole('option');
    for (const username of otherUsernames) {
        groupOption = groupOption.filter({hasText: username});
    }
    await groupOption.click();

    // # Search for the message: selecting the suggestion already completed the channel term
    await searchInput.pressSequentially(message);
    await searchInput.press('Enter');
    await channelsPage.searchResultsPanel.toBeVisible();

    // * Exactly one result is returned from the group channel and matches the message
    const results = channelsPage.searchResultsPanel.getResultItems();
    await expect(results).toHaveCount(1);
    await expect(results.first()).toContainText(otherUsernames.join(', '));
    await expect(channelsPage.searchResultsPanel.getHighlightedTerms()).toHaveText(message);
});

/**
 * @objective Verify searching with in:[group message members] returns file results from that group message.
 */
test('Search "in:[username]" returns results file in GMs', {tag: ['@search', '@filesearch']}, async ({pw}) => {
    const {channelsPage, otherUsernames} = await setup(pw);
    const {searchBox} = channelsPage;
    const {searchInput} = searchBox;

    // # Post a file to the group message
    await channelsPage.postMessage('', ['sample-doc.doc']);

    // # Type "in:" in the search input and select the group message
    await channelsPage.globalHeader.openSearch();
    await searchInput.pressSequentially('in:');
    // The suggestion names the group by its members, and whether the current user is listed is up to the webapp
    let groupOption = searchBox.container.getByRole('option');
    for (const username of otherUsernames) {
        groupOption = groupOption.filter({hasText: username});
    }
    await groupOption.click();

    // # Search for the file name
    await searchInput.pressSequentially('sample-doc');
    await searchInput.press('Enter');
    await channelsPage.searchResultsPanel.toBeVisible();

    // # Open the files tab
    await expect(channelsPage.searchResultsPanel.filesTab).toBeVisible();
    await channelsPage.searchResultsPanel.filesTab.click();

    // * Exactly one file result is returned, tagged as a group message
    const results = channelsPage.searchResultsPanel.getResultItems();
    await expect(results).toHaveCount(1);
    await expect(results.first()).toContainText('Group Message');
    await expect(results.first()).toContainText('sample-doc.doc');
});
