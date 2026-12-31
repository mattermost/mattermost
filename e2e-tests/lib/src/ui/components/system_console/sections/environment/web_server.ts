// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveErrorMessage} from '@/ui/components/system_console/base_components';

/**
 * System Console -> Environment -> Web Server
 */
export default class WebServerSettings {
    readonly container: Locator;

    readonly modeDropdown: Locator;
    readonly siteUrlInput: Locator;
    readonly purgeCachesButton: Locator;
    readonly errorMessage: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.modeDropdown = container.getByTestId('ServiceSettings.WebserverModedropdown');
        this.siteUrlInput = container.getByTestId('ServiceSettings.SiteURLinput');
        this.purgeCachesButton = container.getByRole('button', {name: 'Purge All Caches'});

        // The save error is shown next to the Save button, outside the settings form.
        this.errorMessage = saveErrorMessage(container.page());
    }

    async goto() {
        await this.container.page().goto('/admin_console/environment/web_server');
    }

    async toBeVisible() {
        await expect(this.modeDropdown).toBeVisible();
    }
}
