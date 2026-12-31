// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The Hierarchical (graph) options editor of the New / Edit attribute form, with
 * its Parents pane and the grant / delete dialogs it opens.
 */
export default class GlobalAttributeGraph {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    private get page() {
        return this.container.page();
    }

    get emptyState() {
        return this.page.getByTestId('attributeOptionsGraphEmpty');
    }

    get emptyNameInput() {
        return this.page.getByTestId('attributeOptionsGraphEmpty__nameInput');
    }

    get emptyAddButton() {
        return this.page.getByTestId('attributeOptionsGraphEmpty__addButton');
    }

    get addTopNameInput() {
        return this.page.getByTestId('attributeOptionsGraphAddTop__nameInput');
    }

    get addTopAddButton() {
        return this.page.getByTestId('attributeOptionsGraphAddTop__addButton');
    }

    get childNameInput() {
        return this.page.getByTestId('attributeOptionsGraphRow__childNameInput');
    }

    get childAddButton() {
        return this.page.getByTestId('attributeOptionsGraphRow__childAddButton');
    }

    get parentsPaneBack() {
        return this.page.getByTestId('attributeGraphParentsPane__back');
    }

    get parentsPaneSearch() {
        return this.page.getByTestId('attributeGraphParentsPane__search');
    }

    get parentsPaneSuggestions() {
        return this.page.getByTestId('attributeGraphParentsPane__suggestions');
    }

    get parentsPane() {
        return this.page.locator('.attribute-graph-parents-pane');
    }

    get grantConfirmModal() {
        return this.page.getByTestId('attributeGraphGrantConfirmModal');
    }

    get grantConfirmAddButton() {
        return this.grantConfirmModal.getByRole('button', {name: /^add$/i});
    }

    /** The overlay a menu leaves behind while it is open. */
    get menuBackdrop() {
        return this.page.locator('#backdropForMenuComponent');
    }

    parentCandidate(name: string) {
        return this.page.getByTestId(`attributeGraphParentsPane__candidate-${name}`);
    }

    /**
     * A value's row menu ("Edit <name>"). A nested popover aria-hides it, so
     * `includeHidden` finds it while one is open.
     */
    valueMenu(name: string, options?: {includeHidden?: boolean}) {
        return this.page.getByRole('menu', {name: `Edit ${name}`, ...options});
    }

    /**
     * The row of a value in the graph; `parentName` is the parent the row is shown under
     * ('' for a root).
     */
    row(optionName: string, parentName = '') {
        return this.page.locator(
            `[data-testid="attributeOptionsGraphRow"][data-option-name="${optionName}"][data-parent-name="${parentName}"]`,
        );
    }

    /** The "Can't delete <name>" dialog heading. */
    cannotDeleteHeading(name: string) {
        return this.page.getByRole('heading', {name: `Can't delete ${name}`});
    }

    cannotDeleteGoToButton(name: string) {
        return this.page.getByRole('button', {name: `Go to ${name}`});
    }

    cannotDeleteMessage(parentName: string) {
        return this.page.getByText(
            new RegExp(`Child values need a parent\\. ${parentName} is the only parent of 1 child value`),
        );
    }

    grantConfirmHeading(parentName: string) {
        return this.page.getByRole('heading', {name: `Add ${parentName} as a parent?`});
    }

    grantConfirmMessage(childName: string, parentName: string) {
        return this.page.getByText(
            `${childName} and all of its child values will also sit under ${parentName}. Are you sure you want to add this parent?`,
        );
    }

    /** Adds the first value, through the empty canvas. */
    async addFirstValue(name: string) {
        await this.emptyNameInput.fill(name);
        await this.emptyAddButton.click();
    }

    /** Adds a sibling root once the canvas has a value. */
    async addTopLevelValue(name: string) {
        await this.addTopNameInput.fill(name);
        await this.addTopAddButton.click();
    }

    async openAddChild(optionName: string, parentName = '') {
        const row = this.row(optionName, parentName);
        await row.hover();
        await row.getByTestId('attributeOptionsGraphRow__addChild').click();
    }

    async openParents(optionName: string, parentName = '') {
        const row = this.row(optionName, parentName);
        await row.hover();
        await row.getByTestId('attributeOptionsGraphRow__parents').click();
    }

    async openDelete(optionName: string, parentName = '') {
        const row = this.row(optionName, parentName);
        await row.hover();
        await row.getByTestId('attributeOptionsGraphRow__delete').click();
    }

    /** Adds a child under an existing value through its row menu. */
    async addChild(optionName: string, childName: string, parentName = '') {
        await this.openAddChild(optionName, parentName);
        await this.childNameInput.fill(childName);
        await this.childAddButton.click();
    }

    /** True when the suggestion list sits inside the Parents pane rather than in its own portal. */
    async suggestionsAreInsidePane(): Promise<boolean> {
        return this.parentsPaneSuggestions.evaluate((el) => Boolean(el.closest('.attribute-graph-parents-pane')));
    }

    /**
     * |suggestions paper width - search field width|. offsetWidth is the value assigned to the
     * paper; boundingBox can disagree by 8-18px once the list is portaled onto document.body.
     */
    async suggestionsWidthDelta(): Promise<number> {
        return this.page.evaluate(() => {
            const field = document.querySelector('.attribute-graph-parents-pane__search-field');
            const paper = document.querySelector('.attribute-graph-parents-pane__suggestions-paper');
            if (!(field instanceof HTMLElement) || !(paper instanceof HTMLElement)) {
                return Number.POSITIVE_INFINITY;
            }
            return Math.abs(paper.offsetWidth - field.offsetWidth);
        });
    }

    /**
     * Polls getBoundingClientRect().height until two consecutive reads agree, so callers
     * don't sample a value mid CSS-transition (e.g. a focus ring or nested modal mount).
     * expect.poll runs the first probe immediately, so that reading is only a baseline;
     * compare only after a later probe that has waited for the poll interval.
     */
    async waitForStableHeight(locator: Locator): Promise<number> {
        let lastHeight: number | undefined;

        await expect
            .poll(
                async () => {
                    const height = await locator.evaluate((el) => el.getBoundingClientRect().height);
                    const isStable = lastHeight !== undefined && height === lastHeight;
                    lastHeight = height;
                    return isStable;
                },
                {timeout: 2000, intervals: [50, 100, 150, 300]},
            )
            .toBe(true);

        return lastHeight!;
    }
}
