// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useMemo, useRef, useState} from 'react';
import {shallowEqual, useDispatch, useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {getChannelsMemberCount, searchChannels} from 'mattermost-redux/actions/channels';
import Permissions from 'mattermost-redux/constants/permissions';
import {getAllChannels, getChannelsMemberCount as getChannelsMemberCountById, getMyChannels} from 'mattermost-redux/selectors/entities/channels';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getLocaleForSorting, getSpaceSummariesById} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';

import {useDebounce} from 'hooks/useDebounce';
import Constants from 'utils/constants';

import type {GlobalState} from 'types/store';

import {getDisabledReason} from './utils';
import type {Candidate} from './utils';

const SEARCH_DEBOUNCE_MS = 300;

// Bounds the one request that fetches the member counts shown under each row. Rows past it get a
// count once a search narrows the list.
const MAX_MEMBER_COUNT_IDS = 200;

type ServerResults = {term: string; channels: Channel[]};

function isAddableType(channel: Channel) {
    return channel.type === Constants.OPEN_CHANNEL || channel.type === Constants.PRIVATE_CHANNEL;
}

function matchesTerm(channel: Channel, term: string) {
    if (!term) {
        return true;
    }
    return channel.display_name.toLowerCase().includes(term) || channel.name.toLowerCase().includes(term);
}

/**
 * The channels that can be offered for a space: the user's own channels in the team, which are
 * filtered as they type, and the public channels of the team that a debounced server search finds.
 * Spaces, direct and group messages, archived channels and the space itself are never offered. A
 * private channel only appears when the user is a member, because only those are in the user's own
 * channels.
 */
export function useSpaceCandidates(spaceId: string, searchTerm: string) {
    const dispatch = useDispatch();
    const teamId = useSelector(getCurrentTeamId);
    const myChannels = useSelector(getMyChannels);
    const allChannels = useSelector(getAllChannels);
    const summariesById = useSelector(getSpaceSummariesById);
    const locale = useSelector(getLocaleForSorting);
    const memberCounts = useSelector(getChannelsMemberCountById);

    const [serverTerm, setServerTerm] = useState('');
    const [serverResults, setServerResults] = useState<ServerResults>({term: '', channels: []});
    const latestSearch = useRef(0);
    const scheduleServerTerm = useDebounce(setServerTerm, SEARCH_DEBOUNCE_MS);

    useEffect(() => {
        scheduleServerTerm(searchTerm.trim());
    }, [searchTerm, scheduleServerTerm]);

    useEffect(() => {
        const requestId = ++latestSearch.current;
        if (!serverTerm || !teamId) {
            return;
        }

        dispatch(searchChannels(teamId, serverTerm)).then(({data}) => {
            if (latestSearch.current === requestId) {
                setServerResults({term: serverTerm, channels: data ?? []});
            }
        });
    }, [dispatch, serverTerm, teamId]);

    const term = searchTerm.trim().toLowerCase();

    const channels = useMemo(() => {
        const result: Channel[] = [];
        const seen = new Set<string>();

        const consider = (channel: Channel, publicOnly: boolean) => {
            if (seen.has(channel.id) || channel.id === spaceId || channel.delete_at !== 0 || channel.team_id !== teamId) {
                return;
            }
            if (!isAddableType(channel) || (publicOnly && channel.type !== Constants.OPEN_CHANNEL)) {
                return;
            }
            if (summariesById[channel.id]) {
                return;
            }
            seen.add(channel.id);
            result.push(channel);
        };

        for (const channel of myChannels) {
            if (matchesTerm(channel, term)) {
                consider(channel, false);
            }
        }

        if (term) {
            for (const found of serverResults.channels) {
                // The stored copy is the one that changes when a channel is added to a space. Results of
                // the previous search stay until the next arrives, so they are narrowed to the new term.
                const channel = allChannels[found.id] ?? found;
                if (matchesTerm(channel, term)) {
                    consider(channel, true);
                }
            }
        }

        return result;
    }, [myChannels, allChannels, serverResults, summariesById, spaceId, teamId, term]);

    const canManage = useSelector((state: GlobalState) => {
        const byId: Record<string, boolean> = {};
        for (const channel of channels) {
            const permission = channel.type === Constants.PRIVATE_CHANNEL ? Permissions.MANAGE_PRIVATE_CHANNEL_PROPERTIES : Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES;
            byId[channel.id] = haveIChannelPermission(state, channel.team_id, channel.id, permission);
        }
        return byId;
    }, shallowEqual);

    const candidates = useMemo<Candidate[]>(() => {
        const enabled: Candidate[] = [];
        const disabled: Candidate[] = [];
        for (const channel of channels) {
            const disabledReason = getDisabledReason(channel, spaceId, summariesById, Boolean(canManage[channel.id]));
            (disabledReason ? disabled : enabled).push({channel, disabledReason});
        }

        const byName = (a: Candidate, b: Candidate) => a.channel.display_name.localeCompare(b.channel.display_name, locale, {numeric: true});
        return [...enabled.sort(byName), ...disabled.sort(byName)];
    }, [channels, canManage, spaceId, summariesById, locale]);

    const requestedCounts = useRef(new Set<string>());
    const countIdsKey = candidates.
        filter((candidate) => !candidate.disabledReason).
        slice(0, MAX_MEMBER_COUNT_IDS).
        map((candidate) => candidate.channel.id).
        join(',');

    useEffect(() => {
        const ids = countIdsKey ? countIdsKey.split(',').filter((id) => !requestedCounts.current.has(id)) : [];
        if (ids.length === 0) {
            return;
        }
        for (const id of ids) {
            requestedCounts.current.add(id);
        }
        dispatch(getChannelsMemberCount(ids));
    }, [dispatch, countIdsKey]);

    const isSearching = Boolean(serverTerm) && serverResults.term !== serverTerm;

    return {candidates, memberCounts, isSearching};
}
