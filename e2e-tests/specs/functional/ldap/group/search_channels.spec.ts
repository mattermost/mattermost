// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';

import {expect, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

import {requireLdapGroups} from '../ldap_group_helpers';

const PAGE_SIZE = 10;

async function setup(pw: PlaywrightExtended) {
    await requireLdapGroups(pw);
    const {adminClient, adminUser, team} = await pw.initSetup();
    const {systemConsolePage} = await pw.testBrowser.login(adminUser);
    await systemConsolePage.gotoChannelsList();

    return {adminClient, channelsList: systemConsolePage.channelsList, team};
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

/**
 * @objective Verify the channel list search box loads empty.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels loads with no search text', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {channelsList} = await setup(pw);

    // * Verify the search input loads empty
    await expect(channelsList.searchInput).toBeVisible();
    await expect(channelsList.searchInput).toHaveValue('');
});

/**
 * @objective Verify searching the channel list returns a matching channel.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels returns results', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {adminClient, channelsList, team} = await setup(pw);

    // # Create a channel and search for it
    const displayName = pw.random.id();
    await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
    await channelsList.search(displayName);

    // * Verify the channel is in the search results
    await expect(channelsList.channelNamed(displayName)).toBeVisible();
});

/**
 * @objective Verify channel list search results are paginated.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test('Search channels results are paginated', {tag: ['@enterprise', '@ldap', '@ldap_group']}, async ({pw}) => {
    const {adminClient, channelsList, team} = await setup(pw);

    // # Create enough channels with a common name prefix to get two pages of results
    const displayName = pw.random.id();
    for (let i = 0; i < PAGE_SIZE + 2; i++) {
        await adminClient.createChannel(
            pw.random.channel({teamId: team.id, name: `channel-search-paged-${i}`, displayName: `${displayName} ${i}`}),
        );
    }

    // # Search using the common prefix
    await channelsList.search(displayName);

    // * Verify the first page is full
    await expect(channelsList.channelNames).toHaveCount(PAGE_SIZE);
    await expect(channelsList.footer).toHaveText('1 - 10 of 12');

    // # Go to the next page
    await channelsList.nextPageButton.click();

    // * Verify the second page has the remaining results
    await expect(channelsList.channelNames).toHaveCount(2);
});

/**
 * @objective Verify the clear button resets channel list search results.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Search channels clears the results when "x" is clicked',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, channelsList, team} = await setup(pw);
        await createFillerChannels(pw, adminClient, team.id);

        // # Create a channel and search for it
        const displayName = pw.random.id();
        await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
        await channelsList.search(displayName);

        // * Verify the list shows only the search result
        await expect(channelsList.channelNames).toHaveCount(1);

        // # Click the x in the search input
        await channelsList.clearSearchButton.click();

        // * Verify the search input is cleared and the default list is back
        await expect(channelsList.searchInput).toBeVisible();
        await expect(channelsList.searchInput).toHaveValue('');
        await expect(channelsList.channelNames).toHaveCount(PAGE_SIZE);
    },
);

/**
 * @objective Verify deleting the search text resets channel list search results.
 *
 * @precondition
 * An LDAP directory reachable at the configured LdapSettings.LdapServer/LdapPort and a license that includes LDAP
 * groups.
 */
test(
    'Search channels clears the results when the search term is deleted with backspace',
    {tag: ['@enterprise', '@ldap', '@ldap_group']},
    async ({pw}) => {
        const {adminClient, channelsList, team} = await setup(pw);
        await createFillerChannels(pw, adminClient, team.id);

        // # Create a channel and search for it
        const displayName = pw.random.id();
        await adminClient.createChannel(pw.random.channel({teamId: team.id, name: 'channel-search', displayName}));
        await channelsList.search(displayName);

        // * Verify the list shows only the search result
        await expect(channelsList.channelNames).toHaveCount(1);

        // # Delete the search text
        await channelsList.clearSearchWithKeyboard();

        // * Verify the default list is back
        await expect(channelsList.channelNames).toHaveCount(PAGE_SIZE);
    },
);
