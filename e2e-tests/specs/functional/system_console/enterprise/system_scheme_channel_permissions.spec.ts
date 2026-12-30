// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';
import type {Page} from '@playwright/test';

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';

import {
    checkChannelMentionsPermission,
    checkCreatePostPermission,
    expectPermission,
    setPermission,
    setUserTeamAndChannelMemberships,
} from './scheme_helpers';

const SYSTEM_SCHEME_URL = '/admin_console/user_management/permissions/system_scheme';

type Check = (
    pw: PlaywrightExtended,
    user: UserProfile,
    team: Team,
    channel: Channel,
    enabled: boolean,
) => Promise<void>;

async function saveScheme(page: Page) {
    const saveButton = page.getByTestId('saveSetting');
    await saveButton.click();
    await expect(saveButton).toHaveText('Save');
    await expect(saveButton).toBeDisabled();
}

async function resetPermissionsToDefault(page: Page) {
    await page.goto(SYSTEM_SCHEME_URL);
    await page.getByTestId('resetPermissionsToDefault').click();
    await page.locator('#confirmModalButton').click();
    await saveScheme(page);
}

async function checkChannelPermission(
    pw: PlaywrightExtended,
    adminClient: Client4,
    adminUser: UserProfile,
    user: UserProfile,
    team: Team,
    channel: Channel,
    permissionName: string,
    check: Check,
) {
    const guestsTestId = `guests-guest_${permissionName}-checkbox`;
    const usersTestId = `all_users-posts-${permissionName}-checkbox`;
    const channelTestId = `channel_admin-posts-${permissionName}-checkbox`;
    const teamTestId = `team_admin-posts-${permissionName}-checkbox`;

    // # Set up the user as a regular channel and team member
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel);

    // * The user has the permission by default
    await check(pw, user, team, channel, true);

    // # Go to the system scheme page as sysadmin
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto(SYSTEM_SCHEME_URL);

    // * The permission is enabled at each scope by default
    for (const testId of [guestsTestId, usersTestId, channelTestId, teamTestId]) {
        await expectPermission(page, testId, true);
    }

    // # Remove the permission from guests and save
    await setPermission(page, guestsTestId, false);
    await saveScheme(page);

    // * The permission is removed from guests
    await expectPermission(page, guestsTestId, false);

    // # Remove the permission from all users and save
    await setPermission(page, usersTestId, false);
    await saveScheme(page);

    // * The permission is removed only from all members
    await expectPermission(page, usersTestId, false);
    await expectPermission(page, channelTestId, true);
    await expectPermission(page, teamTestId, true);

    // # Remove the permission from channel admins and save
    await setPermission(page, channelTestId, false);
    await saveScheme(page);

    // * The permission remains only for team admins
    await expectPermission(page, teamTestId, true);
    await expectPermission(page, channelTestId, false);
    await expectPermission(page, usersTestId, false);

    // # Enable the permission for channel admins and save
    await setPermission(page, channelTestId, true);
    await saveScheme(page);

    // * The permission is removed only from regular users
    await expectPermission(page, teamTestId, true);
    await expectPermission(page, channelTestId, true);
    await expectPermission(page, usersTestId, false);

    // # Set up the user as a regular channel member
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel);

    // * The user no longer has the permission
    await check(pw, user, team, channel, false);

    // # Make the user a channel admin
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel, {channelAdmin: true});

    // * The user has the permission as channel admin
    await check(pw, user, team, channel, true);

    // # Remove the permission from channel admins and save
    await page.goto(SYSTEM_SCHEME_URL);
    await setPermission(page, channelTestId, false);
    await saveScheme(page);

    // * The user no longer has the permission as channel admin
    await check(pw, user, team, channel, false);

    // # Make the user a team admin
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel, {channelAdmin: true, teamAdmin: true});

    // * The user has the permission as team admin
    await check(pw, user, team, channel, true);

    // # Remove the permission from team admins and save
    await page.goto(SYSTEM_SCHEME_URL);
    await setPermission(page, teamTestId, false);
    await saveScheme(page);

    // * The user no longer has the permission as team admin
    await check(pw, user, team, channel, false);

    // # Reset the permissions back to defaults
    await resetPermissionsToDefault(page);
}

test.describe('System Scheme channel permissions', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    test.beforeEach(async ({pw}) => {
        // Each test saves the scheme four times and logs in as several users, which takes about 45 seconds and
        // overruns the default timeout behind the subpath proxy.
        test.slow();
        await pw.ensureLicense();
        await pw.skipIfNoLicense();
        await pw.ensurePhase2MigrationCompleted();
    });

    /**
     * @objective Verify the Use Channel Mentions permission can be enabled and disabled per role in the system scheme and is enforced for members.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('Enable and Disable Channel Mentions', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, adminUser, user, team} = await pw.initSetup();

        // # The Guests permissions block is only listed when guest accounts are enabled
        restoreConfig = await patchConfigWithRestore(adminClient, {GuestAccountsSettings: {Enable: true}});
        const channel = await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: 'scheme-mentions', displayName: 'Scheme Mentions', unique: true}),
        );
        await adminClient.addToChannel(user.id, channel.id);

        await checkChannelPermission(
            pw,
            adminClient,
            adminUser!,
            user,
            team,
            channel,
            'use_channel_mentions',
            checkChannelMentionsPermission,
        );
    });

    /**
     * @objective Verify the Create Post permission can be enabled and disabled per role in the system scheme and is enforced for members.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('Enable and Disable Create Post', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, adminUser, user, team} = await pw.initSetup();

        // # The Guests permissions block is only listed when guest accounts are enabled
        restoreConfig = await patchConfigWithRestore(adminClient, {GuestAccountsSettings: {Enable: true}});
        const channel = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'scheme-create-post',
                displayName: 'Scheme Create Post',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, channel.id);

        await checkChannelPermission(
            pw,
            adminClient,
            adminUser!,
            user,
            team,
            channel,
            'create_post',
            checkCreatePostPermission,
        );
    });
});
