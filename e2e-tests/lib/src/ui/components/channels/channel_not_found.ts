// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Channel Not Found" screen, e.g. shown to a guest added to a team without any channel.
 */
export default class ChannelNotFound {
    readonly title: Locator;
    readonly guestNoChannelsMessage: Locator;
    readonly errorMessageTitle: Locator;
    readonly backButton: Locator;

    constructor(page: Page) {
        this.title = page.getByText('Channel Not Found');
        this.guestNoChannelsMessage = page.getByText(
            'Your guest account has no channels assigned. Please contact an administrator.',
        );
        this.errorMessageTitle = page.getByTestId('errorMessageTitle');
        this.backButton = page.getByRole('link', {name: 'Back'}).or(page.getByRole('button', {name: 'Back'}));
    }

    async toBeVisible() {
        await expect(this.title).toBeVisible();
    }
}
