// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

/**
 * System Console — Classification with Posts applied, then PostAttributes turned off.
 *
 * Its own file because it restarts the server, and the restart only happens under
 * Testcontainers: against any other server the flag change is skipped. The server
 * reads the flag at runtime, but a Testcontainers server sets it through an
 * MM_FEATUREFLAGS_* env var that the config store re-applies on every save, so
 * patchConfig cannot turn it off. Only a restart can.
 */

import {expect, test, getAdminClient} from '@mattermost/playwright-lib';

import {createPostWithValues, skipIfNoPostAttributesLicense} from '../../channels/post_attributes/support';

import {
    NATO_FIRST_LEVEL,
    appliesToAddResource,
    appliesToPostRow,
    applyPostsResource,
    deleteClassificationFieldsWithPosts,
    disableClassificationMarkings,
    enableClassificationMarkings,
    getClassificationFields,
    gotoClassificationAttributePage,
} from './classification_attribute_posts_helpers';
import {requireGlobalAttributesEnabled} from './global_attributes_helpers';

const FLAGS = {
    ChannelAttributes: true,
    ChannelAttributesRequired: true,
    ClassificationMarkings: true,
};

test.describe(
    'System Console - Classification with PostAttributes turned off',
    {tag: ['@system_console', '@classification_markings', '@post_attributes']},
    () => {
        test.afterEach(async () => {
            const {adminClient} = await getAdminClient();
            if (adminClient) {
                await deleteClassificationFieldsWithPosts(adminClient);
            }
        });

        /**
         * @objective Verify a post field applied while PostAttributes was on is hidden once it is off, and that
         * disabling Classification Markings still deletes it.
         *
         * The post field and its values stay in the database while the flag is off. Disabling must remove them anyway,
         * or the template could not be deleted and the admin would be stuck.
         */
        test('hides the post field and still deletes it on disable', async ({pw}) => {
            // # Apply Posts and classify a post while PostAttributes is on
            await pw.ensureFeatureFlag({...FLAGS, PostAttributes: true});
            let {adminUser, adminClient} = await requireGlobalAttributesEnabled(pw);
            await skipIfNoPostAttributesLicense();
            await deleteClassificationFieldsWithPosts(adminClient);

            const {team} = await pw.initSetup();
            let {systemConsolePage} = await pw.testBrowser.login(adminUser);

            await enableClassificationMarkings(systemConsolePage.page, adminClient);
            await gotoClassificationAttributePage(systemConsolePage.page);
            await applyPostsResource(systemConsolePage.page, adminClient);

            const {post: postField, template} = await getClassificationFields(adminClient);
            const options = (template?.attrs?.options ?? []) as Array<{id: string; name: string}>;
            const channel = await adminClient.getChannelByName(team.id, 'town-square');
            const post = await createPostWithValues(adminClient, channel.id, 'classified before the flag went off', [
                {field_id: postField!.id, value: options.find((o) => o.name === NATO_FIRST_LEVEL)!.id},
            ]);

            // # Turn PostAttributes off. The restart replaces the server, so fetch fresh clients.
            await pw.ensureFeatureFlag({...FLAGS, PostAttributes: false});
            ({adminUser, adminClient} = await requireGlobalAttributesEnabled(pw));
            ({systemConsolePage} = await pw.testBrowser.login(adminUser));
            const {page} = systemConsolePage;

            // * The page has no Posts row and Add offers no Posts
            await gotoClassificationAttributePage(page);
            await expect(appliesToPostRow(page)).toHaveCount(0);
            await expect(appliesToAddResource(page)).toHaveCount(0);

            // * The post field and the post's value are still there
            expect((await getClassificationFields(adminClient)).post?.id).toBe(postField!.id);
            const values = await adminClient.getPropertyValues<Array<{field_id: string}>>(
                'access_control',
                'post',
                post.id,
            );
            expect(values.some((v) => v.field_id === postField!.id)).toBe(true);

            // # Disable Classification Markings
            await disableClassificationMarkings(page, adminClient);

            // * The template and every linked field, post included, are gone
            await expect
                .poll(async () => Object.values(await getClassificationFields(adminClient)).filter(Boolean))
                .toEqual([]);
        });
    },
);
