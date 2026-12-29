// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {setupSearchData, randomLetters} from './helpers';

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4071_1 Full username returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}ironman`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.ironman.username)).toHaveText(
        `${users.ironman.first_name} ${users.ironman.last_name} (${users.ironman.nickname})@${users.ironman.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4071_2 Unique partial username returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}doc`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.doctorstrange.username)).toHaveText(
        `${users.doctorstrange.first_name} ${users.doctorstrange.last_name} (${users.doctorstrange.nickname})@${users.doctorstrange.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4071_3 Partial username returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}i`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.ironman.username)).toHaveText(
        `${users.ironman.first_name} ${users.ironman.last_name} (${users.ironman.nickname})@${users.ironman.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by first name returns the expected user(s) from the database.
 */
test('MM-T4072_1 Full first name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}tony`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.ironman.username)).toHaveText(
        `${users.ironman.first_name} ${users.ironman.last_name} (${users.ironman.nickname})@${users.ironman.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by first name returns the expected user(s) from the database.
 */
test('MM-T4072_2 Unique partial first name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}wa`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.deadpool.username)).toHaveText(
        `${users.deadpool.first_name} ${users.deadpool.last_name} (${users.deadpool.nickname})@${users.deadpool.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by first name returns the expected user(s) from the database.
 */
test('MM-T4072_3 Partial first name returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}ste`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.captainamerica.username)).toHaveText(
        `${users.captainamerica.first_name} ${users.captainamerica.last_name} (${users.captainamerica.nickname})@${users.captainamerica.username}`,
    );
    await expect(channelsPage.findChannelsModal.getResult(users.doctorstrange.username)).toHaveText(
        `${users.doctorstrange.first_name} ${users.doctorstrange.last_name} (${users.doctorstrange.nickname})@${users.doctorstrange.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by last name returns the expected user(s) from the database.
 */
test('MM-T4073_1 Full last name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}stark`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.ironman.username)).toHaveText(
        `${users.ironman.first_name} ${users.ironman.last_name} (${users.ironman.nickname})@${users.ironman.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by last name returns the expected user(s) from the database.
 */
test('MM-T4073_2 Unique partial last name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}ban`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.hulk.username)).toHaveText(
        `${users.hulk.first_name} ${users.hulk.last_name} (${users.hulk.nickname})@${users.hulk.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by last name returns the expected user(s) from the database.
 */
test('MM-T4073_3 Partial last name returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}ba`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.hawkeye.username)).toHaveText(
        `${users.hawkeye.first_name} ${users.hawkeye.last_name} (${users.hawkeye.nickname})@${users.hawkeye.username}`,
    );
    await expect(channelsPage.findChannelsModal.getResult(users.hulk.username)).toHaveText(
        `${users.hulk.first_name} ${users.hulk.last_name} (${users.hulk.nickname})@${users.hulk.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by nickname returns the expected user(s) from the database.
 */
test('MM-T4074_1 Full nickname returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}ronin`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.hawkeye.username)).toHaveText(
        `${users.hawkeye.first_name} ${users.hawkeye.last_name} (${users.hawkeye.nickname})@${users.hawkeye.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by nickname returns the expected user(s) from the database.
 */
test('MM-T4074_2 Unique partial nickname returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}gam`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.hulk.username)).toHaveText(
        `${users.hulk.first_name} ${users.hulk.last_name} (${users.hulk.nickname})@${users.hulk.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by nickname returns the expected user(s) from the database.
 */
test('MM-T4074_3 Partial nickname returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}pro`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.captainamerica.username)).toHaveText(
        `${users.captainamerica.first_name} ${users.captainamerica.last_name} (${users.captainamerica.nickname})@${users.captainamerica.username}`,
    );
    await expect(channelsPage.findChannelsModal.getResult(users.ironman.username)).toHaveText(
        `${users.ironman.first_name} ${users.ironman.last_name} (${users.ironman.nickname})@${users.ironman.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4075_1 Username with dot', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}dot.dot`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.dot.username)).toHaveText(
        `${users.dot.first_name} ${users.dot.last_name} (${users.dot.nickname})@${users.dot.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4075_2 Username dash', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}dash-dash`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.dash.username)).toHaveText(
        `${users.dash.first_name} ${users.dash.last_name} (${users.dash.nickname})@${users.dash.username}`,
    );
});

/**
 * @objective Verify searching for a user in the channel switcher by username returns the expected user(s) from the database.
 */
test('MM-T4075_3 Username with underscore', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage, page} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Open the quick channel switcher and start an at mention
    await page.keyboard.press('ControlOrMeta+k');
    await channelsPage.findChannelsModal.toBeVisible();
    await channelsPage.findChannelsModal.input.fill(`@${prefix}under_score`);

    // * The expected user(s) appear
    await expect(channelsPage.findChannelsModal.getResult(users.underscore.username)).toHaveText(
        `${users.underscore.first_name} ${users.underscore.last_name} (${users.underscore.nickname})@${users.underscore.username}`,
    );
});
