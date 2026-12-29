// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

const PAGE_SIZE = 10;

async function setup(pw: PlaywrightExtended) {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();

    const {adminUser, adminClient} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser!);

    return {page, adminClient};
}

// Make sure the default (non-search) list spans more than one page so a reset is distinguishable from a search result
async function ensureTeamCount(pw: PlaywrightExtended, adminClient: Client4, minimum: number) {
    const existing = (await adminClient.getTeams(0, minimum)) as Team[];
    for (let i = existing.length; i < minimum; i++) {
        await adminClient.createTeam(await pw.random.team('team-search', 'Team Search'));
    }
}

/**
 * @objective Verify the Teams list in the System Console loads with an empty search input.
 */
test('Search teams loads with no search text', {tag: '@system_console'}, async ({pw}) => {
    const {page} = await setup(pw);

    // # Visit the Teams list
    await page.goto('/admin_console/user_management/teams');

    // * The search input is empty
    await expect(page.getByPlaceholder('Search')).toBeVisible();
    await expect(page.getByPlaceholder('Search')).toHaveValue('');
});

/**
 * @objective Verify searching the Teams list returns a newly created team.
 */
test('Search teams returns results', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await setup(pw);
    const displayName = pw.random.id();
    await adminClient.createTeam({...(await pw.random.team('team-search', displayName)), display_name: displayName});

    // # Search for the new team
    await page.goto('/admin_console/user_management/teams');
    await page.getByPlaceholder('Search').fill(displayName);
    await page.getByPlaceholder('Search').press('Enter');

    // * The search results contain the team
    await expect(page.getByTestId('team-display-name').filter({hasText: displayName})).toBeVisible();
});

/**
 * @objective Verify search results in the Teams list are paginated.
 */
test('Search teams results are paginated', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await setup(pw);
    const displayName = pw.random.id();

    // # Create enough teams with a common name prefix to get multiple pages of results
    for (let i = 0; i < PAGE_SIZE + 2; i++) {
        const team = await pw.random.team(`team-search-paged-${i}`, `${displayName} ${i}`, 'O', false);
        await adminClient.createTeam({...team, name: `${team.name}-${pw.random.id()}`.toLowerCase()});
    }

    // # Search using the common prefix
    await page.goto('/admin_console/user_management/teams');
    await page.getByPlaceholder('Search').fill(displayName);
    await page.getByPlaceholder('Search').press('Enter');

    // * The first page of results is full
    await expect(page.getByTestId('team-display-name')).toHaveCount(PAGE_SIZE);

    // # Go to the next page
    const next = page.getByRole('button', {name: 'Next page'});
    await expect(next).toBeEnabled();
    await next.click();

    // * The second page has the remaining results
    await expect(page.getByTestId('team-display-name')).toHaveCount(2);
});

/**
 * @objective Verify clicking the clear button in the Teams search input resets the results.
 */
test('Search teams clears the results when the clear button is clicked', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await setup(pw);
    await ensureTeamCount(pw, adminClient, PAGE_SIZE);
    const displayName = pw.random.id();
    await adminClient.createTeam({...(await pw.random.team('team-search', displayName)), display_name: displayName});

    // # Search for the team
    await page.goto('/admin_console/user_management/teams');
    const searchInput = page.getByPlaceholder('Search');
    await searchInput.fill(displayName);
    await searchInput.press('Enter');

    // * The list is in search results mode
    await expect(page.getByTestId('team-display-name')).toHaveCount(1);

    // # Click the x in the search input
    await page.getByTestId('clear-search').click();

    // * The search input is cleared and the list is back to the default page-load list
    await expect(searchInput).toBeVisible();
    await expect(searchInput).toHaveValue('');
    await expect(page.getByTestId('team-display-name')).toHaveCount(PAGE_SIZE);
});

/**
 * @objective Verify deleting the search term with the keyboard resets the Teams list.
 */
test(
    'Search teams clears the results when the search term is deleted with backspace',
    {tag: '@system_console'},
    async ({pw}) => {
        const {page, adminClient} = await setup(pw);
        await ensureTeamCount(pw, adminClient, PAGE_SIZE);
        const displayName = pw.random.id();
        await adminClient.createTeam({
            ...(await pw.random.team('team-search', displayName)),
            display_name: displayName,
        });

        // # Search for the team
        await page.goto('/admin_console/user_management/teams');
        const searchInput = page.getByPlaceholder('Search');
        await searchInput.fill(displayName);
        await searchInput.press('Enter');

        // * The list is in search results mode
        await expect(page.getByTestId('team-display-name')).toHaveCount(1);

        // # Delete the search text
        await searchInput.press('ControlOrMeta+a');
        await searchInput.press('Delete');

        // * The list is back to the default page-load list
        await expect(page.getByTestId('team-display-name')).toHaveCount(PAGE_SIZE);
    },
);
