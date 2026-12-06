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
        const dm = await adminClient.createDirectChannel([user.id, other.id]);
        const patched = await adminClient.patchConfig({TeamSettings: {ExperimentalEnableAutomaticReplies: true}});

        try {
            // # Open the direct message and send three messages
            const {channelsPage} = await pw.testBrowser.login(user);
            await channelsPage.goto(team.name, 'off-topic');
            await channelsPage.toBeVisible();
            await channelsPage.goto(team.name, dm.name);
            await channelsPage.toBeVisible();
            await channelsPage.postMessage('Message1');

            // * The automatic reply is the next post, and only once
            await expect(channelsPage.page.getByText(autoResponse, {exact: true})).toHaveCount(1);
            let last = await channelsPage.getLastPost();
            await last.toContainText(autoResponse);

            await channelsPage.postMessage('Message2');
            last = await channelsPage.getLastPost();
            await last.toContainText('Message2');
            await expect(channelsPage.page.getByText(autoResponse, {exact: true})).toHaveCount(1);

            await channelsPage.postMessage('Message3');
            last = await channelsPage.getLastPost();
            await last.toContainText('Message3');
            await expect(channelsPage.page.getByText(autoResponse, {exact: true})).toHaveCount(1);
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
    const dm = await adminClient.createDirectChannel([user.id, other.id]);
    const patched = await adminClient.patchConfig({TeamSettings: {ExperimentalEnableAutomaticReplies: true}});

    try {
        // # Open the direct message
        const {channelsPage, page} = await pw.testBrowser.login(user);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await channelsPage.goto(team.name, dm.name);
        await channelsPage.toBeVisible();

        // * The out-of-office notice is shown and the off-hours notice is not
        await expect(page.getByTestId('outOfOfficeWarning')).toBeVisible();
        await expect(page.getByTestId('outOfOfficeWarning')).toContainText('is out of office.');
        await expect(page.locator('.RemoteUserHour')).toHaveCount(0);
    } finally {
        await patched.restore();
    }
});
