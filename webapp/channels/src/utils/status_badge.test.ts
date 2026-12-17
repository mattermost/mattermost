// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {IntlShape} from 'react-intl';

import {getStatusBadgeClassName, getStatusBadgeProps, getStatusBadgeStatus} from 'utils/status_badge';

describe('utils/status_badge', () => {
    const formatMessage = ((descriptor: {defaultMessage: string}) => descriptor.defaultMessage) as unknown as IntlShape['formatMessage'];

    describe('getStatusBadgeStatus', () => {
        test.each([
            ['online', 'online'],
            ['away', 'away'],
            ['dnd', 'do-not-disturb'],
            ['offline', 'offline'],
            ['something-else', 'offline'],
            ['', 'offline'],
        ])('maps %p to %p', (status, expected) => {
            expect(getStatusBadgeStatus(status)).toBe(expected);
        });
    });

    describe('getStatusBadgeProps', () => {
        test.each([undefined, ''])('returns undefined when there is no status (%p)', (status) => {
            expect(getStatusBadgeProps(status, formatMessage)).toBeUndefined();
        });

        test.each([
            ['online', 'online', 'Online'],
            ['away', 'away', 'Away'],
            ['dnd', 'do-not-disturb', 'Do Not Disturb'],
            ['offline', 'offline', 'Offline'],
        ])('returns the badge status and translated label for %p', (status, badgeStatus, label) => {
            expect(getStatusBadgeProps(status, formatMessage, 'icon')).toEqual({status: badgeStatus, size: 'small', label});
        });

        test('treats an unknown status as offline', () => {
            expect(getStatusBadgeProps('unknown', formatMessage)).toEqual({status: 'offline', size: 'x-small', label: 'Offline'});
        });

        test.each([
            ['xs', 'xx-small'],
            ['sm', 'xx-small'],
            ['md', 'x-small'],
            ['lg', 'x-small'],
            ['xl', 'small'],
            ['xl-custom-GM', 'small'],
            ['xl-custom-DM', 'medium'],
            ['120', 'medium'],
            ['xxl', 'large'],
            ['inherit', 'x-small'],
            ['icon', 'small'],
        ] as const)('sizes the badge for a %p avatar as %p', (avatarSize, badgeSize) => {
            expect(getStatusBadgeProps('online', formatMessage, avatarSize)?.size).toBe(badgeSize);
        });

        test('returns undefined for a 16px avatar, which is too small for a badge', () => {
            expect(getStatusBadgeProps('online', formatMessage, 'xxs')).toBeUndefined();
        });
    });

    describe('getStatusBadgeClassName', () => {
        test.each([
            ['xs', 'user-status-badge user-status-badge--offset-0 user-status-badge--ring-1 user-status-badge--xx-small'],
            ['sm', 'user-status-badge user-status-badge--offset-0 user-status-badge--ring-1 user-status-badge--xx-small'],
            ['md', 'user-status-badge user-status-badge--offset-0 user-status-badge--ring-1'],
            ['xl', 'user-status-badge user-status-badge--offset-0 user-status-badge--ring-1-5'],
            ['xl-custom-GM', 'user-status-badge user-status-badge--offset-2 user-status-badge--ring-1-5'],
            ['xl-custom-DM', 'user-status-badge user-status-badge--offset-4 user-status-badge--ring-2 user-status-badge--medium'],
            ['120', 'user-status-badge user-status-badge--offset-7 user-status-badge--ring-2 user-status-badge--medium'],
            ['xxl', 'user-status-badge user-status-badge--offset-4 user-status-badge--ring-2'],
        ] as const)('uses the offset, ring and box for a %p avatar', (avatarSize, expected) => {
            expect(getStatusBadgeClassName(avatarSize)).toBe(expected);
        });

        test('appends an extra class name', () => {
            expect(getStatusBadgeClassName('md', 'extra')).toBe('user-status-badge user-status-badge--offset-0 user-status-badge--ring-1 extra');
        });
    });
});
