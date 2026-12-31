// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Locator} from '@playwright/test';
import {expect} from '@playwright/test';

export default class ChannelNotificationPreferencesModal {
    readonly container: Locator;

    readonly muteChannelCheckbox;
    readonly ignoreMentionsCheckbox;
    readonly saveButton;
    readonly desktopMentionsOnlyRadio;
    readonly mutedAlert;
    readonly desktopNotificationsHeading;
    readonly desktopAllRadio;
    readonly desktopNoneRadio;
    readonly desktopReplyThreadsCheckbox;
    readonly desktopSoundCheckbox;
    readonly desktopSoundSelect;
    readonly sameMobileSettingsCheckbox;
    readonly mobileNotifyMeSection;
    readonly mobileNotifyMeTitle;
    readonly mobileMentionsRadio;
    readonly mobileRepliesSection;
    readonly mobileRepliesText;

    constructor(container: Locator) {
        this.container = container;

        this.muteChannelCheckbox = container.getByRole('checkbox', {name: /Mute channel/i});
        this.ignoreMentionsCheckbox = container.getByRole('checkbox', {
            name: 'Ignore mentions for @channel, @here and @all',
        });
        this.desktopMentionsOnlyRadio = container.getByTestId('desktopNotification-mention');
        this.saveButton = container.getByRole('button', {name: 'Save'});
        this.mutedAlert = container.getByText('This channel is muted');
        this.desktopNotificationsHeading = container.getByText('Desktop Notifications');
        this.desktopAllRadio = container.getByTestId('desktopNotification-all');
        this.desktopNoneRadio = container.getByTestId('desktopNotification-none');
        this.desktopReplyThreadsCheckbox = container.getByTestId('desktopReplyThreads');
        this.desktopSoundCheckbox = container.getByTestId('desktopNotificationSoundsCheckbox');
        this.desktopSoundSelect = container.locator('#desktopNotificationSoundsSelect');
        this.sameMobileSettingsCheckbox = container.getByTestId('sameMobileSettingsDesktop');
        this.mobileNotifyMeSection = container.getByTestId('mobile-notify-me-radio-section');
        this.mobileNotifyMeTitle = this.mobileNotifyMeSection
            .getByTestId('mm-modal-generic-section-item__title')
            .getByText('Notify me about…');
        this.mobileMentionsRadio = this.mobileNotifyMeSection.getByTestId('MobileNotification-mention');
        this.mobileRepliesSection = container.getByTestId('mobile-reply-threads-checkbox-section');
        this.mobileRepliesText = this.mobileRepliesSection.getByText(
            'Notify me about replies to threads I’m following',
        );
    }

    async toBeVisible() {
        await expect(this.container).toBeVisible();
        await this.container.getByText('Mute or ignore').waitFor();
    }

    /**
     * An option of the open notification sound dropdown (it renders outside the modal).
     */
    soundOption(name: string) {
        return this.container.page().getByText(name, {exact: true});
    }

    async closeWithEscape() {
        await this.container.page().keyboard.press('Escape');
    }

    async save() {
        await this.saveButton.click();
    }
}
