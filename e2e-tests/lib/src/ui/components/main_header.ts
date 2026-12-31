// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class MainHeader {
    readonly container: Locator;

    readonly logo;
    readonly logoIcon;
    readonly backButton;

    constructor(container: Locator) {
        this.container = container;

        this.logo = container.getByTestId('header-logo-link');
        this.logoIcon = this.logo.locator('svg');
        this.backButton = container.getByTestId('back_button');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
