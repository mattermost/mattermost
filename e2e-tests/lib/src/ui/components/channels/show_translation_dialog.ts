// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * The "Show Translation" dialog opened from a translated post's indicator, comparing the original and
 * the auto-translated text.
 */
export default class ShowTranslationDialog {
    readonly container: Locator;

    readonly originalLabel;
    readonly autoTranslatedLabel;

    constructor(container: Locator) {
        this.container = container;

        this.originalLabel = container.getByText('ORIGINAL');
        this.autoTranslatedLabel = container.getByText('AUTO-TRANSLATED');
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }
}
