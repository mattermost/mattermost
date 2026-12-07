// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {DragDropContext, Droppable} from '@hello-pangea/dnd';
import {createMemoryHistory} from 'history';
import React from 'react';

import type {ChannelType} from '@mattermost/types/channels';

import SidebarChannel from 'components/sidebar/sidebar_channel/sidebar_channel';

import {act, fireEvent, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {StoragePrefixes} from 'utils/constants';

import type {SidebarChannelChildrenRegistration} from 'types/store/plugins';

// The global mock replaces useHistory, but these tests navigate a real memory history.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

jest.mock('components/tours/onboarding_tour', () => ({
    ChannelsAndDirectMessagesTour: () => null,
}));

jest.mock('components/sidebar/sidebar_channel/sidebar_direct_channel', () => () => <div>{'Direct Channel'}</div>);
jest.mock('components/sidebar/sidebar_channel/sidebar_group_channel', () => () => <div>{'Group Channel'}</div>);

describe('components/sidebar/sidebar_channel', () => {
    const baseProps = {
        channel: {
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
        },
        channelId: 'channel_id',
        isDraggable: false,
        channelIndex: 0,
        currentTeamName: 'team_name',
        unreadMentions: 0,
        isUnread: false,
        setChannelRef: jest.fn(),
        isCategoryCollapsed: false,
        isCurrentChannel: false,
        isAutoSortedCategory: false,
        isCategoryDragged: false,
        isDropDisabled: false,
        draggingState: {},
        multiSelectedChannelIds: [],
        autoSortedCategoryIds: new Set<string>(),
        isChannelSelected: false,
        collapseCategoryWithUnreads: false,
    };

    test('should not be collapsed when there are unread messages', () => {
        const props = {
            ...baseProps,
            isCategoryCollapsed: true,
            isUnread: true,
        };

        renderWithContext(
            <SidebarChannel {...props}/>,
        );

        expect(screen.getByRole('listitem')).toHaveClass('expanded');
    });

    test('should not be collapsed if channel is current channel', () => {
        const props = {
            ...baseProps,
            isCategoryCollapsed: true,
            isCurrentChannel: true,
        };

        renderWithContext(
            <SidebarChannel {...props}/>,
        );

        expect(screen.getByRole('listitem')).toHaveClass('expanded');
    });

    describe('collapse category with unread channels', () => {
        const mutedMentionProps = {
            isUnread: true,
            unreadMentions: 2,
        };

        test('with the setting off, should keep unread and current channels in a collapsed category', () => {
            const {rerender} = renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    isCategoryCollapsed={true}
                    isUnread={true}
                />,
            );
            expect(screen.getByRole('listitem')).toHaveClass('expanded');

            rerender(
                <SidebarChannel
                    {...baseProps}
                    isCategoryCollapsed={true}
                    isCurrentChannel={true}
                />,
            );
            expect(screen.getByRole('listitem')).toHaveClass('expanded');
        });

        test('with the setting on, should hide an unread channel in a collapsed category', () => {
            renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    collapseCategoryWithUnreads={true}
                    isCategoryCollapsed={true}
                    isUnread={true}
                />,
            );

            expect(screen.getByRole('listitem')).toHaveClass('collapsed');
        });

        test('with the setting on, should hide a muted channel with a mention count in a collapsed category', () => {
            renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    {...mutedMentionProps}
                    collapseCategoryWithUnreads={true}
                    isCategoryCollapsed={true}
                />,
            );

            expect(screen.getByRole('listitem')).toHaveClass('collapsed');
        });

        test('with the setting on, should keep the current channel in a collapsed category', () => {
            renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    collapseCategoryWithUnreads={true}
                    isCategoryCollapsed={true}
                    isCurrentChannel={true}
                    isUnread={true}
                />,
            );

            expect(screen.getByRole('listitem')).toHaveClass('expanded');
        });

        test('with the setting on, should keep every channel in an open category', () => {
            const {rerender} = renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    collapseCategoryWithUnreads={true}
                />,
            );
            expect(screen.getByRole('listitem')).toHaveClass('expanded');

            rerender(
                <SidebarChannel
                    {...baseProps}
                    collapseCategoryWithUnreads={true}
                    isUnread={true}
                />,
            );
            expect(screen.getByRole('listitem')).toHaveClass('expanded');

            rerender(
                <SidebarChannel
                    {...baseProps}
                    {...mutedMentionProps}
                    collapseCategoryWithUnreads={true}
                />,
            );
            expect(screen.getByRole('listitem')).toHaveClass('expanded');
        });
    });

    describe('children registered by plugins', () => {
        const stateWithChildren = (registrations: SidebarChannelChildrenRegistration[]) => ({
            plugins: {
                components: {
                    SidebarChannelChildren: registrations,
                },
            },
        });

        const registration = (partial: Partial<SidebarChannelChildrenRegistration> = {}): SidebarChannelChildrenRegistration => ({
            id: 'reg1',
            pluginId: 'test-plugin',
            matcher: (state, channel) => channel.id === 'channel_id',
            component: ({channel, currentTeamName, isCurrentChannel}) => (
                <div data-testid='plugin-children'>{`children of ${channel.id} on ${currentTeamName} ${isCurrentChannel}`}</div>
            ),
            ...partial,
        });

        test('should not render anything extra without registrations', () => {
            renderWithContext(<SidebarChannel {...baseProps}/>);

            expect(screen.getByRole('listitem')).not.toHaveClass('hasChildren');
            expect(document.querySelector('.SidebarChannel__children')).not.toBeInTheDocument();
        });

        test('should render the children of a matching registration inside the item', () => {
            renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    isCurrentChannel={true}
                />,
                stateWithChildren([registration()]),
            );

            const item = screen.getByRole('listitem');
            expect(item).toHaveClass('hasChildren');
            expect(item).toContainElement(screen.getByTestId('plugin-children'));
            expect(screen.getByTestId('plugin-children')).toHaveTextContent('children of channel_id on team_name true');
        });

        test('should not render registrations whose matcher does not select the channel', () => {
            renderWithContext(
                <SidebarChannel {...baseProps}/>,
                stateWithChildren([registration({matcher: () => false})]),
            );

            expect(screen.queryByTestId('plugin-children')).not.toBeInTheDocument();
            expect(screen.getByRole('listitem')).not.toHaveClass('hasChildren');
        });

        test('should keep the item when a plugin component throws', () => {
            const consoleSpy = jest.spyOn(console, 'error').mockImplementation(() => {});
            const Broken = () => {
                throw new Error('boom');
            };

            renderWithContext(
                <SidebarChannel {...baseProps}/>,
                stateWithChildren([registration({component: Broken})]),
            );

            expect(screen.getByRole('listitem')).toBeInTheDocument();
            expect(screen.queryByTestId('plugin-children')).not.toBeInTheDocument();

            consoleSpy.mockRestore();
        });

        test('should stay inside a collapsed category with the item', () => {
            renderWithContext(
                <SidebarChannel
                    {...baseProps}
                    isCategoryCollapsed={true}
                />,
                stateWithChildren([registration()]),
            );

            expect(screen.getByRole('listitem')).toHaveClass('collapsed');
            expect(screen.getByRole('listitem')).toContainElement(screen.getByTestId('plugin-children'));
        });

        describe('when draggable', () => {
            const renderDraggable = (onDragStart: jest.Mock, onClick: jest.Mock) => {
                const Children = () => (
                    <div>
                        <button onClick={onClick}>{'Show more'}</button>
                        <span>{'Plain text'}</span>
                    </div>
                );

                renderWithContext(
                    <DragDropContext
                        onDragStart={onDragStart}
                        onDragEnd={jest.fn()}
                    >
                        <Droppable droppableId='category'>
                            {(provided) => (
                                <ul
                                    ref={provided.innerRef}
                                    {...provided.droppableProps}
                                >
                                    <SidebarChannel
                                        {...baseProps}
                                        isDraggable={true}
                                    />
                                    {provided.placeholder}
                                </ul>
                            )}
                        </Droppable>
                    </DragDropContext>,
                    stateWithChildren([registration({component: Children})]),
                );
            };

            const dragFrom = (element: HTMLElement) => {
                fireEvent.mouseDown(element, {button: 0, clientX: 10, clientY: 10});
                fireEvent.mouseMove(window, {button: 0, clientX: 40, clientY: 40});
            };

            test('should render the children inside the item but outside the drag handle', () => {
                renderDraggable(jest.fn(), jest.fn());

                const button = screen.getByRole('button', {name: 'Show more'});
                expect(screen.getByRole('listitem')).toContainElement(button);
                expect(button.closest('.SidebarChannel__dragHandle')).toBeNull();
            });

            test('should start a drag from the channel link', async () => {
                const onDragStart = jest.fn();
                renderDraggable(onDragStart, jest.fn());

                dragFrom(document.querySelector('.SidebarChannel__dragHandle') as HTMLElement);

                await waitFor(() => expect(onDragStart).toHaveBeenCalledTimes(1));
            });

            test.each([
                ['an interactive element', () => screen.getByRole('button', {name: 'Show more'})],
                ['plain text', () => screen.getByText('Plain text')],
            ])('should not start a drag from %s of the children', async (_, getElement) => {
                const onDragStart = jest.fn();
                renderDraggable(onDragStart, jest.fn());

                dragFrom(getElement());
                await new Promise((resolve) => setTimeout(resolve, 100));

                expect(onDragStart).not.toHaveBeenCalled();
            });

            test('should keep clicks on the children working', async () => {
                const onClick = jest.fn();
                renderDraggable(jest.fn(), onClick);

                await userEvent.click(screen.getByRole('button', {name: 'Show more'}));

                expect(onClick).toHaveBeenCalledTimes(1);
            });
        });
    });

    describe('plugin sub-items', () => {
        const channel = {...baseProps.channel, name: 'town-square'};
        const storageKey = `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEMS_EXPANDED}user_id_team_id_channel_id`;

        const items = [
            {id: 'a', label: 'Board view', subpath: 'views/a', iconName: 'view-grid-plus-outline'},
            {id: 'b', label: 'Table view', subpath: 'views/b'},
        ];

        const makeState = (extra: Record<string, unknown> = {}, subItems: unknown[] = items) => ({
            entities: {
                users: {currentUserId: 'user_id'},
                teams: {currentTeamId: 'team_id'},
            },
            plugins: {
                components: {
                    ChannelSidebarSubItems: [{id: 'reg', pluginId: 'plugin', getItems: () => subItems}],
                },
            },
            ...extra,
        });

        const storedExpanded = (expanded: boolean) => ({
            storage: {storage: {[storageKey]: {value: expanded, timestamp: new Date()}}},
        });

        const renderChannel = (
            props: Record<string, unknown> = {},
            state: Record<string, unknown> = makeState(),
            path = '/team_name/channels/town-square',
        ) => {
            const history = createMemoryHistory({initialEntries: [path]});
            const sidebarChannel = (
                <SidebarChannel
                    {...baseProps}
                    channel={channel}
                    {...props}
                />
            );
            const result = renderWithContext(
                props.isDraggable ? (
                    <DragDropContext onDragEnd={jest.fn()}>
                        <Droppable droppableId='category'>
                            {(provided) => (
                                <div
                                    ref={provided.innerRef}
                                    {...provided.droppableProps}
                                >
                                    {sidebarChannel}
                                    {provided.placeholder}
                                </div>
                            )}
                        </Droppable>
                    </DragDropContext>
                ) : sidebarChannel,
                state,
                {history},
            );
            return {...result, history};
        };

        const getToggle = () => screen.getByRole('button', {name: /^(Expand|Collapse) channel_display_name$/});

        test('should not render a toggle or list when there are no sub-items', () => {
            renderChannel({}, makeState({}, []));

            expect(screen.queryByRole('button', {name: /^(Expand|Collapse)/})).not.toBeInTheDocument();
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
            expect(screen.getByRole('listitem')).not.toHaveClass('hasSubItems');
        });

        test('should not render sub-items for DM channels', () => {
            renderChannel({channel: {...channel, type: 'D' as ChannelType}});

            expect(screen.queryByRole('button', {name: /^(Expand|Collapse)/})).not.toBeInTheDocument();
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should be collapsed by default', () => {
            renderChannel();

            expect(screen.getAllByRole('listitem')[0]).toHaveClass('hasSubItems');
            expect(getToggle()).toHaveAccessibleName('Expand channel_display_name');
            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
            expect(getToggle()).toHaveAttribute('aria-controls', 'sidebarSubItems_channel_id');
            expect(getToggle().querySelector('i')).toHaveClass('icon-chevron-right');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should show and hide the list with the toggle and persist the choice', async () => {
            const {store, history} = renderChannel();

            await userEvent.click(getToggle());

            expect(getToggle()).toHaveAccessibleName('Collapse channel_display_name');
            expect(getToggle()).toHaveAttribute('aria-expanded', 'true');
            expect(getToggle().querySelector('i')).toHaveClass('icon-chevron-down');
            expect(screen.getByRole('list')).toHaveAttribute('id', 'sidebarSubItems_channel_id');
            expect(screen.getByRole('link', {name: 'Board view'})).toHaveAttribute('href', '/team_name/channels/town-square/views/a');
            expect(screen.getByRole('link', {name: 'Table view'})).toHaveAttribute('href', '/team_name/channels/town-square/views/b');
            expect(store.getState().storage.storage[storageKey].value).toBe(true);
            expect(history.location.pathname).toBe('/team_name/channels/town-square');

            await userEvent.click(getToggle());

            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
            expect(store.getState().storage.storage).not.toHaveProperty([storageKey]);
        });

        test('should start expanded from the persisted state', () => {
            renderChannel({}, makeState(storedExpanded(true)));

            expect(getToggle()).toHaveAttribute('aria-expanded', 'true');
            expect(screen.getByRole('list')).toBeInTheDocument();
        });

        test('should keep separate state per channel', () => {
            renderChannel({}, makeState({storage: {storage: {[`${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEMS_EXPANDED}user_id_team_id_other_channel`]: {value: true, timestamp: new Date()}}}}));

            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
        });

        test('should expand and mark the active item when the path matches a sub-item', () => {
            renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/town-square/views/b');

            expect(getToggle()).toHaveAttribute('aria-expanded', 'true');
            expect(screen.getByRole('link', {name: 'Table view'})).toHaveAttribute('aria-current', 'page');
            expect(screen.getByRole('link', {name: 'Board view'})).not.toHaveAttribute('aria-current');

            const channelItem = screen.getAllByRole('listitem')[0];
            expect(channelItem).toHaveClass('active', 'hasSubItems', 'hasActiveSubItem');
        });

        test('should not mark a sub-item active when on the channel root', () => {
            renderChannel({isCurrentChannel: true}, makeState(storedExpanded(true)));

            expect(screen.queryByRole('link', {current: 'page'})).not.toBeInTheDocument();
            expect(screen.getAllByRole('listitem')[0]).not.toHaveClass('hasActiveSubItem');
        });

        test('should not mark a sub-item active when the path is in another channel', () => {
            renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/off-topic/views/b');

            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should persist the expanded state when the path matches a sub-item', () => {
            const {store} = renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/town-square/views/b');

            expect(store.getState().storage.storage[storageKey].value).toBe(true);
        });

        test('should not persist anything when the path matches no sub-item', () => {
            const {store} = renderChannel({isCurrentChannel: true});

            expect(store.getState().storage.storage[storageKey]).toBeUndefined();
        });

        test('should allow collapsing while a sub-item is active and restore the channel active styling', async () => {
            const {store} = renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/town-square/views/b');

            const channelItem = screen.getAllByRole('listitem')[0];
            expect(channelItem).toHaveClass('active', 'hasActiveSubItem');

            await userEvent.click(getToggle());

            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
            expect(getToggle()).toHaveAccessibleName('Expand channel_display_name');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
            expect(channelItem).toHaveClass('active', 'hasSubItems');
            expect(channelItem).not.toHaveClass('hasActiveSubItem');
            expect(store.getState().storage.storage).not.toHaveProperty([storageKey]);
        });

        test('should expand again when navigating to a different sub-item after collapsing', async () => {
            const {store, history} = renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/town-square/views/b');

            await userEvent.click(getToggle());
            expect(screen.queryByRole('list')).not.toBeInTheDocument();

            act(() => {
                history.push('/team_name/channels/town-square/views/a');
            });

            expect(getToggle()).toHaveAttribute('aria-expanded', 'true');
            expect(screen.getByRole('link', {name: 'Board view'})).toHaveAttribute('aria-current', 'page');
            expect(screen.getAllByRole('listitem')[0]).toHaveClass('hasActiveSubItem');
            expect(store.getState().storage.storage[storageKey].value).toBe(true);
        });

        test('should stay collapsed when navigating within the same active sub-item', async () => {
            const {history} = renderChannel({isCurrentChannel: true}, makeState(), '/team_name/channels/town-square/views/b');

            await userEvent.click(getToggle());

            act(() => {
                history.push('/team_name/channels/town-square/views/b/details');
            });

            expect(getToggle()).toHaveAttribute('aria-expanded', 'false');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should not suppress the channel active styling when the list is hidden because the category is dragged', () => {
            renderChannel({isCurrentChannel: true, isCategoryDragged: true}, makeState(), '/team_name/channels/town-square/views/b');

            const channelItem = screen.getByRole('listitem');
            expect(channelItem).toHaveClass('active', 'collapsed');
            expect(channelItem).not.toHaveClass('hasActiveSubItem');
        });

        test('should hide the list when the category is collapsed', () => {
            renderChannel({isCategoryCollapsed: true}, makeState(storedExpanded(true)));

            expect(screen.getByRole('listitem')).toHaveClass('collapsed');
            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should hide the list when the category is being dragged', () => {
            renderChannel({isCategoryDragged: true}, makeState(storedExpanded(true)));

            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });

        test('should show the list in a collapsed category when the channel is current', () => {
            renderChannel({isCategoryCollapsed: true, isCurrentChannel: true}, makeState(storedExpanded(true)));

            expect(screen.getAllByRole('listitem')[0]).toHaveClass('expanded');
            expect(screen.getByRole('list')).toBeInTheDocument();
        });

        test('should show the list in a collapsed category when the channel is unread', () => {
            renderChannel({isCategoryCollapsed: true, isUnread: true}, makeState(storedExpanded(true)));

            expect(screen.getByRole('list')).toBeInTheDocument();
        });

        test('should render the list inside the draggable channel item', () => {
            renderChannel({isDraggable: true}, makeState(storedExpanded(true)));

            const channelItem = screen.getAllByRole('listitem')[0];
            expect(channelItem).toHaveClass('SidebarChannel', 'hasSubItems');
            expect(channelItem).toContainElement(screen.getByRole('list'));
            expect(channelItem).toContainElement(getToggle());
        });

        test('should put the drag handle on the channel row and not on the list item or sub-items', () => {
            const {container} = renderChannel({isDraggable: true}, makeState(storedExpanded(true)));

            const channelItem = screen.getAllByRole('listitem')[0];
            const handle = container.querySelector('[data-rfd-drag-handle-draggable-id="channel_id"]')!;

            expect(handle).toBeInTheDocument();
            expect(handle).toHaveClass('SidebarChannel__dragHandle');
            expect(handle).not.toBe(channelItem);
            expect(channelItem).not.toHaveAttribute('data-rfd-drag-handle-draggable-id');
            expect(channelItem).toHaveAttribute('data-rfd-draggable-id', 'channel_id');
            expect(channelItem).not.toHaveAttribute('tabindex');
            expect(handle).toHaveAttribute('tabindex', '-1');
            expect(handle).not.toHaveAttribute('role', 'button');
            expect(handle).toContainElement(screen.getByRole('link', {name: /channel_display_name/}));
            expect(handle).toContainElement(getToggle());
            expect(handle).not.toContainElement(screen.getByRole('list'));
            expect(handle).not.toContainElement(screen.getByRole('link', {name: 'Board view'}));
        });

        test('should keep a single tab stop for the channel row', () => {
            const {container} = renderChannel({isDraggable: true}, makeState(storedExpanded(true)));

            const tabbable = Array.from(container.querySelectorAll('[tabindex="0"]'));
            expect(tabbable).toHaveLength(1);
            expect(tabbable[0]).toHaveAttribute('id', 'sidebarItem_town-square');
        });

        test('should toggle with the Space key on the chevron', async () => {
            renderChannel({isDraggable: true});

            act(() => getToggle().focus());
            await userEvent.keyboard(' ');

            expect(getToggle()).toHaveAttribute('aria-expanded', 'true');
            expect(screen.getAllByRole('listitem')[0]).not.toHaveClass('dragging');
        });

        test('should not lift the channel with the Space key on the chevron', () => {
            renderChannel({isDraggable: true});

            act(() => getToggle().focus());
            fireEvent.keyDown(getToggle(), {key: ' ', code: 'Space', keyCode: 32});

            expect(screen.getAllByRole('listitem')[0]).not.toHaveClass('dragging');
        });

        test('should lift the channel with the Space key on the drag handle', async () => {
            const {container} = renderChannel({isDraggable: true});
            const channelItem = screen.getAllByRole('listitem')[0];
            const handle = container.querySelector<HTMLElement>('[data-rfd-drag-handle-draggable-id]')!;
            act(() => handle.focus());
            fireEvent.keyDown(handle, {key: ' ', code: 'Space', keyCode: 32});

            await waitFor(() => expect(channelItem).toHaveClass('dragging'));
        });

        test('should not render a drag handle when the channel is not draggable', () => {
            const {container} = renderChannel({isDraggable: false}, makeState(storedExpanded(true)));

            expect(container.querySelector('[data-rfd-drag-handle-draggable-id]')).not.toBeInTheDocument();
            expect(container.querySelector('.SidebarChannel__dragHandle')).not.toBeInTheDocument();
        });

        describe('nested sub-items', () => {
            const nestedItems = [
                {id: 'root', label: 'Root page', subpath: 'pages/root'},
                {id: 'child', label: 'Child page', subpath: 'pages/child', parentId: 'root'},
                {id: 'leaf', label: 'Leaf page', subpath: 'pages/leaf', parentId: 'child'},
                {id: 'other', label: 'Other page', subpath: 'pages/other', parentId: 'root'},
            ];
            const itemKey = (id: string) => `${StoragePrefixes.CHANNEL_SIDEBAR_SUB_ITEM_EXPANDED}user_id_team_id_channel_id_plugin:${id}`;
            const itemToggle = (label: string) => screen.getByRole('button', {name: new RegExp(`^(Expand|Collapse) ${label}$`)});

            test('should expand every ancestor of the active item and persist it', () => {
                const {store} = renderChannel({isCurrentChannel: true}, makeState({}, nestedItems), '/team_name/channels/town-square/pages/leaf');

                expect(screen.getByRole('link', {name: 'Leaf page'})).toHaveAttribute('aria-current', 'page');
                expect(itemToggle('Root page')).toHaveAttribute('aria-expanded', 'true');
                expect(itemToggle('Child page')).toHaveAttribute('aria-expanded', 'true');
                expect(store.getState().storage.storage[itemKey('root')].value).toBe(true);
                expect(store.getState().storage.storage[itemKey('child')].value).toBe(true);
                expect(store.getState().storage.storage[itemKey('leaf')]).toBeUndefined();
            });

            test('should keep an ancestor collapsed after the user collapses it while the item stays active', async () => {
                const {store, history} = renderChannel({isCurrentChannel: true}, makeState({}, nestedItems), '/team_name/channels/town-square/pages/leaf');

                await userEvent.click(itemToggle('Child page'));
                expect(screen.queryByRole('link', {name: 'Leaf page'})).not.toBeInTheDocument();
                expect(store.getState().storage.storage).not.toHaveProperty([itemKey('child')]);
                expect(store.getState().storage.storage[itemKey('root')].value).toBe(true);

                act(() => {
                    history.push('/team_name/channels/town-square/pages/leaf/details');
                });

                expect(itemToggle('Child page')).toHaveAttribute('aria-expanded', 'false');
                expect(screen.queryByRole('link', {name: 'Leaf page'})).not.toBeInTheDocument();
            });

            test('should expand the ancestors again when navigating to another item', async () => {
                const {history} = renderChannel({isCurrentChannel: true}, makeState({}, nestedItems), '/team_name/channels/town-square/pages/leaf');

                await userEvent.click(itemToggle('Child page'));
                await userEvent.click(itemToggle('Root page'));
                expect(screen.queryByRole('link', {name: 'Other page'})).not.toBeInTheDocument();

                act(() => {
                    history.push('/team_name/channels/town-square/pages/other');
                });

                expect(itemToggle('Root page')).toHaveAttribute('aria-expanded', 'true');
                expect(screen.getByRole('link', {name: 'Other page'})).toHaveAttribute('aria-current', 'page');
            });

            test('should not expand collapsed items when no nested item is active', () => {
                const {store} = renderChannel({isCurrentChannel: true}, makeState(storedExpanded(true), nestedItems));

                expect(itemToggle('Root page')).toHaveAttribute('aria-expanded', 'false');
                expect(store.getState().storage.storage[itemKey('root')]).toBeUndefined();
            });
        });

        test('should hide the list while the channel is part of a multi-select drag', () => {
            renderChannel({
                isChannelSelected: true,
                draggingState: {state: 'dragging', id: 'other_channel'},
                multiSelectedChannelIds: ['channel_id', 'other_channel'],
            }, makeState(storedExpanded(true)));

            expect(screen.queryByRole('list')).not.toBeInTheDocument();
        });
    });
});
