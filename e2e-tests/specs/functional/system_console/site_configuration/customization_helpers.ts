// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig} from '@mattermost/types/config';

import {escapeRegExp, getAdminClient} from '@mattermost/playwright-lib';
import type {PlaywrightClient4, PlaywrightExtended} from '@mattermost/playwright-lib';

type AdminLogin = Awaited<ReturnType<PlaywrightExtended['testBrowser']['login']>> & {
    adminClient: PlaywrightClient4;
    originalConfig: AdminConfig;
};

/** Creates a team and admin, logs the admin in and opens the Customization page. */
export async function openCustomizationAsAdmin(pw: PlaywrightExtended): Promise<AdminLogin> {
    const {adminUser, adminClient} = await pw.initSetup();
    const originalConfig = await adminClient.getConfig();
    const login = await pw.testBrowser.login(adminUser);
    await login.systemConsolePage.gotoCustomization();

    return {...login, adminClient, originalConfig};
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
