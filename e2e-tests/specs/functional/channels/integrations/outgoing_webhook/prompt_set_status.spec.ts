// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a user who set their status to offline is prompted on next login, and staying offline keeps the status offline for everyone.
 */
test('MM-T673 Prompting to set status to online', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user: user1} = await pw.initSetup();
    const user2 = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, user2.id);

    // # Log in as user1 and set the status to offline
    const first = await pw.testBrowser.login(user1);
    await first.channelsPage.goto(team.name, 'town-square');
    await first.channelsPage.toBeVisible();
    const menu = await first.channelsPage.openUserAccountMenu();
    await menu.offline.click();

    // * The status stays offline in the user's own view
    await first.channelsPage.openUserAccountMenu();
    await expect(menu.offline).toBeChecked();
    await first.page.keyboard.press('Escape');
    await first.page.close();

    // # Log in as user2 and open a DM with user1
    const checkOfflineInDM = async (other: Awaited<ReturnType<typeof pw.testBrowser.login>>) => {
        await other.page.goto(`/${team.name}/messages/@${user1.username}`);
        await other.channelsPage.toBeVisible();

        // * The status stays offline in the other user's view
        await expect(
            other.page.locator('#channelHeaderInfo').getByRole('img', {name: 'Offline'}).first(),
        ).toBeVisible();
        expect((await adminClient.getStatus(user1.id)).status).toBe('offline');
    };
    const second = await pw.testBrowser.login(user2);
    await checkOfflineInDM(second);
    await second.page.close();

    // # Log back in as user1
    const third = await pw.testBrowser.login(user1);
    await third.channelsPage.goto(team.name, 'town-square');

    // * The modal asks whether to switch to online; stay offline
    const dialog = third.page.getByRole('dialog');
    await expect(dialog.getByText('Your status is set to "Offline"')).toBeVisible();
    await dialog.getByRole('button', {name: 'Stay "Offline"'}).click();

    // * The status stays offline in the user's own view
    await third.channelsPage.openUserAccountMenu();
    await expect(third.channelsPage.userAccountMenu.offline).toBeChecked();
    await third.page.keyboard.press('Escape');
    await third.page.close();

    // * The status stays offline in the other user's view
    const fourth = await pw.testBrowser.login(user2);
    await checkOfflineInDM(fourth);
});
