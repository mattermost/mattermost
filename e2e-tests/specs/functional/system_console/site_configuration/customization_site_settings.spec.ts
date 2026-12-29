// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {assetPath, expect, test} from '@mattermost/playwright-lib';

import {openCustomizationAsAdmin, saveConsoleSettings} from './customization_helpers';

/**
 * @objective Verify a custom brand image can be uploaded and removed from the Customization page
 */
test('MM-T1207 Can change Custom Brand Image setting', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await openCustomizationAsAdmin(pw);

    // # Make sure custom branding is off, then reload
    await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});
    await page.reload();

    // # Enable Custom Branding to be able to upload a custom brand image
    await page.getByTestId('TeamSettings.EnableCustomBrandtrue').check();

    const brandImage = page.getByTestId('CustomBrandImage');
    await expect(brandImage).toBeVisible();

    // * Verify the setting label and help text
    await expect(brandImage.locator('legend')).toHaveText('Custom Brand Image:');
    await expect(brandImage.locator('.help-text')).toHaveText(
        'Customize your user experience by adding a custom image to your login screen. Recommended maximum image size is less than 2 MB.',
    );

    // # Upload the image and save
    await brandImage.locator('input').setInputFiles(path.join(assetPath, 'mattermost-icon_128x128.png'));
    await saveConsoleSettings(page);

    // # Reload the page
    await page.reload();
    await expect(brandImage).toBeVisible();

    // * Verify the image exists after the reload and can be removed
    await expect(brandImage.locator('img')).toHaveAttribute('src', /\/api\/v4\/brand\/image\?t=/);
    await expect(page.getByTestId('remove-image__btn')).toBeVisible();

    // # Remove the image and save
    await page.getByTestId('remove-image__btn').click();
    await saveConsoleSettings(page);

    // # Reload the page
    await page.reload();
    await expect(brandImage).toBeVisible();

    // * Verify the image no longer exists and there is no option to delete it
    await expect(brandImage.getByAltText('brand image')).toHaveCount(0);
    await expect(page.getByTestId('remove-image__btn')).toHaveCount(0);
});

/**
 * @objective Verify the Site Name setting can be changed
 */
test('MM-T1204 Can change Site Name setting', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const siteName = 'New site name';

    // * Verify the label, default value and help text
    await expect(page.getByTestId('TeamSettings.SiteNamelabel')).toHaveText('Site Name:');
    const input = page.getByTestId('TeamSettings.SiteNameinput');
    await expect(input).toHaveValue(originalConfig.TeamSettings.SiteName);
    await expect(page.getByTestId('TeamSettings.SiteNamehelp-text')).toHaveText(
        'Name of service shown in login screens and UI. When not specified, it defaults to "Mattermost".',
    );

    // # Enter a new site name and save
    await input.fill(siteName);
    await saveConsoleSettings(page);

    // * Verify the site name is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.SiteName).toBe(siteName);
});

/**
 * @objective Verify the Site Description setting can be changed
 */
test('MM-T1205 Can change Site Description setting', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const siteDescription = 'New site description';

    // * Verify the label, default value and help text
    await expect(page.getByTestId('TeamSettings.CustomDescriptionTextlabel')).toHaveText('Site Description:');
    const input = page.getByTestId('TeamSettings.CustomDescriptionTextinput');
    await expect(input).toHaveValue(originalConfig.TeamSettings.CustomDescriptionText);
    await expect(page.getByTestId('TeamSettings.CustomDescriptionTexthelp-text')).toHaveText(
        'Displays as a title above the login form. When not specified, the phrase "Log in" is displayed.',
    );

    // # Enter a new site description and save
    await input.fill(siteDescription);
    await saveConsoleSettings(page);

    // * Verify the site description is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.CustomDescriptionText).toBe(siteDescription);
});

/**
 * @objective Verify the Custom Brand Text setting can be changed
 */
test('MM-T1208 Can change Custom Brand Text setting', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient, originalConfig} = await openCustomizationAsAdmin(pw);
    const customBrandText = 'Random brand text';

    // * Verify the label, default value and help text
    await expect(page.getByTestId('TeamSettings.CustomBrandTextlabel')).toHaveText('Custom Brand Text:');
    const input = page.getByTestId('TeamSettings.CustomBrandTextinput');
    await expect(input).toHaveValue(originalConfig.TeamSettings.CustomBrandText);
    await expect(page.getByTestId('TeamSettings.CustomBrandTexthelp-text')).toHaveText(
        'Text that will appear below your custom brand image on your login screen. Supports Markdown-formatted text. Maximum 500 characters allowed.',
    );

    // # Enable custom branding, enter the brand text and save
    await page.getByTestId('TeamSettings.EnableCustomBrandtrue').check({force: true});
    await input.fill(customBrandText);
    await saveConsoleSettings(page);

    // * Verify the custom brand text is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.CustomBrandText).toBe(customBrandText);
});

/**
 * @objective Verify the Enable Custom Branding setting can be turned on and off
 */
test('MM-T1206 Can change Enable Custom Branding setting', {tag: '@system_console'}, async ({pw}) => {
    const {page, adminClient} = await openCustomizationAsAdmin(pw);

    // # Make sure custom branding is off, then reload
    await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});
    await page.reload();

    const setting = page.getByTestId('TeamSettings.EnableCustomBrand');
    await expect(setting).toBeVisible();

    // * Verify the legend and help text
    await expect(setting.locator('legend')).toContainText('Enable Custom Branding:');
    await expect(setting.locator('.help-text')).toHaveText(
        'Enable custom branding to show an image of your choice, uploaded below, and some help text, written below, on the login page.',
    );

    // # Turn custom branding on and save
    await page.getByTestId('TeamSettings.EnableCustomBrandtrue').check();
    await saveConsoleSettings(page);

    // * Verify the value is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.EnableCustomBrand).toBe(true);

    // # Turn custom branding off and save
    await page.getByTestId('TeamSettings.EnableCustomBrandfalse').check();
    await saveConsoleSettings(page);

    // * Verify the value is saved, directly via the REST API
    expect((await adminClient.getConfig()).TeamSettings.EnableCustomBrand).toBe(false);
});
