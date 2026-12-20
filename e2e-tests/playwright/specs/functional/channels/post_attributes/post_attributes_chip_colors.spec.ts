// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, getAdminClient} from '@mattermost/playwright-lib';

import {requireGlobalAttributesEnabled} from '../../system_console/global_attributes/global_attributes_helpers';
import {
    NATO_FIRST_LEVEL,
    applyPostsResource,
    deleteClassificationFieldsWithPosts,
    enableClassificationMarkings,
    getClassificationFields,
    gotoClassificationAttributePage,
} from '../../system_console/global_attributes/classification_attribute_posts_helpers';

import {
    chooseOption,
    composerChip,
    createField,
    deleteFields,
    fieldName,
    optionId,
    purgeFields,
    setPostValues,
    skipIfNoPostAttributesLicense,
    stageField,
    waitForCreatePost,
} from './support';

// Same flags, same order, in every test: a different set restarts the server in Testcontainers.
const FEATURE_FLAGS = {
    ChannelAttributes: true,
    ChannelAttributesRequired: true,
    ClassificationMarkings: true,
    PostAttributes: true,
};

const OPTION_CHIP = 'select-property';
const NATO_TOP_LEVEL = 'COSMIC TOP SECRET';

// getComputedStyle values of the NATO preset colours, with the text colour the chip picks from luminance.
const NATO_UNCLASSIFIED = {background: 'rgb(0, 122, 51)', color: 'rgb(255, 255, 255)'};
const NATO_COSMIC_TOP_SECRET = {background: 'rgb(247, 234, 72)', color: 'rgb(0, 0, 0)'};

const TRANSPARENT = 'rgba(0, 0, 0, 0)';

// The dot before an option's name in the composer's value menu.
const SWATCH = '.PostAttributeOptionSwatch';

async function levelId(adminClient: Client4, levelName: string) {
    const {template} = await getClassificationFields(adminClient);
    const options = (template?.attrs?.options ?? []) as Array<{id: string; name: string}>;
    const option = options.find((o) => o.name === levelName);
    if (!option) {
        throw new Error(`classification level ${levelName} not found on the template`);
    }
    return option.id;
}

test.describe('Post attributes - option chip colours', {tag: ['@post_attributes', '@classification_markings']}, () => {
    test.describe.configure({mode: 'serial'});

    test.beforeEach(async ({pw}) => {
        await pw.ensureFeatureFlag(FEATURE_FLAGS);
        await pw.ensureLicense();
        await skipIfNoPostAttributesLicense();
        const {adminClient} = await requireGlobalAttributesEnabled(pw);

        await deleteClassificationFieldsWithPosts(adminClient);
    });

    test.afterEach(async () => {
        const {adminClient} = await getAdminClient();
        if (adminClient) {
            await deleteClassificationFieldsWithPosts(adminClient);
        }
    });

    /**
     * @objective Verify a Classification chip is drawn in its level's colour under the post and on the RHS root.
     */
    test('draws a Classification chip in its colour under a post and in the RHS', async ({pw}) => {
        const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
        const {user, team} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Turn Classification Markings on with the NATO preset, apply Posts and classify a post
        await enableClassificationMarkings(systemConsolePage.page, adminClient);
        await gotoClassificationAttributePage(systemConsolePage.page);
        await applyPostsResource(systemConsolePage.page, adminClient);

        const {post: postField} = await getClassificationFields(adminClient);
        const channel = await adminClient.getChannelByName(team.id, 'town-square');
        const post = await adminClient.createPost({channel_id: channel.id, message: `classified ${pw.random.id()}`});
        await setPostValues(adminClient, post.id, [
            {field_id: postField!.id, value: await levelId(adminClient, NATO_FIRST_LEVEL)},
        ]);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, channel.name);
        await channelsPage.toBeVisible();

        // * Verify the chip under the post has the level's colour and a contrasting text colour
        const inCenter = await channelsPage.centerView.getPostById(post.id);
        const centerChip = inCenter.container.getByTestId(OPTION_CHIP);
        await expect(centerChip).toHaveText(NATO_FIRST_LEVEL);
        await expect(centerChip).toHaveCSS('background-color', NATO_UNCLASSIFIED.background);
        await expect(centerChip).toHaveCSS('color', NATO_UNCLASSIFIED.color);

        // * Verify the chip keeps both colours while hovered: the Compass hover background must not replace the option colour
        await centerChip.hover();
        await expect(centerChip).toHaveCSS('background-color', NATO_UNCLASSIFIED.background);
        await expect(centerChip).toHaveCSS('color', NATO_UNCLASSIFIED.color);

        // # Open the thread in the RHS
        await inCenter.reply();
        await channelsPage.sidebarRight.toBeVisible();

        // * Verify the root's chip there has the same two colours
        const inRhs = await channelsPage.sidebarRight.getPostById(post.id);
        const rhsChip = inRhs.container.getByTestId(OPTION_CHIP);
        await expect(rhsChip).toHaveText(NATO_FIRST_LEVEL);
        await expect(rhsChip).toHaveCSS('background-color', NATO_UNCLASSIFIED.background);
        await expect(rhsChip).toHaveCSS('color', NATO_UNCLASSIFIED.color);
    });

    /**
     * @objective Verify the composer chip is drawn in the picked level's colour, and the sent post's chip matches it.
     */
    test('draws the composer chip in the picked colour and the sent post the same', async ({pw}) => {
        const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
        const {user, team} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Turn Classification Markings on and apply Posts
        await enableClassificationMarkings(systemConsolePage.page, adminClient);
        await gotoClassificationAttributePage(systemConsolePage.page);
        await applyPostsResource(systemConsolePage.page, adminClient);
        const {post: postField} = await getClassificationFields(adminClient);

        // # As a regular user, stage the field in the composer and pick the top level
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        await stageField(page, composer.container, postField!);
        await chooseOption(page, NATO_TOP_LEVEL);

        // * Verify the composer chip is drawn in the level's colour before sending. The wrapper
        // draws the composer chip's background, the value and the × sit on it in the text colour
        const stagedChip = composerChip(composer.container, postField!);
        const stagedValue = stagedChip.getByTestId(OPTION_CHIP);
        const stagedRemove = stagedChip.getByTestId(`post-attribute-remove-${postField!.name}`);
        await expect(stagedValue).toHaveText(NATO_TOP_LEVEL);
        await expect(stagedChip).toHaveCSS('background-color', NATO_COSMIC_TOP_SECRET.background);
        await expect(stagedValue).toHaveCSS('color', NATO_COSMIC_TOP_SECRET.color);
        await expect(stagedRemove).toHaveCSS('color', NATO_COSMIC_TOP_SECRET.color);

        // * Verify the composer chip keeps both colours while hovered
        await stagedValue.hover();
        await expect(stagedChip).toHaveCSS('background-color', NATO_COSMIC_TOP_SECRET.background);
        await expect(stagedValue).toHaveCSS('color', NATO_COSMIC_TOP_SECRET.color);

        // # Send the post
        const message = `top secret ${pw.random.id()}`;
        await composer.writeMessage(message);
        const request = waitForCreatePost(page);
        await composer.sendMessage();
        await request;

        // * Verify the chip under the new post has the same two colours
        const sent = channelsPage.centerView.container.getByTestId('postView').filter({hasText: message});
        const sentChip = sent.getByTestId(OPTION_CHIP);
        await expect(sentChip).toHaveText(NATO_TOP_LEVEL);
        await expect(sentChip).toHaveCSS('background-color', NATO_COSMIC_TOP_SECRET.background);
        await expect(sentChip).toHaveCSS('color', NATO_COSMIC_TOP_SECRET.color);
    });

    /**
     * @objective Verify the composer's value menu draws a swatch before each Classification level in
     * that level's colour, the same colour the level's chip gets once it is picked.
     */
    test('shows a swatch in each Classification level colour in the composer value menu', async ({pw}) => {
        const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
        const {user, team} = await pw.initSetup();
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);

        // # Turn Classification Markings on with the NATO preset and apply Posts
        await enableClassificationMarkings(systemConsolePage.page, adminClient);
        await gotoClassificationAttributePage(systemConsolePage.page);
        await applyPostsResource(systemConsolePage.page, adminClient);
        const {post: postField} = await getClassificationFields(adminClient);

        // # As a regular user, stage the field in the composer, which opens its value menu
        const {page, channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        await stageField(page, composer.container, postField!);

        // * Verify every level in the menu has a swatch, in the colour its chip is drawn in, and
        // the level's name is still the item's own text
        const items = page.getByRole('menuitemradio');
        await expect(items.first()).toBeVisible();

        const levels = await items.count();
        expect(levels).toBeGreaterThan(1);
        await expect(items.locator(SWATCH)).toHaveCount(levels);

        const unclassified = items.filter({hasText: NATO_FIRST_LEVEL});
        await expect(unclassified.locator(SWATCH)).toHaveCSS('background-color', NATO_UNCLASSIFIED.background);

        const topSecret = items.filter({hasText: NATO_TOP_LEVEL});
        await expect(topSecret.locator(SWATCH)).toHaveCSS('background-color', NATO_COSMIC_TOP_SECRET.background);
        await expect(topSecret.locator(SWATCH)).toHaveAttribute('aria-hidden', 'true');

        // # Pick the top level
        await chooseOption(page, NATO_TOP_LEVEL);

        // * Verify the chip is the colour the swatch was
        await expect(composerChip(composer.container, postField!)).toHaveCSS(
            'background-color',
            NATO_COSMIC_TOP_SECRET.background,
        );
    });

    /**
     * @objective Verify the value menu draws no swatch for an option with no colour or a three-digit
     * hex, which chips draw neutral, and one for an option with a six-digit hex.
     */
    test('shows no swatch for an option with no colour or a three-digit hex', async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            // # Provision a select with an uncoloured option, a three-digit hex and a six-digit hex
            const level = await createField(adminClient, fieldName('level', suffix), {
                options: ['PLAIN', {name: 'SHORT', color: '#f00'}, {name: 'HEX', color: '#C8102E'}],
            });
            created.push(level);

            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            // # Stage the field in the composer, which opens its value menu
            const composer = channelsPage.centerView.postCreate;
            await stageField(page, composer.container, level);

            // * Verify only the six-digit hex option has a swatch, in its colour
            const item = (name: string) => page.getByRole('menuitemradio', {name, exact: true});
            await expect(item('HEX')).toBeVisible();
            await expect(item('HEX').locator(SWATCH)).toHaveCSS('background-color', 'rgb(200, 16, 46)');
            await expect(item('PLAIN').locator(SWATCH)).toHaveCount(0);
            await expect(item('SHORT').locator(SWATCH)).toHaveCount(0);
        } finally {
            await deleteFields(adminClient, created);
        }
    });

    /**
     * @objective Verify a multiselect chip showing one option is drawn in that option's hex colour,
     * and a chip joining two coloured options stays neutral.
     */
    test('colours a multiselect chip with one option and keeps one with two neutral', async ({pw}) => {
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            // # Provision a multiselect whose options carry hex colours, a post with one of them
            // and a post with both
            const caveats = await createField(adminClient, fieldName('caveats', suffix), {
                type: 'multiselect',
                options: [
                    {name: 'RED', color: '#C8102E'},
                    {name: 'BLUE', color: '#0033A0'},
                ],
            });
            created.push(caveats);

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const single = await userClient.createTestPost({channel_id: channel.id, message: 'one hex caveat'});
            await setPostValues(adminClient, single.id, [{field_id: caveats.id, value: [optionId(caveats, 'RED')]}]);
            const both = await userClient.createTestPost({channel_id: channel.id, message: 'two hex caveats'});
            await setPostValues(adminClient, both.id, [
                {field_id: caveats.id, value: [optionId(caveats, 'RED'), optionId(caveats, 'BLUE')]},
            ]);

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            // * Verify the chip with one option is drawn in its colour, with white text
            const singleChip = (await channelsPage.centerView.getPostById(single.id)).container.getByTestId(
                OPTION_CHIP,
            );
            await expect(singleChip).toHaveText('RED');
            await expect(singleChip).toHaveCSS('background-color', 'rgb(200, 16, 46)');
            await expect(singleChip).toHaveCSS('color', 'rgb(255, 255, 255)');

            // * Verify the chip joining both options is one neutral chip, with no inline style
            const bothChip = (await channelsPage.centerView.getPostById(both.id)).container.getByTestId(OPTION_CHIP);
            await expect(bothChip).toHaveCount(1);
            await expect(bothChip).toHaveText('RED, BLUE');
            await expect(bothChip).toHaveCSS('background-color', /^rgba\(/);
            await expect(bothChip).not.toHaveAttribute('style', /./);
        } finally {
            await deleteFields(adminClient, created);
        }
    });

    /**
     * @objective Verify an option with no colour, and one with a three-digit hex, keep the neutral chip.
     */
    test('keeps the neutral chip for an option with no colour or a three-digit hex', async ({pw}) => {
        const {adminClient, user, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const created: PropertyField[] = [];

        try {
            await purgeFields(adminClient);

            // # Provision a select with an uncoloured option and one coloured `#f00`
            const level = await createField(adminClient, fieldName('level', suffix), {
                options: ['PLAIN', {name: 'SHORT', color: '#f00'}],
            });
            created.push(level);

            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const postIds: Record<string, string> = {};
            for (const name of ['PLAIN', 'SHORT']) {
                const post = await userClient.createTestPost({channel_id: channel.id, message: `option ${name}`});
                await setPostValues(adminClient, post.id, [{field_id: level.id, value: optionId(level, name)}]);
                postIds[name] = post.id;
            }

            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();

            const plain = (await channelsPage.centerView.getPostById(postIds.PLAIN)).container.getByTestId(OPTION_CHIP);
            const short = (await channelsPage.centerView.getPostById(postIds.SHORT)).container.getByTestId(OPTION_CHIP);

            // * Verify both draw a translucent neutral background, the same one, with no inline style
            await expect(plain).toHaveText('PLAIN');
            await expect(short).toHaveText('SHORT');
            await expect(plain).toHaveCSS('background-color', /^rgba\(/);
            await expect(plain).not.toHaveCSS('background-color', TRANSPARENT);

            const neutralBackground = await plain.evaluate((el: Element) => getComputedStyle(el).backgroundColor);
            await expect(short).toHaveCSS('background-color', neutralBackground);
            await expect(plain).not.toHaveAttribute('style', /./);
            await expect(short).not.toHaveAttribute('style', /./);
        } finally {
            await deleteFields(adminClient, created);
        }
    });
});
