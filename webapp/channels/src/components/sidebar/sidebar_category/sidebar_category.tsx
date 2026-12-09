// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Draggable, Droppable} from '@hello-pangea/dnd';
import classNames from 'classnames';
import React from 'react';
import type {JSX, KeyboardEvent, MouseEvent} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {ChannelCategory} from '@mattermost/types/channel_categories';
import {CategorySorting} from '@mattermost/types/channel_categories';
import type {PreferenceType} from '@mattermost/types/preferences';

import {CategoryTypes} from 'mattermost-redux/constants/channel_categories';
import {localizeMessage} from 'mattermost-redux/utils/i18n_utils';

import type {SidebarItem} from 'selectors/views/sidebar_items';

import KeyboardShortcutSequence, {
    KEYBOARD_SHORTCUTS,
} from 'components/keyboard_shortcuts/keyboard_shortcuts_sequence';

import type {ListKind} from 'utils/channel_kind';
import {channelKindMessages} from 'utils/channel_kind_messages';
import Constants, {A11yCustomEventTypes, DraggingStateTypes, DraggingStates} from 'utils/constants';
import {isKeyPressed} from 'utils/keyboard';

import type {DraggingState} from 'types/store';

import SidebarCategoryMenu from './sidebar_category_menu';
import SidebarCategorySortingMenu from './sidebar_category_sorting_menu';

import AddChannelsCtaButton from '../add_channels_cta_button';
import InviteMembersButton from '../invite_members_button';
import {SidebarCategoryHeader} from '../sidebar_category_header';
import SidebarChannel from '../sidebar_channel';
import SidebarSpaceRow from '../sidebar_space_row';

type Props = {
    category: ChannelCategory;
    categoryIndex: number;

    // What the category lists, top to bottom: channels, spaces and the channels under a space.
    items: SidebarItem[];

    // Whether the channel being dragged can join a space by being dropped onto the row of it.
    canCombineDrag?: boolean;

    // Hidden because the product rail's section left it with nothing to show.
    hiddenByProductRail?: boolean;

    // 'board' while the product rail's Boards item narrows the sidebar, so the Channels category is named for boards.
    channelKind?: ListKind;
    setChannelRef: (channelId: string, ref: HTMLLIElement | null) => void;
    handleOpenMoreDirectChannelsModal: (e: Event) => void;
    isNewCategory: boolean;
    draggingState: DraggingState;
    currentUserId: string;
    isAdmin: boolean;
    actions: {
        setCategoryCollapsed: (categoryId: string, collapsed: boolean) => void;
        setCategorySorting: (categoryId: string, sorting: CategorySorting) => void;
        savePreferences: (userId: string, preferences: PreferenceType[]) => void;
    };
};

type State = {
    isMenuOpen: boolean;
    isManagedCategoryCollapsed: boolean;
};

export default class SidebarCategory extends React.PureComponent<Props, State> {
    categoryTitleRef: React.RefObject<HTMLButtonElement | null>;
    newDropBoxRef: React.RefObject<HTMLDivElement | null>;

    a11yKeyDownRegistered: boolean;

    constructor(props: Props) {
        super(props);

        this.categoryTitleRef = React.createRef();
        this.newDropBoxRef = React.createRef();

        this.state = {
            isMenuOpen: false,
            isManagedCategoryCollapsed: false,
        };

        this.a11yKeyDownRegistered = false;
    }

    componentDidUpdate(prevProps: Props) {
        if (this.props.category.collapsed !== prevProps.category.collapsed && this.newDropBoxRef.current) {
            this.newDropBoxRef.current.classList.add('animating');
        }
    }

    componentDidMount() {
        this.categoryTitleRef.current?.addEventListener(A11yCustomEventTypes.ACTIVATE, this.handleA11yActivateEvent);
        this.categoryTitleRef.current?.addEventListener(A11yCustomEventTypes.DEACTIVATE, this.handleA11yDeactivateEvent);
    }

    componentWillUnmount() {
        this.categoryTitleRef.current?.removeEventListener(A11yCustomEventTypes.ACTIVATE, this.handleA11yActivateEvent);
        this.categoryTitleRef.current?.removeEventListener(A11yCustomEventTypes.DEACTIVATE, this.handleA11yDeactivateEvent);

        if (this.a11yKeyDownRegistered) {
            this.handleA11yDeactivateEvent();
        }
    }

    handleA11yActivateEvent = () => {
        this.categoryTitleRef.current?.addEventListener('keydown', this.handleA11yKeyDown);

        this.a11yKeyDownRegistered = true;
    };

    handleA11yDeactivateEvent = () => {
        this.categoryTitleRef.current?.removeEventListener('keydown', this.handleA11yKeyDown);

        this.a11yKeyDownRegistered = false;
    };

    handleA11yKeyDown = (e: KeyboardEvent<HTMLButtonElement>['nativeEvent']) => {
        if (isKeyPressed(e, Constants.KeyCodes.ENTER)) {
            e.preventDefault();
            this.handleCollapse();
        }
    };

    renderItem = (item: SidebarItem, index: number) => {
        const {setChannelRef, category, draggingState, items} = this.props;
        const isManaged = category.type === CategoryTypes.MANAGED;
        const isCategoryCollapsed = isManaged ? this.state.isManagedCategoryCollapsed : category.collapsed;
        const isCategoryDragged = draggingState.type === DraggingStateTypes.CATEGORY && draggingState.id === category.id;
        const isAutoSortedCategory = isManaged || category.sorting === CategorySorting.Alphabetical || category.sorting === CategorySorting.Recency;

        if (item.kind === 'space' || item.kind === 'spaceHeader') {
            return (
                <SidebarSpaceRow
                    key={item.id}
                    itemId={item.id}
                    spaceId={item.spaceId!}
                    isHeader={item.kind === 'spaceHeader'}
                    index={index}
                    childIds={items.filter((other) => other.kind === 'child' && other.spaceId === item.spaceId).map((other) => other.id)}
                    isInDroppable={!isManaged}
                    isCollapsed={isCategoryDragged || (isCategoryCollapsed && !item.visibleWhenCollapsed)}
                    isAutoSortedCategory={isAutoSortedCategory}
                    setChannelRef={setChannelRef}
                />
            );
        }

        // Dragging a space takes its channels along, so they are out of sight until it lands.
        const isHiddenForDrag = item.kind === 'child' && Boolean(draggingState.state) && draggingState.id === item.spaceId;

        return (
            <SidebarChannel
                key={item.id}
                channelIndex={index}
                channelId={item.id}
                isDraggable={!isManaged}
                setChannelRef={setChannelRef}
                isCategoryCollapsed={isCategoryCollapsed}
                isCategoryDragged={isCategoryDragged}
                isAutoSortedCategory={isAutoSortedCategory}
                isNested={item.depth === 1}
                isHiddenForDrag={isHiddenForDrag}
            />
        );
    };

    handleCollapse = () => {
        const {category} = this.props;

        if (category.type === CategoryTypes.MANAGED) {
            this.setState({isManagedCategoryCollapsed: !this.state.isManagedCategoryCollapsed});
            return;
        }

        this.props.actions.setCategoryCollapsed(category.id, !category.collapsed);
    };

    removeAnimation = () => {
        if (this.newDropBoxRef.current) {
            this.newDropBoxRef.current.classList.remove('animating');
        }
    };

    handleOpenDirectMessagesModal = (event: MouseEvent<HTMLLIElement | HTMLButtonElement> | KeyboardEvent<HTMLLIElement | HTMLButtonElement>) => {
        event.preventDefault();

        this.props.handleOpenMoreDirectChannelsModal(event.nativeEvent);
    };

    isChannelDragOverManagedCategory = () => {
        const {draggingState} = this.props;
        if (!draggingState.state || !draggingState.type) {
            return false;
        }
        switch (draggingState.type) {
        case DraggingStateTypes.CHANNEL:
        case DraggingStateTypes.DM:
        case DraggingStateTypes.MIXED_CHANNELS:
            return true;
        default:
            return false;
        }
    };

    isDropDisabled = () => {
        const {draggingState, category} = this.props;

        if (category.type === CategoryTypes.MANAGED) {
            return true;
        }

        if (category.type === CategoryTypes.DIRECT_MESSAGES) {
            return draggingState.type === DraggingStateTypes.CHANNEL;
        } else if (category.type === CategoryTypes.CHANNELS || category.type === CategoryTypes.SPACES) {
            return draggingState.type === DraggingStateTypes.DM;
        }

        return false;
    };

    isCombineEnabled = () => {
        const {category, items, canCombineDrag} = this.props;

        return Boolean(canCombineDrag) &&
            category.type !== CategoryTypes.MANAGED &&
            items.some((item) => item.kind === 'space' || item.kind === 'spaceHeader');
    };

    renderNewDropBox = (isDraggingOver: boolean) => {
        const {draggingState, category, isNewCategory, items} = this.props;

        if (!isNewCategory || items.length) {
            return null;
        }

        return (
            <>
                <Draggable
                    draggableId={`NEW_CHANNEL_SPACER__${category.id}`}
                    isDragDisabled={true}
                    index={0}
                >
                    {(provided) => {
                        // NEW_CHANNEL_SPACER here is used as a spacer to ensure @hello-pangea/dnd will not try and place the first channel
                        // on the header. This acts as a space filler for the header so that the first channel dragged in will float below it.
                        return (
                            <li
                                ref={provided.innerRef}
                                draggable='false'
                                className={'SidebarChannel noFloat newChannelSpacer'}
                                {...provided.draggableProps}
                                tabIndex={-1}
                            />
                        );
                    }}
                </Draggable>
                <div className='SidebarCategory_newDropBox'>
                    <div
                        ref={this.newDropBoxRef}
                        className={classNames('SidebarCategory_newDropBox-content', {
                            collapsed: category.collapsed || (draggingState.type === DraggingStateTypes.CATEGORY && draggingState.id === category.id),
                            isDraggingOver,
                        })}
                        onTransitionEnd={this.removeAnimation}
                    >
                        <i className='icon-hand-right'/>
                        <span className='SidebarCategory_newDropBox-label'>
                            <FormattedMessage
                                id='sidebar_left.sidebar_category.newDropBoxLabel'
                                defaultMessage='Drag channels here...'
                            />
                        </span>
                    </div>
                </div>
            </>
        );
    };

    showPlaceholder = () => {
        const {items, draggingState, category, isNewCategory} = this.props;

        if (category.sorting === CategorySorting.Alphabetical ||
            category.sorting === CategorySorting.Recency ||
            isNewCategory) {
            // Always show the placeholder if the channel being dragged is from the current category
            if (items.find((item) => item.id === draggingState.id)) {
                return true;
            }

            return false;
        }

        return true;
    };

    render() {
        const {
            category,
            categoryIndex,
            items,
            isNewCategory,
        } = this.props;

        if (!category) {
            return null;
        }

        if ((category.type === CategoryTypes.FAVORITES || category.type === CategoryTypes.SPACES) && !items.length) {
            return null;
        }

        if (this.props.hiddenByProductRail) {
            return null;
        }

        const renderedChannels = items.map(this.renderItem);

        let categoryMenu: JSX.Element;
        let newLabel: JSX.Element;
        const directMessagesModalButton: JSX.Element | null = null;
        let isCollapsible = true;
        if (isNewCategory) {
            newLabel = (
                <div className='SidebarCategory_newLabel'>
                    <FormattedMessage
                        id='sidebar_left.sidebar_category.newLabel'
                        defaultMessage='new'
                    />
                </div>
            );

            categoryMenu = <SidebarCategoryMenu category={category}/>;
        } else if (category.type === CategoryTypes.DIRECT_MESSAGES) {
            const addHelpLabel = localizeMessage({id: 'sidebar.createDirectMessage', defaultMessage: 'Write a direct message'});

            categoryMenu = (
                <>
                    <SidebarCategorySortingMenu
                        category={category}
                        handleOpenDirectMessagesModal={this.handleOpenDirectMessagesModal}
                    />
                    <WithTooltip
                        title={
                            <>
                                {addHelpLabel}
                                <KeyboardShortcutSequence
                                    shortcut={KEYBOARD_SHORTCUTS.navDMMenu}
                                    hideDescription={true}
                                    isInsideTooltip={true}
                                />
                            </>
                        }
                    >
                        <IconButton
                            id='newDirectMessageButton'
                            style='inverted'
                            size='x-small'
                            className='SidebarChannelGroupHeader_addButton'
                            icon={<Icon glyph={<PlusIcon/>}/>}
                            onClick={this.handleOpenDirectMessagesModal}
                            aria-label={addHelpLabel}
                        />
                    </WithTooltip>
                </>
            );

            if (!items.length) {
                isCollapsible = false;
            }
        } else if (category.type !== CategoryTypes.MANAGED) {
            categoryMenu = <SidebarCategoryMenu category={category}/>;
        }

        let displayName = category.display_name;
        if (category.type !== CategoryTypes.CUSTOM && category.type !== CategoryTypes.MANAGED) {
            const message = category.type === CategoryTypes.CHANNELS ? channelKindMessages.sidebarCategoryName[this.props.channelKind ?? 'channel'] : categoryNames[category.type as keyof typeof categoryNames];
            displayName = localizeMessage({id: message.id, defaultMessage: message.defaultMessage});
        }

        if (category.type === CategoryTypes.MANAGED) {
            return (
                <div
                    className={classNames('SidebarChannelGroup a11y__section', {
                        'SidebarChannelGroup--managedDropRejected': this.isChannelDragOverManagedCategory(),
                        menuIsOpen: this.state.isMenuOpen,
                        isCollapsed: this.state.isManagedCategoryCollapsed,
                    })}
                >
                    <div>
                        <SidebarCategoryHeader
                            ref={this.categoryTitleRef}
                            displayName={displayName}
                            dragHandleProps={undefined}
                            isCollapsed={this.state.isManagedCategoryCollapsed}
                            isCollapsible={isCollapsible}
                            isDragging={false}
                            isDraggingOver={false}
                            isManaged={true}
                            muted={category.muted}
                            onClick={this.handleCollapse}
                        />
                        <div className={classNames('SidebarChannelGroup_content')}>
                            <ul className='NavGroupContent'>
                                {renderedChannels}
                            </ul>
                        </div>
                    </div>
                </div>
            );
        }

        return (
            <Draggable
                draggableId={category.id}
                index={categoryIndex}
                disableInteractiveElementBlocking={true}
            >
                {(provided, snapshot) => {
                    let inviteMembersButton = null;
                    if (category.type === 'direct_messages' && !category.collapsed) {
                        inviteMembersButton = (
                            <InviteMembersButton
                                className='followingSibling'
                            />
                        );
                    }

                    let addChannelsCtaButton = null;
                    if (category.type === 'channels' && !category.collapsed) {
                        addChannelsCtaButton = (
                            <AddChannelsCtaButton/>
                        );
                    }

                    return (
                        <div
                            className={classNames('SidebarChannelGroup a11y__section', {
                                dropDisabled: this.isDropDisabled(),
                                menuIsOpen: this.state.isMenuOpen,
                                capture: this.props.draggingState.state === DraggingStates.CAPTURE,
                                isCollapsed: category.collapsed,
                            })}
                            ref={provided.innerRef}
                            {...provided.draggableProps}
                        >
                            <Droppable
                                droppableId={category.id}
                                type='SIDEBAR_CHANNEL'
                                isDropDisabled={this.isDropDisabled()}
                                isCombineEnabled={this.isCombineEnabled()}
                            >
                                {(droppableProvided, droppableSnapshot) => {
                                    return (
                                        <div
                                            {...droppableProvided.droppableProps}
                                            ref={droppableProvided.innerRef}
                                            className={classNames({
                                                draggingOver: droppableSnapshot.isDraggingOver,
                                            })}
                                        >
                                            <SidebarCategoryHeader
                                                ref={this.categoryTitleRef}
                                                displayName={displayName}
                                                dragHandleProps={provided.dragHandleProps}
                                                isCollapsed={category.collapsed}
                                                isCollapsible={isCollapsible}
                                                isDragging={snapshot.isDragging}
                                                isDraggingOver={droppableSnapshot.isDraggingOver}
                                                muted={category.muted}
                                                onClick={this.handleCollapse}
                                            >
                                                {newLabel}
                                                {directMessagesModalButton}
                                                {categoryMenu}
                                            </SidebarCategoryHeader>
                                            <div
                                                className={classNames('SidebarChannelGroup_content')}
                                            >
                                                <ul
                                                    className='NavGroupContent'
                                                >
                                                    {this.renderNewDropBox(droppableSnapshot.isDraggingOver)}
                                                    {renderedChannels}
                                                    {this.showPlaceholder() ? droppableProvided.placeholder : null}
                                                </ul>
                                            </div>
                                        </div>
                                    );
                                }}
                            </Droppable>
                            {inviteMembersButton}
                            {addChannelsCtaButton}
                        </div>
                    );
                }}
            </Draggable>
        );
    }
}

const categoryNames = defineMessages({
    channels: {
        id: 'sidebar.types.channels',
        defaultMessage: 'CHANNELS',
    },
    direct_messages: {
        id: 'sidebar.types.direct_messages',
        defaultMessage: 'DIRECT MESSAGES',
    },
    favorites: {
        id: 'sidebar.types.favorites',
        defaultMessage: 'FAVORITES',
    },
    spaces: {
        id: 'sidebar.types.spaces.displayName',
        defaultMessage: 'SPACES',
    },
});
