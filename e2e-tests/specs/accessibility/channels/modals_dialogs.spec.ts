// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {expect, test} from '@mattermost/playwright-lib';
import type {ChannelsPage} from '@mattermost/playwright-lib';

async function verifyModal(
    accessibility: ChannelsPage['accessibility'],
    openItem: () => Promise<void>,
    name: string | RegExp,
) {
    // # Click the menu item
    await openItem();

    // * The dialog and its heading are exposed with the expected name
    const dialog = accessibility.dialog(name);
    await expect(dialog).toBeVisible();
    const headingName = typeof name === 'string' ? new RegExp(`^${name}$`, 'i') : name;
    await expect(accessibility.dialogHeading(dialog, headingName)).toBeVisible();

    // # Close the dialog
    await accessibility.dialogCloseButton(dialog).click();
    await expect(dialog).not.toBeVisible();
}

/**
 * @objective Verify accessibility support (menu, dialog role/name and heading) in different modals and dialogs.
 */
test(
    'MM-T1454 Accessibility Support in Different Modals and Dialog screen',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, team} = await pw.initSetup();
        const {channelsPage} = await pw.testBrowser.login(adminUser!);
        await channelsPage.goto(team.name, 'town-square');
        await channelsPage.toBeVisible();

        // * Verify the accessibility support in the Profile dialog
        const userMenu = await channelsPage.openUserAccountMenu();
        await expect(channelsPage.accessibility.firstMenu).toBeVisible();
        await verifyModal(channelsPage.accessibility, () => userMenu.profile.click(), 'Profile');

        // * Verify the accessibility support in the Team Settings dialog
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await expect(channelsPage.accessibility.firstMenu).toBeVisible();
        await verifyModal(
            channelsPage.accessibility,
            () => channelsPage.teamMenu.teamSettings.click(),
            'Team settings',
        );

        // * Verify the accessibility support in the Manage Members dialog
        await channelsPage.sidebarLeft.teamMenuButton.click();
        await expect(channelsPage.accessibility.firstMenu).toBeVisible();
        await verifyModal(
            channelsPage.accessibility,
            () => channelsPage.teamMenu.manageMembers.click(),
            `${team.display_name} Members`,
        );

        // * Verify the accessibility support in the Edit Header dialog of a channel, opened with the /header command
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();
        await verifyModal(
            channelsPage.accessibility,
            () => channelsPage.postMessage('/header'),
            'Edit Header for Off-Topic',
        );

        // * Verify the accessibility support in the Channel Settings dialog, which now hosts rename and purpose editing
        await channelsPage.sidebarLeft.teamMenuButton.focus();
        const settingsMenu = await channelsPage.openChannelMenu();
        await expect(channelsPage.accessibility.firstMenu).toBeVisible();
        await verifyModal(channelsPage.accessibility, () => settingsMenu.channelSettings.click(), /Channel Settings/);
    },
);

/**
 * @objective Verify accessibility support (focus order and accessible names) in the channel Members right-hand panel, which replaced the Manage Channel Members dialog.
 */
test(
    'MM-T1487 Accessibility Support in Manage Channel Members Dialog screen',
    {tag: ['@accessibility', '@guest_accounts']},
    async ({pw}) => {
        await pw.ensureLicense();
        await pw.skipIfNoLicense();

        const {adminUser, team, user} = await pw.initSetup({
            userOptions: {prefix: 'user000a', disableTutorial: true, disableOnboarding: true},
        });
        const {channelsPage, page} = await pw.testBrowser.login(adminUser!);
        await channelsPage.goto(team.name, 'off-topic');
        await channelsPage.toBeVisible();

        // # Open the Channel Members panel from the channel menu
        const channelMenu = await channelsPage.openChannelMenu();
        await channelMenu.members.click();

        // * The panel is exposed with its title and the members count
        const accessibility = channelsPage.accessibility;
        await expect(accessibility.rhsPanelTitle).toBeVisible();
        await expect(accessibility.rhsPanelMemberCount).toBeVisible();

        // * Both channel members are listed with their avatar and username
        const adminRow = channelsPage.sidebarRight.memberLine(adminUser!.id);
        const userRow = channelsPage.sidebarRight.memberLine(user.id);
        await expect(adminRow).toContainText(adminUser!.username);
        await expect(userRow).toContainText(user.username);

        // * The members search only appears once the channel has 20 or more members
        await expect(accessibility.rhsPanelMemberSearch).toHaveCount(0);

        // # Focus the first button of the panel and tab forward
        const firstButton = accessibility.rhsPanelFirstButton;
        await firstButton.focus();
        await expect(firstButton).toBeFocused();
        await page.keyboard.press('Tab');

        // * Focus stays inside the panel and lands on an interactive element
        await expect(accessibility.rhsPanelFocusedElement).toHaveCount(1);
    },
);
