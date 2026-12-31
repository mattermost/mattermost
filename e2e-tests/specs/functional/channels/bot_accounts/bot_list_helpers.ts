// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {expect} from '@mattermost/playwright-lib';
import type {IntegrationsPage, PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a bot through the Integrations > Bot Accounts form and returns the text of the confirmation page.
 * The confirmation page is left open.
 */
export async function createBotInteractive(integrationsPage: IntegrationsPage, team: Team, username: string) {
    // # Visit the Integrations > Bot Accounts page
    await integrationsPage.gotoSection(team.name, 'botAccounts');

    // # Click add bot, then fill and submit the form
    await integrationsPage.list.add('botAccounts');
    await integrationsPage.bots.fillAndSave(username, 'Test Bot');

    // * Verify the confirmation page
    await expect(integrationsPage.page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm(\\?.*)?$`), {
        timeout: 60000,
    });

    // * Verify the confirmation form and token
    const confirmation = integrationsPage.confirmation.container;
    await expect(confirmation).toContainText('Setup Successful');
    await expect(confirmation).toContainText(/Token: [a-zA-Z0-9]{26}/);
    return confirmation.innerText();
}

/** Creates another system admin and a client logged in as that admin. */
export async function createSysadmin(pw: PlaywrightExtended, adminClient: Client4) {
    const sysadmin = await pw.createNewUserProfile(adminClient, {prefix: 'sysadmin'});
    await adminClient.updateUserRoles(sysadmin.id, 'system_user system_admin');
    const {client} = await pw.makeClient(sysadmin);
    return {sysadmin, client};
}
