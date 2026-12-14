// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PreferencesType} from '@mattermost/types/preferences';

import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import {Preferences} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import {mapStateToProps} from './index';

describe('components/user_settings/notifications/index', () => {
    const user = TestHelper.getUserMock({id: 'user_id'});
    const crtKey = getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.COLLAPSED_REPLY_THREADS);

    function stateWith(collapsedThreads: string, allowed: string, crtPreference?: string) {
        const myPreferences: PreferencesType = {};
        if (crtPreference) {
            myPreferences[crtKey] = {user_id: 'user_id', category: Preferences.CATEGORY_DISPLAY_SETTINGS, name: Preferences.COLLAPSED_REPLY_THREADS, value: crtPreference};
        }

        return {
            entities: {
                general: {
                    config: {
                        CollapsedThreads: collapsedThreads,
                        ThreadAutoFollowOnReaction: allowed,
                    },
                    license: {},
                },
                users: {currentUserId: 'user_id', profiles: {user_id: user}},
                preferences: {myPreferences},
            },
            plugins: {plugins: {}},
        } as unknown as GlobalState;
    }

    function allowedFor(state: GlobalState) {
        return mapStateToProps(state, {user, adminMode: false} as any).autoFollowThreadsOnReactionAllowed;
    }

    test('allowed when reply threads are always on and the admin allows it', () => {
        expect(allowedFor(stateWith('always_on', 'true'))).toBe(true);
    });

    test('allowed when the user turned reply threads on', () => {
        expect(allowedFor(stateWith('default_off', 'true', 'on'))).toBe(true);
    });

    test('not allowed when the admin disabled reply threads', () => {
        expect(allowedFor(stateWith('disabled', 'true', 'on'))).toBe(false);
    });

    test('not allowed when the user turned reply threads off', () => {
        expect(allowedFor(stateWith('default_on', 'true', 'off'))).toBe(false);
    });

    test('not allowed when the admin turned the feature off', () => {
        expect(allowedFor(stateWith('always_on', 'false'))).toBe(false);
    });

    test('uses the edited user preferences in admin mode', () => {
        const userPreferences: PreferencesType = {
            [crtKey]: {user_id: 'other', category: Preferences.CATEGORY_DISPLAY_SETTINGS, name: Preferences.COLLAPSED_REPLY_THREADS, value: 'off'},
        };
        const props = mapStateToProps(stateWith('default_on', 'true', 'on'), {user, adminMode: true, userPreferences} as any);
        expect(props.autoFollowThreadsOnReactionAllowed).toBe(false);
    });
});
