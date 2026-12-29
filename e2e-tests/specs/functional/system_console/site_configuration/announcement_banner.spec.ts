// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test, restoreConfigSectionsAfterEach} from '@mattermost/playwright-lib';

restoreConfigSectionsAfterEach(['AnnouncementSettings']);

/**
 * @objective Verify a dismissible announcement banner with long text is truncated, shows the full text in a tooltip on
 * hover, and can be dismissed
 */
test(
    'MM-T1128 Announcement Banner - Dismissible banner shows long text truncated',
    {tag: ['@system_console', '@announcement_banner']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const bannerEmbedLink = 'http://example.com';
        const bannerEndLink = 'http://example.com/the_end';
        const bannerText = `Here's an announcement! It has a link: ${bannerEmbedLink}. It's a really long announcement, because we have a lot to say. Be sure to read it all, click the link, then dismiss the banner, and then you can go on to the next test, which will have a shorter announcement. Thank you for reading [to the end](${bannerEndLink}) and have a nice day!`;
        const bannerBgColor = '#4378da';
        const bannerTextColor = '#ffffff';

        const {adminUser} = await pw.initSetup();
        const {page} = await pw.testBrowser.login(adminUser);

        // # Go to the announcement banner config page of the System Console
        await page.goto('/admin_console/site_config/announcement_banner');

        // # Enable the banner
        await page.getByTestId('AnnouncementSettings.EnableBannertrue').check();

        // # Enter the long banner text
        await page.getByTestId('AnnouncementSettings.BannerText').getByRole('textbox').fill(bannerText);

        // # Change the banner background and text colors, typing them since the color input ignores a filled value
        for (const [setting, color] of [
            ['AnnouncementSettings.BannerColor', bannerBgColor],
            ['AnnouncementSettings.BannerTextColor', bannerTextColor],
        ]) {
            const colorInput = page.getByTestId(setting).getByRole('textbox');
            await colorInput.click();
            await colorInput.clear();
            await colorInput.pressSequentially(color);
            await expect(colorInput).toHaveValue(color);
        }

        // # Allow banner dismissal
        await page.getByTestId('AnnouncementSettings.AllowBannerDismissaltrue').check();

        // # Save
        await page.getByTestId('saveSetting').click();

        // * Verify the banner overflow is hidden, its colors match the configuration, and the URL renders as a link
        const banner = page.locator('.announcement-bar');
        await expect(banner).toBeVisible();
        await expect(banner).toHaveCSS('overflow', 'hidden');
        await expect(banner).toHaveCSS('background-color', 'rgb(67, 120, 218)');
        await expect(banner).toHaveCSS('color', 'rgb(255, 255, 255)');
        await expect(banner.getByRole('link', {name: bannerEmbedLink, exact: true})).toHaveAttribute(
            'href',
            bannerEmbedLink,
        );

        // * Verify only the first part of the banner text is visible: the first link is, the second is not
        const bannerLead = banner.getByText(/Here's an announcement! It has a link: /);
        await expect(bannerLead.locator(`a[href="${bannerEmbedLink}"]`)).toBeVisible();
        await expect(bannerLead.locator(`a[href="${bannerEndLink}"]`)).not.toBeInViewport();

        // # Go back to Channels
        await page.locator('a.backstage-navbar__back').click();

        // # Hover over the banner
        await banner.hover();

        // * Verify the tooltip shows the complete banner text
        const tooltip = page.locator('.announcementBarTooltip');
        await expect(tooltip).toBeVisible();
        await expect(tooltip.getByText(/Here's an announcement! It has a link: /)).toBeVisible();
        await expect(
            tooltip.getByText(
                /\. It's a really long announcement, because we have a lot to say\. Be sure to read it all, click the link, then dismiss the banner, and then you can go on to the next test, which will have a shorter announcement\. Thank you for reading/,
            ),
        ).toBeVisible();
        await expect(tooltip.getByRole('link', {name: 'to the end'})).toHaveAttribute('href', bannerEndLink);
        await expect(tooltip).toContainText('and have a nice day!');

        // # Move the mouse out of the banner area
        await page.mouse.move(0, 400);

        // * Verify the tooltip is gone
        await expect(tooltip).toHaveCount(0);

        // # Close the banner
        await page.locator('.announcement-bar__close').click();

        // * Verify the banner is closed
        await expect(banner).toHaveCount(0);
    },
);
