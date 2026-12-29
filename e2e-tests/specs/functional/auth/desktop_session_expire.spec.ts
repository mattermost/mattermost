// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {duration, expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify that when a session is revoked while the tab is open, the login page says the session expired
 * and a desktop notification tells the user to sign in again.
 */
test('MM-T419 Desktop session expires when the focus is on the tab', {tag: '@authentication'}, async ({pw}) => {
    test.setTimeout(3 * 60 * 1000);
    const {adminClient, team, user, userClient} = await pw.initSetup();

    // # Set desktop notifications to Never for the user
    await userClient.patchUser({id: user.id, notify_props: {...user.notify_props, desktop: 'none'}});

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await pw.stubNotification(page, 'granted');
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    // # Record that the user was logged in, as the login form does, so a later forced logout reads as a session expiry
    await page.evaluate(() => localStorage.setItem('was_logged_in', 'true'));

    // # From a separate session, an admin revokes all of the user's sessions
    await adminClient.revokeAllSessionsForUser(user.id);

    // * The login page shows a message that the session has expired
    await expect(page.locator('.AlertBanner.warning')).toContainText('Your session has expired. Please log in again.', {
        timeout: duration.one_min,
    });

    // * A desktop notification asks the user to sign in to keep receiving notifications
    const notifications = await pw.waitForNotification(page, 1, duration.one_min);
    expect(notifications).toHaveLength(1);
    expect(notifications[0].title).toBe('Mattermost');
    expect(notifications[0].body).toBe('Session Expired: Please sign in to continue receiving notifications.');
});
