// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';

/**
 * The option cards of the Integrations home page (`components/integrations/integrations.tsx`).
 */
export default class IntegrationsHome {
    readonly container: Locator;

    private readonly page: Page;

    constructor(page: Page) {
        this.page = page;
        this.container = page.locator('.integrations-list');
    }

    /** The title of the option card with the given text, e.g. "Incoming Webhooks". */
    optionTitle(title: string): Locator {
        return this.page.locator('.integration-option__title').filter({hasText: title});
    }

    /** The option card link, found by its accessible name (title and description). */
    optionCard(name: string | RegExp): Locator {
        return this.page.getByRole('link', {name});
    }

    /** The entry with the exact text inside the options list. */
    option(title: string): Locator {
        return this.container.getByText(title, {exact: true});
    }
}
