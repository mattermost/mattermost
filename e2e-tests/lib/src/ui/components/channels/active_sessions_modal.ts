// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Active Sessions" modal opened from Profile > Security.
 */
export default class ActiveSessionsModal {
    readonly container: Locator;

    readonly platforms;
    readonly moreInfoLinks;
    readonly sessionInfos;
    readonly logOutButtons;

    constructor(container: Locator) {
        this.container = container;

        this.platforms = container.locator('.report__platform');
        this.moreInfoLinks = container.getByRole('link', {name: 'More info'});
        this.sessionInfos = container.locator('.report__info');
        this.logOutButtons = container.getByRole('button', {name: 'Log Out'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
