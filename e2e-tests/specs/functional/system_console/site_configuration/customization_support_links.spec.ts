// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, restoreConfigSectionsAfterEach, test} from '@mattermost/playwright-lib';

import {openCustomizationAsAdmin} from './customization_helpers';

restoreConfigSectionsAfterEach(['SupportSettings', 'NativeAppSettings']);

type LinkCase = {
    id: string;
    title: string;
    section: 'SupportSettings' | 'NativeAppSettings';
    field: string;
    label: string;
    helpText: string;
    newValue: string;
};

const cases: LinkCase[] = [
    {
        id: 'MM-T1212',
        title: 'Can change Privacy Policy Link setting',
        section: 'SupportSettings',
        field: 'PrivacyPolicyLink',
        label: 'Privacy Policy Link:',
        helpText:
            'The URL for the Privacy link on the login and sign-up pages. If this field is empty, the Privacy link is hidden from users.',
        newValue: 'https://some.com',
    },
    {
        id: 'MM-T1216',
        title: 'Can change Android App Download Link setting',
        section: 'NativeAppSettings',
        field: 'AndroidAppDownloadLink',
        label: 'Android App Download Link:',
        helpText:
            'Add a link to download the Android app. Users who access the site on a mobile web browser will be prompted with a page giving them the option to download the app. Leave this field blank to prevent the page from appearing.',
        newValue: 'https://example.com/android-app/',
    },
    {
        id: 'MM-T1217',
        title: 'Can change iOS App Download Link setting',
        section: 'NativeAppSettings',
        field: 'IosAppDownloadLink',
        label: 'iOS App Download Link:',
        helpText:
            'Add a link to download the iOS app. Users who access the site on a mobile web browser will be prompted with a page giving them the option to download the app. Leave this field blank to prevent the page from appearing.',
        newValue: 'https://example.com/iOS-app/',
    },
    {
        id: 'MM-T1215',
        title: 'Can change Mattermost Apps Download Page Link setting',
        section: 'NativeAppSettings',
        field: 'AppDownloadLink',
        label: 'Mattermost Apps Download Page Link:',
        helpText:
            'Add a link to a download page for the Mattermost apps. When a link is present, an option to "Download Mattermost Apps" will be added in the Product Menu so users can find the download page. Leave this field blank to hide the option from the Product Menu.',
        newValue: 'https://example.com/app-download-link/',
    },
    {
        id: 'MM-T1209',
        title: 'Can change Help Link setting',
        section: 'SupportSettings',
        field: 'HelpLink',
        label: 'Help Link:',
        helpText:
            'The URL for the Help link on the Mattermost login page, sign-up pages, and Help Menu. If this field is empty, the Help link is hidden from users.',
        newValue: 'https://some.com',
    },
    {
        id: 'MM-T1213',
        title: 'Can change About Link setting',
        section: 'SupportSettings',
        field: 'AboutLink',
        label: 'About Link:',
        helpText:
            'The URL for the About link on the Mattermost login and sign-up pages. If this field is empty, the About link is hidden from users.',
        newValue: 'https://mattermost.com/',
    },
    {
        id: 'MM-T1211',
        title: 'Can change Terms of Use Link setting',
        section: 'SupportSettings',
        field: 'TermsOfServiceLink',
        label: 'Terms of Use Link:',
        helpText:
            'Link to the terms under which users may use your online service. By default, this includes the "Mattermost Acceptable Use Policy" explaining the terms under which Mattermost software is provided to end users. If you change the default link to add your own terms for using the service you provide, your new terms must include a link to the default terms so end users are aware of the Mattermost Acceptable Use Policy for Mattermost software.',
        newValue: 'https://test.com',
    },
];

for (const {id, title, section, field, label, helpText, newValue} of cases) {
    /**
     * @objective Verify the setting's label, default value and help text, and that a new value can be saved
     *
     * @precondition
     * Not applicable to Cloud
     */
    test(`${id} ${title}`, {tag: '@system_console'}, async ({pw}) => {
        const {systemConsolePage, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
        const customization = systemConsolePage.customization;
        const key = `${section}.${field}`;
        const input = customization.settingInput(key);

        // * Verify the label, default value and help text
        await expect(customization.settingLabel(key)).toHaveText(label);
        await expect(input).toHaveValue((originalConfig[section] as unknown as Record<string, string>)[field] ?? '');
        await expect(customization.settingHelpText(key)).toHaveText(helpText);

        // # Enter a new value and save
        await input.fill(newValue);
        await expect(input).toHaveValue(newValue);
        await systemConsolePage.saveSettings();

        // * Verify the value is saved, directly via the REST API
        const config = await adminClient.getConfig();
        expect((config[section] as unknown as Record<string, string>)[field]).toBe(newValue);
    });
}

/**
 * @objective Verify the Report a Problem link can be set to a custom link
 *
 * @precondition
 * Not applicable to Cloud
 */
test('MM-T1214 Can change Report a Problem Link setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;
    const reportAProblemLink = 'https://mattermost.com/pl/report-a-bug';

    // # Select 'Custom link' from the Report a Problem dropdown
    await customization.selectReportAProblemType('Custom link');

    // * Verify the link label and help text are visible
    await expect(customization.reportAProblemLinkLabel).toHaveText('Custom Report a Problem Link:');
    await expect(customization.reportAProblemLinkHelpText).toHaveText(
        'Enter the URL that users will be directed to when they choose "Report a Problem".',
    );

    // # Enter a problem link and save
    await customization.reportAProblemLinkInput.fill(reportAProblemLink);
    await systemConsolePage.saveSettings();

    // * Verify the Report a Problem link is saved, directly via the REST API
    expect((await adminClient.getConfig()).SupportSettings.ReportAProblemLink).toBe(reportAProblemLink);
});
