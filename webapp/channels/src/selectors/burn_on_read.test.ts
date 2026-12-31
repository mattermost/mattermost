// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import TestHelper from 'packages/mattermost-redux/test/test_helper';
import {LicenseSkus} from 'utils/constants';
import {TestHelper as WebappTestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import {
    isBurnOnReadEnabled,
    getBurnOnReadDurationMinutes,
    hasSeenBurnOnReadTourTip,
    isBurnOnReadAllowedForChannel,
    isBurnOnReadAllowedInChannel,
    BURN_ON_READ_TOUR_TIP_PREFERENCE,
} from './burn_on_read';

describe('selectors/burn_on_read', () => {
    let state: GlobalState;
    let user: ReturnType<typeof TestHelper.fakeUserWithId>;

    beforeEach(() => {
        user = TestHelper.fakeUserWithId();

        state = {
            entities: {
                general: {
                    config: {},
                    license: WebappTestHelper.getLicenseMock({
                        IsLicensed: 'true',
                        SkuShortName: LicenseSkus.EnterpriseAdvanced,
                    }),
                },
                preferences: {
                    myPreferences: {},
                },
                users: {
                    currentUserId: user.id,
                    profiles: {
                        [user.id]: user,
                    },
                },
            },
        } as unknown as GlobalState;
    });

    describe('isBurnOnReadEnabled', () => {
        it('should return true when config is enabled AND license is Enterprise Advanced', () => {
            state.entities.general.config.EnableBurnOnRead = 'true';
            state.entities.general.license = WebappTestHelper.getLicenseMock({
                IsLicensed: 'true',
                SkuShortName: LicenseSkus.EnterpriseAdvanced,
            });
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(true);
        });

        it('should return true when config is enabled AND license is Entry (legacy tier)', () => {
            state.entities.general.config.EnableBurnOnRead = 'true';
            state.entities.general.license = WebappTestHelper.getLicenseMock({
                IsLicensed: 'true',
                SkuShortName: LicenseSkus.Entry,
            });
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(true);
        });

        it('should return false when config is enabled but license is Enterprise (not Advanced)', () => {
            state.entities.general.config.EnableBurnOnRead = 'true';
            state.entities.general.license = WebappTestHelper.getLicenseMock({
                IsLicensed: 'true',
                SkuShortName: LicenseSkus.Enterprise,
            });
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(false);
        });

        it('should return false when config is enabled but license is Professional', () => {
            state.entities.general.config.EnableBurnOnRead = 'true';
            state.entities.general.license = WebappTestHelper.getLicenseMock({
                IsLicensed: 'true',
                SkuShortName: LicenseSkus.Professional,
            });
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(false);
        });

        it('should return false when license is Enterprise Advanced but config is disabled', () => {
            state.entities.general.config.EnableBurnOnRead = 'false';
            state.entities.general.license = WebappTestHelper.getLicenseMock({
                IsLicensed: 'true',
                SkuShortName: LicenseSkus.EnterpriseAdvanced,
            });
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(false);
        });

        it('should return false when config.EnableBurnOnRead is not set', () => {
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(false);
        });

        it('should return false when no license exists', () => {
            state.entities.general.config.EnableBurnOnRead = 'true';
            state.entities.general.license = {} as any;
            const result = isBurnOnReadEnabled(state);
            expect(result).toBe(false);
        });
    });

    describe('getBurnOnReadDurationMinutes', () => {
        it('should return default 10 minutes when not configured', () => {
            const result = getBurnOnReadDurationMinutes(state);
            expect(result).toBe(10);
        });

        it('should convert configured duration from seconds to minutes', () => {
            state.entities.general.config.BurnOnReadDurationSeconds = '900'; // 15 minutes
            const result = getBurnOnReadDurationMinutes(state);
            expect(result).toBe(15);
        });

        it('should parse different duration values', () => {
            state.entities.general.config.BurnOnReadDurationSeconds = '1800'; // 30 minutes
            const result = getBurnOnReadDurationMinutes(state);
            expect(result).toBe(30);
        });

        it('should handle 1 minute (60 seconds)', () => {
            state.entities.general.config.BurnOnReadDurationSeconds = '60';
            const result = getBurnOnReadDurationMinutes(state);
            expect(result).toBe(1);
        });

        it('should handle 5 minutes (300 seconds)', () => {
            state.entities.general.config.BurnOnReadDurationSeconds = '300';
            const result = getBurnOnReadDurationMinutes(state);
            expect(result).toBe(5);
        });
    });

    describe('hasSeenBurnOnReadTourTip', () => {
        it('should return false when user has not seen tour tip', () => {
            const result = hasSeenBurnOnReadTourTip(state);
            expect(result).toBe(false);
        });

        it('should return true when user has seen tour tip', () => {
            const pref = {
                category: BURN_ON_READ_TOUR_TIP_PREFERENCE,
                name: user.id,
                user_id: user.id,
                value: '1',
            };

            state.entities.preferences.myPreferences = {
                [getPreferenceKey(BURN_ON_READ_TOUR_TIP_PREFERENCE, user.id)]: pref,
            };

            const result = hasSeenBurnOnReadTourTip(state);
            expect(result).toBe(true);
        });

        it('should return false when preference value is 0', () => {
            const pref = {
                category: BURN_ON_READ_TOUR_TIP_PREFERENCE,
                name: user.id,
                user_id: user.id,
                value: '0',
            };

            state.entities.preferences.myPreferences = {
                [getPreferenceKey(BURN_ON_READ_TOUR_TIP_PREFERENCE, user.id)]: pref,
            };

            const result = hasSeenBurnOnReadTourTip(state);
            expect(result).toBe(false);
        });
    });

    describe('isBurnOnReadAllowedForChannel', () => {
        const openChannel = WebappTestHelper.getChannelMock({
            id: 'channel-id',
            type: 'O',
            name: 'town-square',
            shared: false,
        });

        it('should return false when channel or current user is missing', () => {
            expect(isBurnOnReadAllowedForChannel(undefined, user, null)).toBe(false);
            expect(isBurnOnReadAllowedForChannel(openChannel, undefined, null)).toBe(false);
        });

        it('should allow public channels', () => {
            expect(isBurnOnReadAllowedForChannel(openChannel, user, null)).toBe(true);
        });

        it('should block shared channels', () => {
            expect(isBurnOnReadAllowedForChannel({...openChannel, shared: true}, user, null)).toBe(false);
        });

        it('should block self-DMs', () => {
            const selfDM = WebappTestHelper.getChannelMock({
                id: 'self-dm',
                type: 'D',
                name: `${user.id}__${user.id}`,
            });
            expect(isBurnOnReadAllowedForChannel(selfDM, user, null)).toBe(false);
        });

        it('should block DMs with bots', () => {
            const bot = TestHelper.fakeUserWithId();
            bot.is_bot = true;
            const botDM = WebappTestHelper.getChannelMock({
                id: 'bot-dm',
                type: 'D',
                name: `${user.id}__${bot.id}`,
            });
            expect(isBurnOnReadAllowedForChannel(botDM, user, bot)).toBe(false);
        });

        it('should allow DMs with another user', () => {
            const other = TestHelper.fakeUserWithId();
            const dm = WebappTestHelper.getChannelMock({
                id: 'dm',
                type: 'D',
                name: `${user.id}__${other.id}`,
            });
            expect(isBurnOnReadAllowedForChannel(dm, user, other)).toBe(true);
        });
    });

    describe('isBurnOnReadAllowedInChannel', () => {
        beforeEach(() => {
            state = {
                ...state,
                entities: {
                    ...state.entities,
                    channels: {
                        channels: {},
                    },
                },
            } as unknown as GlobalState;
        });

        it('should return false when the channel is missing from state', () => {
            expect(isBurnOnReadAllowedInChannel(state, 'missing-channel')).toBe(false);
        });

        it('should return true for a normal open channel', () => {
            const channel = WebappTestHelper.getChannelMock({
                id: 'town-square',
                type: 'O',
                name: 'town-square',
                shared: false,
            });
            state.entities.channels.channels[channel.id] = channel;

            expect(isBurnOnReadAllowedInChannel(state, channel.id)).toBe(true);
        });
    });
});
