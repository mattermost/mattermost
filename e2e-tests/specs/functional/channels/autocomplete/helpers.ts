// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

// Indexing is asynchronous, so suggestions can lag behind the API call that created the data.
export const INDEXING_TIMEOUT = 60 * 1000;

export type SearchUser = {
    username: string;
    password: string;
    first_name: string;
    last_name: string;
    nickname: string;
    email: string;
};

export type SearchData = {
    team: Team;
    users: Record<string, SearchUser>;
    prefix: string;
};

export function randomLetters(length: number): string {
    const letters = 'abcdefghijklmnopqrstuvwxyz';
    let result = '';
    for (let i = 0; i < length; i++) {
        result += letters.charAt(Math.floor(Math.random() * letters.length));
    }
    return result;
}

function prefixedUser(
    user: {username: string; first_name: string; last_name: string; nickname: string},
    prefix: string,
    password: string,
): SearchUser {
    return {
        username: prefix + user.username,
        password,
        first_name: prefix + user.first_name,
        last_name: prefix + user.last_name,
        nickname: prefix + user.nickname,
        email: `${prefix}${user.username}@sample.mattermost.com`,
    };
}

export function getTestUsers(prefix: string, password: string): Record<string, SearchUser> {
    const definitions: Record<string, {username: string; first_name: string; last_name: string; nickname: string}> = {
        ironman: {username: 'ironman', first_name: 'Tony', last_name: 'Stark', nickname: 'protoncannon'},
        hulk: {username: 'hulk', first_name: 'Bruce', last_name: 'Banner', nickname: 'gammaray'},
        hawkeye: {username: 'hawkeye', first_name: 'Clint', last_name: 'Barton', nickname: 'ronin'},
        deadpool: {username: 'deadpool', first_name: 'Wade', last_name: 'Wilson', nickname: 'merc'},
        captainamerica: {
            username: 'captainamerica',
            first_name: 'Steve',
            last_name: 'Rogers',
            nickname: 'professional',
        },
        doctorstrange: {
            username: 'doctorstrange',
            first_name: 'Stephen',
            last_name: 'Strange',
            nickname: 'sorcerersupreme',
        },
        thor: {username: 'thor', first_name: 'Thor', last_name: 'Odinson', nickname: 'mjolnir'},
        loki: {username: 'loki', first_name: 'Loki', last_name: 'Odinson', nickname: 'trickster'},
        dot: {username: 'dot.dot', first_name: 'z1First', last_name: 'z1Last', nickname: 'z1Nick'},
        dash: {username: 'dash-dash', first_name: 'z2First', last_name: 'z2Last', nickname: 'z2Nick'},
        underscore: {username: 'under_score', first_name: 'z3First', last_name: 'z3Last', nickname: 'z3Nick'},
    };

    return Object.fromEntries(
        Object.entries(definitions).map(([key, definition]) => [key, prefixedUser(definition, prefix, password)]),
    );
}

/** Creates a team, adds the sysadmin to it, and fills it with the pool of searchable users. */
export async function createSearchData(
    pw: PlaywrightExtended,
    adminClient: PlaywrightClient4,
    adminUser: UserProfile,
    prefix: string,
): Promise<SearchData> {
    const team = await pw.createNewTeam(adminClient, {name: 'search', displayName: 'Search', unique: true});
    await adminClient.addToTeam(team.id, adminUser.id);

    const users = getTestUsers(prefix, pw.newTestPassword());
    for (const user of Object.values(users)) {
        const created = await adminClient.createUser(user as unknown as UserProfile, '', '');
        await pw.setDefaultOnboardingPreferences(adminClient, created.id);
        await adminClient.addToTeam(team.id, created.id);
    }

    return {team, users, prefix};
}

/**
 * Skips the test unless the server is searching users and channels through the database,
 * i.e. Elasticsearch search and autocomplete are both disabled.
 */
export async function skipIfElasticsearchEnabled(adminClient: PlaywrightClient4) {
    const config = await adminClient.getConfig();
    test.skip(
        Boolean(config.ElasticsearchSettings?.EnableSearching || config.ElasticsearchSettings?.EnableAutocomplete),
        'Requires Elasticsearch to be disabled so that the database autocomplete is exercised',
    );
}

/**
 * Creates a new team and a pool of users (named with the given prefix) who all belong to it, for specs that
 * need the server to search through the database.
 */
export async function setupSearchData(pw: PlaywrightExtended, prefix: string) {
    const {adminClient, adminUser} = await pw.initSetup();
    await skipIfElasticsearchEnabled(adminClient);
    const {team, users} = await createSearchData(pw, adminClient, adminUser, prefix);

    return {adminClient, adminUser, team, users};
}

/**
 * Verifies the user's row in the open @mention suggestion list shows the username and full name.
 */
export async function verifyAtMentionSuggestion(channelsPage: ChannelsPage, user: SearchUser) {
    const {postCreate} = channelsPage.centerView;
    await expect(postCreate.mentionSuggestion(user.username)).toBeVisible();
    await expect(postCreate.mentionSuggestionText(user.username, `@${user.username}`, true)).toBeVisible();
    await expect(
        postCreate.mentionSuggestionText(user.username, `${user.first_name} ${user.last_name} (${user.nickname})`),
    ).toBeVisible();
}

/** Types `query` in the message box and waits for a user to show in the suggestions. */
export async function searchAndVerifyUser(channelsPage: ChannelsPage, user: Pick<UserProfile, 'username'>) {
    const {postCreate} = channelsPage.centerView;
    await postCreate.toBeVisible();

    await expect(async () => {
        await postCreate.input.fill('');
        await postCreate.input.fill(`@${user.username}`);
        await expect(postCreate.suggestionList).toBeVisible({timeout: 5000});
        await expect(postCreate.mentionSuggestion(user.username)).toBeVisible({
            timeout: 2000,
        });
    }).toPass({timeout: INDEXING_TIMEOUT});
}

/** Opens the channel switcher and types the name of a channel. */
export async function searchForChannel(channelsPage: ChannelsPage, name: string, {requireResponse = false} = {}) {
    const modal = channelsPage.findChannelsModal;
    if (!(await modal.container.isVisible())) {
        await channelsPage.sidebarLeft.findChannelButton.click();
    }
    await modal.toBeVisible();
    await modal.input.fill('');

    // The switcher searches the server (and so Elasticsearch) once typing pauses; wait for it to answer.
    // A negative check needs the answer to have arrived, so it passes requireResponse and a missing response fails.
    const searched = channelsPage.page.waitForResponse(
        (response) => /\/api\/v4\/.*(autocomplete|search)/.test(response.url()),
        {timeout: 5000},
    );
    const settled = requireResponse ? searched : searched.catch(() => undefined);
    await modal.input.fill(name);
    await settled;
}

/**
 * Searches for the channel in the channel switcher. When it should exist the channel must show in
 * the suggestions; otherwise it must stay out of them.
 */
export async function searchAndVerifyChannel(
    channelsPage: ChannelsPage,
    channel: Pick<Channel, 'name' | 'display_name'>,
    shouldExist = true,
) {
    const modal = channelsPage.findChannelsModal;

    if (shouldExist) {
        await expect(async () => {
            await searchForChannel(channelsPage, channel.display_name);
            await expect(modal.getResult(channel.name)).toBeVisible({timeout: 5000});
        }).toPass({timeout: INDEXING_TIMEOUT});
    } else {
        await searchForChannel(channelsPage, channel.display_name, {requireResponse: true});

        // * Verify the channel does not appear
        await expect(modal.getResult(channel.name)).toHaveCount(0);
    }
}
