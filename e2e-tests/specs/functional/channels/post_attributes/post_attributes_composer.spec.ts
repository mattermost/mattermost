// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, optionId} from '@mattermost/playwright-lib';

import {
    chooseOption,
    composerChip,
    composerChips,
    composerInput,
    composerRemove,
    composerRest,
    composerTrigger,
    createField,
    deleteFields,
    fieldName,
    openAttributesPicker,
    pickerItem,
    purgeFields,
    sentValues,
    stageField,
    waitForCreatePost,
    skipIfNoPostAttributesLicense,
} from './support';
import {CHIPS, OPTION_CHIP, TEXT_CHIP, USER_CHIP, MULTIUSER_CHIP, postWithMessage} from './composer_helpers';

/**
 * @objective Verify a select attribute can be picked, given a value and sent: the request
 * carries exactly that field and option, the chip is on the new post without a reload and
 * the composer has no chips left.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('picks, sets and sends a select attribute', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        // # Provision a when_set select field
        const level = await createField(adminClient, fieldName('level', suffix), {
            options: ['Low', 'High'],
            visibility: 'when_set',
        });
        created.push(level);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;

        // # Pick the field from the `+`
        await stageField(page, composer.container, level);

        // * Verify its value menu opened by itself, and choose an option
        await expect(page.getByRole('menuitemradio', {name: 'High', exact: true})).toBeVisible();
        await chooseOption(page, 'High');
        await expect(composerTrigger(composer.container, level)).toContainText('High');

        // # Send, watching the request
        const message = `select ${suffix}`;
        await composer.writeMessage(message);
        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify the request carries exactly this field and option, and nothing else
        expect(sentValues(await request)).toEqual([{field_id: level.id, value: optionId(level, 'High')}]);

        // * Verify the chip is on the new post and the composer has none left
        const sent = postWithMessage(channelsPage.centerView.container, message);
        await expect(sent.getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText('High');
        await expect(composerChips(composer.container)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify every value control the composer offers can be filled in and sent, and
 * that each value reaches the sent post through its own renderer.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('fills in and sends every kind of value control', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        // # Provision one field of each type, and two people for the user pickers
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'user'});
        const colours = await createField(adminClient, fieldName('colours', suffix), {
            type: 'multiselect',
            options: ['Red', 'Green', 'Blue'],
        });
        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
        const rank = await createField(adminClient, fieldName('rank', suffix), {
            type: 'rank',
            options: ['First', 'Second'],
        });
        created.push(note, owner, colours, reviewers, rank);

        const alice = await adminClient.createUser(await pw.random.user('alice'), '', '');
        const bob = await adminClient.createUser(await pw.random.user('bob'), '', '');
        await adminClient.addToTeam(team.id, alice.id);
        await adminClient.addToTeam(team.id, bob.id);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;
        const centre = channelsPage.centerView.container;

        // Sends the staged chips with a message and returns what the request carried.
        const send = async (message: string) => {
            await composer.writeMessage(message);
            const request = waitForCreatePost(page);
            await composer.sendMessage();
            return sentValues(await request);
        };

        // # Text: picking focuses the input, Enter commits and it rests as a chip
        await stageField(page, scope, note);
        await expect(composerInput(scope, note)).toBeFocused();
        await composerInput(scope, note).fill('Q3 planning');
        await composerInput(scope, note).press('Enter');
        await expect(composerRest(scope, note).getByTestId(TEXT_CHIP)).toHaveText('Q3 planning');

        // # Click the resting chip to reopen it
        await composerRest(scope, note).click();

        // * Verify the input is back with the committed value
        await expect(composerInput(scope, note)).toHaveValue('Q3 planning');

        let sentFor = await send(`text ${suffix}`);

        // * Verify the text value was sent and renders as a text chip on the post
        expect(sentFor).toEqual([{field_id: note.id, value: 'Q3 planning'}]);
        await expect(postWithMessage(centre, `text ${suffix}`).getByTestId(CHIPS).getByTestId(TEXT_CHIP)).toHaveText(
            'Q3 planning',
        );

        // # User: picking opens the picker; choose someone
        await stageField(page, scope, owner);
        await expect(composerChip(scope, owner).locator('input')).toBeFocused();
        await composerChip(scope, owner).locator('input').fill(alice.username);
        await page.getByRole('option', {name: new RegExp(alice.username)}).click();

        // # Leave the picker, so the chip comes to rest
        await composer.input.click();

        // * Verify the resting chip shows the person with an avatar
        const ownerChip = composerRest(scope, owner).getByTestId(USER_CHIP);
        await expect(ownerChip).toContainText(alice.username);
        await expect(ownerChip.locator('img')).toBeVisible();

        sentFor = await send(`user ${suffix}`);

        // * Verify the user id was sent and the post shows the user chip
        expect(sentFor).toEqual([{field_id: owner.id, value: alice.id}]);
        await expect(postWithMessage(centre, `user ${suffix}`).getByTestId(CHIPS).getByTestId(USER_CHIP)).toContainText(
            alice.username,
        );

        // # Multiselect: tick several options, which keeps the menu open
        await stageField(page, scope, colours);
        await chooseOption(page, 'Red', {multi: true});
        await chooseOption(page, 'Blue', {multi: true});
        await page.keyboard.press('Escape');

        // * Verify one chip in the staged trigger, with the ticked options joined
        await expect(composerTrigger(scope, colours).getByTestId(OPTION_CHIP)).toHaveText('Red, Blue');

        sentFor = await send(`multi ${suffix}`);

        // * Verify both option ids were sent and the post has one chip with both options
        expect(sentFor).toEqual([{field_id: colours.id, value: [optionId(colours, 'Red'), optionId(colours, 'Blue')]}]);
        await expect(postWithMessage(centre, `multi ${suffix}`).getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText(
            'Red, Blue',
        );

        // # Multiuser: pick two people
        await stageField(page, scope, reviewers);
        const reviewersInput = composerChip(scope, reviewers).locator('input');
        await reviewersInput.fill(alice.username);
        await page.getByRole('option', {name: new RegExp(alice.username)}).click();
        await reviewersInput.fill(bob.username);
        await page.getByRole('option', {name: new RegExp(bob.username)}).click();
        await composer.input.click();

        sentFor = await send(`multiuser ${suffix}`);

        // * Verify both ids were sent and the post has one chip for the two people
        expect(sentFor).toEqual([{field_id: reviewers.id, value: [alice.id, bob.id]}]);
        const reviewersChip = postWithMessage(centre, `multiuser ${suffix}`)
            .getByTestId(CHIPS)
            .getByTestId(MULTIUSER_CHIP);
        await expect(reviewersChip).toHaveCount(1);
        await expect(reviewersChip).toContainText(alice.username);
        await expect(reviewersChip).toContainText('+ 1 more');

        // # Rank: pick an option
        await stageField(page, scope, rank);
        await chooseOption(page, 'Second');

        sentFor = await send(`rank ${suffix}`);

        // * Verify the option id was sent and the post shows it
        expect(sentFor).toEqual([{field_id: rank.id, value: optionId(rank, 'Second')}]);
        await expect(postWithMessage(centre, `rank ${suffix}`).getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText(
            'Second',
        );
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the staged row is managed in the order the user picked: chips keep that
 * order before the inline add control, a staged value can be changed, a field whose menu is
 * closed without a value is un-staged and offered again, and a chip's tooltip is its field name.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('keeps staged chips in the order picked and lets them be changed', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        // # Three text fields whose sort order is the reverse of the order they will be picked in
        const first = await createField(adminClient, fieldName('first', suffix), {type: 'text', sortOrder: 1});
        const second = await createField(adminClient, fieldName('second', suffix), {type: 'text', sortOrder: 2});
        const third = await createField(adminClient, fieldName('third', suffix), {type: 'text', sortOrder: 3});
        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        created.push(first, second, third, level);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Pick them third, first, second, giving each a value: a text chip left empty is
        // un-staged when its input loses focus
        for (const field of [third, first, second]) {
            await stageField(page, scope, field);
            await composerInput(scope, field).fill(`value of ${field.name}`);
            await composerInput(scope, field).press('Enter');
        }

        // * Verify the chips are in the order picked, each before the inline add control
        const row = composerChips(scope);
        await expect(row.locator('[data-testid^="post-attribute-chip-"]')).toHaveCount(3);
        const order = await row.locator('[data-testid^="post-attribute-chip-"]').evaluateAll((chips) => {
            return chips.map((chip) => chip.getAttribute('data-testid'));
        });
        expect(order).toEqual([third, first, second].map((field) => `post-attribute-chip-${field.name}`));

        const addFollowsEveryChip = await row.evaluate((element) => {
            const add = element.querySelector('[data-testid="post-attributes-add"]');
            const chips = Array.from(element.querySelectorAll('[data-testid^="post-attribute-chip-"]'));
            return (
                Boolean(add) &&
                chips.every((chip) => chip.compareDocumentPosition(add!) & Node.DOCUMENT_POSITION_FOLLOWING)
            );
        });
        expect(addFollowsEveryChip).toBe(true);

        // # Remove the three text chips, and stage a select field to change its value
        for (const field of [third, first, second]) {
            await composerRemove(scope, field).click();
        }
        await stageField(page, scope, level);
        await chooseOption(page, 'Low');
        await expect(composerTrigger(scope, level)).toContainText('Low');

        // # Reopen the staged value's menu and pick another
        await composerTrigger(scope, level).click();
        await chooseOption(page, 'High');

        // * Verify the chip shows the new value
        await expect(composerTrigger(scope, level)).toContainText('High');
        await expect(composerTrigger(scope, level)).not.toContainText('Low');

        // # Hover the chip
        await composerTrigger(scope, level).hover();

        // * Verify the field's name is its tooltip
        await expect(page.getByRole('tooltip', {name: level.name})).toBeVisible();

        // # Remove it, then pick the field again and close its menu with Escape without choosing
        await composerRemove(scope, level).click();
        await stageField(page, scope, level);
        await expect(page.getByRole('menuitemradio', {name: 'Low', exact: true})).toBeVisible();
        await page.keyboard.press('Escape');

        // * Verify the chip went away and the field is offered again
        await expect(composerChip(scope, level)).toHaveCount(0);
        await openAttributesPicker(scope);
        await expect(pickerItem(page, level)).toBeVisible();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the × on a staged chip, by pointer and by keyboard, removes the chip and
 * offers its field again (an always-visible field included), and that a removed value is not sent.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('removes a staged chip and does not send its value', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const kept = await createField(adminClient, fieldName('kept', suffix), {type: 'text'});
        const dropped = await createField(adminClient, fieldName('dropped', suffix), {type: 'text'});
        const always = await createField(adminClient, fieldName('always', suffix), {
            options: ['Yes', 'No'],
            visibility: 'always',
        });
        created.push(kept, dropped, always);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage an always-visible field with a value and remove it with the pointer
        await stageField(page, scope, always);
        await chooseOption(page, 'Yes');
        await composerRemove(scope, always).click();

        // * Verify the chip is gone and the field is offered again
        await expect(composerChip(scope, always)).toHaveCount(0);
        await openAttributesPicker(scope);
        await expect(pickerItem(page, always)).toBeVisible();
        await page.keyboard.press('Escape');

        // # Stage two text fields with values
        await stageField(page, scope, kept);
        await composerInput(scope, kept).fill('keep me');
        await composerInput(scope, kept).press('Enter');
        await stageField(page, scope, dropped);
        await composerInput(scope, dropped).fill('drop me');
        await composerInput(scope, dropped).press('Enter');

        // # Tab from the resting chip to its chip's × (it has one now that it has a value) and press Enter
        await composerRest(scope, dropped).focus();
        await page.keyboard.press('Tab');
        await expect(composerRemove(scope, dropped)).toBeFocused();
        await page.keyboard.press('Enter');

        // * Verify the chip is gone and its field is offered again
        await expect(composerChip(scope, dropped)).toHaveCount(0);
        await openAttributesPicker(scope);
        await expect(pickerItem(page, dropped)).toBeVisible();
        await page.keyboard.press('Escape');

        // # Send
        await composer.writeMessage(`removed ${suffix}`);
        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify only the kept value is in the request
        expect(sentValues(await request)).toEqual([{field_id: kept.id, value: 'keep me'}]);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the picker offers only the fields the user can set, searches once there
 * are five or more, and leaves always-visible fields unstaged until picked.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'offers only the fields the user may set, with a search box from five',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            // # Fields a member may set, may not, and nobody may; five settable ones put the
            // picker over its search threshold wherever other fields exist
            const alpha = await createField(adminClient, fieldName('alpha', suffix), {type: 'text'});
            const beta = await createField(adminClient, fieldName('beta', suffix), {type: 'text'});
            const gamma = await createField(adminClient, fieldName('gamma', suffix), {type: 'text'});
            const delta = await createField(adminClient, fieldName('delta', suffix), {type: 'text'});
            const always = await createField(adminClient, fieldName('always', suffix), {
                options: ['Yes'],
                visibility: 'always',
            });
            const adminsOnly = await createField(adminClient, fieldName('adminsonly', suffix), {
                type: 'text',
                permissionValues: 'sysadmin',
            });
            const nobody = await createField(adminClient, fieldName('nobody', suffix), {
                type: 'text',
                permissionValues: 'none',
            });
            created.push(alpha, beta, gamma, delta, always, adminsOnly, nobody);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const scope = channelsPage.centerView.postCreate.container;

            // * Verify nothing is staged on its own, the always-visible field included
            await expect(composerChips(scope)).toHaveCount(0);

            // # Open the picker
            await openAttributesPicker(scope);

            // * Verify the settable fields are offered, the always-visible one among them, and the
            // fields a member may not set, and the one nobody may, are not
            for (const field of [alpha, beta, gamma, delta, always]) {
                await expect(pickerItem(page, field)).toBeVisible();
            }
            await expect(pickerItem(page, adminsOnly)).toHaveCount(0);
            await expect(pickerItem(page, nobody)).toHaveCount(0);

            // * Verify the search box has focus
            const search = page.getByTestId('post-attributes-composer-add-search');
            await expect(search).toBeFocused();

            // # Search by name, in capitals to show the match ignores case
            await search.fill(`ALPHA_${suffix}`.toUpperCase());

            // * Verify only the matching field is left
            await expect(pickerItem(page, alpha)).toBeVisible();
            await expect(pickerItem(page, beta)).toHaveCount(0);

            // # Search for something every one of the suite's fields matches, then press ArrowDown
            await search.fill(`_${suffix}`);
            await expect(pickerItem(page, beta)).toBeVisible();
            await search.press('ArrowDown');

            // * Verify focus moved into the list
            await expect(page.getByRole('menuitem').first()).toBeFocused();
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

test.describe('in mobile view', () => {
    // Narrow enough for mobile view, where the picker opens as a modal rather than a
    // popover
    test.use({viewport: {width: 400, height: 1024}});

    /**
     * @objective Verify the picker's search works in mobile view: the box shows what is
     * typed, the list follows it, a filtered field can be picked, and the next opening
     * starts from an empty search.
     *
     * @precondition The PostAttributes feature flag is enabled.
     */
    test('searches the field picker in mobile view', {tag: '@post_attributes'}, async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            // # Six settable fields, so the picker keeps its search box with one staged
            const alpha = await createField(adminClient, fieldName('alpha', suffix), {type: 'text'});
            const beta = await createField(adminClient, fieldName('beta', suffix), {type: 'text'});
            const gamma = await createField(adminClient, fieldName('gamma', suffix), {type: 'text'});
            const delta = await createField(adminClient, fieldName('delta', suffix), {type: 'text'});
            const epsilon = await createField(adminClient, fieldName('epsilon', suffix), {type: 'text'});
            const zeta = await createField(adminClient, fieldName('zeta', suffix), {type: 'text'});
            created.push(alpha, beta, gamma, delta, epsilon, zeta);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const scope = channelsPage.centerView.postCreate.container;
            const search = page.getByTestId('post-attributes-composer-add-search');

            // # Open the picker
            await openAttributesPicker(scope);
            await expect(search).toBeVisible();

            // # Tap the search box and type one field's name, key by key as a user would: the
            // modal's list must neither close on the tap nor take the letters
            await search.click();
            await search.pressSequentially(`alpha_${suffix}`);

            // * Verify the box shows the search and only the matching field is left
            await expect(search).toHaveValue(`alpha_${suffix}`);
            await expect(pickerItem(page, alpha)).toBeVisible();
            for (const field of [beta, gamma, delta, epsilon, zeta]) {
                await expect(pickerItem(page, field)).toHaveCount(0);
            }

            // # Search for something no field matches
            await search.fill(`nothing_${suffix}`);

            // * Verify the list says so
            await expect(page.getByTestId('post-attributes-composer-add-no-results')).toBeVisible();

            // # Search again and pick the field the search found
            await search.fill(`gamma_${suffix}`);
            await pickerItem(page, gamma).click();

            // * Verify the field is staged
            await expect(composerChip(scope, gamma)).toBeVisible();

            // # Open the picker again
            await openAttributesPicker(scope);

            // * Verify the search starts empty, with every field not yet staged offered
            await expect(search).toHaveValue('');
            for (const field of [alpha, beta, delta, epsilon, zeta]) {
                await expect(pickerItem(page, field)).toBeVisible();
            }
        } finally {
            await deleteFields(adminClient, created);
        }
    });
});
