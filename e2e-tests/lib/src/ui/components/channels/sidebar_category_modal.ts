// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The create/rename category modal of the channel sidebar.
 */
export default class SidebarCategoryModal {
    readonly container: Locator;

    readonly title;
    readonly nameInput;
    readonly nameInputError;
    readonly nameInputValidation;
    readonly createButton;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByText('Create New Category', {exact: true});
        this.nameInput = container.getByPlaceholder('Name your category');
        this.nameInputError = container.locator('.MaxLengthInput.has-error');
        this.nameInputValidation = container.locator('.MaxLengthInput__validation');
        this.createButton = container.getByRole('button', {name: 'Create', exact: true});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async toBeHidden() {
        await expect(this.container).not.toBeVisible();
    }

    /**
     * Types a name and submits the modal with Enter.
     */
    async fillAndSubmit(name: string) {
        await this.toBeVisible();
        await this.nameInput.fill(name);
        await this.nameInput.press('Enter');
        await this.toBeHidden();
    }

    /**
     * Closes the modal with the Escape key.
     */
    async closeWithEscape() {
        await this.container.page().keyboard.press('Escape');
        await this.toBeHidden();
    }
}
