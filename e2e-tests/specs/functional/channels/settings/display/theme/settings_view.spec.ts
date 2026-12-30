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
        {id: 'theme', text: 'Theme'},
        {id: 'clock', text: 'Clock Display'},
        {id: 'name_format', text: 'Teammate Name Display'},
        {id: 'collapse', text: /Default appearance of image previews/i},
        {id: 'message_display', text: 'Message Display'},
        {id: 'languages', text: 'Language'},
    ];
    for (const section of sections) {
        const title = display.sectionTitle(section.id);
        await title.scrollIntoViewIfNeeded();
        await expect(title).toBeVisible();
        await expect(title).toContainText(section.text);
        await expect(display.sectionEditButton(section.id)).toBeVisible();
        await expect(display.sectionEditButton(section.id)).toContainText('Edit');
    }

    // # Close the Settings modal
    await modal.close();
});
