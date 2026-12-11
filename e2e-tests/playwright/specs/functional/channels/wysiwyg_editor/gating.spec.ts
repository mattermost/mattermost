// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// The E2E server config pins DefaultMessageEditor to markdown, so new users start on the classic textarea.

import {
    expect,
    setWysiwygUserPreference,
    test,
    WysiwygEditor,
    WYSIWYG_EDITOR_TOUR_TIP_CATEGORY,
} from '@mattermost/playwright-lib';

const TAGS = {tag: ['@channels', '@wysiwyg_editor']};

test('MM-69305 WYSIWYG editor is not mounted when user preference is off', TAGS, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    await expect(channelsPage.centerView.postCreate.input).toHaveJSProperty('tagName', 'TEXTAREA');
    await expect(page.locator('.WysiwygEditor')).toHaveCount(0);
});

test('MM-69305 WYSIWYG editor mounts when the user preference is enabled', TAGS, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();
    await setWysiwygUserPreference(userClient, user.id, true);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const editor = new WysiwygEditor(page.getByTestId('post-create'));
    await editor.toBeVisible();
    await expect(page.locator('.WysiwygEditor .ProseMirror')).toHaveCount(1);
});

/**
 * @objective Verify the editor setting lives in Display Settings and switches the composer to rich text
 */
test('preference toggle in Display Settings switches between Markdown and Rich text', TAGS, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    await expect(channelsPage.centerView.postCreate.input).toHaveJSProperty('tagName', 'TEXTAREA');

    // # Open Settings > Display and switch to rich text editing
    const settings = await channelsPage.openSettings();
    const displaySettings = await settings.openDisplayTab();
    await displaySettings.wysiwygEditorEditButton.click();
    await page.locator('#wysiwygEditorRich').check();
    await page.getByRole('button', {name: 'Save', exact: true}).click();
    await settings.closeButton.click();

    // * The composer is now the rich text editor
    await expect(page.locator('.WysiwygEditor .ProseMirror')).toHaveCount(1);
});

/**
 * @objective Verify markdown users get a tour tip that switches them to the rich text editor
 */
test('tour tip invites markdown users to try the rich text editor', TAGS, async ({pw}) => {
    const {user, userClient, team} = await pw.initSetup();

    // # Un-see the tour tip that test users are created with
    await userClient.deletePreferences(user.id, [
        {user_id: user.id, category: WYSIWYG_EDITOR_TOUR_TIP_CATEGORY, name: user.id, value: '1'},
    ]);

    // # The tip waits until the plus button tour has been seen
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'composer_plus_tour_tip', name: user.id, value: '1'},
    ]);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the tip from the pulsating dot on the plus button
    const anchor = page.getByTestId('wysiwyg-editor-tour');
    await anchor.locator('.tour-tip__pulsating-dot-ctr').click();
    await expect(page.getByText('Try the rich text editor')).toBeVisible();

    // # Try it out
    await page.getByRole('button', {name: 'Try it out'}).click();

    // * The composer is now the rich text editor and the tip is gone
    await expect(page.locator('.WysiwygEditor .ProseMirror')).toHaveCount(1);
    await expect(anchor).toHaveCount(0);

    // * The tip is stored as seen, independently of the editor switch hiding it
    await expect
        .poll(async () => {
            const prefs = (await userClient.getMyPreferences()) as unknown as Array<{
                category: string;
                name: string;
                value: string;
            }>;
            return prefs.find((p) => p.category === WYSIWYG_EDITOR_TOUR_TIP_CATEGORY && p.name === user.id)?.value;
        })
        .toBe('1');

    // * The choice and the dismissal persist across reloads
    await page.reload();
    await expect(page.locator('.WysiwygEditor .ProseMirror')).toHaveCount(1);
    await expect(anchor).toHaveCount(0);
});

test('helper: setWysiwygUserPreference is idempotent', TAGS, async ({pw}) => {
    const {user, userClient} = await pw.initSetup();
    await setWysiwygUserPreference(userClient, user.id, true);
    await setWysiwygUserPreference(userClient, user.id, true);
    const prefs = (await userClient.getMyPreferences()) as unknown as Array<{
        category: string;
        name: string;
        value: string;
    }>;
    const match = prefs.find((p) => p.category === 'display_settings' && p.name === 'wysiwyg_editor');
    expect(match?.value).toBe('true');
});
