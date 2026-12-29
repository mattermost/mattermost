// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user can set a position and that it shows in their profile popover.
 */
test('MM-T2063 Position', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello from master hacker');

    const position = 'Master hacker';

    // # Open the Profile modal and edit Position
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Position'}).click();
    const positionInput = profileModal.container.getByRole('textbox', {name: 'Position'});
    await expect(positionInput).toBeFocused();
    await positionInput.fill(position);
    await expect(positionInput).toHaveValue(position);

    // # Save and close the modal
    await profileModal.saveButton.click();
    await profileModal.closeModal();

    // # Open the profile popover from the post avatar
    const lastPost = await channelsPage.getLastPost();
    await channelsPage.openProfilePopover(lastPost);

    // * The popover shows the position
    await expect(channelsPage.userProfilePopover.container).toContainText(position);
});

/**
 * @objective Verify the position field is limited to 128 characters.
 */
test('MM-T2064 Position / 128 characters', {tag: '@account_setting'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    const longPosition = 'Master Hacker II'.repeat(8);

    const profileModal = await channelsPage.openProfileModal();
    const heading = profileModal.profileSettingsTab.container.getByRole('heading', {name: 'Position'});
    const input = profileModal.container.getByRole('textbox', {name: 'Position'});

    // # Fill in the position with 128 characters and save
    await heading.click();
    await input.fill(longPosition);
    await profileModal.saveButton.click();
    await expect(input).toHaveCount(0);

    // * The stored value is 128 characters
    await heading.click();
    await expect(input).toHaveValue(longPosition);
    expect(longPosition).toHaveLength(128);

    // # Try to type more characters
    await input.focus();
    await input.pressSequentially('random');

    // * The value is unchanged
    await expect(input).toHaveValue(longPosition);
});
