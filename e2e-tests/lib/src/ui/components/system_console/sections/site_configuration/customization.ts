// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

/**
 * Site Configuration -> Customization: branding (site name, description, brand image and text) and the
 * support link settings (Terms, Privacy, About, Help, Report a Problem, app download links).
 *
 * Every setting of this page renders its pieces with test ids derived from the config path
 * (e.g. `TeamSettings.SiteName` -> `TeamSettings.SiteNameinput`, `...label`, `...help-text`), exposed through the
 * `settingInput`, `settingLabel`, `settingHelpText` and `settingDropdown` helpers.
 */
export default class Customization {
    readonly container: Locator;

    readonly title: Locator;

    // Branding
    readonly siteNameLabel: Locator;
    readonly siteNameInput: Locator;
    readonly siteNameHelpText: Locator;
    readonly siteDescriptionLabel: Locator;
    readonly siteDescriptionInput: Locator;
    readonly siteDescriptionHelpText: Locator;
    readonly enableCustomBrandSetting: Locator;
    readonly enableCustomBrandLegend: Locator;
    readonly enableCustomBrandHelpText: Locator;
    readonly enableCustomBrandTrue: Locator;
    readonly enableCustomBrandFalse: Locator;
    readonly brandImageSetting: Locator;
    readonly brandImageLegend: Locator;
    readonly brandImageHelpText: Locator;
    readonly brandImageFileInput: Locator;
    readonly brandImage: Locator;
    readonly brandImageByAlt: Locator;
    readonly removeBrandImageButton: Locator;
    readonly customBrandTextLabel: Locator;
    readonly customBrandTextInput: Locator;
    readonly customBrandTextHelpText: Locator;

    // Support links
    readonly reportAProblemTypeDropdown: Locator;
    readonly reportAProblemLinkLabel: Locator;
    readonly reportAProblemLinkHelpText: Locator;
    readonly reportAProblemLinkInput: Locator;
    readonly termsOfServiceLinkInput: Locator;
    readonly privacyPolicyLinkInput: Locator;
    readonly aboutLinkInput: Locator;
    readonly helpLinkInput: Locator;
    readonly appDownloadLinkInput: Locator;
    readonly enableAskCommunityLinkTrue: Locator;
    readonly enableAskCommunityLinkFalse: Locator;
    readonly enableAskCommunityLinkHelpText: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByTestId('admin-console-header');

        this.siteNameLabel = this.settingLabel('TeamSettings.SiteName');
        this.siteNameInput = this.settingInput('TeamSettings.SiteName');
        this.siteNameHelpText = this.settingHelpText('TeamSettings.SiteName');
        this.siteDescriptionLabel = this.settingLabel('TeamSettings.CustomDescriptionText');
        this.siteDescriptionInput = this.settingInput('TeamSettings.CustomDescriptionText');
        this.siteDescriptionHelpText = this.settingHelpText('TeamSettings.CustomDescriptionText');

        this.enableCustomBrandSetting = container.getByTestId('TeamSettings.EnableCustomBrand');
        this.enableCustomBrandLegend = this.enableCustomBrandSetting.locator('legend');
        this.enableCustomBrandHelpText = this.enableCustomBrandSetting.locator('.help-text');
        this.enableCustomBrandTrue = container.getByTestId('TeamSettings.EnableCustomBrandtrue');
        this.enableCustomBrandFalse = container.getByTestId('TeamSettings.EnableCustomBrandfalse');

        this.brandImageSetting = container.getByTestId('CustomBrandImage');
        this.brandImageLegend = this.brandImageSetting.locator('legend');
        this.brandImageHelpText = this.brandImageSetting.locator('.help-text');
        this.brandImageFileInput = this.brandImageSetting.locator('input');
        this.brandImage = this.brandImageSetting.locator('img');
        this.brandImageByAlt = this.brandImageSetting.getByAltText('brand image');
        this.removeBrandImageButton = container.getByTestId('remove-image__btn');

        this.customBrandTextLabel = this.settingLabel('TeamSettings.CustomBrandText');
        this.customBrandTextInput = this.settingInput('TeamSettings.CustomBrandText');
        this.customBrandTextHelpText = this.settingHelpText('TeamSettings.CustomBrandText');

        this.reportAProblemTypeDropdown = this.settingDropdown('SupportSettings.ReportAProblemType');
        this.reportAProblemLinkLabel = this.settingLabel('SupportSettings.ReportAProblemLink');
        this.reportAProblemLinkHelpText = this.settingHelpText('SupportSettings.ReportAProblemLink');
        this.reportAProblemLinkInput = this.settingInput('SupportSettings.ReportAProblemLink');
        this.termsOfServiceLinkInput = this.settingInput('SupportSettings.TermsOfServiceLink');
        this.privacyPolicyLinkInput = this.settingInput('SupportSettings.PrivacyPolicyLink');
        this.aboutLinkInput = this.settingInput('SupportSettings.AboutLink');
        this.helpLinkInput = this.settingInput('SupportSettings.HelpLink');
        this.appDownloadLinkInput = this.settingInput('NativeAppSettings.AppDownloadLink');
        this.enableAskCommunityLinkTrue = container.getByTestId('SupportSettings.EnableAskCommunityLinktrue');
        this.enableAskCommunityLinkFalse = container.getByTestId('SupportSettings.EnableAskCommunityLinkfalse');
        this.enableAskCommunityLinkHelpText = this.settingHelpText('SupportSettings.EnableAskCommunityLink');
    }

    async toBeVisible() {
        await expect(this.title).toHaveText('Customization');
    }

    /** Label of the setting with the given config path, e.g. 'SupportSettings.HelpLink'. */
    settingLabel(key: string): Locator {
        return this.container.getByTestId(`${key}label`);
    }

    /** Text input of the setting with the given config path. */
    settingInput(key: string): Locator {
        return this.container.getByTestId(`${key}input`);
    }

    /** Help text of the setting with the given config path. */
    settingHelpText(key: string): Locator {
        return this.container.getByTestId(`${key}help-text`);
    }

    /** Dropdown of the setting with the given config path. */
    settingDropdown(key: string): Locator {
        return this.container.getByTestId(`${key}dropdown`);
    }

    async selectReportAProblemType(label: string) {
        await this.reportAProblemTypeDropdown.selectOption({label});
    }

    async uploadBrandImage(filePath: string) {
        await this.brandImageFileInput.setInputFiles(filePath);
    }
}
