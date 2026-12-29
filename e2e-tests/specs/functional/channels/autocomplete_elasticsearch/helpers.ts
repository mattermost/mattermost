// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel, ChannelType} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

import {INDEXING_TIMEOUT, createSearchData, searchForChannel, verifyAtMentionSuggestion} from '../autocomplete/helpers';
import type {SearchData, SearchUser} from '../autocomplete/helpers';

export const elasticsearchAutocompleteTags = ['@enterprise', '@elasticsearch', '@autocomplete'];

/**
 * Requires a licensed server running Elasticsearch, and points the server at it. It also lengthens the test timeout,
 * since each wait for indexing can take up to INDEXING_TIMEOUT and a test waits for it more than once.
 */
export async function requireElasticsearch(pw: PlaywrightExtended) {
    test.setTimeout(INDEXING_TIMEOUT * 4);
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await pw.ensureElasticsearch();
}

/** Creates a channel as the sysadmin, optionally adding a user to it. */
export async function createChannelAs(
    adminClient: PlaywrightClient4,
    teamId: string,
    type: ChannelType,
    userToAdd?: UserProfile,
): Promise<Channel> {
    const suffix = `${Date.now()}${Math.floor(Math.random() * 1000)}`;
    const channel = await adminClient.createChannel({
        team_id: teamId,
        name: `test-channel${suffix}`,
        display_name: `Test Channel ${suffix}`,
        type,
        header: '',
        purpose: '',
    } as Channel);

    if (userToAdd) {
        await adminClient.addToChannel(userToAdd.id, channel.id);
    }

    return channel;
}

/** Types `query` in the message box and waits until each expected user is suggested. */
export async function expectUsersInPostTextbox(channelsPage: ChannelsPage, query: string, ...users: SearchUser[]) {
    const {postCreate} = channelsPage.centerView;
    await postCreate.toBeVisible();

    await expect(async () => {
        await postCreate.input.fill('');
        await postCreate.input.fill(query);
        await expect(postCreate.suggestionList).toBeVisible({timeout: 5000});
        for (const user of users) {
            await verifyAtMentionSuggestion(postCreate.suggestionList, user);
        }
    }).toPass({timeout: INDEXING_TIMEOUT});
}

/** Types `query` in the channel switcher and waits until each expected user is listed with their full name. */
export async function expectUsersInChannelSwitcher(channelsPage: ChannelsPage, query: string, ...users: SearchUser[]) {
    await expect(async () => {
        await searchForChannel(channelsPage, query);
        for (const user of users) {
            const result = channelsPage.findChannelsModal.getResult(user.username);
            await expect(result).toBeVisible({timeout: 2000});
            await expect(result).toHaveText(`${user.first_name} ${user.last_name} (${user.nickname})@${user.username}`);
        }
    }).toPass({timeout: INDEXING_TIMEOUT});
}

/**
 * Returns a function that points the server at Elasticsearch, logs in as the sysadmin and opens town square of the
 * search team. The searchable users are created once, by the first call, so the opener is bound to a user prefix.
 */
export function createTownSquareOpener(prefix: string) {
    let searchData: SearchData | undefined;

    return async (pw: PlaywrightExtended) => {
        await requireElasticsearch(pw);
        const {adminClient, adminUser} = await pw.initSetup();
        searchData ??= await createSearchData(pw, adminClient, adminUser, prefix);

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(searchData.team.name, 'town-square');
        await channelsPage.toBeVisible();

        return {channelsPage, users: searchData.users};
    };
}
