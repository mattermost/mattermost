// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

type NotificationSettingsSection = 'keysWithHighlight' | 'keysWithNotification';

export default class NotificationsSettings {
    readonly container: Locator;

    readonly title;
    public id = '#notificationsSettings';
    readonly expandedSection;
    public expandedSectionId = '.section-max';

    readonly learnMoreText;
    readonly desktopAndMobileEditButton;
    readonly desktopNotificationSoundEditButton;
    readonly emailEditButton;
    readonly channelMentionAutoFollowEditButton;
    readonly keywordsTriggerNotificationsEditButton;
    readonly keywordsGetHighlightedEditButton;
    readonly channelWideMentionsCheckbox;

    readonly testNotificationButton;
    readonly troubleshootingDocsButton;

    readonly keysWithHighlightDesc;

    readonly otherKeywordsCheckbox;
    readonly messageNotificationSoundCheckbox;
    readonly messageNotificationSoundSelect;
    readonly cancelButton;
    readonly emailImmediatelyRadio;
    readonly emailNeverRadio;
    readonly desktopNotificationLevelRadios;
    readonly troubleshootingNotice;

    constructor(container: Locator) {
        this.container = container;

        this.title = container.getByRole('heading', {name: 'Notifications', exact: true});
        this.expandedSection = container.locator(this.expandedSectionId);

        this.learnMoreText = container.getByRole('link', {name: 'Learn more about notifications'});
        this.desktopAndMobileEditButton = container.locator('#desktopAndMobileEdit');
        this.desktopNotificationSoundEditButton = container.locator('#desktopNotificationSoundEdit');
        this.emailEditButton = container.locator('#emailEdit');
        this.channelMentionAutoFollowEditButton = container.getByRole('button', {
            name: 'Auto-follow threads on channel-wide mentions Edit',
        });
        this.keywordsTriggerNotificationsEditButton = container.locator('#keywordsAndMentionsEdit');
        this.keywordsGetHighlightedEditButton = container.locator('#keywordsAndHighlightEdit');
        this.channelWideMentionsCheckbox = container.getByRole('checkbox', {name: 'Channel-wide mentions'});

        this.testNotificationButton = container.getByRole('button', {name: 'Send a test notification'});
        this.troubleshootingDocsButton = container.getByRole('button', {name: 'Troubleshooting docs'});

        this.keysWithHighlightDesc = container.locator('#keywordsAndHighlightDesc');

        this.otherKeywordsCheckbox = container.getByRole('checkbox', {
            name: 'Other non case-sensitive words, press Tab or use commas to separate keywords:',
        });
        this.messageNotificationSoundCheckbox = container.getByRole('checkbox', {name: 'Message notification sound'});
        this.messageNotificationSoundSelect = container.locator('#messageNotificationSoundSelect');
        this.cancelButton = container.getByRole('button', {name: 'Cancel'});
        // The radio inputs are visually hidden by the Compass radio, so check them with {force: true}
        this.emailImmediatelyRadio = container.locator('#emailNotificationImmediately');
        this.emailNeverRadio = container.locator('#emailNotificationNever');
        this.desktopNotificationLevelRadios = container.locator('#sendDesktopNotificationsSection').getByRole('radio');
        this.troubleshootingNotice = container.getByText('Troubleshooting notifications');
    }

    /** The "Your case-sensitive first name" mention trigger checkbox. */
    firstNameTriggerCheckbox(firstName: string) {
        return this.container.getByRole('checkbox', {name: `Your case-sensitive first name "${firstName}"`});
    }

    /** The "Your non case-sensitive username" mention trigger checkbox. */
    usernameTriggerCheckbox(username: string) {
        return this.container.getByRole('checkbox', {name: `Your non case-sensitive username "${username}"`});
    }

    /** An option of the notification sound dropdown. */
    soundOption(name: string) {
        return this.container.page().getByText(name, {exact: true});
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
    }

    async expandSection(section: NotificationSettingsSection) {
        if (section === 'keysWithHighlight') {
            await this.container.getByText('Keywords That Get Highlighted (without notifications)').click();
            await this.verifySectionIsExpanded('keysWithHighlight');
        }
    }

    async verifySectionIsExpanded(section: NotificationSettingsSection) {
        await expect(this.container.locator(`#${section}Edit`)).not.toBeVisible();

        if (section === 'keysWithHighlight') {
            await expect(
                this.container.getByText(
                    'Enter non case-sensitive keywords, press Tab or use commas to separate them:',
                ),
            ).toBeVisible();
            await expect(
                this.container.getByText(
                    'These keywords will be shown to you with a highlight when anyone sends a message that includes them.',
                ),
            ).toBeVisible();
        }
    }

    async getKeywordsInput() {
        await expect(this.container.locator('input')).toBeVisible();
        return this.container.locator('input');
    }

    async save() {
        await expect(this.container.getByText('Save')).toBeVisible();
        await this.container.getByText('Save').click();
    }
}
