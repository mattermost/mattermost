// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ComponentProps} from 'react';

import {DATE_LINE} from 'mattermost-redux/utils/post_list';

import type {DynamicVirtualizedChildProps, DynamicVirtualizedList} from 'components/dynamic_virtualized_list';

import {renderWithContext, act} from 'tests/react_testing_utils';
import {PostListRowListIds, PostRequestTypes} from 'utils/constants';

import PostList from './post_list_virtualized';

jest.mock('react-virtualized-auto-sizer', () => ({
    __esModule: true,
    default: ({children}: {children: (size: {height: number; width: number}) => React.ReactNode}) => (
        <>{children({height: 500, width: 500})}</>
    ),
}));

let mockListChildren: unknown;

jest.mock('components/dynamic_virtualized_list', () => {
    const {forwardRef, createElement} = require('react');
    return {
        // eslint-disable-next-line @typescript-eslint/no-unused-vars -- mock shell; forwardRef arity
        DynamicVirtualizedList: forwardRef((props: {children: unknown}, _ref: unknown) => {
            mockListChildren = props.children;
            return createElement('div', {'data-testid': 'dynamic-virtualized-list'});
        }),
    };
});

function renderRow(instance: PostList, childProps: Partial<DynamicVirtualizedChildProps> & {itemId: string}) {
    return instance.getRowRenderer()({previousItemId: '', nextItemId: '', previousPostId: '', ...childProps});
}

jest.mock('components/post_view/floating_timestamp', () => ({
    __esModule: true,
    default: () => <div data-testid='floating-timestamp'/>,
}));

jest.mock('components/post_view/post_list_row', () => ({
    __esModule: true,
    default: (props: any) => <div data-testid={`post-list-row-${props.listId}`}/>,
}));

jest.mock('components/post_view/scroll_to_bottom_arrows', () => ({
    __esModule: true,
    default: () => <div data-testid='scroll-to-bottom-arrows'/>,
}));

jest.mock('components/toast_wrapper', () => ({
    __esModule: true,
    default: () => <div data-testid='toast-wrapper'/>,
}));

jest.mock('plugins/pluggable', () => ({
    __esModule: true,
    default: () => <div data-testid='pluggable'/>,
}));

jest.mock('./latest_post_reader', () => ({
    __esModule: true,
    default: () => <div data-testid='latest-post-reader'/>,
}));

jest.mock('mattermost-redux/utils/event_emitter', () => ({
    __esModule: true,
    default: {
        addListener: jest.fn(),
        removeListener: jest.fn(),
    },
}));

jest.mock('utils/delayed_action', () => ({
    __esModule: true,
    default: jest.fn().mockImplementation(() => ({
        fireAfter: jest.fn(),
    })),
}));

describe('PostList', () => {
    const baseActions = {
        loadOlderPosts: jest.fn(),
        loadNewerPosts: jest.fn(),
        canLoadMorePosts: jest.fn(),
        changeUnreadChunkTimeStamp: jest.fn(),
        toggleShouldStartFromBottomWhenUnread: jest.fn(),
        updateNewMessagesAtInChannel: jest.fn(),
    };

    const baseProps: ComponentProps<typeof PostList> = {
        channelId: 'channel',
        focusedPostId: '',
        postListIds: [
            'post1',
            'post2',
            'post3',
            DATE_LINE + 1551711600000,
        ],
        latestPostTimeStamp: 12345,
        loadingNewerPosts: false,
        loadingOlderPosts: false,
        atOldestPost: false,
        atLatestPost: false,
        isMobileView: false,
        autoRetryEnable: false,
        lastViewedAt: 0,
        shouldStartFromBottomWhenUnread: false,
        actions: baseActions,
        isChannelAutotranslated: false,
    };

    const postListIdsForClassNames = [
        'post1',
        'post2',
        'post3',
        DATE_LINE + 1551711600000,
        'post4',
        PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000,
        'post5',
    ];

    beforeEach(() => {
        jest.clearAllMocks();
    });

    describe('renderRow', () => {
        test('should pass the previous post ID to the row', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const row = renderRow(ref.current!, {itemId: 'b', previousItemId: DATE_LINE + 1551711600000, previousPostId: 'c'});

            expect(row.props.children.props.previousListId).toEqual('c');
        });

        test('should highlight the focused post', () => {
            const props = {
                ...baseProps,
                focusedPostId: 'b',
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );

            let row = renderRow(ref.current!, {itemId: 'c'});
            expect(row.props.children.props.shouldHighlight).toEqual(false);

            row = renderRow(ref.current!, {itemId: 'b'});
            expect(row.props.children.props.shouldHighlight).toEqual(true);
        });

        test('should only mark the newest row as the last post', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );

            expect(renderRow(ref.current!, {itemId: 'a', previousItemId: 'b'}).props.children.props.isLastPost).toBe(true);
            expect(renderRow(ref.current!, {itemId: 'b', previousItemId: 'c', nextItemId: 'a'}).props.children.props.isLastPost).toBe(false);
        });

        test('should give the list the same row renderer until a prop that rows use changes', () => {
            const {rerender} = renderWithContext(<PostList {...baseProps}/>);
            const initialRenderer = mockListChildren;

            rerender(
                <PostList
                    {...baseProps}
                    latestPostTimeStamp={12345}
                />,
            );
            expect(mockListChildren).toBe(initialRenderer);

            rerender(
                <PostList
                    {...baseProps}
                    latestPostTimeStamp={12345}
                    focusedPostId='b'
                />,
            );
            expect(mockListChildren).not.toBe(initialRenderer);

            const renderer = mockListChildren as (childProps: DynamicVirtualizedChildProps) => React.JSX.Element;
            expect(renderer({itemId: 'b', previousItemId: '', nextItemId: '', previousPostId: ''}).props.children.props.shouldHighlight).toBe(true);
        });
    });

    describe('onScroll', () => {
        test('should call checkBottom', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            ref.current!.checkBottom = jest.fn();

            const scrollOffset = 1234;
            const scrollHeight = 1000;
            const clientHeight = 500;

            act(() => {
                ref.current!.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.checkBottom).toHaveBeenCalledWith(scrollOffset, scrollHeight, clientHeight);
        });

        test('should call canLoadMorePosts with AFTER_ID if loader is visible', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollOffset = 1234;
            const scrollHeight = 1000;
            const clientHeight = 500;

            instance.listRef = {current: {_getRangeToRender: () => [0, 70, 12, 1]} as unknown as DynamicVirtualizedList};
            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: true,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(baseProps.actions.canLoadMorePosts).toHaveBeenCalledWith(PostRequestTypes.AFTER_ID);
        });

        test('should not call canLoadMorePosts with AFTER_ID if loader is below the fold by couple of messages', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollOffset = 1234;
            const scrollHeight = 1000;
            const clientHeight = 500;

            instance.listRef = {current: {_getRangeToRender: () => [0, 70, 12, 2]} as unknown as DynamicVirtualizedList};
            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: true,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(baseProps.actions.canLoadMorePosts).not.toHaveBeenCalled();
        });

        test('should show search channel hint if user scrolled too far away from the bottom of the list', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 500;

            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(true);

            screenHeightSpy.mockRestore();
        });

        test('should not show search channel hint if user scrolls not that far away', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 2500;

            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(false);

            screenHeightSpy.mockRestore();
        });

        test('should hide search channel hint in case of dismiss', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 500;

            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });
            act(() => {
                instance.handleSearchHintDismiss();
            });

            expect(ref.current!.state.showSearchHint).toBe(false);

            screenHeightSpy.mockRestore();
        });

        test('should not show search channel hint on mobile', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);

            const props = {
                ...baseProps,
                isMobileView: true,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 500;

            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(false);

            screenHeightSpy.mockRestore();
        });

        test('should not show search channel hint if it has already been dismissed', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 500;

            act(() => {
                instance.handleSearchHintDismiss();
            });
            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(false);

            screenHeightSpy.mockRestore();
        });

        test('should hide search channel hint in case of resize to mobile', () => {
            const screenHeightSpy = jest.spyOn(window.screen, 'height', 'get').mockImplementation(() => 500);

            const ref = React.createRef<PostList>();
            const {rerender} = renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;

            const scrollHeight = 3000;
            const clientHeight = 500;
            const scrollOffset = 500;

            act(() => {
                instance.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(true);

            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    isMobileView={true}
                />,
            );

            act(() => {
                ref.current!.onScroll({
                    scrollDirection: 'forward',
                    scrollOffset,
                    scrollUpdateWasRequested: false,
                    scrollHeight,
                    clientHeight,
                });
            });

            expect(ref.current!.state.showSearchHint).toBe(false);

            screenHeightSpy.mockRestore();
        });
    });

    describe('isAtBottom', () => {
        const scrollHeight = 1000;
        const clientHeight = 500;

        for (const testCase of [
            {
                name: 'when viewing the top of the post list',
                scrollOffset: 0,
                expected: false,
            },
            {
                name: 'when 101 pixel from the bottom',
                scrollOffset: 399,
                expected: false,
            },
            {
                name: 'when 100 pixel from the bottom also considered to be bottom',
                scrollOffset: 400,
                expected: true,
            },
            {
                name: 'when clientHeight is less than scrollHeight', // scrollHeight is a state value in virt list and can be one cycle off when compared to actual value
                scrollOffset: 501,
                expected: true,
            },
        ]) {
            test(testCase.name, () => {
                const ref = React.createRef<PostList>();
                renderWithContext(
                    <PostList
                        ref={ref}
                        {...baseProps}
                    />,
                );
                expect(ref.current!.isAtBottom(testCase.scrollOffset, scrollHeight, clientHeight)).toBe(testCase.expected);
            });
        }
    });

    describe('updateAtBottom', () => {
        test('should update atBottom and lastViewedBottom when atBottom changes', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            act(() => {
                ref.current!.setState({lastViewedBottom: 1234, atBottom: false});
            });

            act(() => {
                ref.current!.updateAtBottom(true);
            });

            expect(ref.current!.state.atBottom).toBe(true);
            expect(ref.current!.state.lastViewedBottom).not.toBe(1234);
        });

        test('should not update lastViewedBottom when atBottom does not change', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            act(() => {
                ref.current!.setState({lastViewedBottom: 1234, atBottom: false});
            });

            act(() => {
                ref.current!.updateAtBottom(false);
            });

            expect(ref.current!.state.lastViewedBottom).toBe(1234);
        });

        test('should update lastViewedBottom with latestPostTimeStamp as that is greater than Date.now()', () => {
            Date.now = jest.fn().mockReturnValue(12344);

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            act(() => {
                ref.current!.setState({lastViewedBottom: 1234, atBottom: false});
            });

            act(() => {
                ref.current!.updateAtBottom(true);
            });

            expect(ref.current!.state.lastViewedBottom).toBe(12345);
        });

        test('should update lastViewedBottom with Date.now() as it is greater than latestPostTimeStamp', () => {
            Date.now = jest.fn().mockReturnValue(12346);

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            act(() => {
                ref.current!.setState({lastViewedBottom: 1234, atBottom: false});
            });

            act(() => {
                ref.current!.updateAtBottom(true);
            });

            expect(ref.current!.state.lastViewedBottom).toBe(12346);
        });
    });

    describe('Scroll correction logic on mount of posts at the top', () => {
        test('should return previous scroll position from getSnapshotBeforeUpdate', () => {
            const ref = React.createRef<PostList>();
            const {rerender} = renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;
            instance.componentDidUpdate = jest.fn();

            instance.postListRef = {current: {scrollHeight: 100, parentElement: {scrollTop: 10}} as unknown as HTMLDivElement};

            act(() => {
                instance.setState({atBottom: false});
            });
            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    atOldestPost={true}
                />,
            );
            expect(instance.componentDidUpdate).toHaveBeenCalledTimes(2);
            expect((instance.componentDidUpdate as jest.Mock).mock.calls[1][2]).toEqual({previousScrollTop: 10, previousScrollHeight: 100});

            instance.postListRef = {current: {scrollHeight: 200, parentElement: {scrollTop: 30}} as unknown as HTMLDivElement};
            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    atOldestPost={true}
                    postListIds={[
                        'post1',
                        'post2',
                        'post3',
                        DATE_LINE + 1551711600000,
                        'post4',
                    ]}
                />,
            );

            expect(instance.componentDidUpdate).toHaveBeenCalledTimes(3);
            expect((instance.componentDidUpdate as jest.Mock).mock.calls[2][2]).toEqual({previousScrollTop: 30, previousScrollHeight: 200});
        });

        test('should not return previous scroll position from getSnapshotBeforeUpdate as list is at bottom', () => {
            const ref = React.createRef<PostList>();
            const {rerender} = renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;
            instance.componentDidUpdate = jest.fn();

            instance.postListRef = {current: {scrollHeight: 100, parentElement: {scrollTop: 10}} as unknown as HTMLDivElement};
            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    atOldestPost={true}
                />,
            );
            act(() => {
                instance.setState({atBottom: true});
            });
            expect((instance.componentDidUpdate as jest.Mock).mock.calls[1][2]).toEqual(null);
        });

        describe('when older posts are added while considered to be at the bottom', () => {
            const olderPostListIds = [...baseProps.postListIds!, 'post4', 'post5'];

            const addOlderPosts = (offsetFromBottom: number, props: Partial<ComponentProps<typeof PostList>> = {atLatestPost: true}) => {
                const ref = React.createRef<PostList>();
                const {rerender} = renderWithContext(
                    <PostList
                        ref={ref}
                        {...baseProps}
                        {...props}
                    />,
                );
                const instance = ref.current!;
                const scrollTo = jest.fn();
                const scrollToItem = jest.fn();
                instance.listRef = {current: {scrollTo, scrollToItem}} as unknown as React.RefObject<DynamicVirtualizedList>;

                // The older posts are rendered above the viewport in the same commit, adding 500px
                const scrollHeight = jest.fn().mockReturnValueOnce(1000).mockReturnValue(1500);
                instance.postListRef = {current: {
                    get scrollHeight() {
                        return scrollHeight();
                    },
                    parentElement: {scrollTop: 500 - offsetFromBottom, clientHeight: 500},
                }} as unknown as React.RefObject<HTMLDivElement>;

                act(() => {
                    instance.updateAtBottom(instance.isAtBottom(500 - offsetFromBottom, 1000, 500));
                });
                expect(instance.state.atBottom).toBe(true);

                rerender(
                    <PostList
                        ref={ref}
                        {...baseProps}
                        {...props}
                        postListIds={olderPostListIds}
                    />,
                );

                return {scrollTo, scrollToItem};
            };

            test('should keep the visible posts in place when the list is not kept at the bottom', () => {
                const {scrollTo} = addOlderPosts(100);

                expect(scrollTo).toHaveBeenCalledWith(900, 500, true);
            });

            test('should not move away from the focused post when it is loaded with the older posts', () => {
                const {scrollTo, scrollToItem} = addOlderPosts(5, {atLatestPost: false, focusedPostId: 'post5'});

                expect(scrollToItem).toHaveBeenCalledWith(expect.any(Number), 'center');
                expect(scrollTo).not.toHaveBeenCalled();
            });

            test('should leave keeping the list at the bottom to the list when it is at the bottom', () => {
                const {scrollTo} = addOlderPosts(5);

                expect(scrollTo).not.toHaveBeenCalled();
            });
        });
    });

    describe('initRangeToRender', () => {
        test('should return 0 to 50 for channel with more than 100 messages', () => {
            const postListIds = [];
            for (let i = 0; i < 110; i++) {
                postListIds.push(`post${i}`);
            }

            const props = {
                ...baseProps,
                postListIds,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );
            expect(ref.current!.initRangeToRender).toEqual([0, 50]);
        });

        test('should return range if new messages are present', () => {
            const postListIds = [];
            for (let i = 0; i < 120; i++) {
                postListIds.push(`post${i}`);
            }
            postListIds[65] = PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000;

            const props = {
                ...baseProps,
                postListIds,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );
            expect(ref.current!.initRangeToRender).toEqual([35, 95]);
        });
    });

    describe('renderRow', () => {
        test('should have appropriate classNames for rows with START_OF_NEW_MESSAGES and DATE_LINE', () => {
            const props = {
                ...baseProps,
                postListIds: postListIdsForClassNames,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );
            const instance = ref.current!;
            const post3Row = renderRow(instance, {itemId: 'post3', previousItemId: DATE_LINE + 1551711600000, nextItemId: 'post2'});
            const post5Row = renderRow(instance, {itemId: 'post5', nextItemId: PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000});

            expect(post3Row.props.className).toEqual('post-row__padding top');
            expect(post5Row.props.className).toEqual('post-row__padding bottom');
        });

        test('should have both top and bottom classNames as post is in between DATE_LINE and START_OF_NEW_MESSAGES', () => {
            const props = {
                ...baseProps,
                postListIds: [
                    'post1',
                    'post2',
                    'post3',
                    DATE_LINE + 1551711600000,
                    'post4',
                    PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000,
                    'post5',
                ],
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );

            const row = renderRow(ref.current!, {
                itemId: 'post4',
                previousItemId: PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000,
                nextItemId: DATE_LINE + 1551711600000,
            });

            expect(row.props.className).toEqual('post-row__padding bottom top');
        });

        test('should have empty string as className when both previousItemId and nextItemId are posts', () => {
            const props = {
                ...baseProps,
                postListIds: [
                    'post1',
                    'post2',
                    'post3',
                    DATE_LINE + 1551711600000,
                    'post4',
                    PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000,
                    'post5',
                ],
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );

            const row = renderRow(ref.current!, {itemId: 'post2', previousItemId: 'post3', nextItemId: 'post1'});

            expect(row.props.className).toEqual('');
        });
    });

    describe('updateFloatingTimestamp', () => {
        test('should not update topPostId as is it not mobile view', () => {
            const props = {
                ...baseProps,
                isMobileView: false,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );

            act(() => {
                ref.current!.onItemsRendered({visibleStartIndex: 0, visibleStopIndex: 0});
            });
            expect(ref.current!.state.topPostId).toBe('');
        });

        test('should update topPostId with latest visible postId', () => {
            const props = {
                ...baseProps,
                isMobileView: true,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );

            act(() => {
                ref.current!.onItemsRendered({visibleStartIndex: 1, visibleStopIndex: 0});
            });
            expect(ref.current!.state.topPostId).toBe('post2');

            act(() => {
                ref.current!.onItemsRendered({visibleStartIndex: 2, visibleStopIndex: 0});
            });
            expect(ref.current!.state.topPostId).toBe('post3');
        });
    });

    describe('scrollToLatestMessages', () => {
        test('should call scrollToBottom', () => {
            const ref = React.createRef<PostList>();
            const {rerender} = renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    atLatestPost={true}
                />,
            );
            const instance = ref.current!;
            instance.scrollToBottom = jest.fn();
            instance.scrollToLatestMessages();
            expect(instance.scrollToBottom).toHaveBeenCalled();
        });

        test('should call changeUnreadChunkTimeStamp', () => {
            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            const instance = ref.current!;
            instance.scrollToLatestMessages();
            expect(baseActions.changeUnreadChunkTimeStamp).toHaveBeenCalledWith(0);
        });
    });

    describe('postIds state', () => {
        test('should have LOAD_NEWER_MESSAGES_TRIGGER and LOAD_OLDER_MESSAGES_TRIGGER', () => {
            const ref = React.createRef<PostList>();
            const {rerender} = renderWithContext(
                <PostList
                    ref={ref}
                    {...baseProps}
                />,
            );
            rerender(
                <PostList
                    ref={ref}
                    {...baseProps}
                    autoRetryEnable={false}
                />,
            );
            const postListIdsState = ref.current!.state.postListIds;
            expect(postListIdsState[0]).toBe(PostListRowListIds.LOAD_NEWER_MESSAGES_TRIGGER);
            expect(postListIdsState[postListIdsState.length - 1]).toBe(PostListRowListIds.LOAD_OLDER_MESSAGES_TRIGGER);
        });
    });

    describe('initScrollToIndex', () => {
        test('return date index if it is just above new message line', () => {
            const postListIds = [
                'post1',
                'post2',
                'post3',
                'post4',
                PostListRowListIds.START_OF_NEW_MESSAGES + 1551711599000,
                DATE_LINE + 1551711600000,
                'post5',
            ];

            const props = {
                ...baseProps,
                postListIds,
            };

            const ref = React.createRef<PostList>();
            renderWithContext(
                <PostList
                    ref={ref}
                    {...props}
                />,
            );
            const initScrollToIndex = ref.current!.initScrollToIndex();
            expect(initScrollToIndex).toEqual({index: 6, position: 'start', offset: -50});
        });
    });

    test('return new message line index if there is no date just above it', () => {
        const postListIds = [
            'post1',
            'post2',
            'post3',
            'post4',
            PostListRowListIds.START_OF_NEW_MESSAGES + 1551711601000,
            'post5',
        ];

        const props = {
            ...baseProps,
            postListIds,
        };

        const ref = React.createRef<PostList>();
        renderWithContext(
            <PostList
                ref={ref}
                {...props}
            />,
        );
        const initScrollToIndex = ref.current!.initScrollToIndex();
        expect(initScrollToIndex).toEqual({index: 5, position: 'start', offset: -50});
    });
});
