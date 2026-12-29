// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {openDisplaySettings} from '../helpers';

/**
 * @objective Verify the Display settings tab shows each section collapsed with its title and an Edit button.
 */
test('MM-T3855 Theme Display should render in min setting view', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Go to Settings > Display
    const {modal, display} = await openDisplaySettings(channelsPage);

    // * Each section is shown in its min view with title and Edit button
    const sections = [
        {title: '#themeTitle', edit: '#themeEdit', text: 'Theme'},
        {title: '#clockTitle', edit: '#clockEdit', text: 'Clock Display'},
        {title: '#name_formatTitle', edit: '#name_formatEdit', text: 'Teammate Name Display'},
        {title: '#collapseTitle', edit: '#collapseEdit', text: /Default appearance of image previews/i},
        {title: '#message_displayTitle', edit: '#message_displayEdit', text: 'Message Display'},
        {title: '#languagesTitle', edit: '#languagesEdit', text: 'Language'},
    ];
    for (const section of sections) {
        const title = display.container.locator(section.title);
        await title.scrollIntoViewIfNeeded();
        await expect(title).toBeVisible();
        await expect(title).toContainText(section.text);
        await expect(display.container.locator(section.edit)).toBeVisible();
        await expect(display.container.locator(section.edit)).toContainText('Edit');
    }

    // # Close the Settings modal
    await modal.close();
});
