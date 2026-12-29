// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {
    assetPath,
    expect,
    getAdminClient,
    getFileFromAsset,
    test,
    restoreConfigSectionsAfterEach,
} from '@mattermost/playwright-lib';

import {gotoCustomization, saveConsoleSettings} from './customization_helpers';

const BRAND_IMAGE = 'mattermost-icon_128x128.png';

restoreConfigSectionsAfterEach(['TeamSettings', 'ServiceSettings']);

// The server answers 404 when no brand image exists; that is the state these specs want, so only that case is ignored
async function deleteBrandImageIfPresent(client: {deleteBrandImage: () => Promise<unknown>}) {
    try {
        await client.deleteBrandImage();
    } catch (error) {
        if (!/not found/i.test(String((error as Error).message))) {
            throw error;
        }
    }
}

test.afterEach(async () => {
    // Specs here upload and remove the brand image; leave the server without one
    const {adminClient} = await getAdminClient();
    await deleteBrandImageIfPresent(adminClient);
});

/**
 * @objective Verify the site name and description can be changed with Custom Branding set to false
 */
test(
    'MM-T1024 - Can change name and desc with Custom Branding set to false',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        // # Make sure custom branding is off
        await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // * Verify the Site Name setting is visible
        await expect(page.getByTestId('TeamSettings.SiteNamelabel')).toHaveText('Site Name:');

        // # Update both the Site Name and Description
        const siteName = 'Mattermost_Text';
        const siteDescription = 'This is a testing Mattermost site';
        await page.getByTestId('TeamSettings.SiteNameinput').fill(siteName);
        await page.getByTestId('TeamSettings.CustomDescriptionTextinput').fill(siteDescription);

        // # Save and log out
        await saveConsoleSettings(page);
        await systemConsolePage.logOut();

        // * Verify the login screen shows the updated name and description
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logo).toHaveText(siteName);
        await expect(systemConsolePage.loginPage.bodyCard.getByText(siteDescription, {exact: true})).toBeVisible();
    },
);

/**
 * @objective Verify the Product menu About item and the About modal show the custom site name
 */
test(
    'MM-T1025 - Site Name - Product Menu > About and About Modal show custom name',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser} = await pw.initSetup();
        const {page, channelsPage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // * Verify the Site Name setting is visible
        await expect(page.getByTestId('TeamSettings.SiteNamelabel')).toHaveText('Site Name:');

        // # Update the Site Name and save
        const siteName = "A team's instance";
        await page.getByTestId('TeamSettings.SiteNameinput').fill(siteName);
        await saveConsoleSettings(page);

        // # Exit the System Console and open About from the product menu
        await channelsPage.goto();
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.openSwitchProductMenu();

        // * Verify the menu item and the About modal use the new site name
        await expect(channelsPage.page.getByRole('menuitem', {name: `About ${siteName}`})).toBeVisible();
        await channelsPage.switchProductMenu.openAbout();
        await expect(channelsPage.page.getByRole('dialog', {name: `About ${siteName}`})).toBeVisible();
    },
);

/**
 * @objective Verify the Site Name field accepts at most 30 characters
 */
test(
    'MM-T1026 - Custom Branding - Name character limit',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // * Verify the Site Name setting is visible
        await expect(page.getByTestId('TeamSettings.SiteNamelabel')).toHaveText('Site Name:');

        // # Type the maximum number of characters (30) and then some more
        const siteName = 'Mattermost'.repeat(3);
        const input = page.getByTestId('TeamSettings.SiteNameinput');
        await input.clear();
        await input.pressSequentially(siteName + 'something else');

        // * Verify the input did not accept more characters than the limit
        await expect(input).toHaveValue(siteName);

        // # Save
        await saveConsoleSettings(page);

        // * Verify the value was saved without the extra characters
        const config = await adminClient.getConfig();
        expect(config.TeamSettings.SiteName).toBe(siteName);
    },
);

/**
 * @objective Verify the login page has no brand image when custom branding is enabled without an uploaded image
 */
test(
    'MM-T1027 - Custom branding is enabled but no image has been uploaded',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        // # Make sure there is no brand image
        await deleteBrandImageIfPresent(adminClient);

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // # Enable custom branding and save
        await page.getByTestId('TeamSettings.EnableCustomBrandtrue').check();
        await saveConsoleSettings(page);

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the login page has no brand image
        await expect(page).toHaveURL(/\/login/);
        await expect(page.locator('.login-body-custom-branding-image')).toHaveCount(0);
    },
);

/**
 * @objective Verify an uploaded brand image and custom brand text appear on the login page
 */
test(
    'MM-T1028 - Custom brand image and text - true, and uploaded / updated',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        // # Make sure custom branding is off and there is no brand image
        await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: false}});
        await deleteBrandImageIfPresent(adminClient);

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // # Enable custom branding and upload an image
        await page.getByTestId('TeamSettings.EnableCustomBrandtrue').check();
        await page.getByTestId('CustomBrandImage').locator('input').setInputFiles(path.join(assetPath, BRAND_IMAGE));

        // * Verify the custom brand text setting is visible
        await expect(page.getByTestId('TeamSettings.CustomBrandTextlabel')).toHaveText('Custom Brand Text:');

        // # Update the custom brand text and save
        const customBrandText = 'This is a custom brand text';
        await page.getByTestId('TeamSettings.CustomBrandTextinput').fill(customBrandText);
        await saveConsoleSettings(page);

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the image and the custom brand text are shown
        await expect(page).toHaveURL(/\/login/);
        await expect(page.locator('.login-body-custom-branding-image')).toBeVisible();
        await expect(page.locator('.login-body-custom-branding-markdown').first().locator('p')).toHaveText(
            customBrandText,
        );
    },
);

/**
 * @objective Verify custom brand text on the login page renders markdown and emoji
 */
test(
    'MM-T1029 - Custom branding text can render markdown text',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();
        const emojiName = `emoji${(await pw.random.id()).toLowerCase()}`.slice(0, 20);

        // # Enable custom emoji and create one
        await adminClient.patchConfig({
            ServiceSettings: {EnableCustomEmoji: true},
            TeamSettings: {EnableCustomBrand: true},
        });
        await adminClient.createCustomEmoji({name: emojiName, creator_id: adminUser.id}, getFileFromAsset(BRAND_IMAGE));

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // # Update the custom brand text with markdown and emoji
        const customBrandText = `\u200b\u200b\u200b\u200b:${emojiName}:
:smile:

- This is a bullet point
- This is another bullet point

**This has been bolded**
~~This has been strikethrough~~
*This has been italicized*
[This is a link to mattermost.com](https://mattermost.com)
\`This is inline code\``;
        await page.getByTestId('TeamSettings.CustomBrandTextinput').fill(customBrandText);
        await saveConsoleSettings(page);

        // # Log out
        await systemConsolePage.logOut();
        await expect(page).toHaveURL(/\/login/);

        const brandText = page.locator('.login-body-custom-branding-markdown').first();
        await expect(brandText).toBeVisible();

        // * Verify the default emoji is rendered
        await expect(brandText.locator('span.emoticon')).toHaveAttribute('aria-label', ':smile:');

        // * Verify the list and its two bullets are rendered
        const list = brandText.getByRole('list');
        await expect(list).toBeVisible();
        await expect(list.getByRole('listitem')).toHaveText(['This is a bullet point', 'This is another bullet point']);

        // * Verify bold, strikethrough, italic, link and inline code are rendered
        const paragraph = brandText.locator('ul + p');
        await expect(paragraph.locator('strong')).toHaveText('This has been bolded');
        await expect(paragraph.locator('del')).toHaveText('This has been strikethrough');
        await expect(paragraph.locator('em')).toHaveText('This has been italicized');
        const link = paragraph.getByRole('link', {name: 'This is a link to mattermost.com'});
        await expect(link).toHaveAttribute('href', 'https://mattermost.com');
        await expect(paragraph.locator('.codespan__pre-wrap')).toHaveText('This is inline code');
    },
);

/**
 * @objective Verify removing custom branding restores the default site name, description, brand image and text
 */
test(
    'MM-T1030 - Custom branding removed - Default site name and description, and brand image and text - false',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        // # Make sure custom branding is on and a brand image exists
        await adminClient.patchConfig({TeamSettings: {EnableCustomBrand: true, CustomBrandText: 'Some text'}});
        await adminClient.uploadBrandImage(getFileFromAsset(BRAND_IMAGE));

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // * Verify the Site Name setting is visible
        await expect(page.getByTestId('TeamSettings.SiteNamelabel')).toHaveText('Site Name:');

        // # Reset the Site Name and clear the Description
        await page.getByTestId('TeamSettings.SiteNameinput').fill('Mattermost');
        await page.getByTestId('TeamSettings.CustomDescriptionTextinput').clear();

        // # Remove the brand image and turn custom branding off
        await page.locator('button.remove-image__btn').click();
        await page.getByTestId('TeamSettings.EnableCustomBrandfalse').check();
        await saveConsoleSettings(page);

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the login page shows the default logo and description and no custom branding
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logo.locator('svg')).toBeVisible();
        await expect(systemConsolePage.loginPage.subtitle).toBeVisible();
        await expect(page.locator('.login-body-custom-branding-image')).toHaveCount(0);
        await expect(page.locator('.login-body-custom-branding-markdown')).toHaveCount(0);
    },
);

/**
 * @objective Verify the Site Name help text matches the text field behavior for custom and empty values
 */
test(
    'MM-T1282 - Site Name help text matches text field behavior',
    {tag: ['@system_console', '@customization']},
    async ({pw}) => {
        const {adminUser, adminClient} = await pw.initSetup();

        // # Start with an empty Site Name
        await adminClient.patchConfig({TeamSettings: {SiteName: ''}});

        const {page, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await gotoCustomization(page);

        // * Verify the Site Name shows its default, which the server applies when the name is empty
        const siteNameInput = page.getByTestId('TeamSettings.SiteNameinput');
        await expect(siteNameInput).toHaveValue('Mattermost');

        // # Configure a custom Site Name, save and log out
        const siteName = 'MM-T1282';
        await siteNameInput.fill(siteName);
        await saveConsoleSettings(page);
        await systemConsolePage.logOut();

        // * Verify the custom Site Name is shown on the login page
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logo).toHaveText(siteName);

        // # Log back in as an administrator and open Customization
        const second = await pw.testBrowser.login(adminUser);
        await gotoCustomization(second.page);

        // * Verify the About modal renders the custom Site Name
        await second.systemConsolePage.sidebar.header.openAbout();
        await expect(second.page.getByRole('dialog', {name: `About ${siteName}`})).toBeVisible();
        await second.page
            .getByRole('dialog', {name: `About ${siteName}`})
            .getByRole('button', {name: 'Close'})
            .click();

        // # Empty the Site Name, save and log out
        await second.page.getByTestId('TeamSettings.SiteNameinput').clear();
        await saveConsoleSettings(second.page);
        await second.systemConsolePage.logOut();

        // * Verify the default logo is shown on the login page
        await expect(second.page).toHaveURL(/\/login/);
        await expect(second.systemConsolePage.loginPage.header.logo.locator('svg')).toBeVisible();

        // # Log back in as an administrator and open Customization
        const third = await pw.testBrowser.login(adminUser);
        await gotoCustomization(third.page);

        // * Verify the About modal renders the default Site Name
        await third.systemConsolePage.sidebar.header.openAbout();
        await expect(third.page.getByRole('dialog', {name: 'About Mattermost'})).toBeVisible();
        expect((await adminClient.getConfig()).TeamSettings.SiteName).toBe('Mattermost');
    },
);
