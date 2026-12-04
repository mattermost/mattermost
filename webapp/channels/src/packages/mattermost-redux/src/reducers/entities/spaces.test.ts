// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {SpaceSummary} from '@mattermost/types/spaces';

import {SpaceTypes, TeamTypes, UserTypes} from 'mattermost-redux/action_types';

import reducer from './spaces';

function makeSpace(id: string, teamId: string): SpaceSummary {
    return {id, team_id: teamId, name: id, display_name: id, type: 'O', purpose: '', is_member: true};
}

describe('spaces reducer', () => {
    test('starts empty', () => {
        expect(reducer(undefined, {type: 'unknown'})).toEqual({byTeam: {}});
    });

    test('RECEIVED_SPACES replaces the spaces of that team only', () => {
        const initial = {byTeam: {team1: [makeSpace('old', 'team1')], team2: [makeSpace('other', 'team2')]}};

        const state = reducer(initial, {
            type: SpaceTypes.RECEIVED_SPACES,
            data: {teamId: 'team1', spaces: [makeSpace('new', 'team1')]},
        });

        expect(state.byTeam.team1.map((space) => space.id)).toEqual(['new']);
        expect(state.byTeam.team2).toBe(initial.byTeam.team2);
    });

    test('RECEIVED_SPACES with no spaces still records the team as loaded', () => {
        const state = reducer(undefined, {type: SpaceTypes.RECEIVED_SPACES, data: {teamId: 'team1', spaces: []}});

        expect(Object.hasOwn(state.byTeam, 'team1')).toBe(true);
        expect(state.byTeam.team1).toEqual([]);
    });

    test('LEAVE_TEAM drops the team and leaves other teams alone', () => {
        const initial = {byTeam: {team1: [makeSpace('a', 'team1')], team2: [makeSpace('b', 'team2')]}};

        const state = reducer(initial, {type: TeamTypes.LEAVE_TEAM, data: {id: 'team1'}});

        expect(Object.keys(state.byTeam)).toEqual(['team2']);
    });

    test('LEAVE_TEAM for a team without spaces keeps the same state', () => {
        const initial = {byTeam: {team2: [makeSpace('b', 'team2')]}};

        expect(reducer(initial, {type: TeamTypes.LEAVE_TEAM, data: {id: 'team1'}})).toBe(initial);
    });

    test('LOGOUT_SUCCESS clears every team', () => {
        const initial = {byTeam: {team1: [makeSpace('a', 'team1')]}};

        expect(reducer(initial, {type: UserTypes.LOGOUT_SUCCESS}).byTeam).toEqual({});
    });
});
