// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify logging out clears the logged-in user from the store, so each user returns to their own last team and channel.
 */
test('MM-T409 Logging out clears currently logged in user from the store', {tag: '@authentication'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const user2 = await pw.createNewUserProfile(adminClient);
    await adminClient.addToTeam(team.id, user2.id);
    const team2 = await adminClient.createTeam(await pw.random.team('team', 'Team'));
    await adminClient.addToTeam(team2.id, user.id);
    await adminClient.addToTeam(team2.id, user2.id);
    const page = pw.loginPage.page;

    await pw.hasSeenLandingPage();

    // # Log in as user A and switch to a different channel
    await pw.loginPage.goto();
    await pw.loginPage.toBeVisible();
    await pw.loginPage.login(user);
    await pw.channelsPage.goto(team.name, 'off-topic');
    await pw.channelsPage.toBeVisible();

    // # Log out
    await pw.channelsPage.logout();
    await expect(page).toHaveURL(/\/login/);

    // # Log in as user B and switch to a different team and channel
    await pw.loginPage.toBeVisible();
    await pw.loginPage.login(user2);
    await pw.channelsPage.goto(team2.name, 'town-square');
    await pw.channelsPage.toBeVisible();

    // # Log out
    await pw.channelsPage.logout();
    await expect(page).toHaveURL(/\/login/);

    // # Log in as user A again
    await pw.loginPage.toBeVisible();
    await pw.loginPage.login(user);

    // * User A is viewing the team and channel they switched to earlier
    await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/off-topic`));

    // # Log out
    await pw.channelsPage.logout();
    await expect(page).toHaveURL(/\/login/);

    // # Log in as user B again
    await pw.loginPage.toBeVisible();
    await pw.loginPage.login(user2);

    // * User B is viewing the team and channel they switched to earlier
    await expect(page).toHaveURL(new RegExp(`/${team2.name}/channels/town-square`));
});
