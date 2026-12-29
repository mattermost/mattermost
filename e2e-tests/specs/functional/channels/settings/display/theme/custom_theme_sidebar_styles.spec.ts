// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect, hexToRgb, test} from '@mattermost/playwright-lib';

import {chooseCustomTheme} from '../helpers';

const sidebarColors = [
    {key: 0, name: 'Sidebar BG', themeId: 'sidebarBg'},
    {key: 1, name: 'Sidebar Text', themeId: 'sidebarText'},
    {key: 2, name: 'Sidebar Header BG', themeId: 'sidebarHeaderBg'},
    {key: 3, name: 'Team Sidebar BG', themeId: 'sidebarTeamBarBg'},
    {key: 4, name: 'Sidebar Header Text', themeId: 'sidebarHeaderTextColor'},
    {key: 5, name: 'Sidebar Unread Text', themeId: 'sidebarUnreadText'},
    {key: 6, name: 'Sidebar Text Hover BG', themeId: 'sidebarTextHoverBg'},
    {key: 7, name: 'Sidebar Text Active Border', themeId: 'sidebarTextActiveBorder'},
    {key: 8, name: 'Sidebar Text Active Color', themeId: 'sidebarTextActiveColor'},
    {key: 9, name: 'Online Indicator', themeId: 'onlineIndicator'},
    {key: 10, name: 'Away Indicator', themeId: 'awayIndicator'},
    {key: 11, name: 'Do Not Disturb Indicator', themeId: 'dndIndicator'},
    {key: 12, name: 'Mention Jewel BG', themeId: 'mentionBg'},
    {key: 13, name: 'Mention Jewel Text', themeId: 'mentionColor'},
];

/**
 * Opens Theme > Custom > Sidebar Styles and picks a color for every sidebar element.
 * Returns the picked hex color per theme key.
 */
async function pickSidebarColors(channelsPage: ChannelsPage, verify: boolean) {
    const {modal, display} = await chooseCustomTheme(channelsPage);
    const container = display.container;
    await container.getByText('Sidebar Styles', {exact: true}).click();

    const picked: Record<string, string> = {};
    for (const color of sidebarColors) {
        // # Open the color picker and click a point in its popover
        const toggle = container.locator(`#${color.themeId}-squareColorIcon`);
        await toggle.scrollIntoViewIfNeeded();
        await toggle.click();
        await container.getByTestId('color-popover').click({position: {x: 15, y: 40 + color.key}});

        const input = container.locator(`#${color.themeId}-inputColorValue`);
        await expect(input).toBeVisible();
        picked[color.themeId] = await input.inputValue();

        if (verify) {
            // * The swatch shows the picked color
            await expect(container.locator(`#${color.themeId}-squareColorIconValue`)).toHaveCSS(
                'background-color',
                hexToRgb(picked[color.themeId]),
            );

            // * The text-sharing box holds the updated theme color
            const pasteBox = container.locator('#pasteBox');
            await expect
                .poll(() => pasteBox.inputValue())
                .toContain(`"${color.themeId}":"${picked[color.themeId].toLowerCase()}"`);
        }
    }

    return {modal, display, picked};
}

/**
 * @objective Verify clicking the color picker for each custom sidebar style updates the swatch and theme text.
 */
test(
    'MM-T3853_1 Should change custom sidebar styles on click to color picker',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Pick a color for every sidebar element
        // * Each swatch and the theme text box reflect the pick
        await pickSidebarColors(channelsPage, true);
    },
);

/**
 * @objective Verify custom sidebar colors are previewed in the Settings modal before saving.
 */
test(
    'MM-T3853_2 Should observe color change in Settings modal before saving',
    {tag: '@account_setting'},
    async ({pw}) => {
        const {team, user} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Pick a color for every sidebar element
        const {modal, display} = await pickSidebarColors(channelsPage, false);

        // * The Settings modal sidebar background changed
        await expect(modal.container.locator('.settings-links')).toHaveCSS(
            'background-color',
            'rgba(63, 67, 80, 0.04)',
        );

        // * The sidebar text color changed
        await expect(modal.displayTab).toHaveCSS('color', 'rgb(28, 88, 217)');

        // * The sidebar header background changed
        await expect(modal.container.locator('#accountSettingsHeader')).toHaveCSS(
            'background-color',
            'rgba(0, 0, 0, 0)',
        );

        // * The sidebar header text color changed
        await expect(modal.container.locator('#accountSettingsModalLabel')).toHaveCSS('color', 'rgb(63, 67, 80)');

        // # Save and close
        await display.container.getByRole('button', {name: 'Save', exact: true}).click();
        await expect(display.themeEditButton).toBeVisible();
        await modal.close();
    },
);

/**
 * @objective Verify each saved custom sidebar color takes effect in the channel view.
 */
test('MM-T3853_3 Should take effect each custom color in Channel View', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Pick a color for every sidebar element, then save and close
    const {modal, display, picked} = await pickSidebarColors(channelsPage, false);
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.themeEditButton).toBeVisible();
    await modal.close();

    // * The mention jewel colors are applied
    const jewel = page.locator('#unreadIndicatorBottom');
    await expect(jewel).toHaveCSS('background-color', hexToRgb(picked.mentionBg));
    await expect(jewel).toHaveCSS('color', hexToRgb(picked.mentionColor));

    const setStatus = async (name: string) => {
        const menu = await channelsPage.openUserAccountMenu();
        await menu.container.getByRole('menuitemradio', {name}).click();
    };

    // # Set the status to Online
    await setStatus('Online');

    // * The online indicator color is applied
    await expect(channelsPage.userAccountMenuButton.locator('svg').first()).toHaveCSS(
        'color',
        hexToRgb(picked.onlineIndicator),
    );

    // # Set the status to Away
    await setStatus('Away');

    // * The away indicator color is applied
    await expect(channelsPage.userAccountMenuButton.locator('svg').first()).toHaveCSS(
        'color',
        hexToRgb(picked.awayIndicator),
    );

    // # Set the status to Do not disturb for 30 minutes
    const menu = await channelsPage.openUserAccountMenu();
    await menu.dnd.hover();
    await page.getByRole('menuitem', {name: '30 mins'}).click();

    // * The do not disturb indicator color is applied
    await expect(channelsPage.userAccountMenuButton.locator('svg').first()).toHaveCSS(
        'color',
        hexToRgb(picked.dndIndicator),
    );
});
