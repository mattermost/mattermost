// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const NUMBER_OF_TEAMS = 3;

/**
 * @objective Verify a user can join all available open teams from the Select Team page without it ending up in an
 * infinite loading spinner.
 */
test('MM-T1805 No infinite loading spinner on Select Team page', {tag: '@multi_team'}, async ({pw}) => {
    const {adminClient, user} = await pw.initSetup();

    // # Create open teams for the user to join
    const teams = [];
    for (let i = 0; i < NUMBER_OF_TEAMS; i++) {
        teams.push(
            await pw.createNewTeam(adminClient, {
                name: 'team',
                displayName: `Join Team ${pw.random.id()}`,
                type: 'O',
                unique: true,
            }),
        );
    }
    for (const team of teams) {
        await adminClient.patchTeam({id: team.id, allow_open_invite: true});
    }

    // # Log in as a user who belongs to none of the created teams
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto();

    // # Join all of the created teams from the Select Team page
    for (const team of teams) {
        await page.goto('/select_team');
        await expect(
            page.getByText('All team communication in one place, searchable and accessible anywhere'),
        ).toBeVisible();
        await page.getByRole('link', {name: team.display_name}).click();
        await expect.poll(() => page.url()).toContain(`/${team.name}/`);
    }

    // # Visit the Select Team page again
    await page.goto('/select_team');
    await expect(
        page.getByText('All team communication in one place, searchable and accessible anywhere'),
    ).toBeVisible();

    // * Verify no infinite loading spinner is shown
    await expect(page.locator('.loading-screen')).toHaveCount(0);
});
