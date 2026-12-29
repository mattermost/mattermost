// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

import {
    hrefTo,
    openCustomizationAsAdmin,
    resetSupportSettingsToDefault,
    saveConsoleSettings,
} from './customization_helpers';

const tosLink = 'https://github.com/mattermost/platform/blob/master/README.md';
const privacyLink = 'https://github.com/mattermost/platform/blob/master/README.md';
const aboutLink = 'https://mattermost.com/default-about/';
const helpLink = 'https://github.com/mattermost/platform/blob/master/doc/help/README.md';
const problemLink = 'https://forum.mattermost.com/c/trouble-shoot';
const askCommunityLink = 'https://mattermost.com/pl/default-ask-mattermost-community';
const defaultTermsOfService = 'https://mattermost.com/pl/terms-of-use/';

restoreConfigSectionsAfterEach(['SupportSettings', 'NativeAppSettings']);

test.beforeEach(async ({pw}) => {
    await pw.ensureLicense();
    await pw.skipIfNoLicense();
    await resetSupportSettingsToDefault();
});

/**
 * @objective Verify custom support links are applied to the Help menu, the login page and the signup page
 */
test('MM-T1031 - Customization Change all links', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
    const {page, channelsPage, systemConsolePage} = await openCustomizationAsAdmin(pw);

    // # Edit the TOS, Privacy, About, Help and Report a problem fields
    await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').fill(tosLink);
    await page.getByTestId('SupportSettings.PrivacyPolicyLinkinput').fill(privacyLink);
    await page.getByTestId('SupportSettings.AboutLinkinput').fill(aboutLink);
    await page.getByTestId('SupportSettings.HelpLinkinput').fill(helpLink);
    await page.getByTestId('SupportSettings.ReportAProblemTypedropdown').selectOption({label: 'Custom link'});
    await page.getByTestId('SupportSettings.ReportAProblemLinkinput').fill(problemLink);

    // # Save and go back to the team view, then open the Help menu
    await saveConsoleSettings(page);
    await channelsPage.goto();
    await channelsPage.toBeVisible();
    await channelsPage.globalHeader.openHelpMenu();
    const helpMenu = channelsPage.globalHeader.helpMenu;

    // * Verify the links changed
    await expect(helpMenu.getByRole('menuitem', {name: 'Report a problem'}).locator('a')).toHaveAttribute(
        'href',
        hrefTo(problemLink),
    );
    await expect(helpMenu.getByRole('menuitem', {name: 'Ask the community'}).locator('a')).toHaveAttribute(
        'href',
        hrefTo(askCommunityLink),
    );

    // # Log out
    await page.keyboard.press('Escape');
    await channelsPage.logout();

    // * Verify the user was redirected to the login page
    await expect(page).toHaveURL(/\/login/);
    await systemConsolePage.loginPage.toBeVisible();

    const guides = [
        {name: 'About', href: aboutLink},
        {name: 'Privacy Policy', href: privacyLink},
        {name: 'Terms', href: tosLink},
        {name: 'Help', href: helpLink},
    ];
    const footer = page.getByTestId('hfroute-footer');

    // * Verify the links are correct on the login page
    for (const {name, href} of guides) {
        await expect(footer.getByRole('link', {name, exact: true})).toHaveAttribute('href', hrefTo(href));
    }

    // # Visit the signup page
    await page.getByRole('link', {name: "Don't have an account?"}).click();
    await expect(page).toHaveURL(/\/signup_user_complete/);

    // * Verify the links are correct on the signup page
    await expect(footer).toBeVisible();
    for (const {name, href} of guides) {
        await expect(footer.getByRole('link', {name, exact: true})).toHaveAttribute('href', hrefTo(href));
    }
});

/**
 * @objective Verify a blank Terms of Service link falls back to the default link on the login page
 */
test(
    'MM-T1033 - Customization: Blank TOS link field (login page)',
    {tag: ['@system_console', '@enterprise']},
    async ({pw}) => {
        const {page, systemConsolePage} = await openCustomizationAsAdmin(pw);

        // # Empty the Terms of Service field and save
        await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').fill('any');
        await page.getByTestId('SupportSettings.TermsOfServiceLinkinput').clear();
        await saveConsoleSettings(page);

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the user was redirected to the login page and the Terms link is the default
        await expect(page).toHaveURL(/\/login/);
        await expect(
            page.getByTestId('hfroute-footer').getByRole('link', {name: 'Terms', exact: true}),
        ).toHaveAttribute('href', hrefTo(defaultTermsOfService));
    },
);

/**
 * @objective Verify a blank Help link and a hidden Report a problem link remove those options from the Help menu
 */
test(
    'MM-T1036 - Customization: Blank Help and Report a Problem hides options from help menu',
    {tag: ['@system_console', '@enterprise']},
    async ({pw}) => {
        const {page, channelsPage} = await openCustomizationAsAdmin(pw);

        // # Blank the Help link and hide the Report a problem link
        await page.getByTestId('SupportSettings.HelpLinkinput').fill('any');
        await page.getByTestId('SupportSettings.HelpLinkinput').clear();
        await page.getByTestId('SupportSettings.ReportAProblemTypedropdown').selectOption({label: 'Hide link'});

        // # Save and go back to the team view, then open the Help menu
        await saveConsoleSettings(page);
        await channelsPage.goto();
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.openHelpMenu();
        const helpMenu = channelsPage.globalHeader.helpMenu;
        await expect(helpMenu).toBeVisible();

        // * Verify the Report a problem and Training resources options are gone
        await expect(helpMenu.getByRole('menuitem', {name: 'Report a problem'})).toHaveCount(0);
        await expect(helpMenu.getByRole('menuitem', {name: 'Training resources'})).toHaveCount(0);
    },
);

/**
 * @objective Verify the Download Apps menu item opens a custom app download link in a new tab
 */
test(
    'MM-T1038 - Customization App download link - Change to different',
    {tag: ['@system_console', '@enterprise']},
    async ({pw}) => {
        const {page, channelsPage} = await openCustomizationAsAdmin(pw);

        // # Change the app download link and save
        const link = 'https://github.com/mattermost/desktop/releases';
        await page.getByTestId('NativeAppSettings.AppDownloadLinkinput').fill(link);
        await saveConsoleSettings(page);

        // # Go back to the team view and stub window.open
        await channelsPage.goto();
        await channelsPage.toBeVisible();
        await page.evaluate(() => {
            (window as any).mmOpenCalls = [];
            window.open = (...args: any[]) => {
                (window as any).mmOpenCalls.push(args);
                return null;
            };
        });

        // # Open the product menu and click Download Apps
        await channelsPage.globalHeader.openSwitchProductMenu();
        await page.getByRole('menuitem', {name: 'Download Apps'}).click();

        // * Verify the link is opened in a new tab
        await expect
            .poll(() => page.evaluate(() => (window as any).mmOpenCalls))
            .toEqual([[link, '_blank', 'noopener,noreferrer']]);
    },
);

/**
 * @objective Verify the Ask the community link setting defaults to on and is shown in the Help menu
 */
test('MM-T3289_1 - Help (Ask community link setting)', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
    const {page, channelsPage} = await openCustomizationAsAdmin(pw);

    // * Verify Enable Ask Community Link is true by default
    await expect(page.getByTestId('SupportSettings.EnableAskCommunityLinktrue')).toBeChecked();

    // * Verify the help text
    await expect(page.getByTestId('SupportSettings.EnableAskCommunityLinkhelp-text')).toContainText(
        'When true, "Ask the community" link appears on the Mattermost user interface and Help Menu, which allows users to join the Mattermost Community to ask questions and help others troubleshoot issues. When false, the link is hidden from users.',
    );

    // # Go back to the team view
    await channelsPage.goto();
    await channelsPage.toBeVisible();

    // * Verify hovering the Help button shows a tooltip, and leaving removes it
    const helpButton = channelsPage.globalHeader.helpButton;
    await helpButton.hover();
    await expect(helpButton).toHaveAttribute('aria-describedby', /.+/);
    await page.mouse.move(600, 400);
    await expect(helpButton).not.toHaveAttribute('aria-describedby');

    // # Open the Help menu
    await channelsPage.globalHeader.openHelpMenu();
    const helpMenu = channelsPage.globalHeader.helpMenu;

    // * Verify the options are shown
    await expect(helpMenu.getByRole('menuitem', {name: 'Ask the community'})).toBeVisible();
    await expect(helpMenu.getByRole('menuitem', {name: 'Report a problem'})).toBeVisible();
    await expect(helpMenu.getByRole('menuitem', {name: 'Keyboard shortcuts'})).toBeVisible();

    // * Verify the default link of Ask the community
    await expect(helpMenu.getByRole('menuitem', {name: 'Ask the community'}).locator('a')).toHaveAttribute(
        'href',
        hrefTo(askCommunityLink),
    );
});

/**
 * @objective Verify disabling the Ask the community link hides it, and changed help and report links apply
 */
test('MM-T3289_2 - Help (Ask community link setting)', {tag: ['@system_console', '@enterprise']}, async ({pw}) => {
    const {page, channelsPage} = await openCustomizationAsAdmin(pw);

    // # Disable the Ask community link and edit the Help and Report a problem links
    await page.getByTestId('SupportSettings.EnableAskCommunityLinkfalse').click();
    await page.getByTestId('SupportSettings.HelpLinkinput').fill(helpLink);
    await page.getByTestId('SupportSettings.ReportAProblemTypedropdown').selectOption({label: 'Custom link'});
    await page.getByTestId('SupportSettings.ReportAProblemLinkinput').fill(problemLink);

    // # Save and go back to the team view, then open the Help menu
    await saveConsoleSettings(page);
    await channelsPage.goto();
    await channelsPage.toBeVisible();
    await channelsPage.globalHeader.openHelpMenu();
    const helpMenu = channelsPage.globalHeader.helpMenu;

    // * Verify Ask the community is gone and Report a problem has the new link
    await expect(helpMenu.getByRole('menuitem', {name: 'Ask the community'})).toHaveCount(0);
    await expect(helpMenu.getByRole('menuitem', {name: 'Report a problem'}).locator('a')).toHaveAttribute(
        'href',
        hrefTo(problemLink),
    );
    await expect(helpMenu.getByRole('menuitem', {name: 'Keyboard shortcuts'})).toBeVisible();

    // # Click Keyboard shortcuts
    await helpMenu.getByRole('menuitem', {name: 'Keyboard shortcuts'}).click();

    // * Verify the Keyboard shortcuts modal opens
    await expect(channelsPage.keyboardShortcutsModal).toBeVisible();
});
