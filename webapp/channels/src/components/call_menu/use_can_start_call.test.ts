// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GlobalState} from 'types/store';

import {currentUserId, dmChannel, makeState} from './call_menu_test_helpers';
import type {StateOptions} from './call_menu_test_helpers';
import {canStartCall} from './use_can_start_call';

describe('canStartCall', () => {
    const stateFor = (opts: Partial<StateOptions> = {}, roles = 'system_user') => {
        const state = makeState({callButtons: [], ...opts});
        state.entities.users.profiles[currentUserId].roles = roles;
        return state as unknown as GlobalState;
    };

    const enabledIn = (enabled: boolean) => ({channels: {[dmChannel.id]: {enabled}}});

    test('lets a user call when Calls is installed and not in test mode', () => {
        expect(canStartCall(stateFor(), dmChannel.id, currentUserId)).toBe(true);
    });

    test('lets no one call when Calls is not installed', () => {
        expect(canStartCall(stateFor({callsInstalled: false}, 'system_admin system_user'), dmChannel.id, currentUserId)).toBe(false);
    });

    test('lets no one call where calls are turned off in the channel', () => {
        expect(canStartCall(stateFor(enabledIn(false), 'system_admin system_user'), dmChannel.id, currentUserId)).toBe(false);
    });

    test('in test mode, lets only admins call', () => {
        expect(canStartCall(stateFor({defaultEnabled: false}), dmChannel.id, currentUserId)).toBe(false);
        expect(canStartCall(stateFor({defaultEnabled: false}, 'system_admin system_user'), dmChannel.id, currentUserId)).toBe(true);
    });

    test('in test mode, lets everyone call where calls are turned on in the channel', () => {
        expect(canStartCall(stateFor({defaultEnabled: false, ...enabledIn(true)}), dmChannel.id, currentUserId)).toBe(true);
    });
});
