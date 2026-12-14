// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify a group message whose members share more than one team can be converted to a private channel on a chosen team.
 */
test('GM conversion', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, user} = await pw.initSetup();
    const team1 = await adminClient.createTeam(await pw.random.team('gm-a', 'GM A', 'O', true));
    const team2 = await adminClient.createTeam(await pw.random.team('gm-b', 'GM B', 'O', true));
    const user2 = await adminClient.createUser(await pw.random.user('gm2'), '', '');
    const user3 = await adminClient.createUser(await pw.random.user('gm3'), '', '');
    for (const person of [user, user2, user3]) {
        await adminClient.addToTeam(team1.id, person.id);
        await adminClient.addToTeam(team2.id, person.id);
    }
    const gm = await adminClient.createGroupChannel([user.id, user2.id, user3.id]);
    const name = `converted-${pw.random.id()}`;

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.page.goto(`/${team1.name}/messages/${gm.name}`);
    await channelsPage.toBeVisible();

    // # Convert the group message onto the second team
    const modal = await channelsPage.openConvertGmModal();
    await modal.container.locator('.DropDown__control').click();
    await page.getByRole('option', {name: team2.display_name}).click();
    await modal.fillName(name);
    await modal.confirm();

    // * The private channel opens on that team
    await expect(page).toHaveURL(new RegExp(`/${team2.name}/channels/${name}`));
    await expect(channelsPage.sidebarLeft.item(name).locator('.icon-lock-outline')).toBeVisible();
});

/**
 * @objective Verify a group message with one common team converts without asking for a team.
 */
test('When users belong to only one common team', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, user} = await pw.initSetup();
    const onlyTeam = await adminClient.createTeam(await pw.random.team('gm-only', 'GM Only', 'O', true));
    const user2 = await adminClient.createUser(await pw.random.user('gm2'), '', '');
    const user3 = await adminClient.createUser(await pw.random.user('gm3'), '', '');
    const user4 = await adminClient.createUser(await pw.random.user('gm4'), '', '');
    for (const person of [user, user2, user3, user4]) {
        await adminClient.addToTeam(onlyTeam.id, person.id);
    }
    const gm = await adminClient.createGroupChannel([user.id, user2.id, user3.id, user4.id]);
    const name = `converted-one-${pw.random.id()}`;

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.page.goto(`/${onlyTeam.name}/messages/${gm.name}`);
    await channelsPage.toBeVisible();

    // # Convert without a team picker
    const modal = await channelsPage.openConvertGmModal();
    await expect(modal.container.getByText('Select Team')).not.toBeVisible();
    await modal.fillName(name);
    await modal.confirm();

    // * The private channel opens on the only common team
    await expect(page).toHaveURL(new RegExp(`/${onlyTeam.name}/channels/${name}`));
    await expect(channelsPage.sidebarLeft.item(name).locator('.icon-lock-outline')).toBeVisible();
});

/**
 * @objective Verify a group message cannot be converted when its members do not share a team.
 */
test('When users have no common team', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const otherTeam = await adminClient.createTeam(await pw.random.team('gm-other', 'GM Other', 'O', true));
    const user2 = await adminClient.createUser(await pw.random.user('gm2'), '', '');
    const user3 = await adminClient.createUser(await pw.random.user('gm3'), '', '');
    const outsider = await adminClient.createUser(await pw.random.user('outsider'), '', '');
    await adminClient.addToTeam(team.id, user2.id);
    await adminClient.addToTeam(team.id, user3.id);
    await adminClient.addToTeam(otherTeam.id, outsider.id);
    const gm = await adminClient.createGroupChannel([user.id, user2.id, user3.id, outsider.id]);

    const {channelsPage} = await pw.testBrowser.login(user);
    await channelsPage.page.goto(`/${team.name}/messages/${gm.name}`);

    // Members who share no team cannot post, so the composer is absent.
    await expect(channelsPage.page.getByRole('banner', {name: 'channel header region'})).toBeVisible();

    // # Try to convert the group message
    const modal = await channelsPage.openConvertGmModal();

    // * Conversion is refused because the members do not share a team
    await expect(
        modal.container.getByText('Unable to convert to a channel because group members are part of different teams'),
    ).toBeVisible();
});

/**
 * @objective Verify converting a group message through the API moves the open conversation onto the new private channel.
 */
test('websocket event should update channel category correctly when in channel', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, user, userClient} = await pw.initSetup();
    const team1 = await adminClient.createTeam(await pw.random.team('gm-ws-a', 'GM WS A', 'O', true));
    const team2 = await adminClient.createTeam(await pw.random.team('gm-ws-b', 'GM WS B', 'O', true));
    const user2 = await adminClient.createUser(await pw.random.user('gm2'), '', '');
    const user3 = await adminClient.createUser(await pw.random.user('gm3'), '', '');
    for (const person of [user, user2, user3]) {
        await adminClient.addToTeam(team1.id, person.id);
        await adminClient.addToTeam(team2.id, person.id);
    }
    const gm = await userClient.createGroupChannel([user.id, user2.id, user3.id]);
    const slug = `c-${pw.random.id()}`;

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.page.goto(`/${team1.name}/messages/${gm.name}`);
    await channelsPage.toBeVisible();

    // # Convert the group message through the API while it is open
    await userClient.convertGroupMessageToPrivateChannel(gm.id, team2.id, `Channel ${slug}`, slug);

    // * The open view follows the new private channel
    await expect(page).toHaveURL(new RegExp(`${team2.name}/channels/${slug}`));
});
