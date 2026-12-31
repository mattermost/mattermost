// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';

export type ExternalSource = 'ldap' | 'saml';

// Menu labels of the External source picker.
export type ExternalSourceLabel = 'AD/LDAP' | 'SAML' | 'OpenID Connect';

const SOURCE_LABEL_PATTERNS: Record<ExternalSourceLabel, RegExp> = {
    'AD/LDAP': /^AD\/LDAP/,
    SAML: /^SAML/,
    'OpenID Connect': /^OpenID Connect/,
};

/**
 * The External source picker of the New / Edit attribute form: the trigger, the
 * linked-source chips and the dialog that asks for the synced attribute name.
 */
export default class GlobalAttributeExternalSource {
    readonly container: Locator;

    constructor(container: Locator) {
        this.container = container;
    }

    private get page() {
        return this.container.page();
    }

    /** The whole External source section; absent for types that cannot be linked. */
    get section() {
        return this.page.getByTestId('attributeExternalSource');
    }

    get trigger() {
        return this.page.getByTestId('attributeExternalSourceTrigger');
    }

    get synced() {
        return this.page.getByTestId('attributeExternalSourceSynced');
    }

    chip(source: ExternalSource) {
        return this.page.getByTestId(`attributeExternalSourceChip-${source}`);
    }

    /** Path data of the chip's glyph, for comparing it with the glyph shown elsewhere. */
    async chipIconPath(source: ExternalSource) {
        return this.chip(source).locator('svg path').first().getAttribute('d');
    }

    chipEditButton(source: ExternalSource) {
        return this.page.getByTestId(`attributeExternalSourceChip-${source}-edit`);
    }

    chipRemoveButton(source: ExternalSource) {
        return this.page.getByTestId(`attributeExternalSourceChip-${source}-remove`);
    }

    /** The picker's menu item for a source (its label may carry a trailing description). */
    menuItem(source: ExternalSourceLabel) {
        return this.page.getByRole('menuitem', {name: SOURCE_LABEL_PATTERNS[source]});
    }

    get menuItems() {
        return this.page.getByRole('menuitem');
    }

    /** The dialog that asks for the synced attribute name. */
    get dialog() {
        return this.page.getByRole('dialog');
    }

    get dialogInput() {
        return this.dialog.getByRole('textbox');
    }

    get dialogSaveButton() {
        return this.dialog.getByRole('button', {name: 'Save'});
    }

    /** The synced attribute name input, found by its placeholder. */
    get valueInput() {
        return this.page.getByPlaceholder('department');
    }

    get valueSaveButton() {
        return this.page.getByRole('button', {name: 'Save'});
    }

    /** The notice shown when the type will be converted to Text. */
    get convertedToTextNotice() {
        return this.page.getByText(/converted to a TEXT attribute/i);
    }

    async openMenu() {
        await this.trigger.click();
    }

    async closeMenu() {
        await this.page.keyboard.press('Escape');
    }

    /** Opens the picker and chooses a source, leaving its value dialog open. */
    async chooseSource(source: ExternalSourceLabel) {
        await this.openMenu();
        await this.menuItem(source).click();
    }

    /** Fills the open value dialog and saves it. */
    async saveValue(value: string) {
        await this.valueInput.fill(value);
        await this.valueSaveButton.click();
    }

    /** Opens the picker, chooses a source and saves the synced attribute name. */
    async link(source: ExternalSourceLabel, value: string) {
        await this.chooseSource(source);
        await this.saveValue(value);
    }
}
