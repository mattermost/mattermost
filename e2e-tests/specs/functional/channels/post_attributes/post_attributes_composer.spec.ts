// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, optionId} from '@mattermost/playwright-lib';

import {
    createField,
    deleteFields,
    fieldName,
    purgeFields,
    sentValues,
    waitForCreatePost,
    skipIfNoPostAttributesLicense,
} from './support';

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
        await channelsPage.postAttributes.composer(composer.container).stage(level.name);

        // * Verify its value menu opened by itself, and choose an option
        await expect(channelsPage.postAttributes.valueOption('High')).toBeVisible();
        await channelsPage.postAttributes.chooseOption('High');
        await expect(channelsPage.postAttributes.composer(composer.container).trigger(level.name)).toContainText(
            'High',
        );

        // # Send, watching the request
        const message = `select ${suffix}`;
        await composer.writeMessage(message);
        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify the request carries exactly this field and option, and nothing else
        expect(sentValues(await request)).toEqual([{field_id: level.id, value: optionId(level, 'High')}]);

        // * Verify the chip is on the new post and the composer has none left
        const sent = channelsPage.centerView.postViewWithText(message);
        await expect(channelsPage.postAttributes.onPost(sent).optionChip).toHaveText('High');
        await expect(channelsPage.postAttributes.composer(composer.container).chips).toHaveCount(0);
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

        // Sends the staged chips with a message and returns what the request carried.
        const send = async (message: string) => {
            await composer.writeMessage(message);
            const request = waitForCreatePost(page);
            await composer.sendMessage();
            return sentValues(await request);
        };

        // # Text: picking focuses the input, Enter commits and it rests as a chip
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await expect(channelsPage.postAttributes.composer(scope).input(note.name)).toBeFocused();
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('Q3 planning');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');
        await expect(channelsPage.postAttributes.composer(scope).restTextChip(note.name)).toHaveText('Q3 planning');

        // # Click the resting chip to reopen it
        await channelsPage.postAttributes.composer(scope).rest(note.name).click();

        // * Verify the input is back with the committed value
        await expect(channelsPage.postAttributes.composer(scope).input(note.name)).toHaveValue('Q3 planning');

        let sentFor = await send(`text ${suffix}`);

        // * Verify the text value was sent and renders as a text chip on the post
        expect(sentFor).toEqual([{field_id: note.id, value: 'Q3 planning'}]);
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`text ${suffix}`)).textChip,
        ).toHaveText('Q3 planning');

        // # User: picking opens the picker; choose someone
        await channelsPage.postAttributes.composer(scope).stage(owner.name);
        await expect(channelsPage.postAttributes.composer(scope).chipInput(owner.name)).toBeFocused();
        await channelsPage.postAttributes.composer(scope).chipInput(owner.name).fill(alice.username);
        await channelsPage.postAttributes.userOption(alice.username).click();

        // # Leave the picker, so the chip comes to rest
        await composer.input.click();

        // * Verify the resting chip shows the person with an avatar
        const ownerChip = channelsPage.postAttributes.composer(scope).restUserChip(owner.name);
        await expect(ownerChip).toContainText(alice.username);
        await expect(channelsPage.postAttributes.chip(ownerChip).images).toBeVisible();

        sentFor = await send(`user ${suffix}`);

        // * Verify the user id was sent and the post shows the user chip
        expect(sentFor).toEqual([{field_id: owner.id, value: alice.id}]);
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`user ${suffix}`)).userChip,
        ).toContainText(alice.username);

        // # Multiselect: tick several options, which keeps the menu open
        await channelsPage.postAttributes.composer(scope).stage(colours.name);
        await channelsPage.postAttributes.chooseOption('Red', {multi: true});
        await channelsPage.postAttributes.chooseOption('Blue', {multi: true});
        await channelsPage.postAttributes.dismissMenu();

        // * Verify one chip in the staged trigger, with the ticked options joined
        await expect(channelsPage.postAttributes.composer(scope).triggerOptionChip(colours.name)).toHaveText(
            'Red, Blue',
        );

        sentFor = await send(`multi ${suffix}`);

        // * Verify both option ids were sent and the post has one chip with both options
        expect(sentFor).toEqual([{field_id: colours.id, value: [optionId(colours, 'Red'), optionId(colours, 'Blue')]}]);
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`multi ${suffix}`)).optionChip,
        ).toHaveText('Red, Blue');

        // # Multiuser: pick two people
        await channelsPage.postAttributes.composer(scope).stage(reviewers.name);
        const reviewersInput = channelsPage.postAttributes.composer(scope).chipInput(reviewers.name);
        await reviewersInput.fill(alice.username);
        await channelsPage.postAttributes.userOption(alice.username).click();
        await reviewersInput.fill(bob.username);
        await channelsPage.postAttributes.userOption(bob.username).click();
        await composer.input.click();

        sentFor = await send(`multiuser ${suffix}`);

        // * Verify both ids were sent and the post has one chip for the two people
        expect(sentFor).toEqual([{field_id: reviewers.id, value: [alice.id, bob.id]}]);
        const reviewersChip = channelsPage.postAttributes.onPost(
            channelsPage.centerView.postViewWithText(`multiuser ${suffix}`),
        ).multiuserChip;
        await expect(reviewersChip).toHaveCount(1);
        await expect(reviewersChip).toContainText(alice.username);
        await expect(reviewersChip).toContainText('+ 1 more');

        // # Rank: pick an option
        await channelsPage.postAttributes.composer(scope).stage(rank.name);
        await channelsPage.postAttributes.chooseOption('Second');

        sentFor = await send(`rank ${suffix}`);

        // * Verify the option id was sent and the post shows it
        expect(sentFor).toEqual([{field_id: rank.id, value: optionId(rank, 'Second')}]);
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`rank ${suffix}`)).optionChip,
        ).toHaveText('Second');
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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Pick them third, first, second, giving each a value: a text chip left empty is
        // un-staged when its input loses focus
        for (const field of [third, first, second]) {
            await channelsPage.postAttributes.composer(scope).stage(field.name);
            await channelsPage.postAttributes.composer(scope).input(field.name).fill(`value of ${field.name}`);
            await channelsPage.postAttributes.composer(scope).input(field.name).press('Enter');
        }

        // * Verify the chips are in the order picked, each before the inline add control
        await expect(channelsPage.postAttributes.composer(scope).stagedChips).toHaveCount(3);
        const order = await channelsPage.postAttributes.composer(scope).stagedChipTestIds();
        expect(order).toEqual([third, first, second].map((field) => `post-attribute-chip-${field.name}`));

        const addFollowsEveryChip = await channelsPage.postAttributes.composer(scope).inlineAddFollowsEveryChip();
        expect(addFollowsEveryChip).toBe(true);

        // # Remove the three text chips, and stage a select field to change its value
        for (const field of [third, first, second]) {
            await channelsPage.postAttributes.composer(scope).remove(field.name).click();
        }
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('Low');
        await expect(channelsPage.postAttributes.composer(scope).trigger(level.name)).toContainText('Low');

        // # Reopen the staged value's menu and pick another
        await channelsPage.postAttributes.composer(scope).trigger(level.name).click();
        await channelsPage.postAttributes.chooseOption('High');

        // * Verify the chip shows the new value
        await expect(channelsPage.postAttributes.composer(scope).trigger(level.name)).toContainText('High');
        await expect(channelsPage.postAttributes.composer(scope).trigger(level.name)).not.toContainText('Low');

        // # Hover the chip
        await channelsPage.postAttributes.composer(scope).trigger(level.name).hover();

        // * Verify the field's name is its tooltip
        await expect(channelsPage.postAttributes.tooltip(level.name)).toBeVisible();

        // # Remove it, then pick the field again and close its menu with Escape without choosing
        await channelsPage.postAttributes.composer(scope).remove(level.name).click();
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await expect(channelsPage.postAttributes.valueOption('Low')).toBeVisible();
        await channelsPage.postAttributes.dismissMenu();

        // * Verify the chip went away and the field is offered again
        await expect(channelsPage.postAttributes.composer(scope).chip(level.name)).toHaveCount(0);
        await channelsPage.postAttributes.composer(scope).openPicker();
        await expect(channelsPage.postAttributes.pickerItem(level.name)).toBeVisible();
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
        await channelsPage.postAttributes.composer(scope).stage(always.name);
        await channelsPage.postAttributes.chooseOption('Yes');
        await channelsPage.postAttributes.composer(scope).remove(always.name).click();

        // * Verify the chip is gone and the field is offered again
        await expect(channelsPage.postAttributes.composer(scope).chip(always.name)).toHaveCount(0);
        await channelsPage.postAttributes.composer(scope).openPicker();
        await expect(channelsPage.postAttributes.pickerItem(always.name)).toBeVisible();
        await channelsPage.postAttributes.dismissMenu();

        // # Stage two text fields with values
        await channelsPage.postAttributes.composer(scope).stage(kept.name);
        await channelsPage.postAttributes.composer(scope).input(kept.name).fill('keep me');
        await channelsPage.postAttributes.composer(scope).input(kept.name).press('Enter');
        await channelsPage.postAttributes.composer(scope).stage(dropped.name);
        await channelsPage.postAttributes.composer(scope).input(dropped.name).fill('drop me');
        await channelsPage.postAttributes.composer(scope).input(dropped.name).press('Enter');

        // # Tab from the resting chip to its chip's × (it has one now that it has a value) and press Enter
        await channelsPage.postAttributes.composer(scope).rest(dropped.name).focus();
        await channelsPage.postAttributes.composer(scope).rest(dropped.name).press('Tab');
        await expect(channelsPage.postAttributes.composer(scope).remove(dropped.name)).toBeFocused();
        await channelsPage.postAttributes.composer(scope).remove(dropped.name).press('Enter');

        // * Verify the chip is gone and its field is offered again
        await expect(channelsPage.postAttributes.composer(scope).chip(dropped.name)).toHaveCount(0);
        await channelsPage.postAttributes.composer(scope).openPicker();
        await expect(channelsPage.postAttributes.pickerItem(dropped.name)).toBeVisible();
        await channelsPage.postAttributes.dismissMenu();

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

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const scope = channelsPage.centerView.postCreate.container;

            // * Verify nothing is staged on its own, the always-visible field included
            await expect(channelsPage.postAttributes.composer(scope).chips).toHaveCount(0);

            // # Open the picker
            await channelsPage.postAttributes.composer(scope).openPicker();

            // * Verify the settable fields are offered, the always-visible one among them, and the
            // fields a member may not set, and the one nobody may, are not
            for (const field of [alpha, beta, gamma, delta, always]) {
                await expect(channelsPage.postAttributes.pickerItem(field.name)).toBeVisible();
            }
            await expect(channelsPage.postAttributes.pickerItem(adminsOnly.name)).toHaveCount(0);
            await expect(channelsPage.postAttributes.pickerItem(nobody.name)).toHaveCount(0);

            // * Verify the search box has focus
            const search = channelsPage.postAttributes.pickerSearch;
            await expect(search).toBeFocused();

            // # Search by name, in capitals to show the match ignores case
            await search.fill(`ALPHA_${suffix}`.toUpperCase());

            // * Verify only the matching field is left
            await expect(channelsPage.postAttributes.pickerItem(alpha.name)).toBeVisible();
            await expect(channelsPage.postAttributes.pickerItem(beta.name)).toHaveCount(0);

            // # Search for something every one of the suite's fields matches, then press ArrowDown
            await search.fill(`_${suffix}`);
            await expect(channelsPage.postAttributes.pickerItem(beta.name)).toBeVisible();
            await search.press('ArrowDown');

            // * Verify focus moved into the list
            await expect(channelsPage.postAttributes.menuItems.first()).toBeFocused();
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

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const scope = channelsPage.centerView.postCreate.container;
            const search = channelsPage.postAttributes.pickerSearch;

            // # Open the picker
            await channelsPage.postAttributes.composer(scope).openPicker();
            await expect(search).toBeVisible();

            // # Tap the search box and type one field's name, key by key as a user would: the
            // modal's list must neither close on the tap nor take the letters
            await search.click();
            await search.pressSequentially(`alpha_${suffix}`);

            // * Verify the box shows the search and only the matching field is left
            await expect(search).toHaveValue(`alpha_${suffix}`);
            await expect(channelsPage.postAttributes.pickerItem(alpha.name)).toBeVisible();
            for (const field of [beta, gamma, delta, epsilon, zeta]) {
                await expect(channelsPage.postAttributes.pickerItem(field.name)).toHaveCount(0);
            }

            // # Search for something no field matches
            await search.fill(`nothing_${suffix}`);

            // * Verify the list says so
            await expect(channelsPage.postAttributes.pickerNoResults).toBeVisible();

            // # Search again and pick the field the search found
            await search.fill(`gamma_${suffix}`);
            await channelsPage.postAttributes.pickerItem(gamma.name).click();

            // * Verify the field is staged
            await expect(channelsPage.postAttributes.composer(scope).chip(gamma.name)).toBeVisible();

            // # Open the picker again
            await channelsPage.postAttributes.composer(scope).openPicker();

            // * Verify the search starts empty, with every field not yet staged offered
            await expect(search).toHaveValue('');
            for (const field of [alpha, beta, delta, epsilon, zeta]) {
                await expect(channelsPage.postAttributes.pickerItem(field.name)).toBeVisible();
            }
        } finally {
            await deleteFields(adminClient, created);
        }
    });
});
