// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, restoreConfigSectionsAfterEach, test} from '@mattermost/playwright-lib';

import {openCustomizationAsAdmin} from './customization_helpers';

restoreConfigSectionsAfterEach(['TeamSettings']);

/**
 * @objective Verify a custom brand image can be uploaded and removed from the Customization page
 */
test('MM-T1207 Can change Custom Brand Image setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;

    // # Make sure custom branding is off, then reload
    await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});
    await systemConsolePage.reload();

    // # Enable Custom Branding to be able to upload a custom brand image
    await customization.enableCustomBrandTrue.check();

    const brandImage = customization.brandImageSetting;
    await expect(brandImage).toBeVisible();

    // * Verify the setting label and help text
    await expect(customization.brandImageLegend).toHaveText('Custom Brand Image:');
    await expect(customization.brandImageHelpText).toHaveText(
        'Customize your user experience by adding a custom image to your login screen. Recommended maximum image size is less than 2 MB.',
    );

    // # Upload the image and save
    await customization.uploadBrandImage(path.join(assetPath, 'mattermost-icon_128x128.png'));
    await systemConsolePage.saveSettings();

    // # Reload the page
    await systemConsolePage.reload();
    await expect(brandImage).toBeVisible();

    // * Verify the image exists after the reload and can be removed
    await expect(customization.brandImage).toHaveAttribute('src', /\/api\/v4\/brand\/image\?t=/);
    await expect(customization.removeBrandImageButton).toBeVisible();

    // # Remove the image and save
    await customization.removeBrandImageButton.click();
    await systemConsolePage.saveSettings();

    // # Reload the page
    await systemConsolePage.reload();
    await expect(brandImage).toBeVisible();

    // * Verify the image no longer exists and there is no option to delete it
    await expect(customization.brandImageByAlt).toHaveCount(0);
    await expect(customization.removeBrandImageButton).toHaveCount(0);
});

/**
 * @objective Verify the Site Name setting can be changed
 */
test('MM-T1204 Can change Site Name setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;
    const siteName = 'New site name';

    // * Verify the label, default value and help text
    await expect(customization.siteNameLabel).toHaveText('Site Name:');
    const input = customization.siteNameInput;
    await expect(input).toHaveValue(originalConfig.TeamSettings.SiteName);
    await expect(customization.siteNameHelpText).toHaveText(
        'Name of service shown in login screens and UI. When not specified, it defaults to "Mattermost".',
    );

    // # Enter a new site name and save
    await input.fill(siteName);
    await systemConsolePage.saveSettings();

    // * Verify the site name is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.SiteName).toBe(siteName);
});

/**
 * @objective Verify the Site Description setting can be changed
 */
test('MM-T1205 Can change Site Description setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;
    const siteDescription = 'New site description';

    // * Verify the label, default value and help text
    await expect(customization.siteDescriptionLabel).toHaveText('Site Description:');
    const input = customization.siteDescriptionInput;
    await expect(input).toHaveValue(originalConfig.TeamSettings.CustomDescriptionText);
    await expect(customization.siteDescriptionHelpText).toHaveText(
        'Displays as a title above the login form. When not specified, the phrase "Log in" is displayed.',
    );

    // # Enter a new site description and save
    await input.fill(siteDescription);
    await systemConsolePage.saveSettings();

    // * Verify the site description is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.CustomDescriptionText).toBe(siteDescription);
});

/**
 * @objective Verify the Custom Brand Text setting can be changed
 */
test('MM-T1208 Can change Custom Brand Text setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;
    const customBrandText = 'Random brand text';

    // * Verify the label, default value and help text
    await expect(customization.customBrandTextLabel).toHaveText('Custom Brand Text:');
    const input = customization.customBrandTextInput;
    await expect(input).toHaveValue(originalConfig.TeamSettings.CustomBrandText);
    await expect(customization.customBrandTextHelpText).toHaveText(
        'Text that will appear below your custom brand image on your login screen. Supports Markdown-formatted text. Maximum 500 characters allowed.',
    );

    // # Enable custom branding, enter the brand text and save
    await customization.enableCustomBrandTrue.check({force: true});
    await input.fill(customBrandText);
    await systemConsolePage.saveSettings();

    // * Verify the custom brand text is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.CustomBrandText).toBe(customBrandText);
});

/**
 * @objective Verify the Enable Custom Branding setting can be turned on and off
 */
test('MM-T1206 Can change Enable Custom Branding setting', {tag: '@system_console'}, async ({pw}) => {
    const {systemConsolePage, adminClient} = await openCustomizationAsAdmin(pw);
    const customization = systemConsolePage.customization;

    // # Make sure custom branding is off, then reload
    await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});
    await systemConsolePage.reload();

    const setting = customization.enableCustomBrandSetting;
    await expect(setting).toBeVisible();

    // * Verify the legend and help text
    await expect(customization.enableCustomBrandLegend).toContainText('Enable Custom Branding:');
    await expect(customization.enableCustomBrandHelpText).toHaveText(
        'Enable custom branding to show an image of your choice, uploaded below, and some help text, written below, on the login page.',
    );

    // # Turn custom branding on and save
    await customization.enableCustomBrandTrue.check();
    await systemConsolePage.saveSettings();

    // * Verify the value is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.EnableCustomBrand).toBe(true);

    // # Turn custom branding off and save
    await customization.enableCustomBrandFalse.check();
    await systemConsolePage.saveSettings();

    // * Verify the value is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.EnableCustomBrand).toBe(false);
});
