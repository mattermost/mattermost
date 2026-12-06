// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {chooseChannelTypeFilter} from './support';

/**
 * @objective Verify public channels stay listed in Browse Channels while scrolling, and that a user who has
 * already joined all of them sees the empty public-channels message.
 */
test('MM-T1664 Channels do not disappear from Browse Channels modal', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const other = await adminClient.createUser(await pw.random.user('browser'), '', '');
    await adminClient.addToTeam(team.id, other.id);

    const channels = [];
    for (let i = 0; i < 30; i++) {
        const suffix = String(i).padStart(2, '0');
        channels.push(
            adminClient.createChannel(
                pw.random.channel({
                    teamId: team.id,
                    name: `public-${suffix}`,
                    displayName: `Public ${suffix}`,
                    type: 'O',
                    unique: true,
                }),
            ),
        );
    }
    const created = await Promise.all(channels);
    for (const channel of created) {
        await adminClient.addToChannel(user.id, channel.id);
    }

    // # The user who has not joined the new channels opens the public filter with Hide Joined on
    const otherSession = await pw.testBrowser.login(other);
    await otherSession.channelsPage.goto(team.name, 'town-square');
    await otherSession.channelsPage.toBeVisible();
    let modal = await otherSession.channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(otherSession.channelsPage, 'Public channels');
    if (!(await modal.hideJoinedCheckbox.isChecked())) {
        await modal.hideJoinedCheckbox.click();
    }

    const rows = modal.results.locator('.more-modal__row');

    // * Every unjoined public channel is listed
    await expect(rows).toHaveCount(30);
    await expect(modal.container.getByText('No public channels')).not.toBeVisible();

    // # Scroll through the list
    await rows.nth(15).scrollIntoViewIfNeeded();
    await expect(modal.container.getByText('No public channels')).not.toBeVisible();
    await rows.last().scrollIntoViewIfNeeded();
    await expect(modal.container.getByText('No public channels')).not.toBeVisible();
    await rows.first().scrollIntoViewIfNeeded();

    // * Scrolling does not replace the list with the empty message
    await expect(rows).toHaveCount(30);
    await expect(modal.container.getByText('No public channels')).not.toBeVisible();

    // # The member of every new channel opens the same filter
    const memberSession = await pw.testBrowser.login(user);
    await memberSession.channelsPage.goto(team.name, 'town-square');
    await memberSession.channelsPage.toBeVisible();
    modal = await memberSession.channelsPage.openBrowseChannelsModal();
    await chooseChannelTypeFilter(memberSession.channelsPage, 'Public channels');
    if (!(await modal.hideJoinedCheckbox.isChecked())) {
        await modal.hideJoinedCheckbox.click();
    }

    // * There are no public channels left to join
    await expect(modal.container.getByText('No public channels')).toBeVisible();
});
