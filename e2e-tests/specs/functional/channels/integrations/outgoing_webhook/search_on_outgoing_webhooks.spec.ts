// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';

import {createOutgoingWebhook} from './outgoing_webhook_helpers';

/**
 * @objective Verify the outgoing webhooks list can be searched case-insensitively, by partial and special-character text.
 */
test('MM-T614 Search on Outgoing Webhooks page', {tag: '@integrations'}, async ({pw, request}) => {
    await pw.requireWebhook(request);

    const alpha = 'Alpha Common';
    const bravo = 'Bravo & $ @';
    const charlie = 'Charlie Common';

    const {adminClient, adminUser, team} = await pw.initSetup();
    await createOutgoingWebhook(adminClient, team.id, {display_name: alpha, trigger_words: ['apple']});
    await createOutgoingWebhook(adminClient, team.id, {display_name: bravo, trigger_words: ['banana']});
    await createOutgoingWebhook(adminClient, team.id, {display_name: charlie, trigger_words: ['carrot']});

    const {integrationsPage} = await pw.testBrowser.login(adminUser!);
    await integrationsPage.gotoSection(team.name, 'outgoingWebhooks');

    const {container: list} = integrationsPage.list;
    const search = integrationsPage.list.searchInput;

    const verifyList = async (contain: string[], notContain: string[]) => {
        for (const name of contain) {
            await expect(integrationsPage.list.textInList(name, true)).toBeVisible();
        }
        for (const name of notContain) {
            await expect(integrationsPage.list.textInList(name, true)).toHaveCount(0);
        }
    };

    // # Search for lower-case alpha
    await search.fill('alpha');

    // * Only Alpha is listed
    await verifyList([alpha], [bravo, charlie]);

    // # Search for upper-case BRAVO
    await search.fill('BRAVO');

    // * Only Bravo is listed
    await verifyList([bravo], [alpha, charlie]);

    // # Search for mixed-case partial text
    await search.fill('cHaRl');

    // * Only Charlie is listed
    await verifyList([charlie], [alpha, bravo]);

    // # Search for random text
    await search.fill('missing');

    // * No results are shown
    await expect(list).toContainText('No outgoing webhooks match missing');

    // # Search for a special character
    await search.fill('$');

    // * Only Bravo is listed
    await verifyList([bravo], [alpha, charlie]);

    // # Search for a common term
    await search.fill('common');

    // * Alpha and Charlie are listed
    await verifyList([alpha, charlie], [bravo]);
});
