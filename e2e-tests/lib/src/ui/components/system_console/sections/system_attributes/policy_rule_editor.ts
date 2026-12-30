// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

import {menuRadioItem} from '@/ui/components/system_console/base_components';

/**
 * The access-rule editor the membership, team and permission policy forms share: the table editor
 * (attribute / operator / value rows) and the CEL (advanced) Monaco editor.
 *
 * Rows, the "Add attribute" button and the value inputs live inside `scope` (the whole page for the
 * policy forms, the "Team-specific membership rules" panel on a team page). The attribute / operator /
 * value menus render in a portal, so they are always looked up on the page.
 */
export default class PolicyRuleEditor {
    readonly page: Page;
    readonly scope: Locator;

    readonly addAttributeButton: Locator;
    readonly rows: Locator;
    readonly rowRemoveButtons: Locator;
    readonly blankState: Locator;

    readonly attributeButtons: Locator;
    readonly operatorButtons: Locator;
    readonly valueButtons: Locator;
    readonly simpleValueInputs: Locator;

    readonly attributeMenu: Locator;
    readonly valueMenu: Locator;
    readonly valueFilter: Locator;
    readonly valueChips: Locator;

    readonly monacoEditor: Locator;
    readonly monacoLines: Locator;
    readonly celStatusBar: Locator;
    readonly advancedModeButton: Locator;

    constructor(page: Page, scope?: Locator) {
        this.page = page;
        this.scope = scope ?? page.locator('body');

        this.addAttributeButton = this.scope.getByRole('button', {name: /add attribute/i});
        this.rows = this.scope.locator('.table-editor__row');
        this.rowRemoveButtons = this.scope.locator('.table-editor__row-remove');
        this.blankState = this.scope.locator('.table-editor__blank-state');

        this.attributeButtons = this.scope.locator('[data-testid="attributeSelectorMenuButton"]');
        this.operatorButtons = this.scope.locator('[data-testid="operatorSelectorMenuButton"]');
        this.valueButtons = this.scope.locator('[data-testid="valueSelectorMenuButton"]');
        this.simpleValueInputs = this.scope.locator('.values-editor__simple-input');

        this.attributeMenu = page.locator('[id^="attribute-selector-menu"]');
        this.valueMenu = page.locator('#value-selector-menu');
        this.valueFilter = page.locator('#filter_values');
        this.valueChips = this.scope.locator('.select__multi-value');

        this.monacoEditor = this.scope.locator('.monaco-editor');
        this.monacoLines = this.scope.locator('.monaco-editor .view-lines');
        this.celStatusBar = this.scope.locator('.cel-editor__status-bar');
        this.advancedModeButton = this.scope.getByRole('button', {name: /advanced/i});
    }

    row(index: number): Locator {
        return this.rows.nth(index);
    }

    rowOperatorButton(row: Locator): Locator {
        return row.locator('[data-testid="operatorSelectorMenuButton"]');
    }

    rowValueButton(row: Locator): Locator {
        return row.locator('[data-testid="valueSelectorMenuButton"]');
    }

    rowChips(row: Locator): Locator {
        return row.locator('.select__multi-value');
    }

    rowChipLabel(row: Locator, text: string): Locator {
        return row.locator('.select__multi-value__label').filter({hasText: text});
    }

    attributeMenuItem(name: string): Locator {
        return this.attributeMenu.locator('li').filter({hasText: name}).first();
    }

    /** A menu entry of the operator selector, found by its visible text ("is", "is not", "contains"...). */
    operatorMenuItem(text: string): Locator {
        return this.page.locator('[id^="operator-selector-menu"] li').filter({hasText: text}).first();
    }

    /** The operator selector's radio entry with exactly this label (e.g. "in"). */
    operatorRadioItem(name: string): Locator {
        return menuRadioItem(this.page, name);
    }

    valueMenuItem(text: string): Locator {
        return this.page.locator('[id^="value-selector-menu"] li').filter({hasText: text}).first();
    }

    /** Add a row from the "Add attribute" button and pick `attributeName` from the menu that opens. */
    async addAttributeRow(attributeName: string) {
        await this.addAttributeButton.click();
        await this.attributeMenu.waitFor({state: 'visible', timeout: 5000});
        await this.attributeMenuItem(attributeName).click();
    }

    /**
     * Close the open value menu by clicking a neutral spot, so its overlay doesn't intercept later
     * clicks. Escape is swallowed by the filter input.
     */
    async closeValueMenu() {
        await this.page.mouse.click(5, 5);
    }

    /** Type each value into the open value menu's filter, one chip per Enter. */
    async enterMultipleValues(values: string[]) {
        for (const value of values) {
            await this.valueFilter.fill(value);
            await this.valueFilter.press('Enter');
        }
    }

    /**
     * Fill a single-value condition in the table editor's value cell.
     *
     * A free-text attribute's value editor renders one of two ways depending on what comparison
     * targets are available:
     *   - an always-visible inline input (.values-editor__simple-input), when there are no comparable
     *     channel-attribute targets; or
     *   - a dropdown (valueSelectorMenuButton) whose "Add value..." field is only revealed after the
     *     menu is opened, when channel attributes are offered as comparison targets.
     *
     * Since channel (resource) attributes are system-wide, whether the dropdown appears depends on data
     * that other specs may have created on the shared server. Handle both variants so the caller is
     * agnostic to that.
     *
     * An attribute that carries options also renders the dropdown, but with a filter field rather than
     * "Add value..." - pick the option from the menu instead of calling this.
     */
    async fillSingleConditionValue(value: string) {
        const inlineInput = this.simpleValueInputs.first();
        const menuButton = this.valueButtons.first();

        // Wait for whichever variant rendered after the operator was chosen.
        await this.scope
            .locator('.values-editor__simple-input, [data-testid="valueSelectorMenuButton"]')
            .first()
            .waitFor({state: 'visible', timeout: 10000});

        if (await inlineInput.isVisible().catch(() => false)) {
            await inlineInput.fill(value);
            await inlineInput.press('Tab'); // commit (onBlur)
            await this.page.waitForTimeout(300);
            return;
        }

        // Dropdown variant: open the menu, then fill the "Add value..." field inside it.
        // Match on the accessible name, not the placeholder: the menu autofocuses this input, and Input
        // only sets a placeholder attribute while unfocused (the text moves into the floating legend),
        // so a placeholder locator resolves to nothing.
        await menuButton.click({force: true});
        const menuInput = this.page
            .locator('input[aria-label*="Add value" i], input[placeholder*="Add value" i]')
            .first();

        // A click that lands while a sibling menu (e.g. the operator selector the caller just used) is
        // still closing is spent dismissing that menu instead, leaving this one shut. Re-click once
        // rather than requiring every caller to pause first. The gate has to be a waitFor, not
        // isVisible(), which returns immediately and would toggle the menu straight back shut.
        try {
            await menuInput.waitFor({state: 'visible', timeout: 3000});
        } catch {
            await menuButton.click({force: true});
            await menuInput.waitFor({state: 'visible', timeout: 10000});
        }
        await menuInput.fill(value);

        // Tab commits (input onBlur) and closes the menu (menu closeMenuOnTab), so the dropdown doesn't
        // overlay later actions. Enter would commit but leave the menu open, and Escape is swallowed by
        // the input's stopPropagation.
        await menuInput.press('Tab');
        await this.page.waitForTimeout(300);
    }

    /** Wait for the Monaco editor and click into it. Monaco's visual layer intercepts normal clicks. */
    async focusCelEditor() {
        await this.monacoEditor.first().waitFor({state: 'visible', timeout: 10000});
        await this.monacoLines.first().click({force: true});
    }

    /** Select everything in the focused CEL editor and type `expression` over it. */
    async replaceCelExpression(expression: string, selectAllKey = 'ControlOrMeta+a') {
        await this.page.keyboard.press(selectAllKey);
        await this.page.keyboard.type(expression, {delay: 10});
    }
}
