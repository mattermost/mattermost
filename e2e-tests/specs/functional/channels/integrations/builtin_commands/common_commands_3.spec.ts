// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {gotoChannelAs} from './helpers';

/**
 * @objective Verify /logout logs the user out and redirects to the login page.
 */
test('MM-T686 /logout', {tag: '@integrations'}, async ({pw}) => {
    const {team, user} = await pw.initSetup();
    const {channelsPage, page} = await gotoChannelAs(pw, user, team.name, 'town-square');
    await channelsPage.centerView.postMessage('hello');

    // # Type "/logout"
    await channelsPage.centerView.postMessage('/logout ');

    // * The user is redirected to the login page
    await expect(page).toHaveURL(/\/login/);
});
