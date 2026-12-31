// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify channel mention autocomplete lists joined channels separately from channels the user has not joined.
 */
test('Channel autocomplete should have both lists populated correctly', {tag: '@channel'}, async ({pw}) => {
    const {adminClient, team, user} = await pw.initSetup();
    const own = await adminClient.createChannel(
        pw.random.channel({teamId: team.id, name: 'own-mention', displayName: 'Own Mention', type: 'O', unique: true}),
    );
    const other = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: 'other-mention',
            displayName: 'Other Mention',
            type: 'O',
            unique: true,
        }),
    );
    await adminClient.addToChannel(user.id, own.id);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();

    // # Type a channel mention
    await channelsPage.centerView.postCreate.input.fill('~');
    const suggestions = page.locator('#suggestionList');
    await expect(suggestions).toBeVisible();

    // * Joined channels and the other public channel are in their groups
    await expect(suggestions).toContainText('My Channels');
    await expect(suggestions).toContainText(own.display_name);
    await expect(suggestions).toContainText('Off-Topic');
    await expect(suggestions).toContainText('Town Square');
    await expect(suggestions).toContainText('Other Channels');
    await expect(suggestions).toContainText(other.display_name);
});

/**
 * @objective Verify joining a channel moves it into the My Channels group of the channel mention autocomplete.
 */
test(
    'Joining a channel should alter channel mention autocomplete lists accordingly',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const own = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'joined-own',
                displayName: 'Joined Own',
                type: 'O',
                unique: true,
            }),
        );
        const other = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'joined-other',
                displayName: 'Joined Other',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, own.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Type the join command and wait for the channel suggestion
        const input = channelsPage.centerView.postCreate.input;
        await channelsPage.centerView.postCreate.typeMessage(`/join ~${other.name}`);
        const joinSuggestions = page.locator('#suggestionList');
        await expect(joinSuggestions).toBeVisible();
        await expect(joinSuggestions).toContainText(other.display_name);

        // # Enter completes the mention, then Enter runs the command
        await input.press('Enter');
        await expect(input).toHaveValue(`/join ~${other.name} `);
        await input.press('Enter');
        await expect(page).toHaveURL(new RegExp(`/${team.name}/channels/${other.name}`));

        // # Open channel mentions again
        await channelsPage.centerView.postCreate.input.fill('~');
        const suggestions = page.locator('#suggestionList');
        await expect(suggestions).toBeVisible();

        // * The joined channel is now under My Channels
        await expect(suggestions).toContainText('My Channels');
        await expect(suggestions).toContainText(own.display_name);
        await expect(suggestions).toContainText(other.display_name);
        await expect(suggestions).toContainText('Off-Topic');
        await expect(suggestions).toContainText('Town Square');
    },
);

/**
 * @objective Verify being removed from a channel moves it back to the Other Channels group of the mention autocomplete.
 */
test(
    'Getting removed from a channel should alter channel mention autocomplete lists accordingly',
    {tag: '@channel'},
    async ({pw}) => {
        const {adminClient, team, user} = await pw.initSetup();
        const own = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'removed-own',
                displayName: 'Removed Own',
                type: 'O',
                unique: true,
            }),
        );
        const other = await adminClient.createChannel(
            pw.random.channel({
                teamId: team.id,
                name: 'removed-other',
                displayName: 'Removed Other',
                type: 'O',
                unique: true,
            }),
        );
        await adminClient.addToChannel(user.id, own.id);
        await adminClient.addToChannel(user.id, other.id);
        await adminClient.removeFromChannel(user.id, other.id);

        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open channel mentions
        await channelsPage.centerView.postCreate.input.fill('~');
        const suggestions = page.locator('#suggestionList');
        await expect(suggestions).toBeVisible();

        // * The removed channel is listed with channels the user has not joined
        await expect(suggestions).toContainText('My Channels');
        await expect(suggestions).toContainText(own.display_name);
        await expect(suggestions).toContainText('Off-Topic');
        await expect(suggestions).toContainText('Town Square');
        await expect(suggestions).toContainText('Other Channels');
        await expect(suggestions).toContainText(other.display_name);
    },
);
