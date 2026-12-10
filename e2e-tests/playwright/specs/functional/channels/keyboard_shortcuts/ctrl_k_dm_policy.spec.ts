// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {UserProfile} from '@mattermost/types/users';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

/**
 * @objective Verify Find Channels can open a direct message with someone who is not on the current team when direct messages are unrestricted.
 */
test(
    'MM-T1228_1 opens a direct message with a user on another team when direct messages are unrestricted',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const otherTeam = await adminClient.createTeam(await pw.random.team('other', 'Other', 'O', true));
        const [other] = await adminClient.createUsers(otherTeam.id, 1, 'remote');
        const config = await adminClient.getConfig();
        const previous = config.TeamSettings.RestrictDirectMessage;

        try {
            // # Allow direct messages with anyone, then search for the user from the other team
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'any'}});
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify the user is listed and the direct message opens
            await openDirectMessageFromSwitcher(page, channelsPage, other);
            await expect(page).toHaveURL(new RegExp(`/${team.name}/messages/@${other.username}`));
            await channelsPage.centerView.header.toHaveTitle(other.username);
        } finally {
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: previous}});
        }
    },
);

/**
 * @objective Verify Find Channels hides a user who is not on the current team when direct messages are limited to the team.
 */
test(
    'MM-T1228_2 hides a user on another team when direct messages are limited to the team',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const otherTeam = await adminClient.createTeam(await pw.random.team('other', 'Other', 'O', true));
        const [other] = await adminClient.createUsers(otherTeam.id, 1, 'remote');
        const config = await adminClient.getConfig();
        const previous = config.TeamSettings.RestrictDirectMessage;

        try {
            // # Limit direct messages to the team and search for the other user
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'team'}});
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();
            await page.keyboard.press('Control+K');
            const searched = page.waitForResponse(
                (response) => response.url().includes('/api/v4/users/autocomplete') && response.ok(),
            );
            await channelsPage.findChannelsModal.input.fill(other.username);
            await searched;

            // * Verify that user is not offered
            await expect(channelsPage.findChannelsModal.getResult(other.username)).toHaveCount(0);
        } finally {
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: previous}});
        }
    },
);

/**
 * @objective Verify Find Channels opens a direct message with a user who belongs to both teams when direct messages are unrestricted.
 */
test(
    'MM-T1228_3 opens a direct message with a user on both teams when direct messages are unrestricted',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const otherTeam = await adminClient.createTeam(await pw.random.team('other', 'Other', 'O', true));
        const [other] = await adminClient.createUsers(otherTeam.id, 1, 'both');
        await adminClient.addToTeam(team.id, other.id);
        const config = await adminClient.getConfig();
        const previous = config.TeamSettings.RestrictDirectMessage;

        try {
            // # Allow direct messages with anyone and search for the shared teammate
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'any'}});
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify the direct message opens
            await openDirectMessageFromSwitcher(page, channelsPage, other);
            await channelsPage.centerView.header.toHaveTitle(other.username);
        } finally {
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: previous}});
        }
    },
);

/**
 * @objective Verify Find Channels opens a direct message with a teammate when direct messages are limited to the team.
 */
test(
    'MM-T1228_4 opens a direct message with a teammate when direct messages are limited to the team',
    {tag: '@keyboard_shortcuts'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const [other] = await adminClient.createUsers(team.id, 1, 'mate');
        const config = await adminClient.getConfig();
        const previous = config.TeamSettings.RestrictDirectMessage;

        try {
            // # Limit direct messages to the team and search for a teammate
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'team'}});
            const {channelsPage, page} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // * Verify the direct message opens
            await openDirectMessageFromSwitcher(page, channelsPage, other);
            await channelsPage.centerView.header.toHaveTitle(other.username);
        } finally {
            await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: previous}});
        }
    },
);

async function openDirectMessageFromSwitcher(page: Page, channelsPage: ChannelsPage, other: UserProfile) {
    await page.keyboard.press('Control+K');
    const searched = page.waitForResponse(
        (response) => response.url().includes('/api/v4/users/autocomplete') && response.ok(),
    );
    await channelsPage.findChannelsModal.input.fill(other.username);
    await searched;
    await expect(channelsPage.findChannelsModal.getResult(other.username)).toBeVisible();
    await channelsPage.findChannelsModal.getResult(other.username).click();
}
