// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, testConfig} from '@mattermost/playwright-lib';

const ATTACHMENT_TEXT_COLLAPSE_HEIGHT = 200;

const bulletGroup = ['* user: `x`', '  * a: `1`', '  * b: `2`', '  * c: `3`', '  * d: `4`', '  * e: `5`'].join('\n');
const longAttachmentText = Array.from({length: 6}, () => bulletGroup).join('\n\n---\n\n');

/**
 * @objective Verify long message attachment text rendered through MM Blocks collapses at 200px behind
 * a "Show more" toggle and expands on click, matching the legacy attachment renderer.
 */
test(
    'MM-73287 collapses long message attachment text with Show more',
    {tag: '@message_attachments'},
    async ({pw}) => {
        const {team, user, adminClient} = await pw.initSetup();

        const channels = await adminClient.getMyChannels(team.id);
        const townSquare = channels.find((ch) => ch.name === 'town-square');
        if (!townSquare) {
            throw new Error('Town Square channel not found');
        }

        // # Post an attachment with long text and a field through an incoming webhook
        const webhook = await adminClient.createIncomingWebhook({
            channel_id: townSquare.id,
            display_name: 'E2E Long Attachment Hook',
        });
        const resp = await fetch(`${testConfig.baseURL}/hooks/${webhook.id}`, {
            method: 'POST',
            headers: {'Content-Type': 'application/json'},
            body: JSON.stringify({
                text: 'alert',
                attachments: [{
                    color: '#f2b134',
                    text: longAttachmentText,
                    fields: [{title: 'Severity', value: 'high', short: true}],
                }],
            }),
        });
        expect(resp.ok).toBe(true);

        const {channelsPage} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        const lastPost = await channelsPage.getLastPost();
        const blocks = lastPost.container.locator('.mm-blocks');
        const textContainer = blocks.locator('.post-message__text-container');
        const toggle = blocks.locator('#showMoreButton');

        // * Attachment text is capped at 200px with a Show more toggle, and the field stays visible
        await expect(toggle).toHaveText('Show more');
        await expect(textContainer).toHaveCSS('max-height', `${ATTACHMENT_TEXT_COLLAPSE_HEIGHT}px`);
        const collapsedHeight = (await textContainer.boundingBox())!.height;
        expect(collapsedHeight).toBeLessThanOrEqual(ATTACHMENT_TEXT_COLLAPSE_HEIGHT);
        await expect(blocks.getByText('Severity', {exact: true})).toBeVisible();

        // # Expand the attachment text
        await toggle.click();

        // * The full text is shown and the toggle reads Show less
        await expect(toggle).toHaveText('Show less');
        await expect(textContainer).toHaveCSS('max-height', 'none');
        const expandedHeight = (await textContainer.boundingBox())!.height;
        expect(expandedHeight).toBeGreaterThan(ATTACHMENT_TEXT_COLLAPSE_HEIGHT);
    },
);
