// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import {
    AboutBuildModal,
    assetPath,
    expect,
    getAdminClient,
    getFileFromAsset,
    test,
    restoreConfigSectionsAfterEach,
} from '@mattermost/playwright-lib';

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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // * Verify the Site Name setting is visible
        await expect(customization.siteNameLabel).toHaveText('Site Name:');

        // # Update both the Site Name and Description
        const siteName = 'Mattermost_Text';
        const siteDescription = 'This is a testing Mattermost site';
        await customization.siteNameInput.fill(siteName);
        await customization.siteDescriptionInput.fill(siteDescription);

        // # Save and log out
        await systemConsolePage.saveSettings();
        await systemConsolePage.logOut();

        // * Verify the login screen shows the updated name and description
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logo).toHaveText(siteName);
        await expect(systemConsolePage.loginPage.bodyCardText(siteDescription)).toBeVisible();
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
        const {page, channelsPage, systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // * Verify the Site Name setting is visible
        await expect(customization.siteNameLabel).toHaveText('Site Name:');

        // # Update the Site Name and save
        const siteName = "A team's instance";
        await customization.siteNameInput.fill(siteName);
        await systemConsolePage.saveSettings();

        // # Exit the System Console and open About from the product menu
        await channelsPage.goto();
        await channelsPage.toBeVisible();
        await channelsPage.globalHeader.openSwitchProductMenu();

        // * Verify the menu item and the About modal use the new site name
        await expect(channelsPage.switchProductMenu.aboutMenuItemFor(siteName)).toBeVisible();
        await channelsPage.switchProductMenu.openAbout();
        await expect(AboutBuildModal.forSiteName(page, siteName).container).toBeVisible();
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
        const {systemConsolePage} = await pw.testBrowser.login(adminUser);
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // * Verify the Site Name setting is visible
        await expect(customization.siteNameLabel).toHaveText('Site Name:');

        // # Type the maximum number of characters (30) and then some more
        const siteName = 'Mattermost'.repeat(3);
        const input = customization.siteNameInput;
        await input.clear();
        await input.pressSequentially(siteName + 'something else');

        // * Verify the input did not accept more characters than the limit
        await expect(input).toHaveValue(siteName);

        // # Save
        await systemConsolePage.saveSettings();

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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // # Enable custom branding and save
        await customization.enableCustomBrandTrue.check();
        await systemConsolePage.saveSettings();

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the login page has no brand image
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.brandImage).toHaveCount(0);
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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // # Enable custom branding and upload an image
        await customization.enableCustomBrandTrue.check();
        await customization.uploadBrandImage(path.join(assetPath, BRAND_IMAGE));

        // * Verify the custom brand text setting is visible
        await expect(customization.customBrandTextLabel).toHaveText('Custom Brand Text:');

        // # Update the custom brand text and save
        const customBrandText = 'This is a custom brand text';
        await customization.customBrandTextInput.fill(customBrandText);
        await systemConsolePage.saveSettings();

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the image and the custom brand text are shown
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.brandImage).toBeVisible();
        await expect(systemConsolePage.loginPage.brandText.paragraphs).toHaveText(customBrandText);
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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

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
        await customization.customBrandTextInput.fill(customBrandText);
        await systemConsolePage.saveSettings();

        // # Log out
        await systemConsolePage.logOut();
        await expect(page).toHaveURL(/\/login/);

        const brandText = systemConsolePage.loginPage.brandText;
        await expect(brandText.container).toBeVisible();

        // * Verify the default emoji is rendered
        await expect(brandText.emoji).toHaveAttribute('aria-label', ':smile:');

        // * Verify the list and its two bullets are rendered
        await expect(brandText.list).toBeVisible();
        await expect(brandText.listItems).toHaveText(['This is a bullet point', 'This is another bullet point']);

        // * Verify bold, strikethrough, italic, link and inline code are rendered
        await expect(brandText.bold).toHaveText('This has been bolded');
        await expect(brandText.strikethrough).toHaveText('This has been strikethrough');
        await expect(brandText.italic).toHaveText('This has been italicized');
        await expect(brandText.link('This is a link to mattermost.com')).toHaveAttribute(
            'href',
            'https://mattermost.com',
        );
        await expect(brandText.inlineCode).toHaveText('This is inline code');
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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // * Verify the Site Name setting is visible
        await expect(customization.siteNameLabel).toHaveText('Site Name:');

        // # Reset the Site Name and clear the Description
        await customization.siteNameInput.fill('Mattermost');
        await customization.siteDescriptionInput.clear();

        // # Remove the brand image and turn custom branding off
        await customization.removeBrandImageButton.click();
        await customization.enableCustomBrandFalse.check();
        await systemConsolePage.saveSettings();

        // # Log out
        await systemConsolePage.logOut();

        // * Verify the login page shows the default logo and description and no custom branding
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logoIcon).toBeVisible();
        await expect(systemConsolePage.loginPage.subtitle).toBeVisible();
        await expect(systemConsolePage.loginPage.brandImage).toHaveCount(0);
        await expect(systemConsolePage.loginPage.brandMarkdown).toHaveCount(0);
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
        await systemConsolePage.gotoCustomization();
        const customization = systemConsolePage.customization;

        // * Verify the Site Name shows its default, which the server applies when the name is empty
        const siteNameInput = customization.siteNameInput;
        await expect(siteNameInput).toHaveValue('Mattermost');

        // # Configure a custom Site Name, save and log out
        const siteName = 'MM-T1282';
        await siteNameInput.fill(siteName);
        await systemConsolePage.saveSettings();
        await systemConsolePage.logOut();

        // * Verify the custom Site Name is shown on the login page
        await expect(page).toHaveURL(/\/login/);
        await expect(systemConsolePage.loginPage.header.logo).toHaveText(siteName);

        // # Log back in as an administrator and open Customization
        const second = await pw.testBrowser.login(adminUser);
        await second.systemConsolePage.gotoCustomization();

        // * Verify the About modal renders the custom Site Name
        await second.systemConsolePage.sidebar.header.openAbout();
        const aboutModal = AboutBuildModal.forSiteName(second.page, siteName);
        await expect(aboutModal.container).toBeVisible();
        await aboutModal.closeButton.click();

        // # Empty the Site Name, save and log out
        await second.systemConsolePage.customization.siteNameInput.clear();
        await second.systemConsolePage.saveSettings();
        await second.systemConsolePage.logOut();

        // * Verify the default logo is shown on the login page
        await expect(second.page).toHaveURL(/\/login/);
        await expect(second.systemConsolePage.loginPage.header.logoIcon).toBeVisible();

        // # Log back in as an administrator and open Customization
        const third = await pw.testBrowser.login(adminUser);
        await third.systemConsolePage.gotoCustomization();

        // * Verify the About modal renders the default Site Name
        await third.systemConsolePage.sidebar.header.openAbout();
        await expect(AboutBuildModal.forSiteName(third.page, 'Mattermost').container).toBeVisible();
        expect((await adminClient.getConfig()).TeamSettings.SiteName).toBe('Mattermost');
    },
);
