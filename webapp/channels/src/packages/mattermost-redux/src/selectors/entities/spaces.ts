// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {SpaceSummary, SpacesState} from '@mattermost/types/spaces';
import type {GlobalState} from '@mattermost/types/store';

import {General} from 'mattermost-redux/constants';
import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {getAllChannels, getCurrentChannelId, getMyChannelMemberships} from 'mattermost-redux/selectors/entities/channels';
import {isSpacesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

const emptySummaries: SpaceSummary[] = [];
const emptySummariesById: Record<string, SpaceSummary> = {};
const emptyChildren: Record<string, Channel[]> = {};
const emptyByTeam: SpacesState['byTeam'] = {};

export function getLocaleForSorting(state: GlobalState): string {
    const users = state.entities.users;
    return users?.profiles?.[users.currentUserId]?.locale || General.DEFAULT_LOCALE;
}

function getSpacesByTeam(state: GlobalState): SpacesState['byTeam'] {
    return state.entities.spaces?.byTeam ?? emptyByTeam;
}

export const getSpacesForCurrentTeam: (state: GlobalState) => SpaceSummary[] = createSelector(
    'getSpacesForCurrentTeam',
    isSpacesEnabled,
    getCurrentTeamId,
    getSpacesByTeam,
    (enabled, teamId, byTeam) => {
        if (!enabled) {
            return emptySummaries;
        }
        return byTeam[teamId] ?? emptySummaries;
    },
);

export const getSpaceSummariesById: (state: GlobalState) => Record<string, SpaceSummary> = createSelector(
    'getSpaceSummariesById',
    isSpacesEnabled,
    getSpacesByTeam,
    (enabled, byTeam) => {
        if (!enabled) {
            return emptySummariesById;
        }

        const summaries = Object.values(byTeam).flat();
        if (summaries.length === 0) {
            return emptySummariesById;
        }

        const byId: Record<string, SpaceSummary> = {};
        for (const summary of summaries) {
            byId[summary.id] = summary;
        }
        return byId;
    },
);

export function isSpaceChannel(state: GlobalState, channelId: string): boolean {
    return Boolean(getSpaceSummariesById(state)[channelId]);
}

// What it takes to tell a space from a channel. A team is loaded once its summaries have arrived, which is
// when its key exists in byTeam (an empty list is a loaded team with no spaces).
export type SpaceChannelFilter = {
    enabled: boolean;
    summariesById: Record<string, SpaceSummary>;
    loadedTeamIds: Record<string, true>;
};

const disabledSpaceChannelFilter: SpaceChannelFilter = {enabled: false, summariesById: emptySummariesById, loadedTeamIds: {}};

export const getSpaceChannelFilter: (state: GlobalState) => SpaceChannelFilter = createSelector(
    'getSpaceChannelFilter',
    isSpacesEnabled,
    getSpacesByTeam,
    getSpaceSummariesById,
    (enabled, byTeam, summariesById) => {
        if (!enabled) {
            return disabledSpaceChannelFilter;
        }

        const loadedTeamIds: Record<string, true> = {};
        for (const teamId of Object.keys(byTeam)) {
            loadedTeamIds[teamId] = true;
        }
        return {enabled, summariesById, loadedTeamIds};
    },
);

// A space is not a channel to the people using it, so a list built for choosing a channel (a mention, a search
// filter, somewhere to forward to) never offers one. Until a team's summaries have loaded there is no telling
// which of its channels are spaces, so none of them are offered yet. Channels outside any team (direct and
// group messages) cannot be spaces.
export function isHiddenAsSpaceChannel(channel: Pick<Channel, 'id' | 'team_id'>, filter: SpaceChannelFilter): boolean {
    if (!filter.enabled) {
        return false;
    }
    if (filter.summariesById[channel.id]) {
        return true;
    }
    return Boolean(channel.team_id) && !filter.loadedTeamIds[channel.team_id];
}

// Returns the list it was given when nothing is dropped, including while the feature is off.
export function filterOutSpaceChannels<T extends Pick<Channel, 'id' | 'team_id'>>(channels: T[], filter: SpaceChannelFilter): T[] {
    if (!filter.enabled) {
        return channels;
    }

    const kept = channels.filter((channel) => !isHiddenAsSpaceChannel(channel, filter));
    return kept.length === channels.length ? channels : kept;
}

export function filterOutSpaces<T extends Pick<Channel, 'id' | 'team_id'>>(state: GlobalState, channels: T[]): T[] {
    return filterOutSpaceChannels(channels, getSpaceChannelFilter(state));
}

export function getSpaceSummary(state: GlobalState, spaceId: string): SpaceSummary | undefined {
    return getSpaceSummariesById(state)[spaceId];
}

// A channel belongs in the Spaces section of the sidebar, rather than in a category, when it is a space with a
// summary or when it is a child of one.
export function isChannelInSpacesSection(channel: Pick<Channel, 'id' | 'space_id'>, summariesById: Record<string, SpaceSummary>): boolean {
    return Boolean(summariesById[channel.id] || (channel.space_id && summariesById[channel.space_id]));
}

export const getMySpaceChildrenBySpaceId: (state: GlobalState) => Record<string, Channel[]> = createSelector(
    'getMySpaceChildrenBySpaceId',
    getSpaceSummariesById,

    // channels.ts reaches this file through channel_categories.ts, so these are read when the selector runs
    // rather than when the module loads.
    (state: GlobalState) => getAllChannels(state),
    (state: GlobalState) => getMyChannelMemberships(state),
    (state: GlobalState) => getCurrentTeamId(state),
    (state: GlobalState) => getCurrentChannelId(state),
    getLocaleForSorting,
    (summariesById, channels, myMembers, currentTeamId, currentChannelId, locale) => {
        if (summariesById === emptySummariesById) {
            return emptyChildren;
        }

        const bySpace: Record<string, Channel[]> = {};
        for (const channel of Object.values(channels)) {
            if (!channel.space_id || channel.team_id !== currentTeamId) {
                continue;
            }
            if (!summariesById[channel.space_id] || summariesById[channel.id]) {
                continue;
            }
            if (!Object.hasOwn(myMembers, channel.id)) {
                continue;
            }
            if (channel.delete_at !== 0 && channel.id !== currentChannelId) {
                continue;
            }

            if (!bySpace[channel.space_id]) {
                bySpace[channel.space_id] = [];
            }
            bySpace[channel.space_id].push(channel);
        }

        for (const children of Object.values(bySpace)) {
            children.sort((a, b) => a.display_name.localeCompare(b.display_name, locale, {numeric: true}));
        }

        return bySpace;
    },
);
