// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {UserProfile} from '@mattermost/types/users';
import type {Team} from '@mattermost/types/teams';

import {test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {searchAndVerifyChannel, searchAndVerifyUser, skipIfElasticsearchEnabled, type SearchUser} from './helpers';

async function setup(pw: PlaywrightExtended) {
    const {adminClient, adminUser} = await pw.initSetup();
    await skipIfElasticsearchEnabled(adminClient);

    const id = pw.random.id();
    const team = await adminClient.createTeam({
        name: `search-${id}`,
        display_name: `search-${id}`,
        type: 'O',
    } as Team);

    return {adminClient, adminUser, team, id};
}

async function createUser(
    pw: PlaywrightExtended,
    adminClient: Client4,
    team: Team,
    username: string,
): Promise<SearchUser> {
    const user: SearchUser = {
        username,
        password: pw.newTestPassword(),
        first_name: 'Peter',
        last_name: 'Parker',
        email: `${username}@sample.mattermost.com`,
        nickname: `friendly${pw.random.id()}`,
    };
    const created = await adminClient.createUser(
        {
            email: user.email,
            username: user.username,
            password: user.password,
            first_name: user.first_name,
            last_name: user.last_name,
            nickname: user.nickname,
        } as UserProfile,
        '',
        '',
    );
    await adminClient.addToTeam(team.id, created.id);
    return user;
}

/**
 * @objective Verify a renamed user is still found by the @mention autocomplete under the new username.
 */
test('renamed user appears in message input box', {tag: '@autocomplete'}, async ({pw}) => {
    const {adminClient, adminUser, team, id} = await setup(pw);
    const spiderman = await createUser(pw, adminClient, team, `spiderman${id}`);
    const created = await adminClient.getUserByUsername(spiderman.username);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * The user appears before the rename
    await searchAndVerifyUser(channelsPage, spiderman);

    // # Rename the user
    const newName = `webslinger${id}`;
    await adminClient.patchUser({id: created.id, username: newName} as typeof created);
    spiderman.username = newName;

    // * The user appears after the rename
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    await searchAndVerifyUser(channelsPage, spiderman);
});

/**
 * @objective Verify a renamed channel is found by the channel switcher.
 */
test('renamed channel appears in channel switcher', {tag: '@autocomplete'}, async ({pw}) => {
    const {adminClient, adminUser, team} = await setup(pw);

    // # Create a channel
    const channelName = `newchannel${pw.random.id()}`;
    const channel = await adminClient.createPublicChannel(team.id, channelName, channelName);
    await adminClient.addToChannel(adminUser.id, channel.id);

    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // * The channel appears before the rename
    await searchAndVerifyChannel(channelsPage, channel);

    // # Change the channel's name
    const renamed = await adminClient.patchChannel(channel.id, {name: `updatedchannel${pw.random.id()}`});

    // * The channel appears after the rename
    await channelsPage.page.reload();
    await channelsPage.toBeVisible();
    await searchAndVerifyChannel(channelsPage, renamed);
});

test.describe('renamed team', () => {
    async function setupRenamedTeam(pw: PlaywrightExtended) {
        const {adminClient, adminUser, team, id} = await setup(pw);

        // # Create a user and a channel in the team
        const punisher = await createUser(pw, adminClient, team, `punisher${id}`);
        const channel = await adminClient.createPublicChannel(team.id, `another-channel${id}`, `another-channel${id}`);
        await adminClient.addToChannel(adminUser.id, channel.id);

        const {channelsPage} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // * The user and channel appear before the rename
        await searchAndVerifyUser(channelsPage, punisher);
        await searchAndVerifyChannel(channelsPage, channel);

        // # Rename the team
        await adminClient.patchTeam({id: team.id, display_name: `updatedteam${id}`} as Team);
        await channelsPage.page.reload();
        await channelsPage.toBeVisible();

        return {channelsPage, punisher, channel};
    }

    /**
     * @objective Verify a user is still found by the @mention autocomplete after the team is renamed.
     */
    test('correctly searches for user', {tag: '@autocomplete'}, async ({pw}) => {
        // # Set up a renamed team
        const {channelsPage, punisher} = await setupRenamedTeam(pw);

        // * The user still appears
        await searchAndVerifyUser(channelsPage, punisher);
    });

    /**
     * @objective Verify a channel is still found by the channel switcher after the team is renamed.
     */
    test('correctly searches for channel', {tag: '@autocomplete'}, async ({pw}) => {
        // # Set up a renamed team
        const {channelsPage, channel} = await setupRenamedTeam(pw);

        // * The channel still appears
        await searchAndVerifyChannel(channelsPage, channel);
    });
});
