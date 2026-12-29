// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {chooseCustomTheme} from '../helpers';

type CodeTheme = {name: string; backgroundColor: string; color: string};

const codeThemes: CodeTheme[] = [
    {name: 'github', backgroundColor: 'rgb(255, 255, 255)', color: 'rgb(36, 41, 46)'},
    {name: 'monokai', backgroundColor: 'rgb(39, 40, 34)', color: 'rgb(221, 221, 221)'},
    {name: 'solarized-light', backgroundColor: 'rgb(253, 246, 227)', color: 'rgb(88, 110, 117)'},
    {name: 'solarized-dark', backgroundColor: 'rgb(0, 43, 54)', color: 'rgb(147, 161, 161)'},
];

async function verifyCodeTheme(pw: PlaywrightExtended, theme: CodeTheme) {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('```\ncode\n```');

    const verifyStyle = async () => {
        const lastPost = await channelsPage.getLastPost();
        const code = lastPost.container.locator('code').first();
        await expect(code).toHaveCSS('background-color', theme.backgroundColor);
        await expect(code).toHaveCSS('color', theme.color);
    };

    // # Open the custom theme chooser
    const {modal, display} = await chooseCustomTheme(channelsPage);
    await expect(display.container.getByRole('radio', {name: /custom theme/i})).toBeChecked();

    // # Open Center Channel Styles and select the code theme
    await display.container.locator('#centerChannelStylesAccordion').click();
    await display.container.locator('#codeThemeSelect').selectOption(theme.name);

    // * The code block changes immediately
    await verifyStyle();

    // # Save and close the Settings modal
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.themeEditButton).toBeVisible();
    await modal.close();

    // * The style remains
    await verifyStyle();

    // # Reload the page
    await page.reload();
    await channelsPage.toBeVisible();

    // * The style is still intact
    await verifyStyle();
}

/**
 * @objective Verify the github code theme restyles code blocks and persists after saving and reloading.
 */
test('MM-T293_1 Theme Colors - Code (github)', {tag: '@account_setting'}, async ({pw}) => {
    // # Select the code theme in the custom theme chooser, save and reload the page
    // * Verify the code block style updates immediately and persists after saving and reloading
    await verifyCodeTheme(pw, codeThemes[0]);
});

/**
 * @objective Verify the monokai code theme restyles code blocks and persists after saving and reloading.
 */
test('MM-T293_2 Theme Colors - Code (monokai)', {tag: '@account_setting'}, async ({pw}) => {
    // # Select the code theme in the custom theme chooser, save and reload the page
    // * Verify the code block style updates immediately and persists after saving and reloading
    await verifyCodeTheme(pw, codeThemes[1]);
});

/**
 * @objective Verify the solarized-light code theme restyles code blocks and persists after saving and reloading.
 */
test('MM-T293_3 Theme Colors - Code (solarized-light)', {tag: '@account_setting'}, async ({pw}) => {
    // # Select the code theme in the custom theme chooser, save and reload the page
    // * Verify the code block style updates immediately and persists after saving and reloading
    await verifyCodeTheme(pw, codeThemes[2]);
});

/**
 * @objective Verify the solarized-dark code theme restyles code blocks and persists after saving and reloading.
 */
test('MM-T293_4 Theme Colors - Code (solarized-dark)', {tag: '@account_setting'}, async ({pw}) => {
    // # Select the code theme in the custom theme chooser, save and reload the page
    // * Verify the code block style updates immediately and persists after saving and reloading
    await verifyCodeTheme(pw, codeThemes[3]);
});
