// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, hexToRgb, test} from '@mattermost/playwright-lib';

import {chooseCustomTheme} from '../helpers';

async function verifyColorPicker(pw: PlaywrightExtended, section: string, key: string) {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # Open the custom theme chooser
    const {display} = await chooseCustomTheme(channelsPage);

    // # Open the styles section and the color picker
    await display.styleGroup(section).click();
    await display.colorSwatchToggle(key).click();

    // # Click a point in the color popover and close it
    await display.pickColorAt({x: 15, y: 40});
    await display.colorSwatchToggle(key).click();

    // # Toggle between the premade and custom themes
    await display.premadeThemesRadio.check({force: true});
    await display.customThemeRadio.check({force: true});

    // # Re-open the styles section
    const input = display.colorInput(key);
    if (!(await input.isVisible())) {
        await display.styleGroup(section).click();
    }

    // * The swatch matches the color in the input
    await expect(input).toBeVisible();
    const hexColor = await input.inputValue();
    await expect(display.colorSwatchValue(key)).toHaveCSS('background-color', hexToRgb(hexColor));
}

/**
 * @objective Verify picking a color in the custom theme color picker (Sidebar styles) updates the color input and swatch.
 */
test('MM-T280_1 Theme Colors - Color Picker (Sidebar styles)', {tag: '@account_setting'}, async ({pw}) => {
    // # Open the custom theme color picker, pick a color and toggle between premade and custom themes
    // * Verify the color swatch matches the color input value
    await verifyColorPicker(pw, 'Sidebar Styles', 'sidebarBg');
});

/**
 * @objective Verify picking a color in the custom theme color picker (Center Channel styles) updates the color input and swatch.
 */
test('MM-T280_2 Theme Colors - Color Picker (Center Channel styles)', {tag: '@account_setting'}, async ({pw}) => {
    // # Open the custom theme color picker, pick a color and toggle between premade and custom themes
    // * Verify the color swatch matches the color input value
    await verifyColorPicker(pw, 'Center Channel Styles', 'centerChannelBg');
});

/**
 * @objective Verify picking a color in the custom theme color picker (Link and Button styles) updates the color input and swatch.
 */
test('MM-T280_3 Theme Colors - Color Picker (Link and Button styles)', {tag: '@account_setting'}, async ({pw}) => {
    // # Open the custom theme color picker, pick a color and toggle between premade and custom themes
    // * Verify the color swatch matches the color input value
    await verifyColorPicker(pw, 'Link and Button Styles', 'linkColor');
});
