// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {gridSearchInput, ldapGroupTags, requireLdapGroups} from '../ldap_group_helpers';

const PAGE_SIZE = 10;

async function setup(pw: PlaywrightExtended) {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {page} = await pw.testBrowser.login(adminUser);
    await page.goto('/admin_console/user_management/channels');

    return {adminClient, page, team};
}

/** Makes sure there is at least a full page of channels to list, whatever else exists on the server. */
async function createFillerChannels(pw: PlaywrightExtended, adminClient: Client4, teamId: string) {
    await Promise.all(
        Array.from({length: PAGE_SIZE}, (_, i) =>
            adminClient.createChannel(
                pw.random.channel({teamId, name: `channel-filler-${i}`, displayName: `Filler ${i}`, unique: true}),
            ),
        ),
    );
}

async function searchFor(page: Page, text: string) {
    await gridSearchInput(page).fill(text);
    await gridSearchInput(page).press('Enter');
}

/**
 * @objective Verify the channel list search box loads empty.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels loads with no search text', {tag: ldapGroupTags}, async ({pw}) => {
    const {page} = await setup(pw);

    // * Verify the search input loads empty
    await expect(gridSearchInput(page)).toBeVisible();
    await expect(gridSearchInput(page)).toHaveValue('');
});

/**
 * @objective Verify searching the channel list returns a matching channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels returns results', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, page, team} = await setup(pw);

    // # Create a channel and search for it
    const displayName = pw.random.id();
    await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
    await searchFor(page, displayName);

    // * Verify the channel is in the search results
    await expect(page.getByTestId('channel-display-name').filter({hasText: displayName})).toBeVisible();
});

/**
 * @objective Verify channel list search results are paginated.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels results are paginated', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, page, team} = await setup(pw);

    // # Create enough channels with a common name prefix to get two pages of results
    const displayName = pw.random.id();
    for (let i = 0; i < PAGE_SIZE + 2; i++) {
        await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: `channel-search-paged-${i}`, displayName: `${displayName} ${i}`}),
        );
    }

    // # Search using the common prefix
    await searchFor(page, displayName);

    // * Verify the first page is full
    await expect(page.getByTestId('channel-display-name')).toHaveCount(PAGE_SIZE);
    await expect(page.locator('.DataGrid_footer')).toHaveText('1 - 10 of 12');

    // # Go to the next page
    await page.locator('.DataGrid_footer .next').click();

    // * Verify the second page has the remaining results
    await expect(page.getByTestId('channel-display-name')).toHaveCount(2);
});

/**
 * @objective Verify the clear button resets channel list search results.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels clears the results when "x" is clicked', {tag: ldapGroupTags}, async ({pw}) => {
    const {adminClient, page, team} = await setup(pw);
    await createFillerChannels(pw, adminClient, team.id);

    // # Create a channel and search for it
    const displayName = pw.random.id();
    await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
    await searchFor(page, displayName);

    // * Verify the list shows only the search result
    await expect(page.getByTestId('channel-display-name')).toHaveCount(1);

    // # Click the x in the search input
    await page.getByTestId('clear-search').click();

    // * Verify the search input is cleared and the default list is back
    await expect(gridSearchInput(page)).toBeVisible();
    await expect(gridSearchInput(page)).toHaveValue('');
    await expect(page.getByTestId('channel-display-name')).toHaveCount(PAGE_SIZE);
});

/**
 * @objective Verify deleting the search text resets channel list search results.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Search channels clears the results when the search term is deleted with backspace',
    {tag: ldapGroupTags},
    async ({pw}) => {
        const {adminClient, page, team} = await setup(pw);
        await createFillerChannels(pw, adminClient, team.id);

        // # Create a channel and search for it
        const displayName = pw.random.id();
        await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
        await searchFor(page, displayName);

        // * Verify the list shows only the search result
        await expect(page.getByTestId('channel-display-name')).toHaveCount(1);

        // # Delete the search text
        await gridSearchInput(page).press('ControlOrMeta+a');
        await gridSearchInput(page).press('Delete');

        // * Verify the default list is back
        await expect(page.getByTestId('channel-display-name')).toHaveCount(PAGE_SIZE);
    },
);
