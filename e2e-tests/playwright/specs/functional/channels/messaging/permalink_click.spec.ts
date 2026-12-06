// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

/**
 * @objective Verify a system admin reaches a private channel from its URL and from a permalink, confirming the join prompt when it is shown.
 */
test(
    'MM-T3830 System admins prompted before joining private channel via permalink',
    {tag: '@messaging', timeout: 180000},
    async ({pw}) => {
        test.setTimeout(180000);
        const {adminUser, userClient, team} = await pw.initSetup();
        const suffix = pw.random.id();
        const privateChannel = await userClient.createChannel({
            team_id: team.id,
            name: `priv-a-${suffix}`,
            display_name: `Private A ${suffix}`,
            type: 'P',
        });
        const permalinkChannel = await userClient.createChannel({
            team_id: team.id,
            name: `priv-b-${suffix}`,
            display_name: `Private B ${suffix}`,
            type: 'P',
        });
        const secret = await userClient.createPost({
            channel_id: permalinkChannel.id,
            message: `private post ${suffix}`,
        });

        // # Open the private channel from its URL. The admin stays on the team so the channel can be read.
        const {channelsPage, page} = await pw.testBrowser.login(adminUser);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();
        const declined = await openPrivate(
            page,
            channelsPage,
            `/${team.name}/channels/${privateChannel.name}`,
            privateChannel.display_name,
            false,
        );

        // * Verify cancelling the prompt does not enter the channel
        if (declined) {
            await expect(page).not.toHaveURL(new RegExp(`/${privateChannel.name}`));
        }

        // # Open the permalink and join when asked
        await openPrivate(page, channelsPage, `/${team.name}/pl/${secret.id}`, permalinkChannel.display_name, true);

        // * Verify the private post is shown
        const secretPost = await channelsPage.centerView.getPostByText(`private post ${suffix}`);
        await expect(secretPost.container).toBeVisible();
    },
);

async function openPrivate(page: Page, channelsPage: ChannelsPage, url: string, displayName: string, join: boolean) {
    await page.goto(url);
    const prompt = page.getByRole('dialog').filter({hasText: displayName});
    const title = channelsPage.centerView.header.title;
    await expect(prompt.or(title)).toBeVisible({timeout: 30000});

    if (await prompt.isVisible()) {
        await expect(prompt).toContainText(displayName);
        const buttonName = join ? /^(Yes|Join)$/ : /^(No|Cancel)$/;
        await prompt.getByRole('button', {name: buttonName}).click();
        await expect(prompt).not.toBeVisible();
        if (join) {
            await expect(title).toContainText(displayName);
        }
        return true;
    }

    await expect(title).toContainText(displayName);
    return false;
}
