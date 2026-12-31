// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

import UploadLicenseModal from './upload_license_modal';

/**
 * System Console -> About -> Edition and License.
 *
 * Use AboutBuildModal for the server version string.
 */
export default class EditionAndLicense {
    readonly container: Locator;
    readonly header: Locator;
    readonly enterprisePanel: Locator;
    readonly leftPanelTitle: Locator;
    readonly licenseFileInput: Locator;
    readonly enterpriseRightPanel: Locator;
    readonly upgradeTitle: Locator;
    readonly contactSalesButton: Locator;
    readonly comparePlansLink: Locator;
    readonly starterViewPlansButton: Locator;
    readonly uploadLicenseModal: UploadLicenseModal;

    constructor(container: Locator) {
        this.container = container;
        this.header = container.getByText('Edition and License', {exact: true});
        this.enterprisePanel = container.getByTestId('EnterpriseEditionLeftPanel');
        this.leftPanelTitle = container.locator('.EnterpriseEditionLeftPanel__Title');
        this.licenseFileInput = this.enterprisePanel.locator('input[type="file"]');
        this.enterpriseRightPanel = container.locator('.EnterpriseEditionRightPannel');
        this.upgradeTitle = this.enterpriseRightPanel.locator('.upgrade-title');
        this.contactSalesButton = this.enterpriseRightPanel.getByRole('button', {name: 'Contact Sales'});
        this.comparePlansLink = container.getByRole('link', {name: 'Compare Plans'});
        this.starterViewPlansButton = container.locator('.StarterLeftPanel #starter_edition_view_plans');
        this.uploadLicenseModal = new UploadLicenseModal(container.page().locator('#UploadLicenseModal'));
    }

    /** An advantage listed in the upgrade panel, found by its text. */
    advantage(text: string): Locator {
        return this.enterpriseRightPanel.getByText(text);
    }

    /** Feeds a dummy license file to the hidden file input, which opens the upload modal. */
    async selectLicenseFile() {
        await this.licenseFileInput.setInputFiles({
            name: 'test-license.mattermost-license',
            mimeType: 'application/octet-stream',
            buffer: Buffer.from('dummy-license-content'),
        });
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await expect(this.header).toBeVisible();
    }

    /** Confirms the edition/license body rendered (licensed EE panel, or any edition left panel). */
    async toHaveLicensePanel() {
        const editionBody = this.container.locator(
            '[data-testid="EnterpriseEditionLeftPanel"], .TeamEditionLeftPanel, .StarterLeftPanel, .EnterpriseEditionLeftPanel',
        );
        await expect(editionBody.first()).toBeVisible();
    }
}
