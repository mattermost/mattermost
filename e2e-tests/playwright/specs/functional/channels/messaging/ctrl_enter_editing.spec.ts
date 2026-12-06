// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test, type ChannelsPage, type PlaywrightExtended} from '@mattermost/playwright-lib';

type SendMode = 'all' | 'code' | 'off';

/**
 * @objective Verify that with Ctrl+Enter required for every message, Enter does not send or save and Ctrl+Enter does.
 */
test(
    'MM-T712 Ctrl+Enter sends and saves every message when it is required for all messages',
    {tag: '@messaging'},
    async ({pw}) => {
        const {channelsPage} = await openWithSendMode(pw, 'all');
        const input = channelsPage.centerView.postCreate.input;

        // # Press Enter on a normal message
        await typeAndPress(input, ['plain-all'], 'Enter');

        // * Verify it was not posted
        await expectLastOmits(channelsPage, 'plain-all');

        // # Press Ctrl+Enter
        await input.press('Control+Enter');

        // * Verify it was posted
        await expectLastContains(channelsPage, 'plain-all');

        // # Edit it and press Enter
        await openEdit(channelsPage);
        await channelsPage.centerView.postEdit.writeMessage('plain-all-edited');
        await channelsPage.centerView.postEdit.input.press('Enter');

        // * Verify the edit box stays open
        await channelsPage.centerView.postEdit.toBeVisible();

        // # Press Ctrl+Enter
        await channelsPage.centerView.postEdit.input.press('Control+Enter');

        // * Verify the edit was saved
        await channelsPage.centerView.postEdit.toNotBeVisible();
        await expectLastContains(channelsPage, 'plain-all-edited');

        // # Repeat for a closed code block, an open code block, and a caret left inside an open code block
        await expectCodeBlockRequiresCtrlEnter(channelsPage, 'code-all-closed', true);
        await expectCodeBlockRequiresCtrlEnter(channelsPage, 'code-all-open', false);
        await expectCaretInCodeBlockRequiresCtrlEnter(channelsPage, 'code-all-caret');
    },
);

/**
 * @objective Verify that with Ctrl+Enter required only inside an open code block, Enter sends everything else.
 */
test('MM-T3448 Ctrl+Enter is required only inside an open code block', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage} = await openWithSendMode(pw, 'code');
    const input = channelsPage.centerView.postCreate.input;

    // # Press Enter on a normal message
    await typeAndPress(input, ['plain-code'], 'Enter');

    // * Verify it was posted
    await expectLastContains(channelsPage, 'plain-code');

    // # Edit it with Enter
    await openEdit(channelsPage);
    await channelsPage.centerView.postEdit.writeMessage('plain-code-edited');
    await channelsPage.centerView.postEdit.input.press('Enter');

    // * Verify the edit was saved
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, 'plain-code-edited');

    // # Post and edit a closed code block with Enter
    await typeAndPress(input, ['```', 'code-closed', '```'], 'Enter');
    await expectLastContains(channelsPage, 'code-closed');
    await openEdit(channelsPage);
    await replaceWithLines(channelsPage.centerView.postEdit.input, ['```', 'code-closed', '```']);
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, 'code-closed');

    // # An open code block still needs Ctrl+Enter to send and to save
    await expectCodeBlockRequiresCtrlEnter(channelsPage, 'code-open', false);
    await expectCaretInCodeBlockRequiresCtrlEnter(channelsPage, 'code-caret');
});

/**
 * @objective Verify that with Ctrl+Enter off, Enter sends and saves normal messages and code blocks.
 */
test('MM-T3449 Enter sends and saves when Ctrl+Enter is off', {tag: '@messaging'}, async ({pw}) => {
    const {channelsPage} = await openWithSendMode(pw, 'off');
    const input = channelsPage.centerView.postCreate.input;

    // # Post and edit a normal message with Enter
    await typeAndPress(input, ['plain-off'], 'Enter');
    await expectLastContains(channelsPage, 'plain-off');
    await openEdit(channelsPage);
    await channelsPage.centerView.postEdit.writeMessage('plain-off-edited');
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();

    // * Verify the edit was saved
    await expectLastContains(channelsPage, 'plain-off-edited');

    // # Post and edit a closed code block with Enter
    await typeAndPress(input, ['```', 'closed-off', '```'], 'Enter');
    await expectLastContains(channelsPage, 'closed-off');
    await openEdit(channelsPage);
    await replaceWithLines(channelsPage.centerView.postEdit.input, ['```', 'closed-off', '```']);
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, 'closed-off');

    // # Post and edit an open code block with Enter
    await typeAndPress(input, ['```', 'open-off'], 'Enter');
    await expectLastContains(channelsPage, 'open-off');
    await openEdit(channelsPage);
    await replaceWithLines(channelsPage.centerView.postEdit.input, ['```', 'open-off']);
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();

    // * Verify Enter posted it
    await expectLastContains(channelsPage, 'open-off');

    // # Put the caret inside an open code block and press Enter
    await typeLines(input, ['```', 'caret-off']);
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('Enter');

    // * Verify Enter posted it
    await expectLastContains(channelsPage, 'caret-off');
    await openEdit(channelsPage);
    await replaceWithLines(channelsPage.centerView.postEdit.input, ['```', 'caret-off']);
    for (let i = 0; i < 3; i++) {
        await channelsPage.centerView.postEdit.input.press('ArrowLeft');
    }
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, 'caret-off');
});

async function openWithSendMode(pw: PlaywrightExtended, mode: SendMode) {
    const {userClient, user, team} = await pw.initSetup();
    const sendOnCtrlEnter = mode === 'all' ? 'true' : 'false';
    const codeBlockCtrlEnter = mode === 'code' ? 'true' : 'false';
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'advanced_settings', name: 'send_on_ctrl_enter', value: sendOnCtrlEnter},
        {user_id: user.id, category: 'advanced_settings', name: 'code_block_ctrl_enter', value: codeBlockCtrlEnter},
    ]);

    // # Log in with that send preference and leave a seed post to compare against
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('seed-ctrl-enter');
    return {channelsPage};
}

async function typeLines(input: ChannelsPage['centerView']['postCreate']['input'], lines: string[]) {
    await input.fill('');
    for (let i = 0; i < lines.length; i++) {
        if (i > 0) {
            await input.press('Shift+Enter');
        }
        await input.pressSequentially(lines[i]);
    }
}

async function typeAndPress(input: ChannelsPage['centerView']['postCreate']['input'], lines: string[], key: string) {
    await typeLines(input, lines);
    await input.press(key);
}

async function replaceWithLines(input: ChannelsPage['centerView']['postCreate']['input'], lines: string[]) {
    await typeLines(input, lines);
}

async function openEdit(channelsPage: ChannelsPage) {
    await channelsPage.centerView.postCreate.input.fill('');
    await channelsPage.centerView.postCreate.input.press('ArrowUp');
    await channelsPage.centerView.postEdit.toBeVisible();
}

async function expectLastContains(channelsPage: ChannelsPage, text: string) {
    await (await channelsPage.getLastPost()).toContainText(text);
}

async function expectLastOmits(channelsPage: ChannelsPage, text: string) {
    await (await channelsPage.getLastPost()).toNotContainText(text);
}

async function expectCodeBlockRequiresCtrlEnter(channelsPage: ChannelsPage, label: string, closed: boolean) {
    const lines = closed ? ['```', label, '```'] : ['```', label];

    // # Press Enter inside the code block
    await typeAndPress(channelsPage.centerView.postCreate.input, lines, 'Enter');

    // * Verify it was not posted
    await expectLastOmits(channelsPage, label);

    // # Press Ctrl+Enter
    await channelsPage.centerView.postCreate.input.press('Control+Enter');

    // * Verify it was posted
    await expectLastContains(channelsPage, label);

    // # Edit it, press Enter, then Ctrl+Enter
    await openEdit(channelsPage);
    await replaceWithLines(channelsPage.centerView.postEdit.input, lines);
    await channelsPage.centerView.postEdit.input.press('Enter');
    await channelsPage.centerView.postEdit.toBeVisible();
    await channelsPage.centerView.postEdit.input.press('Control+Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, label);
}

async function expectCaretInCodeBlockRequiresCtrlEnter(channelsPage: ChannelsPage, label: string) {
    const input = channelsPage.centerView.postCreate.input;

    // # Move the caret into the open code block and press Enter
    await typeLines(input, ['```', label]);
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('Enter');

    // * Verify it was not posted
    await expectLastOmits(channelsPage, label);

    // # Retype it with the caret inside the block and press Ctrl+Enter
    await typeLines(input, ['```', label]);
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('ArrowLeft');
    await input.press('Control+Enter');

    // * Verify it was posted, then that editing behaves the same way
    await expectLastContains(channelsPage, label);
    await openEdit(channelsPage);
    const edit = channelsPage.centerView.postEdit.input;
    await replaceWithLines(edit, ['```', label]);
    await edit.press('ArrowLeft');
    await edit.press('ArrowLeft');
    await edit.press('ArrowLeft');
    await edit.press('Enter');
    await channelsPage.centerView.postEdit.toBeVisible();
    await replaceWithLines(edit, ['```', label]);
    await edit.press('ArrowLeft');
    await edit.press('ArrowLeft');
    await edit.press('ArrowLeft');
    await edit.press('Control+Enter');
    await channelsPage.centerView.postEdit.toNotBeVisible();
    await expectLastContains(channelsPage, label);
}
