// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import path from 'node:path';

import type {Locator, Page} from '@playwright/test';

import {expect, patchConfigWithRestore, test} from '@mattermost/playwright-lib';
import type {PlaywrightExtended} from '@mattermost/playwright-lib';

type Setting = {key: string; label: string};

const profileSettings: Setting[] = [
    {key: 'name', label: 'Full Name'},
    {key: 'username', label: 'Username'},
    {key: 'nickname', label: 'Nickname'},
    {key: 'position', label: 'Position'},
    {key: 'email', label: 'Email'},
    {key: 'picture', label: 'Profile Picture'},
];

const securitySettings: Setting[] = [
    {key: 'password', label: 'Password'},
    {key: 'mfa', label: 'Multi-factor Authentication'},
];

// Reply notifications is not rendered while collapsed reply threads are enabled
const notificationSettings: Setting[] = [
    {key: 'desktopAndMobile', label: 'Desktop and mobile notifications'},
    {key: 'desktopNotificationSound', label: 'Desktop notification sounds'},
    {key: 'email', label: 'Email notifications'},
    {key: 'channelMentionAutoFollow', label: 'Auto-follow threads on channel-wide mentions'},
    {key: 'keywordsAndMentions', label: 'Keywords that trigger notifications'},
    {key: 'keywordsAndHighlight', label: 'Keywords that get highlighted (without notifications)'},
];

const displaySettings: Setting[] = [
    {key: 'theme', label: 'Theme'},
    {key: 'clock', label: 'Clock Display'},
    {key: 'name_format', label: 'Teammate Name Display'},
    {key: 'availabilityStatus', label: 'Show online availability on profile images'},
    {key: 'lastactive', label: 'Share last active time'},
    {key: 'timezone', label: 'Timezone'},
    {key: 'linkpreview', label: 'Website Link Previews'},
    {key: 'collapse', label: 'Default Appearance of Image Previews'},
    {key: 'message_display', label: 'Message Display'},
    {key: 'wysiwygEditor', label: 'Rich text editing'},
    {key: 'click_to_reply', label: 'Click to open threads'},
    {key: 'channel_display_mode', label: 'Channel Display'},
    {key: 'collapse_category_with_unreads', label: 'Collapse category with unread channels'},
    {key: 'one_click_reactions_enabled', label: 'Quick reactions on messages'},
    {key: 'renderEmoticonsAsEmoji', label: 'Render emoticons as emojis'},
    {key: 'languages', label: 'Language'},
];

const sidebarSettings: Setting[] = [
    {key: 'showUnreadsCategory', label: 'Group unread channels separately'},
    {key: 'limitVisibleGMsDMs', label: 'Number of direct messages to show'},
];

async function verifySettings(page: Page, container: Locator, settings: Setting[], extraFieldsAllowed = 0) {
    for (const setting of settings) {
        // # Tab past custom profile attribute fields the server may add between the standard ones
        for (let skipped = 0; skipped < extraFieldsAllowed; skipped++) {
            if (await page.locator(`#${setting.key}Edit`).evaluate((el) => el === document.activeElement)) {
                break;
            }
            await page.keyboard.press('Tab');
        }

        // * The focus is on the section's Edit button, which is labelled by the section title
        await expect(page.locator(`#${setting.key}Edit`)).toBeFocused();
        await expect(container.getByText(setting.label, {exact: true}).first()).toBeVisible();
        await page.keyboard.press('Tab');
    }
}

async function setup(pw: PlaywrightExtended) {
    const {adminClient, team, user} = await pw.initSetup();

    // # Enable MFA and disable SAML, restoring the values found afterwards
    const restore = await patchConfigWithRestore(adminClient, {
        ServiceSettings: {EnableMultifactorAuthentication: true},
        SamlSettings: {Enable: false},
    });

    const {channelsPage, page} = await pw.testBrowser.login(user);
    await channelsPage.goto(team.name, 'off-topic');
    await channelsPage.toBeVisible();
    await channelsPage.postMessage('hello');

    return {channelsPage, page, restore};
}

test.describe('Accessibility Support in different sections in Settings and Profile Dialog', () => {
    /**
     * @objective Verify the section tabs in the Profile and Settings modals are labelled and navigable with the arrow keys.
     */
    test('MM-T1465_1 Verify Label & Tab behavior in section links', {tag: ['@accessibility', '@mfa']}, async ({pw}) => {
        const {channelsPage, page, restore} = await setup(pw);

        try {
            // # Open the Profile modal
            const profileModal = await channelsPage.openProfileModal();

            // * Each tab is labelled and arrow keys navigate to the next tab
            await profileModal.container.getByRole('tab', {name: 'profile settings'}).focus();
            for (const label of ['profile settings', 'security']) {
                await expect(page.locator(':focus')).toHaveAttribute('aria-label', label);
                await page.keyboard.press('ArrowDown');
            }
            await profileModal.closeModal();

            // # Open the Settings modal
            const settingsModal = await channelsPage.globalHeader.openSettings();

            // * Each tab is labelled and arrow keys navigate to the next tab
            await settingsModal.notificationsTab.focus();
            await expect(settingsModal.notificationsTab).toBeFocused();
            for (const label of ['notifications', 'display', 'sidebar', 'advanced']) {
                await expect(page.locator(':focus')).toHaveAttribute('aria-label', label);
                await page.keyboard.press('ArrowDown');
            }
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify focus goes to the individual fields in each section of the Profile and Settings modals.
     */
    test(
        'MM-T1465_2 Verify Accessibility Support in each section in Settings and Profile Dialog',
        {tag: ['@accessibility', '@mfa']},
        async ({pw}) => {
            const {channelsPage, page, restore} = await setup(pw);

            try {
                // # Open the Profile modal
                const profileModal = await channelsPage.openProfileModal();
                const profileContainer = profileModal.container;

                // * Focus goes to the individual fields in the Profile section
                await profileContainer.getByRole('tab', {name: 'profile settings'}).click();
                await page.keyboard.press('Tab');
                await verifySettings(page, profileContainer, profileSettings, 3);

                // * Focus goes to the individual fields in the Security section
                await profileContainer.getByRole('tab', {name: 'security'}).click();
                await page.keyboard.press('Tab');
                await verifySettings(page, profileContainer, securitySettings);
                await profileModal.closeModal();

                // # Open the Settings modal
                const settingsModal = await channelsPage.globalHeader.openSettings();
                const settingsContainer = settingsModal.container;

                // * Focus goes to the individual fields in the Notifications section
                await settingsModal.notificationsTab.click();
                await page.keyboard.press('Tab');
                await expect(page.locator(':focus')).toHaveText('Learn more about notifications');
                await page.keyboard.press('Tab');
                await verifySettings(page, settingsContainer, notificationSettings);

                // * Focus goes to the individual fields in the Display section
                await settingsModal.displayTab.click();
                await page.keyboard.press('Tab');
                await verifySettings(page, settingsContainer, displaySettings);

                // * Focus goes to the individual fields in the Sidebar section
                await settingsModal.sidebarTab.click();
                await page.keyboard.press('Tab');
                await verifySettings(page, settingsContainer, sidebarSettings);

                // * Focus goes to the individual fields in the Advanced section
                const isMac = await page.evaluate(() => navigator.platform.toUpperCase().includes('MAC'));
                await settingsModal.advancedTab.click();
                await page.keyboard.press('Tab');
                await verifySettings(page, settingsContainer, [
                    {key: 'advancedCtrlSend', label: `Send Messages on ${isMac ? '⌘+ENTER' : 'CTRL+ENTER'}`},
                    {key: 'formatting', label: 'Enable Post Formatting'},
                    {key: 'joinLeave', label: 'Enable Join/Leave Messages'},
                ]);
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the text inputs in the Profile modal are labelled with their field label.
     */
    test(
        'MM-T1482 Input fields in Settings and Profile should read labels',
        {tag: ['@accessibility', '@mfa']},
        async ({pw}) => {
            const {channelsPage, restore} = await setup(pw);

            try {
                const profileModal = await channelsPage.openProfileModal();

                for (const section of ['name', 'username', 'nickname', 'position', 'email']) {
                    // # Open the section for editing
                    await profileModal.container.locator(`#${section}Edit`).click();

                    // * Each input in the section is labelled with its visible label
                    const groups = profileModal.container.locator('.setting-list-item .form-group');
                    const groupCount = await groups.count();
                    for (let index = 0; index < groupCount; index++) {
                        const group = groups.nth(index);
                        const input = group.locator('input');
                        if ((await input.count()) === 0) {
                            continue;
                        }
                        const label = ((await group.locator('.control-label').textContent()) ?? '').trim();
                        await expect(input.first()).toHaveAttribute('aria-label', label);
                    }
                }
            } finally {
                await restore();
            }
        },
    );

    /**
     * @objective Verify the language dropdown is labelled, opens and closes with the keyboard and announces its options.
     */
    test('MM-T1485 Language dropdown should read labels', {tag: ['@accessibility', '@mfa']}, async ({pw}) => {
        const {channelsPage, page, restore} = await setup(pw);

        try {
            const settingsModal = await channelsPage.globalHeader.openSettings();
            await settingsModal.displayTab.click();
            await settingsModal.container.locator('#languagesEdit').click();

            // * The language combobox is labelled
            const input = settingsModal.container.getByRole('combobox', {
                name: 'Dropdown selector to change the interface language',
            });
            await expect(input).toHaveAttribute('aria-autocomplete', 'list');
            await expect(input).toHaveAttribute('aria-labelledby', 'changeInterfaceLanguageLabel');
            await expect(settingsModal.container.locator('#changeInterfaceLanguageLabel')).toHaveText(
                'Change interface language',
            );

            // # Press Space on the dropdown to expand it
            await input.focus();
            await page.keyboard.press('Space');

            // * The menu is a listbox (rendered in a portal outside the dialog)
            const listBox = page.locator('.react-select__menu-list');
            await expect(listBox).toBeVisible();
            await expect(listBox).toHaveAttribute('role', 'listbox');

            // # Press Escape to collapse it
            await page.keyboard.press('Escape');
            await expect(listBox).toHaveCount(0);

            // # Expand it again and press Down twice
            await input.focus();
            await page.keyboard.press('Space');
            await expect(listBox).toBeVisible();
            await page.keyboard.press('ArrowDown');
            await page.keyboard.press('ArrowDown');

            // * The live region announces the focused option and the keyboard guidance
            const liveRegion = settingsModal.container.locator('#displayLanguage').getByRole('log');
            await expect(liveRegion).toHaveAttribute('aria-live', 'assertive');
            await expect(liveRegion.locator('#aria-focused')).toContainText('option English (Australia) focused');
            await expect(liveRegion.locator('#aria-guidance')).toContainText(
                'Use Up and Down to choose options, press Enter to select the currently focused option, press Escape to exit the menu, press Tab to select the option and exit the menu.',
            );

            // # Press Space to select the focused option
            await page.keyboard.press('Space');

            // * The language is changed and the selection is announced
            await expect(settingsModal.container.locator('#displayLanguage')).toContainText('English (Australia)');
            await expect(liveRegion.locator('#aria-selection')).toContainText('option English (Australia) selected');

            // # Press Down three times, then Up once, and press Space
            for (const key of ['ArrowDown', 'ArrowDown', 'ArrowDown', 'ArrowUp']) {
                await page.keyboard.press(key);
            }
            await expect(liveRegion.locator('#aria-focused')).toContainText('option English (US) focused');
            await page.keyboard.press('Space');

            // * The language is changed back and the selection is announced
            await expect(settingsModal.container.locator('#displayLanguage')).toContainText('English (US)');
            await expect(liveRegion.locator('#aria-selection')).toContainText('option English (US) selected');
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the profile picture controls are labelled and keyboard reachable in order.
     */
    test('MM-T1488 Profile Picture should read labels', {tag: ['@accessibility', '@mfa']}, async ({pw}) => {
        const {channelsPage, page, restore} = await setup(pw);

        try {
            // # Go to Edit Profile picture
            const profileModal = await channelsPage.openProfileModal();
            const container = profileModal.container;
            await container.locator('#pictureEdit').click();

            // * The profile image has an alt text
            await expect(container.locator('.profile-img')).toHaveAttribute('alt', 'profile image');

            // # Remove an existing picture if there is one
            if ((await container.locator('.profile-img__remove').count()) > 0) {
                await profileModal.pictureRemoveButton.click();
                await profileModal.saveButton.click();
                await container.locator('#pictureEdit').click();
            }

            // * The buttons are labelled
            const selectButton = container.getByTestId('inputSettingPictureButton');
            const cancelButton = container.getByTestId('cancelSettingPicture');
            await expect(selectButton).toHaveAttribute('aria-label', 'Select');
            await expect(profileModal.saveButton).toBeDisabled();
            await expect(cancelButton).toHaveAttribute('aria-label', 'Cancel');

            // # Upload a picture and save
            await profileModal.pictureFileInput.setInputFiles(
                path.resolve(__dirname, '../../../asset/mattermost-icon.png'),
            );
            await profileModal.saveButton.click();
            await container.locator('#pictureEdit').click();

            // * The profile image has an alt text and the remove option is labelled
            await expect(container.locator('.profile-img')).toHaveAttribute('alt', 'profile image');
            await expect(profileModal.pictureRemoveButton).toHaveAttribute('aria-label', 'Remove Profile Picture');

            // # Tab through the controls
            await profileModal.pictureRemoveButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');

            // * Focus moves from Remove to Select to Cancel
            await expect(profileModal.pictureRemoveButton).toHaveClass(/a11y--active/);
            await expect(profileModal.pictureRemoveButton).toHaveClass(/a11y--focused/);
            await page.keyboard.press('Tab');
            await expect(selectButton).toHaveClass(/a11y--active/);
            await expect(selectButton).toHaveClass(/a11y--focused/);
            await page.keyboard.press('Tab');
            await expect(cancelButton).toHaveClass(/a11y--active/);
            await expect(cancelButton).toHaveClass(/a11y--focused/);

            // # Remove the profile picture
            await profileModal.pictureRemoveButton.click();

            // * Focus moves from Select to Save to Cancel
            await selectButton.focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            await expect(selectButton).toHaveClass(/a11y--active/);
            await expect(selectButton).toHaveClass(/a11y--focused/);
            await page.keyboard.press('Tab');
            await expect(profileModal.saveButton).toBeFocused();
            await page.keyboard.press('Tab');
            await expect(cancelButton).toHaveClass(/a11y--active/);
            await expect(cancelButton).toHaveClass(/a11y--focused/);
            await profileModal.saveButton.click();
        } finally {
            await restore();
        }
    });

    /**
     * @objective Verify the Security settings controls are labelled and keyboard reachable in order.
     */
    test('MM-T1496 Security Settings screen should read labels', {tag: ['@accessibility', '@mfa']}, async ({pw}) => {
        const {channelsPage, page, restore} = await setup(pw);

        try {
            // # Go to Security Settings
            const profileModal = await channelsPage.openProfileModal();
            const container = profileModal.container;
            await profileModal.securityButton.click();

            // # Open the MFA section and tab from the Password section
            await container.locator('#mfaEdit').click();
            await container.locator('#passwordEdit').focus();
            await page.keyboard.press('Shift+Tab');
            await page.keyboard.press('Tab');
            await page.keyboard.press('Tab');

            // * The MFA Add/Remove button, then Cancel, are focused in order
            const mfaButton = container.locator('.setting-list').getByRole('button', {name: /Add|Remove/i});
            await expect(mfaButton).toHaveClass(/a11y--active/);
            await expect(mfaButton).toHaveClass(/a11y--focused/);
            await page.keyboard.press('Tab');
            await expect(container.locator('#cancelSetting')).toHaveClass(/a11y--active/);
            await expect(container.locator('#cancelSetting')).toHaveClass(/a11y--focused/);

            // * The Sign-In Method section behaves the same if it is available
            const signinEdit = container.locator('#signinEdit');
            if ((await signinEdit.count()) > 0) {
                await signinEdit.click();
                await container.locator('#mfaEdit').focus();
                await page.keyboard.press('Shift+Tab');
                await page.keyboard.press('Tab');
                await page.keyboard.press('Tab');
                const link = container.locator('.setting-list').getByRole('link');
                await expect(link).toHaveClass(/a11y--active/);
                await expect(link).toHaveClass(/a11y--focused/);
                await page.keyboard.press('Tab');
                await expect(container.locator('#cancelSetting')).toHaveClass(/a11y--active/);
                await expect(container.locator('#cancelSetting')).toHaveClass(/a11y--focused/);
            }
        } finally {
            await restore();
        }
    });
});
