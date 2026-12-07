// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {ChannelMemberRestriction} from '@mattermost/types/channels';

import {
    getChannelRole,
    getMembershipUpdate,
    getRoleOptions,
    isLessRestrictive,
    isRestrictionAvailable,
    restrictionForRole,
    roleForRestriction,
} from './channel_roles';

describe('components/channel_role_menu/channel_roles', () => {
    describe('getChannelRole', () => {
        test.each([
            ['an admin', {scheme_admin: true, scheme_restriction: '' as const}, false, 'admin'],
            ['an admin by roles string', {roles: 'channel_user channel_admin'}, false, 'admin'],
            ['a member', {roles: 'channel_user'}, false, 'member'],
            ['a guest', {roles: 'channel_guest'}, true, 'guest'],
            ['a commenter', {scheme_restriction: 'commenter' as const}, false, 'commenter'],
            ['a commenter by roles string', {roles: 'channel_commenter'}, false, 'commenter'],
            ['a read-only member', {scheme_restriction: 'read_only' as const}, false, 'read_only'],
            ['a read-only member by roles string', {roles: 'channel_read_only'}, true, 'read_only'],
            ['a missing membership', undefined, false, 'member'],
        ])('returns the role of %s', (_, membership, isGuest, expected) => {
            expect(getChannelRole(membership, isGuest)).toBe(expected);
        });

        test('an admin role wins over a stale restriction', () => {
            expect(getChannelRole({scheme_admin: true, scheme_restriction: 'read_only'}, false)).toBe('admin');
        });
    });

    describe('restriction mapping', () => {
        test.each([
            ['admin', ''],
            ['member', ''],
            ['guest', ''],
            ['commenter', 'commenter'],
            ['read_only', 'read_only'],
        ] as const)('maps the %s role to the restriction "%s"', (role, restriction) => {
            expect(restrictionForRole(role)).toBe(restriction);
        });

        test.each([
            ['commenter', 'commenter'],
            ['read_only', 'read_only'],
            ['', undefined],
            [undefined, undefined],
        ] as const)('maps the restriction %s back to %s', (restriction, role) => {
            expect(roleForRestriction(restriction as ChannelMemberRestriction | undefined)).toBe(role);
        });
    });

    describe('isRestrictionAvailable', () => {
        test.each([
            ['commenter', '', false],
            ['commenter', undefined, false],
            ['commenter', 'commenter', true],
            ['commenter', 'read_only', true],
            ['read_only', '', false],
            ['read_only', 'commenter', false],
            ['read_only', 'read_only', true],
            ['', '', true],
            ['', undefined, true],
        ] as const)('%s with a default of "%s" is available: %s', (restriction, defaultRestriction, expected) => {
            expect(isRestrictionAvailable(restriction, defaultRestriction)).toBe(expected);
        });
    });

    describe('getRoleOptions', () => {
        const options = (input: Partial<Parameters<typeof getRoleOptions>[0]>) => getRoleOptions({
            isGuest: false,
            currentRole: 'member',
            channelType: 'O',
            defaultRestriction: '',
            restrictionsEnabled: true,
            ...input,
        });

        test('lists Admin, Poster, Commenter and Read-only for a member', () => {
            expect(options({}).map((option) => option.role)).toEqual(['admin', 'member', 'commenter', 'read_only']);
        });

        test('lists the guest Poster role and no Admin for a guest', () => {
            expect(options({isGuest: true, currentRole: 'guest'}).map((option) => option.role)).toEqual(['guest', 'commenter', 'read_only']);
        });

        test('marks the current role selected and never unavailable', () => {
            const result = options({currentRole: 'read_only', defaultRestriction: ''});

            expect(result.find((option) => option.selected)).toEqual({role: 'read_only', selected: true, unavailable: false});
        });

        test('marks restricted roles unavailable until the default allows them', () => {
            expect(options({defaultRestriction: ''}).filter((option) => option.unavailable).map((option) => option.role)).toEqual(['commenter', 'read_only']);
            expect(options({defaultRestriction: 'commenter'}).filter((option) => option.unavailable).map((option) => option.role)).toEqual(['read_only']);
            expect(options({defaultRestriction: 'read_only'}).filter((option) => option.unavailable)).toEqual([]);
        });

        test.each(['', 'commenter', 'read_only'] as const)('never marks restricted roles unavailable in a private channel with a member default of "%s"', (defaultRestriction) => {
            const result = options({channelType: 'P', defaultRestriction});

            expect(result.map((option) => option.role)).toEqual(['admin', 'member', 'commenter', 'read_only']);
            expect(result.filter((option) => option.unavailable)).toEqual([]);
        });

        test.each(['D', 'G', undefined] as const)('gates restricted roles in a channel of type %s like a public channel', (channelType) => {
            expect(options({channelType, defaultRestriction: ''}).filter((option) => option.unavailable).map((option) => option.role)).toEqual(['commenter', 'read_only']);
        });

        test('still omits restricted roles in a private channel when restrictions are off, except the current one', () => {
            expect(options({channelType: 'P', restrictionsEnabled: false}).map((option) => option.role)).toEqual(['admin', 'member']);
            expect(options({channelType: 'P', restrictionsEnabled: false, currentRole: 'read_only'}).map((option) => option.role)).toEqual(['admin', 'member', 'read_only']);
        });

        test.each(['', 'commenter', 'read_only'] as const)('never marks a guest role unavailable with a guest default of "%s"', (defaultRestriction) => {
            const result = options({isGuest: true, currentRole: 'guest', defaultRestriction});

            expect(result.map((option) => option.role)).toEqual(['guest', 'commenter', 'read_only']);
            expect(result.filter((option) => option.unavailable)).toEqual([]);
        });

        test('omits restricted roles when restrictions are off, except the current one', () => {
            expect(options({restrictionsEnabled: false}).map((option) => option.role)).toEqual(['admin', 'member']);
            expect(options({restrictionsEnabled: false, currentRole: 'commenter'}).map((option) => option.role)).toEqual(['admin', 'member', 'commenter']);
        });
    });

    describe('isLessRestrictive', () => {
        test.each([
            ['member', 'commenter', true],
            ['member', 'read_only', true],
            ['guest', 'read_only', true],
            ['commenter', 'read_only', true],
            ['member', 'member', false],
            ['commenter', 'commenter', false],
            ['commenter', 'member', false],
            ['read_only', 'commenter', false],
            ['read_only', 'member', false],
        ] as const)('%s is less restrictive than %s: %s', (role, than, expected) => {
            expect(isLessRestrictive(role, than)).toBe(expected);
        });
    });

    describe('getMembershipUpdate', () => {
        test.each([
            ['admin', true, {schemeUser: true, schemeAdmin: true, restriction: ''}],
            ['member', true, {schemeUser: true, schemeAdmin: false, restriction: ''}],
            ['guest', false, {schemeUser: false, schemeAdmin: false, restriction: ''}],
            ['commenter', true, {schemeUser: true, schemeAdmin: false, restriction: 'commenter'}],
            ['commenter', false, {schemeUser: false, schemeAdmin: false, restriction: 'commenter'}],
            ['read_only', true, {schemeUser: true, schemeAdmin: false, restriction: 'read_only'}],
            ['read_only', false, {schemeUser: false, schemeAdmin: false, restriction: 'read_only'}],
        ] as const)('maps %s for a membership with scheme_user %s', (role, schemeUser, expected) => {
            expect(getMembershipUpdate(role, {scheme_user: schemeUser})).toEqual(expected);
        });
    });
});
