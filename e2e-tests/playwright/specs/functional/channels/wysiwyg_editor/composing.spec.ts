// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setWysiwygUserPreference, test, WysiwygEditor} from '@mattermost/playwright-lib';

const TAGS = {tag: ['@channels', '@wysiwyg_editor']};

test.describe('WYSIWYG editor - composing and posting', TAGS, () => {
    test('posts a plain-text message with button', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.toBeVisible();

        const msg = `wysiwyg plain ${pw.random.id()}`;
        await editor.postMessage(msg);

        const last = await channelsPage.getLastPost();
        await last.toContainText(msg);
        await expect(editor.input).toHaveText('');
    });

    test('posts a plain-text message with enter key', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.toBeVisible();

        const msg = `wysiwyg plain ${pw.random.id()}`;
        await editor.type(msg);
        await editor.sendByEnter();

        const last = await channelsPage.getLastPost();
        await last.toContainText(msg);
        await expect(editor.input).toHaveText('');
    });

    test('placeholder shows when empty and hides after typing', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.toBeVisible();

        await expect(editor.placeholder().first()).toBeVisible();
        await editor.type('x');
        await expect(editor.placeholder()).toHaveCount(0);
    });

    test('ArrowUp on empty composer opens the inline edit for the last post', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.postMessage(`edit-me ${pw.random.id()}`);
        await editor.press('ArrowUp');

        await expect(page.getByTestId('post-edit-container')).toBeVisible();
    });

    /**
     * @objective Verify that pressing Enter mid-message keeps the text after the caret visible.
     */
    test('Enter before a word on an earlier line keeps the text after the caret', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);
        await userClient.savePreferences(user.id, [
            {user_id: user.id, category: 'advanced_settings', name: 'send_on_ctrl_enter', value: 'true'},
        ]);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.toBeVisible();

        // # Type two lines, add a word to the end of the first, then press Enter in front of that word
        await editor.type('first line');
        await editor.press('Shift+Enter');
        await editor.input.pressSequentially('second line');

        // ArrowUp in an empty draft edits the last post, so wait until the draft holds the typed text
        await expect(editor.container.getByTestId('SendMessageButton')).toBeEnabled();
        await editor.press('ArrowUp');
        await editor.input.pressSequentially('new');
        await expect(editor.input).toHaveJSProperty('innerText', 'first linenew\nsecond line');
        for (let i = 0; i < 'new'.length; i++) {
            await editor.press('ArrowLeft');
        }

        // ProseMirror picks up caret moves from the async selectionchange event, so let it land before Enter
        await page.evaluate(
            () => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))),
        );
        await editor.press('Enter');

        // * Verify every line is still shown in the composer, with the new line break before the word
        const paragraphs = editor.input.locator('p');
        await expect(paragraphs).toHaveCount(2);
        await expect(paragraphs.nth(0)).toHaveText('first line');
        await expect(paragraphs.nth(1)).toBeVisible();
        await expect(paragraphs.nth(1)).toHaveJSProperty('innerText', 'new\nsecond line');
    });

    /**
     * @objective Verify that a multi-line paragraph typed after a heading stays visible.
     */
    test('multi-line paragraph after a heading stays visible', async ({pw}) => {
        const {user, userClient, team} = await pw.initSetup();
        await setWysiwygUserPreference(userClient, user.id, true);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        const editor = new WysiwygEditor(page.getByTestId('post-create'));
        await editor.toBeVisible();

        // # Type a heading, leave it with Shift+Enter, type two lines below it, then delete the empty paragraph after them
        await editor.type('## heading');
        await expect(editor.input.locator('h2')).toHaveText('heading');
        await editor.press('Shift+Enter');
        await editor.input.pressSequentially('a');
        await editor.press('Shift+Enter');
        await editor.input.pressSequentially('b');

        // * Verify the empty paragraph after the text is hidden
        await expect(editor.input.locator('p')).toHaveCount(2);
        await expect(editor.input.locator('p').last()).toBeHidden();

        await editor.press('Delete');

        // * Verify the paragraph below the heading is the last one and is shown with both lines
        const paragraph = editor.input.locator('h2 + p');
        await expect(editor.input.locator('p')).toHaveCount(1);
        await expect(paragraph).toBeVisible();
        await expect(paragraph).toHaveJSProperty('innerText', 'a\nb');
    });
});
