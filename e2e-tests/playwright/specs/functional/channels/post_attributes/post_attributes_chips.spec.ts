// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test} from '@mattermost/playwright-lib';

import {
    HYDRATION_PARAM,
    VALUES_ROUTE,
    createField,
    deleteFields,
    fieldName,
    hoverForTooltip,
    optionId,
    purgeFields,
    recordRequests,
    setPostValues,
    skipIfNoPostAttributesLicense,
} from './support';

const CHIPS = 'post-attributes-chips';
const OVERFLOW = 'post-attributes-overflow';

// One testid per renderer. Asserting on these rather than on text alone is what proves a
// field type reached the renderer its type selects, not merely that something drew.
// `select`, `multiselect` and `rank` deliberately share one — the option-bearing family
// has a single renderer, and the arity cap is what separates them.
const OPTION_CHIP = 'select-property';
const TEXT_CHIP = 'text-property';
const USER_CHIP = 'user-property';
const MULTIUSER_CHIP = 'multiuser-property';

// Colour tokens an option can carry. A chip showing one option with a colour the webapp
// understands (a boards palette name or a six-digit hex) is drawn in it; any other stays neutral.
const RED_TOKEN = 'red';
const BLUE_TOKEN = 'blue';

// The boards palette red (`COLOR_DESCRIPTOR` in board_property_colors.ts) as
// getComputedStyle reports it: #f3a4a0.
const BOARDS_RED = 'rgb(243, 164, 160)';

// The pastel is light enough that the chip's text colour is black.
const BLACK = 'rgb(0, 0, 0)';

// What a chip that lost its background computes to. The neutral is translucent, so
// matching `rgba(` alone would accept it.
const TRANSPARENT = 'rgba(0, 0, 0, 0)';

/**
 * @objective Verify a post's attribute chips are on screen from the channel load alone,
 * without any per-post request for its values.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('renders attribute chips on first paint without fetching values', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision one system-scoped select field and set it on a post
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET', 'UNCLASSIFIED'],
        });
        created.push(classification);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'hydrated post'});
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
        ]);

        // # Start recording requests before the first navigation, since the channel
        // load is where a regression would show
        const {page, channelsPage} = await pw.testBrowser.login(user);
        const valuesRequests = recordRequests(page, VALUES_ROUTE);

        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the chip is on screen with the option's name, not its stored id
        const postOnScreen = await channelsPage.centerView.getPostById(post.id);
        await expect(postOnScreen.container.getByTestId(CHIPS)).toBeVisible();
        await expect(postOnScreen.container.getByText('SECRET', {exact: true})).toBeVisible();

        // * Verify the values arrived on the post itself: nothing asked the per-post
        // values endpoint for them. This is the spec's central claim.
        expect(valuesRequests).toEqual([]);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the channel posts request asks the server to hydrate property values.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('asks the posts endpoint to hydrate', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Arm the wait before the navigation that triggers the fetch
    const {user, team} = await pw.initSetup();
    const {page, channelsPage} = await pw.testBrowser.login(user);
    const hydrated = page.waitForResponse((response) => response.url().includes(HYDRATION_PARAM));

    await channelsPage.goto(team.name);
    await channelsPage.toBeVisible();

    // * Verify a posts request carried the hydration parameter. The wait is the
    // assertion: it resolves on the first matching response and fails the test on the
    // timeout if none arrives.
    await hydrated;
});

/**
 * @objective Verify the whole feature is inert when the flag is off: no hydration
 * parameter is sent and no chips are drawn.
 *
 * @precondition The PostAttributes feature flag is enabled server-side; this test turns
 * it off for one browser only.
 */
test('sends no parameter and draws no chips with the flag off', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a field and set it, so the only reason no chip appears is the flag
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET'],
        });
        created.push(classification);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'unflagged post'});
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);

        // # Turn the flag off for this browser only. Patching the server config would
        // flip it for every spec running in parallel; rewriting the client config
        // response keeps the blast radius to this page.
        await page.route('**/api/v4/config/client?format=old', async (route) => {
            const response = await route.fetch();
            const config = await response.json();

            await route.fulfill({json: {...config, FeatureFlagPostAttributes: 'false'}});
        });

        const hydrationRequests = recordRequests(page, HYDRATION_PARAM);

        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the post rendered but carries no chip row
        const postOnScreen = await channelsPage.centerView.getPostById(post.id);
        await expect(postOnScreen.container).toContainText('unflagged post');
        await expect(postOnScreen.container.getByTestId(CHIPS)).toHaveCount(0);

        // * Verify nothing asked the server to hydrate
        expect(hydrationRequests).toEqual([]);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify chips render in the RHS on both the thread root and a reply.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('renders chips on the RHS root and on a reply', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a field, then set it on both a root post and its reply
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET', 'UNCLASSIFIED'],
        });
        created.push(classification);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createTestPost({channel_id: channel.id, message: 'thread root'});
        const reply = await userClient.createTestPost({
            channel_id: channel.id,
            root_id: root.id,
            message: 'thread reply',
        });

        await setPostValues(adminClient, root.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
        ]);
        await setPostValues(adminClient, reply.id, [
            {field_id: classification.id, value: optionId(classification, 'UNCLASSIFIED')},
        ]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the chip is on the root in the centre channel
        const rootInCenter = await channelsPage.centerView.getPostById(root.id);
        await expect(rootInCenter.container.getByText('SECRET', {exact: true})).toBeVisible();

        // # Open the thread in the RHS
        await rootInCenter.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the same root carries its chip in the RHS. A value set on a reply has
        // never been gated to roots server-side, so gating it here would make it
        // permanently invisible.
        const rootInRhs = await channelsPage.sidebarRight.getPostById(root.id);
        await expect(rootInRhs.container.getByText('SECRET', {exact: true})).toBeVisible();

        // * Verify the reply carries its own, different chip
        const replyInRhs = await channelsPage.sidebarRight.getPostById(reply.id);
        await expect(replyInRhs.container.getByText('UNCLASSIFIED', {exact: true})).toBeVisible();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the row stops at three chips and reports the rest as an overflow badge,
 * and that three attributes need no badge at all.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('renders three chips and a +1 badge for four set fields', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision four ordered fields, set three of them on one post and all four on another
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const first = await createField(adminClient, fieldName('first', suffix), {
            options: ['SECRET'],
            sortOrder: 1,
        });
        const second = await createField(adminClient, fieldName('second', suffix), {
            options: ['NOFORN'],
            sortOrder: 2,
        });
        const third = await createField(adminClient, fieldName('third', suffix), {
            options: ['ORCON'],
            sortOrder: 3,
        });
        const fourth = await createField(adminClient, fieldName('fourth', suffix), {
            options: ['RELIDO'],
            sortOrder: 4,
        });
        created.push(first, second, third, fourth);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const three = await userClient.createTestPost({channel_id: channel.id, message: 'three attributes'});
        await setPostValues(adminClient, three.id, [
            {field_id: first.id, value: optionId(first, 'SECRET')},
            {field_id: second.id, value: optionId(second, 'NOFORN')},
            {field_id: third.id, value: optionId(third, 'ORCON')},
        ]);
        const four = await userClient.createTestPost({channel_id: channel.id, message: 'four attributes'});
        await setPostValues(adminClient, four.id, [
            {field_id: first.id, value: optionId(first, 'SECRET')},
            {field_id: second.id, value: optionId(second, 'NOFORN')},
            {field_id: third.id, value: optionId(third, 'ORCON')},
            {field_id: fourth.id, value: optionId(fourth, 'RELIDO')},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1600, height: 1000});
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify three attributes drew three chips, in sort_order, and no badge
        const threeOnScreen = await channelsPage.centerView.getPostById(three.id);
        await expect(threeOnScreen.container.getByTestId(OPTION_CHIP)).toHaveText(['SECRET', 'NOFORN', 'ORCON']);
        await expect(threeOnScreen.container.getByTestId(OVERFLOW)).toHaveCount(0);

        // * Verify the fourth attribute became the badge rather than a fourth chip
        const fourOnScreen = await channelsPage.centerView.getPostById(four.id);
        await expect(fourOnScreen.container.getByTestId(OPTION_CHIP)).toHaveText(['SECRET', 'NOFORN', 'ORCON']);
        await expect(fourOnScreen.container.getByText('RELIDO', {exact: true})).toHaveCount(0);
        await expect(fourOnScreen.container.getByTestId(OVERFLOW)).toHaveText('+1');
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a field that applies but holds no value draws nothing.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws no chip for a field that is not set', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision two fields and set only one of them
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const set = await createField(adminClient, fieldName('set', suffix), {options: ['SECRET'], sortOrder: 1});
        const unset = await createField(adminClient, fieldName('unset', suffix), {
            options: ['NOFORN'],
            visibility: 'when_set',
            sortOrder: 2,
        });
        created.push(set, unset);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'one of two set'});
        await setPostValues(adminClient, post.id, [{field_id: set.id, value: optionId(set, 'SECRET')}]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const postOnScreen = await channelsPage.centerView.getPostById(post.id);

        // * Verify the set field drew its chip
        await expect(postOnScreen.container.getByText('SECRET', {exact: true})).toBeVisible();

        // * Verify the unset field drew nothing at all — no placeholder, and no slot
        // spent that would push a later attribute into the overflow badge
        await expect(postOnScreen.container.getByText('NOFORN', {exact: true})).toHaveCount(0);
        await expect(postOnScreen.container.getByTestId(OVERFLOW)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a value changed elsewhere reaches an open channel over the websocket,
 * without a reload.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('updates a chip when another session changes the value', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a field, set it, and open the channel
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET', 'UNCLASSIFIED'],
        });
        created.push(classification);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'about to change'});
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
        ]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const postOnScreen = await channelsPage.centerView.getPostById(post.id);
        await expect(postOnScreen.container.getByText('SECRET', {exact: true})).toBeVisible();

        // # Change the value from another session entirely
        await setPostValues(adminClient, post.id, [
            {field_id: classification.id, value: optionId(classification, 'UNCLASSIFIED')},
        ]);

        // * Verify the chip followed without a reload. This is why the row reads the
        // property values slice rather than the post's metadata: the websocket event
        // lands in that slice, and nothing re-delivers the post.
        await expect(postOnScreen.container.getByText('UNCLASSIFIED', {exact: true})).toBeVisible();
        await expect(postOnScreen.container.getByText('SECRET', {exact: true})).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify each field type that has a renderer draws its chip through that
 * renderer, showing resolved content rather than the stored value.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('renders every single-chip field type through its own renderer', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision one field of each type that draws exactly one chip
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text'});
        const classification = await createField(adminClient, fieldName('classification', suffix), {
            options: ['SECRET'],
        });
        const priority = await createField(adminClient, fieldName('priority', suffix), {
            type: 'rank',
            options: ['HIGH'],
        });
        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'user'});
        created.push(note, classification, priority, owner);

        // # Give each field its own post, so every post draws exactly one chip and the
        // two-chip budget never enters into it
        const channel = await adminClient.getChannelByName(team.id, 'town-square');

        const textPost = await userClient.createTestPost({channel_id: channel.id, message: 'text field'});
        await setPostValues(adminClient, textPost.id, [{field_id: note.id, value: 'Q3 planning'}]);

        const selectPost = await userClient.createTestPost({channel_id: channel.id, message: 'select field'});
        await setPostValues(adminClient, selectPost.id, [
            {field_id: classification.id, value: optionId(classification, 'SECRET')},
        ]);

        const rankPost = await userClient.createTestPost({channel_id: channel.id, message: 'rank field'});
        await setPostValues(adminClient, rankPost.id, [{field_id: priority.id, value: optionId(priority, 'HIGH')}]);

        const userPost = await userClient.createTestPost({channel_id: channel.id, message: 'user field'});
        await setPostValues(adminClient, userPost.id, [{field_id: owner.id, value: user.id}]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify a text field renders its stored string through the text renderer
        const textOnScreen = await channelsPage.centerView.getPostById(textPost.id);
        const textChip = textOnScreen.container.getByTestId(TEXT_CHIP);

        await expect(textChip).toHaveText('Q3 planning');

        // * Verify a select renders the option's name, never the stored option id
        const selectOnScreen = await channelsPage.centerView.getPostById(selectPost.id);
        const selectChip = selectOnScreen.container.getByTestId(OPTION_CHIP);

        await expect(selectChip).toHaveText('SECRET');

        // * Verify the text value is drawn as the same chip as an option, in the same
        // neutral. Neither field carries a colour, so comparing the two against each
        // other pins them together without naming a value that changes with the theme.
        const neutralBackground = await selectChip.evaluate((el: Element) => getComputedStyle(el).backgroundColor);

        await expect(textChip).toHaveCSS('background-color', neutralBackground);
        await expect(textChip).toHaveCSS(
            'border-radius',
            await selectChip.evaluate((el: Element) => getComputedStyle(el).borderRadius),
        );
        await expect(textChip).toHaveCSS(
            'font-weight',
            await selectChip.evaluate((el: Element) => getComputedStyle(el).fontWeight),
        );
        await expect(textChip).toHaveCSS(
            'padding',
            await selectChip.evaluate((el: Element) => getComputedStyle(el).padding),
        );

        // * Verify a rank goes through that same option renderer and draws one chip
        const rankOnScreen = await channelsPage.centerView.getPostById(rankPost.id);
        await expect(rankOnScreen.container.getByTestId(OPTION_CHIP)).toHaveText('HIGH');

        // * Verify a user field resolves the id to a name. TeammateNameDisplay is
        // 'username' in the E2E config baseline, so that is what it resolves to.
        const userOnScreen = await channelsPage.centerView.getPostById(userPost.id);
        const userChip = userOnScreen.container.getByTestId(USER_CHIP);

        await expect(userChip).toContainText(user.username);
        await expect(userChip).not.toContainText(user.id);

        // * Verify the chip carries the avatar beside the name. A user value is the one
        // chip that is not text alone, and the name assertion above would hold without it.
        await expect(userChip.locator('img')).toBeVisible();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a multiselect draws one chip for the attribute, with its stored entries
 * joined, where the other option-bearing types draw exactly one label.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('renders one chip for a multiselect with its entries joined', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a multiselect and set two of its options on a post
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const caveats = await createField(adminClient, fieldName('caveats', suffix), {
            type: 'multiselect',
            options: [
                {name: 'NOFORN', color: RED_TOKEN},
                {name: 'ORCON', color: BLUE_TOKEN},
            ],
        });
        created.push(caveats);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: 'two caveats'});
        await setPostValues(adminClient, post.id, [
            {field_id: caveats.id, value: [optionId(caveats, 'NOFORN'), optionId(caveats, 'ORCON')]},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const postOnScreen = await channelsPage.centerView.getPostById(post.id);

        // * Verify both entries are in one chip, joined as a unit list (no "and"), with the same
        // text in its tooltip, after the attribute's name
        const joined = postOnScreen.container.getByTestId(OPTION_CHIP);
        await expect(joined).toHaveCount(1);
        await expect(joined).toHaveText('NOFORN, ORCON');
        await expect(joined).not.toHaveAttribute('title', /./);
        await expect(await hoverForTooltip(page, joined)).toHaveText(`${caveats.name}: NOFORN, ORCON`);

        // * Verify the chip is neutral although its options carry different colours, and
        // carries no inline style that could colour it
        await expect(joined).toHaveCSS('background-color', /^rgba\(/);
        await expect(joined).not.toHaveCSS('background-color', TRANSPARENT);
        await expect(joined).not.toHaveAttribute('style', /./);

        // * Verify one attribute is one slot, leaving nothing to overflow
        await expect(postOnScreen.container.getByTestId(OVERFLOW)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify an option chip is drawn in its colour, and stays neutral when its option has
 * no colour or one the webapp does not know.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'draws an option chip in its colour, and in the neutral when it has none or an unknown one',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision one select carrying a palette colour, a hex colour, no colour, and a token
        // nothing recognises. The server stores options as opaque maps, so the colours round-trip
        // exactly as written.
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const classification = await createField(adminClient, fieldName('classification', suffix), {
                options: [
                    {name: 'SECRET', color: RED_TOKEN},
                    'PLAIN',
                    {name: 'ODD', color: 'chartreuse'},
                    {name: 'HEX', color: '#C8102E'},
                ],
            });
            created.push(classification);

            // # One post per option, so each draws a single chip
            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const chipFor: Record<string, string> = {};

            for (const name of ['SECRET', 'PLAIN', 'ODD', 'HEX']) {
                const post = await userClient.createTestPost({channel_id: channel.id, message: `option ${name}`});
                await setPostValues(adminClient, post.id, [
                    {field_id: classification.id, value: optionId(classification, name)},
                ]);
                chipFor[name] = post.id;
            }

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            const chipOf = async (name: string) => {
                const onScreen = await channelsPage.centerView.getPostById(chipFor[name]);
                const chip = onScreen.container.getByTestId(OPTION_CHIP);
                await expect(chip).toHaveText(name);
                return chip;
            };

            // * Verify the chip of an option with no colour draws in a translucent neutral. The alpha
            // channel is the tell: coloured backgrounds are opaque, the neutral is a theme token at a
            // low alpha, so this holds whatever theme the account is on.
            const plainChip = await chipOf('PLAIN');
            await expect(plainChip).toHaveCSS('background-color', /^rgba\(/);
            await expect(plainChip).not.toHaveCSS('background-color', TRANSPARENT);
            await expect(plainChip).not.toHaveAttribute('style', /./);

            const neutralBackground = await plainChip.evaluate((el: Element) => getComputedStyle(el).backgroundColor);
            const neutralForeground = await plainChip.evaluate((el: Element) => getComputedStyle(el).color);

            // * Verify an option with an unknown colour draws the same neutral, with no inline style
            const oddChip = await chipOf('ODD');
            await expect(oddChip).toHaveCSS('background-color', neutralBackground);
            await expect(oddChip).toHaveCSS('color', neutralForeground);
            await expect(oddChip).not.toHaveAttribute('style', /./);

            // * Verify a palette colour draws the boards background, with black text
            const secretChip = await chipOf('SECRET');
            await expect(secretChip).toHaveCSS('background-color', BOARDS_RED);
            await expect(secretChip).toHaveCSS('color', BLACK);

            // * Verify a hex colour draws as written, with white text
            const hexChip = await chipOf('HEX');
            await expect(hexChip).toHaveCSS('background-color', 'rgb(200, 16, 46)');
            await expect(hexChip).toHaveCSS('color', 'rgb(255, 255, 255)');
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify a multiselect with two values is one chip whose text joins them with
 * commas and no "and"; from three values up it reads "{first} + N more", with every value in
 * its tooltip, and only the first value gives way when it is long, so the count always shows.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'joins two multiselect values into one chip and counts the rest from three',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision a multiselect and posts that set two, three and five of its options, the
        // last one starting with a long option
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const tags = await createField(adminClient, fieldName('tags', suffix), {
                type: 'multiselect',
                options: ['API', 'Webapp', 'Search', 'A rather long option label', 'Another rather long option label'],
            });
            created.push(tags);

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const two = await userClient.createTestPost({channel_id: channel.id, message: `two values ${suffix}`});
            await setPostValues(adminClient, two.id, [
                {field_id: tags.id, value: ['API', 'Webapp'].map((name) => optionId(tags, name))},
            ]);
            const three = await userClient.createTestPost({channel_id: channel.id, message: `three values ${suffix}`});
            await setPostValues(adminClient, three.id, [
                {field_id: tags.id, value: ['API', 'Webapp', 'Search'].map((name) => optionId(tags, name))},
            ]);
            const long = await userClient.createTestPost({channel_id: channel.id, message: `five values ${suffix}`});
            await setPostValues(adminClient, long.id, [
                {
                    field_id: tags.id,
                    value: [
                        'A rather long option label',
                        'Another rather long option label',
                        'API',
                        'Webapp',
                        'Search',
                    ].map((name) => optionId(tags, name)),
                },
            ]);

            // # Open the channel
            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // * Verify two values are one chip, joined with commas and no "and", and the tooltip is
            // the same text after the attribute's name
            const twoOnScreen = await channelsPage.centerView.getPostById(two.id);
            const joined = twoOnScreen.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP);
            await expect(joined).toHaveCount(1);
            await expect(joined).toHaveText('API, Webapp');
            await expect(joined).not.toContainText(' and ');
            await expect(await hoverForTooltip(page, joined)).toHaveText(`${tags.name}: API, Webapp`);
            await expect(joined.locator('.PostAttributeChip__usersMore')).toHaveCount(0);

            // * Verify three values are one chip reading the first and a count, with all three in the tooltip
            const threeOnScreen = await channelsPage.centerView.getPostById(three.id);
            const counted = threeOnScreen.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP);
            await expect(counted).toHaveCount(1);
            await expect(counted).toHaveText('API + 2 more');
            await expect(await hoverForTooltip(page, counted)).toHaveText(`${tags.name}: API, Webapp, Search`);

            // * Verify a long first value is cut short inside the 124px cap while "+ 4 more" is
            // whole and inside the chip's right edge, with every value in the tooltip
            const longOnScreen = await channelsPage.centerView.getPostById(long.id);
            const capped = longOnScreen.container.getByTestId(CHIPS).getByTestId(OPTION_CHIP);
            await expect(capped).toHaveCount(1);
            const cappedTooltip = await hoverForTooltip(page, capped);
            await expect(cappedTooltip).toContainText('Another rather long option label');
            await expect(cappedTooltip).toContainText('Search');
            const more = capped.locator('.PostAttributeChip__usersMore');
            const name = capped.locator('.PostAttributeChip__userName');
            await expect(more).toHaveText('+ 4 more');
            await expect(name).toHaveText('A rather long option label');
            const box = await capped.boundingBox();
            expect(box!.width).toBeLessThanOrEqual(124.5);
            const moreBox = await more.boundingBox();
            expect(moreBox!.x + moreBox!.width).toBeLessThanOrEqual(box!.x + box!.width + 0.5);
            expect(await more.evaluate((element: Element) => element.scrollWidth <= element.clientWidth)).toBe(true);
            expect(await name.evaluate((element: Element) => element.scrollWidth > element.clientWidth)).toBe(true);
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify a multiuser attribute is one chip: the first person and a count of the
 * others with two avatars, and the plain user chip when it names one person.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws a multiuser attribute as one chip with a stack of avatars', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision a multiuser field, three people (the first with a name too long for the chip), and a post naming all three and one naming one
    const {adminClient, user, userClient, team} = await pw.initSetup();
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

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const three = await userClient.createTestPost({channel_id: channel.id, message: `three people ${suffix}`});
        await setPostValues(adminClient, three.id, [{field_id: reviewers.id, value: people.map((p) => p.id)}]);
        const one = await userClient.createTestPost({channel_id: channel.id, message: `one person ${suffix}`});
        await setPostValues(adminClient, one.id, [{field_id: reviewers.id, value: [people[0].id]}]);

        // # Open the channel
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify three people are one chip: the first name, the count of the rest, and two avatars
        const threeOnScreen = await channelsPage.centerView.getPostById(three.id);
        const stacked = threeOnScreen.container.getByTestId(CHIPS).getByTestId(MULTIUSER_CHIP);
        await expect(stacked).toHaveCount(1);
        await expect(stacked).toHaveText(`${people[0].username} + 2 more`);
        await expect(stacked.locator('img')).toHaveCount(2);

        // * Verify its tooltip names every person, the attribute first
        const everyone = await hoverForTooltip(page, stacked);
        await expect(everyone).toContainText(`${reviewers.name}: `);
        for (const person of people) {
            await expect(everyone).toContainText(person.username);
        }

        // * Verify only the name gives way: "+ 2 more" is whole, inside the chip's right edge, and
        // the first name is cut short
        const more = stacked.locator('.PostAttributeChip__usersMore');
        const name = stacked.locator('.PostAttributeChip__userName');
        await expect(more).toHaveText('+ 2 more');
        const chipBox = await stacked.boundingBox();
        const moreBox = await more.boundingBox();
        expect(moreBox!.x + moreBox!.width).toBeLessThanOrEqual(chipBox!.x + chipBox!.width + 0.5);
        expect(await more.evaluate((element: Element) => element.scrollWidth <= element.clientWidth)).toBe(true);
        expect(await name.evaluate((element: Element) => element.scrollWidth > element.clientWidth)).toBe(true);

        // * Verify one person is the plain user chip, with one avatar
        const oneOnScreen = await channelsPage.centerView.getPostById(one.id);
        const single = oneOnScreen.container.getByTestId(CHIPS).getByTestId(USER_CHIP);
        await expect(single).toHaveCount(1);
        await expect(single).toContainText(people[0].username);
        await expect(oneOnScreen.container.getByTestId(CHIPS).getByTestId(MULTIUSER_CHIP)).toHaveCount(0);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a several-people chip is capped at 160px, wider than the 124px of other
 * chips, in the centre channel and in the thread sidebar alike; both avatars and "+ N more"
 * show in either place.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'caps a multiuser chip at 160px in the centre and in the thread sidebar',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision a multiuser field, three people (the first with a long name) and a post naming them
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];
        const collapsedThreads = (await adminClient.getConfig()).ServiceSettings.CollapsedThreads;

        try {
            await purgeFields(adminClient);
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

            const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {type: 'multiuser'});
            created.push(reviewers);

            const people = [];
            for (const name of ['alexandrina', 'bob', 'carol']) {
                const person = await adminClient.createUser(await pw.random.user(name), '', '');
                await adminClient.addToTeam(team.id, person.id);
                people.push(person);
            }

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const post = await userClient.createTestPost({channel_id: channel.id, message: `three people ${suffix}`});
            await setPostValues(adminClient, post.id, [{field_id: reviewers.id, value: people.map((p) => p.id)}]);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize({width: 1600, height: 1000});
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // * Verify the chip in the centre is wider than 124px and at most 160px, with the
            // name cut short and "+ 2 more" whole
            const onScreen = await channelsPage.centerView.getPostById(post.id);
            const centreChip = onScreen.container.getByTestId(CHIPS).getByTestId(MULTIUSER_CHIP);
            await expect(centreChip.locator('img')).toHaveCount(2);
            const centreBox = await centreChip.boundingBox();
            expect(centreBox!.width).toBeGreaterThan(124.5);
            expect(centreBox!.width).toBeLessThanOrEqual(160.5);
            await expect(centreChip.locator('.PostAttributeChip__usersMore')).toHaveText('+ 2 more');
            expect(
                await centreChip
                    .locator('.PostAttributeChip__userName')
                    .evaluate((element: Element) => element.scrollWidth > element.clientWidth),
            ).toBe(true);

            // # Open the post in the thread sidebar
            await onScreen.openAThread();
            await channelsPage.sidebarRight.toBeVisible();

            // * Verify the same chip in the thread sidebar has the same cap: the measured fit, not
            // a narrower cap, is what makes room there. Both avatars and "+ 2 more" stay whole
            // inside its right edge
            const inRhs = await channelsPage.sidebarRight.getPostById(post.id);
            const rhsChip = inRhs.container.getByTestId(CHIPS).getByTestId(MULTIUSER_CHIP);
            await expect(rhsChip.locator('img')).toHaveCount(2);
            const rhsBox = await rhsChip.boundingBox();
            expect(rhsBox!.width).toBeGreaterThan(124.5);
            expect(rhsBox!.width).toBeLessThanOrEqual(160.5);
            const rhsMore = rhsChip.locator('.PostAttributeChip__usersMore');
            await expect(rhsMore).toHaveText('+ 2 more');
            const rhsMoreBox = await rhsMore.boundingBox();
            expect(rhsMoreBox!.x + rhsMoreBox!.width).toBeLessThanOrEqual(rhsBox!.x + rhsBox!.width + 0.5);
        } finally {
            await deleteFields(adminClient, created);
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
        }
    },
);

/**
 * @objective Verify the overflow badge counts attributes, not values: a post with five
 * visible attributes, the first a five-value multiselect, shows three chips and "+2", and the
 * badge's accessible name says attributes.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('counts attributes, not values, in the overflow badge', {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision five attributes, the first a five-value multiselect, and a post that sets all five
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const tags = await createField(adminClient, fieldName('tags', suffix), {
            type: 'multiselect',
            options: ['One', 'Two', 'Three', 'Four', 'Five'],
            sortOrder: 1,
        });
        const level = await createField(adminClient, fieldName('level', suffix), {options: ['Low'], sortOrder: 2});
        const area = await createField(adminClient, fieldName('area', suffix), {options: ['Core'], sortOrder: 3});
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 4});
        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'text', sortOrder: 5});
        created.push(tags, level, area, note, owner);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await userClient.createTestPost({channel_id: channel.id, message: `five attributes ${suffix}`});
        await setPostValues(adminClient, post.id, [
            {field_id: tags.id, value: ['One', 'Two', 'Three', 'Four', 'Five'].map((name) => optionId(tags, name))},
            {field_id: level.id, value: optionId(level, 'Low')},
            {field_id: area.id, value: optionId(area, 'Core')},
            {field_id: note.id, value: 'a note'},
            {field_id: owner.id, value: 'an owner'},
        ]);

        // # Open the channel
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1600, height: 1000});
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify three chips show, the multiselect as one, and the badge counts the two attributes after
        const onScreen = await channelsPage.centerView.getPostById(post.id);
        const chips = onScreen.container.getByTestId(CHIPS);
        await expect(chips.getByTestId(OPTION_CHIP)).toHaveText(['One + 4 more', 'Low', 'Core']);
        await expect(chips.getByTestId(OVERFLOW)).toHaveText('+2');

        // * Verify the badge's accessible name counts attributes
        await expect(chips.getByTestId(OVERFLOW)).toHaveAccessibleName('2 more attributes');
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify a reply's chip row in the thread sidebar at a 1600x1000 window stays
 * inside the post's body and on one line: two capped chips and the overflow badge share the
 * same top, and none runs past the body's right edge.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test("keeps a reply's chips inside the thread sidebar", {tag: '@post_attributes'}, async ({pw}) => {
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const collapsedThreads = (await adminClient.getConfig()).ServiceSettings.CollapsedThreads;

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED}});

        const tags = await createField(adminClient, fieldName('tags', suffix), {
            type: 'multiselect',
            options: ['API', 'Webapp', 'Search', 'Notifications', 'Permissions'],
            sortOrder: 1,
        });
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 2});
        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {
            type: 'multiuser',
            sortOrder: 3,
        });
        const extra = await createField(adminClient, fieldName('extra', suffix), {options: ['Core'], sortOrder: 4});
        created.push(tags, note, reviewers, extra);

        const people = [];
        for (const name of ['alice', 'bob']) {
            const person = await adminClient.createUser(await pw.random.user(name), '', '');
            await adminClient.addToTeam(team.id, person.id);
            people.push(person.id);
        }

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const root = await userClient.createTestPost({channel_id: channel.id, message: `root ${suffix}`});
        const reply = await userClient.createTestPost({
            channel_id: channel.id,
            message: `reply ${suffix}`,
            root_id: root.id,
        });
        await setPostValues(adminClient, reply.id, [
            {
                field_id: tags.id,
                value: ['API', 'Webapp', 'Search', 'Notifications', 'Permissions'].map((n) => optionId(tags, n)),
            },
            {field_id: note.id, value: 'a text value that is longer than a chip is allowed to be'},
            {field_id: reviewers.id, value: people},
            {field_id: extra.id, value: optionId(extra, 'Core')},
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize({width: 1600, height: 1000});
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // # Open the thread
        const rootOnScreen = await channelsPage.centerView.getPostById(root.id);
        await rootOnScreen.openAThread();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the reply shows two capped chips and the badge, all on one line, and none runs past the right edge of its post
        const replyInRhs = await channelsPage.sidebarRight.getPostById(reply.id);
        const row = replyInRhs.container.getByTestId(CHIPS);
        await expect(row).toBeVisible();

        const postBox = await replyInRhs.container.boundingBox();
        const chipBoxes = await row.locator('.PostAttributeChip').evaluateAll((chips: Element[]) => {
            return chips.map((chip) => chip.getBoundingClientRect().right);
        });
        expect(chipBoxes.length).toBeGreaterThan(0);

        const items = await row.evaluate((element: Element) => {
            return Array.from(element.children).map((child) => child.getBoundingClientRect().top);
        });
        expect(items).toHaveLength(3);
        expect(new Set(items).size).toBe(1);
        await expect(row.getByTestId(OVERFLOW)).toHaveText('+2');

        for (const right of chipBoxes) {
            expect(right).toBeLessThanOrEqual(postBox!.x + postBox!.width + 0.5);
        }

        const badgeRight = await row
            .getByTestId(OVERFLOW)
            .evaluate((badge: Element) => badge.getBoundingClientRect().right);
        expect(badgeRight).toBeLessThanOrEqual(postBox!.x + postBox!.width + 0.5);
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
    }
});
