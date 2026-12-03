// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Response} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test} from '@mattermost/playwright-lib';

import {
    GROUP,
    OBJECT_TYPE,
    activeSystemFields,
    chooseOption,
    composerChip,
    composerChips,
    composerInlineAdd,
    composerInput,
    composerPlus,
    composerRemove,
    composerRest,
    composerTrigger,
    createField,
    deleteFields,
    dropFieldUpdates,
    fieldName,
    modalTrigger,
    openModalFromPostMenu,
    optionId,
    patchFieldAttrs,
    pickerItem,
    purgeFields,
    sentValues,
    setPostValues,
    stageField,
    waitForCreatePost,
    skipIfNoPostAttributesLicense,
} from './support';

const CHIPS = 'post-attributes-chips';
const OPTION_CHIP = 'select-property';
const TEXT_CHIP = 'text-property';
const USER_CHIP = 'user-property';
const MULTIUSER_CHIP = 'multiuser-property';

// A post in the centre column, found by its message so a reply or an unrelated post
// never matches.
function postWithMessage(scope: Locator, message: string) {
    return scope.getByTestId('postView').filter({hasText: message});
}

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
        await composerPlus(scope).click();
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
        await composerPlus(scope).click();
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
        await composerPlus(scope).click();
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
 * @objective Verify a text chip stops at the server's 64-byte limit and flags a value its
 * value type rejects inline, staying open until it is fixed, so the post the user sends is
 * not refused over either.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('limits and validates a text attribute before sending it', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        // # A plain text field and an email text field
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 1});
        created.push(note);
        const contact = await patchFieldAttrs(
            adminClient,
            await createField(adminClient, fieldName('contact', suffix), {type: 'text', sortOrder: 2}),
            {value_type: 'email'},
        );
        created.push(contact);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Type 70 characters into the plain field
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('a'.repeat(70));

        // * Verify the input stops at 64
        await expect(composerInput(scope, note)).toHaveValue('a'.repeat(64));
        await composerInput(scope, note).press('Enter');
        await expect(composerRest(scope, note)).toBeVisible();

        // # Type a value that is not an email address into the email field and leave it
        await stageField(page, scope, contact);
        await composerInput(scope, contact).fill('not-an-email');
        await composerInput(scope, contact).press('Enter');
        await composer.input.click();

        // * Verify the chip stays open on its value, with an inline error
        const inlineError = scope.getByTestId(`post-attribute-input-error-${contact.name}`);
        await expect(inlineError).toHaveText('Enter a valid email address');
        await expect(composerInput(scope, contact)).toHaveValue('not-an-email');
        await expect(composerInput(scope, contact)).toHaveAttribute('aria-invalid', 'true');

        // # Correct it
        await composerInput(scope, contact).fill('foo@bar.com');
        await composerInput(scope, contact).press('Enter');

        // * Verify the error is gone and the chip rests on the value
        await expect(inlineError).toHaveCount(0);
        await expect(composerRest(scope, contact)).toBeVisible();

        // # Send
        const message = `limits ${suffix}`;
        await composer.writeMessage(message);
        const answer = page.waitForResponse(
            (candidate) =>
                candidate.request().method() === 'POST' && new URL(candidate.url()).pathname.endsWith('/api/v4/posts'),
        );
        await composer.sendMessage();

        // * Verify both values went out, the server accepted them, and the post shows their chips
        const response = await answer;
        expect(sentValues(response.request())).toEqual([
            {field_id: note.id, value: 'a'.repeat(64)},
            {field_id: contact.id, value: 'foo@bar.com'},
        ]);
        expect(response.status()).toBe(201);
        const sent = postWithMessage(channelsPage.centerView.container, message);
        await expect(sent.getByTestId(CHIPS).getByTestId(TEXT_CHIP)).toHaveText(['a'.repeat(64), 'foo@bar.com']);
        await expect(composerChips(scope)).toHaveCount(0);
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
            await composerPlus(scope).click();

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
            await composerPlus(scope).click();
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
            await composerPlus(scope).click();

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

/**
 * @objective Verify neither add control is shown once every settable field is staged.
 *
 * @precondition The PostAttributes feature flag is enabled, and no other system-scoped
 * post attribute field exists on the server: a field this spec did not create would
 * stay unstaged, so the case can only be proven on a clean server.
 */
test('hides both add controls when every settable field is staged', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const others = await activeSystemFields(adminClient);
        test.skip(others.length > 0, `${others.length} other post attribute fields exist on the server`);

        const one = await createField(adminClient, fieldName('one', suffix), {type: 'text'});
        const two = await createField(adminClient, fieldName('two', suffix), {type: 'text'});
        created.push(one, two);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Stage the first field and give it a value, as an empty text chip is un-staged
        // when focus leaves it: one is still left to offer
        await stageField(page, scope, one);
        await composerInput(scope, one).fill('first');
        await composerInput(scope, one).press('Enter');

        // * Verify both add controls are there
        await expect(composerPlus(scope)).toBeVisible();
        await expect(composerInlineAdd(scope)).toBeVisible();

        // # Stage the second, which is the last
        await stageField(page, scope, two);

        // * Verify neither add control is shown, with both chips still staged
        await expect(composerChip(scope, one)).toBeVisible();
        await expect(composerChip(scope, two)).toBeVisible();
        await expect(composerPlus(scope)).toHaveCount(0);
        await expect(composerInlineAdd(scope)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify staged values are discarded on a channel or thread switch, and that the
 * centre and thread composers stage independently.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'drops staged values on a channel or thread switch and keeps composers apart',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];
        const config = await adminClient.getConfig();
        const collapsedThreads = config.ServiceSettings.CollapsedThreads;

        try {
            await purgeFields(adminClient);

            // # Keep replies in the centre, so threads are opened from there
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

            const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
            const other = await createField(adminClient, fieldName('other', suffix), {type: 'text'});
            created.push(note, other);

            const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
            const firstRoot = await userClient.createTestPost({
                channel_id: townSquare.id,
                message: `first root ${suffix}`,
            });
            const secondRoot = await userClient.createTestPost({
                channel_id: townSquare.id,
                message: `second root ${suffix}`,
            });

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const centre = channelsPage.centerView.postCreate.container;
            const thread = channelsPage.sidebarRight.postCreate.container;

            // # Stage a value in the centre, then change channel and come back
            await stageField(page, centre, note);
            await composerInput(centre, note).fill('staged');
            await composerInput(centre, note).press('Enter');
            await expect(composerRest(centre, note).getByTestId(TEXT_CHIP)).toHaveText('staged');
            await channelsPage.sidebarLeft.goToItem('off-topic');
            await expect(page).toHaveURL(/off-topic/);

            // * Verify the composer is empty in the other channel
            await expect(composerChips(channelsPage.centerView.postCreate.container)).toHaveCount(0);

            await channelsPage.sidebarLeft.goToItem('town-square');
            await expect(page).toHaveURL(/town-square/);

            // * Verify it is still empty when back
            await expect(composerChips(centre)).toHaveCount(0);

            // # Open the first thread and stage a value in its composer
            const first = await channelsPage.centerView.getPostById(firstRoot.id);
            await first.openAThread();
            await channelsPage.sidebarRight.toBeVisible();
            await stageField(page, thread, note);
            await composerInput(thread, note).fill('in thread');
            await composerInput(thread, note).press('Enter');

            // * Verify the centre composer is left alone
            await expect(composerChip(thread, note)).toBeVisible();
            await expect(composerChips(centre)).toHaveCount(0);

            // # Stage in the centre too, with a value so the chip stays when focus leaves it
            await stageField(page, centre, other);
            await composerInput(centre, other).fill('in centre');
            await composerInput(centre, other).press('Enter');

            // * Verify the thread composer still holds only its own
            await expect(composerChip(centre, other)).toBeVisible();
            await expect(composerChip(thread, other)).toHaveCount(0);
            await expect(composerChip(thread, note)).toBeVisible();

            // # Open the second thread
            const second = await channelsPage.centerView.getPostById(secondRoot.id);
            await second.openAThread();

            // * Verify the thread composer is empty, and the centre one kept its chip
            await expect(composerChips(thread)).toHaveCount(0);
            await expect(composerChip(centre, other)).toBeVisible();
        } finally {
            await deleteFields(adminClient, created);
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
        }
    },
);

/**
 * @objective Verify a reply composed in the thread sidebar carries its staged values, and
 * its chips render in the sidebar and in the centre column.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('sends a reply with attributes', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const collapsedThreads = (await adminClient.getConfig()).ServiceSettings.CollapsedThreads;

    try {
        await purgeFields(adminClient);

        // # Keep replies in the centre
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createTestPost({channel_id: townSquare.id, message: `root ${suffix}`});

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // # Open the thread, stage a value in its composer and send a reply
        const rootOnScreen = await channelsPage.centerView.getPostById(root.id);
        await rootOnScreen.openAThread();
        await channelsPage.sidebarRight.toBeVisible();

        const reply = channelsPage.sidebarRight.postCreate;
        await stageField(page, reply.container, note);
        await composerInput(reply.container, note).fill('on the reply');
        await composerInput(reply.container, note).press('Enter');

        await reply.writeMessage(`reply ${suffix}`);
        const request = waitForCreatePost(page);
        await reply.sendMessage();

        // * Verify the values rode on the reply, which is part of the root's thread
        const body = (await request).postDataJSON();
        expect(body.root_id).toBe(root.id);
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'on the reply'}]);

        // * Verify the chip renders in the thread sidebar and in the centre column
        await expect(
            channelsPage.sidebarRight.container
                .getByTestId('rhsPostView')
                .filter({hasText: `reply ${suffix}`})
                .getByTestId(CHIPS)
                .getByTestId(TEXT_CHIP),
        ).toHaveText('on the reply');
        await expect(
            postWithMessage(channelsPage.centerView.container, `reply ${suffix}`)
                .getByTestId(CHIPS)
                .getByTestId(TEXT_CHIP),
        ).toHaveText('on the reply');
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
    }
});

/**
 * @objective Verify an emoji reaction sent with values staged reacts to the last post,
 * creates no post, and leaves the staged chips in place.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('keeps staged values when a message becomes a reaction', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        created.push(level);

        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const last = await userClient.createTestPost({channel_id: townSquare.id, message: `last ${suffix}`});

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;

        // # Stage a value
        await stageField(page, composer.container, level);
        await chooseOption(page, 'High');

        // # Send `+:smile:`, watching for posts and for the reaction
        const createdPosts: string[] = [];
        page.on('request', (request) => {
            if (request.method() === 'POST' && new URL(request.url()).pathname.endsWith('/api/v4/posts')) {
                createdPosts.push(request.url());
            }
        });
        const reaction = page.waitForResponse((response) => {
            return response.request().method() === 'POST' && response.url().endsWith('/api/v4/reactions');
        });
        await composer.writeMessage('+:smile:');
        await composer.sendMessage();
        await reaction;

        // * Verify the reaction landed on the last post and no post was created
        const reacted = await adminClient.getPost(last.id);
        expect(reacted.metadata.reactions?.map((r) => r.emoji_name)).toEqual(['smile']);
        expect(createdPosts).toEqual([]);

        // * Verify the staged chip is still there, with its value
        await expect(composerTrigger(composer.container, level)).toContainText('High');
        await expect(composer.input).toHaveValue('');
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify running a slash command with values staged keeps them, and that the next
 * message sent carries them and clears the chips.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('keeps staged values through a slash command', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        created.push(level);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;

        // # Stage a value and run `/echo hi`
        await stageField(page, composer.container, level);
        await chooseOption(page, 'High');

        const command = page.waitForResponse((response) => response.url().endsWith('/api/v4/commands/execute'));
        await composer.writeMessage('/echo hi');
        await composer.input.press('Enter');
        await command;

        // * Verify the command ran, the box is empty and the value is still staged
        await expect(composer.input).toHaveValue('');
        await expect(composerTrigger(composer.container, level)).toContainText('High');

        // # Send a message
        await composer.writeMessage(`after command ${suffix}`);
        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify it carries the value and the chips are cleared
        expect(sentValues(await request)).toEqual([{field_id: level.id, value: optionId(level, 'High')}]);
        await expect(composerChips(composer.container)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify scheduling is blocked, with its reason on show, while a value is staged:
 * the chevron is disabled, Send still works, and removing the last value enables it again.
 *
 * @precondition The PostAttributes feature flag is enabled and scheduled posts are on.
 */
test('blocks scheduling while a value is staged', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const scheduledPosts = (await adminClient.getConfig()).ServiceSettings.ScheduledPosts;

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({ServiceSettings: {ScheduledPosts: true}});

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;
        const chevron = scope.locator('#button_send_post_options');

        // # Write a message, so the chevron is enabled for reasons that have nothing to do with values
        await composer.writeMessage(`schedule ${suffix}`);
        await expect(chevron).toBeEnabled();

        // # Stage a value
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('staged');
        await composerInput(scope, note).press('Enter');

        // * Verify the chevron is disabled
        await expect(chevron).toBeDisabled();

        // # Hover what wraps it
        await scope.locator('.send_post_options_blocked').hover();

        // * Verify the tooltip says why
        await expect(page.getByRole('tooltip', {name: /Messages with attributes can.t be scheduled/})).toBeVisible();

        // # Remove the only value
        await composerRemove(scope, note).click();

        // * Verify scheduling is available again
        await expect(chevron).toBeEnabled();

        // # Stage a value again and send
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('sent');
        await composerInput(scope, note).press('Enter');
        await expect(chevron).toBeDisabled();

        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify Send still works, and carries the value
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'sent'}]);
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {ScheduledPosts: scheduledPosts}});
    }
});

/**
 * @objective Verify attributes and burn-on-read keep apart: a staged value disables the
 * burn-on-read button with its reason, burn-on-read disables adding attributes with its reason,
 * and the API refuses a burn-on-read post that carries values.
 *
 * @precondition The PostAttributes feature flag is enabled, and the server's licence offers
 * burn-on-read: Enterprise Advanced, or Entry, which the webapp ranks alongside it.
 */
test('keeps burn-on-read and attributes apart', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    await skipIfNoPostAttributesLicense();

    const license = await adminClient.getClientLicenseOld();
    test.skip(
        !['advanced', 'entry'].includes(license.SkuShortName),
        'burn-on-read needs an Enterprise Advanced or Entry licence',
    );

    const enableBurnOnRead = (await adminClient.getConfig()).ServiceSettings.EnableBurnOnRead;

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({ServiceSettings: {EnableBurnOnRead: true}});

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // * Verify burn-on-read is available while nothing is staged
        await expect(composer.burnOnReadButton).toBeEnabled();

        // # Stage a value
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('staged');
        await composerInput(scope, note).press('Enter');

        // * Verify burn-on-read is disabled, and its tooltip says why
        await expect(composer.burnOnReadButton).toBeDisabled();
        await scope.getByTestId('burn-on-read-blocked').hover();
        await expect(page.getByRole('tooltip', {name: /Messages with attributes can.t be burn-on-read/})).toBeVisible();

        // # Remove the chip
        await composerRemove(scope, note).click();

        // * Verify burn-on-read is enabled again
        await expect(composer.burnOnReadButton).toBeEnabled();

        // # Turn burn-on-read on
        await composer.toggleBurnOnRead();
        await composer.toHaveBurnOnReadLabel();

        // * Verify the `+` is disabled with its reason, and no inline add control exists to
        // outlive it, since no chip can be staged
        await expect(composerPlus(scope)).toBeDisabled();
        await scope.getByTestId('post-attributes-composer-add-blocked').hover();
        await expect(page.getByRole('tooltip', {name: /Burn-on-read messages can.t have attributes/})).toBeVisible();
        await expect(composerInlineAdd(scope)).toHaveCount(0);

        // # Turn it off
        await composer.toggleBurnOnRead();
        await composer.toHaveNoBurnOnReadLabel();

        // * Verify the `+` is enabled again
        await expect(composerPlus(scope)).toBeEnabled();

        // # Ask the API for a burn-on-read post with values
        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const refused = await userClient
            .createPost({
                channel_id: townSquare.id,
                message: `burn ${suffix}`,
                type: 'burn_on_read',
                metadata: {property_values: [{field_id: note.id, value: 'x'}]},
            } as Parameters<typeof userClient.createPost>[0])
            .then(
                () => undefined,
                (error: {status_code?: number; server_error_id?: string}) => error,
            );

        // * Verify it is refused as a bad request, for that reason
        expect(refused?.status_code).toBe(400);
        expect(refused?.server_error_id).toBe('api.post.create_post.attributes_burn_on_read.app_error');
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {EnableBurnOnRead: enableBurnOnRead}});
    }
});

/**
 * @objective Verify staged values never reach drafts: the message comes back after a reload
 * and after a channel switch, and no attribute does.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('restores the message from a draft but not the staged values', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;
        const message = `draft ${suffix}`;

        // # Type a message and stage a value
        await composer.writeMessage(message);
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('staged');
        await composerInput(scope, note).press('Enter');
        await expect(composerRest(scope, note).getByTestId(TEXT_CHIP)).toHaveText('staged');

        // # Reload
        await page.reload();
        await channelsPage.toBeVisible();

        // * Verify the message came back and no attribute did
        await expect(composer.input).toHaveValue(message);
        await expect(composerChips(scope)).toHaveCount(0);

        // # Stage again, then change channel and come back
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('staged again');
        await composerInput(scope, note).press('Enter');
        await expect(composerRest(scope, note).getByTestId(TEXT_CHIP)).toHaveText('staged again');
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await expect(page).toHaveURL(/off-topic/);
        await channelsPage.sidebarLeft.goToItem('town-square');
        await expect(page).toHaveURL(/town-square/);

        // * Verify the same
        await expect(composer.input).toHaveValue(message);
        await expect(composerChips(scope)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify staged values travel with the composer's other features: a file
 * attachment, and a message priority label.
 *
 * @precondition The PostAttributes feature flag is enabled and message priority is on.
 */
test('sends values together with a file and a priority label', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const postPriority = (await adminClient.getConfig()).ServiceSettings.PostPriority;

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({ServiceSettings: {PostPriority: true}});

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;
        const centre = channelsPage.centerView.container;

        // # Attach a file and stage a value
        await composer.writeMessage(`with file ${suffix}`);
        await scope.locator('input[type="file"]').setInputFiles({
            name: 'attached.png',
            mimeType: 'image/png',
            buffer: Buffer.from(ONE_PIXEL_PNG, 'base64'),
        });
        await composer.waitUntilFilePreviewContains(['attached.png']);
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('with a file');
        await composerInput(scope, note).press('Enter');

        let request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify both arrived
        let body = (await request).postDataJSON();
        expect(body.file_ids).toHaveLength(1);
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'with a file'}]);
        const withFile = postWithMessage(centre, `with file ${suffix}`);
        await expect(withFile.locator('img[src*="/api/v4/files/"]').first()).toBeVisible();
        await expect(withFile.getByTestId(CHIPS).getByTestId(TEXT_CHIP)).toHaveText('with a file');

        // # Set a priority and stage a value
        await composer.writeMessage(`with priority ${suffix}`);
        await composer.openPriorityMenu();
        await channelsPage.messagePriority.selectPriority('Important');
        await channelsPage.messagePriority.apply();
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('with a label');
        await composerInput(scope, note).press('Enter');

        request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify both arrived
        body = (await request).postDataJSON();
        expect(body.metadata.priority.priority).toBe('important');
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'with a label'}]);
        const withPriority = postWithMessage(centre, `with priority ${suffix}`);
        await channelsPage.messagePriority.verifyPriorityLabel(withPriority, 'Important');
        await expect(withPriority.getByTestId(CHIPS).getByTestId(TEXT_CHIP)).toHaveText('with a label');
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {PostPriority: postPriority}});
    }
});

// A one-pixel PNG, the smallest thing the server accepts as an image.
const ONE_PIXEL_PNG =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==';

/**
 * @objective Verify a direct and a group message offer system-scoped fields and send values.
 * Post fields are system-scoped only, so a conversation has no field of its own.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('applies system fields in direct and group messages', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const alice = await adminClient.createUser(await pw.random.user('alice'), '', '');
        const bob = await adminClient.createUser(await pw.random.user('bob'), '', '');
        await adminClient.createDirectChannel([user.id, alice.id]);
        const gm = await adminClient.createGroupChannel([user.id, alice.id, bob.id]);

        // # A select field and a text field, both system-scoped
        const everywhere = await createField(adminClient, fieldName('everywhere', suffix), {
            options: ['Low', 'High'],
        });
        created.push(everywhere);

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(note);

        const {page, channelsPage} = await pw.testBrowser.login(user);

        for (const label of ['dm', 'gm'] as const) {
            // # Open the conversation
            if (label === 'dm') {
                await channelsPage.goto(team.name, `@${alice.username}`);
            } else {
                await channelsPage.gotoMessage(team.name, gm.name);
            }
            await channelsPage.toBeVisible();

            const composer = channelsPage.centerView.postCreate;
            const scope = composer.container;

            // * Verify both system fields are offered
            await composerPlus(scope).click();
            await expect(pickerItem(page, everywhere)).toBeVisible();
            await expect(pickerItem(page, note)).toBeVisible();
            await page.keyboard.press('Escape');

            // # Stage one of each and send
            await stageField(page, scope, everywhere);
            await chooseOption(page, 'High');
            await stageField(page, scope, note);
            await composerInput(scope, note).fill(`in the ${label}`);
            await composerInput(scope, note).press('Enter');

            await composer.writeMessage(`${label} ${suffix}`);
            const request = waitForCreatePost(page);
            await composer.sendMessage();

            // * Verify both values were sent and are on the post
            expect(sentValues(await request)).toEqual(
                expect.arrayContaining([
                    {field_id: everywhere.id, value: optionId(everywhere, 'High')},
                    {field_id: note.id, value: `in the ${label}`},
                ]),
            );
            const sent = postWithMessage(channelsPage.centerView.container, `${label} ${suffix}`);
            await expect(sent.getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText('High');
            await expect(sent.getByTestId(CHIPS).getByTestId(TEXT_CHIP)).toHaveText(`in the ${label}`);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify editing a sent post's message, in the composer's edit mode, shows no
 * attribute chips or add control and leaves the post's values as they were.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('edits a message without touching its attributes', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        created.push(level);

        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: townSquare.id, message: `original ${suffix}`});
        await setPostValues(adminClient, post.id, [{field_id: level.id, value: optionId(level, 'High')}]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const onScreen = await channelsPage.centerView.getPostById(post.id);
        await expect(onScreen.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText('High');

        // # Open the post for editing from the empty composer
        await channelsPage.centerView.postCreate.input.press('ArrowUp');
        const edit = channelsPage.centerView.postEdit;
        await expect(edit.input).toBeVisible();

        // * Verify the edit box has no chips and no add control
        await expect(edit.container.getByTestId('post-attributes-composer')).toHaveCount(0);
        await expect(composerPlus(edit.container)).toHaveCount(0);
        await expect(composerInlineAdd(edit.container)).toHaveCount(0);

        // # Change the message and save
        await edit.input.fill(`edited ${suffix}`);
        const patch = page.waitForRequest((request) => {
            return request.method() === 'PUT' && new URL(request.url()).pathname.includes(`/api/v4/posts/${post.id}`);
        });
        await edit.sendMessageButton.click();

        // * Verify the post kept its chip
        await patch;
        await expect(onScreen.container).toContainText(`edited ${suffix}`);
        await expect(onScreen.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText('High');

        // # Reload, so what is shown is what the server stored
        await page.reload();
        await channelsPage.toBeVisible();

        // * Verify the value is unchanged
        const reloaded = await channelsPage.centerView.getPostById(post.id);
        await expect(reloaded.container).toContainText(`edited ${suffix}`);
        await expect(reloaded.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP)).toHaveText('High');
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a send the server refuses keeps its values on the failed post: the
 * composer is already empty when the refusal lands, Retry sends the same values again, Cancel
 * removes the post, and once the server accepts, Retry puts the chip on the post.
 *
 * The refusal is the server's own 403 `api.post.create_post.attribute_no_permission`. The
 * field is linked to a template, so its `permission_values` can be patched between `member`
 * and `sysadmin`: tightened to `sysadmin` after the user staged a value, loosened back to
 * `member` before the last Retry.
 *
 * The page does not get the field's `property_field_updated` websocket event, which
 * `dropFieldUpdates` filters out on the page's own socket. With it the composer would see the
 * field become unsettable, drop its chip and stop sending its value, so the post would go
 * through without the value and nothing would be refused. The filter is on the browser's
 * socket rather than the patch going through a second client, because the update is
 * broadcast to every session of the user and has to be kept from this page specifically;
 * the server still enforces the tightened permission, which is what is asserted.
 *
 * @precondition The PostAttributes feature flag is enabled, and the server has an
 * Enterprise Advanced licence (Entry counts).
 */
test('keeps the values on a post whose send was refused', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        // A member may set it when the user stages the value; the level is tightened later
        const level = await createField(adminClient, fieldName('level', suffix), {
            options: ['Low', 'High'],
            permissionValues: 'member',
        });
        created.push(level);
        const expected = [{field_id: level.id, value: optionId(level, 'High')}];

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await dropFieldUpdates(page);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;
        const centre = channelsPage.centerView.container;

        // The server's answer to a post creation. Arm it before the click that sends.
        const createAnswer = () =>
            page.waitForResponse(
                (candidate) =>
                    candidate.request().method() === 'POST' &&
                    new URL(candidate.url()).pathname.endsWith('/api/v4/posts'),
            );

        // * Verify a refusal is the server's own, with its error id
        const expectRefused = async (response: Response) => {
            expect(response.status()).toBe(403);
            expect((await response.json()).id).toBe('api.post.create_post.attribute_no_permission.app_error');
        };

        // # Stage the value, then take the permission away from members. The page is not told.
        await stageField(page, scope, level);
        await chooseOption(page, 'High');
        await adminClient.patchPropertyField(GROUP, OBJECT_TYPE, level.id, {permission_values: 'sysadmin'});

        // # Send
        await composer.writeMessage(`refused ${suffix}`);
        const first = waitForCreatePost(page);
        const firstResponse = createAnswer();
        await composer.sendMessage();

        // * Verify the values were sent and the server refused them
        expect(sentValues(await first)).toEqual(expected);
        await expectRefused(await firstResponse);

        // * Verify the composer is empty, like the message, and the post shows as failed
        await expect(composerChips(scope)).toHaveCount(0);
        await expect(composer.input).toHaveValue('');
        const failed = postWithMessage(centre, `refused ${suffix}`);
        await expect(failed.locator('a.post-retry')).toBeVisible();

        // # Retry
        let again = waitForCreatePost(page);
        let answer = createAnswer();
        await failed.locator('a.post-retry').click();

        // * Verify the same values are sent again, and refused the same way
        expect(sentValues(await again)).toEqual(expected);
        await expectRefused(await answer);
        await expect(failed.locator('a.post-retry')).toBeVisible();

        // # Let members set it again, and Retry
        await adminClient.patchPropertyField(GROUP, OBJECT_TYPE, level.id, {permission_values: 'member'});
        again = waitForCreatePost(page);
        answer = createAnswer();
        await failed.locator('a.post-retry').click();

        // * Verify the values are sent a third time, accepted, and the chip is on the post
        expect(sentValues(await again)).toEqual(expected);
        expect((await answer).status()).toBe(201);
        await expect(
            postWithMessage(centre, `refused ${suffix}`).getByTestId(CHIPS).getByTestId(OPTION_CHIP),
        ).toHaveText('High');

        // # Take the permission away again, send a second post and cancel it
        await stageField(page, scope, level);
        await chooseOption(page, 'High');
        await adminClient.patchPropertyField(GROUP, OBJECT_TYPE, level.id, {permission_values: 'sysadmin'});
        await composer.writeMessage(`cancelled ${suffix}`);
        const second = waitForCreatePost(page);
        await composer.sendMessage();
        await second;

        const cancelled = postWithMessage(centre, `cancelled ${suffix}`);
        await expect(cancelled.locator('a.post-cancel')).toBeVisible();
        await cancelled.locator('a.post-cancel').click();

        // * Verify the post is gone
        await expect(cancelled).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a staged chip with no value is an outlined name with no remove button,
 * that the button appears inside the chip with the first value and goes again when a
 * multiselect is emptied, that an empty text or user chip is removed when focus leaves it,
 * and that the composer's add control reads "Add".
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('shows no remove button until a staged chip has a value', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const tags = await createField(adminClient, fieldName('tags', suffix), {
            type: 'multiselect',
            options: ['Red', 'Blue'],
        });
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'user'});
        created.push(tags, note, owner);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage the multiselect and leave its menu open
        await stageField(page, scope, tags);

        // * Verify the chip is the outlined name, has no remove button, and the add control reads "Add"
        const chip = composerChip(scope, tags);
        await expect(chip).toHaveClass(/PostAttributesComposerChip--empty/);
        await expect(composerRemove(scope, tags)).toHaveCount(0);
        await expect(composerInlineAdd(scope)).toHaveText('Add');
        await expect(scope.getByRole('button', {name: 'Add', exact: true, includeHidden: true})).toHaveCount(1);

        // # Tick an option
        await chooseOption(page, 'Red', {multi: true});

        // * Verify the remove button is now inside the chip, which is no longer the outline
        await expect(chip.getByTestId(`post-attribute-remove-${tags.name}`)).toBeVisible();
        await expect(chip).not.toHaveClass(/PostAttributesComposerChip--empty/);

        // # Untick it again
        await chooseOption(page, 'Red', {multi: true});

        // * Verify the remove button is gone and the chip is the outline again
        await expect(composerRemove(scope, tags)).toHaveCount(0);
        await expect(chip).toHaveClass(/PostAttributesComposerChip--empty/);
        await page.keyboard.press('Escape');
        await expect(chip).toHaveCount(0);

        // # Stage a text field, type nothing, and move focus to the message box
        await stageField(page, scope, note);
        await expect(composerInput(scope, note)).toBeFocused();
        await expect(composerRemove(scope, note)).toHaveCount(0);
        await composer.input.click();

        // * Verify the empty text chip is removed
        await expect(composerChip(scope, note)).toHaveCount(0);

        // # Stage a user field, choose nobody, and move focus to the message box
        await stageField(page, scope, owner);
        await expect(composerChip(scope, owner).locator('input')).toBeFocused();
        await composer.input.click();

        // * Verify the empty user chip is removed
        await expect(composerChip(scope, owner)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the user and multiuser pickers in the composer are named after their
 * field, so a screen reader announces more than an unlabelled combobox.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('names the user pickers in the composer after their field', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'user'});
        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
        created.push(owner, reviewers);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Stage each user field, which opens its picker
        await stageField(page, scope, owner);

        // * Verify the single user picker's combobox is named after its field
        await expect(scope.getByRole('combobox', {name: owner.name})).toBeVisible();

        await stageField(page, scope, reviewers);

        // * Verify so is the multiuser picker's
        await expect(scope.getByRole('combobox', {name: reviewers.name})).toBeVisible();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify an option menu in the composer opens above its chip, in the centre
 * composer and in the thread composer, with the chip still visible, and that the edit modal's
 * menu still opens below its trigger. Layout is read from real bounding boxes.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'opens option menus above the composer chip and below the modal trigger',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];
        const collapsedThreads = (await adminClient.getConfig()).ServiceSettings.CollapsedThreads;

        try {
            await purgeFields(adminClient);

            // # Keep replies in the centre, so the thread opens in the sidebar
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

            const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});

            // A second field the post leaves unset, so the edit modal has one to offer and
            // shows its add control
            const area = await createField(adminClient, fieldName('area', suffix), {options: ['Core']});
            created.push(level, area);

            const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
            const root = await userClient.createTestPost({channel_id: townSquare.id, message: `root ${suffix}`});

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // Opens the chip's menu and checks where it sits against the chip.
            const expectMenuAbove = async (scope: Locator) => {
                await stageField(page, scope, level);
                await chooseOption(page, 'Low');
                await composerTrigger(scope, level).click();

                const menu = page.locator('.MuiPaper-root').filter({has: page.getByRole('menu')});
                await expect(menu).toBeVisible();

                const chipBox = await composerChip(scope, level).boundingBox();
                const menuBox = await menu.boundingBox();

                // * Verify the menu ends at or above the chip's top edge, and the chip is still on screen
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);
                await expect(composerChip(scope, level)).toBeVisible();

                await page.keyboard.press('Escape');
                await expect(menu).toHaveCount(0);
                await composerRemove(scope, level).click();
            };

            // # The centre composer
            await expectMenuAbove(channelsPage.centerView.postCreate.container);

            // # The thread composer
            const rootOnScreen = await channelsPage.centerView.getPostById(root.id);
            await rootOnScreen.openAThread();
            await channelsPage.sidebarRight.toBeVisible();
            await expectMenuAbove(channelsPage.sidebarRight.postCreate.container);

            // # The edit modal's menu, on a post that has a value
            const post = await userClient.createTestPost({channel_id: townSquare.id, message: `modal ${suffix}`});
            await setPostValues(adminClient, post.id, [{field_id: level.id, value: optionId(level, 'Low')}]);
            const postOnScreen = await channelsPage.centerView.getPostById(post.id);
            await openModalFromPostMenu(channelsPage, postOnScreen);
            await modalTrigger(page, level).click();

            // * Verify the modal's menu starts at or below its trigger's bottom edge
            const modalMenu = page.locator('.MuiPaper-root').filter({has: page.getByRole('menu')});
            await expect(modalMenu).toBeVisible();
            const triggerBox = await modalTrigger(page, level).boundingBox();
            const modalMenuBox = await modalMenu.boundingBox();
            expect(modalMenuBox!.y).toBeGreaterThanOrEqual(triggerBox!.y + triggerBox!.height - 1);

            // * Verify the modal's add control still reads "Add attribute"
            await page.keyboard.press('Escape');
            await expect(page.getByTestId('post-attributes-add')).toHaveText('Add attribute');
        } finally {
            await deleteFields(adminClient, created);
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
        }
    },
);

/**
 * @objective Verify every kind of composer chip is the height of a chip under a post, 22px:
 * an empty one, an option with a value, a text value at rest and a multiuser.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws every composer chip 22px tall', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        const empty = await createField(adminClient, fieldName('empty', suffix), {options: ['Red', 'Blue']});
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
        created.push(level, empty, note, reviewers);

        const alice = await adminClient.createUser(await pw.random.user('alice'), '', '');
        const bob = await adminClient.createUser(await pw.random.user('bob'), '', '');
        await adminClient.addToTeam(team.id, alice.id);
        await adminClient.addToTeam(team.id, bob.id);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # An option with a value
        await stageField(page, scope, level);
        await chooseOption(page, 'Low');

        // # A text value, at rest
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('Q3 planning');
        await composerInput(scope, note).press('Enter');

        // # A multiuser with two people
        await stageField(page, scope, reviewers);
        const reviewersInput = composerChip(scope, reviewers).locator('input');
        await reviewersInput.fill(alice.username);
        await page.getByRole('option', {name: new RegExp(alice.username)}).click();
        await reviewersInput.fill(bob.username);
        await page.getByRole('option', {name: new RegExp(bob.username)}).click();
        await composer.input.click();

        // # An option chip with no value, its menu left open
        await stageField(page, scope, empty);

        // * Verify every chip is 22px tall
        for (const field of [level, note, reviewers, empty]) {
            const box = await composerChip(scope, field).boundingBox();
            expect(Math.abs(box!.height - 22), `${field.name} is ${box!.height}px tall`).toBeLessThanOrEqual(0.5);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});

// The same colour as `background`, an `rgba()` the chip draws at rest, at another alpha.
function atAlpha(background: string, alpha: number) {
    const [r, g, b] = background.match(/[\d.]+/g)!;
    return `rgba(${r}, ${g}, ${b}, ${alpha})`;
}

/**
 * @objective Verify a composer chip with a value has no space between the value and its ×,
 * and none between the × and the chip's border.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws the × right against the value and the chip edge', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(level, note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage an option with a value, and a text value at rest
        await stageField(page, scope, level);
        await chooseOption(page, 'Low');
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('Q3 planning');
        await composerInput(scope, note).press('Enter');

        // * Verify, for both, the × starts where the value ends and ends at the chip's 1px border
        for (const [field, value] of [
            [level, composerTrigger(scope, level)],
            [note, composerRest(scope, note)],
        ] as const) {
            const chipBox = await composerChip(scope, field).boundingBox();
            const valueBox = await value.boundingBox();
            const removeBox = await composerRemove(scope, field).boundingBox();
            expect(
                Math.abs(removeBox!.x - (valueBox!.x + valueBox!.width)),
                `${field.name}: value to ×`,
            ).toBeLessThanOrEqual(0.5);
            expect(
                Math.abs(chipBox!.x + chipBox!.width - 1 - (removeBox!.x + removeBox!.width)),
                `${field.name}: × to border`,
            ).toBeLessThanOrEqual(0.5);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify hovering a composer chip that has a value, on the value or on its ×,
 * darkens the whole chip from 8% to 16% and draws no outline around the value, and that the
 * chip goes back to 8% when the pointer leaves.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('darkens the whole composer chip on hover, with no outline', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        created.push(level, note);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage an option with a value, and a text value at rest
        await stageField(page, scope, level);
        await chooseOption(page, 'Low');
        await stageField(page, scope, note);
        await composerInput(scope, note).fill('Q3 planning');
        await composerInput(scope, note).press('Enter');

        for (const [field, value] of [
            [level, composerTrigger(scope, level)],
            [note, composerRest(scope, note)],
        ] as const) {
            const chip = composerChip(scope, field);

            // # Move the pointer away, then read the chip at rest
            await page.mouse.move(0, 0);
            const atRest = await chip.evaluate((element: Element) => getComputedStyle(element).backgroundColor);
            expect(atRest, `${field.name} at rest`).toMatch(/, 0\.08\)$/);

            // # Hover the value
            await value.hover();

            // * Verify the whole chip darkens and the value draws no outline of its own
            await expect(chip).toHaveCSS('background-color', atAlpha(atRest, 0.16));
            await expect(value).toHaveCSS('box-shadow', 'none');

            // # Hover the ×
            await composerRemove(scope, field).hover();

            // * Verify the chip stays dark
            await expect(chip).toHaveCSS('background-color', atAlpha(atRest, 0.16));

            // # Move the pointer away
            await page.mouse.move(0, 0);

            // * Verify the chip is back at rest
            await expect(chip).toHaveCSS('background-color', atRest);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a multiuser chip in the composer, like one under a post in the centre
 * channel, may grow to 160px, wider than the 124px of other chips, before its first name is
 * cut short, with both avatars and "+ N more" whole.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('gives a multiuser composer chip up to 160px', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
        created.push(reviewers);

        const people = [];
        for (const name of ['alexandrina', 'bob', 'carol']) {
            const person = await adminClient.createUser(await pw.random.user(name), '', '');
            await adminClient.addToTeam(team.id, person.id);
            people.push(person);
        }

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage the multiuser and pick three people, the first with a long name
        await stageField(page, scope, reviewers);
        const input = composerChip(scope, reviewers).locator('input');
        for (const person of people) {
            await input.fill(person.username);
            await page.getByRole('option', {name: new RegExp(person.username)}).click();
        }
        await composer.input.click();

        // * Verify the chip is wider than 124px and at most 160px, the name cut short and "+ 2 more" whole
        const chip = composerChip(scope, reviewers).getByTestId(MULTIUSER_CHIP);
        await expect(chip.locator('img')).toHaveCount(2);
        const box = await chip.boundingBox();
        expect(box!.width).toBeGreaterThan(124.5);
        expect(box!.width).toBeLessThanOrEqual(160.5);
        await expect(chip.locator('.PostAttributeChip__usersMore')).toHaveText('+ 2 more');
        expect(
            await chip
                .locator('.PostAttributeChip__userName')
                .evaluate((element: Element) => element.scrollWidth > element.clientWidth),
        ).toBe(true);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the "Add" control after the composer's chips opens its menu above itself,
 * like the action row's `+` and the value menus, in the centre and the thread composer, with
 * the whole menu inside the window.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('opens the composer\'s "Add" menu above it', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const collapsedThreads = (await adminClient.getConfig()).ServiceSettings.CollapsedThreads;

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low', 'High']});
        const area = await createField(adminClient, fieldName('area', suffix), {options: ['Core']});
        created.push(level, area);

        const townSquare = await adminClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createTestPost({channel_id: townSquare.id, message: `root ${suffix}`});

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1600, height: 1000});
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const expectAddMenuAbove = async (scope: Locator) => {
            // # Stage one field, so "Add" shows after its chip, and open "Add"
            await stageField(page, scope, level);
            await chooseOption(page, 'Low');
            const add = composerInlineAdd(scope);
            await add.click();

            const menu = page.locator('.MuiPaper-root').filter({has: pickerItem(page, area)});
            await expect(menu).toBeVisible();

            // * Verify the menu ends at or above the top of "Add", which is still on screen, and
            // the whole menu is inside the window
            const addBox = await add.boundingBox();
            const menuBox = await menu.boundingBox();
            expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(addBox!.y + 1);
            await expect(add).toBeVisible();
            const viewport = page.viewportSize()!;
            expect(menuBox!.x).toBeGreaterThanOrEqual(0);
            expect(menuBox!.y).toBeGreaterThanOrEqual(0);
            expect(menuBox!.x + menuBox!.width).toBeLessThanOrEqual(viewport.width);

            await page.keyboard.press('Escape');
            await expect(menu).toHaveCount(0);
            await composerRemove(scope, level).click();
        };

        // # The centre composer
        await expectAddMenuAbove(channelsPage.centerView.postCreate.container);

        // # The thread composer
        const rootOnScreen = await channelsPage.centerView.getPostById(root.id);
        await rootOnScreen.openAThread();
        await channelsPage.sidebarRight.toBeVisible();
        await expectAddMenuAbove(channelsPage.sidebarRight.postCreate.container);
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
    }
});

/**
 * @objective Verify the user menu a multiuser chip opens in the composer opens above the chip
 * on the first search and the next, stays inside the window and never scrolls the page: the
 * document has not scrolled, the composer has not moved and the whole menu is on screen.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'keeps the multiuser menu above the chip, inside the window and the page still',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision a multiuser field and enough people matching "a" to fill the menu
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
            created.push(reviewers);

            for (let index = 0; index < 10; index++) {
                const person = await adminClient.createUser(await pw.random.user(`ana${index}`), '', '');
                await adminClient.addToTeam(team.id, person.id);
            }

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize({width: 1600, height: 1000});
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const scope = channelsPage.centerView.postCreate.container;

            const chip = composerChip(scope, reviewers);
            const menu = page.locator('.UserMultiSelector__menu');
            const viewport = page.viewportSize()!;

            // Once the results are in, the menu is entirely inside the window and ends at the chip's
            // top edge: it opened above the chip, where there is room, rather than below it.
            const expectMenuAboveChip = async () => {
                await expect(menu).toBeVisible();
                await expect(page.getByRole('option').first()).toBeVisible();

                const menuBox = await menu.boundingBox();
                const chipBox = await chip.boundingBox();
                expect(menuBox!.y).toBeGreaterThanOrEqual(0);
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(viewport.height);
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);
            };

            // # Stage the field, search for "a" and pick the first match
            await stageField(page, scope, reviewers);
            const input = chip.locator('input');
            await expect(input).toBeFocused();
            await input.pressSequentially('a');

            // * Verify the first search already opened the menu above the chip
            await expectMenuAboveChip();
            await page.keyboard.press('Enter');
            await expect(composerChip(scope, reviewers)).toBeVisible();

            const before = await scope.boundingBox();

            // # Search for "a" again
            await input.pressSequentially('a');

            // * Verify the menu is still above the chip
            await expectMenuAboveChip();

            // * Verify the document did not scroll and the composer did not move
            const scrollTop = await page.evaluate(() => document.scrollingElement!.scrollTop);
            expect(scrollTop).toBe(0);
            const after = await scope.boundingBox();
            expect(after!.y).toBe(before!.y);
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify the option menu of a multiselect with many options, in the composer, is
 * capped at the smaller of 320px and half the window, scrolls to reveal its last option, and
 * stays inside the window above its chip, in a tall window and in a short one.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('caps and scrolls a long option menu above the composer chip', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a multiselect with 25 options
    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const names = Array.from({length: 25}, (_, index) => `Option ${index + 1}`);
        const tags = await createField(adminClient, fieldName('tags', suffix), {type: 'multiselect', options: names});
        created.push(tags);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Stage the field with its menu open, in a tall window and then a short one
        for (const height of [1000, 600]) {
            await page.setViewportSize({width: 1600, height});
            await stageField(page, scope, tags);

            const paper = page.locator('.MuiPaper-root').filter({has: page.getByRole('menu')});
            const list = page.getByRole('menu');
            await expect(paper).toBeVisible();

            // * Verify the menu is no taller than min(320px, half the window)
            const paperBox = await paper.boundingBox();
            expect(paperBox!.height).toBeLessThanOrEqual(Math.min(320, height / 2) + 0.5);

            // * Verify it is inside the window and ends at or above the chip's top edge
            const chipBox = await composerChip(scope, tags).boundingBox();
            expect(paperBox!.y).toBeGreaterThanOrEqual(0);
            expect(paperBox!.y + paperBox!.height).toBeLessThanOrEqual(height);
            expect(paperBox!.y + paperBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);

            // * Verify the list scrolls rather than growing, and scrolling reveals the last option
            const overflow = await list.evaluate((element) => element.scrollHeight - element.clientHeight);
            expect(overflow).toBeGreaterThan(0);
            await list.evaluate((element) => {
                element.scrollTop = element.scrollHeight;
            });
            const last = page.getByRole('menuitemcheckbox', {name: 'Option 25', exact: true});
            await expect(last).toBeInViewport();
            const lastBox = await last.boundingBox();
            expect(lastBox!.y + lastBox!.height).toBeLessThanOrEqual(paperBox!.y + paperBox!.height + 1);

            // # Close the menu, which un-stages the empty chip, ready for the next size
            await page.keyboard.press('Escape');
            await expect(composerChip(scope, tags)).toHaveCount(0);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});

// The Onyx theme, which `savePreferences` stores as the user's theme. Its centre-channel
// colours are what the chips are expected to follow.
const ONYX = {
    type: 'Onyx',
    sidebarBg: '#202228',
    sidebarText: '#ffffff',
    sidebarUnreadText: '#ffffff',
    sidebarTextHoverBg: '#25262a',
    sidebarTextActiveBorder: '#4a7ce8',
    sidebarTextActiveColor: '#ffffff',
    sidebarHeaderBg: '#24272d',
    sidebarHeaderTextColor: '#ffffff',
    sidebarTeamBarBg: '#292c33',
    onlineIndicator: '#3db887',
    awayIndicator: '#f5ab00',
    dndIndicator: '#d24b4e',
    mentionBg: '#4b7ce7',
    mentionBj: '#4b7ce7',
    mentionColor: '#ffffff',
    centerChannelBg: '#191b1f',
    centerChannelColor: '#e3e4e8',
    newMessageSeparator: '#1adbdb',
    linkColor: '#5d89ea',
    buttonBg: '#4a7ce8',
    buttonColor: '#ffffff',
    errorTextColor: '#da6c6e',
    mentionHighlightBg: '#0d6e6e',
    mentionHighlightLink: '#a4f4f4',
    codeTheme: 'monokai',
};
const ONYX_BG = 'rgb(25, 27, 31)';
const ONYX_COLOUR = 'rgb(227, 228, 232)';
const onyxColourAt = (alpha: number) => `rgba(227, 228, 232, ${alpha})`;

/**
 * @objective Verify the composer chips, the menus above them and the chips under a post follow
 * the user's theme: with the dark Onyx theme the text is the theme's text colour, the chip
 * background is that colour at the chip's alpha, the empty chip's dashed outline is that colour,
 * the multiuser avatar ring is the theme's background and the menus use the theme's background.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'follows the dark theme in the composer, its menus and under a post',
    {tag: '@post_attributes'},
    async ({pw}, testInfo) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision fields of each kind, two people for the multiuser, and switch the user to Onyx
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const level = await createField(adminClient, fieldName('level', suffix), {
                options: ['Low', 'High'],
                sortOrder: 2,
            });
            const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 3});
            const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {
                type: 'multiuser',
                sortOrder: 1,
            });
            const empty = await createField(adminClient, fieldName('empty', suffix), {options: ['Red', 'Blue']});
            created.push(level, note, reviewers, empty);

            const alice = await adminClient.createUser(await pw.random.user('alice'), '', '');
            const bob = await adminClient.createUser(await pw.random.user('bob'), '', '');
            await adminClient.addToTeam(team.id, alice.id);
            await adminClient.addToTeam(team.id, bob.id);

            await userClient.savePreferences(user.id, [
                {user_id: user.id, category: 'theme', name: '', value: JSON.stringify(ONYX)},
            ]);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize({width: 1600, height: 1000});
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const composer = channelsPage.centerView.postCreate;
            const scope = composer.container;

            // * Verify the page is using the theme
            await expect
                .poll(() =>
                    page.evaluate(() => getComputedStyle(document.body).getPropertyValue('--center-channel-bg').trim()),
                )
                .toBe('#191b1f');

            // # Stage an option with a value, a text value and a multiuser with two people
            await stageField(page, scope, level);
            await chooseOption(page, 'Low');
            await stageField(page, scope, note);
            await composerInput(scope, note).fill('Q3 planning');
            await composerInput(scope, note).press('Enter');
            await stageField(page, scope, reviewers);
            const reviewersInput = composerChip(scope, reviewers).locator('input');
            await reviewersInput.fill(alice.username);
            await page.getByRole('option', {name: new RegExp(alice.username)}).click();
            await reviewersInput.fill(bob.username);
            await page.getByRole('option', {name: new RegExp(bob.username)}).click();
            await composer.input.click();

            // # Stage an empty option chip and leave its menu open
            await stageField(page, scope, empty);
            const menu = page.locator('.MuiPaper-root').filter({has: page.getByRole('menu')});
            await expect(menu).toBeVisible();

            // * Verify the chip text is the theme's text colour, and the chip background that colour at 8%
            const levelChip = composerChip(scope, level);
            await expect(levelChip.locator('.PostAttributeChip')).toHaveCSS('color', ONYX_COLOUR);
            await expect(levelChip).toHaveCSS('background-color', onyxColourAt(0.08));

            // * Verify the empty chip's outline is dashed in the theme's text colour (at 32%), with no fill
            const emptyChip = composerChip(scope, empty);
            await expect(emptyChip).toHaveCSS('border-top-style', 'dashed');
            await expect(emptyChip).toHaveCSS('border-top-color', onyxColourAt(0.32));
            await expect(emptyChip).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');

            // * Verify the multiuser avatar ring is the theme's background
            const ring = composerChip(scope, reviewers).locator('.PostAttributeChip__avatars .Avatar').nth(1);
            expect(await ring.evaluate((element) => getComputedStyle(element).boxShadow)).toContain(ONYX_BG);

            // * Verify the menu above the chip uses the theme's background
            await expect(menu).toHaveCSS('background-color', ONYX_BG);

            // # Look at it
            await page.screenshot({path: testInfo.outputPath('dark-composer-menu.png')});
            await page.keyboard.press('Escape');
            await expect(emptyChip).toHaveCount(0);
            await scope.screenshot({path: testInfo.outputPath('dark-composer.png')});

            // # Send, and look at the post
            const message = `dark ${suffix}`;
            await composer.writeMessage(message);
            await composer.sendMessage();
            const sent = postWithMessage(channelsPage.centerView.container, message);
            const chips = sent.getByTestId(CHIPS);
            await expect(chips.getByTestId(MULTIUSER_CHIP)).toHaveCount(1);

            // * Verify the chips under the post follow the theme too
            const postOption = chips.getByTestId(OPTION_CHIP);
            await expect(postOption).toHaveCSS('color', ONYX_COLOUR);
            await expect(postOption).toHaveCSS('background-color', onyxColourAt(0.08));
            const postRing = chips.locator('.PostAttributeChip__avatars .Avatar').nth(1);
            expect(await postRing.evaluate((element) => getComputedStyle(element).boxShadow)).toContain(ONYX_BG);

            await sent.screenshot({path: testInfo.outputPath('dark-post.png')});
            await testInfo.attach('dark-composer-menu', {path: testInfo.outputPath('dark-composer-menu.png')});
            await testInfo.attach('dark-composer', {path: testInfo.outputPath('dark-composer.png')});
            await testInfo.attach('dark-post', {path: testInfo.outputPath('dark-post.png')});
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);
