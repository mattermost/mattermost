// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Page} from '@playwright/test';
import type {AdminConfig} from '@mattermost/types/config';

import {escapeRegExp, expect, getAdminClient} from '@mattermost/playwright-lib';
import type {PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

type AdminLogin = Awaited<ReturnType<PlaywrightExtended['testBrowser']['login']>> & {
    adminClient: PlaywrightClient4;
    originalConfig: AdminConfig;
};

/** Opens System Console > Site Configuration > Customization on a page that is already logged in. */
export async function gotoCustomization(page: Page) {
    await page.goto('/admin_console/site_config/customization');
    await expect(page.getByTestId('admin-console-header')).toHaveText('Customization');
}

/** Creates a team and admin, logs the admin in and opens the Customization page. */
export async function openCustomizationAsAdmin(pw: PlaywrightExtended): Promise<AdminLogin> {
    const {adminUser, adminClient} = await pw.initSetup();
    const originalConfig = await adminClient.getConfig();
    const login = await pw.testBrowser.login(adminUser);
    await gotoCustomization(login.page);

    return {...login, adminClient, originalConfig};
}

/** Clicks the System Console Save button and waits for the save to finish. */
export async function saveConsoleSettings(page: Page) {
    const saveButton = page.getByTestId('saveSetting');
    await expect(saveButton).toHaveText('Save');
    await expect(saveButton).toBeEnabled();
    await saveButton.click();
    await expect(saveButton).toBeDisabled();
    await expect(saveButton).toHaveText('Save');
}

/** Server defaults for the support link settings that the link customization specs change. */
export const defaultSupportSettings = {
    TermsOfServiceLink: 'https://mattermost.com/pl/terms-of-use/',
    PrivacyPolicyLink: 'https://mattermost.com/pl/privacy-policy/',
    AboutLink: 'https://mattermost.com/pl/about-mattermost',
    HelpLink: 'https://mattermost.com/pl/help/',
    ReportAProblemType: 'default',
    ReportAProblemLink: 'https://mattermost.com/pl/report-a-bug',
    EnableAskCommunityLink: true,
};

/** Puts the support link and native app download settings back to the server defaults. */
export async function resetSupportSettingsToDefault() {
    const {adminClient} = await getAdminClient();
    await adminClient.patchConfig({
        SupportSettings: defaultSupportSettings,
        NativeAppSettings: {AppDownloadLink: 'https://mattermost.com/pl/download-apps'},
    } as Partial<AdminConfig>);
}

/** Matches an href that points at `url`, ignoring a trailing slash difference. */
export function hrefTo(url: string): RegExp {
    return new RegExp(escapeRegExp(url.replace(/\/+$/, '')) + '/*');
}
