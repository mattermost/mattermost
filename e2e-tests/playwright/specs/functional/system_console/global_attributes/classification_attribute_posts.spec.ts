// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — applying the Classification attribute to Posts.
 *
 * Posts is applied by hand from the Classification attribute page, never by turning
 * Classification Markings on. Applying it adds a classification picker to every
 * user's composer.
 */

import type {Client4} from '@mattermost/client';

import {expect, test, getAdminClient} from '@mattermost/playwright-lib';

import {
    chooseOption,
    createPostWithValues,
    skipIfNoPostAttributesLicense,
    stageField,
    waitForCreatePost,
} from '../../channels/post_attributes/support';
import {CLASSIFICATION_MARKINGS_ADMIN_PATH} from '../site_configuration/classification_markings_helpers';
import {backfillChannelAttribute} from '../../channels/channel_attributes/helpers';

import {findChannelField} from './applies_to_helpers';
import {requireGlobalAttributesEnabled} from './global_attributes_helpers';
import {
    NATO_FIRST_LEVEL,
    appliesToAddResource,
    appliesToAddResourceItem,
    appliesToPostRow,
    applyPostsResource,
    askToRemovePostsResource,
    deleteClassificationFieldsWithPosts,
    disableClassificationMarkings,
    enableClassificationMarkings,
    getClassificationFields,
    gotoClassificationAttributePage,
} from './classification_attribute_posts_helpers';

const FEATURE_FLAGS = {
    ChannelAttributes: true,
    ChannelAttributesRequired: true,
    ClassificationMarkings: true,
    PostAttributes: true,
};
const CHIPS = 'post-attributes-chips';

async function levelId(adminClient: Client4, levelName: string) {
    const {template} = await getClassificationFields(adminClient);
    const options = (template?.attrs?.options ?? []) as Array<{id: string; name: string}>;
    const option = options.find((o) => o.name === levelName);
    if (!option) {
        throw new Error(`classification level ${levelName} not found on the template`);
    }
    return option.id;
}

test.describe(
    'System Console - applying Classification to Posts',
    {tag: ['@system_console', '@classification_markings', '@post_attributes']},
    () => {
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
         * @objective Verify turning Classification Markings on applies Channels but not Posts.
         */
        test('turning classification on does not apply Posts', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;

            // # Turn Classification Markings on and open the Classification attribute page
            await enableClassificationMarkings(page, adminClient);
            await gotoClassificationAttributePage(page);

            // * Channels is applied, Posts is not
            await expect(systemConsolePage.globalAttributes.appliesToChannels.row).toBeVisible();
            await expect(appliesToPostRow(page)).toHaveCount(0);

            // * Add resource opens a menu that offers only Posts, and picking it stages Posts
            await appliesToAddResource(page).click();
            await expect(appliesToAddResourceItem(page, 'channel')).toHaveCount(0);
            await appliesToAddResourceItem(page, 'post').click();
            await expect(appliesToPostRow(page)).toBeVisible();

            // * No post field is linked to the template
            const fields = await getClassificationFields(adminClient);
            expect(fields.template).toBeDefined();
            expect(fields.channel).toBeDefined();
            expect(fields.post).toBeUndefined();
        });

        /**
         * @objective Verify the help line on Classification Markings points to the Classification attribute page.
         */
        test('shows a help line linking to the Classification attribute page', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;

            // # Turn classification on, so the attribute page the link opens has a definition to show
            await enableClassificationMarkings(page, adminClient);
            await page.goto(CLASSIFICATION_MARKINGS_ADMIN_PATH);

            // * The help line is there and its link opens the Classification attribute page
            const hint = page.getByTestId('classificationPostsHint');
            await expect(hint).toBeVisible();
            await hint.getByRole('link').click();

            // * It lands on the Classification attribute page itself, loaded, not the attribute list
            await expect(page).toHaveURL(/manage_attributes\/classification/);
            await expect(page.getByTestId('classificationAttributeName')).toBeVisible();
        });

        /**
         * @objective Verify an admin can apply Posts and a regular user can then classify a post.
         */
        test('applies Posts, then a user classifies a post from the composer', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {user, team} = await pw.initSetup();
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);

            // # Turn classification on and apply Posts
            await enableClassificationMarkings(systemConsolePage.page, adminClient);
            await gotoClassificationAttributePage(systemConsolePage.page);
            await applyPostsResource(systemConsolePage.page, adminClient);

            // * The post field exists and the Posts row is shown
            const {post: postField, template} = await getClassificationFields(adminClient);
            expect(postField?.linked_field_id).toBe(template?.id);
            await expect(appliesToPostRow(systemConsolePage.page)).toBeVisible();

            // # As a regular user, pick a level from the composer and send
            const {page, channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'town-square');
            await channelsPage.toBeVisible();

            const composer = channelsPage.centerView.postCreate;
            await stageField(page, composer.container, postField!);
            await chooseOption(page, NATO_FIRST_LEVEL);

            const message = `classified ${pw.random.id()}`;
            await composer.writeMessage(message);
            const request = waitForCreatePost(page);
            await composer.sendMessage();
            await request;

            // * The new post carries a chip with the level name
            const sent = channelsPage.centerView.container.getByTestId('postView').filter({hasText: message});
            await expect(sent.getByTestId(CHIPS).getByText(NATO_FIRST_LEVEL, {exact: true})).toBeVisible();
        });

        /**
         * @objective Verify removing Posts asks first, and that confirming deletes the field and the post's chip.
         */
        test('removes Posts only after confirming', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {user, team} = await pw.initSetup();
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;

            // # Apply Posts and classify a post
            await enableClassificationMarkings(page, adminClient);
            await gotoClassificationAttributePage(page);
            await applyPostsResource(page, adminClient);

            const {post: postField} = await getClassificationFields(adminClient);
            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const message = `to be unclassified ${pw.random.id()}`;
            await createPostWithValues(adminClient, channel.id, message, [
                {field_id: postField!.id, value: await levelId(adminClient, NATO_FIRST_LEVEL)},
            ]);

            // # Ask to remove, then cancel
            await askToRemovePostsResource(page);
            await page.getByRole('button', {name: 'Cancel'}).click();

            // * Nothing was deleted
            await expect(appliesToPostRow(page)).toBeVisible();
            expect((await getClassificationFields(adminClient)).post).toBeDefined();

            // # Ask again and confirm
            await askToRemovePostsResource(page);
            await page.getByRole('button', {name: 'Remove and delete values'}).click();

            // * The row is gone, Add offers Posts again, and the field is deleted
            await expect(appliesToPostRow(page)).toHaveCount(0);
            await expect(appliesToAddResource(page)).toBeVisible();
            await expect.poll(async () => (await getClassificationFields(adminClient)).post).toBeUndefined();

            // * Channels is untouched
            expect((await getClassificationFields(adminClient)).channel).toBeDefined();

            // * After a reload the post no longer shows a chip
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, channel.name);
            await channelsPage.toBeVisible();
            const post = channelsPage.centerView.container.getByTestId('postView').filter({hasText: message});
            await expect(post).toBeVisible();
            await expect(post.getByTestId(CHIPS)).toHaveCount(0);
        });

        /**
         * @objective Verify Classification Markings can be disabled while Posts is applied and a post is classified.
         */
        test('disables Classification Markings with Posts applied', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {team} = await pw.initSetup();
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page} = systemConsolePage;

            // # Apply Posts and classify a post
            await enableClassificationMarkings(page, adminClient);
            await gotoClassificationAttributePage(page);
            await applyPostsResource(page, adminClient);

            const {post: postField} = await getClassificationFields(adminClient);
            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            await createPostWithValues(adminClient, channel.id, `classified ${pw.random.id()}`, [
                {field_id: postField!.id, value: await levelId(adminClient, NATO_FIRST_LEVEL)},
            ]);

            // # Turn Classification Markings off (the helper checks the save succeeded)
            await disableClassificationMarkings(page, adminClient);

            // * The template and every linked field are gone
            await expect
                .poll(async () => Object.values(await getClassificationFields(adminClient)).filter(Boolean))
                .toEqual([]);
        });

        /**
         * @objective Verify the Channels Required setting still saves, and Posts stays applied, when Posts is also applied.
         *
         * Required is refused while an active channel has no level, so every channel gets one through the API first.
         */
        test('keeps Channels Required working with Posts applied', async ({pw}) => {
            const {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            const {systemConsolePage} = await pw.testBrowser.login(adminUser);
            const {page, globalAttributes} = systemConsolePage;
            const {appliesToChannels} = globalAttributes;

            // # Apply Posts, then give every active channel a level
            await enableClassificationMarkings(page, adminClient);
            await gotoClassificationAttributePage(page);
            await applyPostsResource(page, adminClient);

            const {channel: channelField} = await getClassificationFields(adminClient);
            await backfillChannelAttribute(adminClient, channelField!, await levelId(adminClient, NATO_FIRST_LEVEL));
            await gotoClassificationAttributePage(page);

            // # Turn Required on for Channels and save
            await appliesToChannels.setRequired(true);
            await globalAttributes.saveInPlace();

            // * The channel field is now required
            expect((await findChannelField(adminClient, 'classification'))?.attrs?.required).toBe(true);

            // # Reload
            await gotoClassificationAttributePage(page);

            // * Required is kept and Posts is still applied
            await expect(appliesToChannels.requiredToggle).toBeChecked();
            await expect(appliesToPostRow(page)).toBeVisible();
            expect((await getClassificationFields(adminClient)).post).toBeDefined();
            await expect(appliesToAddResource(page)).toHaveCount(0);
        });
    },
);
