// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/** The CSS selector of one row of an installed integrations list. */
export const listItemSelector = '.backstage-list__item';

/**
 * One row (`.backstage-list__item`) of an installed integrations list: a webhook, slash command or bot account.
 */
export default class IntegrationsListItem {
    readonly container: Locator;

    readonly editLink: Locator;
    readonly deleteLink: Locator;
    readonly editText: Locator;
    readonly deleteText: Locator;
    readonly regenerateTokenLink: Locator;
    readonly copyText: Locator;
    readonly name: Locator;
    readonly botDescription: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.editLink = container.getByRole('link', {name: 'Edit'});
        this.deleteLink = container.getByRole('link', {name: 'Delete'});
        this.editText = container.getByText('Edit', {exact: true});
        this.deleteText = container.getByText('Delete', {exact: true});
        this.regenerateTokenLink = container.getByText('Regenerate Token');
        this.copyText = container.getByTestId('copyText');
        this.name = container.locator('.item-details__name');
        this.botDescription = container.locator('.bot-details__description');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async edit() {
        await this.editLink.click();
    }
}
