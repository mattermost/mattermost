// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import BotAccountRow from './bot_account_row';
import {listItemSelector} from './integrations_list_item';

import {saveSettingButton} from '@/ui/components/system_console/base_components';

/**
 * Integrations > Bot Accounts: the bot list, its disabled bots section and the add / edit bot form
 * (`components/integrations/bots`).
 */
export default class BotAccounts {
    readonly disabledSection: Locator;
    readonly tokenSaveButton: Locator;
    readonly clientError: Locator;

    // Add / edit form
    readonly username: Locator;
    readonly displayName: Locator;
    readonly description: Locator;
    readonly roleSelect: Locator;
    readonly postChannels: Locator;
    readonly postAll: Locator;
    readonly saveBot: Locator;
    readonly formError: Locator;
    readonly pageTitle: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;

        this.disabledSection = page.locator('.bot-list__disabled');
        // The shared Save button of the create access token form
        this.tokenSaveButton = saveSettingButton(page);
        this.clientError = page.locator('#clientError');

        this.username = page.locator('#username');
        this.displayName = page.locator('#displayName');
        this.description = page.locator('#description');
        this.roleSelect = page.locator('select');
        this.postChannels = page.locator('#postChannels');
        this.postAll = page.locator('#postAll');
        this.saveBot = page.locator('#saveBot');
        this.formError = page.locator('.backstage-form__footer .has-error');
        this.pageTitle = page.getByText('Bot Accounts').first();
    }

    /** The row of one bot in the list, found by its "Display Name (@username)" text. */
    row(fullDisplayName: string): BotAccountRow {
        return new BotAccountRow(
            this.page.locator(listItemSelector).filter({has: this.page.getByText(fullDisplayName, {exact: true})}),
        );
    }

    /** The row of a bot whose text contains the given text (e.g. its username). */
    rowWithText(text: string): BotAccountRow {
        return new BotAccountRow(this.page.locator(listItemSelector, {hasText: text}));
    }

    /** The disabled bots section containing the given "Display Name (@username)". */
    disabledBot(fullDisplayName: string): Locator {
        return this.disabledSection.getByText(fullDisplayName, {exact: true});
    }

    /** The control that deactivates the access token with the given id. */
    deactivateToken(tokenId: string): Locator {
        return this.page.locator(`[id="${tokenId}_deactivate"]`);
    }

    /** The control that activates the access token with the given id. */
    activateToken(tokenId: string): Locator {
        return this.page.locator(`[id="${tokenId}_activate"]`);
    }

    /** The control that deletes the access token with the given id. */
    deleteToken(tokenId: string): Locator {
        return this.page.locator(`[id="${tokenId}_delete"]`);
    }

    /** The "Add bot" integration option on the Integrations home page. */
    get integrationOption(): Locator {
        return this.page.locator('a.integration-option[href$="/bots"]');
    }

    /** Fills the username and display name of the bot form and submits it. */
    async fillAndSave(username: string, displayName?: string) {
        await this.username.fill(username);
        if (displayName !== undefined) {
            await this.displayName.fill(displayName);
        }
        await this.saveBot.click();
    }
}
