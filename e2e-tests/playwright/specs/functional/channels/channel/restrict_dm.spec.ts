// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify direct messages can be started with a user who is not on the team when restriction is "any".
 */
test(
    'should allow direct messages between any users when RestrictDirectMessage is set to "any"',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const other = await adminClient.createUser(await pw.random.user('anyone'), '', '');
        const patched = await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'any'}});

        try {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Search for the user who is not on the team
            const modal = await channelsPage.openDirectChannelsModal();
            await modal.fillSearchInput(other.username);

            // * They are listed
            await expect(modal.results.getByText(other.username).first()).toBeVisible();
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify direct messages are limited to teammates when restriction is "team", and a teammate can be found.
 */
test(
    'should restrict direct messages to team members when RestrictDirectMessage is set to "team"',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const other = await adminClient.createUser(await pw.random.user('teammate'), '', '');
        const patched = await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'team'}});

        try {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Search before the user is on the team
            let modal = await channelsPage.openDirectChannelsModal();
            await modal.fillSearchInput(other.username);

            // * Nobody matches
            await expect(modal.results.locator('.more-modal__row')).toHaveCount(0);
            await channelsPage.page.keyboard.press('Escape');

            // # Add them to the team and search again
            await adminClient.addToTeam(team.id, other.id);
            await channelsPage.page.reload();
            await channelsPage.toBeVisible();
            modal = await channelsPage.openDirectChannelsModal();
            await modal.fillSearchInput(other.username);

            // * The teammate is listed
            await expect(modal.results.getByText(other.username).first()).toBeVisible();
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify an existing direct message cannot be posted in after the users no longer share a team.
 */
test('should not allow direct messages to users that no longer share a team', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('shared'), '', '');
    await adminClient.addToTeam(team.id, other.id);
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const patched = await adminClient.patchConfig({TeamSettings: {RestrictDirectMessage: 'team'}});

    try {
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, dm.name);
        await channelsPage.toBeVisible();

        // # Post while the users share a team
        await expect(channelsPage.centerView.postCreate.input).toBeEnabled();
        await channelsPage.postMessage('Hello, this is a test message');
        const post = await channelsPage.getLastPost();
        await expect(post.container).toContainText('Hello, this is a test message');

        // # Remove the other user from the team and reopen the conversation
        await adminClient.removeFromTeam(team.id, other.id);
        await page.reload();
        await channelsPage.sidebarLeft.goToItem(dm.name);

        // * The composer is replaced by the no-shared-team message
        await expect(channelsPage.centerView.postCreate.input).not.toBeVisible();
        await expect(page.locator('#noSharedTeamMessage')).toBeVisible();
    } finally {
        await patched.restore();
    }
});
