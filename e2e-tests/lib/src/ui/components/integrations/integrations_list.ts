// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import IntegrationsListItem, {listItemSelector} from './integrations_list_item';
import type {IntegrationSection} from './integrations_sidebar';
import {integrationSections} from './integrations_sidebar';

import ConfirmModal from '@/ui/components/confirm_modal';

/**
 * The installed integrations list shared by every Integrations section
 * (`components/backstage/components/backstage_list.tsx`): header, add button, search and rows.
 */
export default class IntegrationsList {
    readonly container: Locator;

    readonly header: Locator;
    readonly searchInput: Locator;
    readonly emptySearchMessage: Locator;
    readonly items: Locator;
    readonly listChildren: Locator;
    readonly itemName: Locator;
    readonly itemToken: Locator;
    readonly editLink: Locator;
    readonly cancelLink: Locator;
    readonly editText: Locator;
    readonly deleteText: Locator;
    readonly regenerateTokenLink: Locator;
    readonly copyText: Locator;
    readonly confirmModal: ConfirmModal;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;
        this.container = page.locator('.backstage-list');

        this.header = page.locator('.backstage-header');
        this.searchInput = page.locator('#searchInput');
        this.emptySearchMessage = page.locator('#emptySearchResultsMessage');
        // The controls of a row, searched on the whole page
        const anyItem = new IntegrationsListItem(page.locator('body'));
        this.items = page.locator(listItemSelector);
        this.listChildren = this.container.locator('> *');
        this.itemName = anyItem.name;
        this.itemToken = page.locator('.item-details__token');
        this.editLink = anyItem.editLink;
        this.cancelLink = page.getByRole('link', {name: 'Cancel'});
        this.editText = anyItem.editText;
        this.deleteText = anyItem.deleteText;
        this.regenerateTokenLink = anyItem.regenerateTokenLink;
        this.copyText = anyItem.copyText;
        this.confirmModal = ConfirmModal.onPage(page);
    }

    /** The add button of an integration kind (e.g. "Add Incoming Webhook"). */
    /** The page heading with the given name, e.g. "Slash Commands". */
    heading(name: string): Locator {
        return this.page.getByRole('heading', {name});
    }

    addButton(section: IntegrationSection): Locator {
        return this.page.locator(`#${integrationSections[section].addButtonId}`);
    }

    async add(section: IntegrationSection) {
        await this.addButton(section).click();
    }

    /** The row of the list whose text contains the given text. */
    item(text: string | RegExp): IntegrationsListItem {
        return new IntegrationsListItem(this.items.filter({hasText: text}));
    }

    /** The first row of the list. */
    firstItem(): IntegrationsListItem {
        return new IntegrationsListItem(this.items.first());
    }

    /** The nth direct child of the list, in the order displayed. */
    /** The copy button of the list entry at the given position. */
    childCopyText(index: number): Locator {
        return this.child(index).getByTestId('copyText');
    }

    child(index: number): Locator {
        return this.listChildren.nth(index);
    }

    /** The message shown when no outgoing webhooks exist. */
    get noOutgoingWebhooksMessage(): Locator {
        return this.page.getByText('No outgoing webhooks found');
    }

    /** Any text on the page, e.g. the name of an integration just created. */
    text(text: string, exact = false): Locator {
        return this.page.getByText(text, {exact});
    }

    /** Any text inside the list itself. */
    textInList(text: string, exact = false): Locator {
        return this.container.getByText(text, {exact});
    }

    async search(text: string) {
        await this.searchInput.fill(text);
    }

    /** Searches and submits the search with the Enter key. */
    async searchAndSubmit(text: string) {
        await this.searchInput.fill(text);
        await this.searchInput.press('Enter');
    }

    async toBeVisible() {
        await expect(this.searchInput).toBeVisible();
    }

    /** Deletes through the confirmation modal that follows a Delete click. */
    async confirmDelete() {
        await this.confirmModal.confirmButton.click();
    }
}
