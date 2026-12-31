// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/** The integration kinds listed in the Integrations sidebar, keyed by the id of their sidebar entry. */
export type IntegrationSection =
    'incomingWebhooks' | 'outgoingWebhooks' | 'slashCommands' | 'oauthApps' | 'botAccounts';

/** URL path segment (after `/<team>/integrations/`) and add-button id of each integration kind. */
export const integrationSections: Record<IntegrationSection, {path: string; addButtonId: string}> = {
    incomingWebhooks: {path: 'incoming_webhooks', addButtonId: 'addIncomingWebhook'},
    outgoingWebhooks: {path: 'outgoing_webhooks', addButtonId: 'addOutgoingWebhook'},
    slashCommands: {path: 'commands', addButtonId: 'addSlashCommand'},
    oauthApps: {path: 'oauth2-apps', addButtonId: 'addOauthApp'},
    botAccounts: {path: 'bots', addButtonId: 'addBotAccount'},
};

/**
 * The backstage sidebar of the team Integrations pages (`components/backstage/components/backstage_sidebar.tsx`).
 */
export default class IntegrationsSidebar {
    readonly container: Locator;

    readonly homeLink: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;
        this.container = page.locator('.backstage-sidebar');
        this.homeLink = this.container.getByRole('link', {name: 'Integrations'});
    }

    /** The sidebar entry of an integration kind. */
    section(section: IntegrationSection): Locator {
        return this.page.locator(`#${section}`);
    }

    /** The link inside the sidebar entry of an integration kind. */
    sectionLink(section: IntegrationSection): Locator {
        return this.section(section).getByRole('link');
    }

    /** The sidebar entry with the given visible title, e.g. "Incoming Webhooks". */
    sectionWithTitle(title: string): Locator {
        return this.container.getByText(title);
    }

    /** The category title (`.section-title__text`) with the given text, e.g. "Bot Accounts". */
    categoryTitle(title: string): Locator {
        return this.page.locator('.section-title__text').filter({hasText: title});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async open(section: IntegrationSection) {
        await this.section(section).click();
    }

    async openWithTitle(title: string) {
        await this.sectionWithTitle(title).click();
    }
}
