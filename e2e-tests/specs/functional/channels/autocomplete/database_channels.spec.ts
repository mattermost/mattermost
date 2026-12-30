// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, type PlaywrightExtended} from '@mattermost/playwright-lib';

import {searchForChannel, skipIfElasticsearchEnabled} from './helpers';

async function setup(pw: PlaywrightExtended) {
    const setupData = await pw.initSetup();
    await skipIfElasticsearchEnabled(setupData.adminClient);

    const {channelsPage, page} = await pw.testBrowser.login(setupData.user);
    await channelsPage.goto(setupData.team.name, 'off-topic');
    await channelsPage.toBeVisible();

    return {...setupData, channelsPage, page};
}

/**
 * @objective Verify a private channel the user does not belong to is not suggested by the channel switcher.
 */
test("private channel I don't belong to does not appear", {tag: '@autocomplete'}, async ({pw}) => {
    const {adminClient, channelsPage, team} = await setup(pw);

    // # Create a private channel without adding the user
    const channel = await adminClient.createPrivateChannel(team.id);

    // # Search for the private channel
    await searchForChannel(channelsPage, channel.name, {requireResponse: true});

    // * It does not appear
    await expect(channelsPage.findChannelsModal.getResult(channel.name)).not.toBeVisible();
});

/**
 * @objective Verify a private channel the user belongs to is suggested by the channel switcher.
 */
test('private channel I do belong to appears', {tag: '@autocomplete'}, async ({pw}) => {
    const {adminClient, channelsPage, team, user} = await setup(pw);

    // # Create a private channel and add the user
    const channel = await adminClient.createPrivateChannel(team.id);
    await adminClient.addToChannel(user.id, channel.id);

    // # Search for the private channel
    await searchForChannel(channelsPage, channel.name);

    // * The suggestion list appears with the channel
    await expect(channelsPage.findChannelsModal.getResult(channel.name)).toBeVisible();
});

/**
 * @objective Verify a channel in a team the user is not a member of is not suggested by the channel switcher.
 */
test('channel outside of team does not appear', {tag: '@autocomplete'}, async ({pw}) => {
    const {adminClient, channelsPage} = await setup(pw);

    // # As admin, create a new team the user is not a member of, with a private channel in it
    const otherTeam = await adminClient.createTeam(
        await pw.random.team('elastic-private', 'Elastic Private', 'O', true),
    );
    const channel = await adminClient.createPrivateChannel(otherTeam.id);

    // # Search for the private channel
    await searchForChannel(channelsPage, channel.name, {requireResponse: true});

    // * The channel does not appear
    await expect(channelsPage.findChannelsModal.getResult(channel.name)).not.toBeVisible();
});

test.describe('channel with', () => {
    const cases = [
        {title: 'dots appears', name: 'hello.there'},
        {title: 'dashes appears', name: 'hello-there'},
        {title: 'underscores appears', name: 'hello_there'},
        {title: 'dots, dashes, and underscores appears', name: 'he.llo-the_re'},
    ];

    for (const {title, name} of cases) {
        /**
         * @objective Verify a channel whose display name contains special characters is found by the channel switcher.
         */
        test(title, {tag: '@autocomplete'}, async ({pw}) => {
            const {adminClient, channelsPage, team, user} = await setup(pw);

            // # Create a channel with a plain display name and verify it is found
            const channel = await adminClient.createPublicChannel(team.id, 'hellothere');
            await adminClient.addToChannel(user.id, channel.id);
            await searchForChannel(channelsPage, 'hellothere');
            await expect(channelsPage.findChannelsModal.getResult(channel.name)).toBeVisible();
            await channelsPage.reload();

            // # Change the display name to one with special characters
            await adminClient.patchChannel(channel.id, {display_name: name});
            await channelsPage.reload();

            // * Searching for the new name finds the channel
            await searchForChannel(channelsPage, name);
            await expect(channelsPage.findChannelsModal.getResult(channel.name)).toBeVisible();
        });
    }
});
