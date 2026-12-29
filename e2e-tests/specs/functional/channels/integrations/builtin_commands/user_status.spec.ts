// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

import {gotoChannelAs} from './helpers';

const away = {name: 'away', label: 'Away', message: 'You are now away'};
const offline = {name: 'offline', label: 'Offline', message: 'You are now offline'};
const online = {name: 'online', label: 'Online', message: 'You are now online'};

async function verifyUserStatus(channelsPage: ChannelsPage, status: typeof away) {
    const postCreate = channelsPage.centerView.postCreate;

    // # Type "/" and verify the suggestion list is visible
    // The composer can re-render right after a dialog closes, so retype the slash until the list is shown
    await expect(async () => {
        await postCreate.input.fill('');
        await postCreate.input.fill('/');
        await expect(postCreate.suggestionList).toBeVisible({timeout: 2000});
    }).toPass({timeout: 20000});

    // # Post the slash command to change the user status
    await postCreate.input.pressSequentially(status.name);
    await postCreate.input.press('Enter');
    await postCreate.input.press('Enter');

    // * The ephemeral system message is shown
    const lastPost = await channelsPage.getLastPost();
    await expect(lastPost.container.getByText(status.message)).toBeVisible();
    await expect(lastPost.container.getByText('(Only visible to you)')).toBeVisible();

    // * The status shown for the user in the sidebar is updated
    await expect(channelsPage.page.locator('#userAccountMenuButtonDescribedBy')).toContainText(
        `Status is "${status.label}"`,
    );

    // # Post a message
    await postCreate.postMessage(status.name);

    // * The profile of the posted message shows the correct status
    const posted = await channelsPage.getLastPost();
    await expect(posted.container.locator('.post__img').getByLabel(status.label)).toBeVisible();
}

/**
 * @objective Verify /away sets the user status to away.
 */
test('MM-T670 /away', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateStatus({user_id: user.id, status: 'online'});
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Run the status command and post a message
    // * The status is updated everywhere it is shown
    await verifyUserStatus(channelsPage, away);
});

/**
 * @objective Verify /offline sets the user status to offline and the system message shows no status badge.
 */
test('MM-T672 /offline', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateStatus({user_id: user.id, status: 'online'});
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    await verifyUserStatus(channelsPage, offline);

    // # Switch away from and back to Off-Topic
    await channelsPage.sidebarLeft.goToItem('town-square');
    await channelsPage.sidebarLeft.goToItem('off-topic');
    await expect(channelsPage.centerView.header.title).toContainText('Off-Topic');

    // * No "New Messages" line is shown
    await expect(channelsPage.page.getByText('New Messages')).toHaveCount(0);

    // * The system message profile is visible and has no status
    const count = await channelsPage.centerView.postViews.count();
    const systemPost = await channelsPage.centerView.getNthPost(count - 2);
    await expect(systemPost.container.getByText(offline.message)).toBeVisible();
    await expect(systemPost.container.getByLabel('Mattermost Logo')).toBeVisible();
    await expect(systemPost.container.locator('.post__img .user-status-badge')).toHaveCount(0);
});

/**
 * @objective Verify /online sets the user status to online.
 */
test('MM-T674 /online', {tag: '@integrations'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    await adminClient.updateStatus({user_id: user.id, status: 'offline'});
    const {channelsPage} = await gotoChannelAs(pw, user, team.name, 'off-topic');

    // # Stay offline when asked to switch to online
    await channelsPage.page.getByRole('button', {name: 'Stay "Offline"'}).click();
    await expect(channelsPage.page.getByRole('dialog')).not.toBeVisible();

    // # Run the status command and post a message
    // * The status is updated everywhere it is shown
    await verifyUserStatus(channelsPage, online);
});
