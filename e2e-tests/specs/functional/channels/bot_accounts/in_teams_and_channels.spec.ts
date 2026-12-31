// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getAdminClient, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

let originalRestriction: string | undefined;

test.beforeEach(async () => {
    // # Restrict account creation to a sample domain, like the original suite
    const {adminClient} = await getAdminClient();
    originalRestriction = (await adminClient.getConfig()).TeamSettings.RestrictCreationToDomains;
    await adminClient.patchConfig({TeamSettings: {RestrictCreationToDomains: 'sample.mattermost.com'}});
});

test.afterEach(async () => {
    const {adminClient} = await getAdminClient();
    await adminClient.patchConfig({TeamSettings: {RestrictCreationToDomains: originalRestriction}});
});

async function setup(pw: PlaywrightExtended, channelName?: string) {
    const {adminClient, team, user} = await pw.initSetup();
    const channel = channelName
        ? await adminClient.createChannel(
              pw.random.channel({
                  teamId: team.id,
                  name: channelName,
                  displayName: 'A Channel',
                  type: 'O',
                  unique: true,
              }),
          )
        : undefined;
    if (channel) {
        await adminClient.addToChannel(user.id, channel.id);
    }
    const bot = await adminClient.createBot({
        username: `bot-${pw.random.id()}`,
        display_name: `Test Bot ${pw.random.id()}`,
    });
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, channel?.name ?? 'town-square');
    await channelsPage.toBeVisible();
    return {adminClient, team, bot, channel, channelsPage, page};
}

async function inviteBotToTeam(
    channelsPage: Awaited<ReturnType<typeof setup>>['channelsPage'],
    team: {display_name: string},
    username: string,
) {
    // # Open the invite people modal from the team menu
    await channelsPage.sidebarLeft.teamMenuButton.click();
    await channelsPage.teamMenu.toBeVisible();
    await channelsPage.teamMenu.clickInvitePeople();

    // # Enter the bot username and submit
    const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
    await inviteModal.toBeVisible();
    await inviteModal.inviteByEmail(username);

    // * Verify the bot was added to the team
    const invited = await channelsPage.getMembersInvitedModal(team.display_name);
    await invited.toBeVisible();
    await expect(invited.sentSection).toContainText(`@${username}`);
    expect(await invited.getSentResultReason()).toBe('This member has been added to the team.');
    await invited.close();
}

/**
 * @objective Verify a bot can be added to a team from the invite people modal.
 */
test('MM-T1814 Add a BOT to a team', {tag: ['@bot_accounts', '@domain_restriction']}, async ({pw}) => {
    const {team, bot, channelsPage} = await setup(pw);

    // # Invite the bot to the team
    await inviteBotToTeam(channelsPage, team, bot.username);

    // * Verify the system message in the channel
    await channelsPage.centerView.getPostByText(`@${bot.username} added to the team by you.`);
});

/**
 * @objective Verify a bot can be added to a team that has email domain restrictions.
 */
test(
    'MM-T1815 Add a BOT to a team that has email restricted',
    {tag: ['@bot_accounts', '@domain_restriction']},
    async ({pw}) => {
        const {team, bot, channelsPage} = await setup(pw);

        // # Invite the bot to the team that restricts creation to a sample domain
        await inviteBotToTeam(channelsPage, team, bot.username);

        // * Verify the system message in the channel
        await channelsPage.centerView.getPostByText(`@${bot.username} added to the team by you.`);
    },
);

/**
 * @objective Verify a bot that is a team member can be added to a channel.
 */
test('MM-T1816 Add a BOT to a channel', {tag: ['@bot_accounts', '@domain_restriction']}, async ({pw}) => {
    const {adminClient, team, bot, channelsPage} = await setup(pw, 'a-chan');

    // # Add the bot to the team
    await adminClient.addToTeam(team.id, bot.user_id);

    // # Add the bot to the channel through the members panel
    const channelMenu = await channelsPage.openChannelMenu();
    await channelMenu.members.click();
    await channelsPage.sidebarRight.toBeVisible();
    await channelsPage.sidebarRight.addMembersButton.click();
    const addModal = channelsPage.getAddPeopleToChannelModal();
    await addModal.search(bot.username);
    await expect(addModal.text(bot.username).first()).toBeVisible();
    await addModal.selectHighlighted();
    await addModal.addButton.click();
    await expect(addModal.container).not.toBeVisible();

    // * Verify the system message in the channel
    await channelsPage.centerView.getPostByText(`@${bot.username} added to the channel by you.`);
});

/**
 * @objective Verify inviting a bot that is not on the team to a channel shows a message that the bot must join the team first.
 */
test(
    'MM-T1817 Add a BOT to a channel that is not on the Team',
    {tag: ['@bot_accounts', '@domain_restriction']},
    async ({pw}) => {
        const {bot, channelsPage} = await setup(pw, 'a-chan');

        // # Invite the bot, which is not a team member, with the slash command
        await channelsPage.postMessage(`/invite @${bot.username} `);

        // * Verify the message in the channel
        await channelsPage.centerView.getPostByText(
            `You can add @${bot.username} to this channel once they are members of`,
        );
    },
);

/**
 * @objective Verify mentioning a bot that is a team member does not post an ephemeral message offering to add it to the channel.
 */
test(
    'MM-T1818 No ephemeral post about Adding a bot to a channel When Bot is mentioned',
    {tag: ['@bot_accounts', '@domain_restriction']},
    async ({pw}) => {
        const {adminClient, team, bot, channelsPage} = await setup(pw, 'a-chan');

        // # Add the bot to the team
        await adminClient.addToTeam(team.id, bot.user_id);

        // # Mention the bot
        const message = `hey @${bot.username}, tell me a rhyme..`;
        await channelsPage.postMessage(message);

        // * Verify the last post is the message and no ephemeral post follows it
        const last = await channelsPage.getLastPost();
        await expect(last.container).toContainText(message);

        // # Post a follow-up message: the server would have sent the ephemeral post before handling it
        const followUp = `follow-up ${pw.random.id()}`;
        await channelsPage.postMessage(followUp);
        await channelsPage.centerView.getPostByText(followUp);

        // * No ephemeral post was shown
        await expect(channelsPage.centerView.postViews.filter({hasText: '(Only visible to you)'})).toHaveCount(0);
    },
);
