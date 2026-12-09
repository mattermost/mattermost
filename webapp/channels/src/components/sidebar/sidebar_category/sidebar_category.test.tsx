// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {DragDropContext, Droppable} from '@hello-pangea/dnd';
import React from 'react';

import {CategorySorting} from '@mattermost/types/channel_categories';

import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {DraggingStateTypes, DraggingStates} from 'utils/constants';

import SidebarCategory from './sidebar_category';

// Mock child components
jest.mock('./sidebar_category_menu', () => () => <div id='mock-category-menu'/>);
jest.mock('./sidebar_category_sorting_menu', () => () => <div id='mock-sorting-menu'/>);
jest.mock('../sidebar_channel', () => ({channelId, channelIndex, isNested, isHiddenForDrag, isCategoryCollapsed}: {channelId: string; channelIndex: number; isNested?: boolean; isHiddenForDrag?: boolean; isCategoryCollapsed: boolean}) => (
    <li
        id='mock-sidebar-channel'
        data-testid={`channel-${channelId}`}
        data-index={channelIndex}
        data-nested={String(Boolean(isNested))}
        data-hidden-for-drag={String(Boolean(isHiddenForDrag))}
        data-category-collapsed={String(isCategoryCollapsed)}
    />
));
jest.mock('../sidebar_space_row', () => ({itemId, spaceId, isHeader, index, childIds, isCollapsed, isInDroppable}: {itemId: string; spaceId: string; isHeader: boolean; index: number; childIds: string[]; isCollapsed: boolean; isInDroppable: boolean}) => (
    <li
        data-testid={`space-${itemId}`}
        data-space-id={spaceId}
        data-header={String(isHeader)}
        data-index={index}
        data-child-ids={childIds.join(',')}
        data-collapsed={String(isCollapsed)}
        data-in-droppable={String(isInDroppable)}
    />
));

const mockDroppableProps: Array<{droppableId: string; isCombineEnabled?: boolean}> = [];
jest.mock('@hello-pangea/dnd', () => {
    const actual = jest.requireActual('@hello-pangea/dnd');
    return {
        ...actual,
        Droppable: (props: {droppableId: string; isCombineEnabled?: boolean}) => {
            mockDroppableProps.push(props);
            return <actual.Droppable {...props}/>;
        },
    };
});
jest.mock('../add_channels_cta_button', () => () => <div id='mock-add-channels-button'/>);
jest.mock('../invite_members_button', () => () => <div id='mock-invite-members-button'/>);

// Suppress @hello-pangea/dnd console errors in tests
beforeEach(() => {
    jest.spyOn(console, 'error').mockImplementation(() => {});
});

afterEach(() => {
    jest.restoreAllMocks();
});

describe('components/sidebar/sidebar_category', () => {
    const baseProps = {
        category: {
            id: 'category1',
            team_id: 'team1',
            user_id: '',
            type: CategoryTypes.CUSTOM,
            display_name: 'custom_category_1',
            channel_ids: ['channel_id'],
            sorting: CategorySorting.Alphabetical,
            muted: false,
            collapsed: false,
        },
        items: [{id: 'channel_id', kind: 'channel' as const, depth: 0 as const, visibleWhenCollapsed: false}],
        categoryIndex: 0,
        draggingState: {},
        setChannelRef: jest.fn(),
        handleOpenMoreDirectChannelsModal: jest.fn(),
        isNewCategory: false,
        isDisabled: false,
        limitVisibleDMsGMs: 10000,
        touchedInviteMembersButton: false,
        currentUserId: '',
        isAdmin: false,
        actions: {
            setCategoryCollapsed: jest.fn(),
            setCategorySorting: jest.fn(),
            savePreferences: jest.fn(),
        },
    };

    // Wrapper component to provide DragDropContext and Droppable
    const renderWithDnd = (component: React.ReactElement<any>) => {
        const onDragEnd = () => {};
        return renderWithContext(
            <DragDropContext onDragEnd={onDragEnd}>
                <Droppable
                    droppableId='sidebar-categories'
                    type='SIDEBAR_CATEGORY'
                >
                    {(provided) => (
                        <div
                            ref={provided.innerRef}
                            {...provided.droppableProps}
                        >
                            {component}
                            {provided.placeholder}
                        </div>
                    )}
                </Droppable>
            </DragDropContext>,
        );
    };

    beforeEach(() => {
        baseProps.actions.setCategoryCollapsed.mockClear();
    });

    test('should render', () => {
        renderWithDnd(<SidebarCategory {...baseProps}/>);

        expect(screen.getByText('custom_category_1')).toBeInTheDocument();
        expect(document.querySelector('#mock-category-menu')).toBeInTheDocument();
    });

    test('should render when isNewCategory', () => {
        const props = {
            ...baseProps,
            isNewCategory: true,
            category: {
                ...baseProps.category,
                channel_ids: [],
            },
            items: [],
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(screen.getByText('new')).toBeInTheDocument();
        expect(screen.getByText('Drag channels here...')).toBeInTheDocument();
    });

    test('should render when collapsed', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                collapsed: true,
            },
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(screen.getByText('custom_category_1')).toBeInTheDocument();
        expect(document.querySelector('.isCollapsed')).toBeInTheDocument();
    });

    test('should render when the category is DM and there are no DMs to display', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                type: CategoryTypes.DIRECT_MESSAGES,
                sorting: CategorySorting.Recency,
            },
            items: [],
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(document.querySelector('#mock-sorting-menu')).toBeInTheDocument();
    });

    test('should render when there are no channels to display', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                type: CategoryTypes.FAVORITES,
                display_name: 'Favorites',
            },
            items: [],
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        // Favorites category with no channels should not render
        expect(screen.queryByText('Favorites')).not.toBeInTheDocument();
        expect(document.querySelector('.SidebarChannelGroup')).not.toBeInTheDocument();
    });

    test('should render when sorting is set to by recency', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                type: CategoryTypes.DIRECT_MESSAGES,
                sorting: CategorySorting.Recency,
            },
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(document.querySelector('#mock-sorting-menu')).toBeInTheDocument();
    });

    test('should collapse the channel on toggle when it is not collapsed', async () => {
        renderWithDnd(<SidebarCategory {...baseProps}/>);

        await userEvent.click(screen.getByText('custom_category_1'));

        expect(baseProps.actions.setCategoryCollapsed).toHaveBeenCalledWith('category1', true);
    });

    test('should un-collapse the channel on toggle when it is collapsed', async () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                collapsed: true,
            },
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        await userEvent.click(screen.getByText('custom_category_1'));

        expect(baseProps.actions.setCategoryCollapsed).toHaveBeenCalledWith('category1', false);
    });

    test('should not show category menu for managed categories', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                type: CategoryTypes.MANAGED,
                display_name: 'Admin Category',
            },
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(screen.getByText('Admin Category')).toBeInTheDocument();
        expect(document.querySelector('#mock-category-menu')).not.toBeInTheDocument();
    });

    test('should render managed category with its display name', () => {
        const props = {
            ...baseProps,
            category: {
                ...baseProps.category,
                type: CategoryTypes.MANAGED,
                display_name: 'Active Operations',
            },
        };

        renderWithDnd(<SidebarCategory {...props}/>);

        expect(screen.getByText('Active Operations')).toBeInTheDocument();
    });
    describe('with spaces', () => {
        const channel = (id: string) => ({id, kind: 'channel' as const, depth: 0 as const, visibleWhenCollapsed: false});
        const space = (id: string, visibleWhenCollapsed = false) => ({id, kind: 'space' as const, spaceId: id, depth: 0 as const, visibleWhenCollapsed});
        const header = (spaceId: string) => ({id: `spaceHeader_category1_${spaceId}`, kind: 'spaceHeader' as const, spaceId, depth: 0 as const, visibleWhenCollapsed: false});
        const child = (id: string, spaceId: string) => ({id, kind: 'child' as const, spaceId, depth: 1 as const, visibleWhenCollapsed: false});

        const items = [
            channel('channel1'),
            space('space1'),
            child('child1', 'space1'),
            child('child2', 'space1'),
            header('space2'),
            child('child3', 'space2'),
            channel('channel2'),
        ];

        beforeEach(() => {
            mockDroppableProps.length = 0;
        });

        test('renders channels and spaces interleaved, numbered by their place in the category', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    items={items}
                />,
            );

            const rows = Array.from(document.querySelectorAll('.NavGroupContent > li'));
            expect(rows.map((row) => row.getAttribute('data-testid'))).toEqual([
                'channel-channel1',
                'space-space1',
                'channel-child1',
                'channel-child2',
                'space-spaceHeader_category1_space2',
                'channel-child3',
                'channel-channel2',
            ]);
            expect(rows.map((row) => row.getAttribute('data-index'))).toEqual(['0', '1', '2', '3', '4', '5', '6']);
        });

        test('nests the channels of a space and gives the space row the ids to add up', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    items={items}
                />,
            );

            expect(screen.getByTestId('channel-channel1')).toHaveAttribute('data-nested', 'false');
            expect(screen.getByTestId('channel-child1')).toHaveAttribute('data-nested', 'true');
            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-header', 'false');
            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-child-ids', 'child1,child2');
            expect(screen.getByTestId('space-spaceHeader_category1_space2')).toHaveAttribute('data-header', 'true');
            expect(screen.getByTestId('space-spaceHeader_category1_space2')).toHaveAttribute('data-space-id', 'space2');
            expect(screen.getByTestId('space-spaceHeader_category1_space2')).toHaveAttribute('data-child-ids', 'child3');
        });

        test('keeps a space row in view while its category is collapsed if one of its channels is', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    category={{...baseProps.category, collapsed: true}}
                    items={[space('space1', true), child('child1', 'space1'), space('space2'), child('child2', 'space2')]}
                />,
            );

            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-collapsed', 'false');
            expect(screen.getByTestId('space-space2')).toHaveAttribute('data-collapsed', 'true');
        });

        test('shows the space rows of an expanded category', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    items={items}
                />,
            );

            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-collapsed', 'false');
            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-in-droppable', 'true');
        });

        test('takes the channels of a space out of sight while the space is dragged', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    items={items}
                    draggingState={{state: DraggingStates.DURING, id: 'space1', type: DraggingStateTypes.CHANNEL}}
                />,
            );

            expect(screen.getByTestId('channel-child1')).toHaveAttribute('data-hidden-for-drag', 'true');
            expect(screen.getByTestId('channel-child2')).toHaveAttribute('data-hidden-for-drag', 'true');
            expect(screen.getByTestId('channel-child3')).toHaveAttribute('data-hidden-for-drag', 'false');
            expect(screen.getByTestId('channel-channel1')).toHaveAttribute('data-hidden-for-drag', 'false');
        });

        test('renders a space row outside of the drag and drop list in a managed category', () => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    category={{...baseProps.category, type: CategoryTypes.MANAGED}}
                    items={[space('space1'), child('child1', 'space1')]}
                />,
            );

            expect(screen.getByTestId('space-space1')).toHaveAttribute('data-in-droppable', 'false');
        });

        test('hides the Spaces category until it has a space, and shows it with one', () => {
            const spacesCategory = {...baseProps.category, type: CategoryTypes.SPACES, display_name: 'Spaces', channel_ids: []};

            const {unmount} = renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    category={spacesCategory}
                    items={[]}
                />,
            );
            expect(document.querySelector('.SidebarChannelGroup')).not.toBeInTheDocument();
            unmount();

            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    category={{...spacesCategory, channel_ids: ['space1']}}
                    items={[space('space1')]}
                />,
            );
            expect(screen.getByText('SPACES')).toBeInTheDocument();
            expect(screen.getByTestId('space-space1')).toBeInTheDocument();
        });

        test.each([
            ['a channel is dragged and the category has a space', {canCombineDrag: true, items, expected: true}],
            ['a channel is dragged and the category has no space', {canCombineDrag: true, items: [channel('channel1')], expected: false}],
            ['a space or several channels are dragged', {canCombineDrag: false, items, expected: false}],
            ['nothing is dragged', {canCombineDrag: undefined, items, expected: false}],
        ])('enables combining on the category droppable only when %s', (_name, {canCombineDrag, items: categoryItems, expected}) => {
            renderWithDnd(
                <SidebarCategory
                    {...baseProps}
                    items={categoryItems}
                    canCombineDrag={canCombineDrag}
                />,
            );

            const droppable = mockDroppableProps.find((props) => props.droppableId === 'category1');
            expect(Boolean(droppable?.isCombineEnabled)).toBe(expected);
        });
    });
});
