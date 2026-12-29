// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {expect} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates `count` users and adds each of them to the team.
 */
export async function createTeamUsers(
    pw: PlaywrightExtended,
    adminClient: Client4,
    team: Team,
    count: number,
    prefix = 'user',
): Promise<UserProfile[]> {
    const users: UserProfile[] = [];
    for (let i = 0; i < count; i++) {
        const randomUser = await pw.random.user(prefix);
        const created = await adminClient.createUser(randomUser, '', '');
        await adminClient.addToTeam(team.id, created.id);
        users.push({...created, password: randomUser.password} as UserProfile);
    }
    return users;
}

/**
 * Verifies the text of the last post in the center channel.
 */
export async function expectLastPostText(channelsPage: ChannelsPage, text: string | RegExp) {
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.messageText).toHaveText(text);
}

/**
 * Verifies the last post contains the text and is only visible to the current user.
 */
export async function expectEphemeralMessage(channelsPage: ChannelsPage, text: string | RegExp) {
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText('(Only visible to you)')).toBeVisible();
    await expect(lastPost.container).toContainText(text);
}

export async function gotoChannelAs(
    pw: PlaywrightExtended,
    user: UserProfile,
    teamName: string,
    channelName: string,
): Promise<{channelsPage: ChannelsPage; page: Page}> {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

/**
 * Verifies the last post in the center channel contains the text.
 */
export async function expectLastPostContains(channelsPage: ChannelsPage, text: string | RegExp) {
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container).toContainText(text);
}
