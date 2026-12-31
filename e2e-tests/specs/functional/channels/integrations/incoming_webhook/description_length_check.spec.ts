// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

/**
 * @objective Verify the incoming and outgoing webhook description fields accept at most 500 characters.
 */
test('MM-T636 Description field length check', {tag: ['@channels', '@integrations']}, async ({pw}) => {
    const maxDescription = '1234567890'.repeat(50);
    const overMaxDescription = `${maxDescription}123`;

    const {adminUser, team} = await pw.initSetup();
    const {integrationsPage} = await pw.testBrowser.login(adminUser);

    for (const type of ['incomingWebhooks', 'outgoingWebhooks'] as const) {
        // # Visit the add page
        await integrationsPage.gotoAdd(team.name, type);
        const {description} = integrationsPage.form;

        // * The description field accepts 500 characters
        await description.fill(maxDescription);
        await expect(description).toHaveValue(maxDescription);

        // * Typing more than 500 characters is truncated
        await description.clear();
        await description.pressSequentially(overMaxDescription);
        await expect(description).toHaveValue(maxDescription);
    }
});
