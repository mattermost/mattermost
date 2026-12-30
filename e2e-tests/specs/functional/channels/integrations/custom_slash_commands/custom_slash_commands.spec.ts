// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {
    expect,
    patchConfigWithRestore,
    setupFileServer,
    test,
    sendMessageToChannelUrl,
} from '@mattermost/playwright-lib';
import type {IntegrationsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

import {createCommand, runSlashCommand} from './custom_slash_commands_helpers';

const trigger = 'my_trigger';

let iconURL: string;
let fileServerHostname: string;
setupFileServer().then((serverUrl) => {
    iconURL = `${serverUrl}/mattermost-icon.png`;
    fileServerHostname = new URL(serverUrl).hostname;
});

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser, team, user} = await pw.initSetup();
    const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
    const session = await pw.testBrowser.login(adminUser!);
    return {adminClient, adminUser: adminUser!, team, user, townSquare, ...session};
}

async function editFirstCommand(integrationsPage: IntegrationsPage, teamName: string) {
    await integrationsPage.gotoInstalledCommands(teamName);
    await integrationsPage.list.firstItem().editText.click();
}

async function deleteCommand(integrationsPage: IntegrationsPage, teamName: string, commandTrigger: string) {
    // # Open the slash commands page
    await integrationsPage.gotoInstalledCommands(teamName);
    const item = integrationsPage.list.item(`- /${commandTrigger}`);

    // * The command is listed
    await expect(item.container).toHaveCount(1);

    // # Delete it
    await item.deleteText.click();
    await integrationsPage.list.confirmDelete();

    // * It no longer shows in the list
    await expect(integrationsPage.list.text(`- /${commandTrigger}`)).toHaveCount(0);
}

test.describe('Slash commands', () => {
    test.beforeEach(async ({pw, request}) => {
        await pw.requireWebhook(request);
    });

    /**
     * @objective Verify custom slash commands run in a group message and a direct message.
     */
    test('MM-T669 Custom slash command in DM and GM', {tag: '@integrations'}, async ({pw}) => {
        const gmTrigger = 'gm_trigger';
        const dmTrigger = 'dm_trigger';
        const {adminClient, adminUser, team, user, integrationsPage, channelsPage} = await setup(pw);

        // # Create a group message of at least 3 users, plus another user for a DM
        const groupUsers = [];
        for (const prefix of ['charlie', 'diana', 'eddie']) {
            const groupUser = await pw.createNewUserProfile(adminClient, {prefix});
            await adminClient.addToTeam(team.id, groupUser.id);
            groupUsers.push(groupUser);
        }
        const groupChannel = await adminClient.createGroupChannel([
            adminUser.id,
            user.id,
            ...groupUsers.map((u) => u.id),
        ]);
        const otherUser = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(team.id, otherUser.id);
        const dmChannel = await adminClient.createDirectChannel([adminUser.id, otherUser.id]);

        // # Add commands that reply in the GM and DM
        await createCommand(adminClient, team.id, gmTrigger, sendMessageToChannelUrl(groupChannel.id));
        await createCommand(adminClient, team.id, dmTrigger, sendMessageToChannelUrl(dmChannel.id));

        // * Running the command in the GM replies with a bot post
        await runSlashCommand(channelsPage, team.name, groupChannel.name, gmTrigger);

        // * Running the command in the DM replies with a bot post
        await runSlashCommand(channelsPage, team.name, `@${otherUser.username}`, dmTrigger);

        // # Cleanup commands
        await deleteCommand(integrationsPage, team.name, dmTrigger);
        await deleteCommand(integrationsPage, team.name, gmTrigger);
    });

    /**
     * @objective Verify a user who can only manage their own slash commands does not get to see, edit or delete another user's slash command.
     */
    test("MM-T696 Can't delete other user's slash command", {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, user} = await setup(pw);

        // # Create a command as admin and let all users manage their own slash commands
        await createCommand(adminClient, team.id, trigger, 'http://dot.com');
        const role = await adminClient.getRoleByName('system_user');
        await adminClient.patchRole(role.id, {
            permissions: [...role.permissions, 'manage_own_slash_commands'],
        });

        // # Log in as another user and open the slash commands page
        const {integrationsPage} = await pw.testBrowser.login(user);
        const {list} = integrationsPage;
        await integrationsPage.gotoInstalledCommands(team.name);

        // * The page loads, and the command of the other user is not listed so it cannot be edited or deleted
        await expect(list.heading('Slash Commands')).toBeVisible();
        await expect(list.text('Slash commands could not be loaded')).toHaveCount(0);
        await expect(list.text(`/${trigger}`)).toHaveCount(0);
        await expect(list.editText).toHaveCount(0);
        await expect(list.deleteText).toHaveCount(0);
    });

    /**
     * @objective Verify a deleted slash command can no longer be run.
     */
    test('MM-T697 Delete slash command', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, integrationsPage, channelsPage} = await setup(pw);
        await createCommand(adminClient, team.id, trigger, 'http://dot.com');

        // # Delete the command
        await deleteCommand(integrationsPage, team.name, trigger);

        // # Run the command
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postMessage(`/${trigger} `);

        // * An error is shown
        await expect(channelsPage.centerView.postCreate.unknownCommandError(trigger)).toBeVisible();
    });

    /**
     * @objective Verify a slash command can override the username of its responses.
     */
    test('MM-T700 Slash command - Override username', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, townSquare, page, integrationsPage, channelsPage} = await setup(pw);
        const original = (await adminClient.getConfig()).ServiceSettings.EnablePostUsernameOverride;

        try {
            // # Allow username overrides and create a command
            await adminClient.patchConfig({ServiceSettings: {EnablePostUsernameOverride: true}});
            await createCommand(adminClient, team.id, trigger, sendMessageToChannelUrl(townSquare.id));

            // # Set a username on the command
            await editFirstCommand(integrationsPage, team.name);
            await integrationsPage.form.username.fill('newname');
            await integrationsPage.form.saveCommand.click();
            await expect(page).toHaveURL(/\/integrations\/commands\/installed$/);

            // # Run the command in town square
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            await channelsPage.centerView.postMessage(`/${trigger} `);

            // * The last post is by the overridden username
            const lastPost = await channelsPage.getLastPost();
            await expect(lastPost.markdown.authorButton('newname')).toBeVisible();
        } finally {
            await adminClient.patchConfig({ServiceSettings: {EnablePostUsernameOverride: original}});
        }
    });

    /**
     * @objective Verify a slash command can override the profile picture of its responses.
     */
    test('MM-T701 Slash command - Override profile picture', {tag: '@integrations'}, async ({pw}) => {
        const {adminClient, team, townSquare, page, integrationsPage, channelsPage} = await setup(pw);

        // # Allow icon overrides and create a command
        const restore = await patchConfigWithRestore(adminClient, {
            ServiceSettings: {EnablePostIconOverride: true, AllowedUntrustedInternalConnections: fileServerHostname},
        });
        try {
            await createCommand(adminClient, team.id, trigger, sendMessageToChannelUrl(townSquare.id));

            // # Set an icon URL on the command
            await editFirstCommand(integrationsPage, team.name);
            await integrationsPage.form.commandIconUrl.fill(iconURL);
            await integrationsPage.form.saveCommand.click();
            await expect(page).toHaveURL(/\/integrations\/commands\/installed$/);

            // # Run the command in town square
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            await channelsPage.centerView.postMessage(`/${trigger} `);

            // * The last post uses the override icon
            const lastPost = await channelsPage.getLastPost();
            await expect(lastPost.markdown.authorProfileImage).toHaveAttribute('src', iconURL);
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify a slash command with autocomplete enabled is suggested with its hint and description, and disappears when disabled.
     */
    test('MM-T703 Show custom slash command in autocomplete', {tag: '@integrations'}, async ({pw}) => {
        const hint = '[test-hint]';
        const desc = 'Auto description';
        const {adminClient, team, townSquare, page, integrationsPage, channelsPage} = await setup(pw);
        await createCommand(adminClient, team.id, trigger, sendMessageToChannelUrl(townSquare.id));

        // # Enable autocomplete with a hint and description on the command
        await editFirstCommand(integrationsPage, team.name);
        await integrationsPage.form.autocomplete.check();
        await integrationsPage.form.autocompleteHint.fill(hint);
        await integrationsPage.form.autocompleteDescription.fill(desc);
        await integrationsPage.form.saveCommand.click();
        await expect(page).toHaveURL(/\/integrations\/commands\/installed$/);

        // # Type a slash in the message box
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const {input, suggestionOptions} = channelsPage.centerView.postCreate;
        await input.fill('/');

        // * The command is in the list
        await expect(suggestionOptions.filter({hasText: trigger}).first()).toBeVisible();

        // # Type the full command
        await input.pressSequentially(trigger);

        // * The autocomplete info is correct
        const {postCreate} = channelsPage.centerView;
        const suggestion = postCreate.suggestionOption(trigger);
        await expect(postCreate.slashCommandTitle(suggestion)).toHaveText(`${trigger} ${hint}`);
        await expect(postCreate.slashCommandDescription(suggestion)).toHaveText(desc);

        // # Remove autocomplete from the command
        await editFirstCommand(integrationsPage, team.name);
        await integrationsPage.form.autocomplete.uncheck();
        await integrationsPage.form.saveCommand.click();
        await expect(page).toHaveURL(/\/integrations\/commands\/installed$/);

        // # Type a slash in the message box again
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        await channelsPage.centerView.postCreate.input.fill('/');

        // * The command is no longer in the list
        await expect(channelsPage.centerView.postCreate.suggestionList).toBeVisible();
        await expect(channelsPage.centerView.postCreate.suggestionOptions.filter({hasText: trigger})).toHaveCount(0);
    });
});
