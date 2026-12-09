// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const maxPosition = 'Master Hacker II'.repeat(8);

/**
 * @objective Verify a saved position is shown on the user's profile popover.
 */
test('MM-T2063 Position', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();
    const position = 'Master hacker';
    const message = 'hello from master hacker';

    // # Save a position, then open the profile popover from a post
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage(message);
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Position');
    const input = profile.getAttributeInput('Position');
    await expect(input).toBeFocused();
    await input.fill(position);
    await expect(input).toHaveValue(position);
    await profile.saveButton.click();
    await profile.closeModal();
    const popover = await channelsPage.openProfilePopover(await channelsPage.centerView.getPostByText(message));

    // * The popover shows the position
    await expect(popover.container).toContainText(position);
});

/**
 * @objective Verify the position field stops at 128 characters.
 */
test('MM-T2064 Position is limited to 128 characters', {tag: '@account_settings'}, async ({pw}) => {
    const {user, team} = await pw.initSetup();

    // # Save a 128-character position
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profile = await channelsPage.openProfileModal();
    await profile.editAttribute('Position');
    const input = profile.getAttributeInput('Position');
    await input.fill(maxPosition);
    await profile.saveButton.click();
    await expect(input).toHaveCount(0);

    // * Reopening the field shows 128 characters, and more typing does not extend it
    await profile.editAttribute('Position');
    await expect(input).toHaveValue(maxPosition);
    await input.pressSequentially('random');
    await expect(input).toHaveValue(maxPosition);
    await profile.saveButton.click();
    await profile.closeModal();
});
