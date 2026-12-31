// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Response} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';
import type {PropertyField} from '@mattermost/types/properties';

import {expect, test, optionId} from '@mattermost/playwright-lib';

import {
    GROUP,
    OBJECT_TYPE,
    createField,
    deleteFields,
    dropFieldUpdates,
    fieldName,
    modalTrigger,
    openModalFromPostMenu,
    purgeFields,
    sentValues,
    setPostValues,
    waitForCreatePost,
    skipIfNoPostAttributesLicense,
} from './support';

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
            await channelsPage.postAttributes.composer(scope).openPicker();
            await expect(channelsPage.postAttributes.pickerItem(everywhere.name)).toBeVisible();
            await expect(channelsPage.postAttributes.pickerItem(note.name)).toBeVisible();
            await channelsPage.postAttributes.dismissMenu();

            // # Stage one of each and send
            await channelsPage.postAttributes.composer(scope).stage(everywhere.name);
            await channelsPage.postAttributes.chooseOption('High');
            await channelsPage.postAttributes.composer(scope).stage(note.name);
            await channelsPage.postAttributes.composer(scope).input(note.name).fill(`in the ${label}`);
            await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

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
            const sent = channelsPage.centerView.postViewWithText(`${label} ${suffix}`);
            await expect(channelsPage.postAttributes.onPost(sent).optionChip).toHaveText('High');
            await expect(channelsPage.postAttributes.onPost(sent).textChip).toHaveText(`in the ${label}`);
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
        await expect(channelsPage.postAttributes.onPost(onScreen.container).optionChip).toHaveText('High');

        // # Open the post for editing from the empty composer
        await channelsPage.centerView.postCreate.input.press('ArrowUp');
        const edit = channelsPage.centerView.postEdit;
        await expect(edit.input).toBeVisible();

        // * Verify the edit box has no chips and no add control
        await expect(channelsPage.postAttributes.composer(edit.container).chips).toHaveCount(0);
        await expect(channelsPage.postAttributes.composer(edit.container).plus).toHaveCount(0);
        await expect(channelsPage.postAttributes.composer(edit.container).inlineAdd).toHaveCount(0);

        // # Change the message and save
        await edit.input.fill(`edited ${suffix}`);
        const patch = page.waitForRequest((request) => {
            return request.method() === 'PUT' && new URL(request.url()).pathname.includes(`/api/v4/posts/${post.id}`);
        });
        await edit.sendMessageButton.click();

        // * Verify the post kept its chip
        await patch;
        await expect(onScreen.container).toContainText(`edited ${suffix}`);
        await expect(channelsPage.postAttributes.onPost(onScreen.container).optionChip).toHaveText('High');

        // # Reload, so what is shown is what the server stored
        await channelsPage.reload();
        await channelsPage.toBeVisible();

        // * Verify the value is unchanged
        const reloaded = await channelsPage.centerView.getPostById(post.id);
        await expect(reloaded.container).toContainText(`edited ${suffix}`);
        await expect(channelsPage.postAttributes.onPost(reloaded.container).optionChip).toHaveText('High');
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
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('High');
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
        await expect(channelsPage.postAttributes.composer(scope).chips).toHaveCount(0);
        await expect(composer.input).toHaveValue('');
        const failed = channelsPage.centerView.postViewWithText(`refused ${suffix}`);
        await expect(channelsPage.postAttributes.retryLink(failed)).toBeVisible();

        // # Retry
        let again = waitForCreatePost(page);
        let answer = createAnswer();
        await channelsPage.postAttributes.retryLink(failed).click();

        // * Verify the same values are sent again, and refused the same way
        expect(sentValues(await again)).toEqual(expected);
        await expectRefused(await answer);
        await expect(channelsPage.postAttributes.retryLink(failed)).toBeVisible();

        // # Let members set it again, and Retry
        await adminClient.patchPropertyField(GROUP, OBJECT_TYPE, level.id, {permission_values: 'member'});
        again = waitForCreatePost(page);
        answer = createAnswer();
        await channelsPage.postAttributes.retryLink(failed).click();

        // * Verify the values are sent a third time, accepted, and the chip is on the post
        expect(sentValues(await again)).toEqual(expected);
        expect((await answer).status()).toBe(201);
        await expect(
            channelsPage.postAttributes.onPost(channelsPage.centerView.postViewWithText(`refused ${suffix}`))
                .optionChip,
        ).toHaveText('High');

        // # Take the permission away again, send a second post and cancel it
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('High');
        await adminClient.patchPropertyField(GROUP, OBJECT_TYPE, level.id, {permission_values: 'sysadmin'});
        await composer.writeMessage(`cancelled ${suffix}`);
        const second = waitForCreatePost(page);
        await composer.sendMessage();
        await second;

        const cancelled = channelsPage.centerView.postViewWithText(`cancelled ${suffix}`);
        await expect(channelsPage.postAttributes.cancelLink(cancelled)).toBeVisible();
        await channelsPage.postAttributes.cancelLink(cancelled).click();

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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # Stage the multiselect and leave its menu open
        await channelsPage.postAttributes.composer(scope).stage(tags.name);

        // * Verify the chip is the outlined name, has no remove button, and the add control reads "Add"
        const chip = channelsPage.postAttributes.composer(scope).chip(tags.name);
        await expect(chip).toHaveClass(/PostAttributesComposerChip--empty/);
        await expect(channelsPage.postAttributes.composer(scope).remove(tags.name)).toHaveCount(0);
        await expect(channelsPage.postAttributes.composer(scope).inlineAdd).toHaveText('Add');
        await expect(channelsPage.postAttributes.composer(scope).hiddenAddButton).toHaveCount(1);

        // # Tick an option
        await channelsPage.postAttributes.chooseOption('Red', {multi: true});

        // * Verify the remove button is now inside the chip, which is no longer the outline
        await expect(channelsPage.postAttributes.composer(scope).chipRemove(tags.name)).toBeVisible();
        await expect(chip).not.toHaveClass(/PostAttributesComposerChip--empty/);

        // # Untick it again
        await channelsPage.postAttributes.chooseOption('Red', {multi: true});

        // * Verify the remove button is gone and the chip is the outline again
        await expect(channelsPage.postAttributes.composer(scope).remove(tags.name)).toHaveCount(0);
        await expect(chip).toHaveClass(/PostAttributesComposerChip--empty/);
        await channelsPage.postAttributes.dismissMenu();
        await expect(chip).toHaveCount(0);

        // # Stage a text field, type nothing, and move focus to the message box
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await expect(channelsPage.postAttributes.composer(scope).input(note.name)).toBeFocused();
        await expect(channelsPage.postAttributes.composer(scope).remove(note.name)).toHaveCount(0);
        await composer.input.click();

        // * Verify the empty text chip is removed
        await expect(channelsPage.postAttributes.composer(scope).chip(note.name)).toHaveCount(0);

        // # Stage a user field, choose nobody, and move focus to the message box
        await channelsPage.postAttributes.composer(scope).stage(owner.name);
        await expect(channelsPage.postAttributes.composer(scope).chipInput(owner.name)).toBeFocused();
        await composer.input.click();

        // * Verify the empty user chip is removed
        await expect(channelsPage.postAttributes.composer(scope).chip(owner.name)).toHaveCount(0);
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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const scope = channelsPage.centerView.postCreate.container;

        // # Stage each user field, which opens its picker
        await channelsPage.postAttributes.composer(scope).stage(owner.name);

        // * Verify the single user picker's combobox is named after its field
        await expect(channelsPage.postAttributes.composer(scope).combobox(owner.name)).toBeVisible();

        await channelsPage.postAttributes.composer(scope).stage(reviewers.name);

        // * Verify so is the multiuser picker's
        await expect(channelsPage.postAttributes.composer(scope).combobox(reviewers.name)).toBeVisible();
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
                await channelsPage.postAttributes.composer(scope).stage(level.name);
                await channelsPage.postAttributes.chooseOption('Low');
                await channelsPage.postAttributes.composer(scope).trigger(level.name).click();

                const menu = channelsPage.postAttributes.menuPaper();
                await expect(menu).toBeVisible();

                const chipBox = await channelsPage.postAttributes.composer(scope).chip(level.name).boundingBox();
                const menuBox = await menu.boundingBox();

                // * Verify the menu ends at or above the chip's top edge, and the chip is still on screen
                expect(menuBox!.y + menuBox!.height).toBeLessThanOrEqual(chipBox!.y + 1);
                await expect(channelsPage.postAttributes.composer(scope).chip(level.name)).toBeVisible();

                await channelsPage.postAttributes.dismissMenu();
                await expect(menu).toHaveCount(0);
                await channelsPage.postAttributes.composer(scope).remove(level.name).click();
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
            const modalMenu = channelsPage.postAttributes.menuPaper();
            await expect(modalMenu).toBeVisible();
            const triggerBox = await modalTrigger(page, level).boundingBox();
            const modalMenuBox = await modalMenu.boundingBox();
            expect(modalMenuBox!.y).toBeGreaterThanOrEqual(triggerBox!.y + triggerBox!.height - 1);

            // * Verify the modal's add control still reads "Add attribute"
            await channelsPage.postAttributes.dismissMenu();
            await expect(channelsPage.postAttributes.modalInlineAdd).toHaveText('Add attribute');
        } finally {
            await deleteFields(adminClient, created);
            await adminClient.patchConfig({ServiceSettings: {CollapsedThreads: collapsedThreads}});
        }
    },
);

/**
 * @objective Verify every kind of composer chip is the height of a chip under a post, 18px:
 * an empty one, an option with a value, a text value at rest and a multiuser.
 *
 * @precondition The PostAttributes feature flag is enabled.
 */
test('draws every composer chip 18px tall', {tag: '@post_attributes'}, async ({pw}) => {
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

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const composer = channelsPage.centerView.postCreate;
        const scope = composer.container;

        // # An option with a value
        await channelsPage.postAttributes.composer(scope).stage(level.name);
        await channelsPage.postAttributes.chooseOption('Low');

        // # A text value, at rest
        await channelsPage.postAttributes.composer(scope).stage(note.name);
        await channelsPage.postAttributes.composer(scope).input(note.name).fill('Q3 planning');
        await channelsPage.postAttributes.composer(scope).input(note.name).press('Enter');

        // # A multiuser with two people
        await channelsPage.postAttributes.composer(scope).stage(reviewers.name);
        const reviewersInput = channelsPage.postAttributes.composer(scope).chipInput(reviewers.name);
        await reviewersInput.fill(alice.username);
        await channelsPage.postAttributes.userOption(alice.username).click();
        await reviewersInput.fill(bob.username);
        await channelsPage.postAttributes.userOption(bob.username).click();
        await composer.input.click();

        // # An option chip with no value, its menu left open
        await channelsPage.postAttributes.composer(scope).stage(empty.name);

        // * Verify every chip is 18px tall
        for (const field of [level, note, reviewers, empty]) {
            const box = await channelsPage.postAttributes.composer(scope).chip(field.name).boundingBox();
            expect(Math.abs(box!.height - 18), `${field.name} is ${box!.height}px tall`).toBeLessThanOrEqual(0.5);
        }
    } finally {
        await deleteFields(adminClient, created);
    }
});
