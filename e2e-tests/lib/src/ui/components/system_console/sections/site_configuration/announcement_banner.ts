// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * System Console -> Site Configuration -> Announcement Banner
 */
export default class AnnouncementBannerSettings {
    readonly container: Locator;

    readonly enableBannerTrue: Locator;
    readonly bannerTextInput: Locator;
    readonly bannerColorInput: Locator;
    readonly bannerTextColorInput: Locator;
    readonly allowBannerDismissalTrue: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.enableBannerTrue = container.getByTestId('AnnouncementSettings.EnableBannertrue');
        this.bannerTextInput = container.getByTestId('AnnouncementSettings.BannerText').getByRole('textbox');
        this.bannerColorInput = container.getByTestId('AnnouncementSettings.BannerColor').getByRole('textbox');
        this.bannerTextColorInput = container.getByTestId('AnnouncementSettings.BannerTextColor').getByRole('textbox');
        this.allowBannerDismissalTrue = container.getByTestId('AnnouncementSettings.AllowBannerDismissaltrue');
    }

    async toBeVisible() {
        await expect(this.enableBannerTrue).toBeVisible();
    }

    /** Types a color into one of the color inputs, which ignore a filled value. */
    async typeColor(colorInput: Locator, color: string) {
        await colorInput.click();
        await colorInput.clear();
        await colorInput.pressSequentially(color);
    }
}
