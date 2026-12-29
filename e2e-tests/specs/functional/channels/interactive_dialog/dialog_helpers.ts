// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page, APIRequestContext} from '@playwright/test';
import type {Command} from '@mattermost/types/integrations';
import type {UserProfile} from '@mattermost/types/users';

import {expect, testConfig} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/** URL the Mattermost server uses to reach the webhook sidecar. */
export const webhookUrl = () => testConfig.webhookInternalUrl;

/**
 * Creates a fresh team + user and a slash command that POSTs to the webhook sidecar.
 * Returns the created command so callers can build the matching dialog payload.
 */
export async function setupDialogCommand(
    pw: PlaywrightExtended,
    request: APIRequestContext,
    opts: {trigger: string; requestPath: string; description?: string; displayName?: string; method?: 'P' | 'G'},
) {
    await pw.requireWebhook(request);
    const setup = await pw.initSetup();
    const command = await setup.adminClient.addCommand({
        auto_complete: false,
        description: opts.description ?? `Test for ${opts.trigger}`,
        display_name: opts.displayName ?? opts.trigger,
        icon_url: '',
        method: opts.method ?? 'P',
        team_id: setup.team.id,
        trigger: opts.trigger,
        url: `${webhookUrl()}${opts.requestPath}`,
        username: '',
    } as unknown as Command);
    return {...setup, command};
}

export async function loginAndOpenTeam(pw: PlaywrightExtended, user: UserProfile, teamName: string) {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, 'town-square');
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

/** Posts a slash command from the center textbox. */
export async function postSlashCommand(channelsPage: {centerView: {postCreate: any}}, text: string) {
    await channelsPage.centerView.postCreate.input.fill(text);
    await channelsPage.centerView.postCreate.sendMessage();
}

/** The interactive dialog (Apps Form) modal. */
export function appsModal(page: Page) {
    return page.locator('#appsModal');
}

/**
 * Closes the dialog through its header close button and waits for it to go away.
 */
export async function closeAppsModal(page: Page) {
    const modal = appsModal(page);
    await modal.getByRole('button', {name: 'Close'}).first().click();
    await expect(modal).not.toBeVisible();
}

/**
 * Serves dynamic select lookups from the webhook sidecar through the browser. The server container cannot reach the
 * host-side URL the webapp accepts for dynamic select lookups (https, localhost or /plugins/ only), so the lookup call is
 * answered by posting the same payload to the sidecar from the test process.
 */
export async function serveDialogLookups(page: Page) {
    await page.route('**/api/v4/actions/dialogs/lookup', async (route) => {
        const payload = route.request().postDataJSON();
        const response = await page.request.post(payload.url, {data: payload});
        await route.fulfill({status: response.status(), contentType: 'application/json', body: await response.text()});
    });
}
