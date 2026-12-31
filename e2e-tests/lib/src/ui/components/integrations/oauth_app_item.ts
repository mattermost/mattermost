// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/** The placeholder the list shows instead of the client secret until it is revealed. */
export const hiddenClientSecret = '***************';

/**
 * One OAuth 2.0 application of Integrations > OAuth 2.0 Applications (`.item-details`).
 */
export default class OAuthAppItem {
    readonly container: Locator;

    readonly editLink: Locator;
    readonly deleteText: Locator;
    readonly showSecretButton: Locator;
    readonly hideSecretButton: Locator;
    readonly regenerateSecretButton: Locator;
    readonly tokens: Locator;
    readonly clientIdRow: Locator;
    readonly clientSecretRow: Locator;
    readonly clientSecretValue: Locator;
    readonly clientIdCopyButton: Locator;
    readonly clientSecretCopyButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.editLink = container.getByRole('link', {name: 'Edit'});
        this.deleteText = container.getByText('Delete', {exact: true});
        this.showSecretButton = container.getByRole('button', {name: 'Show Secret'});
        this.hideSecretButton = container.getByRole('button', {name: 'Hide Secret'});
        this.regenerateSecretButton = container.getByRole('button', {name: 'Regenerate Secret'});
        this.tokens = container.locator('.item-details__token');
        this.clientIdRow = this.tokens.filter({hasText: 'Client ID'});
        this.clientSecretRow = this.tokens.filter({hasText: 'Client Secret'});
        this.clientSecretValue = this.clientSecretRow.locator('strong');
        this.clientIdCopyButton = this.clientIdRow.getByTestId('copyText');
        this.clientSecretCopyButton = this.clientSecretRow.getByTestId('copyText');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** Any text inside the application, e.g. its description. */
    text(text: string): Locator {
        return this.container.getByText(text);
    }
}
