// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, makeTokenClient, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a personal access token can no longer be used after its owner is deactivated, and the owner's session redirects to the login page.
 */
test('should not allow API access with PAT after user deactivation', {tag: '@user_management'}, async ({pw}) => {
    const {adminClient, team} = await pw.initSetup();

    // # Enable personal access tokens and user deactivation
    const {restore} = await adminClient.patchConfig({
        ServiceSettings: {EnableUserAccessTokens: true},
        TeamSettings: {EnableUserDeactivation: true},
    });

    try {
        // # Create a user on the team who may create personal access tokens
        const testUser = await pw.createNewUserProfile(adminClient);
        await adminClient.addToTeam(team.id, testUser.id);
        await adminClient.updateUserRoles(testUser.id, 'system_user system_user_access_token');

        // # Log in as the test user and create a personal access token
        const {client: userClient} = await pw.makeClient(testUser);
        const {token} = await userClient.createUserAccessToken(testUser.id, `token${Date.now()}`);
        const personalAccessToken = token as string;
        const {channelsPage, context, page} = await pw.testBrowser.login(testUser);
        await channelsPage.goto();
        await channelsPage.toBeVisible();

        // # Replace the auth cookie with the personal access token and reload
        const authCookie = (await context.cookies()).find((cookie) => cookie.name === 'MMAUTHTOKEN');
        expect(authCookie).toBeDefined();
        await context.addCookies([{...authCookie!, value: personalAccessToken}]);
        await channelsPage.goto(team.name, 'town-square');

        // * The auth cookie holds the token and the user is still logged in
        const cookieAfterReload = (await context.cookies()).find((cookie) => cookie.name === 'MMAUTHTOKEN');
        expect(cookieAfterReload?.value).toBe(personalAccessToken);
        await expect(channelsPage.sidebarLeft.item('town-square')).toBeVisible();

        // # Make an API request with the personal access token
        const tokenClient = makeTokenClient(personalAccessToken);

        // * The request succeeds and returns the user
        expect((await tokenClient.getMe()).id).toBe(testUser.id);

        // # Deactivate the test user
        await adminClient.updateUserActive(testUser.id, false);

        // # Use the personal access token again
        // * The request fails with 401 Unauthorized
        await expect(tokenClient.getMe()).rejects.toMatchObject({status_code: 401});

        // # Navigate back to the channel
        await channelsPage.goto(team.name, 'town-square');

        // * The user is redirected to the login page
        await expect(page).toHaveURL(/\/login/);
    } finally {
        await restore();
    }
});
