// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify teammates can be found in @mention autocomplete by a first name with Korean characters.
 */
test('MM-T183 Filtering by first name with Korean characters', {tag: '@account_setting'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherUser = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, otherUser.id);

    const newFirstName = `정트리나${pw.random.id()}/trina.jung/집단사무국(CO)`;

    // # Set the first name through Profile Settings as the test user
    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    const profileModal = await channelsPage.openProfileModal();
    await profileModal.openSection('name');
    await profileModal.firstNameInput.fill(newFirstName);
    await profileModal.saveButton.click();
    await expect(profileModal.sectionDescription('name')).toContainText(newFirstName);

    // # Log in as the other user and type a substring of the first name in the post textbox
    const other = await pw.testBrowser.login(otherUser);
    await other.channelsPage.goto(team.name, 'off-topic');
    await other.channelsPage.toBeVisible();
    const postCreate = other.channelsPage.centerView.postCreate;
    await postCreate.input.fill(`@${newFirstName.substring(0, 11)}`);

    // * The test user is offered in the mention autocomplete
    await expect(postCreate.suggestionList).toContainText(user.username);

    // # Press Tab to complete the mention
    await postCreate.input.press('Tab');

    // * The textbox holds the username mention
    await expect(postCreate.input).toHaveValue(`@${user.username} `);
    await expect(postCreate.suggestionList).not.toBeVisible();

    // # Send the message
    await postCreate.input.press('Enter');

    // * The mention is posted in the channel
    await expect(other.channelsPage.centerView.markdown.mention(user.username).last()).toBeVisible();
});
