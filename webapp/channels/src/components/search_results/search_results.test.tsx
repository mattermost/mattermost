// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {act, fireEvent, within} from '@testing-library/react';
import merge from 'lodash/merge';
import React from 'react';

import {DATE_LINE} from 'mattermost-redux/utils/post_list';

import SearchResults, {arePropsEqual} from 'components/search_results/search_results';
import type {Props} from 'components/search_results/search_results';

import {renderWithContext} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';
import {popoutRhsSearch} from 'utils/popouts/popout_windows';
import {TestHelper} from 'utils/test_helper';

import type {MentionFilters} from 'types/store/rhs';

jest.mock('utils/popouts/popout_windows', () => ({
    popoutRhsSearch: jest.fn(),
    canPopout: () => true,
}));

jest.mock('utils/browser_history', () => ({
    getHistory: jest.fn(() => ({push: jest.fn()})),
}));

jest.mock('components/search_results_header', () => ({
    __esModule: true,
    default: (props: {newWindowHandler?: () => void; children: React.ReactNode}) => (
        <div data-testid='search-results-header'>
            {props.children}
            {props.newWindowHandler && (
                <button
                    data-testid='popout-button'
                    onClick={props.newWindowHandler}
                />
            )}
        </div>
    ),
}));

window.HTMLElement.prototype.scrollTo = jest.fn();

describe('components/SearchResults', () => {
    const team = TestHelper.getTeamMock({id: 'team1', name: 'test-team'});
    const channel = TestHelper.getChannelMock({
        id: 'channel1',
        name: 'test-channel',
        display_name: 'Test Channel',
        team_id: team.id,
    });

    const baseState = {
        entities: {
            channels: {
                currentChannelId: channel.id,
                channels: {[channel.id]: channel},
                channelsInTeam: {[team.id]: new Set([channel.id])},
                myMembers: {},
            },
            teams: {
                currentTeamId: team.id,
                teams: {[team.id]: team},
                myMembers: {[team.id]: {}},
            },
            general: {
                config: {},
                license: {},
                serverVersion: '',
            },
            users: {
                currentUserId: 'user1',
                profiles: {},
            },
            preferences: {myPreferences: {}},
            roles: {roles: {}},
        },
        views: {
            rhs: {
                rhsState: 'search',
                isSidebarExpanded: false,
                searchTeam: team.id,
                searchTerms: 'hello',
            },
        },
        plugins: {
            components: {},
        },
    };

    const baseProps: Props = {
        results: [],
        fileResults: [],
        matches: {},
        searchPage: 0,
        searchFilesPage: 0,
        searchTerms: 'hello',
        searchSelectedType: 'messages',
        isSearchingTerm: false,
        isSearchingFlaggedPost: false,
        isSearchingPinnedPost: false,
        isSearchGettingMore: false,
        isSearchAtEnd: true,
        isSearchFilesAtEnd: true,
        hasNextReported: undefined,
        isPagingCapped: false,
        isFilesPagingCapped: false,
        currentTeamName: team.name,
        channelDisplayName: '',
        crossTeamSearchEnabled: false,
        isChannelFiles: false,
        isFlaggedPosts: false,
        isMentionSearch: false,
        isOpened: true,
        isPinnedPosts: false,
        isSideBarExpanded: false,
        searchFilterType: 'all',
        searchType: 'messages',
        getMoreFilesForSearch: jest.fn(),
        getMorePostsForSearch: jest.fn(),
        setSearchFilterType: jest.fn(),
        updateSearchTeam: jest.fn(),
        updateSearchTerms: jest.fn(),
        dispatch: jest.fn(),
    };

    beforeEach(() => {
        jest.clearAllMocks();
        jest.mocked(getHistory).mockReturnValue({push: jest.fn()} as any);
    });

    function renderSearchResults(propOverrides?: Partial<Props>, state: typeof baseState = baseState) {
        const props = {...baseProps, ...propOverrides};
        return renderWithContext(
            <SearchResults {...props}/>,
            state,
        );
    }

    describe('newWindowHandler', () => {
        function clickPopout(propOverrides?: Partial<Props>) {
            const {container} = renderSearchResults(propOverrides);
            within(container).getByTestId('popout-button').click();
        }

        test('should resolve mode from boolean props and pass channel only when needed', () => {
            clickPopout({isMentionSearch: true});
            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'mention', 'messages', undefined, team.id, {},
            );

            jest.clearAllMocks();
            clickPopout({isFlaggedPosts: true});
            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'flag', 'messages', undefined, team.id, undefined,
            );

            jest.clearAllMocks();
            clickPopout({isPinnedPosts: true});
            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'pin', 'messages', channel.name, team.id, undefined,
            );

            jest.clearAllMocks();
            clickPopout({isChannelFiles: true});
            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'channel-files', 'messages', channel.name, team.id, undefined,
            );

            jest.clearAllMocks();
            clickPopout();
            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'search', 'messages', undefined, team.id, undefined,
            );
        });

        test('should hand a filtered mention search its filters, so that the popout opens on the same view', () => {
            const mentionFilters: MentionFilters = {channelIds: [channel.id], mentionTypes: ['direct'], date: 'today'};
            const filtered = merge({}, baseState, {views: {rhs: {mentionFilters}}});

            const {container} = renderSearchResults({isMentionSearch: true}, filtered);
            within(container).getByTestId('popout-button').click();

            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'mention', 'messages', undefined, team.id,
                {mentionChannels: channel.id, mentionTypes: 'direct', mentionDate: 'today'},
            );
        });

        test('should tell the popout an unscoped mention search spans every team', () => {
            // searchTeam is null for recent mentions opened from the global header. Sending the
            // team the user happens to be on would quietly narrow the popped out view to it.
            const allTeams = merge({}, baseState, {views: {rhs: {searchTeam: null}}});

            const {container} = renderSearchResults({isMentionSearch: true}, allTeams);
            within(container).getByTestId('popout-button').click();

            expect(jest.mocked(popoutRhsSearch)).toHaveBeenCalledWith(
                expect.any(String), team.name, 'hello', 'mention', 'messages', undefined, '', {},
            );
        });
    });

    describe('recent mentions empty state', () => {
        test('should say there are no mentions yet when no filters are applied', () => {
            // An explicit team counts as a filter, so the unscoped view is the one with no filters.
            const unscoped = merge({}, baseState, {views: {rhs: {searchTeam: null}}});

            const {container} = renderSearchResults({isMentionSearch: true}, unscoped);

            expect(within(container).getByText('No mentions yet')).toBeInTheDocument();
            expect(within(container).queryByText('No mentions match your filters')).not.toBeInTheDocument();
        });

        test('should say no mentions match when filters are applied', () => {
            const mentionFilters: MentionFilters = {channelIds: [], mentionTypes: ['direct'], date: 'any'};
            const filtered = merge({}, baseState, {views: {rhs: {mentionFilters}}});

            const {container} = renderSearchResults({isMentionSearch: true}, filtered);

            expect(within(container).getByText('No mentions match your filters')).toBeInTheDocument();
            expect(within(container).queryByText('No mentions yet')).not.toBeInTheDocument();
        });
    });

    describe('messagesCounter', () => {
        // Render with the Files tab selected so the body of the panel does not
        // try to render the message Post items (whose connected components
        // require Redux state that is out of scope for these tests). The
        // messagesCounter is rendered on the Messages tab regardless of the
        // active tab, so this still exercises the count calculation.
        test('should not count date separators in the messages counter', () => {
            const post = TestHelper.getPostMock({id: 'post1', message: 'unique message'});
            const dateLine = DATE_LINE + new Date('2026-03-12').getTime();

            const {container} = renderSearchResults({
                results: [dateLine, post],
                searchType: 'files',
                isSearchAtEnd: true,
            });

            const counter = container.querySelector('.messages-tab .counter');
            expect(counter).not.toBeNull();
            expect(counter?.textContent).toBe('1');
        });

        test('should count only posts when multiple date separators are present', () => {
            const post1 = TestHelper.getPostMock({id: 'post1', message: 'unique message 1'});
            const post2 = TestHelper.getPostMock({id: 'post2', message: 'unique message 2'});
            const dateLine1 = DATE_LINE + new Date('2026-03-12').getTime();
            const dateLine2 = DATE_LINE + new Date('2026-03-13').getTime();

            const {container} = renderSearchResults({
                results: [dateLine1, post1, dateLine2, post2],
                searchType: 'files',
                isSearchAtEnd: true,
            });

            const counter = container.querySelector('.messages-tab .counter');
            expect(counter?.textContent).toBe('2');
        });

        test('should append "+" to the messages counter when more results may be available', () => {
            const post = TestHelper.getPostMock({id: 'post1', message: 'unique message'});
            const dateLine = DATE_LINE + new Date('2026-03-12').getTime();

            const {container} = renderSearchResults({
                results: [dateLine, post],
                searchType: 'files',
                isSearchAtEnd: false,
                searchPage: 1,
            });

            const counter = container.querySelector('.messages-tab .counter');
            expect(counter?.textContent).toBe('1+');
        });

        test('should append "+" to the files counter once a later page of files has been fetched', () => {
            const fileSearchEnabled = merge({}, baseState, {entities: {general: {config: {EnableFileAttachments: 'true', EnableFileSearch: 'true'}}}});
            const {container} = renderSearchResults({
                fileResults: [{...TestHelper.getFileInfoMock({id: 'file1'}), channel_id: channel.id}],
                searchType: 'files',
                isSearchFilesAtEnd: false,
                searchPage: 0,
                searchFilesPage: 1,
            }, fileSearchEnabled);

            const counter = container.querySelector('.files-tab .counter');
            expect(counter?.textContent).toBe('1+');
        });

        test('should append "+" on the first page when the server reports another page', () => {
            const post = TestHelper.getPostMock({id: 'post1', message: 'unique message'});

            const {container} = renderSearchResults({
                results: [post],
                searchType: 'files',
                isSearchAtEnd: false,
                hasNextReported: true,
                searchPage: 0,
            });

            const counter = container.querySelector('.messages-tab .counter');
            expect(counter?.textContent).toBe('1+');
        });
    });

    describe('loading more results', () => {
        const fileResults = [
            {...TestHelper.getFileInfoMock({id: 'file1', name: 'file1.txt'}), channel_id: channel.id},
            {...TestHelper.getFileInfoMock({id: 'file2', name: 'file2.txt'}), channel_id: channel.id},
        ];

        beforeEach(() => {
            jest.useFakeTimers();
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        test('should ask for the second page after the first when the server does not report has_next', () => {
            renderSearchResults();

            act(() => {
                jest.advanceTimersByTime(100);
            });

            expect(baseProps.getMorePostsForSearch).toHaveBeenCalledTimes(1);
            expect(baseProps.getMoreFilesForSearch).toHaveBeenCalledTimes(1);
        });

        test('should not ask for the second page up front when the server reports has_next', () => {
            renderSearchResults({hasNextReported: true, isSearchAtEnd: false, isSearchFilesAtEnd: false});

            act(() => {
                jest.advanceTimersByTime(100);
            });

            expect(baseProps.getMorePostsForSearch).not.toHaveBeenCalled();
            expect(baseProps.getMoreFilesForSearch).not.toHaveBeenCalled();
        });

        test('should load more channel files on scroll when the server reports has_next', () => {
            const {container} = renderSearchResults({
                isChannelFiles: true,
                searchType: 'files',
                fileResults,
                hasNextReported: true,
                isSearchFilesAtEnd: false,
            });

            fireEvent.scroll(container.querySelector('.simplebar-content-wrapper')!);
            act(() => {
                jest.advanceTimersByTime(100);
            });

            expect(baseProps.getMoreFilesForSearch).toHaveBeenCalledTimes(1);
            expect(baseProps.getMorePostsForSearch).not.toHaveBeenCalled();
        });

        test('should keep asking for more while the panel is not filled, even after a page adds no rows', () => {
            // jsdom does no layout, so give the panel a height that its content does not fill.
            const clientHeight = jest.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(500);
            const props = {
                isChannelFiles: true,
                searchType: 'files' as const,
                fileResults,
                hasNextReported: true,
                isSearchFilesAtEnd: false,
            };

            const {rerender} = renderSearchResults(props);
            act(() => {
                jest.advanceTimersByTime(100);
            });
            expect(baseProps.getMoreFilesForSearch).toHaveBeenCalledTimes(1);

            rerender(
                <SearchResults
                    {...baseProps}
                    {...props}
                    searchFilesPage={1}
                />,
            );
            act(() => {
                jest.advanceTimersByTime(100);
            });
            expect(baseProps.getMoreFilesForSearch).toHaveBeenCalledTimes(2);

            clientHeight.mockRestore();
        });

        test('should ask for more when a new search leaves a short panel at the same page', () => {
            // jsdom does no layout: the first search fills the panel, the second one doesn't.
            const clientHeight = jest.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(500);
            const scrollHeight = jest.spyOn(HTMLElement.prototype, 'scrollHeight', 'get').mockReturnValue(10000);
            const props = {
                searchTerms: 'first',
                searchPage: 0,
                hasNextReported: true,
                isSearchAtEnd: false,
            };

            const {rerender} = renderSearchResults(props);
            act(() => {
                jest.advanceTimersByTime(100);
            });
            expect(baseProps.getMorePostsForSearch).not.toHaveBeenCalled();

            rerender(
                <SearchResults
                    {...baseProps}
                    {...props}
                    searchTerms='second'
                    isSearchingTerm={true}
                />,
            );
            scrollHeight.mockReturnValue(0);
            rerender(
                <SearchResults
                    {...baseProps}
                    {...props}
                    searchTerms='second'
                    isSearchingTerm={false}
                />,
            );
            act(() => {
                jest.advanceTimersByTime(100);
            });
            expect(baseProps.getMorePostsForSearch).toHaveBeenCalledTimes(1);

            scrollHeight.mockRestore();
            clientHeight.mockRestore();
        });

        test('should not load more channel files when the server does not report has_next', () => {
            const {container} = renderSearchResults({
                isChannelFiles: true,
                searchType: 'files',
                fileResults,
                isSearchFilesAtEnd: false,
            });

            fireEvent.scroll(container.querySelector('.simplebar-content-wrapper')!);
            act(() => {
                jest.advanceTimersByTime(100);
            });

            expect(baseProps.getMoreFilesForSearch).not.toHaveBeenCalled();
        });

        test('should say only the first results are shown when the search was truncated', () => {
            const {container} = renderSearchResults({
                searchType: 'files',
                fileResults,
                hasNextReported: true,
                isSearchFilesAtEnd: true,
                isFilesPagingCapped: true,
            });

            expect(within(container).getByText('Showing the first 2 results. Refine your search to see more.')).toBeInTheDocument();
        });

        test('should not mention truncation before the last page', () => {
            const {container} = renderSearchResults({
                searchType: 'files',
                fileResults,
                hasNextReported: true,
                isSearchFilesAtEnd: false,
                isFilesPagingCapped: true,
            });

            expect(within(container).queryByText(/Refine your search to see more/)).not.toBeInTheDocument();
        });
    });

    describe('arePropsEqual', () => {
        const result1 = {test: 'test'};
        const result2 = {test: 'test'};
        const fileResult1 = {test: 'test'};
        const fileResult2 = {test: 'test'};
        const results = [result1, result2];
        const fileResults = [fileResult1, fileResult2];
        const props = {
            prop1: 'someprop',
            somearray: [1, 2, 3],
            results,
            fileResults,
        };

        test('should not render', () => {
            expect(arePropsEqual(props as any, {...props} as any)).toBeTruthy();
            expect(arePropsEqual(props as any, {...props, results: [result1, result2]} as any)).toBeTruthy();
            expect(arePropsEqual(props as any, {...props, fileResults: [fileResult1, fileResult2]} as any)).toBeTruthy();
        });

        test('should render', () => {
            expect(!arePropsEqual(props as any, {...props, prop1: 'newprop'} as any)).toBeTruthy();
            expect(!arePropsEqual(props as any, {...props, results: [result2, result1]} as any)).toBeTruthy();
            expect(!arePropsEqual(props as any, {...props, results: [result1, result2, {test: 'test'}]} as any)).toBeTruthy();
            expect(!arePropsEqual(props as any, {...props, fileResults: [fileResult2, fileResult1]} as any)).toBeTruthy();
            expect(!arePropsEqual(props as any, {...props, fileResults: [fileResult1, fileResult2, {test: 'test'}]} as any)).toBeTruthy();
            expect(!arePropsEqual(props as any, {...props, somearray: [1, 2, 3]} as any)).toBeTruthy();
        });
    });
});
