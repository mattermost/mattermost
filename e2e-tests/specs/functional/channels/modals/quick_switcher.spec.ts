// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PlaywrightExtended} from '@mattermost/playwright-lib';
import {expect, test} from '@mattermost/playwright-lib';

const userPrefix = 'az';
const gmBadge = 'G';

/**
 * Creates the test user plus three "az" users on one team, with a DM channel from the test user to each.
 */
async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    const others = [];
    for (let i = 1; i <= 3; i++) {
        const other = await pw.createNewUserProfile(adminClient, {prefix: `${userPrefix}${i}`});
        await adminClient.addToTeam(team.id, other.id);
        others.push(other);
    }
    const [first, second, third] = others;
    const {channelsPage, page} = await pw.testBrowser.login(user);

    const openSwitcher = async () => {
        await channelsPage.centerView.postCreate.input.press('ControlOrMeta+k');
        await expect(channelsPage.findChannelsModal.container).toBeVisible();
        return channelsPage.findChannelsModal;
    };

    const closeSwitcher = async () => {
        await page.keyboard.press('Escape');
        await expect(channelsPage.findChannelsModal.container).not.toBeVisible();
    };

    const goToDm = async (username: string) => {
        await channelsPage.goto(team.name, `@${username}`);
        await channelsPage.toBeVisible();
    };

    return {
        adminClient,
        userClient,
        team,
        user,
        first,
        second,
        third,
        channelsPage,
        page,
        openSwitcher,
        closeSwitcher,
        goToDm,
    };
}

/**
 * @objective Verify the quick switcher lists the most recently visited DM first.
 */
test('MM-T3447_1 Should add recent user on top of results', {tag: '@modals'}, async ({pw}) => {
    const {team, second, channelsPage, openSwitcher, closeSwitcher, goToDm} = await setup(pw);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Testing quick switcher');

    // # Go to the DM channel of the second user
    await goToDm(second.username);

    // # Open the quick switcher and search for "a"
    const switcher = await openSwitcher();
    await switcher.input.fill('a');

    // * The recently visited DM is the selected result
    await expect(switcher.selectedResult).toContainText(second.username);

    await closeSwitcher();
});

/**
 * @objective Verify the quick switcher orders results by latest interaction instead of alphabetically.
 */
test(
    'MM-T3447_2 Should add latest interacted user on top of results instead of alphabetical order',
    {tag: '@modals'},
    async ({pw}) => {
        const {second, third, channelsPage, openSwitcher, closeSwitcher, goToDm} = await setup(pw);

        // # Go to the DM channel of the third user and search for "a"
        await goToDm(third.username);
        let switcher = await openSwitcher();
        await switcher.input.fill('a');

        // * The third user is the selected result
        await expect(switcher.selectedResult).toContainText(third.username);
        await closeSwitcher();
        await channelsPage.postMessage('Testing quick switcher');

        // # Go to the DM channel of the second user and search for "a"
        await goToDm(second.username);
        switcher = await openSwitcher();
        await switcher.input.fill('a');

        // * The second user is now the selected result
        await expect(switcher.selectedResult).toContainText(second.username);
        await closeSwitcher();
    },
);

/**
 * @objective Verify the quick switcher matches interacted users on a partial match.
 */
test('MM-T3447_3 Should match interacted users even with a partial match', {tag: '@modals'}, async ({pw}) => {
    const {second, third, openSwitcher, closeSwitcher, goToDm} = await setup(pw);

    // # Interact with both users
    await goToDm(second.username);
    await goToDm(third.username);

    // # Search with the term "z2"
    let switcher = await openSwitcher();
    await switcher.input.fill('z2');

    // * The second user is the selected result
    await expect(switcher.selectedResult).toContainText(second.username);
    await closeSwitcher();

    // # Search with the term "z3"
    switcher = await openSwitcher();
    await switcher.input.fill('z3');

    // * The third user is the selected result
    await expect(switcher.selectedResult).toContainText(third.username);
    await closeSwitcher();
});

/**
 * @objective Verify a GM no longer matches in the quick switcher once it is removed from the sidebar.
 */
test('MM-T3447_4 Should not match GM if it is removed from LHS', {tag: '@modals'}, async ({pw}) => {
    const {adminClient, team, user, first, second, third, channelsPage, openSwitcher, closeSwitcher, goToDm} =
        await setup(pw);
    const gm = await adminClient.createGroupChannel([user.id, first.id, second.id]);

    // # Visit the group message and post in it
    await channelsPage.gotoMessage(team.name, gm.name);
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('Hello to GM');

    // # Search with the prefix
    let switcher = await openSwitcher();
    await switcher.input.fill(userPrefix);

    // * The GM is listed while it is in the sidebar
    await expect(switcher.container).toContainText(gmBadge + userPrefix);
    await closeSwitcher();

    // # Close the group message
    await channelsPage.sidebarLeft.closeConversationAndWait(gm.name);

    // # Go to the DM channel of the third user and post
    await goToDm(third.username);
    await channelsPage.postMessage('Hello to DM');

    // # Search with the prefix again
    switcher = await openSwitcher();
    await switcher.input.fill(userPrefix);

    // * The third user is the selected result and the GM is gone
    await expect(switcher.selectedResult).toContainText(third.username);
    await expect(switcher.container).not.toContainText(gmBadge + userPrefix);
});

/**
 * @objective Verify a GM matches the quick switcher even when the search term contains a space.
 */
test('MM-T3447_5 Should match GM even with space in search term', {tag: '@modals'}, async ({pw}) => {
    const {adminClient, team, user, first, third, channelsPage, openSwitcher} = await setup(pw);
    const gm = await adminClient.createGroupChannel([user.id, first.id, third.id]);

    // # Visit the group message
    await channelsPage.gotoMessage(team.name, gm.name);
    await channelsPage.toBeVisible();

    // # Search with the test user's username and "az3"
    const switcher = await openSwitcher();
    await switcher.input.fill(`${user.username} az3`);

    // * The GM is the selected result
    await expect(switcher.selectedResult).toContainText(gmBadge + userPrefix);
});
