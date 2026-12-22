// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useCallback, useEffect, useRef, useState, type JSX} from 'react';
import {useIntl, FormattedMessage, defineMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import type {FileSearchResultItem as FileSearchResultItemType} from '@mattermost/types/files';
import type {Post} from '@mattermost/types/posts';

import {debounce} from 'mattermost-redux/actions/helpers';
import {getCurrentChannel} from 'mattermost-redux/selectors/entities/channels';
import {getConfig} from 'mattermost-redux/selectors/entities/general';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';
import {isDateLine, getDateForDateLine} from 'mattermost-redux/utils/post_list';

import {getFilesDropdownPluginMenuItems} from 'selectors/plugins';
import {getExplicitSearchTeam, getMentionFilters, getSearchTeam} from 'selectors/rhs';

import Scrollbars from 'components/common/scrollbars';
import FileSearchResultItem from 'components/file_search_results';
import NoResultsIndicator from 'components/no_results_indicator/no_results_indicator';
import {NoResultsVariant} from 'components/no_results_indicator/types';
import DateSeparator from 'components/post_view/date_separator';
import {getSearchPopoutTitle} from 'components/rhs_search_popout/title';
import type {SearchFilterType} from 'components/search/types';
import SearchHint from 'components/search_hint/search_hint';
import SearchResultsHeader from 'components/search_results_header';
import LoadingSpinner from 'components/widgets/loading/loading_spinner';
import LoadingWrapper from 'components/widgets/loading/loading_wrapper';

import {searchHintOptions, DataSearchTypes, RHSStates} from 'utils/constants';
import {canSearchFiles} from 'utils/file_utils';
import {hasMentionFilters, mentionFiltersToSearchParams} from 'utils/mention_search';
import {popoutRhsSearch} from 'utils/popouts/popout_windows';

import type {RhsState, SearchType} from 'types/store/rhs';

import FilesFilterMenu from './files_filter_menu';
import MentionFiltersButton, {MentionFilterChips} from './mention_filters';
import MessageOrFileSelector from './messages_or_files_selector';
import PostSearchResultsItem from './post_search_results_item';
import SearchLimitsBanner from './search_limits_banner';

import type {OwnProps, PropsFromRedux} from './index';

import './search_results.scss';

const GET_MORE_BUFFER = 30;

export type Props = OwnProps & PropsFromRedux & {
    channelDisplayName?: string;
    crossTeamSearchEnabled: boolean;
    isCard?: boolean;
    isChannelFiles: boolean;
    isFlaggedPosts: boolean;
    isMentionSearch: boolean;
    isOpened?: boolean;
    isSideBarExpanded: boolean;
    searchFilterType: SearchFilterType;
    searchType: SearchType;

    getMoreFilesForSearch: () => void;
    getMorePostsForSearch: () => void;
    handleSearchHintSelection?: () => void;
    setSearchFilterType: (filterType: SearchFilterType) => void;
    updateSearchTeam: (teamId: string) => void;
    updateSearchTerms: (terms: string) => void;
};

interface NoResultsProps {
    variant: NoResultsVariant;
    titleValues?: Record<string, React.ReactNode>;
    subtitleValues?: Record<string, React.ReactNode>;
}

const SearchResults: React.FC<Props> = (props: Props): JSX.Element => {
    const scrollbars = useRef<HTMLDivElement>(null);
    const [searchType, setSearchType] = useState<string>(props.searchType);
    const filesDropdownPluginMenuItems = useSelector(getFilesDropdownPluginMenuItems);
    const config = useSelector(getConfig);
    const currentChannel = useSelector(getCurrentChannel);
    const currentTeam = useSelector(getCurrentTeam);
    const searchTeamId = useSelector(getSearchTeam);
    const explicitSearchTeamId = useSelector(getExplicitSearchTeam);
    const mentionFilters = useSelector(getMentionFilters);
    const intl = useIntl();

    useEffect(() => {
        if (props.searchFilterType !== 'all') {
            props.setSearchFilterType('all');
        }
        setSearchType(props.searchType);
        scrollbars.current?.scrollTo({top: 0});
    }, [props.searchTerms]);

    useEffect(() => {
        setSearchType(props.searchSelectedType);
    }, [props.searchSelectedType]);

    useEffect(() => {
        // reset search type when switching views
        setSearchType(props.searchType);
    }, [props.isFlaggedPosts, props.isPinnedPosts, props.isMentionSearch]);

    // Servers that report has_next say whether another page exists. Older servers don't.
    const isFilesView = searchType === DataSearchTypes.FILES_SEARCH_TYPE || props.isChannelFiles;
    const hasNextReported = typeof (isFilesView ? props.searchFilesHasNext : props.searchHasNext) === 'boolean';

    // Channel files only page when the server reports has_next, since an older server can't say when to stop.
    const canLoadMore = !props.isFlaggedPosts && !props.isPinnedPosts && (!props.isChannelFiles || typeof props.searchFilesHasNext === 'boolean');

    useEffect(() => {
        // after the first page of search results, an older server gives no way to
        // know if the search has more results to return, so we search
        // for the second page and stop if it yields no results
        if (props.searchPage === 0 && !props.isChannelFiles && !props.isSearchingTerm && typeof props.searchHasNext === 'undefined') {
            setTimeout(() => {
                props.getMorePostsForSearch();
            }, 100);
        }
    }, [props.searchPage, props.searchTerms, props.isSearchingTerm]);

    useEffect(() => {
        // the same for files, once their first page has arrived
        if (props.searchFilesPage === 0 && !props.isChannelFiles && !props.isSearchingFiles && typeof props.searchFilesHasNext === 'undefined') {
            setTimeout(() => {
                props.getMoreFilesForSearch();
            }, 100);
        }
    }, [props.searchFilesPage, props.searchTerms, props.isSearchingFiles]);

    const handleScroll = (): void => {
        const isFetching = isFilesView ? props.isSearchingFiles : props.isSearchingTerm || props.isSearchGettingMore;
        if (canLoadMore && !isFetching) {
            const scrollHeight = scrollbars.current?.scrollHeight || 0;
            const scrollTop = scrollbars.current?.scrollTop || 0;
            const clientHeight = scrollbars.current?.clientHeight || 0;
            if ((scrollTop + clientHeight + GET_MORE_BUFFER) >= scrollHeight) {
                if (isFilesView) {
                    loadMoreFiles();
                } else {
                    loadMorePosts();
                }
            }
        }
    };

    // Results too short to fill the panel can't be scrolled, so when the server says more exist, ask for
    // them now. Checked after every page, even one that added no rows, and whenever the panel is resized.
    const loadMoreIfShort = useRef<() => void>(undefined);
    loadMoreIfShort.current = () => {
        if (hasNextReported && scrollbars.current?.clientHeight) {
            handleScroll();
        }
    };

    useEffect(() => {
        loadMoreIfShort.current?.();
    }, [props.searchPage, props.searchFilesPage, props.isSearchAtEnd, props.isSearchFilesAtEnd, searchType, hasNextReported]);

    useEffect(() => {
        const el = scrollbars.current;
        if (!el) {
            return undefined;
        }
        const observer = new ResizeObserver(() => loadMoreIfShort.current?.());
        observer.observe(el);
        return () => observer.disconnect();
    }, []);

    const setSearchTeam = (teamId: string): void => {
        props.updateSearchTeam(teamId);
    };

    const loadMorePosts = debounce(
        () => {
            props.getMorePostsForSearch();
        },
        100,
        false,
        (): void => {},
    );

    const loadMoreFiles = debounce(
        () => {
            props.getMoreFilesForSearch();
        },
        100,
        false,
        (): void => {},
    );

    const {
        results,
        fileResults,
        searchTerms,
        isCard = false,
        isSearchAtEnd,
        isSearchFilesAtEnd,
        isSearchTruncated,
        isSearchFilesTruncated,
        isSearchingTerm,
        isFlaggedPosts,
        isSearchingFlaggedPost,
        isPinnedPosts,
        isChannelFiles,
        isSearchingPinnedPost,
        isSideBarExpanded,
        isMentionSearch,
        isOpened = false,
        updateSearchTerms,
        handleSearchHintSelection,
        searchFilterType,
        setSearchFilterType,
    } = props;

    const noResults = (!results || !Array.isArray(results) || results.length === 0);
    const noFileResults = (!fileResults || !Array.isArray(fileResults) || fileResults.length === 0);

    // The `results` prop is typed as `Array<Post | string>`. Strings are
    // non-Post entries (date separators injected by
    // makeAddDateSeparatorsForSearchResults), so the messages counter only
    // counts the non-string entries. Otherwise the count is inflated by one
    // per date group (see MM-67904).
    const messagesCount = Array.isArray(results) ? results.filter((item) => typeof item !== 'string').length : 0;
    const isLoading = isSearchingTerm || isSearchingFlaggedPost || isSearchingPinnedPost || !isOpened;
    const isAtEnd = (searchType === DataSearchTypes.MESSAGES_SEARCH_TYPE && !isChannelFiles && isSearchAtEnd) || (isFilesView && isSearchFilesAtEnd);
    const showLoadMore = !isAtEnd && canLoadMore;
    const isTruncated = isFilesView ? isSearchFilesTruncated : isSearchTruncated;
    const showTruncatedHint = isAtEnd && isTruncated && !isFlaggedPosts && !isPinnedPosts;
    const isMessagesSearch = (!isFlaggedPosts && !isMentionSearch && !isCard && !isPinnedPosts && !isChannelFiles);

    let contentItems;
    let loadingMorePostsComponent;

    let sortedResults: any = results;

    let titleDescriptor;
    const noResultsProps: NoResultsProps = {
        variant: NoResultsVariant.Search,
    };

    if (isMentionSearch) {
        noResultsProps.variant = hasMentionFilters(mentionFilters, explicitSearchTeamId) ? NoResultsVariant.MentionsFiltered : NoResultsVariant.Mentions;

        titleDescriptor = defineMessage({
            id: 'search_header.title2',
            defaultMessage: 'Recent Mentions',
        });
    } else if (isFlaggedPosts) {
        noResultsProps.variant = NoResultsVariant.FlaggedPosts;
        noResultsProps.subtitleValues = {buttonText: <strong>{
            intl.formatMessage({
                id: 'flag_post.flag',
                defaultMessage: 'Save Message'},
            )}</strong>};
        titleDescriptor = defineMessage({
            id: 'search_header.title3',
            defaultMessage: 'Saved messages',
        });
    } else if (isPinnedPosts) {
        noResultsProps.variant = NoResultsVariant.PinnedPosts;
        noResultsProps.subtitleValues = {text: <strong>{
            intl.formatMessage({
                id: 'post_info.pin',
                defaultMessage: 'Pin to Channel',
            })}</strong>};

        sortedResults = [...results];

        titleDescriptor = defineMessage({
            id: 'search_header.pinnedMessages',
            defaultMessage: 'Pinned messages',
        });
    } else if (isChannelFiles) {
        if (searchFilterType === 'all') {
            noResultsProps.variant = NoResultsVariant.ChannelFiles;
        } else {
            noResultsProps.variant = NoResultsVariant.ChannelFilesFiltered;
        }

        titleDescriptor = defineMessage({
            id: 'search_header.channelFiles',
            defaultMessage: 'Files',
        });
    } else if (isCard) {
        titleDescriptor = defineMessage({
            id: 'search_header.title5',
            defaultMessage: 'Extra Information',
        });
    } else if (!searchTerms && noResults && noFileResults) {
        titleDescriptor = defineMessage({
            id: 'search_header.search',
            defaultMessage: 'Search',
        });
    } else if (searchType === DataSearchTypes.FILES_SEARCH_TYPE && !isChannelFiles) {
        noResultsProps.variant = NoResultsVariant.Files;
        noResultsProps.titleValues = {searchTerm: `${searchTerms}`};
        titleDescriptor = defineMessage({
            id: 'search_header.results',
            defaultMessage: 'Search Results',
        });
    } else {
        noResultsProps.titleValues = {channelName: `${searchTerms}`};

        titleDescriptor = defineMessage({
            id: 'search_header.results',
            defaultMessage: 'Search Results',
        });
    }

    const formattedTitle = intl.formatMessage(titleDescriptor);

    // An older server only reveals that more results exist once a later page has been fetched.
    const formatCounter = (count: number, atEnd: boolean, hasNext: boolean | undefined, page: number | undefined): string => {
        if (atEnd || (typeof hasNext === 'undefined' && !page)) {
            return `${count}`;
        }
        return `${count}+`;
    };

    const handleOptionSelection = (term: string): void => {
        handleSearchHintSelection?.();
        updateSearchTerms(term);
    };

    const newWindowHandler = useCallback(() => {
        let mode: NonNullable<RhsState> = RHSStates.SEARCH;
        if (isMentionSearch) {
            mode = RHSStates.MENTION;
        } else if (isFlaggedPosts) {
            mode = RHSStates.FLAG;
        } else if (isPinnedPosts) {
            mode = RHSStates.PIN;
        } else if (isChannelFiles) {
            mode = RHSStates.CHANNEL_FILES;
        }

        const needsChannel = isPinnedPosts || isChannelFiles;
        const popoutTitle = getSearchPopoutTitle(mode);

        // Recent mentions search every team unless the panel was scoped to one, so the popout is
        // told the team the search actually ran against rather than the team being looked at, and
        // is handed the filters it has no other way of knowing about.
        popoutRhsSearch(
            intl.formatMessage(popoutTitle, {serverName: '{serverName}', channelName: '{channelName}', searchTerms}),
            currentTeam?.name ?? '',
            searchTerms,
            mode,
            searchType as SearchType,
            needsChannel ? currentChannel?.name : undefined,
            isMentionSearch ? (explicitSearchTeamId ?? '') : searchTeamId,
            isMentionSearch ? mentionFiltersToSearchParams(mentionFilters) : undefined,
        );
    }, [isMentionSearch, isFlaggedPosts, isPinnedPosts, isChannelFiles, intl, searchTerms, searchType, currentTeam?.name, currentChannel?.name, searchTeamId, explicitSearchTeamId, mentionFilters]);

    switch (true) {
    case isLoading:
        contentItems = (
            <div className='sidebar--right__subheader a11y__section'>
                <div className='sidebar--right__loading'>
                    <LoadingWrapper text={defineMessage({id: 'search_header.loading', defaultMessage: 'Searching...'})}/>
                </div>
            </div>
        );
        break;
    case (noResults && !searchTerms && !isMentionSearch && !isPinnedPosts && !isFlaggedPosts && !isChannelFiles):
        contentItems = (
            <div className='sidebar--right__subheader search__hints a11y__section'>
                <SearchHint
                    onOptionSelected={handleOptionSelection}
                    options={searchHintOptions}
                />
            </div>
        );
        break;
    case noResults && (searchType === DataSearchTypes.MESSAGES_SEARCH_TYPE && !isChannelFiles):
        contentItems = (
            <div
                className={classNames([
                    'sidebar--right__subheader a11y__section',
                    {'sidebar-expanded': isSideBarExpanded},
                ])}
                aria-live='polite'
            >
                <NoResultsIndicator
                    {...noResultsProps}
                />
            </div>
        );
        break;
    case noFileResults && (searchType === DataSearchTypes.FILES_SEARCH_TYPE || isChannelFiles):
        contentItems = (
            <div
                className={classNames([
                    'sidebar--right__subheader a11y__section',
                    {'sidebar-expanded': isSideBarExpanded},
                ])}
                aria-live='polite'
            >
                <NoResultsIndicator
                    {...noResultsProps}
                />
            </div>
        );
        break;
    default:
        if (searchType === DataSearchTypes.FILES_SEARCH_TYPE || isChannelFiles) {
            sortedResults = fileResults;
        }

        contentItems = sortedResults.map((item: string | Post | FileSearchResultItemType, index: number) => {
            if (searchType === DataSearchTypes.MESSAGES_SEARCH_TYPE && !props.isChannelFiles) {
                if (typeof item === 'string' && isDateLine(item)) {
                    const date = getDateForDateLine(item);
                    return (
                        <DateSeparator
                            key={date}
                            date={date}
                        />
                    );
                }

                const post = item as Post;
                return (
                    <PostSearchResultsItem
                        key={post.id}
                        post={post}
                        matches={props.matches[post.id]}
                        searchTerm={searchTerms}
                        isFlaggedPosts={props.isFlaggedPosts}
                        isMentionSearch={props.isMentionSearch}
                        isPinnedPosts={props.isPinnedPosts}
                        a11yIndex={index}
                    />
                );
            }
            return (
                <FileSearchResultItem
                    key={(item as FileSearchResultItemType).id}
                    channelId={(item as FileSearchResultItemType).channel_id}
                    fileInfo={item as FileSearchResultItemType}
                    teamName={props.currentTeamName}
                    pluginMenuItems={filesDropdownPluginMenuItems}
                />
            );
        });

        if (showLoadMore) {
            loadingMorePostsComponent = (
                <div className='loading-screen'>
                    <div className='loading__content'>
                        <LoadingSpinner/>
                    </div>
                </div>
            );
        } else if (showTruncatedHint) {
            loadingMorePostsComponent = (
                <div className='SearchResults__truncated'>
                    <FormattedMessage
                        id='search_results.truncated'
                        defaultMessage='Showing the first {count, number} results. Refine your search to see more.'
                        description='Shown below the last search result when more results matched than the server can page through. {count} is the number of results shown.'
                        values={{count: isFilesView ? fileResults.length : messagesCount}}
                    />
                </div>
            );
        }
    }

    return (
        <div
            id='searchContainer'
            className='SearchResults sidebar-right__body'
        >
            <SearchResultsHeader
                newWindowHandler={newWindowHandler}
            >
                <h2 id='rhsPanelTitle'>
                    {formattedTitle}
                </h2>
                {isMentionSearch && <MentionFiltersButton/>}
                {props.channelDisplayName && <div className='sidebar--right__title__channel'>{props.channelDisplayName}</div>}
            </SearchResultsHeader>
            {isMentionSearch && <MentionFilterChips/>}
            {isMessagesSearch &&
                <MessageOrFileSelector
                    selected={searchType}
                    selectedFilter={searchFilterType}
                    isFilesTabEnabled={canSearchFiles(config)}
                    messagesCounter={formatCounter(messagesCount, isSearchAtEnd, props.searchHasNext, props.searchPage)}
                    filesCounter={formatCounter(fileResults.length, isSearchFilesAtEnd, props.searchFilesHasNext, props.searchFilesPage)}
                    onChange={setSearchType}
                    onFilter={setSearchFilterType}
                    onTeamChange={setSearchTeam}
                    crossTeamSearchEnabled={props.crossTeamSearchEnabled}
                />}
            {isChannelFiles &&
                <div className='channel-files__header'>
                    <div className='channel-files__title'>
                        <FormattedMessage
                            id='search_results.channel-files-header'
                            defaultMessage='Recent files'
                        />
                    </div>
                    <FilesFilterMenu
                        selectedFilter={searchFilterType}
                        onFilter={setSearchFilterType}
                    />
                </div>
            }
            <SearchLimitsBanner
                searchType={searchType}
            />
            <Scrollbars
                ref={scrollbars}
                color='--center-channel-color-rgb'
                onScroll={handleScroll}
            >
                <div
                    id='search-items-container'
                    className={classNames([
                        'search-items-container post-list__table a11y__region',
                        {
                            'no-results': (noResults && searchType === DataSearchTypes.MESSAGES_SEARCH_TYPE) || (noFileResults && (searchType === DataSearchTypes.FILES_SEARCH_TYPE || isChannelFiles)),
                            'channel-files-container': isChannelFiles,
                        },
                    ])}
                    data-a11y-sort-order='3'
                    data-a11y-focus-child={true}
                    data-a11y-loop-navigation={false}
                    aria-label={intl.formatMessage({
                        id: 'accessibility.sections.rhs',
                        defaultMessage: '{regionTitle} complementary region',
                    }, {
                        regionTitle: formattedTitle,
                    })}
                >
                    <div
                        id={`${searchType}Panel`}
                        className='files-or-messages-panel'
                    >
                        {contentItems}
                    </div>
                    {loadingMorePostsComponent}
                </div>
            </Scrollbars>
        </div>
    );
};

export const arePropsEqual = (props: Props, nextProps: Props): boolean => {
    // Shallow compare for all props except 'results' and 'fileResults'
    for (const key in nextProps) {
        if (!Object.hasOwn(nextProps, key) || key === 'results') {
            continue;
        }

        if (!Object.hasOwn(nextProps, key) || key === 'fileResults') {
            continue;
        }

        if (nextProps[key as keyof Props] !== props[key as keyof Props]) {
            return false;
        }
    }

    // Here we do a slightly deeper compare on 'results' because it is frequently a new
    // array but without any actual changes
    const {results} = props;
    const {results: nextResults} = nextProps;

    if (results.length !== nextResults.length) {
        return false;
    }

    for (let i = 0; i < results.length; i++) {
        // Only need a shallow compare on each post
        if (results[i] !== nextResults[i]) {
            return false;
        }
    }

    // Here we do a slightly deeper compare on 'fileResults' because it is frequently a new
    // array but without any actual changes
    const {fileResults} = props;
    const {fileResults: nextFileResults} = nextProps;

    if (fileResults.length !== nextFileResults.length) {
        return false;
    }

    for (let i = 0; i < fileResults.length; i++) {
        // Only need a shallow compare on each file
        if (fileResults[i] !== nextFileResults[i]) {
            return false;
        }
    }

    return true;
};

export default React.memo(SearchResults, arePropsEqual);
