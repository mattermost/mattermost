// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended, ChannelsPage} from '@mattermost/playwright-lib';

const emoji = 'slightly_frowning_face';
const otherEmoji = 'sweat_smile';

type Seed = {
    user: UserProfile;
    other: UserProfile;
    team: Team;
    channel: Channel;
    postId: string;
};

async function seedReactionPost(pw: PlaywrightExtended): Promise<Seed> {
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'reactor'});
    await adminClient.addToTeam(team.id, other.id);
    const channel = await adminClient.createPublicChannel(team.id, `Reactions ${pw.random.id()}`);
    await adminClient.addToChannel(user.id, channel.id);
    await adminClient.addToChannel(other.id, channel.id);
    const post = await userClient.createPost({channel_id: channel.id, message: `react-${pw.random.id()}`});
    return {user, other, team, channel, postId: post.id};
}

async function openChannel(pw: PlaywrightExtended, who: UserProfile, teamName: string, channelName: string) {
    const {channelsPage, page} = await pw.testBrowser.login(who);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

async function addReaction(channelsPage: ChannelsPage, postId: string, pickerName: string) {
    const post = await channelsPage.centerView.getPostById(postId);
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.toBeVisible();
    await channelsPage.reactionEmojiPicker.clickEmoji(pickerName);
}

function reaction(page: Page, postId: string, name: string) {
    return page.locator(`#postReaction-${postId}-${name}`);
}

async function expectCount(page: Page, postId: string, name: string, count: number) {
    const button = reaction(page, postId, name);
    await expect(button).toBeVisible();
    await expect(button.locator('.Reaction__number--display')).toHaveText(String(count));
}

/**
 * @objective Verify a reaction added in a channel is visible to another member.
 */
test('adding a reaction to a post is visible to another user in the channel', {tag: '@messaging'}, async ({pw}) => {
    const {user, other, team, channel, postId} = await seedReactionPost(pw);

    // # Add a slightly frowning face reaction
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    await addReaction(channelsPage, postId, 'slightly frowning face');

    // * Verify the reaction count is one
    await expectCount(page, postId, emoji, 1);

    // # Open the channel as the other member
    const otherSession = await openChannel(pw, other, team.name, channel.name);

    // * Verify the other member sees the same reaction
    await expectCount(otherSession.page, postId, emoji, 1);
});

/**
 * @objective Verify a second member clicking an existing reaction increases its count.
 */
test('another user adding to existing reaction increases reaction count', {tag: '@messaging'}, async ({pw}) => {
    const {user, other, team, channel, postId} = await seedReactionPost(pw);

    // # Add the first reaction
    const first = await openChannel(pw, user, team.name, channel.name);
    await addReaction(first.channelsPage, postId, 'slightly frowning face');

    // * Verify the count is one
    await expectCount(first.page, postId, emoji, 1);

    // # Sign in as the other member and click the same reaction
    const second = await openChannel(pw, other, team.name, channel.name);
    await reaction(second.page, postId, emoji).click();

    // * Verify the count is two
    await expectCount(second.page, postId, emoji, 2);
});

/**
 * @objective Verify a reaction the current user added uses the highlighted reacted style.
 */
test('a reaction added by current user has highlighted background color', {tag: '@messaging'}, async ({pw}) => {
    const {user, team, channel, postId} = await seedReactionPost(pw);

    // # Add a reaction
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    await addReaction(channelsPage, postId, 'slightly frowning face');

    // * Verify the count is one and the reaction is highlighted for this user
    await expectCount(page, postId, emoji, 1);
    await channelsPage.centerView.postCreate.input.hover();
    const button = reaction(page, postId, emoji);
    await expect(button).toHaveClass(/Reaction--reacted/);
    await expect(button).toHaveCSS('background-color', 'rgba(28, 88, 217, 0.08)');
});

/**
 * @objective Verify clicking your own reaction removes only your reaction from a shared count.
 */
test("can click another user's reaction to detract from it", {tag: '@messaging'}, async ({pw}) => {
    const {user, other, team, channel, postId} = await seedReactionPost(pw);

    // # Add the first reaction
    const first = await openChannel(pw, user, team.name, channel.name);
    await addReaction(first.channelsPage, postId, 'slightly frowning face');
    await expectCount(first.page, postId, emoji, 1);

    // # The other member adds the same reaction
    const second = await openChannel(pw, other, team.name, channel.name);
    await reaction(second.page, postId, emoji).click();
    await expectCount(second.page, postId, emoji, 2);

    // # The original author clicks the reaction again
    const author = await openChannel(pw, user, team.name, channel.name);
    await reaction(author.page, postId, emoji).click();

    // * Verify only the other member's reaction remains
    await expectCount(author.page, postId, emoji, 1);
});

/**
 * @objective Verify another emoji can be added from the reaction picker on a post that already has one.
 */
test('can add a reaction to a post with an existing reaction', {tag: '@messaging'}, async ({pw}) => {
    const {user, other, team, channel, postId} = await seedReactionPost(pw);

    // # Add the first reaction
    const first = await openChannel(pw, user, team.name, channel.name);
    await addReaction(first.channelsPage, postId, 'slightly frowning face');
    await expectCount(first.page, postId, emoji, 1);

    // # The other member opens the add-reaction control and chooses a second emoji
    const second = await openChannel(pw, other, team.name, channel.name);
    const post = await second.channelsPage.centerView.getPostById(postId);
    await post.hover();
    await post.container.locator(`#addReaction-${postId}`).click();
    await second.channelsPage.reactionEmojiPicker.toBeVisible();
    await second.channelsPage.reactionEmojiPicker.searchEmoji('sweat');
    await second.channelsPage.reactionEmojiPicker.clickEmoji('sweat smile');

    // * Verify the picker closes and the second emoji is on the post
    await second.channelsPage.reactionEmojiPicker.notToBeVisible();
    await expect(reaction(second.page, postId, otherEmoji)).toBeVisible();
});

/**
 * @objective Verify clicking one of your reactions removes that emoji and leaves the other in place.
 */
test('can remove a reaction to a post with an existing reaction', {tag: '@messaging'}, async ({pw}) => {
    const {user, team, channel, postId} = await seedReactionPost(pw);

    // # Add two reactions
    const {channelsPage, page} = await openChannel(pw, user, team.name, channel.name);
    await addReaction(channelsPage, postId, 'slightly frowning face');
    await expectCount(page, postId, emoji, 1);
    const post = await channelsPage.centerView.getPostById(postId);
    await post.openReactionPicker();
    await channelsPage.reactionEmojiPicker.searchEmoji('sweat');
    await channelsPage.reactionEmojiPicker.clickEmoji('sweat smile');
    await expectCount(page, postId, otherEmoji, 1);

    // # Click the second emoji to remove it
    await reaction(page, postId, otherEmoji).click();

    // * Verify that emoji is gone and the first reaction remains
    await expect(reaction(page, postId, otherEmoji)).toHaveCount(0);
    await expectCount(page, postId, emoji, 1);
});
