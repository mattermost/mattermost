// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * @objective Verify a markdown quotation in compact view renders the quoted text and does not overlap the previous author's name.
 */
test('MM-T185 Compact view: Markdown quotation', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const [otherUser] = await adminClient.createUsers(team.id, 1, 'quote-compact');
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'message_display', value: 'compact'},
    ]);
    await adminClient.createDirectChannel([user.id, otherUser.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(`Hello${pw.random.id()}`);

    // # Separate the next post from the current user's root, then quote
    await postAsOther(pw, channelsPage, team.name, user, otherUser);
    const firstQuote = `>Hello${pw.random.id()}`;
    await channelsPage.postMessage(firstQuote);

    // * Verify the quotation renders and does not overlap the previous author's name
    await checkQuote(channelsPage, firstQuote);

    // # Quote again after one of the current user's own messages
    await postAsOther(pw, channelsPage, team.name, user, otherUser);
    await channelsPage.postMessage(`Hello${pw.random.id()}`);
    const secondQuote = `>Hello${pw.random.id()}`;
    await channelsPage.postMessage(secondQuote);
    await checkQuote(channelsPage, secondQuote);
});

async function postAsOther(
    pw: PlaywrightExtended,
    channelsPage: ChannelsPage,
    teamName: string,
    user: UserProfile,
    otherUser: UserProfile,
) {
    const {channelsPage: otherChannels} = await pw.testBrowser.login(otherUser);
    await otherChannels.goto(teamName, `@${user.username}`);
    await otherChannels.toBeVisible();
    await otherChannels.postMessage(`Hello${Date.now()}`);

    await channelsPage.goto(teamName, `@${otherUser.username}`);
    await channelsPage.toBeVisible();
}

async function checkQuote(channelsPage: ChannelsPage, message: string) {
    const post = await channelsPage.getLastPost();
    const quote = post.container.locator('blockquote');

    // * Verify the quotation text is the message without the markdown marker
    await expect(quote.locator('p')).toHaveText(message.slice(1));

    // * Verify the previous author's name does not overlap the quotation
    const userName = channelsPage.page.locator('.other--root .user-popover').last();
    const userBox = await userName.boundingBox();
    const quoteBox = await quote.boundingBox();
    expect(userBox).not.toBeNull();
    expect(quoteBox).not.toBeNull();
    if (!userBox || !quoteBox) {
        return;
    }
    const separated = userBox.x + userBox.width < quoteBox.x || userBox.y + userBox.height < quoteBox.y;
    expect(separated).toBe(true);
}
