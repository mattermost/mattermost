// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Add ..." dialog of the System Console (a searchable multi select list), shared by the pages that add groups to
 * a team or channel and teams or channels to a group.
 */
export default class MultiSelectDialog {
    readonly list: Locator;
    readonly searchInput: Locator;
    readonly addButton: Locator;
    readonly addGroupButtons: Locator;
    readonly rows: Locator;
    readonly clickableRows: Locator;
    /** The details of each entry (e.g. "Channel Name (Team Name)"). */
    readonly details: Locator;
    /** The Save button of the team / channel selector dialogs. */
    readonly saveButton: Locator;

    constructor(page: Page) {
        this.list = page.locator('#multiSelectList');
        this.searchInput = page.locator('#selectItems input');
        this.addButton = page.getByRole('button', {name: 'Add', exact: true});
        this.addGroupButtons = this.list.getByRole('button', {name: /^Add groups to/});
        this.rows = page.locator('#multiSelectList .more-modal__row');
        this.clickableRows = page.locator('#multiSelectList div.more-modal__row.clickable');
        this.details = page.locator('.more-modal__details');
        this.saveButton = page.locator('#saveItems');
    }

    async toBeVisible() {
        await expect(this.list).toBeVisible();
    }

    /** Types into the search box of the dialog. */
    async search(term: string) {
        await this.searchInput.fill(term);
    }

    /** Narrows the list down to the group with the given name, picks it and confirms. */
    async addGroup(groupName: string) {
        await this.toBeVisible();

        // Other specs link groups too, so narrow the list down to the group instead of taking its first row
        await this.searchInput.fill(groupName);

        // (a row reads "<name> - <n> members", so the single remaining row is picked through its add button)
        await expect(this.addGroupButtons).toHaveCount(1);
        await this.addGroupButtons.click();

        // The Add button stays disabled until the selection registers, and a click before then is lost
        await expect(this.addButton).toBeEnabled();
        await this.addButton.click();

        // * The dialog closes once the group is added (the server links the group before it does, which can take a while)
        await expect(this.list).not.toBeVisible({timeout: 30000});
    }

    /** The team names shown in parentheses after each entry, e.g. "Off-Topic (Team Name)". */
    async teamNames(): Promise<string[]> {
        const names = await this.details.evaluateAll((elements) =>
            elements.map((element) => /\(([^)]+)\)\s*$/.exec(element.textContent ?? '')?.[1]),
        );
        return names.filter((name): name is string => Boolean(name));
    }

    /** Picks the row with the given name and confirms. */
    async addItem(name: string) {
        await this.toBeVisible();
        await this.searchInput.fill(name);
        await this.list.getByText(name, {exact: true}).click();
        await this.addButton.click();
    }

    /** Searches for the team, picks its first (clickable) row and saves. */
    async addFirstMatch(term: string) {
        await this.search(term);
        await this.clickableRows.first().click();
        await this.saveButton.click();
    }
}
