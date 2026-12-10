// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

const autoResponse = "I'm off today on PTO. I'll be back on Monday, October 13th.";

/**
 * @objective Verify an out-of-office automatic reply is sent only once in a direct message on the same day.
 */
test(
    'MM-T4004 Out-of-office automatic reply sends only one in a direct message within one calendar day',
    {tag: '@messaging'},
    async ({pw}) => {
        const {adminClient, user, team} = await pw.initSetup();
        const other = await pw.createNewUserProfile(adminClient, {prefix: 'ooo'});
        await adminClient.addToTeam(team.id, other.id);
        await adminClient.patchUser({
            id: other.id,
            notify_props: {
                ...other.notify_props,
                auto_responder_active: 'true',
                auto_responder_message: autoResponse,
            },
        });
        await adminClient.createDirectChannel([user.id, other.id]);
        const patched = await adminClient.patchConfig({TeamSettings: {ExperimentalEnableAutomaticReplies: true}});

        try {
            // # Open the direct message and send three messages
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();
            await channelsPage.goto(team.name, `@${other.username}`);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('Message1');

            // * The automatic reply is the single thread reply under that message
            const root = await channelsPage.getLastPost();
            await expect(root.container.getByRole('button', {name: '1 reply'})).toBeVisible();
            const rootPost = channelsPage.centerView.container.locator(`#post_${await root.getId()}`);
            await rootPost.getByRole('button', {name: '1 reply'}).click();
            await expect(channelsPage.sidebarRight.container.getByText(autoResponse)).toHaveCount(1);
            await channelsPage.sidebarRight.close();

            await channelsPage.postMessage('Message2');
            await expect(rootPost.getByRole('button', {name: '1 reply'})).toBeVisible();

            await channelsPage.postMessage('Message3');
            await expect(rootPost.getByRole('button', {name: '1 reply'})).toBeVisible();
        } finally {
            await patched.restore();
        }
    },
);

/**
 * @objective Verify an out-of-office notice is shown above the direct-message composer and the off-hours notice is not.
 */
test('shows out-of-office notice above the DM composer', {tag: '@messaging'}, async ({pw}) => {
    const {adminClient, user, team} = await pw.initSetup();
    const other = await pw.createNewUserProfile(adminClient, {prefix: 'ooo-notice'});
    await adminClient.addToTeam(team.id, other.id);
    await adminClient.patchUser({
        id: other.id,
        notify_props: {
            ...other.notify_props,
            auto_responder_active: 'true',
            auto_responder_message: autoResponse,
        },
    });
    await adminClient.createDirectChannel([user.id, other.id]);
    const patched = await adminClient.patchConfig({TeamSettings: {ExperimentalEnableAutomaticReplies: true}});

    try {
        // # Open the direct message
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, `@${other.username}`);
        await channelsPage.toBeVisible();

        // * The out-of-office notice is shown once a message is sent, and the off-hours notice is not
        await channelsPage.postMessage('hello');
        await expect(page.getByText(/is out of office\./)).toBeVisible();
        await expect(page.locator('.RemoteUserHour')).toHaveCount(0);
    } finally {
        await patched.restore();
    }
});
