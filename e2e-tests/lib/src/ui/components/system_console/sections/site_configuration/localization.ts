// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import {saveSettingButton} from '@/ui/components/system_console/base_components';

/**
 * System Console -> Site Configuration -> Localization
 * Covers Languages section and Auto-translation block (or feature discovery when no EA license).
 */
export default class Localization {
    readonly container: Locator;

    readonly header: Locator;
    readonly featureDiscoveryBlock: Locator;
    readonly autoTranslationSection: Locator;
    readonly autoTranslationToggle: Locator;
    readonly providerDropdown: Locator;
    readonly mattermostAgentsInactiveNotice: Locator;
    readonly mattermostAgentsConfigLink: Locator;
    readonly libreTranslateUrlInput: Locator;
    readonly libreTranslateApiKeyInput: Locator;
    readonly targetLanguagesMultiSelect: Locator;
    readonly saveButton: Locator;

    constructor(container: Locator) {
        this.container = container;

        this.header = container.getByText('Localization', {exact: true});
        this.featureDiscoveryBlock = container.getByText('Remove language barriers with auto-translation');
        this.autoTranslationSection = container.getByTestId('autotranslation-section-header');
        // Compass Switch keeps role="switch" on an opacity-0 input; click the
        // wrapping label in turnOnAutoTranslation so the label does not
        // intercept pointer events on the input.
        this.autoTranslationToggle = container.getByTestId('autotranslation-section-header').getByRole('switch');
        this.providerDropdown = container.getByTestId('Providerdropdown');
        this.mattermostAgentsInactiveNotice = container.getByText(
            'LLMs must first be configured in the Agents plugin.',
        );
        this.mattermostAgentsConfigLink = container.getByRole('link', {name: /Go to Agents plugin config/i});
        this.libreTranslateUrlInput = container.locator('#URL');
        this.libreTranslateApiKeyInput = container.locator('#APIKey');
        this.targetLanguagesMultiSelect = container.getByTestId('TargetLanguages');
        this.saveButton = saveSettingButton(container);
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.header).toBeVisible();
    }

    async isToggleOn(): Promise<boolean> {
        const toggle = this.autoTranslationToggle;
        await toggle.waitFor({state: 'attached'});
        const ariaChecked = await toggle.getAttribute('aria-checked');
        return ariaChecked === 'true';
    }

    async turnOnAutoTranslation() {
        const on = await this.isToggleOn();
        if (!on) {
            const switchControl = this.autoTranslationSection
                .locator('label')
                .filter({has: this.autoTranslationToggle});
            if (await switchControl.count()) {
                await switchControl.click();
            } else {
                await this.autoTranslationToggle.click({force: true});
            }
        }
    }

    async selectTranslationProvider(label: string) {
        await this.providerDropdown.selectOption({label});
    }

    async save() {
        await this.saveButton.click();
    }
}
