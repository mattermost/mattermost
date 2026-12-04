// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {DragDropContext, Droppable} from '@hello-pangea/dnd';
import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import SidebarSpaceRow from './sidebar_space_row';

type DraggableSnapshot = {combineTargetFor?: string | null};
let mockSnapshot: DraggableSnapshot = {};
jest.mock('@hello-pangea/dnd', () => {
    const actual = jest.requireActual('@hello-pangea/dnd');
    return {
        ...actual,
        Draggable: ({children, ...props}: {children: (provided: unknown, snapshot: unknown) => React.ReactNode}) => (
            <actual.Draggable {...props}>
                {(provided: unknown, snapshot: Record<string, unknown>) => children(provided, {...snapshot, ...mockSnapshot})}
            </actual.Draggable>
        ),
    };
});

function makeChannel(id: string, displayName: string, spaceId = '') {
    return TestHelper.getChannelMock({id, name: id, display_name: displayName, team_id: 'team1', space_id: spaceId, delete_at: 0});
}

function makeState(overrides: DeepPartial<GlobalState> = {}): DeepPartial<GlobalState> {
    const base: DeepPartial<GlobalState> = {
        entities: {
            general: {config: {FeatureFlagSpaces: 'true'}},
            teams: {
                currentTeamId: 'team1',
                teams: {team1: TestHelper.getTeamMock({id: 'team1', name: 'team-name'})},
            },
            users: {currentUserId: 'user1', profiles: {user1: TestHelper.getUserMock({id: 'user1', locale: 'en'})}},
            channels: {
                currentChannelId: 'child1',
                channels: {
                    space1: makeChannel('space1', 'Incident response'),
                    child1: makeChannel('child1', 'War room', 'space1'),
                    child2: makeChannel('child2', 'Postmortems', 'space2'),
                },
                messageCounts: {space1: {total: 10}, child1: {total: 10}, child2: {total: 10}},
                myMembers: {
                    space1: {channel_id: 'space1', user_id: 'user1', notify_props: {}, mention_count: 0, msg_count: 10},
                    child1: {channel_id: 'child1', user_id: 'user1', notify_props: {}, mention_count: 2, msg_count: 10},
                    child2: {channel_id: 'child2', user_id: 'user1', notify_props: {}, mention_count: 3, msg_count: 7},
                },
            },
            spaces: {
                byTeam: {
                    team1: [
                        {id: 'space1', team_id: 'team1', name: 'space1', display_name: 'Incident response', type: 'O', purpose: '', is_member: true},
                        {id: 'space2', team_id: 'team1', name: 'space2', display_name: 'Security reviews', type: 'P', purpose: '', is_member: false},
                    ],
                },
            },
        },
    };

    return {...base, ...overrides, entities: {...base.entities, ...overrides.entities}};
}

describe('components/sidebar/sidebar_space_row', () => {
    const baseProps = {
        itemId: 'space1',
        spaceId: 'space1',
        isHeader: false,
        index: 0,
        childIds: ['child1'],
        isInDroppable: true,
        isCollapsed: false,
        isAutoSortedCategory: false,
        setChannelRef: jest.fn(),
    };

    const renderRow = (props: Partial<React.ComponentProps<typeof SidebarSpaceRow>> = {}, state = makeState()) => {
        return renderWithContext(
            <DragDropContext onDragEnd={jest.fn()}>
                <Droppable droppableId='category1'>
                    {(provided) => (
                        <ul
                            ref={provided.innerRef}
                            {...provided.droppableProps}
                        >
                            <SidebarSpaceRow
                                {...baseProps}
                                {...props}
                            />
                            {provided.placeholder}
                        </ul>
                    )}
                </Droppable>
            </DragDropContext>,
            state,
        );
    };

    beforeEach(() => {
        mockSnapshot = {};
        baseProps.setChannelRef.mockClear();
    });

    test('renders a member space as a link to its space URL with the layers icon', () => {
        const {container} = renderRow();

        const link = screen.getByRole('link', {name: /Incident response space/});
        expect(link).toHaveAttribute('href', '/team-name/spaces/space1');
        expect(link).toHaveAttribute('id', 'sidebarItem_space1');
        expect(container.querySelector('.icon-layers-outline')).toBeInTheDocument();
    });

    test('adds up the mentions of the space and the channels under it', () => {
        renderRow();

        expect(screen.getByRole('link', {name: /Incident response space, 2 mentions/})).toBeInTheDocument();
        expect(screen.getByTestId('sidebarSpaceRow')).toHaveTextContent('2');
        expect(screen.getByTestId('sidebarSpaceRow')).toHaveClass('unread');
    });

    test('is active only while the space is the current channel', () => {
        const {unmount} = renderRow();

        expect(screen.getByRole('link', {name: /Incident response/})).not.toHaveAttribute('aria-current');
        expect(screen.getByTestId('sidebarSpaceRow')).not.toHaveClass('active');
        unmount();

        renderRow({}, makeState({entities: {channels: {currentChannelId: 'space1'}}}));

        expect(screen.getByRole('link', {name: /Incident response/})).toHaveAttribute('aria-current', 'page');
        expect(screen.getByTestId('sidebarSpaceRow')).toHaveClass('active');
    });

    test('takes the link out of the tab order while it is out of sight', () => {
        renderRow({isCollapsed: true});

        expect(screen.getByRole('link', {name: /Incident response/})).toHaveAttribute('tabindex', '-1');
        expect(screen.getByTestId('sidebarSpaceRow')).toHaveClass('collapsed');
    });

    test('hands the row element to setChannelRef and takes it back when the row unmounts', () => {
        const {unmount} = renderRow();

        expect(baseProps.setChannelRef).toHaveBeenCalledWith('space1', expect.any(HTMLElement));

        baseProps.setChannelRef.mockClear();
        unmount();

        expect(baseProps.setChannelRef).toHaveBeenCalledWith('space1', null);
    });

    test('renders the header of a space the user is not in as a disabled row that is not a link', () => {
        renderRow({itemId: 'spaceHeader_category1_space2', spaceId: 'space2', isHeader: true, childIds: ['child2']});

        expect(screen.queryByRole('link', {name: /Security reviews/})).not.toBeInTheDocument();

        const header = screen.getByText('Security reviews').closest('[aria-disabled="true"]');
        expect(header).toBeInTheDocument();
        expect(header).not.toHaveAttribute('href');
        expect(header).toHaveAccessibleDescription('You\'re not a member of this space');
        expect(screen.getByTestId('sidebarSpaceHeader')).toBeInTheDocument();
    });

    test('shows the mentions of the channels under the header of a space the user is not in', () => {
        renderRow({itemId: 'spaceHeader_category1_space2', spaceId: 'space2', isHeader: true, childIds: ['child2']});

        expect(screen.getByText('Security reviews').closest('[aria-disabled="true"]')).toHaveTextContent('3');
    });

    test('does not drag a header', () => {
        renderRow({itemId: 'spaceHeader_category1_space2', spaceId: 'space2', isHeader: true, childIds: ['child2']});

        expect(screen.getByTestId('sidebarSpaceHeader')).not.toHaveAttribute('data-rfd-drag-handle-draggable-id');
        expect(screen.getByTestId('sidebarSpaceHeader')).toHaveAttribute('data-rfd-draggable-id', 'spaceHeader_category1_space2');
    });

    test('can be dragged as a space', () => {
        renderRow();

        expect(screen.getByTestId('sidebarSpaceRow')).toHaveAttribute('data-rfd-drag-handle-draggable-id', 'space1');
    });

    test('highlights the row while a channel is held over it', () => {
        const {unmount} = renderRow();
        expect(screen.getByTestId('sidebarSpaceRow')).not.toHaveClass('SidebarSpaceRow--combineTarget');
        unmount();

        mockSnapshot = {combineTargetFor: 'channel1'};
        renderRow();

        expect(screen.getByTestId('sidebarSpaceRow')).toHaveClass('SidebarSpaceRow--combineTarget');
    });

    test('highlights the header of a space the user is not in while a channel is held over it', () => {
        mockSnapshot = {combineTargetFor: 'channel1'};
        renderRow({itemId: 'spaceHeader_category1_space2', spaceId: 'space2', isHeader: true, childIds: ['child2']});

        expect(screen.getByTestId('sidebarSpaceHeader')).toHaveClass('SidebarSpaceRow--combineTarget');
    });

    test('renders without the drag and drop list for the rows of a managed category', () => {
        renderWithContext(
            <ul>
                <SidebarSpaceRow
                    {...baseProps}
                    isInDroppable={false}
                />
            </ul>,
            makeState(),
        );

        expect(screen.getByRole('link', {name: /Incident response/})).toBeInTheDocument();
        expect(screen.getByTestId('sidebarSpaceRow')).not.toHaveAttribute('data-rfd-draggable-id');
    });

    test('renders nothing when the space is not known', () => {
        renderRow({itemId: 'unknown', spaceId: 'unknown'});

        expect(screen.queryByTestId('sidebarSpaceRow')).not.toBeInTheDocument();
    });
});
