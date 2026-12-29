// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {Client4} from '@mattermost/client';
import type {Team} from '@mattermost/types/teams';

import {expect} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/** Narrows the paginated Bot Accounts list to the bots matching `text`, so a bot is on the first page however many exist. */
export async function searchBotList(page: Page, text: string) {
    await page.getByRole('searchbox', {name: 'Search Bot Accounts'}).fill(text);
}

/** The row of one bot in Integrations > Bot Accounts. */
export function botRow(page: Page, fullDisplayName: string) {
    return page.locator('.backstage-list__item').filter({has: page.getByText(fullDisplayName, {exact: true})});
}

/**
 * Creates a bot through the Integrations > Bot Accounts form and returns the text of the confirmation page.
 * The confirmation page is left open.
 */
export async function createBotInteractive(page: Page, team: Team, username: string) {
    // # Visit the Integrations > Bot Accounts page
    await page.goto(`/${team.name}/integrations/bots`);

    // # Click add bot, then fill and submit the form
    await page.locator('#addBotAccount').click();
    await page.locator('#username').fill(username);
    await page.locator('#displayName').fill('Test Bot');
    await page.locator('#saveBot').click();

    // * Verify the confirmation page
    await expect(page).toHaveURL(new RegExp(`/${team.name}/integrations/confirm(\\?.*)?$`), {timeout: 60000});

    // * Verify the confirmation form and token
    const confirmation = page.locator('div.backstage-form');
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
