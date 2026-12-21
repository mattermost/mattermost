// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import type {Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {assetPath} from '@/file';

export default class CustomEmojiPage {
    readonly page: Page;

    readonly addLink;
    readonly nameInput;
    readonly fileInput;
    readonly filename;
    readonly saveButton;
    readonly cancelLink;
    readonly error;
    readonly searchInput;

    constructor(page: Page) {
        this.page = page;

        this.addLink = page.getByRole('link', {name: 'Add Custom Emoji'});
        this.nameInput = page.locator('#name');
        this.fileInput = page.locator('#select-emoji');
        this.filename = page.locator('.add-emoji__filename');
        this.saveButton = page.getByTestId('save-button');
        this.cancelLink = page.getByRole('link', {name: 'Cancel'});
        this.error = page.locator('.has-error');
        this.searchInput = page.getByPlaceholder('Search Custom Emoji');
    }

    async goto(teamName: string) {
        await this.page.goto(`/${teamName}/emoji`);
        await this.toBeOnList(teamName);
    }

    async toBeOnList(teamName: string) {
        const escaped = teamName.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        await expect(this.page).toHaveURL(new RegExp(`/${escaped}/emoji(?:\\?|#|$)`));
        await expect(this.addLink).toBeVisible();
    }

    async openAddForm() {
        await this.addLink.click();
        await expect(this.nameInput).toBeVisible();
    }

    async selectImage(filename: string) {
        await this.fileInput.setInputFiles(path.join(assetPath, filename));
        await expect(this.filename).toHaveText(filename);
    }

    async save(teamName: string) {
        await this.saveButton.click();
        await this.toBeOnList(teamName);
    }

    async addEmoji(teamName: string, name: string, filename: string) {
        await this.openAddForm();
        await this.nameInput.fill(name);
        await this.selectImage(filename);
        await this.save(teamName);
    }

    async expectError(message: string) {
        await expect(this.error).toBeVisible();
        await expect(this.error).toHaveText(message);
    }

    async deleteEmoji(name: string) {
        await this.searchInput.fill(name);
        const row = this.page.locator('tr.backstage-list__item').filter({hasText: `:${name}:`});
        await expect(row).toHaveCount(1);
        await row.getByRole('button', {name: 'Delete'}).click();

        const confirm = this.page.locator('#confirmModal');
        await expect(confirm).toBeVisible();
        await confirm.locator('#confirmModalButton').click();
        await expect(confirm).not.toBeVisible();
    }
}
