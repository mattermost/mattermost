// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {setupSearchData, randomLetters, verifyAtMentionSuggestion} from './helpers';

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4076_1 Full username returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}ironman`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.ironman);
});

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4076_2 Unique partial username returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}doc`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.doctorstrange);
});

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4076_3 Partial username returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}i`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.ironman);
});

/**
 * @objective Verify searching for a user in the message input box by first name returns the expected user(s) from the database.
 */
test('MM-T4077_1 Full first name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}tony`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.ironman);
});

/**
 * @objective Verify searching for a user in the message input box by first name returns the expected user(s) from the database.
 */
test('MM-T4077_2 Unique partial first name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}wa`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.deadpool);
});

/**
 * @objective Verify searching for a user in the message input box by first name returns the expected user(s) from the database.
 */
test('MM-T4077_3 Partial first name returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}ste`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.captainamerica);
    await verifyAtMentionSuggestion(channelsPage, users.doctorstrange);
});

/**
 * @objective Verify searching for a user in the message input box by last name returns the expected user(s) from the database.
 */
test('MM-T4078_1 Full last name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}stark`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.ironman);
});

/**
 * @objective Verify searching for a user in the message input box by last name returns the expected user(s) from the database.
 */
test('MM-T4078_2 Unique partial last name returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}ban`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.hulk);
});

/**
 * @objective Verify searching for a user in the message input box by last name returns the expected user(s) from the database.
 */
test('MM-T4078_3 Partial last name returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}ba`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.hawkeye);
    await verifyAtMentionSuggestion(channelsPage, users.hulk);
});

/**
 * @objective Verify searching for a user in the message input box by nickname returns the expected user(s) from the database.
 */
test('MM-T4079_1 Full nickname returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}ronin`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.hawkeye);
});

/**
 * @objective Verify searching for a user in the message input box by nickname returns the expected user(s) from the database.
 */
test('MM-T4079_2 Unique partial nickname returns single user', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}gam`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.hulk);
});

/**
 * @objective Verify searching for a user in the message input box by nickname returns the expected user(s) from the database.
 */
test('MM-T4079_3 Partial nickname returns all users that match', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}pro`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.captainamerica);
    await verifyAtMentionSuggestion(channelsPage, users.ironman);
});

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4080_1 Username with dot', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}dot.dot`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.dot);
});

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4080_2 Username with dash', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}dash-dash`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.dash);
});

/**
 * @objective Verify searching for a user in the message input box by username returns the expected user(s) from the database.
 */
test('MM-T4080_3 Username with underscore', {tag: '@autocomplete'}, async ({pw}) => {
    const prefix = randomLetters(3);
    const {adminUser, team, users} = await setupSearchData(pw, prefix);
    const {channelsPage} = await pw.testBrowser.login(adminUser);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    // # Start an at mention in the message input box
    const {postCreate} = channelsPage.centerView;
    await postCreate.input.fill('');
    await postCreate.input.pressSequentially(`@${prefix}under_score`);

    // * The suggestion list appears with the expected user(s)
    await expect(postCreate.suggestionList).toBeVisible();
    await verifyAtMentionSuggestion(channelsPage, users.underscore);
});
