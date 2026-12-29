// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, getRecentEmail, restoreConfigSectionsAfterEach, test} from '@mattermost/playwright-lib';

import {gotoChannelAs} from './helpers';

restoreConfigSectionsAfterEach(['ServiceSettings']);

/**
 * @objective Verify /invite_people sends invitation emails to people who are not on the team yet.
 */
test('MM-T575 /invite-people', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.patchConfig({ServiceSettings: {EnableEmailInvitations: true}});
    const config = await adminClient.getConfig();
    const siteName = config.TeamSettings.SiteName;

    const usersToInvite = [await pw.random.user('invite'), await pw.random.user('invite')];
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'town-square');

    // # Post /invite_people with the emails of two people not on the team
    const started = new Date();
    await channelsPage.centerView.postMessage(`/invite_people ${usersToInvite.map((u) => u.email).join(' ')} `);

    // * The user sees the confirmation
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText('Email invite(s) sent');

    for (const invited of usersToInvite) {
        const email = await getRecentEmail(invited.email, {receivedAfter: started});

        // * The subject names the inviter and team
        expect(email.subject).toContain(`[${siteName}] ${user.username} invited you to join ${team.display_name} Team`);

        // * The body names the inviter and team and links to the signup page
        expect(email.body.text).toContain(user.username);
        expect(email.body.text).toContain(team.display_name);
        expect(email.body.html).toContain('/signup_user_complete');
    }
});
