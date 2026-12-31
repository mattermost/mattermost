// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, optionId} from '@mattermost/playwright-lib';

import {
    activeSystemFields,
    createField,
    deleteFields,
    fieldName,
    purgeFields,
    sentValues,
    waitForCreatePost,
    skipIfNoPostAttributesLicense,
} from './support';

// A one-pixel PNG, the smallest thing the server accepts as an image.
const ONE_PIXEL_PNG =
    'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==';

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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Stage the first field and give it a value, as an empty text chip is un-staged
        // when focus leaves it: one is still left to offer
        await channelsPage.postAttributes.composer(scope).stage(one.name);
        await channelsPage.postAttributes.composer(scope).input(one.name).fill('first');
        await channelsPage.postAttributes.composer(scope).input(one.name).press('Enter');

        // * Verify both add controls are there
        await expect(channelsPage.postAttributes.composer(scope).plus).toBeAttached();
        await expect(channelsPage.postAttributes.composer(scope).inlineAdd).toBeVisible();

        // # Stage the second, which is the last
        await channelsPage.postAttributes.composer(scope).stage(two.name);

        // * Verify neither add control is shown, with both chips still staged
        await expect(channelsPage.postAttributes.composer(scope).chip(one.name)).toBeVisible();
        await expect(channelsPage.postAttributes.composer(scope).chip(two.name)).toBeVisible();
        await expect(channelsPage.postAttributes.composer(scope).plus).toHaveCount(0);
        await expect(channelsPage.postAttributes.composer(scope).inlineAdd).toHaveCount(0);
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
            await channelsPage.postAttributes.composer(centre).stage(note.name);
            await channelsPage.postAttributes.composer(centre).input(note.name).fill('staged');
            await channelsPage.postAttributes.composer(centre).input(note.name).press('Enter');
            await expect(channelsPage.postAttributes.composer(centre).restTextChip(note.name)).toHaveText('staged');
            await channelsPage.sidebarLeft.goToItem('off-topic');
            await expect(page).toHaveURL(/off-topic/);

            // * Verify the composer is empty in the other channel
            await expect(
                channelsPage.postAttributes.composer(channelsPage.centerView.postCreate.container).chips,
            ).toHaveCount(0);

            await channelsPage.sidebarLeft.goToItem('town-square');
            await expect(page).toHaveURL(/town-square/);

            // * Verify it is still empty when back
            await expect(channelsPage.postAttributes.composer(centre).chips).toHaveCount(0);

            // # Open the first thread and stage a value in its composer
            const first = await channelsPage.centerView.getPostById(firstRoot.id);
            await first.openAThread();
            await channelsPage.sidebarRight.toBeVisible();
            await channelsPage.postAttributes.composer(thread).stage(note.name);
            await channelsPage.postAttributes.composer(thread).input(note.name).fill('in thread');
            await channelsPage.postAttributes.composer(thread).input(note.name).press('Enter');

            // * Verify the centre composer is left alone
            await expect(channelsPage.postAttributes.composer(thread).chip(note.name)).toBeVisible();
            await expect(channelsPage.postAttributes.composer(centre).chips).toHaveCount(0);

            // # Stage in the centre too, with a value so the chip stays when focus leaves it
            await channelsPage.postAttributes.composer(centre).stage(other.name);
            await channelsPage.postAttributes.composer(centre).input(other.name).fill('in centre');
            await channelsPage.postAttributes.composer(centre).input(other.name).press('Enter');

            // * Verify the thread composer still holds only its own
            await expect(channelsPage.postAttributes.composer(centre).chip(other.name)).toBeVisible();
            await expect(channelsPage.postAttributes.composer(thread).chip(other.name)).toHaveCount(0);
            await expect(channelsPage.postAttributes.composer(thread).chip(note.name)).toBeVisible();

            // # Open the second thread
            const second = await channelsPage.centerView.getPostById(secondRoot.id);
            await second.openAThread();

            // * Verify the thread composer is empty, and the centre one kept its chip
            await expect(channelsPage.postAttributes.composer(thread).chips).toHaveCount(0);
            await expect(channelsPage.postAttributes.composer(centre).chip(other.name)).toBeVisible();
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
        await channelsPage.postAttributes.composer(reply.container).stage(note.name);
        await channelsPage.postAttributes.composer(reply.container).input(note.name).fill('on the reply');
        await channelsPage.postAttributes.composer(reply.container).input(note.name).press('Enter');

        await reply.writeMessage(`reply ${suffix}`);
        const request = waitForCreatePost(page);
        await reply.sendMessage();

        // * Verify the values rode on the reply, which is part of the root's thread
        const body = (await request).postDataJSON();
        expect(body.root_id).toBe(root.id);
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'on the reply'}]);

        // * Verify the chip renders in the thread sidebar and in the centre column
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.sidebarRight.getThreadPost(`reply ${suffix}`).container)
                .textChip,
        ).toHaveText('on the reply');
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`reply ${suffix}`)).textChip,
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
        await channelsPage.postAttributes.composer(composer.container).stage(level.name);
        await channelsPage.postAttributes.chooseOption('High');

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
        await expect(channelsPage.postAttributes.composer(composer.container).trigger(level.name)).toContainText(
            'High',
        );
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
        await channelsPage.postAttributes.composer(composer.container).stage(level.name);
        await channelsPage.postAttributes.chooseOption('High');

        const command = page.waitForResponse((response) => response.url().endsWith('/api/v4/commands/execute'));
        await composer.writeMessage('/echo hi');
        await composer.input.press('Enter');
        await command;

        // * Verify the command ran, the box is empty and the value is still staged
        await expect(composer.input).toHaveValue('');
        await expect(channelsPage.postAttributes.composer(composer.container).trigger(level.name)).toContainText(
            'High',
        );

        // # Send a message
        await composer.writeMessage(`after command ${suffix}`);
        const request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify it carries the value and the chips are cleared
        expect(sentValues(await request)).toEqual([{field_id: level.id, value: optionId(level, 'High')}]);
        await expect(channelsPage.postAttributes.composer(composer.container).chips).toHaveCount(0);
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
        const chevron = channelsPage.postAttributes.composer(scope).sendOptionsButton;

        // # Write a message, so the chevron is enabled for reasons that have nothing to do with values
        await composer.writeMessage(`schedule ${suffix}`);
        await expect(chevron).toBeEnabled();

        // # Stage a value
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('staged');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        // * Verify the chevron is disabled
        await expect(chevron).toBeDisabled();

        // # Hover what wraps it
        await channelsPage.postAttributes.composer(scope).sendOptionsBlocked.hover();

        // * Verify the tooltip says why
        await expect(channelsPage.postAttributes.tooltip(/Messages with attributes can.t be scheduled/)).toBeVisible();

        // # Remove the only value
        await channelsPage.postAttributes.composer(scope).remove(note.name).click();

        // * Verify scheduling is available again
        await expect(chevron).toBeEnabled();

        // # Stage a value again and send
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('sent');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');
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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // * Verify burn-on-read is available while nothing is staged
        await expect(channelsPage.postAttributes.composer(scope).burnOnReadButton).toBeEnabled();

        // # Stage a value
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('staged');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        // * Verify burn-on-read is disabled, and its tooltip says why
        await expect(channelsPage.postAttributes.composer(scope).burnOnReadButton).toBeDisabled();
        await channelsPage.postAttributes.composer(scope).burnOnReadBlocked.hover();
        await expect(
            channelsPage.postAttributes.tooltip(/Messages with attributes can.t be burn-on-read/),
        ).toBeVisible();

        // # Remove the chip
        await channelsPage.postAttributes.composer(scope).remove(note.name).click();

        // * Verify burn-on-read is enabled again
        await expect(channelsPage.postAttributes.composer(scope).burnOnReadButton).toBeEnabled();

        // # Turn burn-on-read on
        await composer.toggleBurnOnRead();
        await composer.toHaveBurnOnReadLabel();

        // * Verify the + menu's Add attributes row is disabled with its reason under it, and
        // no inline add control exists to outlive it, since no chip can be staged
        await composer.plusButton.click();
        await expect(channelsPage.postAttributes.composer(scope).addAttributesRow).toHaveAttribute(
            'aria-disabled',
            'true',
        );
        await expect(channelsPage.postAttributes.composer(scope).addAttributesRow).toContainText(
            /Burn-on-read messages can.t have attributes/,
        );
        await expect(channelsPage.postAttributes.composer(scope).inlineAdd).toHaveCount(0);
        await composer.closePlusMenu();

        // # Turn it off
        await composer.toggleBurnOnRead();
        await composer.toHaveNoBurnOnReadLabel();

        // * Verify the Add attributes row is enabled again
        await composer.plusButton.click();
        await expect(channelsPage.postAttributes.composer(scope).addAttributesRow).not.toHaveAttribute(
            'aria-disabled',
            'true',
        );
        await composer.closePlusMenu();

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
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('staged');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');
        await expect(channelsPage.postAttributes.composer(scope).restTextChip(note.name)).toHaveText('staged');

        // # Reload
        await channelsPage.reload();
        await channelsPage.toBeVisible();

        // * Verify the message came back and no attribute did
        await expect(composer.input).toHaveValue(message);
        await expect(channelsPage.postAttributes.composer(scope).chips).toHaveCount(0);

        // # Stage again, then change channel and come back
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('staged again');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');
        await expect(channelsPage.postAttributes.composer(scope).restTextChip(note.name)).toHaveText('staged again');
        await channelsPage.sidebarLeft.goToItem('off-topic');
        await expect(page).toHaveURL(/off-topic/);
        await channelsPage.sidebarLeft.goToItem('town-square');
        await expect(page).toHaveURL(/town-square/);

        // * Verify the same
        await expect(composer.input).toHaveValue(message);
        await expect(channelsPage.postAttributes.composer(scope).chips).toHaveCount(0);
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

        // # Attach a file and stage a value
        await composer.writeMessage(`with file ${suffix}`);
        await composer.fileInput.setInputFiles({
            name: 'attached.png',
            mimeType: 'image/png',
            buffer: Buffer.from(ONE_PIXEL_PNG, 'base64'),
        });
        await composer.waitUntilFilePreviewContains(['attached.png']);
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('with a file');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        let request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify both arrived
        let body = (await request).postDataJSON();
        expect(body.file_ids).toHaveLength(1);
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'with a file'}]);
        const withFile = channelsPage.centerView.postViewWithText(`with file ${suffix}`);
        await expect(channelsPage.postAttributes.fileImage(withFile)).toBeVisible();
        await expect(channelsPage.postAttributes.onPost(withFile).textChip).toHaveText('with a file');

        // # Set a priority and stage a value
        await composer.writeMessage(`with priority ${suffix}`);
        await composer.openPriorityMenu();
        await channelsPage.messagePriority.selectPriority('Important');
        await channelsPage.messagePriority.apply();
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('with a label');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        request = waitForCreatePost(page);
        await composer.sendMessage();

        // * Verify both arrived
        body = (await request).postDataJSON();
        expect(body.metadata.priority.priority).toBe('important');
        expect(sentValues(await request)).toEqual([{field_id: note.id, value: 'with a label'}]);
        const withPriority = channelsPage.centerView.postViewWithText(`with priority ${suffix}`);
        await channelsPage.messagePriority.verifyPriorityLabel(withPriority, 'Important');
        await expect(channelsPage.postAttributes.onPost(withPriority).textChip).toHaveText('with a label');
    } finally {
        await deleteFields(adminClient, created);
        await adminClient.patchConfig({ServiceSettings: {PostPriority: postPriority}});
    }
});
