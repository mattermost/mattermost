// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify clicking the backdrop closes the Invite people modal when nothing has been entered.
 */
test(
    'Invite members - backdrop click allows user to exit when there are no inputs',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Invite people
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickInvitePeople();
        const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
        await inviteModal.toBeVisible();

        // # Click the backdrop
        await page.locator('.modal-backdrop').click({force: true, position: {x: 2, y: 2}});

        // * The modal closes
        await expect(inviteModal.container).not.toBeVisible();
    },
);

/**
 * @objective Verify clicking the backdrop does not close the Invite people modal when the user has entered input.
 */
test(
    'Invite members - backdrop click does not close modal if user has inputs',
    {tag: '@team_settings'},
    async ({pw}) => {
        const {adminUser, team} = await pw.initSetup();
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open Invite people and type an email
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await channelsPage.teamMenu.clickInvitePeople();
        const inviteModal = await channelsPage.getInvitePeopleModal(team.display_name);
        await inviteModal.toBeVisible();
        await inviteModal.inviteInput.click();
        await inviteModal.inviteInput.pressSequentially('some.user@mattermost.com');

        // # Click the backdrop
        await page.locator('.modal-backdrop').click({force: true, position: {x: 2, y: 2}});

        // * The modal stays open and the input is preserved
        await expect(inviteModal.container).toBeVisible();
        await expect(inviteModal.inviteInput).toHaveValue('some.user@mattermost.com');
    },
);
