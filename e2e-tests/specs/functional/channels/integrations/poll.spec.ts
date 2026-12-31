// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    expect,
    getAdminClient,
    installAndEnablePlugin,
    MatterpollPlugin,
    removePluginIfInstalled,
    restoreConfigSectionsAfterEach,
    test,
} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const matterpollPluginId = 'com.github.matterpoll.matterpoll';
const matterpollPluginUrl =
    'https://github.com/matterpoll/matterpoll/releases/download/v1.8.0/com.github.matterpoll.matterpoll-1.8.0.tar.gz';

const tags = ['@integrations', '@plugin'];

// The tests enable plugins; put PluginSettings back and remove the plugin they install
test.afterEach(async () => {
    const {adminClient} = await getAdminClient();
    await removePluginIfInstalled(adminClient, matterpollPluginId);
});
// Registered after the removal so the plugin is removed while plugins are still enabled
restoreConfigSectionsAfterEach(['PluginSettings']);

async function setup(pw: PlaywrightExtended) {
    // # Render poll attachments with the legacy attachment components, which these assertions target
    await pw.ensureFeatureFlag('MmBlocksEnabled', false);

    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);

    // # Enable plugins and install the matterpoll plugin
    await adminClient.patchConfig({PluginSettings: {Enable: true}});
    await installAndEnablePlugin(adminClient, matterpollPluginUrl, matterpollPluginId);

    return {team, user, otherUser};
}

/**
 * @objective Verify the full /poll lifecycle: create, vote, change vote, reply poll in RHS, vote by another user and end the poll.
 */
test('MM-T576_1 /poll', {tag: tags}, async ({pw}) => {
    const {team, user, otherUser} = await setup(pw);
    const question = 'Do you like https://mattermost.com?';

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a poll with a link in the question
    await channelsPage.postMessage(`/poll "${question}"`);
    const matterpoll = new MatterpollPlugin(page);
    const poll = matterpoll.pollPost('Do you like');

    // * The poll displays and the URL renders as a live link
    await expect(matterpoll.botButton(poll)).toBeVisible();
    await expect(matterpoll.link(poll, 'https://mattermost.com')).toHaveAttribute('href', 'https://mattermost.com');

    // # Vote "Yes"
    await matterpoll.answer(poll, 'Yes').click();

    // * The vote is counted (the plugin no longer posts an ephemeral confirmation)
    await expect(poll).toContainText('Total votes: 1');

    // # Change the vote to "No"
    await matterpoll.answer(poll, 'No').click();

    // * The vote is moved, not added
    await expect(poll).toContainText('Total votes: 1');

    // # Post a message and reply to it from the RHS with /poll reply
    await channelsPage.postMessage(`message ${pw.random.id()}`);
    const lastPost = await channelsPage.getLastPost();
    await lastPost.reply();
    await channelsPage.sidebarRight.postMessage('/poll reply');

    // * A poll displays in the RHS
    await expect(matterpoll.botButton(channelsPage.sidebarRight.container)).toBeVisible();

    // # Another user votes "No"
    const other = await pw.testBrowser.login(otherUser);
    await other.channelsPage.goto(team.name, 'off-topic');
    await other.channelsPage.toBeVisible();
    const otherMatterpoll = new MatterpollPlugin(other.page);
    const otherPoll = otherMatterpoll.pollPost('Do you like');
    await otherMatterpoll.answer(otherPoll, 'No').click();
    await expect(otherPoll).toContainText('Total votes: 2');

    // # The creator ends the poll
    await channelsPage.reload();
    await matterpoll.endPoll(matterpoll.pollPost('Do you like')).click();
    await matterpoll.endConfirmButton.click();

    // * The original poll shows it ended and who created it
    const original = matterpoll.pollPost('This poll has ended');
    await expect(original).toBeVisible();
    await expect(original).toContainText(user.nickname);

    // * The "ended" message is posted as a reply, so it shows in the thread
    await matterpoll.repliesButton(original).click();
    await expect(channelsPage.sidebarRight.contentWithText(`The poll ${question} has ended`)).toBeVisible();
});

/**
 * @objective Verify voting on a poll increases the total vote count.
 */
test('MM-T576_2 /poll', {tag: tags}, async ({pw}) => {
    const {team, user} = await setup(pw);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a poll with custom answers
    await channelsPage.postMessage('/poll "Q" "A1" "A2"');
    const matterpoll = new MatterpollPlugin(page);
    const poll = matterpoll.pollPost('Total votes');
    await expect(poll).toContainText('Total votes: 0');

    // # Click an answer option
    await matterpoll.answer(poll, 'A1').click();

    // * The vote count goes up
    await expect(poll).toContainText('Total votes: 1');
});

/**
 * @objective Verify ending a poll posts a message with a link back to the poll, which lists the voters.
 */
test('MM-T576_3 /poll', {tag: tags}, async ({pw}) => {
    const {team, user, otherUser} = await setup(pw);
    const question = 'Do you like https://mattermost.com?';
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a poll and vote
    await channelsPage.postMessage(`/poll "${question}"`);
    const matterpoll = new MatterpollPlugin(page);
    const poll = matterpoll.pollPost('Do you like');
    await matterpoll.answer(poll, 'Yes').click();
    await expect(poll).toContainText('Total votes: 1');

    // # Another user votes
    const other = await pw.testBrowser.login(otherUser);
    await other.channelsPage.goto(team.name, 'off-topic');
    await other.channelsPage.toBeVisible();
    const otherMatterpoll = new MatterpollPlugin(other.page);
    const otherPoll = otherMatterpoll.pollPost('Do you like');
    await otherMatterpoll.answer(otherPoll, 'Yes').click();
    await expect(otherPoll).toContainText('Total votes: 2');

    // # The creator ends the poll
    await channelsPage.reload();
    await matterpoll.endPoll(matterpoll.pollPost('Do you like')).click();
    await matterpoll.endConfirmButton.click();

    // * A reply in the poll's thread announces the poll ended, with a "here" link
    await matterpoll.repliesButton(matterpoll.pollPost('This poll has ended')).click();
    const ended = channelsPage.sidebarRight.contentWithText(
        `The poll ${question} has ended and the original post has been updated. You can jump to it by pressing here.`,
    );
    await expect(ended).toBeVisible();

    // * The "here" link is a permalink to the poll post
    const here = matterpoll.link(ended, 'here');
    await expect(here).toHaveAttribute('href', /\/pl\/\w+$/);

    // # Click the "here" link
    await here.click();

    // * The poll post lists the voters (the permalink highlight is too short-lived to assert reliably)
    const original = matterpoll.pollPost('This poll has ended');
    await expect(original).toBeVisible();
    await expect(matterpoll.text(original, `@${user.username}`)).toBeVisible();
    await expect(matterpoll.text(original, `@${otherUser.username}`)).toBeVisible();
});

/**
 * @objective Verify emoji names in a poll question and answers render as emoji.
 */
test('MM-T576_4 /poll', {tag: tags}, async ({pw}) => {
    const {team, user} = await setup(pw);
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Post a poll using emoji names
    await channelsPage.postMessage('/poll  ":pizza:" ":thumbsup:" ":thumbsdown:"');
    const matterpoll = new MatterpollPlugin(page);
    const poll = matterpoll.pollPost('Total votes');

    // * The question shows the pizza emoji instead of the word
    await expect(matterpoll.questionEmoji(poll, 'pizza')).toBeVisible();
    await expect(matterpoll.text(poll, 'pizza')).toHaveCount(0);

    // * The answers show emoji instead of words
    await expect(matterpoll.answerEmoji(poll, 'thumbsup')).toBeVisible();
    await expect(matterpoll.answerEmoji(poll, 'thumbsdown')).toBeVisible();
    await expect(matterpoll.text(poll, 'thumbsup')).toHaveCount(0);
    await expect(matterpoll.text(poll, 'thumbsdown')).toHaveCount(0);
});
