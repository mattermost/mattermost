// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a message opened from search permalink view can be edited, and another member sees the edited text.
 */
test('MM-T180 Edit a message in permalink view', {tag: '@messaging'}, async ({pw}) => {
    const editedWord = `edited search ${pw.random.id()}`;
    const searchWord = `searchtest ${pw.random.id()}`;

    // # Post a searchable message in Town Square
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'permalink-edit');
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const created = await userClient.createPost({channel_id: townSquare.id, message: searchWord});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Search and jump to the permalink view
    await channelsPage.searchFor(searchWord);
    await channelsPage.searchResultsPanel.jumpToResultWithText(searchWord);
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square/${created.id}`));

    // # Edit the post from the permalink view
    const post = await channelsPage.centerView.getPostById(created.id);
    await post.hover();
    await post.postMenu.openDotMenu();
    await channelsPage.postDotMenu.editMenuItem.click();
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.writeMessage(editedWord);
    await channelsPage.centerView.postEdit.input.press('Enter');

    // * Verify the permalink URL drops the post id and the edited text remains
    await expect(page).not.toHaveURL(new RegExp(`/${created.id}`), {timeout: pw.duration.ten_sec});
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/town-square`));
    await post.toContainText(editedWord);
    await post.toBeEdited();

    // # Sign in as another member, search, and jump to the same post
    const {channelsPage: otherChannels, page: otherPage} = await pw.testBrowser.login(otherUser);
    await otherChannels.goto(team.name, 'town-square');
    await otherChannels.toBeVisible();
    await otherChannels.postMessage('hello');
    await otherChannels.searchFor(searchWord);
    await otherChannels.searchResultsPanel.jumpToResultWithText(editedWord);
    await expect(otherPage).toHaveURL(new RegExp(`/${team.name}/channels/town-square/${created.id}`));

    // * Verify the other member sees the edited permalink, then the URL returns to the channel
    const edited = await otherChannels.centerView.getPostById(created.id);
    await edited.toContainText(editedWord);
    await edited.toBeEdited();
    await expect(otherPage).not.toHaveURL(new RegExp(`/${created.id}`), {timeout: pw.duration.ten_sec});
});
