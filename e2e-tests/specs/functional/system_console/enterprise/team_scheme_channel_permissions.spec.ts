// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Channel} from '@mattermost/types/channels';
import type {Scheme} from '@mattermost/types/schemes';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import type {PermissionsSchemes, PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

import {
    checkChannelMentionsPermission,
    checkCreatePostPermission,
    deleteExistingTeamSchemes,
    setUserTeamAndChannelMemberships,
} from './scheme_helpers';

type Check = (
    pw: PlaywrightExtended,
    user: UserProfile,
    team: Team,
    channel: Channel,
    enabled: boolean,
) => Promise<void>;

async function saveScheme(permissionsSchemes: PermissionsSchemes) {
    await permissionsSchemes.saveScheme();
    await permissionsSchemes.toBeOnOverview();
}

async function checkChannelPermission(
    pw: PlaywrightExtended,
    adminClient: Client4,
    adminUser: UserProfile,
    user: UserProfile,
    team: Team,
    channel: Channel,
    scheme: Scheme,
    permissionName: string,
    check: Check,
) {
    const usersTestId = `all_users-posts-${permissionName}-checkbox`;
    const channelTestId = `${scheme.default_channel_admin_role}-posts-${permissionName}-checkbox`;
    const teamTestId = `${scheme.default_team_admin_role}-posts-${permissionName}-checkbox`;

    // # Set up the user as a regular channel member
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel);

    // * The user has the permission by default
    await check(pw, user, team, channel, true);

    // # Open the team scheme as sysadmin
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    const {permissionsSchemes} = systemConsolePage;
    await permissionsSchemes.gotoTeamScheme(scheme.id);

    // * The permission is enabled at each scope by default
    for (const testId of [usersTestId, channelTestId, teamTestId]) {
        await permissionsSchemes.checkboxes.expectPermission(testId, true);
    }

    // # Remove the permission from all users and save
    await permissionsSchemes.checkboxes.setPermission(usersTestId, false);
    await saveScheme(permissionsSchemes);
    await permissionsSchemes.gotoTeamScheme(scheme.id);

    // * The permission is not removed for channel admins and team admins
    await permissionsSchemes.checkboxes.expectPermission(usersTestId, false);
    await permissionsSchemes.checkboxes.expectPermission(channelTestId, true);
    await permissionsSchemes.checkboxes.expectPermission(teamTestId, true);

    // # Remove the permission from channel admins and save
    await permissionsSchemes.checkboxes.setPermission(channelTestId, false);
    await saveScheme(permissionsSchemes);
    await permissionsSchemes.gotoTeamScheme(scheme.id);

    // * The permission remains only for team admins
    await permissionsSchemes.checkboxes.expectPermission(teamTestId, true);
    await permissionsSchemes.checkboxes.expectPermission(channelTestId, false);
    await permissionsSchemes.checkboxes.expectPermission(usersTestId, false);

    // # Enable the permission for channel admins and save
    await permissionsSchemes.checkboxes.setPermission(channelTestId, true);
    await saveScheme(permissionsSchemes);
    await permissionsSchemes.gotoTeamScheme(scheme.id);

    // * The permission is removed only from all users
    await permissionsSchemes.checkboxes.expectPermission(teamTestId, true);
    await permissionsSchemes.checkboxes.expectPermission(channelTestId, true);
    await permissionsSchemes.checkboxes.expectPermission(usersTestId, false);

    // # Set up the user as a regular channel member
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel);

    // * The user no longer has the permission
    await check(pw, user, team, channel, false);

    // # Make the user a channel admin
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel, {channelAdmin: true});

    // * The user has the permission as channel admin
    await check(pw, user, team, channel, true);

    // # Remove the permission from channel admins and save
    await permissionsSchemes.gotoTeamScheme(scheme.id);
    await permissionsSchemes.checkboxes.setPermission(channelTestId, false);
    await saveScheme(permissionsSchemes);

    // * The user no longer has the permission as channel admin
    await check(pw, user, team, channel, false);

    // # Make the user a team admin
    await setUserTeamAndChannelMemberships(adminClient, user, team, channel, {channelAdmin: true, teamAdmin: true});

    // * The user has the permission as team admin
    await check(pw, user, team, channel, true);

    // # Remove the permission from team admins and save
    await permissionsSchemes.gotoTeamScheme(scheme.id);
    await permissionsSchemes.checkboxes.setPermission(teamTestId, false);
    await saveScheme(permissionsSchemes);

    // * The user no longer has the permission as team admin
    await check(pw, user, team, channel, false);
}

async function setup(pw: PlaywrightExtended, name: string) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensurePhase2MigrationCompleted();

    const {adminClient, adminUser, user, team} = await pw.initSetup();
    await deleteExistingTeamSchemes(adminClient);
    const channel = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name, displayName: name, unique: true}),
    );
    await adminClient.addToChannel(user.id, channel.id);
    return {adminClient, adminUser: adminUser!, user, team, channel};
}

async function createTeamScheme(adminClient: Client4, team: Team) {
    const scheme = await adminClient.createScheme({display_name: 'Test Team Scheme', scope: 'team'});
    await adminClient.updateTeamScheme(team.id, scheme.id);
    return scheme;
}

test.describe('Team Scheme channel permissions', () => {
    // Each permission test walks a scheme through many saves and logins, which takes over a minute on a CI runner
    test.slow();

    /**
     * @objective Verify a team override scheme can be created and assigned to a team in the System Console.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('Create a team override scheme', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminUser, team} = await setup(pw, 'team-scheme-create');
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        const {permissionsSchemes} = systemConsolePage;

        // # Open the new team override scheme page and name the scheme
        await permissionsSchemes.gotoNewTeamOverrideScheme();
        await permissionsSchemes.schemeNameInput.fill('Test Team Scheme');

        // # Assign the scheme to the test team using the add teams modal
        await permissionsSchemes.addTeam(team.display_name);

        // # Save the scheme
        await permissionsSchemes.saveScheme();

        // * The team scheme was created and assigned to the team
        await expect(permissionsSchemes.schemeSummaryHeader()).toContainText('Test Team Scheme');
        await expect(permissionsSchemes.schemeSummaryTeams()).toContainText(team.display_name);
    });

    /**
     * @objective Verify the Use Channel Mentions permission can be changed per role in a team override scheme and is enforced for members.
     *
     * @precondition
     * Server has an enterprise license
     */
    test(
        'Enable and Disable Channel Mentions for team scheme',
        {tag: ['@system_console', '@enterprise']},
        async ({pw}) => {
            const {adminClient, adminUser, user, team, channel} = await setup(pw, 'team-scheme-mentions');
            const scheme = await createTeamScheme(adminClient, team);

            await checkChannelPermission(
                pw,
                adminClient,
                adminUser,
                user,
                team,
                channel,
                scheme,
                'use_channel_mentions',
                checkChannelMentionsPermission,
            );
        },
    );

    /**
     * @objective Verify the Create Post permission can be changed per role in a team override scheme and is enforced for members.
     *
     * @precondition
     * Server has an enterprise license
     */
    test('Enable and Disable Create Post for team scheme', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
        const {adminClient, adminUser, user, team, channel} = await setup(pw, 'team-scheme-create-post');
        const scheme = await createTeamScheme(adminClient, team);

        await checkChannelPermission(
            pw,
            adminClient,
            adminUser,
            user,
            team,
            channel,
            scheme,
            'create_post',
            checkCreatePostPermission,
        );
    });
});
