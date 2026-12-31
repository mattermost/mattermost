// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export type DisplaySettingsSection =
    | 'theme'
    | 'clockDisplay'
    | 'teammateNameDisplay'
    | 'availabilityStatusOnPosts'
    | 'lastActiveTime'
    | 'timezone'
    | 'showLinkPreviews'
    | 'collapseImagePreviews'
    | 'messageDisplay'
    | 'wysiwygEditor'
    | 'clickToReply'
    | 'channelDisplayMode'
    | 'collapseCategoryWithUnreads'
    | 'oneClickReactions'
    | 'emojiPicker'
    | 'language';

const sectionTitles: Record<DisplaySettingsSection, string> = {
    theme: 'Theme',
    clockDisplay: 'Clock Display',
    teammateNameDisplay: 'Teammate Name Display',
    availabilityStatusOnPosts: 'Show online availability on profile images',
    lastActiveTime: 'Share last active time',
    timezone: 'Timezone',
    showLinkPreviews: 'Website Link Previews',
    collapseImagePreviews: 'Default Appearance of Image Previews',
    messageDisplay: 'Message Display',
    wysiwygEditor: 'Rich text editing',
    clickToReply: 'Click to open threads',
    channelDisplayMode: 'Channel Display',
    collapseCategoryWithUnreads: 'Collapse category with unread channels',
    oneClickReactions: 'Quick reactions on messages',
    emojiPicker: 'Render emoticons as emojis',
    language: 'Language',
};

export default class DisplaySettings {
    readonly container: Locator;

    readonly title;
    public id = '#displaySettings';
    public expandedSectionId = '.section-max';
    readonly expandedSection;

    readonly themeEditButton;
    readonly clockDisplayEditButton;
    readonly teammateNameDisplayEditButton;
    readonly availabilityStatusOnPostsEditButton;
    readonly lastActiveTimeEditButton;
    readonly timezoneEditButton;
    readonly showLinkPreviewsEditButton;
    readonly collapseImagePreviewsEditButton;
    readonly messageDisplayEditButton;
    readonly wysiwygEditorEditButton;
    readonly clickToReplyEditButton;
    readonly channelDisplayModeEditButton;
    readonly collapseCategoryWithUnreadsEditButton;
    readonly oneClickReactionsEditButton;
    readonly emojiPickerEditButton;
    readonly languageEditButton;
    readonly languageCombobox;
    readonly languageLabel;
    readonly languageValue;
    readonly languageLiveRegion;
    readonly languageFocusedAnnouncement;
    readonly languageGuidanceAnnouncement;
    readonly languageSelectionAnnouncement;
    readonly languageMenuList;

    readonly saveButton;
    readonly cancelButton;
    readonly syncWithOsCheckbox;
    readonly customThemeRadio;
    readonly premadeThemesRadio;
    readonly automaticTimezoneCheckbox;
    readonly timezoneSelect;
    readonly centerChannelStylesAccordion;
    readonly codeThemeSelect;
    readonly colorPopover;
    readonly themePasteBox;
    readonly teammateNameDisplayDescription;
    readonly extraInfo;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByRole('heading', {name: 'Display Settings', exact: true});
        this.expandedSection = container.locator('section');

        // Edit buttons for each setting section - IDs are {section}Edit pattern from webapp
        this.themeEditButton = container.locator('#themeEdit');
        this.clockDisplayEditButton = container.locator('#clockEdit');
        this.teammateNameDisplayEditButton = container.locator('#name_formatEdit');
        this.availabilityStatusOnPostsEditButton = container.locator('#availabilityStatusEdit');
        this.lastActiveTimeEditButton = container.locator('#lastactiveEdit');
        this.timezoneEditButton = container.locator('#timezoneEdit');
        this.showLinkPreviewsEditButton = container.locator('#linkpreviewEdit');
        this.collapseImagePreviewsEditButton = container.locator('#collapseEdit');
        this.messageDisplayEditButton = container.locator('#message_displayEdit');
        this.wysiwygEditorEditButton = container.locator('#wysiwygEditorEdit');
        this.clickToReplyEditButton = container.locator('#click_to_replyEdit');
        this.channelDisplayModeEditButton = container.locator('#channel_display_modeEdit');
        this.collapseCategoryWithUnreadsEditButton = container.locator('#collapse_category_with_unreadsEdit');
        this.oneClickReactionsEditButton = container.locator('#one_click_reactions_enabledEdit');
        this.emojiPickerEditButton = container.locator('#renderEmoticonsAsEmojiEdit');
        this.languageEditButton = container.locator('#languagesEdit');
        this.languageCombobox = container.getByRole('combobox', {
            name: 'Dropdown selector to change the interface language',
        });
        this.languageLabel = container.locator('#changeInterfaceLanguageLabel');
        this.languageValue = container.locator('#displayLanguage');
        this.languageLiveRegion = this.languageValue.getByRole('log');
        this.languageFocusedAnnouncement = this.languageLiveRegion.locator('#aria-focused');
        this.languageGuidanceAnnouncement = this.languageLiveRegion.locator('#aria-guidance');
        this.languageSelectionAnnouncement = this.languageLiveRegion.locator('#aria-selection');
        // The menu is rendered in a portal outside the dialog
        this.languageMenuList = container.page().locator('.react-select__menu-list');

        this.saveButton = container.getByRole('button', {name: 'Save', exact: true});
        this.cancelButton = container.getByRole('button', {name: 'Cancel', exact: true});
        this.syncWithOsCheckbox = container.getByRole('checkbox', {name: 'Sync with OS appearance'});
        this.customThemeRadio = container.getByRole('radio', {name: /custom theme/i});
        this.premadeThemesRadio = container.getByRole('radio', {name: /premade themes/i});
        this.automaticTimezoneCheckbox = container.locator('#automaticTimezoneInput');
        this.timezoneSelect = container.getByRole('combobox', {name: 'Timezone'});
        this.centerChannelStylesAccordion = container.locator('#centerChannelStylesAccordion');
        this.codeThemeSelect = container.locator('#codeThemeSelect');
        this.colorPopover = container.getByTestId('color-popover');
        this.themePasteBox = container.locator('#pasteBox');
        this.teammateNameDisplayDescription = container.locator('#name_formatDesc');
        // The note shown instead of the edit controls when a setting is locked by the System Administrator
        this.extraInfo = container.locator('#extraInfo');
    }

    /** A radio option of the open section by its exact name, e.g. 'On' or 'Off'. */
    exactRadio(name: string) {
        return this.container.getByRole('radio', {name, exact: true});
    }

    /** A radio option of the open section by its name. */
    radio(name: string | RegExp) {
        return this.container.getByRole('radio', {name});
    }

    /** A checkbox of the open section by its name. */
    checkbox(name: string | RegExp) {
        return this.container.getByRole('checkbox', {name});
    }

    /** An exact text match in the tab, e.g. an option label of an open section. */
    text(text: string) {
        return this.container.getByText(text, {exact: true});
    }

    /** The collapsed title of a section by its webapp id, e.g. `channel_display_mode`, `clock`, `theme`. */
    sectionTitle(id: string) {
        return this.container.locator(`#${id}Title`);
    }

    /** The collapsed description of a section by its webapp id. */
    sectionDescription(id: string) {
        return this.container.locator(`#${id}Desc`);
    }

    /** The Edit button of a section by its webapp id. */
    sectionEditButton(id: string) {
        return this.container.locator(`#${id}Edit`);
    }

    /** The accordion header of a custom theme style group, e.g. "Sidebar Styles". */
    styleGroup(name: string) {
        return this.container.getByText(name, {exact: true});
    }

    /** The swatch toggle of a custom theme color, by its theme key (e.g. `sidebarBg`). */
    colorSwatchToggle(key: string) {
        return this.container.locator(`#${key}-squareColorIcon`);
    }

    /** The hex input of a custom theme color. */
    colorInput(key: string) {
        return this.container.locator(`#${key}-inputColorValue`);
    }

    /** The swatch that shows the current value of a custom theme color. */
    colorSwatchValue(key: string) {
        return this.container.locator(`#${key}-squareColorIconValue`);
    }

    /** Clicks a point in the open color popover. */
    async pickColorAt(position: {x: number; y: number}) {
        await this.colorPopover.click({position});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    /** A radio option of the expanded Teammate Name Display section, e.g. 'Show first and last name'. */
    teammateNameDisplayOption(label: string): Locator {
        return this.container.getByRole('radio', {name: label, exact: true});
    }

    async expandSection(section: DisplaySettingsSection) {
        await this.container.getByText(sectionTitles[section]).click();
        await this.verifySectionIsExpanded(section);
    }

    async verifySectionIsExpanded(section: DisplaySettingsSection) {
        await expect(
            this.container.getByTestId('section-min').filter({hasText: sectionTitles[section]}),
        ).not.toBeVisible();

        await expect(this.container.locator('section', {hasText: sectionTitles[section]})).toBeVisible();
    }

    async selectPremadeTheme(theme: 'Denim' | 'Sapphire' | 'Quartz' | 'Indigo' | 'Onyx') {
        await this.themeEditButton.click();
        await this.verifySectionIsExpanded('theme');
        await this.syncWithOsCheckbox.uncheck();
        await this.radio(theme).click();
        await this.saveButton.click();
        await expect(this.themeEditButton).toBeVisible();
    }
}
