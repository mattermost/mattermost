// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class FindChannelsModal {
    readonly container: Locator;
    readonly input;
    readonly closeButton;
    readonly searchList;
    readonly selectedResult;
    readonly hint;
    readonly noResultsTitle;

    constructor(container: Locator) {
        this.container = container;
        this.hint = container
            .page()
            .getByText('Type to find a channel. Use UP/DOWN to browse, ENTER to select, ESC to dismiss.');

        this.input = container.getByRole('combobox', {name: 'quick switch input'});
        this.closeButton = container.getByRole('button', {name: 'Close'});
        this.searchList = container.getByRole('option');

        // Each result carries its channel name as its test id, which replaces suggestion-selected, so the
        // highlighted row is found by its class.
        this.selectedResult = container.locator('.suggestion--selected');

        this.noResultsTitle = container.page().getByTestId('no-results-title');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /**
     * Closes the modal with Escape and waits for it to go away.
     */
    async close() {
        await this.container.page().keyboard.press('Escape');
        await expect(this.container).not.toBeVisible();
    }

    /**
     * Opens or closes the modal with the Ctrl/Cmd + K shortcut.
     */
    async toggleWithShortcut() {
        await this.container.page().keyboard.press('ControlOrMeta+K');
    }

    getResult(channelName: string) {
        return this.container.getByTestId(channelName);
    }

    async selectChannel(channelName: string) {
        await this.getResult(channelName).click();
    }
}
