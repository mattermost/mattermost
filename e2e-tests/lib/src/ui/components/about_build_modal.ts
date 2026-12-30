// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator, Page} from '@playwright/test';
import {expect} from '@playwright/test';

import BaseModal from './system_console/base_modal';

/**
 * The "About Mattermost" modal — opened from the Channels product switch menu
 * (GlobalHeader.openAbout()) or from System Console's sidebar header menu
 * (SystemConsoleSidebarHeader.openAbout()). Same component either way.
 */
export default class AboutBuildModal extends BaseModal {
    readonly versionInfo: Locator;
    readonly hashInfo: Locator;
    readonly licensedTo: Locator;
    readonly tosLink: Locator;
    readonly privacyLink: Locator;

    constructor(container: Locator) {
        super(container);

        this.versionInfo = container.getByTestId('aboutModalVersionInfo');
        this.hashInfo = container.locator('.about-modal__hash');
        this.licensedTo = container.getByText('Licensed to:');
        this.tosLink = container.locator('#tosLink');
        this.privacyLink = container.locator('#privacyLink');
    }

    /** The modal as titled "About {siteName}", for checking the site name it shows. */
    static forSiteName(page: Page, siteName: string): AboutBuildModal {
        return new AboutBuildModal(page.getByRole('dialog', {name: `About ${siteName}`}));
    }

    async toBeVisible() {
        await super.toBeVisible();
        await expect(this.versionInfo).toBeVisible();
    }

    /** The link of a notice (server, desktop, mobile) pointing at the given URL. */
    noticeLink(href: string): Locator {
        return this.container.locator(`a[href="${href}"]`);
    }

    /** Reads the "Server Version:" line. */
    async getServerVersion(): Promise<string> {
        const text = await this.versionInfo.innerText();
        const match = text.match(/Server Version:\s*(\S+)/);
        if (!match) {
            throw new Error(`Could not find "Server Version:" in About modal text: ${text}`);
        }
        return match[1];
    }

    /** Reads the "Build Number:" line. */
    async getBuildNumber(): Promise<string> {
        const text = await this.versionInfo.innerText();
        const match = text.match(/Build Number:\s*(\S+)/);
        if (!match) {
            throw new Error(`Could not find "Build Number:" in About modal text: ${text}`);
        }
        return match[1];
    }
}
