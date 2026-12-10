// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {ErrorTypes} from 'mattermost-redux/action_types';

import mockStore from 'tests/test_store';

import type {GlobalState} from 'types/store';

import {getApplyToAllTeams, getHasManualTheme, notifySaveFailed} from './index';

describe('notifySaveFailed', () => {
    const state = {entities: {users: {currentUserId: 'user1'}}};

    it('shows the translated message in the announcement bar', () => {
        const store = mockStore(state);

        store.dispatch(notifySaveFailed('user1'));

        expect(store.getActions()).toEqual([expect.objectContaining({
            type: ErrorTypes.LOG_ERROR,
            displayable: true,
            error: expect.objectContaining({message: 'Could not save your theme settings. Try again.'}),
        })]);
    });

    it('does nothing after the account changed', () => {
        const store = mockStore(state);

        store.dispatch(notifySaveFailed('user2'));

        expect(store.getActions()).toEqual([]);
    });
});

describe('getApplyToAllTeams', () => {
    const team = (id: string) => ({id, delete_at: 0});
    const member = (id: string) => ({team_id: id, user_id: 'user1'});
    const override = {user_id: 'user1', category: 'theme', name: 'team1', value: '{"type":"Onyx"}'};

    function makeState(teamIds: string[], preferences: Array<typeof override>) {
        return {
            entities: {
                users: {currentUserId: 'user1'},
                teams: {
                    teams: Object.fromEntries(teamIds.map((id) => [id, team(id)])),
                    myMembers: Object.fromEntries(teamIds.map((id) => [id, member(id)])),
                },
                preferences: {
                    myPreferences: Object.fromEntries(preferences.map((pref) => [`${pref.category}--${pref.name}`, pref])),
                },
            },
        };
    }

    it('saves globally for a single team even when a team override exists', () => {
        expect(getApplyToAllTeams(makeState(['team1'], [override]) as unknown as GlobalState)).toBe(true);
    });

    it('defaults to the current team when a member of several teams has an override', () => {
        expect(getApplyToAllTeams(makeState(['team1', 'team2'], [override]) as unknown as GlobalState)).toBe(false);
    });

    it('defaults to all teams when there are no overrides', () => {
        expect(getApplyToAllTeams(makeState(['team1', 'team2'], [{...override, name: ''}]) as unknown as GlobalState)).toBe(true);
    });
});

describe('getHasManualTheme', () => {
    const themePreference = (name: string) => ({user_id: 'user1', category: 'theme', name, value: '{"type":"Onyx"}'});

    function makeState(preferences: Array<ReturnType<typeof themePreference>>) {
        return {
            entities: {
                users: {currentUserId: 'user1'},
                teams: {currentTeamId: 'team1'},
                preferences: {
                    myPreferences: Object.fromEntries(preferences.map((pref) => [`${pref.category}--${pref.name}`, pref])),
                },
            },
        } as unknown as GlobalState;
    }

    it('is false for an account that has never chosen a theme', () => {
        expect(getHasManualTheme(makeState([]))).toBe(false);
    });

    it('is true for a global theme', () => {
        expect(getHasManualTheme(makeState([themePreference('')]))).toBe(true);
    });

    it('is true for a theme saved for the current team', () => {
        expect(getHasManualTheme(makeState([themePreference('team1')]))).toBe(true);
    });

    it('is false when only another team has a theme', () => {
        expect(getHasManualTheme(makeState([themePreference('team2')]))).toBe(false);
    });
});
