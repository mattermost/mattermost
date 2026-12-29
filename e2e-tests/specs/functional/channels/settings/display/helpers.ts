// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelsPage} from '@mattermost/playwright-lib';
import {expect} from '@mattermost/playwright-lib';

/**
 * Opens Settings > Display and returns the modal and its display tab.
 */
export async function openDisplaySettings(channelsPage: ChannelsPage) {
    const modal = await channelsPage.openSettings();
    const display = await modal.openDisplayTab();
    return {modal, display};
}

/**
 * Opens the Theme section, turns OS appearance sync off and returns the theme section.
 */
export async function openThemeSection(channelsPage: ChannelsPage) {
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.themeEditButton.click();
    await display.verifySectionIsExpanded('theme');
    await display.container.getByRole('checkbox', {name: 'Sync with OS appearance'}).uncheck({force: true});
    return {modal, display};
}

/**
 * Selects the "Custom theme" option in the open Theme section.
 */
export async function chooseCustomTheme(channelsPage: ChannelsPage) {
    const {modal, display} = await openThemeSection(channelsPage);
    await display.container.getByRole('radio', {name: /custom theme/i}).check({force: true});
    return {modal, display};
}

/**
 * Sets Settings > Display > Message Display to the given mode and closes the modal.
 */
export async function setMessageDisplay(channelsPage: ChannelsPage, mode: 'Standard' | 'Compact') {
    const {modal, display} = await openDisplaySettings(channelsPage);
    await display.messageDisplayEditButton.scrollIntoViewIfNeeded();
    await display.messageDisplayEditButton.click();
    await display.verifySectionIsExpanded('messageDisplay');
    await display.container.getByRole('radio', {name: new RegExp(`^${mode}`)}).check({force: true});
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.messageDisplayEditButton).toBeVisible();
    await modal.close();
}
