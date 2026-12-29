// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';

import {gotoChannelAs} from './helpers';

const incorrectCommand1 = 'notacommand-1';
const incorrectCommand2 = 'notacommand-2';
const incorrectCommand3 = 'notacommand-3';

async function expectNonCommandError(scope: Locator, command: string) {
    await expect(scope.getByText(`Command with a trigger of '/${command}' not found.`)).toBeVisible();
    await expect(scope.getByText('Click here to send as a message.')).toBeVisible();
}

/**
 * Types an unknown slash command and presses Enter until the error is shown: the first Enter can be swallowed while
 * the slash command autocomplete is still loading.
 */
async function submitUnknownCommand(input: Locator, scope: Locator, command: string) {
    await input.fill(`/${command} `);
    await expect(async () => {
        await input.press('Enter');
        await expect(scope.getByText(`Command with a trigger of '/${command}' not found.`)).toBeVisible({
            timeout: 2000,
        });
    }).toPass({timeout: 20000});
}

async function expectNoNonCommandError(scope: Locator, command: string) {
    await expect(scope.getByText(`Command with a trigger of '/${command}' not found.`)).toHaveCount(0);
    await expect(scope.getByText('Click here to send as a message.')).toHaveCount(0);
}

/**
 * @objective Verify a message starting with a slash that is not a command shows an error and can be sent as plain
 * text.
 */
test('MM-T667 - Start message with slash and non-command', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const center = channelsPage.centerView.postCreate.container;
    const input = channelsPage.centerView.postCreate.input;

    // # Type an incorrect slash command and press enter
    await submitUnknownCommand(input, center, incorrectCommand1);

    // * The error is displayed and the center textbox keeps focus
    await expectNonCommandError(center, incorrectCommand1);
    await expect(input).toBeFocused();

    // # Backspace in the center textbox
    await input.press('Backspace');

    // * The error stays while editing, so the text can still be sent as a message
    await expectNonCommandError(center, incorrectCommand1);

    // # Type another incorrect slash command
    await submitUnknownCommand(input, center, incorrectCommand2);

    // * The error is displayed again
    await expectNonCommandError(center, incorrectCommand2);

    // # Click the link to post the command as plain text
    await center.getByText('Click here to send as a message.').click();

    // * The command is posted as plain text and the error is gone
    let lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText(`/${incorrectCommand2}`)).toBeVisible();
    await expectNoNonCommandError(center, incorrectCommand2);

    // # Post another incorrect command with a second enter press
    await submitUnknownCommand(input, center, incorrectCommand3);
    await expectNonCommandError(center, incorrectCommand3);
    await input.press('Enter');

    // * The command is posted as plain text
    lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText(`/${incorrectCommand3}`)).toBeVisible();
});

/**
 * @objective Verify a reply starting with a slash that is not a command shows an error in the RHS and can be sent
 * as plain text.
 */
test('MM-T668 Start reply with slash and non-command', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');
    const rhs = channelsPage.sidebarRight;
    const replyInput = rhs.postCreate.input;

    // # Post a message and reply to it in the RHS
    await channelsPage.centerView.postMessage(`root ${pw.random.id()}`);
    const rootPost = await channelsPage.getLastPost();
    await rootPost.reply();
    await rhs.toBeVisible();
    await rhs.postMessage(`reply ${pw.random.id()}`);

    // # Type an incorrect slash command in the RHS and press enter
    await submitUnknownCommand(replyInput, rhs.container, incorrectCommand1);

    // * The error is displayed in the RHS and the RHS textbox keeps focus
    await expectNonCommandError(rhs.container, incorrectCommand1);
    await expect(replyInput).toBeFocused();
    await expect(channelsPage.centerView.postCreate.input).not.toBeFocused();

    // # Backspace in the RHS textbox
    await replyInput.press('Backspace');

    // * The error stays while editing, so the text can still be sent as a message
    await expectNonCommandError(rhs.container, incorrectCommand1);

    // # Type another incorrect command, press enter, then press enter again
    await submitUnknownCommand(replyInput, rhs.container, incorrectCommand2);
    await expectNonCommandError(rhs.container, incorrectCommand2);
    await replyInput.press('Enter');

    // * The command is posted as plain text
    let lastReply = await rhs.getLastPost();
    await expect(lastReply.container.getByText(`/${incorrectCommand2}`)).toBeVisible();

    // # Type a third incorrect command and click the link to send it as a message
    await submitUnknownCommand(replyInput, rhs.container, incorrectCommand3);
    await expectNonCommandError(rhs.container, incorrectCommand3);
    await rhs.container.getByText('Click here to send as a message.').click();

    // * The command is posted as plain text
    lastReply = await rhs.getLastPost();
    await expect(lastReply.container.getByText(`/${incorrectCommand3}`)).toBeVisible();

    // # Close the RHS
    await rhs.close();
});
