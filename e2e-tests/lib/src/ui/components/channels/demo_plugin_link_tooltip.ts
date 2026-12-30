// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import {duration} from '@/util';

/**
 * The custom tooltip the Demo Plugin shows over links to example.com
 */
export default class DemoPluginLinkTooltip {
    readonly page: Page;
    readonly tooltip: Locator;

    constructor(page: Page) {
        this.page = page;
        this.tooltip = page.getByText('This is a custom tooltip from the Demo Plugin');
    }

    /**
     * Hovers over the link until the tooltip shows. The post may re-render its link right after it appears, which
     * drops a hover made too early, so the pointer is moved away and back until the tooltip shows.
     */
    async hoverLinkUntilVisible(link: Locator) {
        await expect(async () => {
            await this.page.mouse.move(0, 0);
            await link.hover();
            await expect(this.tooltip).toBeVisible({timeout: duration.four_sec});
        }).toPass();
    }

    async close() {
        await this.page.keyboard.press('Escape');
    }
}
