// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {DragDropContext, Droppable} from '@hello-pangea/dnd';
import type {DropResult, DragStart, BeforeCapture} from '@hello-pangea/dnd';
import classNames from 'classnames';
import debounce from 'lodash/debounce';
import React, {lazy} from 'react';
import {FormattedMessage, injectIntl, type WrappedComponentProps} from 'react-intl';
import {SpringSystem} from 'rebound';
import type {Spring} from 'rebound';

import type {ChannelCategory} from '@mattermost/types/channel_categories';
import type {Channel} from '@mattermost/types/channels';
import type {Team} from '@mattermost/types/teams';

import {General} from 'mattermost-redux/constants';
import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';

import {toFullListIndex} from 'selectors/views/product_rail';
import type {SidebarItem} from 'selectors/views/sidebar_items';

import {makeAsyncComponent} from 'components/async_load';
import Scrollbars from 'components/common/scrollbars';
import MarkAllAsReadModal from 'components/mark_all_as_read_modal';
import type {Props as MarkAllAsReadModalProps} from 'components/mark_all_as_read_modal';
import SidebarCategory from 'components/sidebar/sidebar_category';

import {findNextUnreadChannelId} from 'utils/channel_utils';
import {Constants, DraggingStates, DraggingStateTypes, ModalIdentifiers} from 'utils/constants';
import {isKeyPressed, cmdOrCtrlPressed} from 'utils/keyboard';
import type {SidebarDropParams} from 'utils/sidebar_drop';
import {mod} from 'utils/utils';

import type {ModalData} from 'types/actions';
import type {DraggingState} from 'types/store';
import type {StaticPage} from 'types/store/lhs';

const DraftsLink = makeAsyncComponent('DraftsLink', lazy(() => import('components/drafts/drafts_link/drafts_link')));
const GlobalThreadsLink = makeAsyncComponent('GlobalThreadsLink', lazy(() => import('components/threading/global_threads_link')));
const RecapsLink = makeAsyncComponent('RecapsLink', lazy(() => import('components/recaps_link')));
const UnreadChannelIndicator = makeAsyncComponent('UnreadChannelIndicator', lazy(() => import('../unread_channel_indicator')));
const UnreadChannels = makeAsyncComponent('UnreadChannels', lazy(() => import('../unread_channels')));

type Props = WrappedComponentProps & {
    currentTeam?: Team;
    currentUserId: string;
    currentChannelId: string;
    categories: ChannelCategory[];
    unreadChannelIds: string[];
    isUnreadFilterEnabled: boolean;
    displayedChannels: Channel[];

    // The rows of each category of the current team, as the categories render them.
    itemsByCategory: Record<string, SidebarItem[]>;
    newCategoryIds: string[];
    draggingState: DraggingState;
    multiSelectedChannelIds: string[];
    showUnreadsCategory: boolean;
    collapsedThreads: boolean;
    hasUnreadThreads: boolean;
    currentStaticPageId: string;
    staticPages: StaticPage[];

    handleOpenMoreDirectChannelsModal: (e: Event) => void;
    onDragStart: (initial: DragStart) => void;
    onDragEnd: (result: DropResult) => void;
    markAllAsReadWithoutConfirm: boolean;
    markAllAsReadShortcutEnabled: boolean;

    // The product rail is showing Boards and the team has none the user can see.
    showNoBoards: boolean;

    // Categories the product rail's Channels or Boards section leaves empty, which aren't shown.
    categoryIdsHiddenByProductRail: Set<string>;

    actions: {
        dropInSidebar: (params: Omit<SidebarDropParams, 'canManage'>) => void;
        moveCategory: (teamId: string, categoryId: string, newIndex: number) => void;
        switchToChannelById: (channelId: string) => void;
        switchToLhsStaticPage: (pageId: string) => void;
        close: () => void;
        setDraggingState: (data: DraggingState) => void;
        stopDragging: () => void;
        clearChannelSelection: () => void;
        readAllMessages: (userId: string) => void;
        markAllInTeamAsRead: (userId: string, teamId: string) => void;
        setMarkAllAsReadWithoutConfirm: (userId: string, value: boolean) => void;
        openModal: <P>(modalData: ModalData<P>) => void;
    };
};

type State = {
    showTopUnread: boolean;
    showBottomUnread: boolean;
};

// scrollMargin is the margin at the edge of the channel list that we leave when scrolling to a channel.
const scrollMargin = 10;

// categoryHeaderHeight is the height of the category header
const categoryHeaderHeight = 32;

// scrollMarginWithUnread is the margin that we leave at the edge of the channel list when scrolling to a channel so
// that the channel is not under the unread indicator.
const scrollMarginWithUnread = 55;

export class SidebarList extends React.PureComponent<Props, State> {
    channelRefs: Map<string, HTMLElement>;
    scrollbar: React.RefObject<HTMLDivElement | null>;
    animate: SpringSystem;
    scrollAnimation: Spring;

    constructor(props: Props) {
        super(props);

        this.channelRefs = new Map();
        this.state = {
            showTopUnread: false,
            showBottomUnread: false,
        };
        this.scrollbar = React.createRef();

        this.animate = new SpringSystem();
        this.scrollAnimation = this.animate.createSpring();
        this.scrollAnimation.setOvershootClampingEnabled(true); // disables the spring action at the end of animation
        this.scrollAnimation.addListener({onSpringUpdate: this.handleScrollAnimationUpdate});
    }

    componentDidMount() {
        document.addEventListener('keydown', this.navigateChannelShortcut);
        document.addEventListener('keydown', this.navigateUnreadChannelShortcut);
        if (this.props.markAllAsReadShortcutEnabled) {
            document.addEventListener('keydown', this.markAllChannelsAsReadShortcut);
        }
    }

    componentWillUnmount() {
        document.removeEventListener('keydown', this.navigateChannelShortcut);
        document.removeEventListener('keydown', this.navigateUnreadChannelShortcut);
        if (this.props.markAllAsReadShortcutEnabled) {
            document.removeEventListener('keydown', this.markAllChannelsAsReadShortcut);
        }
    }

    componentDidUpdate(prevProps: Props) {
        if (!this.props.currentChannelId || !prevProps.currentChannelId) {
            return;
        }

        // reset the scrollbar upon switching teams
        if (this.props.currentTeam !== prevProps.currentTeam) {
            this.scrollbar.current!.scrollTo({top: 0});
        }

        // Scroll to selected channel so it's in view
        if (this.props.currentChannelId !== prevProps.currentChannelId) {
            // This will be re-enabled when we can avoid animating the scroll on first load and team switch
            // this.scrollToChannel(this.props.currentChannelId);
        }

        // TODO: Copying over so it doesn't get lost, but we don't have a design for the sidebar on mobile yet
        // close the LHS on mobile when you change channels
        if (this.props.currentChannelId !== prevProps.currentChannelId) {
            this.props.actions.close();
        }

        this.updateUnreadIndicators();
    }

    getDisplayedChannelIds = () => {
        return this.props.displayedChannels.map((channel) => channel.id);
    };

    getDisplayedStaticPageIds = () => {
        return this.props.staticPages.map((item) => item.id);
    };

    setChannelRef = (channelId: string, ref: HTMLElement | null) => {
        if (ref) {
            this.channelRefs.set(channelId, ref);
        } else {
            this.channelRefs.delete(channelId);
        }
    };

    getFirstUnreadChannelFromChannelIdArray = (channelIds: string[]) => {
        return channelIds.find((channelId) => {
            return channelId !== this.props.currentChannelId && this.props.unreadChannelIds.includes(channelId);
        });
    };

    handleScrollAnimationUpdate = (spring: Spring) => {
        const val = spring.getCurrentValue();
        this.scrollbar.current!.scrollTo?.({top: val});
    };

    scrollToFirstUnreadChannel = () => {
        this.scrollToChannel(this.getFirstUnreadChannel(), true);
    };

    scrollToLastUnreadChannel = () => {
        this.scrollToChannel(this.getLastUnreadChannel(), true);
    };

    scrollToChannel = (channelId: string | null | undefined, scrollingToUnread = false) => {
        if (!channelId) {
            return;
        }

        const element = this.channelRefs.get(channelId);
        if (!element) {
            return;
        }

        const top = element.offsetTop;
        const bottom = top + element.offsetHeight;

        const scrollTop = this.scrollbar.current!.scrollTop;
        const clientHeight = this.scrollbar.current!.clientHeight;

        if (top < (scrollTop + categoryHeaderHeight)) {
            // Scroll up to the item
            const margin = (scrollingToUnread || !this.state.showTopUnread) ? scrollMargin : scrollMarginWithUnread;

            let scrollEnd;
            const displayedChannels = this.getDisplayedChannelIds();
            if (displayedChannels.length > 0 && displayedChannels[0] === channelId) {
                // This is the first channel, so scroll right to the top
                scrollEnd = 0;
            } else {
                scrollEnd = top - margin - categoryHeaderHeight;
            }

            this.scrollToPosition(scrollEnd);
        } else if (bottom > scrollTop + clientHeight) {
            // Scroll down to the item
            const margin = (scrollingToUnread || !this.state.showBottomUnread) ? scrollMargin : scrollMarginWithUnread;
            const scrollEnd = (bottom - clientHeight) + margin;

            this.scrollToPosition(scrollEnd);
        }
    };

    scrollToPosition = (scrollEnd: number) => {
        // Stop the current animation before scrolling
        this.scrollAnimation.setCurrentValue(this.scrollbar.current!.scrollTop).setAtRest();

        this.scrollAnimation.setEndValue(scrollEnd);
    };

    updateUnreadIndicators = () => {
        if (this.props.draggingState.state) {
            this.setState({
                showTopUnread: false,
                showBottomUnread: false,
            });
            return;
        }

        let showTopUnread = false;
        let showBottomUnread = false;

        // Consider partially obscured channels as above/below
        const firstUnreadChannel = this.getFirstUnreadChannel();
        const lastUnreadChannel = this.getLastUnreadChannel();

        if (firstUnreadChannel) {
            const firstUnreadElement = this.channelRefs.get(firstUnreadChannel);

            if (firstUnreadElement && ((firstUnreadElement.offsetTop + firstUnreadElement.offsetHeight) - scrollMargin - categoryHeaderHeight) < this.scrollbar.current!.scrollTop) {
                showTopUnread = true;
            }
        }

        if (lastUnreadChannel) {
            const lastUnreadElement = this.channelRefs.get(lastUnreadChannel);

            if (lastUnreadElement && (lastUnreadElement.offsetTop + scrollMargin) > (this.scrollbar.current!.scrollTop + this.scrollbar.current!.clientHeight)) {
                showBottomUnread = true;
            }
        }

        if (showTopUnread !== this.state.showTopUnread || showBottomUnread !== this.state.showBottomUnread) {
            this.setState({
                showTopUnread,
                showBottomUnread,
            });
        }
    };

    getFirstUnreadChannel = () => {
        return this.getFirstUnreadChannelFromChannelIdArray(this.getDisplayedChannelIds());
    };

    getLastUnreadChannel = () => {
        return this.getFirstUnreadChannelFromChannelIdArray(this.getDisplayedChannelIds().reverse());
    };

    navigateById = (id: string) => {
        if (this.props.staticPages.findIndex((i) => i.id === id) === -1) {
            this.props.actions.switchToChannelById(id);
        } else {
            this.props.actions.switchToLhsStaticPage(id);
        }
    };

    navigateChannelShortcut = (e: KeyboardEvent) => {
        if (e.altKey && !e.shiftKey && !e.ctrlKey && !e.metaKey && (isKeyPressed(e, Constants.KeyCodes.UP) || isKeyPressed(e, Constants.KeyCodes.DOWN))) {
            e.preventDefault();

            const staticPageIds = this.getDisplayedStaticPageIds();
            const allIds = [...staticPageIds, ...this.getDisplayedChannelIds()];

            const curSelectedId = this.props.currentChannelId || this.props.currentStaticPageId;
            const curIndex = allIds.indexOf(curSelectedId);

            let nextIndex;
            if (isKeyPressed(e, Constants.KeyCodes.DOWN)) {
                nextIndex = curIndex + 1;
            } else {
                nextIndex = curIndex - 1;
            }

            const nextId = allIds[mod(nextIndex, allIds.length)];
            this.navigateById(nextId);
            if (nextIndex >= staticPageIds.length) {
                this.scrollToChannel(nextId);
            }
        } else if (cmdOrCtrlPressed(e) && e.shiftKey && isKeyPressed(e, Constants.KeyCodes.K)) {
            this.props.handleOpenMoreDirectChannelsModal(e);
        }
    };

    navigateUnreadChannelShortcut = (e: KeyboardEvent) => {
        if (e.altKey && e.shiftKey && !e.ctrlKey && !e.metaKey && (isKeyPressed(e, Constants.KeyCodes.UP) || isKeyPressed(e, Constants.KeyCodes.DOWN))) {
            e.preventDefault();

            const allChannelIds = this.getDisplayedChannelIds();
            const unreadChannelIds = [...this.props.unreadChannelIds];

            if (this.props.collapsedThreads) {
                allChannelIds.unshift('');

                if (this.props.hasUnreadThreads) {
                    unreadChannelIds.unshift('');
                }
            }

            let direction = 0;
            if (isKeyPressed(e, Constants.KeyCodes.UP)) {
                direction = -1;
            } else {
                direction = 1;
            }

            const nextIndex = findNextUnreadChannelId(
                this.props.currentChannelId,
                allChannelIds,
                unreadChannelIds,
                direction,
            );

            if (nextIndex !== -1) {
                const nextChannelId = allChannelIds[nextIndex];
                this.navigateById(nextChannelId);
                this.scrollToChannel(nextChannelId);
            }
        }
    };

    markAllChannelsAsReadShortcut = (e: KeyboardEvent) => {
        if (!e.altKey && e.shiftKey && !e.ctrlKey && !e.metaKey && isKeyPressed(e, Constants.KeyCodes.ESCAPE)) {
            e.preventDefault();
            if (this.props.markAllAsReadWithoutConfirm) {
                this.markAllAsRead();
            } else {
                this.props.actions.openModal<MarkAllAsReadModalProps>({
                    modalId: ModalIdentifiers.MARK_ALL_AS_READ,
                    dialogType: MarkAllAsReadModal,
                    dialogProps: {
                        onConfirm: this.onMarkAllAsReadConfirm,
                    },
                });
            }
        }
    };

    // The categories that are not rendered: those the product rail leaves empty, and the Spaces category while it has no
    // space. The ones that are rendered are numbered among themselves, as dragging needs.
    getHiddenCategoryIds = () => {
        const {categories, itemsByCategory, categoryIdsHiddenByProductRail} = this.props;

        const emptySpacesCategoryIds = categories.
            filter((category) => category.type === CategoryTypes.SPACES && !itemsByCategory[category.id]?.length).
            map((category) => category.id);
        if (emptySpacesCategoryIds.length === 0) {
            return categoryIdsHiddenByProductRail;
        }

        return new Set([...categoryIdsHiddenByProductRail, ...emptySpacesCategoryIds]);
    };

    renderCategory = (category: ChannelCategory, index: number) => {
        return (
            <SidebarCategory
                key={category.id}
                category={category}
                categoryIndex={index}
                setChannelRef={this.setChannelRef}
                handleOpenMoreDirectChannelsModal={this.props.handleOpenMoreDirectChannelsModal}
                isNewCategory={this.props.newCategoryIds.includes(category.id)}
            />
        );
    };

    onScroll = debounce(() => {
        this.updateUnreadIndicators();
    }, 100);

    onTransitionEnd = debounce(() => {
        this.updateUnreadIndicators();
    }, 100);

    onBeforeCapture = (before: BeforeCapture) => {
        // // Ensure no channels are animating
        this.channelRefs.forEach((ref) => ref.classList.remove('animating'));

        // Turn off scrolling temporarily so that dimensions can be captured
        const droppable = [...document.querySelectorAll<HTMLDivElement>('[data-rfd-droppable-id*="droppable-categories"]')];
        droppable[0].style.height = `${droppable[0].scrollHeight}px`;

        if (!this.props.multiSelectedChannelIds.find((id) => before.draggableId === id)) {
            this.props.actions.clearChannelSelection();
        }

        const draggingState: DraggingState = {
            state: DraggingStates.CAPTURE,
            id: before.draggableId,
        };

        if (this.props.categories.some((category) => category.id === before.draggableId)) {
            draggingState.type = DraggingStateTypes.CATEGORY;
        } else {
            const draggingChannels = this.props.displayedChannels.filter((channel) => this.props.multiSelectedChannelIds.indexOf(channel.id) !== -1 || channel.id === before.draggableId);
            if (draggingChannels.every((channel) => channel.type === General.DM_CHANNEL || channel.type === General.GM_CHANNEL)) {
                draggingState.type = DraggingStateTypes.DM;
            } else if (draggingChannels.every((channel) => channel.type !== General.DM_CHANNEL && channel.type !== General.GM_CHANNEL)) {
                draggingState.type = DraggingStateTypes.CHANNEL;
            } else {
                draggingState.type = DraggingStateTypes.MIXED_CHANNELS;
            }
        }

        this.props.actions.setDraggingState(draggingState);
    };

    onBeforeDragStart = () => {
        this.props.actions.setDraggingState({state: DraggingStates.BEFORE});
    };

    onDragStart = (initial: DragStart) => {
        this.props.onDragStart(initial);

        this.props.actions.setDraggingState({state: DraggingStates.DURING});

        // Re-enable scroll box resizing
        const droppable = [...document.querySelectorAll<HTMLDivElement>('[data-rfd-droppable-id*="droppable-categories"]')];
        droppable[0].style.height = '';
    };

    // A drop of a channel or a space is a place in the flat list of rows the category renders, or, when the dragged row
    // is held over the row of a space, a combine of the two.
    dropChannels = (result: DropResult) => {
        const {categories, itemsByCategory, multiSelectedChannelIds, displayedChannels} = this.props;

        const sourceCategoryId = result.source.droppableId;
        const destCategoryId = result.destination?.droppableId ?? result.combine?.droppableId;
        const destCategory = categories.find((category) => category.id === destCategoryId);
        if (!destCategoryId || !destCategory) {
            return;
        }

        const sourceItems = itemsByCategory[sourceCategoryId] ?? [];
        const destItems = itemsByCategory[destCategoryId] ?? [];

        let destinationIndex = result.destination?.index ?? 0;
        let combineTargetId: string | undefined;
        if (result.combine) {
            const target = destItems.find((item) => item.id === result.combine!.draggableId);
            const dragged = sourceItems.find((item) => item.id === result.draggableId);
            if (!target || !dragged) {
                return;
            }

            // Only a channel held over the row of another space joins it. Held over any other row, or the row of its own
            // space, the channel goes just below that row, as if the drop had been a place in the list.
            const isSpaceRow = target.kind === 'space' || target.kind === 'spaceHeader';
            const isChannel = dragged.kind === 'channel' || dragged.kind === 'child';
            if (isSpaceRow && isChannel && target.spaceId !== dragged.spaceId) {
                combineTargetId = target.id;
            } else {
                const withoutDragged = destItems.filter((item) => item.id !== result.draggableId);
                destinationIndex = withoutDragged.findIndex((item) => item.id === target.id) + 1;
            }
        }

        let draggedIds: string[] | undefined;
        if (multiSelectedChannelIds.includes(result.draggableId)) {
            const displayedIds = displayedChannels.map((channel) => channel.id);
            draggedIds = [...multiSelectedChannelIds].sort((a, b) => displayedIds.indexOf(a) - displayedIds.indexOf(b));
        }

        this.props.actions.dropInSidebar({
            sourceCategoryId,
            sourceItems,
            destCategoryId,
            destItems,
            destCategoryChannelIds: destCategory.channel_ids,
            draggedId: result.draggableId,
            draggedIds,
            destinationIndex,
            combineTargetId,
        });
    };

    onDragEnd = (result: DropResult) => {
        this.props.onDragEnd(result);

        if (result.reason === 'DROP' && (result.destination || result.combine)) {
            if (result.type === 'SIDEBAR_CHANNEL') {
                this.dropChannels(result);
            } else if (result.type === 'SIDEBAR_CATEGORY' && result.destination) {
                // While the product rail hides categories, the shown ones are numbered among
                // themselves, so a drop needs translating to a place in the full list.
                let newIndex = result.destination.index;
                const hiddenCategoryIds = this.getHiddenCategoryIds();
                if (hiddenCategoryIds.size > 0) {
                    const nonManagedCategoryIds = this.props.categories.filter((c) => c.type !== CategoryTypes.MANAGED).map((c) => c.id);
                    const shownCategoryIds = nonManagedCategoryIds.filter((id) => !hiddenCategoryIds.has(id));
                    newIndex = toFullListIndex(shownCategoryIds, nonManagedCategoryIds, result.draggableId, result.destination.index);
                }

                this.props.actions.moveCategory(this.props.currentTeam!.id, result.draggableId, newIndex);
            }
        }

        this.props.actions.stopDragging();
    };

    hasAnyUnreads = () => {
        return this.props.unreadChannelIds.length > 0 || this.props.hasUnreadThreads;
    };

    markAllAsRead = () => {
        if (this.hasAnyUnreads()) {
            // I'm not sure if a user can ever _not_ be in a team, but this just
            // feels safe in case that functionality is ever introduced, so the
            // hotkey still marks all DMs as read.
            if (this.props.currentTeam?.id) {
                this.props.actions.markAllInTeamAsRead(this.props.currentUserId, this.props.currentTeam.id);
            }
            this.props.actions.readAllMessages(this.props.currentUserId);
        }
    };

    onMarkAllAsReadConfirm = (dontShowAgain: boolean) => {
        this.markAllAsRead();
        this.props.actions.setMarkAllAsReadWithoutConfirm(
            this.props.currentUserId,
            dontShowAgain,
        );
    };

    render() {
        const {categories} = this.props;

        let channelList: React.ReactNode;
        if (this.props.isUnreadFilterEnabled) {
            channelList = (
                <UnreadChannels
                    setChannelRef={this.setChannelRef}
                />
            );
        } else {
            let unreadsCategory;
            if (this.props.showUnreadsCategory) {
                unreadsCategory = (
                    <UnreadChannels
                        setChannelRef={this.setChannelRef}
                    />
                );
            }

            // Categories that are hidden aren't rendered at all, so the ones shown are
            // numbered without gaps, as dragging needs.
            const hiddenCategoryIds = this.getHiddenCategoryIds();
            const shownCategories = categories.filter((c) => !hiddenCategoryIds.has(c.id));
            const managedCategories = shownCategories.filter((c) => c.type === CategoryTypes.MANAGED);
            const nonManagedCategories = shownCategories.filter((c) => c.type !== CategoryTypes.MANAGED);

            const renderedManagedCategories = managedCategories.map(this.renderCategory);
            const renderedNonManagedCategories = nonManagedCategories.map(this.renderCategory);

            channelList = (
                <>
                    {this.props.showNoBoards && (
                        <div className='SidebarProductRailEmpty'>
                            <FormattedMessage
                                id='sidebar.productRail.noBoards'
                                defaultMessage='No boards in this team yet.'
                                description='Shown in the left sidebar when the Boards item of the product navigation rail is selected but the team has no boards the user is a member of.'
                            />
                        </div>
                    )}
                    {unreadsCategory}
                    {renderedManagedCategories}
                    <DragDropContext
                        onDragEnd={this.onDragEnd}
                        onBeforeDragStart={this.onBeforeDragStart}
                        onBeforeCapture={this.onBeforeCapture}
                        onDragStart={this.onDragStart}
                    >
                        <Droppable
                            droppableId='droppable-categories'
                            type='SIDEBAR_CATEGORY'
                        >
                            {(provided) => {
                                return (
                                    <div
                                        id={'sidebar-droppable-categories'}
                                        ref={provided.innerRef}
                                        {...provided.droppableProps}
                                    >
                                        {renderedNonManagedCategories}
                                        {provided.placeholder}
                                    </div>
                                );
                            }}
                        </Droppable>
                    </DragDropContext>
                </>
            );
        }

        const above = (
            <FormattedMessage
                id='sidebar.unreads'
                defaultMessage='More unreads'
            />
        );

        const below = (
            <FormattedMessage
                id='sidebar.unreads'
                defaultMessage='More unreads'
            />
        );

        const ariaLabel = this.props.intl.formatMessage({id: 'accessibility.sections.lhsList', defaultMessage: 'channel sidebar region'});

        return (

            // NOTE: id attribute added to temporarily support the desktop app's at-mention DOM scraping of the old sidebar
            <>
                <GlobalThreadsLink/>
                <DraftsLink/>
                <RecapsLink/>
                <div
                    id='sidebar-left'
                    role='application'
                    aria-label={ariaLabel}
                    className={classNames('SidebarNavContainer a11y__region', {
                        disabled: this.props.isUnreadFilterEnabled,
                    })}
                    data-a11y-disable-nav={Boolean(this.props.draggingState.type)}
                    data-a11y-sort-order='7'
                    onTransitionEnd={this.onTransitionEnd}
                >
                    <UnreadChannelIndicator
                        name='Top'
                        show={this.state.showTopUnread}
                        onClick={this.scrollToFirstUnreadChannel}
                        extraClass='nav-pills__unread-indicator-top'
                        content={above}
                    />
                    <UnreadChannelIndicator
                        name='Bottom'
                        show={this.state.showBottomUnread}
                        onClick={this.scrollToLastUnreadChannel}
                        extraClass='nav-pills__unread-indicator-bottom'
                        content={below}
                    />
                    <Scrollbars
                        ref={this.scrollbar}
                        onScroll={this.onScroll}
                    >
                        {channelList}
                    </Scrollbars>
                </div>
            </>
        );
    }
}

export default injectIntl(SidebarList);
