// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {APIRequestContext, Locator, Page} from '@playwright/test';
import {CollapsedThreads} from '@mattermost/types/config';
import type {UserProfile} from '@mattermost/types/users';

import {
    expect,
    isWebhookTestServerReachable,
    setupWebhookTestServer,
    test,
    testConfig,
} from '@mattermost/playwright-lib';
import type {ChannelsPage, PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

export type MenuOption = {text: string; value: string};

export const basicOptions: MenuOption[] = [
    {text: 'Option 1', value: 'option1'},
    {text: 'Option 2', value: 'option2'},
    {text: 'Option 3', value: 'option3'},
];

export const distinctOptions: MenuOption[] = [
    {text: 'Apple', value: 'apple'},
    {text: 'Orange', value: 'orange'},
    {text: 'Banana', value: 'banana'},
    {text: 'Grapes', value: 'grapes'},
    {text: 'Melon', value: 'melon'},
    {text: 'Mango', value: 'mango'},
    {text: 'Mango Raw', value: 'mangoraw'},
    {text: 'Avocado', value: 'avocado'},
];

export async function requireWebhook(request: APIRequestContext) {
    const reachable = await isWebhookTestServerReachable(request);
    test.skip(
        !reachable,
        `Webhook test server is not reachable at ${testConfig.webhookBaseUrl}. Start it with: cd e2e-tests/cypress && npm run start:webhook`,
    );
    await setupWebhookTestServer(request, {
        mattermostBaseUrl: testConfig.internalBaseURL,
        adminUsername: testConfig.adminUsername,
        adminPassword: testConfig.adminPassword,
    });
}

export async function postIncomingWebhook(webhookId: string, payload: Record<string, unknown>) {
    const response = await fetch(`${testConfig.baseURL}/hooks/${webhookId}`, {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(payload),
    });
    if (!response.ok) {
        throw new Error(`Webhook POST failed: ${response.status} ${await response.text()}`);
    }
}

export function menuAttachment(marker: string, options?: MenuOption[], dataSource?: 'users' | 'channels') {
    const kind = dataSource ?? 'basic';
    const pretext = `${marker} pretext ${kind}`;
    const action: Record<string, unknown> = {
        name: 'Select an option...',
        type: 'select',
        integration: {
            url: `${testConfig.webhookInternalUrl}/message_menus`,
            context: {action: 'do_something'},
        },
    };
    if (dataSource) {
        action.data_source = dataSource;
    } else {
        action.options = options ?? [];
    }

    return {
        pretext,
        payload: {
            attachments: [
                {
                    pretext,
                    text: `${marker} text ${kind}`,
                    actions: [action],
                },
            ],
        },
    };
}

export async function setupMenuChannel(pw: PlaywrightExtended) {
    const {user, team, adminClient} = await pw.initSetup();
    const token = pw.random.id();
    const channel = await adminClient.createChannel(
        pw.random.channel({
            teamId: team.id,
            name: `menu-${token}`,
            displayName: `Menu ${token}`,
            type: 'O',
        }),
    );
    await adminClient.addToChannel(user.id, channel.id);
    const webhook = await adminClient.createIncomingWebhook({
        channel_id: channel.id,
        channel_locked: true,
        description: 'Playwright interactive menu',
        display_name: `menu-${token}`,
    });
    const admin = await adminClient.getMe();
    return {user, team, adminClient, channel, webhook, admin, token};
}

/** Center-channel replies are what the Cypress interactive-menu specs assert. */
export async function disableCollapsedThreads(adminClient: PlaywrightClient4) {
    await adminClient.patchConfig({
        ServiceSettings: {CollapsedThreads: CollapsedThreads.DISABLED},
    });
}

export async function openChannel(pw: PlaywrightExtended, user: UserProfile, teamName: string, channelName: string) {
    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(teamName, channelName);
    await channelsPage.toBeVisible();
    return {channelsPage, page};
}

export function selectInput(scope: Locator) {
    return scope.getByPlaceholder('Select an option...');
}

export function suggestionList(page: Page) {
    return page.locator('#suggestionList');
}

export async function openMenu(input: Locator, page: Page) {
    await input.scrollIntoViewIfNeeded();
    await input.click();
    await expect(suggestionList(page)).toBeVisible();
}

export async function typeIntoMenu(input: Locator, text: string) {
    await input.scrollIntoViewIfNeeded();
    await input.click();
    await input.pressSequentially(text);
}

export async function chooseOption(page: Page, text: string) {
    await suggestionList(page).getByRole('option', {name: text, exact: true}).click();
}

/** Enter follows the highlighted row. Wait until the filter has moved the highlight. */
export async function pressEnterOnOption(input: Locator, page: Page, text: string) {
    const option = suggestionList(page).getByRole('option', {name: text, exact: true});
    await expect(option).toBeVisible();
    await expect(input).toHaveAttribute('aria-activedescendant', `suggestionList_item_${text}`);
    await input.press('Enter');
}

export async function expectEphemeral(channelsPage: ChannelsPage, text: string) {
    const post = channelsPage.centerView.postViews.filter({hasText: text}).last();
    await expect(post).toBeVisible();
    await expect(post).toContainText('(Only visible to you)');
}

/**
 * The select is width 100% up to 22rem, so the old 195px Cypress measurement is not a fixed size.
 * Height, padding, and ellipsis are the truncation contract in block_renderer.scss.
 */
export async function expectSelectTruncates(input: Locator, value: string) {
    await expect(input).toHaveValue(value);
    await expect(input).toHaveCSS('text-overflow', 'ellipsis');
    await expect(input).toHaveCSS('height', '36px');
    await expect(input).toHaveCSS('padding-right', '24px');
}

export async function optionVisibleInList(list: Locator, text: string) {
    return list.evaluate((element, optionText) => {
        const option = [...element.querySelectorAll('[role="option"]')].find((node) => node.textContent === optionText);
        if (!option) {
            return false;
        }
        const listRect = element.getBoundingClientRect();
        const optionRect = option.getBoundingClientRect();
        const visibleTop = Math.max(listRect.top, optionRect.top);
        const visibleBottom = Math.min(listRect.bottom, optionRect.bottom);
        return visibleBottom - visibleTop > 4;
    }, text);
}
