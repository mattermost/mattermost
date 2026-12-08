// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';

import type {Channel} from '@mattermost/types/channels';

import {logError} from 'mattermost-redux/actions/errors';
import {fetchMissingSpaces} from 'mattermost-redux/actions/spaces';
import {Permissions} from 'mattermost-redux/constants';
import {
    getChannelsInCurrentTeam,
} from 'mattermost-redux/selectors/entities/channels';
import {getMyChannelMemberships} from 'mattermost-redux/selectors/entities/common';
import {getCurrentUserLocale} from 'mattermost-redux/selectors/entities/i18n';
import {haveIChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {filterOutSpaces} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentTeamId} from 'mattermost-redux/selectors/entities/teams';
import type {ActionResult} from 'mattermost-redux/types/actions';
import {sortChannelsByTypeAndDisplayName} from 'mattermost-redux/utils/channel_utils';

import store from 'stores/redux_store';

import ChannelTypeIcon from 'components/channel_type_icon';
import usePrefixedIds from 'components/common/hooks/usePrefixedIds';

import {Constants} from 'utils/constants';

import Provider from './provider';
import type {ResultsCallback} from './provider';
import {SuggestionContainer} from './suggestion';
import type {SuggestionProps} from './suggestion';

interface WrappedChannel {
    channel: Channel;
    name: Channel['name'];
    deactivated: boolean;
    type: Channel['type'];
}

type ChannelSearchFunction = (teamId: string, channelPrefix: string) => Promise<ActionResult>;

export const SearchChannelWithPermissionsSuggestion = React.forwardRef<HTMLLIElement, SuggestionProps<WrappedChannel>>((props, ref) => {
    const {formatMessage} = useIntl();

    const {id, item} = props;
    const channel = item.channel;
    const channelIsArchived = channel.delete_at && channel.delete_at !== 0;

    const displayName = channel.display_name;

    const ids = usePrefixedIds(id, {
        name: null,
        channelType: null,
    });

    let ariaLabel: string;
    if (channelIsArchived) {
        ariaLabel = formatMessage({id: 'suggestion.archived_channel', defaultMessage: 'Archived channel'});
    } else if (channel.type === Constants.OPEN_CHANNEL) {
        ariaLabel = formatMessage({id: 'suggestion.public_channel', defaultMessage: 'Public channel'});
    } else {
        ariaLabel = formatMessage({id: 'suggestion.private_channel', defaultMessage: 'Private channel'});
    }

    return (
        <SuggestionContainer
            ref={ref}
            {...props}
            aria-labelledby={ids.name}
            aria-describedby={ids.channelType}
        >
            <span
                id={ids.channelType}
                className='suggestion-list__icon suggestion-list__icon--large'
                aria-label={ariaLabel}
            >
                <ChannelTypeIcon
                    channel={channel}
                    className='icon--no-spacing'
                />
            </span>
            <div className='suggestion-list__ellipsis'>
                <span
                    id={ids.name}
                    data-testid='suggestion-list__main'
                    className='suggestion-list__main'
                >
                    {displayName}
                </span>
            </div>
        </SuggestionContainer>
    );
});
SearchChannelWithPermissionsSuggestion.displayName = 'SearchChannelWithPermissionsSuggestion';

let prefix = '';

function channelSearchSorter(wrappedA: WrappedChannel, wrappedB: WrappedChannel) {
    const aIsArchived = wrappedA.channel.delete_at ? wrappedA.channel.delete_at !== 0 : false;
    const bIsArchived = wrappedB.channel.delete_at ? wrappedB.channel.delete_at !== 0 : false;
    if (aIsArchived && !bIsArchived) {
        return 1;
    } else if (!aIsArchived && bIsArchived) {
        return -1;
    }

    const locale = getCurrentUserLocale(store.getState());

    const a = wrappedA.channel;
    const b = wrappedB.channel;

    const aDisplayName = a.display_name.toLowerCase();
    const bDisplayName = b.display_name.toLowerCase();

    const aStartsWith = aDisplayName.startsWith(prefix);
    const bStartsWith = bDisplayName.startsWith(prefix);
    if (aStartsWith && bStartsWith) {
        return sortChannelsByTypeAndDisplayName(locale, a, b);
    } else if (!aStartsWith && !bStartsWith) {
        return sortChannelsByTypeAndDisplayName(locale, a, b);
    } else if (aStartsWith) {
        return -1;
    }

    return 1;
}

export default class SearchChannelWithPermissionsProvider extends Provider {
    autocompleteChannelsForSearch: ChannelSearchFunction;

    constructor(channelSearchFunc: ChannelSearchFunction) {
        super();
        this.autocompleteChannelsForSearch = channelSearchFunc;
    }

    makeChannelSearchFilter(channelPrefix: string) {
        const channelPrefixLower = channelPrefix.toLowerCase();

        return (channel: Channel) => {
            const state = store.getState();
            const channelId = channel.id;
            const teamId = getCurrentTeamId(state);

            const searchString = channel.display_name;

            if (channel.type === Constants.OPEN_CHANNEL &&
                haveIChannelPermission(state, teamId, channelId, Permissions.MANAGE_PUBLIC_CHANNEL_MEMBERS)) {
                return searchString.toLowerCase().includes(channelPrefixLower);
            } else if (channel.type === Constants.PRIVATE_CHANNEL &&
                haveIChannelPermission(state, teamId, channelId, Permissions.MANAGE_PRIVATE_CHANNEL_MEMBERS)) {
                return searchString.toLowerCase().includes(channelPrefixLower);
            }

            return false;
        };
    }

    handlePretextChanged(channelPrefix: string, resultsCallback: ResultsCallback<WrappedChannel>) {
        if (channelPrefix) {
            prefix = channelPrefix;
            this.startNewRequest(channelPrefix);
            const state = store.getState();

            // Channels of a team are left out until its space summaries have loaded, so a failed load is retried here.
            store.dispatch(fetchMissingSpaces());

            // Dispatch suggestions for local data
            const channels = filterOutSpaces(state, getChannelsInCurrentTeam(state));
            this.formatChannelsAndDispatch(channelPrefix, resultsCallback, channels);

            this.debounceServerRequest(() => this.fetchChannels(channelPrefix, resultsCallback));
        } else {
            this.cancelServerRequest();
        }

        return true;
    }

    async fetchChannels(channelPrefix: string, resultsCallback: ResultsCallback<WrappedChannel>) {
        const state = store.getState();
        const teamId = getCurrentTeamId(state);
        if (!teamId) {
            return;
        }

        const channelsAsync = this.autocompleteChannelsForSearch(teamId, channelPrefix);

        let channelsFromServer: Channel[] = [];
        try {
            const {data} = await channelsAsync;
            channelsFromServer = data ?? [];
        } catch (err) {
            store.dispatch(logError(err));
        }

        if (this.shouldCancelDispatch(channelPrefix)) {
            return;
        }

        const channels = filterOutSpaces(state, getChannelsInCurrentTeam(state).concat(channelsFromServer));
        this.formatChannelsAndDispatch(channelPrefix, resultsCallback, channels);
    }

    formatChannelsAndDispatch(channelPrefix: string, resultsCallback: ResultsCallback<WrappedChannel>, allChannels: Channel[]) {
        const channels = [];

        const state = store.getState();

        const members = getMyChannelMemberships(state);

        if (this.shouldCancelDispatch(channelPrefix)) {
            return;
        }

        const completedChannels: Record<Channel['id'], boolean> = {};

        const channelFilter = this.makeChannelSearchFilter(channelPrefix);

        for (const channel of allChannels) {
            if (completedChannels[channel.id]) {
                continue;
            }

            if (channelFilter(channel)) {
                const newChannel = Object.assign({}, channel);

                const wrappedChannel = {channel: newChannel, name: newChannel.name, deactivated: false, type: newChannel.type};
                if (!members[channel.id]) {
                    continue;
                } else if (channel.type !== Constants.OPEN_CHANNEL && channel.type !== Constants.PRIVATE_CHANNEL) {
                    continue;
                }
                completedChannels[channel.id] = true;
                channels.push(wrappedChannel);
            }
        }

        const channelNames = channels.
            sort(channelSearchSorter).
            map((wrappedChannel) => wrappedChannel.channel.name);

        resultsCallback({
            matchedPretext: channelPrefix,
            terms: channelNames,
            items: channels,
            component: SearchChannelWithPermissionsSuggestion,
        });
    }
}
