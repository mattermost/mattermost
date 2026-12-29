// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openThemeSection} from '../helpers';

/**
 * @objective Verify a newly selected premade theme is saved and still selected when Settings is reopened.
 */
test('MM-T2090 Theme Colors: New theme color is saved', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user, userClient} = await pw.initSetup();

    // # Turn off OS appearance sync, which new users get, so the saved theme is shown
    await userClient.savePreferences(user.id, [
        {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
    ]);
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Open the Theme section and choose the Indigo theme
    let {modal, display} = await openThemeSection(channelsPage);
    const indigo = display.container.getByRole('radio', {name: 'Indigo'});
    await expect(indigo).not.toBeChecked();
    await indigo.click();
    await expect(indigo).toBeChecked();

    // # Save and close the Settings modal
    await display.container.getByRole('button', {name: 'Save', exact: true}).click();
    await expect(display.themeEditButton).toBeVisible();
    await modal.close();

    // # Reopen the Theme section
    ({modal, display} = await openThemeSection(channelsPage));

    // * Indigo is still selected
    await expect(display.container.getByRole('radio', {name: 'Indigo'})).toBeChecked();
});
