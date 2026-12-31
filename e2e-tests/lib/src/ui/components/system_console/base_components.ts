// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The Save button the webapp's SaveButton component renders (data-testid and id `saveSetting`), shared by every System
 * Console section. The one definition of its locator: pass the page, or a container to narrow the search.
 */
export function saveSettingButton(scope: Page | Locator): Locator {
    // The Save button of the add team / channel / group dialogs (#saveItems) carries the same test id while it closes
    return scope.locator('[data-testid="saveSetting"]:not(#saveItems)');
}

/** An item of an open radio menu (role menuitemradio), found by its exact label. */
export function menuRadioItem(scope: Page | Locator, name: string): Locator {
    return scope.getByRole('menuitemradio', {name, exact: true});
}

/** The error text the console's form footer shows when a save fails (data-testid `errorMessage`). */
export function saveErrorMessage(scope: Page | Locator): Locator {
    return scope.getByTestId('errorMessage');
}

/** The error text of the console's "Save changes" panel (data-testid `saveChangesPanel-errorMessage`). */
export function saveChangesPanelError(scope: Page | Locator): Locator {
    return scope.getByTestId('saveChangesPanel-errorMessage');
}

/**
 * Clicks a console Save button once it is enabled and waits for the save to finish. The button goes back to disabled
 * while the request is still in flight, so the network has to go quiet too before a caller may reload the page.
 */
export async function saveAndWaitForSettled(button: Locator) {
    await expect(button).toBeEnabled();
    await button.click();
    await waitForSaveSettled(button);
}

/** Waits for a console save that was already started to finish, so the page may be reloaded. */
export async function waitForSaveSettled(button: Locator) {
    await expect(button).toBeDisabled();

    // The button is disabled while it still reads "Saving", so the save only ends once that label is gone
    await expect(button).not.toHaveText(/saving/i);
    await button.page().waitForLoadState('networkidle');
}

/**
 * Radio Setting - represents a true/false radio button group
 * Uses getByRole for radio buttons, getByText for help text
 *
 * Usage:
 *   await setting.selectTrue();
 *   await setting.toBeTrue();
 *   await setting.toBeFalse();
 */
export class RadioSetting {
    readonly container: Locator;
    readonly trueOption: Locator;
    readonly falseOption: Locator;
    readonly helpText: Locator | null;

    constructor(container: Locator, settingId?: string) {
        this.container = container;
        this.trueOption = container.getByRole('radio', {name: 'True'});
        this.falseOption = container.getByRole('radio', {name: 'False'});
        this.helpText = settingId ? container.getByTestId(settingId + 'help-text') : null;
    }

    /**
     * Select the True option
     */
    async selectTrue() {
        await this.trueOption.check();
    }

    /**
     * Select the False option
     */
    async selectFalse() {
        await this.falseOption.check();
    }

    /**
     * Assert that the setting is visible
     */
    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Assert that the True option is selected
     */
    async toBeTrue() {
        await expect(this.trueOption).toBeChecked();
    }

    /**
     * Assert that the False option is selected (True is not checked)
     */
    async toBeFalse() {
        await expect(this.falseOption).toBeChecked();
    }
}

/**
 * Text Input Setting - represents a text input field
 */
export class TextInputSetting {
    readonly container: Locator;
    readonly label: Locator;
    readonly input: Locator;
    readonly helpText: Locator | null;

    constructor(container: Locator, labelText: string, settingId?: string) {
        this.container = container;
        this.label = container.getByText(labelText);
        this.input = container.getByRole('textbox').first();
        this.helpText = settingId ? container.getByTestId(settingId + 'help-text') : null;
    }

    async fill(value: string) {
        await this.input.fill(value);
    }

    async getValue(): Promise<string> {
        return (await this.input.inputValue()) ?? '';
    }

    async clear() {
        await this.input.clear();
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}

/**
 * Number Input Setting - represents a number input field
 * Uses getByRole('spinbutton') since <input type="number"> has ARIA role spinbutton
 */
export class NumberInputSetting {
    readonly container: Locator;
    readonly label: Locator;
    readonly input: Locator;
    readonly helpText: Locator | null;

    constructor(container: Locator, labelText: string, settingId?: string) {
        this.container = container;
        this.label = container.getByText(labelText);
        this.input = container.getByRole('spinbutton');
        this.helpText = settingId ? container.getByTestId(settingId + 'help-text') : null;
    }

    async fill(value: string) {
        await this.input.fill(value);
    }

    async getValue(): Promise<string> {
        return (await this.input.inputValue()) ?? '';
    }

    async clear() {
        await this.input.clear();
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}

/**
 * Dropdown Setting - represents a select dropdown
 */
export class DropdownSetting {
    readonly container: Locator;
    readonly label: Locator;
    readonly dropdown: Locator;
    readonly helpText: Locator | null;

    constructor(container: Locator, labelText: string, settingId?: string) {
        this.container = container;
        this.label = container.getByText(labelText);
        // Scope combobox to this form-group (unscoped matches e.g. sidebar search).
        this.dropdown = container.getByRole('combobox').first();
        this.helpText = settingId ? container.getByTestId(settingId + 'help-text') : null;
    }

    async select(option: string) {
        await this.dropdown.selectOption(option);
    }

    async getSelectedValue(): Promise<string> {
        return (await this.dropdown.inputValue()) ?? '';
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}

/**
 * Admin Section Panel - represents a collapsible section panel
 */
export class AdminSectionPanel {
    readonly container: Locator;
    readonly title: Locator;
    readonly description: Locator;
    readonly body: Locator;

    constructor(container: Locator, titleText: string) {
        this.container = container;
        this.title = container.getByRole('heading', {name: titleText});
        this.description = container.getByTestId('admin-section-panel-description');
        this.body = container.getByTestId('admin-section-panel-body');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
