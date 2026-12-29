// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, setupFileServer, test, withPatchedConfig} from '@mattermost/playwright-lib';

import {enableExpandedLinkPreviews} from './helpers';

let fileServerUrl: string;
setupFileServer().then((serverUrl) => {
    fileServerUrl = serverUrl;
});

/**
 * @objective Verify the previews of links to images render and can be collapsed and expanded.
 *
 * @precondition
 * Known issue. The images are served by the local file server instead of shortened links resolved by
 * external hosts, so the test does not depend on internet access.
 */
test('MM-T332 Image link preview - Bitly links for images and YouTube', {tag: '@file_attachments'}, async ({pw}) => {
    const {adminClient, team, user, userClient} = await pw.initSetup();
    await enableExpandedLinkPreviews(userClient, user);

    await withPatchedConfig(
        adminClient,
        {
            ServiceSettings: {
                EnableLinkPreviews: true,
                AllowedUntrustedInternalConnections: new URL(fileServerUrl).hostname,
            },
        },
        async () => {
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();

            // # Links to two different images
            const links = [`${fileServerUrl}/small-image.png`, `${fileServerUrl}/mattermost-icon.png`];

            for (const link of links) {
                // # Post a link to an externally hosted image
                await channelsPage.postMessage(link);
                const post = await channelsPage.getLastPost();
                const toggle = post.container.getByLabel('Toggle Embed Visibility');
                const thumbnail = post.container.getByLabel('file thumbnail');

                // * Verify it renders correctly in the center channel
                await expect(toggle).toBeVisible();
                await expect(toggle).toHaveAttribute('data-expanded', 'true');
                await expect(thumbnail).toBeVisible();

                // # Click the collapse arrows to collapse the image preview
                await toggle.click();

                // * Verify it collapses
                await expect(toggle).toHaveAttribute('data-expanded', 'false');
                await expect(thumbnail).toHaveCount(0);

                // # Click the expand arrows to expand the image preview again
                await toggle.click();

                // * Verify it expands
                await expect(toggle).toHaveAttribute('data-expanded', 'true');
                await expect(thumbnail).toBeVisible();
            }
        },
    );
});
