// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {MovementMode, DropResult} from '@hello-pangea/dnd';
import React from 'react';

import {CategorySorting} from '@mattermost/types/channel_categories';
import type {ChannelType} from '@mattermost/types/channels';
import type {TeamType} from '@mattermost/types/teams';

import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';

import type {SidebarItem} from 'selectors/views/sidebar_items';

import {act, renderWithContext, screen} from 'tests/react_testing_utils';
import {DraggingStates, DraggingStateTypes} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import {SidebarList as SidebarListComponent} from './sidebar_list';

jest.mock('components/async_load', () => ({
    makeAsyncComponent: (displayName: string) => {
        const Component = (props: {children?: React.ReactNode}) => (
            <div data-testid={displayName}>{props.children}</div>
        );
        Component.displayName = displayName;
        return Component;
    },
}));

jest.mock('components/common/scrollbars', () => {
    const React = require('react');

    return React.forwardRef(({children, onScroll}: {children?: React.ReactNode; onScroll?: () => void}, ref: any) => {
        const setRef = (node: HTMLDivElement | null) => {
            if (!node) {
                return;
            }
            if (!node.scrollTo) {
                node.scrollTo = jest.fn();
            }
            if (typeof ref === 'function') {
                ref(node);
            } else if (ref) {
                ref.current = node;
            }
        };

        return (
            <div
                ref={setRef}
                onScroll={onScroll}
            >
                {children}
            </div>
        );
    });
});

jest.mock('components/sidebar/sidebar_category', () => () => <div data-testid='sidebar-category'/>);

describe('SidebarList', () => {
    const intl = {
        formatMessage: ({defaultMessage}: {defaultMessage: string}) => defaultMessage,
    } as any;

    const currentChannel = TestHelper.getChannelMock({
        id: 'channel_id',
        display_name: 'channel_display_name',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        team_id: '',
        type: 'O' as ChannelType,
        name: '',
        header: '',
        purpose: '',
        last_post_at: 0,
        last_root_post_at: 0,
        creator_id: '',
        scheme_id: '',
        group_constrained: false,
    });

    const unreadChannel = {
        id: 'channel_id_2',
        display_name: 'channel_display_name_2',
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        team_id: '',
        type: 'O' as ChannelType,
        name: '',
        header: '',
        purpose: '',
        last_post_at: 0,
        last_root_post_at: 0,
        creator_id: '',
        scheme_id: '',
        group_constrained: false,
    };

    const baseProps = {
        currentTeam: TestHelper.getTeamMock({
            id: 'kemjcpu9bi877yegqjs18ndp4r',
            invite_id: 'ojsnudhqzbfzpk6e4n6ip1hwae',
            name: 'test',
            create_at: 123,
            update_at: 123,
            delete_at: 123,
            display_name: 'test',
            description: 'test',
            email: 'test',
            type: 'O' as TeamType,
            company_name: 'test',
            allowed_domains: 'test',
            allow_open_invite: false,
            scheme_id: 'test',
            group_constrained: false,
        }),
        currentChannelId: currentChannel.id,
        categories: [
            {
                id: 'category1',
                team_id: 'team1',
                user_id: '',
                type: CategoryTypes.CUSTOM,
                display_name: 'custom_category_1',
                sorting: CategorySorting.Alphabetical,
                channel_ids: ['channel_id', 'channel_id_2'],
                muted: false,
                collapsed: false,
            },
        ],
        unreadChannelIds: ['channel_id_2'],
        currentUserId: 'current_user_id',
        displayedChannels: [currentChannel, unreadChannel],
        itemsByCategory: {
            category1: [
                {id: 'channel_id', kind: 'channel' as const, depth: 0 as const, visibleWhenCollapsed: true},
                {id: 'channel_id_2', kind: 'channel' as const, depth: 0 as const, visibleWhenCollapsed: true},
            ],
        } as Record<string, SidebarItem[]>,
        newCategoryIds: [],
        multiSelectedChannelIds: [] as string[],
        isUnreadFilterEnabled: false,
        draggingState: {},
        categoryCollapsedState: {},
        handleOpenMoreDirectChannelsModal: jest.fn(),
        onDragStart: jest.fn(),
        onDragEnd: jest.fn(),
        showUnreadsCategory: false,
        collapsedThreads: true,
        hasUnreadThreads: false,
        markAllAsReadWithoutConfirm: false,
        markAllAsReadShortcutEnabled: false,
        isProductRailShown: false,
        showNoBoards: false,
        categoryIdsHiddenByProductRail: new Set<string>(),
        currentStaticPageId: '',
        staticPages: [],
        actions: {
            switchToChannelById: jest.fn(),
            switchToLhsStaticPage: jest.fn(),
            close: jest.fn(),
            dropInSidebar: jest.fn(),
            moveCategory: jest.fn(),
            removeFromCategory: jest.fn(),
            setDraggingState: jest.fn(),
            stopDragging: jest.fn(),
            clearChannelSelection: jest.fn(),
            multiSelectChannelAdd: jest.fn(),
            readAllMessages: jest.fn(),
            markAllInTeamAsRead: jest.fn(),
            setMarkAllAsReadWithoutConfirm: jest.fn(),
            openModal: jest.fn(),
        },
    };

    test('should render', () => {
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
            />,
        );

        const sidebarRegion = screen.getByRole('application', {name: /channel sidebar region/i});
        const droppable = sidebarRegion.querySelector('#sidebar-droppable-categories');
        expect(droppable).toBeInTheDocument();
    });

    test('should close sidebar on mobile when channel is selected (ie. changed)', () => {
        const {rerender} = renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
            />,
        );

        rerender(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                currentChannelId='new_channel_id'
            />,
        );
        expect(baseProps.actions.close).toHaveBeenCalled();
    });

    test('should scroll to top when team changes', () => {
        const sidebarListRef = React.createRef<SidebarListComponent>();
        const {rerender} = renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );
        const instance = sidebarListRef.current!;

        instance.scrollbar = {
            current: {
                scrollTo: jest.fn(),
            } as any,
        };

        const newCurrentTeam = {
            ...baseProps.currentTeam,
            id: 'new_team',
        };

        rerender(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
                currentTeam={newCurrentTeam}
            />,
        );
        expect(instance.scrollbar.current!.scrollTo).toHaveBeenCalledWith({top: 0});
    });

    test('should display unread scroll indicator when channels appear outside visible area', () => {
        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );
        const instance = sidebarListRef.current!;

        instance.scrollbar = {
            current: {
                scrollTop: 0,
                clientHeight: 500,
            } as any,
        };

        instance.channelRefs.set(unreadChannel.id, {
            offsetTop: 1,
            offsetHeight: 0,
        } as any);

        act(() => {
            instance.updateUnreadIndicators();
        });
        expect(instance.state.showTopUnread).toBe(true);

        instance.channelRefs.set(unreadChannel.id, {
            offsetTop: 501,
            offsetHeight: 0,
        } as any);

        act(() => {
            instance.updateUnreadIndicators();
        });
        expect(instance.state.showBottomUnread).toBe(true);
    });

    test('should scroll to correct position when scrolling to channel', () => {
        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );
        const instance = sidebarListRef.current!;

        instance.scrollToPosition = jest.fn();

        instance.scrollbar = {
            current: {
                scrollTo: jest.fn(),
                scrollTop: 100,
                clientHeight: 500,
            } as any,
        };

        instance.channelRefs.set(unreadChannel.id, {
            offsetTop: 50,
            offsetHeight: 20,
        } as any);

        instance.scrollToChannel(unreadChannel.id);
        expect(instance.scrollToPosition).toHaveBeenCalledWith(8); // includes margin and category header height
    });

    test('should set the dragging state based on type', () => {
        const querySpy = jest.spyOn(document, 'querySelectorAll').mockReturnValue([{
            style: {},
        }] as any);

        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );

        const categoryBefore = {
            draggableId: baseProps.categories[0].id,
            mode: 'SNAP' as MovementMode,
        };
        const expectedCategoryBefore = {
            state: DraggingStates.CAPTURE,
            id: categoryBefore.draggableId,
            type: DraggingStateTypes.CATEGORY,
        };

        const instance = sidebarListRef.current!;

        instance.onBeforeCapture(categoryBefore);
        expect(baseProps.actions.setDraggingState).toHaveBeenCalledWith(expectedCategoryBefore);

        const channelBefore = {
            draggableId: currentChannel.id,
            mode: 'SNAP' as MovementMode,
        };
        const expectedChannelBefore = {
            state: DraggingStates.CAPTURE,
            id: channelBefore.draggableId,
            type: DraggingStateTypes.CHANNEL,
        };

        instance.onBeforeCapture(channelBefore);
        expect(baseProps.actions.setDraggingState).toHaveBeenCalledWith(expectedChannelBefore);

        querySpy.mockRestore();
    });

    // The drag lifecycle resizes the scroll box by looking the droppable up by
    // its library-generated data attribute, so the selector has to keep matching
    // what @hello-pangea/dnd actually renders. Deliberately no querySelectorAll
    // mock here: that is what let a stale data-rbd-* selector ship unnoticed.
    test('should resize the categories droppable over the drag lifecycle', () => {
        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );
        const instance = sidebarListRef.current!;

        const droppable = document.querySelector<HTMLDivElement>('#sidebar-droppable-categories')!;
        expect(droppable).toBeInTheDocument();
        jest.spyOn(droppable, 'scrollHeight', 'get').mockReturnValue(500);

        instance.onBeforeCapture({
            draggableId: currentChannel.id,
            mode: 'SNAP' as MovementMode,
        });
        expect(droppable.style.height).toBe('500px');

        instance.onDragStart({
            draggableId: currentChannel.id,
            mode: 'SNAP' as MovementMode,
            type: 'SIDEBAR_CHANNEL',
            source: {droppableId: 'category1', index: 0},
        });
        expect(droppable.style.height).toBe('');
    });

    test('should translate a category drop past categories the product rail hides', () => {
        const categories = [
            {...baseProps.categories[0], id: 'category_a', type: CategoryTypes.CUSTOM},
            {...baseProps.categories[0], id: 'category_b', type: CategoryTypes.CUSTOM},
            {...baseProps.categories[0], id: 'category_c', type: CategoryTypes.CUSTOM},
        ];
        const props = {
            ...baseProps,
            categories,
            categoryIdsHiddenByProductRail: new Set(['category_b']),
            actions: {...baseProps.actions, moveCategory: jest.fn()},
        };
        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...props}
                intl={intl}
                ref={sidebarListRef}
            />,
        );

        const drop = (draggableId: string, index: number): DropResult => ({
            reason: 'DROP',
            type: 'SIDEBAR_CATEGORY',
            source: {droppableId: 'droppable-categories', index: 0},
            destination: {droppableId: 'droppable-categories', index},
            combine: null,
            draggableId,
            mode: 'SNAP' as MovementMode,
        });

        // Shown as [a, c]: c dropped first goes before a in the full list.
        sidebarListRef.current!.onDragEnd(drop('category_c', 0));
        expect(props.actions.moveCategory).toHaveBeenLastCalledWith(baseProps.currentTeam.id, 'category_c', 0);

        // a dropped last goes after c, past the hidden b.
        sidebarListRef.current!.onDragEnd(drop('category_a', 1));
        expect(props.actions.moveCategory).toHaveBeenLastCalledWith(baseProps.currentTeam.id, 'category_a', 2);
    });

    test('should call correct action on dropping item', () => {
        const sidebarListRef = React.createRef<SidebarListComponent>();
        renderWithContext(
            <SidebarListComponent
                {...baseProps}
                intl={intl}
                ref={sidebarListRef}
            />,
        );
        const instance = sidebarListRef.current!;

        const categoryResult: DropResult = {
            reason: 'DROP',
            type: 'SIDEBAR_CATEGORY',
            source: {
                droppableId: 'droppable-categories',
                index: 0,
            },
            destination: {
                droppableId: 'droppable-categories',
                index: 5,
            },
            combine: null,
            draggableId: baseProps.categories[0].id,
            mode: 'SNAP' as MovementMode,
        };

        instance.onDragEnd(categoryResult);
        expect(baseProps.actions.moveCategory).toHaveBeenCalledWith(baseProps.currentTeam.id, categoryResult.draggableId, categoryResult.destination!.index);

        const channelResult: DropResult = {
            reason: 'DROP',
            type: 'SIDEBAR_CHANNEL',
            source: {
                droppableId: baseProps.categories[0].id,
                index: 0,
            },
            destination: {
                droppableId: baseProps.categories[0].id,
                index: 5,
            },
            combine: null,
            draggableId: baseProps.categories[0].id,
            mode: 'SNAP' as MovementMode,
        };

        instance.onDragEnd(channelResult);
        expect(baseProps.actions.dropInSidebar).toHaveBeenCalledTimes(1);
        expect(baseProps.actions.stopDragging).toHaveBeenCalled();
    });

    describe('dropping a channel or a space', () => {
        const items = (list: Array<[string, SidebarItem['kind'], string?]>): SidebarItem[] => list.map(([id, kind, spaceId]) => ({
            id,
            kind,
            spaceId,
            depth: kind === 'child' ? 1 : 0,
            visibleWhenCollapsed: false,
        }));

        const categoryRows = items([
            ['channelA', 'channel'],
            ['space1', 'space', 'space1'],
            ['childA', 'child', 'space1'],
            ['childB', 'child', 'space1'],
            ['channelB', 'channel'],
        ]);
        const otherRows = items([['channelC', 'channel']]);

        const categories = [
            {...baseProps.categories[0], id: 'category1', channel_ids: ['channelA', 'space1', 'childA', 'childB', 'channelB', 'archived']},
            {...baseProps.categories[0], id: 'category2', channel_ids: ['channelC']},
        ];

        const setup = (propsOverride: Partial<typeof baseProps> = {}) => {
            const props = {
                ...baseProps,
                categories,
                itemsByCategory: {category1: categoryRows, category2: otherRows},
                actions: {...baseProps.actions, dropInSidebar: jest.fn()},
                ...propsOverride,
            };
            const ref = React.createRef<SidebarListComponent>();
            renderWithContext(
                <SidebarListComponent
                    {...props}
                    intl={intl}
                    ref={ref}
                />,
            );
            return {props, instance: ref.current!};
        };

        const drop = (draggableId: string, source: {droppableId: string; index: number}, destination: DropResult['destination'], combine: DropResult['combine'] = null): DropResult => ({
            reason: 'DROP',
            type: 'SIDEBAR_CHANNEL',
            source,
            destination,
            combine,
            draggableId,
            mode: 'FLUID' as MovementMode,
        });

        test('hands the rows of the source and destination categories and the drop place to dropInSidebar', () => {
            const {props, instance} = setup();

            instance.onDragEnd(drop('channelC', {droppableId: 'category2', index: 0}, {droppableId: 'category1', index: 3}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith({
                sourceCategoryId: 'category2',
                sourceItems: otherRows,
                destCategoryId: 'category1',
                destItems: categoryRows,
                destCategoryChannelIds: categories[0].channel_ids,
                draggedId: 'channelC',
                draggedIds: undefined,
                destinationIndex: 3,
                combineTargetId: undefined,
            });
            expect(props.actions.stopDragging).toHaveBeenCalled();
        });

        test('passes a drop of a channel on the row of a space as a combine', () => {
            const {props, instance} = setup();

            instance.onDragEnd(drop('channelC', {droppableId: 'category2', index: 0}, null, {draggableId: 'space1', droppableId: 'category1'}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith(expect.objectContaining({
                sourceCategoryId: 'category2',
                destCategoryId: 'category1',
                draggedId: 'channelC',
                combineTargetId: 'space1',
            }));
        });

        test('passes a drop on the header of a space the user is not in as a combine too', () => {
            const rows = items([['spaceHeader_category1_space2', 'spaceHeader', 'space2'], ['childC', 'child', 'space2']]);
            const {props, instance} = setup({itemsByCategory: {category1: rows, category2: otherRows}});

            instance.onDragEnd(drop('channelC', {droppableId: 'category2', index: 0}, null, {draggableId: 'spaceHeader_category1_space2', droppableId: 'category1'}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith(expect.objectContaining({combineTargetId: 'spaceHeader_category1_space2'}));
        });

        test('treats a drop on the row of its own space as the place just below that row', () => {
            const {props, instance} = setup();

            instance.onDragEnd(drop('childB', {droppableId: 'category1', index: 3}, null, {draggableId: 'space1', droppableId: 'category1'}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith(expect.objectContaining({
                draggedId: 'childB',
                destinationIndex: 2,
                combineTargetId: undefined,
            }));
        });

        test('treats a drop on any other row as the place just below that row', () => {
            const {props, instance} = setup();

            instance.onDragEnd(drop('channelC', {droppableId: 'category2', index: 0}, null, {draggableId: 'channelB', droppableId: 'category1'}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith(expect.objectContaining({
                draggedId: 'channelC',
                destinationIndex: 5,
                combineTargetId: undefined,
            }));
        });

        test('moves the selected channels together, in the order the sidebar shows them', () => {
            const {props, instance} = setup({
                multiSelectedChannelIds: ['channelB', 'channelA'],
                displayedChannels: ['channelA', 'space1', 'childA', 'childB', 'channelB'].map((id) => TestHelper.getChannelMock({id})),
            });

            instance.onDragEnd(drop('channelB', {droppableId: 'category1', index: 4}, {droppableId: 'category1', index: 0}));

            expect(props.actions.dropInSidebar).toHaveBeenCalledWith(expect.objectContaining({
                draggedId: 'channelB',
                draggedIds: ['channelA', 'channelB'],
                destinationIndex: 0,
            }));
        });

        test('does nothing when the drop is cancelled or lands nowhere', () => {
            const {props, instance} = setup();

            instance.onDragEnd({...drop('channelA', {droppableId: 'category1', index: 0}, {droppableId: 'category1', index: 2}), reason: 'CANCEL'});
            instance.onDragEnd(drop('channelA', {droppableId: 'category1', index: 0}, null));

            expect(props.actions.dropInSidebar).not.toHaveBeenCalled();
            expect(props.actions.stopDragging).toHaveBeenCalledTimes(2);
        });

        test('does not render the Spaces category while it is empty, and numbers the rest without a gap', () => {
            const spacesCategory = {...baseProps.categories[0], id: 'spaces_category', type: CategoryTypes.SPACES, channel_ids: []};
            const props = {
                ...baseProps,
                categories: [baseProps.categories[0], spacesCategory, {...baseProps.categories[0], id: 'category3', type: CategoryTypes.CUSTOM}],
                itemsByCategory: {...baseProps.itemsByCategory, spaces_category: [], category3: []},
                actions: {...baseProps.actions, moveCategory: jest.fn()},
            };
            const ref = React.createRef<SidebarListComponent>();
            renderWithContext(
                <SidebarListComponent
                    {...props}
                    intl={intl}
                    ref={ref}
                />,
            );

            expect(ref.current!.getHiddenCategoryIds()).toEqual(new Set(['spaces_category']));

            ref.current!.onDragEnd({
                reason: 'DROP',
                type: 'SIDEBAR_CATEGORY',
                source: {droppableId: 'droppable-categories', index: 0},
                destination: {droppableId: 'droppable-categories', index: 1},
                combine: null,
                draggableId: 'category1',
                mode: 'SNAP' as MovementMode,
            });

            // Dropped after category3, past the hidden Spaces category.
            expect(props.actions.moveCategory).toHaveBeenCalledWith(baseProps.currentTeam.id, 'category1', 2);
        });
    });
});
