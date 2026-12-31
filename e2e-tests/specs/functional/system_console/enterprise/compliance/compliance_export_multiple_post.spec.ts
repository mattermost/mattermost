// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {test} from '@mattermost/playwright-lib';

import {doInitialExport, editLastPost, exportAndExpectMessagesCount, setupComplianceExport} from './compliance_helpers';

test.describe('Compliance Export - edited posts', () => {
    let restoreConfig: (() => Promise<void>) | undefined;

    test.afterEach(async () => {
        await restoreConfig?.();
        restoreConfig = undefined;
    });

    /**
     * @objective Verify a compliance export holds the original and the edited post when posts are made and the last one is edited.
     */
    test(
        'MM-T1177_1 - Compliance export should include updated posts after editing multiple times, exporting multiple times',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post messages and edit the last post
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing one'});
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing two'});
            await editLastPost(adminClient, townSquare.id, 'This is Edit Post');

            // # Go to the compliance page and export
            // * 3 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 3);
        },
    );

    /**
     * @objective Verify a compliance export holds an edited post and the following post.
     */
    test(
        'MM-T1177_2 - Compliance export should include updated posts after editing multiple times, exporting multiple times',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post a message, edit it and post another message
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
            await editLastPost(adminClient, townSquare.id, 'This is Edit One');
            await adminClient.createPost({channel_id: townSquare.id, message: 'This is Edit Two'});

            // # Go to the compliance page and export
            // * 3 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 3);
        },
    );

    /**
     * @objective Verify editing a previously exported post is exported again in the next export.
     */
    test(
        'MM-T1177_3 - Compliance export should include updated posts after editing multiple times, exporting multiple times',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post a message and export
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
            await complianceExport.gotoAndExport();

            // # Edit the previously exported post and export again
            await editLastPost(adminClient, townSquare.id, 'This is Edit Three');
            // * 2 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 2);
        },
    );

    /**
     * @objective Verify the next export holds the edit of an exported post and a new post.
     */
    test(
        'MM-T1177_4 - Compliance export should include updated posts after editing multiple times, exporting multiple times',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post a message and export
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
            await complianceExport.gotoAndExport();

            // # Edit the exported post, post a new message and export again
            await editLastPost(adminClient, townSquare.id, 'This is Edit Three');
            await adminClient.createPost({channel_id: townSquare.id, message: 'This is the post'});
            // * 3 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 3);
        },
    );

    /**
     * @objective Verify a post edited twice before an export is exported as the original and its edits.
     */
    test(
        'MM-T1177_5 - Compliance export should include updated posts after editing multiple times, exporting multiple times',
        {tag: ['@system_console', '@enterprise', '@compliance_export']},
        async ({pw}) => {
            const setup = await setupComplianceExport(pw);
            restoreConfig = setup.restoreConfig;
            const {adminClient, townSquare, complianceExport} = setup;
            await doInitialExport(complianceExport, adminClient, townSquare.id);

            // # Post a message and edit it twice
            await adminClient.createPost({channel_id: townSquare.id, message: 'Testing'});
            await editLastPost(adminClient, townSquare.id, 'This is Edit Four');
            await editLastPost(adminClient, townSquare.id, 'This is Edit Five');

            // # Go to the compliance page and export
            // * 3 messages are exported
            await exportAndExpectMessagesCount(complianceExport, 3);
        },
    );
});
