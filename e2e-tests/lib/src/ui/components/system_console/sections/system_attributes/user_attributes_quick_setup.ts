// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';

import {isVisibleWithin} from '@/util';

/**
 * System Console -> System Attributes -> User Attributes: create plain text attributes through the UI.
 */
export default class UserAttributesQuickSetup {
    readonly page: Page;

    constructor(page: Page) {
        this.page = page;
    }

    async createAttributes(attributes: string[]) {
        const {page} = this;
        await page.goto('/admin_console/system_attributes/user_attributes');
        await page.waitForLoadState('networkidle');

        for (const attrName of attributes) {
            // Click "Add attribute" button
            const addButton = page.getByRole('button', {name: /add.*attribute/i});
            if (await isVisibleWithin(addButton, 2000)) {
                await addButton.click();
                await page.waitForTimeout(500);

                // Fill attribute name
                const nameInput = page.locator('input[placeholder*="name" i], input[name="name"]').last();
                await nameInput.fill(attrName);

                // Select type (default to Text), then save the attribute
                const saveButton = page.getByRole('button', {name: /save/i});
                if (await isVisibleWithin(saveButton, 1000)) {
                    await saveButton.click();
                    await page.waitForTimeout(500);
                }
            }
        }

        // Save the page
        const savePageButton = page.getByRole('button', {name: 'Save'}).first();
        if (await isVisibleWithin(savePageButton, 2000)) {
            await savePageButton.click();
            await page.waitForLoadState('networkidle');
        }
    }
}
