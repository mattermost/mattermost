// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test} from '@mattermost/playwright-lib';

import {createField, deleteFields, fieldName, purgeFields, skipIfNoPostAttributesLicense} from './support';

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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage an option with a value, and a text value at rest
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('Low');
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('Q3 planning');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        // * Verify, for both, the × starts where the value ends and ends at the chip's 1px border
        for (const [field, value] of [
            [level, channelsPage.postAttributes.composer(scope).trigger(level.name)],
            [note, channelsPage.postAttributes.composer(scope).rest(note.name)],
        ] as const) {
            const chipBox = await channelsPage.postAttributes.composer(scope).chip(field.name).boundingBox();
            const valueBox = await value.boundingBox();
            const removeBox = await channelsPage.postAttributes.composer(scope).remove(field.name).boundingBox();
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
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('Low');
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('Q3 planning');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        for (const [field, value] of [
            [level, channelsPage.postAttributes.composer(scope).trigger(level.name)],
            [note, channelsPage.postAttributes.composer(scope).rest(note.name)],
        ] as const) {
            const chip = channelsPage.postAttributes.composer(scope).chip(field.name);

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
            await channelsPage.postAttributes.composer(scope).remove(field.name).hover();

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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage the multiuser and pick three people, the first with a long name
        await channelsPage.postAttributes.composer(scope).stage(reviewers.name);
        const input = channelsPage.postAttributes.composer(scope).chipInput(reviewers.name);
        for (const person of people) {
            await input.fill(person.username);
            await channelsPage.postAttributes.userOption(person.username).click();
        }
        await composer.input.click();

        // * Verify the chip is wider than 124px and at most 160px, the name cut short and "+ 2 more" whole
        const chip = channelsPage.postAttributes.composer(scope).multiuserChip(reviewers.name);
        await expect(channelsPage.postAttributes.chip(chip).images).toHaveCount(2);
        const box = await chip.boundingBox();
        expect(box!.width).toBeGreaterThan(124.5);
        expect(box!.width).toBeLessThanOrEqual(160.5);
        await expect(channelsPage.postAttributes.chip(chip).usersMore).toHaveText('+ 2 more');
        expect(
            await channelsPage.postAttributes
                .chip(chip)
                .userName.evaluate((element: Element) => element.scrollWidth > element.clientWidth),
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
            await channelsPage.postAttributes.composer(scope).stage(level.name);
            await channelsPage.postAttributes.chooseOption('Low');
            const add = channelsPage.postAttributes.composer(scope).inlineAdd;
            await add.click();

            const menu = channelsPage.postAttributes.menuPaperWith(channelsPage.postAttributes.pickerItem(area.name));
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

            await channelsPage.postAttributes.dismissMenu();
            await expect(menu).toHaveCount(0);
            await channelsPage.postAttributes.composer(scope).remove(level.name).click();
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

            const chip = channelsPage.postAttributes.composer(scope).chip(reviewers.name);
            const menu = channelsPage.postAttributes.userMenu;
            const viewport = page.viewportSize()!;

            // Once the results are in, the menu is entirely inside the window and ends at the chip's
            // top edge: it opened above the chip, where there is room, rather than below it.
            const expectMenuAboveChip = async () => {
                await expect(menu).toBeVisible();
                await expect(channelsPage.postAttributes.userOptions.first()).toBeVisible();

                const menuBox = await menu.boundingBox();
                const chipBox = await chip.boundingBox();
                expect(menuBox!.y).toBeGreaterThanOrEqual(0);
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(viewport.height);
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);
            };

            // # Stage the field, search for "a" and pick the first match
            await channelsPage.postAttributes.composer(scope).stage(reviewers.name);
            const input = channelsPage.postAttributes.composer(scope).chipInput(reviewers.name);
            await expect(input).toBeFocused();
            await input.pressSequentially('a');

            // * Verify the first search already opened the menu above the chip
            await expectMenuAboveChip();
            await input.press('Enter');
            await expect(channelsPage.postAttributes.composer(scope).chip(reviewers.name)).toBeVisible();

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
            await channelsPage.postAttributes.composer(scope).stage(tags.name);

            const paper = channelsPage.postAttributes.menuPaper();
            const list = channelsPage.postAttributes.menu;
            await expect(paper).toBeVisible();

            // * Verify the menu is no taller than min(320px, half the window)
            const paperBox = await paper.boundingBox();
            expect(paperBox!.height).toBeLessThanOrEqual(Math.min(320, height / 2) + 0.5);

            // * Verify it is inside the window and ends at or above the chip's top edge
            const chipBox = await channelsPage.postAttributes.composer(scope).chip(tags.name).boundingBox();
            expect(paperBox!.y).toBeGreaterThanOrEqual(0);
            expect(paperBox!.y + paperBox!.height).toBeLessThanOrEqual(height);
            expect(paperBox!.y + paperBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);

            // * Verify the list scrolls rather than growing, and scrolling reveals the last option
            const overflow = await list.evaluate((element: Element) => element.scrollHeight - element.clientHeight);
            expect(overflow).toBeGreaterThan(0);
            await list.evaluate((element: Element) => {
                element.scrollTop = element.scrollHeight;
            });
            const last = channelsPage.postAttributes.valueOption('Option 25', {multi: true});
            await expect(last).toBeInViewport();
            const lastBox = await last.boundingBox();
            expect(lastBox!.y + lastBox!.height).toBeLessThanOrEqual(paperBox!.y + paperBox!.height + 1);

            // # Close the menu, which un-stages the empty chip, ready for the next size
            await channelsPage.postAttributes.dismissMenu();
            await expect(channelsPage.postAttributes.composer(scope).chip(tags.name)).toHaveCount(0);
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

        // # Provision fields of each kind, two people for the multiuser, and switch the user to Onyx,
        // # turning off the OS appearance sync new users get so the saved theme is shown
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
                {user_id: user.id, category: 'display_settings', name: 'sync_theme_with_os', value: 'false'},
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
            await channelsPage.postAttributes.composer(scope).stage(level.name);
            await channelsPage.postAttributes.chooseOption('Low');
            await channelsPage.postAttributes.composer(scope).stage(note.name);
            await channelsPage.postAttributes.composer(scope).input(note.name).fill('Q3 planning');
            await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');
            await channelsPage.postAttributes.composer(scope).stage(reviewers.name);
            const reviewersInput = channelsPage.postAttributes.composer(scope).chipInput(reviewers.name);
            await reviewersInput.fill(alice.username);
            await channelsPage.postAttributes.userOption(alice.username).click();
            await reviewersInput.fill(bob.username);
            await channelsPage.postAttributes.userOption(bob.username).click();
            await composer.input.click();

            // # Stage an empty option chip and leave its menu open
            await channelsPage.postAttributes.composer(scope).stage(empty.name);
            const menu = channelsPage.postAttributes.menuPaper();
            await expect(menu).toBeVisible();

            // * Verify the chip text is the theme's text colour, and the chip background that colour at 8%
            const levelChip = channelsPage.postAttributes.composer(scope).chip(level.name);
            await expect(channelsPage.postAttributes.chip(levelChip).inner).toHaveCSS('color', ONYX_COLOUR);
            await expect(levelChip).toHaveCSS('background-color', onyxColourAt(0.08));

            // * Verify the empty chip's outline is dashed in the theme's text colour (at 32%), with no fill
            const emptyChip = channelsPage.postAttributes.composer(scope).chip(empty.name);
            await expect(emptyChip).toHaveCSS('border-top-style', 'dashed');
            await expect(emptyChip).toHaveCSS('border-top-color', onyxColourAt(0.32));
            await expect(emptyChip).toHaveCSS('background-color', 'rgba(0, 0, 0, 0)');

            // * Verify the multiuser avatar ring is the theme's background
            const ring = channelsPage.postAttributes
                .chip(channelsPage.postAttributes.composer(scope).chip(reviewers.name))
                .avatarRing(1);
            expect(await ring.evaluate((element: Element) => getComputedStyle(element).boxShadow)).toContain(ONYX_BG);

            // * Verify the menu above the chip uses the theme's background
            await expect(menu).toHaveCSS('background-color', ONYX_BG);

            // # Look at it
            await page.screenshot({path: testInfo.outputPath('dark-composer-menu.png')});
            await channelsPage.postAttributes.dismissMenu();
            await expect(emptyChip).toHaveCount(0);
            await scope.screenshot({path: testInfo.outputPath('dark-composer.png')});

            // # Send, and look at the post
            const message = `dark ${suffix}`;
            await composer.writeMessage(message);
            await composer.sendMessage();
            const sent = channelsPage.centerView.postViewWithText(message);
            const postChips = channelsPage.postAttributes.onPost(sent);
            await expect(postChips.multiuserChip).toHaveCount(1);

            // * Verify the chips under the post follow the theme too
            const postOption = postChips.optionChip;
            await expect(postOption).toHaveCSS('color', ONYX_COLOUR);
            await expect(postOption).toHaveCSS('background-color', onyxColourAt(0.08));
            const postRing = postChips.avatarRing(1);
            expect(await postRing.evaluate((element: Element) => getComputedStyle(element).boxShadow)).toContain(
                ONYX_BG,
            );

            await sent.screenshot({path: testInfo.outputPath('dark-post.png')});
            await testInfo.attach('dark-composer-menu', {path: testInfo.outputPath('dark-composer-menu.png')});
            await testInfo.attach('dark-composer', {path: testInfo.outputPath('dark-composer.png')});
            await testInfo.attach('dark-post', {path: testInfo.outputPath('dark-post.png')});
        } finally {
            await deleteFields(adminClient, created);
        }
    },
);
