// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The `mm_blocks` interactive content rendered inside a post (buttons, selects, text and collapsible sections).
 * Pass the post container (center or RHS row) as the container.
 */
export default class MmBlocks {
    readonly container: Locator;

    readonly root;
    readonly collapsible;
    readonly collapsibleToggle;
    readonly collapsibleContent;

    constructor(container: Locator) {
        this.container = container;

        this.root = container.locator('.mm-blocks');
        this.collapsible = container.locator('.mm-blocks-collapsible');
        this.collapsibleToggle = this.collapsible.locator('.mm-blocks-collapsible-header__toggle');
        this.collapsibleContent = this.collapsible.locator('.mm-blocks-collapsible-content');
    }

    async toBeVisible() {
        await expect(this.root).toBeVisible();
    }

    text(text: string | RegExp, options?: {exact?: boolean}) {
        return this.container.getByText(text, options);
    }

    collapsibleText(text: string) {
        return this.collapsible.getByText(text);
    }

    button(name: string) {
        return this.container.getByRole('button', {name});
    }

    async clickButton(name: string) {
        await this.button(name).click();
    }

    /** A select block, found by its accessible name (its label). */
    select(name: string) {
        return this.container.getByRole('combobox', {name});
    }

    /** Types into the select block to filter its options. */
    async search(name: string, query: string) {
        const select = this.select(name);
        await select.click();
        await select.fill(query);
    }

    /** An option of an opened select; the menu is portaled, so it is found through the page. */
    option(name: string | RegExp) {
        return this.container.page().getByRole('option', {name});
    }

    optionWithText(text: string | RegExp) {
        return this.container.page().getByRole('option').filter({hasText: text});
    }
}
