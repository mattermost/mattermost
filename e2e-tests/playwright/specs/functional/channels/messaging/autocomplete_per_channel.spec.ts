// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify an identical "@" draft keeps its autocomplete in the channel where it was started and does not show it in another channel.
 */
test('MM-T132 Identical message drafts show autocomplete in each channel', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const channelA = await adminClient.createPublicChannel(team.id, 'Channel A');
    const channelB = await adminClient.createPublicChannel(team.id, 'Channel B');
    await adminClient.addToChannel(user.id, channelA.id);
    await adminClient.addToChannel(user.id, channelB.id);

    // # Open channel A and start a draft that is just "@"
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channelA.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');
    await channelsPage.centerView.postCreate.typeMessage('@');

    // * Verify the at-mention autocomplete is open in channel A
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();

    // # Switch to channel B
    await channelsPage.sidebarLeft.goToItem(channelB.name);

    // * Verify channel B is open and has no autocomplete
    await expect(page).toHaveURL(new RegExp(`/channels/${channelB.name}`));
    await expect(channelsPage.centerView.postCreate.suggestionList).not.toBeVisible();

    // # Start the same "@" draft in channel B
    await channelsPage.centerView.postCreate.typeMessage('@');

    // * Verify the autocomplete is open in channel B
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();

    // # Leave and come back to channel A
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await channelsPage.sidebarLeft.goToItem(channelA.name);

    // * Verify channel A restored the "@" draft
    await expect(page).toHaveURL(new RegExp(`/channels/${channelA.name}`));
    const input = channelsPage.centerView.postCreate.input;
    await expect(input).toContainText('@');

    // # Edit the restored draft. Suggestions open on an editor update, not when the draft is shown.
    await input.click();
    await input.pressSequentially('a');
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();
    await input.press('Backspace');
    await expect(input).toContainText('@');

    // * Verify the autocomplete is open again
    await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();
});
