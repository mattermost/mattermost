// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary} from '@mattermost/types/spaces';
import type {GlobalState} from '@mattermost/types/store';

import * as Selectors from './spaces';

import TestHelper from '../../../test/test_helper';

function makeSummary(id: string, overrides: Partial<SpaceSummary> = {}): SpaceSummary {
    return {id, team_id: 'team1', name: id, display_name: id, type: 'O', purpose: '', is_member: true, ...overrides};
}

function makeChannel(id: string, overrides: Partial<Channel> = {}): Channel {
    return TestHelper.getChannelMock({id, name: id, display_name: id, team_id: 'team1', space_id: '', delete_at: 0, ...overrides});
}

function makeState({flag = 'true', channels = [] as Channel[], members = [] as string[], summaries = {} as Record<string, SpaceSummary[]>, currentChannelId = ''} = {}): GlobalState {
    return {
        entities: {
            general: {config: {FeatureFlagSpaces: flag}},
            teams: {currentTeamId: 'team1'},
            users: {currentUserId: 'user1', profiles: {user1: {id: 'user1', locale: 'en'}}},
            channels: {
                channels: Object.fromEntries(channels.map((channel) => [channel.id, channel])),
                myMembers: Object.fromEntries(members.map((id) => [id, {channel_id: id, user_id: 'user1'}])),
                currentChannelId,
            },
            spaces: {byTeam: summaries},
        },
    } as unknown as GlobalState;
}

describe('spaces selectors', () => {
    describe('getSpacesForCurrentTeam', () => {
        test('returns the summaries of the current team', () => {
            const state = makeState({summaries: {team1: [makeSummary('space1')], team2: [makeSummary('space2', {team_id: 'team2'})]}});

            expect(Selectors.getSpacesForCurrentTeam(state).map((space) => space.id)).toEqual(['space1']);
        });

        test('is empty when the flag is off, whatever the store holds', () => {
            const state = makeState({flag: 'false', summaries: {team1: [makeSummary('space1')]}});

            expect(Selectors.getSpacesForCurrentTeam(state)).toEqual([]);
            expect(Selectors.getSpaceSummariesById(state)).toEqual({});
        });
    });

    describe('isSpaceChannel', () => {
        test('is true only for a channel with a summary', () => {
            const state = makeState({summaries: {team1: [makeSummary('space1')]}});

            expect(Selectors.isSpaceChannel(state, 'space1')).toBe(true);
            expect(Selectors.isSpaceChannel(state, 'channel1')).toBe(false);
        });
    });

    describe('getMySpaceChildrenBySpaceId', () => {
        const summaries = {team1: [makeSummary('space1'), makeSummary('space2', {is_member: false})]};

        test('groups the channels the user is in by their space, sorted by display name', () => {
            const state = makeState({
                summaries,
                channels: [
                    makeChannel('space1'),
                    makeChannel('b', {display_name: 'Beta', space_id: 'space1'}),
                    makeChannel('a', {display_name: 'Alpha', space_id: 'space1'}),
                    makeChannel('c', {display_name: 'Child of the space I am not in', space_id: 'space2'}),
                ],
                members: ['space1', 'a', 'b', 'c'],
            });

            const result = Selectors.getMySpaceChildrenBySpaceId(state);

            expect(result.space1.map((channel) => channel.id)).toEqual(['a', 'b']);
            expect(result.space2.map((channel) => channel.id)).toEqual(['c']);
        });

        test('leaves out channels the user is not in', () => {
            const state = makeState({
                summaries,
                channels: [makeChannel('a', {space_id: 'space1'})],
                members: [],
            });

            expect(Selectors.getMySpaceChildrenBySpaceId(state)).toEqual({});
        });

        test('leaves out children of a space that has no summary, such as an archived one', () => {
            const state = makeState({
                summaries,
                channels: [makeChannel('a', {space_id: 'archivedSpace'})],
                members: ['a'],
            });

            expect(Selectors.getMySpaceChildrenBySpaceId(state)).toEqual({});
        });

        test('leaves out archived channels unless one is the current channel', () => {
            const channels = [
                makeChannel('archived', {space_id: 'space1', delete_at: 100}),
                makeChannel('current', {space_id: 'space1', delete_at: 100}),
            ];

            const result = Selectors.getMySpaceChildrenBySpaceId(makeState({summaries, channels, members: ['archived', 'current'], currentChannelId: 'current'}));

            expect(result.space1.map((channel) => channel.id)).toEqual(['current']);
        });

        test('leaves out channels of other teams', () => {
            const state = makeState({
                summaries,
                channels: [makeChannel('a', {space_id: 'space1', team_id: 'team2'})],
                members: ['a'],
            });

            expect(Selectors.getMySpaceChildrenBySpaceId(state)).toEqual({});
        });

        test('returns the same object while nothing it reads changes', () => {
            const state = makeState({summaries, channels: [makeChannel('a', {space_id: 'space1'})], members: ['a']});

            expect(Selectors.getMySpaceChildrenBySpaceId(state)).toBe(Selectors.getMySpaceChildrenBySpaceId(state));
        });
    });

    describe('isChannelInSpacesSection', () => {
        const summariesById = {space1: makeSummary('space1')};

        test('is true for a space and for a child of one, false otherwise', () => {
            expect(Selectors.isChannelInSpacesSection({id: 'space1', space_id: ''}, summariesById)).toBe(true);
            expect(Selectors.isChannelInSpacesSection({id: 'a', space_id: 'space1'}, summariesById)).toBe(true);
            expect(Selectors.isChannelInSpacesSection({id: 'b', space_id: 'archivedSpace'}, summariesById)).toBe(false);
            expect(Selectors.isChannelInSpacesSection({id: 'c', space_id: ''}, summariesById)).toBe(false);
        });
    });

    describe('filterOutSpaces', () => {
        const channels = [makeChannel('a'), makeChannel('space1'), makeChannel('b', {space_id: 'space1'})];
        const summaries = {team1: [makeSummary('space1')]};

        test('drops the spaces and keeps the channels, children of a space included', () => {
            const state = makeState({summaries});

            expect(Selectors.filterOutSpaces(state, channels).map((channel) => channel.id)).toEqual(['a', 'b']);
        });

        test('returns the list it was given when there is no space to drop', () => {
            const state = makeState({summaries: {team1: []}});
            const noSpaces = [makeChannel('a'), makeChannel('b')];

            expect(Selectors.filterOutSpaces(state, noSpaces)).toBe(noSpaces);
        });

        test('returns the list it was given while the feature is off', () => {
            const state = makeState({flag: 'false', summaries});

            expect(Selectors.filterOutSpaces(state, channels)).toBe(channels);
            expect(Selectors.filterOutSpaces(makeState({flag: 'false'}), channels)).toBe(channels);
        });

        test('offers no channel of a team whose summaries have not loaded, which could be a space', () => {
            const state = makeState({summaries: {}});

            expect(Selectors.filterOutSpaces(state, channels)).toEqual([]);
        });

        test('offers the channels of a team once its summaries have loaded, and keeps hiding the other teams', () => {
            const state = makeState({summaries: {team1: [makeSummary('space1')]}});
            const mixed = [...channels, makeChannel('other', {team_id: 'team2'})];

            expect(Selectors.filterOutSpaces(state, mixed).map((channel) => channel.id)).toEqual(['a', 'b']);
        });

        test('keeps direct and group messages, which belong to no team, before anything has loaded', () => {
            const state = makeState({summaries: {}});
            const direct = [makeChannel('dm', {team_id: '', type: 'D'}), makeChannel('gm', {team_id: '', type: 'G'})];

            expect(Selectors.filterOutSpaces(state, direct)).toBe(direct);
        });

        test('hides a space of another team when that team has loaded', () => {
            const state = makeState({summaries: {team1: [], team2: [makeSummary('space2', {team_id: 'team2'})]}});
            const forwardTargets = [makeChannel('a'), makeChannel('space2', {team_id: 'team2'}), makeChannel('c', {team_id: 'team2'})];

            expect(Selectors.filterOutSpaces(state, forwardTargets).map((channel) => channel.id)).toEqual(['a', 'c']);
        });
    });

    describe('getSpaceChannelFilter', () => {
        test('is the same object until the summaries or the flag change', () => {
            const state = makeState({summaries: {team1: [makeSummary('space1')]}});

            expect(Selectors.getSpaceChannelFilter(state)).toBe(Selectors.getSpaceChannelFilter(state));
            expect(Selectors.getSpaceChannelFilter(makeState({flag: 'false'}))).toBe(Selectors.getSpaceChannelFilter(makeState({flag: 'false', summaries: {team1: []}})));
        });

        test('lists the teams whose summaries have loaded, including those without spaces', () => {
            const filter = Selectors.getSpaceChannelFilter(makeState({summaries: {team1: [], team2: [makeSummary('space2', {team_id: 'team2'})]}}));

            expect(filter.enabled).toBe(true);
            expect(Object.keys(filter.loadedTeamIds).sort()).toEqual(['team1', 'team2']);
        });
    });
});
