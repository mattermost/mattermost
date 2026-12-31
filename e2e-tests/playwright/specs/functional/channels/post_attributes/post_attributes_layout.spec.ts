// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import type {PropertyField} from '@mattermost/types/properties';

import {PlaywrightClient4, expect, test, testConfig} from '@mattermost/playwright-lib';
import type {ChannelsPost} from '@mattermost/playwright-lib';

import {
    countLoads,
    createField,
    createOverflowFields,
    createPostWithValues,
    deleteFields,
    fieldName,
    hoverForTooltip,
    optionId,
    overflowValues,
    purgeFields,
    setPostValues,
    skipIfNoPostAttributesLicense,
} from './support';

const CHIPS = 'post-attributes-chips';
const OVERFLOW = 'post-attributes-overflow';
const CARD = 'post-attributes-card';
const OPTION_CHIP = 'select-property';
const TEXT_CHIP = 'text-property';
const USER_CHIP = 'user-property';
const MULTIUSER_CHIP = 'multiuser-property';

// The height of a chip under a post, and of the BOT, Important, Urgent and burn-on-read tags
// in a post header.
const CHIP_HEIGHT = 18;

// The one gap between neighbouring items of a post header.
const HEADER_GAP = 6;

// A post list this wide or wider puts the chips on the header row after the time, and a
// narrower one gives them a line under the name. At a 1600px window the centre channel with
// the thread panel open is about 930px wide, the thread panel about 390px wide and, once
// expanded, about 950px wide.
const WIDE_WINDOW = {width: 1600, height: 1000};

async function boxOf(locator: Locator) {
    const box = await locator.boundingBox();
    expect(box, 'the element has a box on screen').not.toBeNull();

    return box!;
}

function centreOf(box: {y: number; height: number}) {
    return box.y + box.height / 2;
}

/**
 * Where a post's chips are in its header: on the time's row after the time, or on a line
 * under the name.
 */
async function placementOf(post: ChannelsPost) {
    const chips = await boxOf(post.container.getByTestId(CHIPS));
    const time = await boxOf(post.container.locator('.post__time').first());
    const name = await boxOf(post.container.locator('.user-popover').first());

    if (Math.abs(centreOf(chips) - centreOf(time)) <= 3 && chips.x >= time.x + time.width) {
        return 'on the time row';
    }

    if (chips.y >= name.y + name.height) {
        return 'under the name';
    }

    return 'somewhere else';
}

/**
 * The client rectangle of every line of the message's first paragraph, from the first line to
 * the last.
 */
async function messageLines(post: ChannelsPost) {
    return post.container
        .locator('.post-message__text p')
        .first()
        .evaluate((paragraph: Element) => {
            const range = document.createRange();
            range.selectNodeContents(paragraph);

            return Array.from(range.getClientRects()).map((rect) => ({
                x: rect.x,
                y: rect.y,
                right: rect.right,
                height: rect.height,
            }));
        });
}

/**
 * @objective Verify a post's chips sit on the time row when its list is wide and on their own
 * line under the name when it is narrow, decided by each list on its own: opening the thread,
 * expanding it and closing it move the chips in the thread panel without a reload.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'puts the chips after the time in a wide list and under the name in a narrow one',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await pw.ensureLicense();
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision three attributes and set them on one post
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const level = await createField(adminClient, fieldName('level', suffix), {
                options: ['SECRET'],
                sortOrder: 1,
            });
            const caveat = await createField(adminClient, fieldName('caveat', suffix), {
                options: ['NOFORN'],
                sortOrder: 2,
            });
            const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 3});
            created.push(level, caveat, note);

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const root = await userClient.createTestPost({channel_id: channel.id, message: `placement ${suffix}`});
            await setPostValues(adminClient, root.id, [
                {field_id: level.id, value: optionId(level, 'SECRET')},
                {field_id: caveat.id, value: optionId(caveat, 'NOFORN')},
                {field_id: note.id, value: 'Q3 planning'},
            ]);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize(WIDE_WINDOW);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // * Verify that with the thread closed the chips are on the time row, after the time
            const inCentre = await channelsPage.centerView.getPostById(root.id);
            await expect(inCentre.container.getByTestId(OPTION_CHIP)).toHaveCount(2);
            await expect.poll(() => placementOf(inCentre)).toBe('on the time row');

            // # Open the thread
            const loads = countLoads(page);
            await inCentre.reply();
            await channelsPage.sidebarRight.toBeVisible();

            // * Verify the thread panel's chips are on a line under the name, and the centre
            // channel, still wide enough, keeps them on the time row
            const inPanel = await channelsPage.sidebarRight.getPostById(root.id);
            await expect.poll(() => placementOf(inPanel)).toBe('under the name');
            await expect.poll(() => placementOf(inCentre)).toBe('on the time row');

            // # Expand the thread panel
            await channelsPage.sidebarRight.expand();

            // * Verify the thread panel's chips moved to the time row
            await expect.poll(() => placementOf(inPanel)).toBe('on the time row');

            // # Collapse it again
            await channelsPage.sidebarRight.collapse();

            // * Verify they went back under the name
            await expect.poll(() => placementOf(inPanel)).toBe('under the name');

            // * Verify none of it reloaded the page
            expect(loads()).toBe(0);
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify five attributes in a narrow thread panel stay on one line: the row is one
 * chip tall, the chips that do not fit are counted in a "+N", and hovering the row opens the
 * card that lists all five.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'keeps five attributes on one line with a +N in the thread panel and opens the card on hover',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await pw.ensureLicense();
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision five attributes and set them on one post
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            const fields = await createOverflowFields(adminClient, suffix, 5);
            created.push(...fields);

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const root = await userClient.createTestPost({channel_id: channel.id, message: `five ${suffix}`});
            await setPostValues(adminClient, root.id, overflowValues(fields));

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize(WIDE_WINDOW);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // # Open the thread
            const inCentre = await channelsPage.centerView.getPostById(root.id);
            await inCentre.reply();
            await channelsPage.sidebarRight.toBeVisible();

            const inPanel = await channelsPage.sidebarRight.getPostById(root.id);
            const row = inPanel.container.getByTestId(CHIPS);
            const chips = row.getByTestId(OPTION_CHIP);
            const badge = row.getByTestId(OVERFLOW);
            await expect(row).toBeVisible();

            // * Verify the row is one chip tall, with every item on the same top: one line
            const shown = await chips.count();
            expect(shown).toBeGreaterThan(0);
            expect(shown).toBeLessThanOrEqual(3);

            const rowBox = await boxOf(row);
            const chipBox = await boxOf(chips.first());
            expect(Math.abs(rowBox.height - chipBox.height)).toBeLessThanOrEqual(0.5);
            expect(Math.abs(chipBox.height - CHIP_HEIGHT)).toBeLessThanOrEqual(0.5);

            const tops = await row.evaluate((element: Element) => {
                return Array.from(element.children).map((child) => Math.round(child.getBoundingClientRect().top));
            });
            expect(tops).toHaveLength(shown + 1);
            expect(new Set(tops).size).toBe(1);

            // * Verify the "+N" counts the attributes that did not fit
            await expect(badge).toBeVisible();
            await expect(badge).toHaveText(`+${5 - shown}`);

            // * Verify the chips have no tooltip of their own while the card has the rest
            await chips.first().hover();

            // # Rest on the chip longer than a tooltip takes to open, so a tooltip that
            // should not be there has had its chance to appear
            await page.waitForTimeout(1000);
            await expect(page.getByRole('tooltip')).toHaveCount(0);

            // # Hover the row
            await page.mouse.move(0, 0);
            await row.hover();

            // * Verify the card opened and lists all five attributes
            const card = page.getByTestId(CARD);
            await expect(card).toBeVisible();
            await expect(card.getByRole('listitem')).toHaveCount(5);
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify a consecutive post by the same user keeps its chips on a line of their own
 * above the message in a wide list, where a post with a name would have them on the time row,
 * and that the chips answer the pointer there.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('puts the chips of a consecutive post above its message', {tag: '@post_attributes'}, async ({pw}) => {
    await pw.ensureLicense();
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision an attribute and post twice as the same user, the second post with a value
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['SECRET']});
        created.push(level);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        await userClient.createTestPost({channel_id: channel.id, message: `first ${suffix}`});
        const second = await userClient.createTestPost({channel_id: channel.id, message: `second ${suffix}`});
        await setPostValues(adminClient, second.id, [{field_id: level.id, value: optionId(level, 'SECRET')}]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize(WIDE_WINDOW);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const post = await channelsPage.centerView.getPostById(second.id);

        // * Verify the post continues the one before it, so it has no name of its own
        await expect(post.container).toHaveClass(/same--user/);

        // * Verify the chips are on their own line above the message, at the message's left edge
        const chips = await boxOf(post.container.getByTestId(CHIPS));
        const [firstLine] = await messageLines(post);
        expect(chips.y + chips.height).toBeLessThanOrEqual(firstLine.y + 1);
        expect(Math.abs(chips.x - firstLine.x)).toBeLessThanOrEqual(1);

        // * Verify the chip answers the pointer: hovering it opens its tooltip
        const tooltip = await hoverForTooltip(page, post.container.getByTestId(OPTION_CHIP));
        await expect(tooltip).toHaveText(`${level.name}: SECRET`);
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the row with a "+N" is a tab stop that opens the card when it takes focus
 * and closes it on Escape, and that a row with nothing hidden is not one.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('opens the card from the keyboard and closes it with Escape', {tag: '@post_attributes'}, async ({pw}) => {
    await pw.ensureLicense();
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision five attributes. One post sets all five, and another, by someone else so it
    // keeps its own header, sets two.
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const fields = await createOverflowFields(adminClient, suffix, 5);
        created.push(...fields);

        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const many = await createPostWithValues(userClient, channel.id, `many ${suffix}`, overflowValues(fields));
        const few = await createPostWithValues(
            adminClient,
            channel.id,
            `few ${suffix}`,
            overflowValues(fields).slice(0, 2),
        );

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize(WIDE_WINDOW);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const manyOnScreen = await channelsPage.centerView.getPostById(many.id);
        const fewOnScreen = await channelsPage.centerView.getPostById(few.id);
        const manyRow = manyOnScreen.container.getByTestId(CHIPS);
        const fewRow = fewOnScreen.container.getByTestId(CHIPS);

        // * Verify the row with a "+N" is a tab stop, and the row with nothing hidden is not
        await expect(manyRow.getByTestId(OVERFLOW)).toBeVisible();
        await expect(manyRow).toHaveAttribute('tabindex', '0');
        await expect(fewRow.getByTestId(OPTION_CHIP)).toHaveCount(2);
        await expect(fewRow.getByTestId(OVERFLOW)).toHaveCount(0);
        await expect(fewRow).not.toHaveAttribute('tabindex', /./);

        // # Tab from the author's name until the row has focus
        await manyOnScreen.container.locator('.user-popover').focus();
        await expect(async () => {
            await page.keyboard.press('Tab');
            await expect(manyRow).toBeFocused({timeout: 500});
        }).toPass({timeout: 10000});

        // * Verify focus opened the card with every attribute
        const card = page.getByTestId(CARD);
        await expect(card).toBeVisible();
        await expect(card.getByRole('listitem')).toHaveCount(5);

        // # Press Escape
        await page.keyboard.press('Escape');

        // * Verify the card closed
        await expect(card).toBeHidden();
    } finally {
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify the BOT tag, the Important label and the attribute chips in one post
 * header are all 18px tall, and that every gap between neighbouring items of the header is 6px.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws the header tags and the chips of a post 18px tall', {tag: '@post_attributes'}, async ({pw}) => {
    await pw.ensureLicense();
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision two attributes, and a bot that posts with the Important priority and both values
    const {adminClient, user, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];
    const config = await adminClient.getConfig();

    try {
        await purgeFields(adminClient);
        await adminClient.patchConfig({
            ServiceSettings: {EnableBotAccountCreation: true, EnableUserAccessTokens: true, PostPriority: true},
        });

        const level = await createField(adminClient, fieldName('level', suffix), {
            options: ['SECRET'],
            sortOrder: 1,
        });
        const caveat = await createField(adminClient, fieldName('caveat', suffix), {
            options: ['NOFORN'],
            sortOrder: 2,
        });
        created.push(level, caveat);

        const username = `b${pw.random.id()}`;
        const bot = await adminClient.createBot({username, display_name: username});
        await adminClient.addToTeam(team.id, bot.user_id);
        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        await adminClient.addToChannel(bot.user_id, channel.id);

        const token = await adminClient.createUserAccessToken(bot.user_id, 'layout token');
        const botClient = new PlaywrightClient4();
        botClient.setUrl(testConfig.baseURL);
        if (!token.token) {
            throw new Error('The bot access token was not returned');
        }
        botClient.setToken(token.token);

        const post = await botClient.createPost({
            channel_id: channel.id,
            message: `from a bot ${suffix}`,
            metadata: {
                priority: {priority: 'important'},
                property_values: [
                    {field_id: level.id, value: optionId(level, 'SECRET')},
                    {field_id: caveat.id, value: optionId(caveat, 'NOFORN')},
                ],
            },
        } as unknown as Parameters<PlaywrightClient4['createPost']>[0]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize(WIDE_WINDOW);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const onScreen = await channelsPage.centerView.getPostById(post.id);
        const header = onScreen.container.locator('.post__header').first();
        const botTag = header.locator('.BotTag');
        const priorityLabel = onScreen.priorityLabel;
        const chips = onScreen.container.getByTestId(CHIPS);

        await expect(botTag).toBeVisible();
        await expect(priorityLabel).toHaveText(/Important/i);
        await expect(chips.getByTestId(OPTION_CHIP)).toHaveText(['SECRET', 'NOFORN']);

        // * Verify the BOT tag, the Important label and every chip are 18px tall
        for (const item of [
            botTag,
            priorityLabel,
            chips.getByTestId(OPTION_CHIP).first(),
            chips.getByTestId(OPTION_CHIP).last(),
        ]) {
            expect(Math.abs((await boxOf(item)).height - CHIP_HEIGHT)).toBeLessThanOrEqual(0.5);
        }

        // * Verify the chips row is as tall as one chip
        expect(Math.abs((await boxOf(chips)).height - CHIP_HEIGHT)).toBeLessThanOrEqual(0.5);

        // * Verify every neighbouring pair of items on the header row is 6px apart: the name,
        // the BOT tag, the time, the label and the chips, in that order
        const items = [
            header.locator('.user-popover').first(),
            botTag,
            header.locator('.post__time').first(),
            priorityLabel,
            chips.getByTestId(OPTION_CHIP).first(),
        ];
        const boxes = [];
        for (const item of items) {
            boxes.push(await boxOf(item));
        }
        for (let index = 1; index < boxes.length; index++) {
            const previous = boxes[index - 1];
            expect(boxes[index].x - (previous.x + previous.width), `gap before item ${index}`).toBeCloseTo(
                HEADER_GAP,
                0,
            );
        }
    } finally {
        await adminClient.patchConfig({
            ServiceSettings: {
                EnableBotAccountCreation: config.ServiceSettings.EnableBotAccountCreation,
                EnableUserAccessTokens: config.ServiceSettings.EnableUserAccessTokens,
                PostPriority: config.ServiceSettings.PostPriority,
            },
        });
        await deleteFields(adminClient, created);
    }
});

/**
 * @objective Verify compact display puts the name, then the chips, then the message text on
 * one line, and that the message wraps under the name.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test(
    'puts the chips on the message line after the name in compact display',
    {tag: '@post_attributes'},
    async ({pw}) => {
        await pw.ensureLicense();
        await skipIfNoPostAttributesLicense();
        await pw.ensureFeatureFlag('PostAttributes', true);

        // # Provision two attributes, and set both on a post with a message long enough to wrap
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];
        const preference = {user_id: user.id, category: 'display_settings', name: 'message_display'};
        const before = (await userClient.getUserPreferences(user.id)).find(
            (found) => found.category === preference.category && found.name === preference.name,
        );

        try {
            await purgeFields(adminClient);

            const level = await createField(adminClient, fieldName('level', suffix), {
                options: ['SECRET'],
                sortOrder: 1,
            });
            const caveat = await createField(adminClient, fieldName('caveat', suffix), {
                options: ['NOFORN'],
                sortOrder: 2,
            });
            created.push(level, caveat);

            const message = `compact ${suffix} ${'the message text goes on and on, past the chips and under the name '.repeat(8)}`;
            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const post = await userClient.createTestPost({channel_id: channel.id, message});
            await setPostValues(adminClient, post.id, [
                {field_id: level.id, value: optionId(level, 'SECRET')},
                {field_id: caveat.id, value: optionId(caveat, 'NOFORN')},
            ]);

            // # Switch the user to compact display and open the channel
            await userClient.savePreferences(user.id, [{...preference, value: 'compact'}]);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await page.setViewportSize({width: 1280, height: 1000});
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            const onScreen = await channelsPage.centerView.getPostById(post.id);
            await expect(onScreen.container).toHaveClass(/post--compact/);
            await expect(onScreen.container.getByTestId(OPTION_CHIP)).toHaveCount(2);

            // * Verify the chips follow the name on its line
            const name = await boxOf(onScreen.container.locator('.user-popover').first());
            const chips = await boxOf(onScreen.container.getByTestId(CHIPS));
            expect(chips.x).toBeGreaterThanOrEqual(name.x + name.width);
            expect(Math.abs(centreOf(chips) - centreOf(name))).toBeLessThanOrEqual(2);

            // * Verify the message text starts on that line after the chips, and wraps under the name
            const lines = await messageLines(onScreen);
            const firstLine = lines[0];
            const lastLine = lines[lines.length - 1];
            expect(Math.abs(centreOf(firstLine) - centreOf(chips))).toBeLessThanOrEqual(4);
            expect(firstLine.x).toBeGreaterThanOrEqual(chips.x + chips.width);
            expect(lastLine.y).toBeGreaterThan(firstLine.y);
            expect(Math.abs(lastLine.x - name.x)).toBeLessThanOrEqual(1);
        } finally {
            if (before) {
                await userClient.savePreferences(user.id, [before]);
            } else {
                await userClient.deletePreferences(user.id, [{...preference, value: 'compact'}]);
            }
            await deleteFields(adminClient, created);
        }
    },
);

/**
 * @objective Verify every kind of chip under a post, and the "+N", is 18px tall, in the channel
 * and in the thread panel.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws every kind of chip 18px tall', {tag: '@post_attributes'}, async ({pw}) => {
    await pw.ensureLicense();
    await skipIfNoPostAttributesLicense();
    await pw.ensureFeatureFlag('PostAttributes', true);

    // # Provision an option, a text, a user and a multiuser attribute, and one more attribute so
    // the "+N" shows up on a second post
    const {adminClient, user, userClient, team} = await pw.initSetup();
    const suffix = pw.random.id();
    const created: PropertyField[] = [];

    try {
        await purgeFields(adminClient);

        const level = await createField(adminClient, fieldName('level', suffix), {options: ['SECRET'], sortOrder: 1});
        const note = await createField(adminClient, fieldName('note', suffix), {type: 'text', sortOrder: 2});
        const owner = await createField(adminClient, fieldName('owner', suffix), {type: 'user', sortOrder: 3});
        const reviewers = await createField(adminClient, fieldName('reviewers', suffix), {
            type: 'multiuser',
            sortOrder: 1,
        });
        const fillers = await createOverflowFields(adminClient, suffix, 3);
        created.push(level, note, owner, reviewers, ...fillers);

        const people = [];
        for (const name of ['alice', 'bob']) {
            const person = await adminClient.createUser(await pw.random.user(name), '', '');
            await adminClient.addToTeam(team.id, person.id);
            people.push(person.id);
        }

        // One post has an option, a text and a user chip. Another, by someone else so it keeps
        // its own header, has a multiuser chip, two more and the "+N".
        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const single = await userClient.createTestPost({channel_id: channel.id, message: `single ${suffix}`});
        await setPostValues(adminClient, single.id, [
            {field_id: level.id, value: optionId(level, 'SECRET')},
            {field_id: note.id, value: 'Q3 planning'},
            {field_id: owner.id, value: user.id},
        ]);
        const group = await createPostWithValues(adminClient, channel.id, `group ${suffix}`, [
            {field_id: reviewers.id, value: people},
            ...overflowValues(fillers),
        ]);

        const {page, channelsPage} = await pw.testBrowser.login(user);
        await page.setViewportSize(WIDE_WINDOW);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        const expectEighteen = async (scope: Locator, testId: string) => {
            const items = scope.getByTestId(testId);
            await expect(items.first()).toBeVisible();
            for (let index = 0; index < (await items.count()); index++) {
                const box = await boxOf(items.nth(index));
                expect(
                    Math.abs(box.height - CHIP_HEIGHT),
                    `${testId} #${index} is ${box.height}px tall`,
                ).toBeLessThanOrEqual(0.5);
            }
        };

        // * Verify the option, text, user, multiuser chips and the "+N" are 18px tall in the channel
        const singleInCentre = await channelsPage.centerView.getPostById(single.id);
        await expectEighteen(singleInCentre.container, OPTION_CHIP);
        await expectEighteen(singleInCentre.container, TEXT_CHIP);
        await expectEighteen(singleInCentre.container, USER_CHIP);

        const groupInCentre = await channelsPage.centerView.getPostById(group.id);
        await expectEighteen(groupInCentre.container, MULTIUSER_CHIP);
        await expectEighteen(groupInCentre.container, OVERFLOW);

        // # Open the first post's thread
        await singleInCentre.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the chips the thread panel's line has room for are 18px tall there too
        const singleInPanel = await channelsPage.sidebarRight.getPostById(single.id);
        await expectEighteen(singleInPanel.container, OPTION_CHIP);
        await expectEighteen(singleInPanel.container, TEXT_CHIP);
    } finally {
        await deleteFields(adminClient, created);
    }
});
