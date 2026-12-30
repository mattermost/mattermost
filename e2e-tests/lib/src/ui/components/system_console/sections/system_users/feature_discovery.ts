// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Feature Discovery
 */
export default class FeatureDiscovery {
    readonly container: Locator;

    readonly title: Locator;
    readonly primaryCallToAction: Locator;
    readonly linkCallsToAction: Locator;
    readonly startTrialButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByTestId('featureDiscovery_title');
        this.primaryCallToAction = container.getByTestId('featureDiscovery_primaryCallToAction');
        this.linkCallsToAction = container.locator('a[data-testid$="CallToAction"]');
        this.startTrialButton = container.getByRole('button', {name: 'Start trial'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async toHaveTitle(title: string) {
        await expect(this.title).toHaveText(title);
    }
}
