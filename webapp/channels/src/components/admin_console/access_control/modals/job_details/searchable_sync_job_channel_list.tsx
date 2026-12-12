// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useRef, useEffect, type JSX} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import type {MessageValue, NoMessageValues} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {EmptyState} from '@mattermost/compass-ui/components/empty-state';
import SearchIllustration from '@mattermost/compass-ui/illustrations/search';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';
import type {IDMappedObjects} from '@mattermost/types/utilities';

import {ChannelIcon} from 'components/channel_type_icon';
import LoadingScreen from 'components/loading_screen';
import QuickInput from 'components/quick_input';

import Constants from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import type {ChannelMembersSyncResults} from '../user_sync/user_sync_modal';

export type SyncResults = {
    [channelId: string]: ChannelMembersSyncResults;
};

interface Props {
    channels: Channel[];
    teams: IDMappedObjects<Team>;
    channelsPerPage: number;
    nextPage: (page: number) => void;
    isSearch: boolean;

    // The search term the parent is filtering by. The list remounts when its tab is switched, so
    // without this its local copy would reset to '' while the parent's filter still applies.
    searchTerm?: string;
    search: (term: string) => void;
    onViewDetails?: (channelId: string, channelName: string, results: ChannelMembersSyncResults) => void;
    noResultsText: JSX.Element;
    loading?: boolean;
    syncResults: SyncResults;
}

const SearchableSyncJobChannelList = (props: Props) => {
    const intl = useIntl();
    const [page, setPage] = useState(0);
    const [nextDisabled, setNextDisabled] = useState(false);
    const [channelSearchValue, setChannelSearchValue] = useState(props.searchTerm ?? '');
    const [isSearch, setIsSearch] = useState(props.isSearch);

    const channelListScroll = useRef<HTMLDivElement>(null);

    // Handle getDerivedStateFromProps
    useEffect(() => {
        setIsSearch(props.isSearch);
        if (props.isSearch && !isSearch) {
            setPage(0);
        }
    }, [props.isSearch, isSearch]);

    // Handle componentDidMount and componentWillUnmount
    useEffect(() => {
        document.addEventListener('keydown', onKeyDown);

        return () => {
            document.removeEventListener('keydown', onKeyDown);
        };
    }, []);

    const onKeyDown = (e: KeyboardEvent) => {
        const target = e.target as HTMLElement;
        const isEnterKeyPressed = isKeyPressed(e, Constants.KeyCodes.ENTER);
        if (isEnterKeyPressed && (e.shiftKey || e.ctrlKey || e.altKey)) {
            return;
        }
        if (isEnterKeyPressed && target?.classList.contains('more-modal__row')) {
            target.click();
        }
    };

    const handleRowClick = (channel: Channel) => {
        if (props.onViewDetails && props.syncResults[channel.id]) {
            props.onViewDetails(channel.id, channel.display_name, props.syncResults[channel.id]);
        }
    };

    const createChannelRow = (channel: Channel) => {
        const ariaLabel = `${channel.display_name}, ${channel.purpose}`.toLowerCase();

        const channelTypeIcon = (
            <ChannelIcon
                channel={channel}
                size={18}
            />);

        const team = props.teams[channel.team_id];

        const channelMoreInfoContainer = team ? (
            <div
                id='channelMoreInfoContainer'
                aria-label={`${team.display_name}`}
            >
                <span className='more-modal__description'>{`${team.display_name}`}</span>
            </div>
        ) : null;

        const channelSyncData = props.syncResults[channel.id];
        const syncChangesDisplay = channelSyncData ? (
            <div className='changes-cell'>
                <span className='changes-summary'>
                    <span className='added'>
                        {'+' + (channelSyncData.MembersAdded?.length || 0)}
                    </span>
                    {' / '}
                    <span className='removed'>
                        {'-' + (channelSyncData.MembersRemoved?.length || 0)}
                    </span>
                </span>
            </div>
        ) : null;

        return (
            <div
                className='more-modal__row job-sync-row'
                key={channel.id}
                id={`ChannelRow-${channel.name}`}
                data-testid={`ChannelRow-${channel.name}`}
                aria-label={ariaLabel}
                onClick={() => handleRowClick(channel)}
                tabIndex={0}
            >
                <div className='more-modal__details'>
                    <div className='style--none more-modal__name'>
                        {channelTypeIcon}
                        <span id='channelName'>{channel.display_name}</span>
                    </div>
                    {team && channelMoreInfoContainer}
                </div>
                <div className='more-modal__actions'>
                    {syncChangesDisplay}
                </div>
            </div>
        );
    };

    const nextPage = (e: React.MouseEvent) => {
        e.preventDefault();
        setPage(page + 1);
        setNextDisabled(true);
        props.nextPage(page + 1);
        channelListScroll.current?.scrollTo({top: 0});
    };

    const previousPage = (e: React.MouseEvent) => {
        e.preventDefault();
        setPage(page - 1);
        channelListScroll.current?.scrollTo({top: 0});
    };

    const handleChange = (e?: React.FormEvent<HTMLInputElement>) => {
        if (e?.currentTarget) {
            setChannelSearchValue(e.currentTarget.value);
            props.search(e.currentTarget.value);
        }
    };

    const handleClear = () => {
        setChannelSearchValue('');
        props.search('');
    };

    const getEmptyStateMessage = () => {
        if (channelSearchValue) {
            return (
                <FormattedMessage
                    id='more_channels.noMore'
                    defaultMessage='No results for "{text}"'
                    values={{text: channelSearchValue}}
                />
            );
        }

        return (
            <FormattedMessage
                id='admin.jobTable.syncResults.noChanges'
                defaultMessage='No channels were affected by this job.'
            />
        );
    };

    const channels = props.channels;
    let listContent;
    let nextButton;
    let previousButton;

    if (props.loading && channels.length === 0) {
        listContent = <LoadingScreen/>;
    } else if (channels.length === 0) {
        listContent = (
            <div
                className='sync-job-empty-state'
                aria-label={channelSearchValue.length > 0 ? intl.formatMessage(messages.noMore, {text: channelSearchValue}) : intl.formatMessage(messages.noChanges)}
            >
                <EmptyState
                    illustration={{
                        'aria-label': '',
                        children: <SearchIllustration/>,
                    }}
                    title={getEmptyStateMessage()}
                    description={channelSearchValue.length > 0 ? props.noResultsText : undefined}
                />
            </div>
        );
    } else {
        const pageStart = page * props.channelsPerPage;
        const pageEnd = pageStart + props.channelsPerPage;
        const channelsToDisplay = props.channels.slice(pageStart, pageEnd);
        listContent = channelsToDisplay.map(createChannelRow);

        if (channelsToDisplay.length >= props.channelsPerPage && pageEnd < props.channels.length) {
            nextButton = (
                <Button
                    emphasis='tertiary'
                    size='small'
                    className='filter-control filter-control__next'
                    onClick={nextPage}
                    disabled={nextDisabled}
                    aria-label={intl.formatMessage({id: 'more_channels.next', defaultMessage: 'Next'})}
                >
                    <FormattedMessage
                        id='more_channels.next'
                        defaultMessage='Next'
                    />
                </Button>
            );
        }

        if (page > 0) {
            previousButton = (
                <Button
                    emphasis='tertiary'
                    size='small'
                    className='filter-control filter-control__prev'
                    onClick={previousPage}
                    aria-label={intl.formatMessage({id: 'more_channels.prev', defaultMessage: 'Previous'})}
                >
                    <FormattedMessage
                        id='more_channels.prev'
                        defaultMessage='Previous'
                    />
                </Button>
            );
        }
    }

    const input = (
        <div className='filter-row'>
            <span
                id='searchIcon'
                aria-hidden='true'
            >
                <i className='icon icon-magnify'/>
            </span>
            <QuickInput
                id='searchChannelsTextbox'
                className='form-control filter-textbox'
                placeholder={intl.formatMessage({id: 'filtered_channels_list.search', defaultMessage: 'Search channels'})}
                onInput={handleChange}
                clearable={true}
                onClear={handleClear}
                value={channelSearchValue}
                aria-label={intl.formatMessage({id: 'filtered_channels_list.search', defaultMessage: 'Search channels'})}
            />
        </div>
    );

    let channelCountLabel;
    if (channels.length === 0) {
        channelCountLabel = intl.formatMessage({id: 'more_channels.count_zero', defaultMessage: '0 Results'});
    } else if (channels.length === 1) {
        channelCountLabel = intl.formatMessage({id: 'more_channels.count_one', defaultMessage: '1 Result'});
    } else if (channels.length > 1) {
        channelCountLabel = intl.formatMessage(messages.channelCount, {count: channels.length});
    } else {
        channelCountLabel = intl.formatMessage({id: 'more_channels.count_zero', defaultMessage: '0 Results'});
    }

    return (
        <div className='filtered-user-list'>
            {input}
            <div className='more-modal__dropdown'>
                <span className='sync-job-channel-count-label'>
                    {channelCountLabel}
                </span>
            </div>
            <div
                role='search'
                className='more-modal__list'
                tabIndex={-1}
            >
                <div
                    id='moreChannelsList'
                    tabIndex={-1}
                    ref={channelListScroll}
                >
                    {listContent}
                </div>
            </div>
            <div className='filter-controls'>
                {previousButton}
                {nextButton}
            </div>
        </div>
    );
};

const messages = defineMessages<{readonly channelCount: {readonly count: MessageValue}; readonly noMore: {readonly text: MessageValue}; readonly noChanges: NoMessageValues}>({
    channelCount: {
        id: 'more_channels.count',
        defaultMessage: '{count} Results',
    },
    noMore: {
        id: 'more_channels.noMore',
        defaultMessage: 'No results for "{text}"',
    },
    noChanges: {
        id: 'admin.jobTable.syncResults.noChanges',
        defaultMessage: 'No channels were affected by this job.',
    },
});

export default SearchableSyncJobChannelList;
