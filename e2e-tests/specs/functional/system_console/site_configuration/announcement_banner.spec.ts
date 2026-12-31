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
        const {systemConsolePage, channelsPage} = await pw.testBrowser.login(adminUser);
        const settings = systemConsolePage.announcementBanner;
        const banner = channelsPage.announcement;

        // # Go to the announcement banner config page of the System Console
        await systemConsolePage.gotoAnnouncementBanner();

        // # Enable the banner
        await settings.enableBannerTrue.check();

        // # Enter the long banner text
        await settings.bannerTextInput.fill(bannerText);

        // # Change the banner background and text colors, typing them since the color input ignores a filled value
        for (const [colorInput, color] of [
            [settings.bannerColorInput, bannerBgColor],
            [settings.bannerTextColorInput, bannerTextColor],
        ] as const) {
            await settings.typeColor(colorInput, color);
            await expect(colorInput).toHaveValue(color);
        }

        // # Allow banner dismissal
        await settings.allowBannerDismissalTrue.check();

        // # Save
        await systemConsolePage.saveButton.click();

        // * Verify the banner overflow is hidden, its colors match the configuration, and the URL renders as a link
        await expect(banner.container).toBeVisible();
        await expect(banner.container).toHaveCSS('overflow', 'hidden');
        await expect(banner.container).toHaveCSS('background-color', 'rgb(67, 120, 218)');
        await expect(banner.container).toHaveCSS('color', 'rgb(255, 255, 255)');
        await expect(banner.link(bannerEmbedLink)).toHaveAttribute('href', bannerEmbedLink);

        // * Verify only the first part of the banner text is visible: the first link is, the second is not
        const bannerLead = /Here's an announcement! It has a link: /;
        await expect(banner.anchorInText(bannerLead, bannerEmbedLink)).toBeVisible();
        await expect(banner.anchorInText(bannerLead, bannerEndLink)).not.toBeInViewport();

        // # Go back to Channels
        await systemConsolePage.navbar.clickBack();

        // # Hover over the banner
        await banner.hover();

        // * Verify the tooltip shows the complete banner text
        await expect(banner.tooltip).toBeVisible();
        await expect(banner.tooltipText(/Here's an announcement! It has a link: /)).toBeVisible();
        await expect(
            banner.tooltipText(
                /\. It's a really long announcement, because we have a lot to say\. Be sure to read it all, click the link, then dismiss the banner, and then you can go on to the next test, which will have a shorter announcement\. Thank you for reading/,
            ),
        ).toBeVisible();
        await expect(banner.tooltipLink('to the end')).toHaveAttribute('href', bannerEndLink);
        await expect(banner.tooltip).toContainText('and have a nice day!');

        // # Move the mouse out of the banner area
        await banner.moveMouseAway();

        // * Verify the tooltip is gone
        await expect(banner.tooltip).toHaveCount(0);

        // # Close the banner
        await banner.close();

        // * Verify the banner is closed
        await expect(banner.container).toHaveCount(0);
    },
);
