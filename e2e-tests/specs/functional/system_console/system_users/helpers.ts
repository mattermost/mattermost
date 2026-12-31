// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ClientError} from '@mattermost/client';

import {makeClient} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Tries to log in with the credentials and returns the HTTP status the server answered with:
 * 200 when the login succeeded, otherwise the status of the rejection (e.g. 401).
 */
export async function loginStatus(loginId: string, password: string): Promise<number> {
    const {client} = await makeClient();
    try {
        await client.login(loginId, password);
        return 200;
    } catch (error) {
        return (error as ClientError).status_code ?? 0;
    }
}

/**
 * Logs in as the shared system admin and opens System Console > Users, with a fresh team and user to manage.
 */
export async function openUsersPage(pw: PlaywrightExtended) {
    const {adminClient, adminUser, user: testUser, team} = await pw.initSetup();
    const {systemConsolePage, page, channelsPage} = await pw.testBrowser.login(adminUser);

    await systemConsolePage.goto();
    await systemConsolePage.toBeVisible();
    await systemConsolePage.sidebar.users.click();
    await systemConsolePage.users.toBeVisible();

    return {adminClient, adminUser, testUser, team, systemConsolePage, page, channelsPage};
}
