// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class FindChannelsModal {
    readonly container: Locator;
    readonly input;
    readonly searchList;
    readonly selectedResult;

    constructor(container: Locator) {
        this.container = container;

        this.input = container.getByRole('combobox', {name: 'quick switch input'});
        this.searchList = container.getByRole('option');

        // Each result carries its channel name as its test id, which replaces suggestion-selected, so the
        // highlighted row is found by its class.
        this.selectedResult = container.locator('.suggestion--selected');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    getResult(channelName: string) {
        return this.container.getByTestId(channelName);
    }

    async selectChannel(channelName: string) {
        await this.getResult(channelName).click();
    }
}
