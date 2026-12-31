// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import ConfirmModal from '@/ui/components/confirm_modal';

/**
 * The add / edit form of the Integrations sections (`components/integrations/abstract_*.tsx`): incoming and outgoing
 * webhooks, slash commands and OAuth 2.0 applications. A field is only present in the forms that render it.
 */
export default class IntegrationForm {
    readonly container: Locator;

    readonly displayName: Locator;
    readonly description: Locator;
    readonly channelSelect: Locator;
    readonly channelLocked: Locator;
    readonly username: Locator;
    readonly webhookIconUrl: Locator;

    // Outgoing webhooks
    readonly triggerWords: Locator;
    readonly callbackUrls: Locator;

    // Slash commands
    readonly trigger: Locator;
    readonly url: Locator;
    readonly method: Locator;
    readonly commandIconUrl: Locator;
    readonly autocomplete: Locator;
    readonly autocompleteHint: Locator;
    readonly autocompleteDescription: Locator;

    // OAuth 2.0 applications
    readonly name: Locator;
    readonly homepage: Locator;
    readonly isTrusted: Locator;
    readonly displayNameLabel: Locator;

    readonly saveWebhook: Locator;
    readonly saveCommand: Locator;
    readonly saveOauthApp: Locator;
    readonly cancelLink: Locator;
    readonly confirmModal: ConfirmModal;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;
        this.container = page.locator('.backstage-form');

        this.displayName = page.locator('#displayName');
        this.description = page.locator('#description');
        this.channelSelect = page.locator('#channelSelect');
        this.channelLocked = page.locator('#channelLocked');
        this.username = page.locator('#username');
        this.webhookIconUrl = page.locator('#iconURL');

        this.triggerWords = page.locator('#triggerWords');
        this.callbackUrls = page.locator('#callbackUrls');

        this.trigger = page.locator('#trigger');
        this.url = page.locator('#url');
        this.method = page.locator('#method');
        this.commandIconUrl = page.locator('#iconUrl');
        this.autocomplete = page.locator('#autocomplete');
        this.autocompleteHint = page.locator('#autocompleteHint');
        // The autocomplete description and the command description share the id `description`
        this.autocompleteDescription = page.locator('#description').last();

        this.name = page.locator('#name');
        this.homepage = page.locator('#homepage');
        this.isTrusted = page.getByText('Is Trusted');
        this.displayNameLabel = page.locator('div.backstage-form > form').getByText('Display Name', {exact: true});

        this.saveWebhook = page.locator('#saveWebhook');
        this.saveCommand = page.locator('#saveCommand');
        this.saveOauthApp = page.locator('#saveOauthApp');
        this.cancelLink = page.getByRole('link', {name: 'Cancel'});
        this.confirmModal = ConfirmModal.onPage(page);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** Any text of the page, e.g. a validation error shown in the form footer. */
    text(text: string, exact = false): Locator {
        return this.page.getByText(text, {exact});
    }
}
