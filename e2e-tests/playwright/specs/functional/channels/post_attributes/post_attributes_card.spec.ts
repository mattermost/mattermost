// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PropertyField} from '@mattermost/types/properties';

import {expect, test} from '@mattermost/playwright-lib';

import {
    createField,
    createOverflowFields,
    deleteFields,
    fieldName,
    optionId,
    overflowValues,
    purgeFields,
    setPostValues,
    skipIfNoPostAttributesLicense,
} from './support';

const CHIPS = 'post-attributes-chips';
const OVERFLOW = 'post-attributes-overflow';
const CARD = 'post-attributes-card';

/**
 * @objective Verify hovering the chip row opens a card that reads every attribute the
 * post carries, including the one the row had no room to draw.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('reads every attribute from the hover card, overflow included', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision four ordered fields and set all four on one post, so three of them
    // land in the row and one only exists behind the badge
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET'],
            sortOrder: 1,
        });
        const caveat = await createField(adminClient, fieldName('caveat', suffix), {
            options: ['NOFORN'],
            sortOrder: 2,
        });
        const owner = await createField(adminClient, fieldName('owner', suffix), {
            type: 'user',
            sortOrder: 3,
        });
        const note = await createField(adminClient, fieldName('note', suffix), {
            type: 'text',
            sortOrder: 4,
        });
        created.push(classification, caveat, owner, note);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'four attributes'});
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
            {field_id: caveat.id, value: optionId(caveat, 'NOFORN')},
            {field_id: owner.id, value: user.id},
            {field_id: note.id, value: 'Q3 planning'},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1600, height: 1000});
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const postOnScreen = await channelsPage.centerView.getPostById(post.id);
        const chips = postOnScreen.container.getByTestId(CHIPS);

        // * Verify the row drew the first three on one line and reported the last as a badge
        await expect(chips.getByText('SECRET', {exact: true})).toBeVisible();
        await expect(chips.getByText('NOFORN', {exact: true})).toBeVisible();
        await expect(chips.getByTestId('user-property')).toContainText(user.username);
        await expect(chips.getByText('Q3 planning', {exact: true})).toHaveCount(0);
        await expect(postOnScreen.container.getByTestId(OVERFLOW)).toHaveText('+1');

        // * Verify the badge reads as a count rather than as the glyph "+1". It is
        // `role='img'` with a counted label, so assistive technology is told how many
        // attributes are hidden and never has to interpret the arithmetic.
        await expect(postOnScreen.container.getByRole('img', {name: '1 more attribute'})).toBeVisible();

        // # Hover the row
        await chips.hover();

        // * Verify the card opened
        const card = page.getByTestId(CARD);
        await expect(card).toBeVisible();

        // * Verify the card lists all four attributes, named and valued — the three the
        // row drew and the one only the badge accounted for. This is what the card is
        // for: the row is a summary, and the badge is otherwise unreadable.
        await expect(card.getByRole('listitem')).toHaveCount(4);
        await expect(card.getByRole('listitem').nth(0)).toContainText('SECRET');
        await expect(card.getByRole('listitem').nth(1)).toContainText('NOFORN');
        await expect(card.getByRole('listitem').nth(2)).toContainText(user.username);
        await expect(card.getByRole('listitem').nth(3)).toContainText('Q3 planning');

        // * Verify every row is named after its field, so the values are readable in
        // isolation rather than as a list of bare strings
        for (const field of created) {
            await expect(card.getByText(field.name, {exact: true})).toBeVisible();
        }

        // * Verify the card's one control is reachable by name. `Edit` is the only
        // route from the card into the modal, and a card whose button has no
        // accessible name is a dead end for anything that is not a pointer.
        await expect(card.getByRole('button', {name: 'Edit'})).toBeVisible();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the hover card closes when the pointer leaves it, and that its `Edit`
 * button opens the attributes modal and takes the card away.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('closes when the pointer leaves, and Edit opens the modal', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a select field and set it on a post, with three more attributes behind
    // it: the card opens only while the row has a badge for something it could not draw
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET'],
        });
        const fillers = await createOverflowFields(adminClient, suffix, 3);
        created.push(classification, ...fillers);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'card to modal'});
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
            ...overflowValues(fillers),
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const postOnScreen = await channelsPage.centerView.getPostById(post.id);
        const chips = postOnScreen.container.getByTestId(CHIPS);
        const card = page.getByTestId(CARD);

        // # Hover the row, then move the pointer well away from it and from the card
        await chips.hover();
        await expect(card).toBeVisible();
        await page.mouse.move(5, 5);

        // * Verify the card closed
        await expect(card).toBeHidden();

        // # Open it again and press Edit
        await chips.hover();
        await expect(card).toBeVisible();
        await card.getByRole('button', {name: 'Edit'}).click();

        // * Verify the modal opened on this post's attribute and the card is gone
        await expect(page.locator('#postAttributesModal')).toBeVisible();
        await expect(page.getByTestId(`post-attribute-row-${classification.name}`)).toBeVisible();
        await expect(card).toBeHidden();
    } finally {
        await deleteFields(adminClient, created);
    }
});
