// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useMemo} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {fetchMissingSpaces} from 'mattermost-redux/actions/spaces';
import {
    getAllDirectChannels,
    getChannelsInAllTeams,
    getMyChannelMemberships,
} from 'mattermost-redux/selectors/entities/channels';
import {filterOutSpaceChannels, getSpaceChannelFilter} from 'mattermost-redux/selectors/entities/spaces';
import {getTeams} from 'mattermost-redux/selectors/entities/teams';

// useFilterableChannels lists the channels the mentions panel can be filtered down to: the ones the
// user belongs to, narrowed to a team when one is selected. Direct and group messages belong to no
// team, so they stay in the list whichever team is selected.
export default function useFilterableChannels(teamId: string | null): Channel[] {
    const channelsInAllTeams = useSelector(getChannelsInAllTeams);
    const directChannels = useSelector(getAllDirectChannels);
    const myMemberships = useSelector(getMyChannelMemberships);
    const spaceFilter = useSelector(getSpaceChannelFilter);
    const dispatch = useDispatch();

    // Channels of a team are left out until its space summaries have loaded, so a failed load is retried.
    useEffect(() => {
        dispatch(fetchMissingSpaces());
    }, [dispatch]);

    return useMemo(() => {
        const inTeams = teamId ? channelsInAllTeams.filter((channel) => channel.team_id === teamId) : channelsInAllTeams;

        return filterOutSpaceChannels([...inTeams, ...directChannels], spaceFilter).
            filter((channel) => Object.hasOwn(myMemberships, channel.id)).
            filter((channel) => channel.delete_at === 0);
    }, [channelsInAllTeams, directChannels, myMemberships, spaceFilter, teamId]);
}

// useTeamNames maps team id to display name, for labelling a channel whose name alone is ambiguous
// across teams.
export function useTeamNames(): Record<string, string> {
    const teams = useSelector(getTeams);

    return useMemo(() => {
        const names: Record<string, string> = {};
        for (const team of Object.values(teams)) {
            names[team.id] = team.display_name;
        }
        return names;
    }, [teams]);
}
