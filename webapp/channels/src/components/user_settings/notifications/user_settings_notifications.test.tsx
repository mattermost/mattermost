// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {type IntlShape} from 'react-intl';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {NotificationLevels, UserSettingsNotificationSections} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import UserSettingsNotifications, {areDesktopAndMobileSettingsDifferent} from './user_settings_notifications';

jest.mock('components/user_settings/notifications/desktop_and_mobile_notification_setting/notification_permission_section_notice', () => () => <div/>);
jest.mock('components/user_settings/notifications/desktop_and_mobile_notification_setting/notification_permission_title_tag', () => () => <div/>);

describe('components/user_settings/display/UserSettingsDisplay', () => {
    const defaultProps = {
        user: TestHelper.getUserMock({id: 'user_id'}),
        updateSection: jest.fn(),
        activeSection: '',
        closeModal: jest.fn(),
        collapseModal: jest.fn(),
        updateMe: jest.fn(() => Promise.resolve({})),
        patchUser: jest.fn(() => Promise.resolve({})),
        isCollapsedThreadsEnabled: true,
        sendPushNotifications: false,
        enableAutoResponder: false,
        isCallsRingingEnabled: false,
        intl: {} as IntlShape,
        isEnterpriseOrSKUStarterFree: false,
        isEnterpriseReady: true,
    };

    test('should show reply notifications section when CRT off', () => {
        const props = {...defaultProps, isCollapsedThreadsEnabled: false};

        renderWithContext(<UserSettingsNotifications {...props}/>);

        expect(screen.getByText('Reply notifications')).toBeInTheDocument();
    });

    const expanded = {activeSection: UserSettingsNotificationSections.AUTO_FOLLOW_THREADS};

    test('should group the auto-follow settings in one section', () => {
        renderWithContext(<UserSettingsNotifications {...defaultProps}/>);

        expect(screen.getByText('Automatically follow threads')).toBeInTheDocument();
        expect(screen.getByText('@channel mentions')).toBeInTheDocument();
    });

    test('should summarize both triggers when both are on', () => {
        const user = TestHelper.getUserMock({id: 'user_id', notify_props: {...TestHelper.getUserMock().notify_props, channel_mention_auto_follow_threads: 'true', auto_follow_threads_on_reaction: 'true'}});

        renderWithContext(<UserSettingsNotifications {...{...defaultProps, user}}/>);

        expect(screen.getByText('@channel mentions and my reactions')).toBeInTheDocument();
    });

    test('should offer the reaction option, off by default, when CRT on', () => {
        renderWithContext(<UserSettingsNotifications {...{...defaultProps, ...expanded}}/>);

        expect(screen.getByRole('checkbox', {name: 'When someone uses @channel, @all, or @here'})).toBeChecked();
        expect(screen.getByRole('checkbox', {name: 'When I react to a message'})).not.toBeChecked();
    });

    test('should hide the auto-follow section when CRT off', () => {
        renderWithContext(<UserSettingsNotifications {...{...defaultProps, isCollapsedThreadsEnabled: false}}/>);

        expect(screen.queryByText('Automatically follow threads')).not.toBeInTheDocument();
    });

    test('should save auto-follow on reaction as a notify prop', async () => {
        const updateMe = jest.fn(() => Promise.resolve({}));

        renderWithContext(<UserSettingsNotifications {...{...defaultProps, ...expanded, updateMe}}/>);

        await userEvent.click(screen.getByRole('checkbox', {name: 'When I react to a message'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(updateMe).toHaveBeenCalledWith({notify_props: expect.objectContaining({auto_follow_threads_on_reaction: 'true', channel_mention_auto_follow_threads: 'true'})});
    });

    test('should keep both auto-follow choices when saving with CRT off', async () => {
        const updateMe = jest.fn(() => Promise.resolve({}));
        const user = TestHelper.getUserMock({id: 'user_id', notify_props: {...TestHelper.getUserMock().notify_props, channel_mention_auto_follow_threads: 'false', auto_follow_threads_on_reaction: 'true'}});
        const replyNotifications = {activeSection: UserSettingsNotificationSections.REPLY_NOTIFCATIONS};

        renderWithContext(<UserSettingsNotifications {...{...defaultProps, ...replyNotifications, user, updateMe, isCollapsedThreadsEnabled: false}}/>);

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        expect(updateMe).toHaveBeenCalledWith({notify_props: expect.objectContaining({channel_mention_auto_follow_threads: 'false', auto_follow_threads_on_reaction: 'true'})});
    });
});

describe('areDesktopAndMobileSettingsDifferent', () => {
    test('should return true when desktop and push notification levels are different', () => {
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.MENTION, NotificationLevels.ALL, NotificationLevels.NONE, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.NONE, NotificationLevels.ALL, NotificationLevels.MENTION, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.NONE, NotificationLevels.MENTION, NotificationLevels.NONE, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.MENTION, NotificationLevels.NONE, NotificationLevels.NONE, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.NONE, NotificationLevels.NONE, NotificationLevels.NONE, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.MENTION, NotificationLevels.ALL, NotificationLevels.MENTION, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.NONE, NotificationLevels.ALL, NotificationLevels.NONE, true)).toBe(true);
    });

    test('should return false when desktop and push notification levels are the same', () => {
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.ALL, NotificationLevels.ALL, NotificationLevels.ALL, true)).toBe(false);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.MENTION, NotificationLevels.MENTION, NotificationLevels.MENTION, NotificationLevels.MENTION, false)).toBe(false);
    });

    test('should return true any of desktop or push settings are undefined', () => {
        expect(areDesktopAndMobileSettingsDifferent(undefined as any, NotificationLevels.ALL, NotificationLevels.ALL, NotificationLevels.ALL, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, undefined as any, NotificationLevels.ALL, NotificationLevels.ALL, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.ALL, undefined as any, NotificationLevels.ALL, true)).toBe(true);
        expect(areDesktopAndMobileSettingsDifferent(NotificationLevels.ALL, NotificationLevels.ALL, NotificationLevels.ALL, undefined as any, true)).toBe(true);
    });
});
