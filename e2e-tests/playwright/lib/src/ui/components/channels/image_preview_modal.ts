// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ImagePreviewModal {
    readonly container: Locator;
    readonly image: Locator;
    readonly nextButton: Locator;

    constructor(container: Locator) {
        this.container = container;
        this.image = container.getByAltText('preview url image');
        this.nextButton = container.getByRole('button', {name: 'Next file'});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.image).toBeVisible();
    }

    /**
     * While a control's tooltip is open, Escape only dismisses the tooltip, so move the pointer
     * off the controls and wait for any tooltip to close before pressing it. Tooltips render in a
     * portal the open modal marks aria-hidden, hence includeHidden.
     */
    async closeWithEscape() {
        const page = this.container.page();
        await this.image.hover();
        await expect(page.getByRole('tooltip', {includeHidden: true})).toHaveCount(0);
        await page.keyboard.press('Escape');
    }
}
