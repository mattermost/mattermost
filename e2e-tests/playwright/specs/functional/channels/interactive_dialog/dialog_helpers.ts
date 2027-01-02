// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {expect, testConfig} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

/**
 * Creates a user, a team with a second member (the users field needs two to pick from), a
 * slash command whose webhook endpoint opens `endpoint`, and logs in on that team's Town Square.
 */
export async function setupDialogCommand(pw: PlaywrightExtended, endpoint: string) {
    const {user, team, adminClient} = await pw.initSetup();
    const otherUser = await adminClient.createUser(await pw.random.user(), '', '');
    await adminClient.addToTeam(team.id, otherUser.id);

    const trigger = `dialog${pw.random.id()}`.toLowerCase();
    await adminClient.addCommand({
        auto_complete: false,
        description: 'Opens an interactive dialog',
        display_name: `Dialog ${trigger}`,
        method: 'P',
        team_id: team.id,
        trigger,
        url: `${testConfig.webhookInternalUrl}${endpoint}`,
    } as Parameters<typeof adminClient.addCommand>[0]);

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'town-square');
    await channelsPage.toBeVisible();

    return {channelsPage, page, trigger};
}

/** Opens the dialog and returns its modal. */
export async function openDialog(
    channelsPage: Awaited<ReturnType<typeof setupDialogCommand>>['channelsPage'],
    page: Page,
    trigger: string,
    title: string,
) {
    await channelsPage.postMessage(`/${trigger} `);
    const modal = page.getByRole('dialog', {name: title});
    await expect(modal).toBeVisible();
    return modal;
}

export async function closeDialog(modal: Locator) {
    await modal.getByRole('button', {name: 'Close'}).click();
    await expect(modal).not.toBeVisible();
}

/** A select field of the dialog, addressed by its element name. */
export function selectField(modal: Locator, name: string) {
    const container = modal.locator(`#MultiInput_${name}`);
    return {
        container,
        group: modal.locator('.form-group').filter({has: modal.page().locator(`#MultiInput_${name}`)}),
        chips: container.locator('.react-select__multi-value'),
        single: container.locator('.react-select__single-value'),
    };
}

/** Opens the field's menu and picks the option with the given text. */
export async function pickOption(page: Page, container: Locator, text: string) {
    await container.click();
    await page.getByRole('option', {name: text, exact: true}).click();
}

/** Opens the field's menu and picks the option at `index`. */
export async function pickOptionAt(page: Page, container: Locator, index: number) {
    await container.click();
    const options = page.getByRole('option');
    await expect(options.nth(index)).toBeVisible();
    await options.nth(index).click();
}
