// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {Draggable} from '@hello-pangea/dnd';
import type {DraggableProvided, DraggableStateSnapshot} from '@hello-pangea/dnd';
import classNames from 'classnames';
import React, {useState} from 'react';
import type {AnimationEvent} from 'react';
import {useIntl} from 'react-intl';
import {shallowEqual, useSelector} from 'react-redux';
import {Link} from 'react-router-dom';

import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {getCurrentChannelId} from 'mattermost-redux/selectors/entities/channels';
import {getSpaceSummariesById} from 'mattermost-redux/selectors/entities/spaces';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';

import {getDraggingState, isChannelSelected} from 'selectors/views/channel_sidebar';
import {getSpaceUnreadState} from 'selectors/views/space_sidebar';

import ChannelMentionBadge from 'components/sidebar/sidebar_channel/channel_mention_badge';

import {getSpaceUrl} from 'utils/url';

import type {GlobalState} from 'types/store';

import './sidebar_space_row.scss';

type Props = {

    // The id of the row in its category's list: the space's id, or spaceHeader_<categoryId>_<spaceId> for the title of a
    // space the user is not a member of.
    itemId: string;
    spaceId: string;

    // A header is the row that stands in for a space the user can't open, above the channels of it that they are in.
    isHeader: boolean;
    index: number;

    // The ids of the channels under the space, whose unread state the row adds up to its own.
    childIds: string[];

    // Whether the row is in its category's droppable, as every category the user can drag in is. The rows of a managed
    // category are outside of the drag and drop context.
    isInDroppable: boolean;

    // Whether the row is out of sight, because its category is collapsed or is being dragged.
    isCollapsed: boolean;
    isAutoSortedCategory: boolean;
    setChannelRef: (channelId: string, ref: HTMLLIElement | null) => void;
};

export default function SidebarSpaceRow({
    itemId,
    spaceId,
    isHeader,
    index,
    childIds,
    isInDroppable,
    isCollapsed,
    isAutoSortedCategory,
    setChannelRef,
}: Props) {
    const intl = useIntl();
    const [show, setShow] = useState(true);

    const space = useSelector((state: GlobalState) => getSpaceSummariesById(state)[spaceId]);
    const teamName = useSelector((state: GlobalState) => getCurrentTeam(state)?.name);
    const isCurrent = useSelector((state: GlobalState) => !isHeader && getCurrentChannelId(state) === spaceId);
    const isSelected = useSelector((state: GlobalState) => isChannelSelected(state, itemId));
    const draggingState = useSelector(getDraggingState);
    const unread = useSelector((state: GlobalState) => getSpaceUnreadState(state, isHeader ? childIds : [spaceId, ...childIds]), shallowEqual);

    if (!space || !teamName) {
        return null;
    }

    const handleAnimationStart = (event: AnimationEvent) => {
        if (event.animationName === 'toOpaqueAnimation' && !isCollapsed) {
            setShow(true);
        }
    };

    const handleAnimationEnd = (event: AnimationEvent) => {
        if (event.animationName === 'toTransparentAnimation' && isCollapsed) {
            setShow(false);
        }
    };

    const label = (
        <div className='SidebarChannelLinkLabel_wrapper'>
            <span className='SidebarChannelLinkLabel'>{space.display_name}</span>
        </div>
    );

    let content: React.ReactNode = null;
    if (show) {
        if (isHeader) {
            const notMemberMessage = intl.formatMessage({id: 'sidebar.space.notMember', defaultMessage: 'You\'re not a member of this space'});
            const descriptionId = `sidebarSpaceDescription_${spaceId}`;
            content = (
                <WithTooltip title={notMemberMessage}>
                    <div
                        id={`sidebarItem_${space.name}`}
                        className='SidebarSpaceRow__static'
                        aria-disabled='true'
                        aria-describedby={descriptionId}
                    >
                        <i className='icon icon-layers-outline'/>
                        {label}
                        <ChannelMentionBadge
                            unreadMentions={unread.mentions}
                            hasUrgent={unread.hasUrgent}
                        />
                        <span
                            id={descriptionId}
                            className='SidebarSpaceRow__description'
                        >
                            {notMemberMessage}
                        </span>
                    </div>
                </WithTooltip>
            );
        } else {
            let ariaLabel = intl.formatMessage({id: 'sidebar.space.ariaLabel', defaultMessage: '{name} space'}, {name: space.display_name});
            if (unread.mentions > 0) {
                ariaLabel += `, ${unread.mentions} ${intl.formatMessage({id: 'accessibility.sidebar.types.mentions', defaultMessage: 'mentions'})}`;
            } else if (unread.showUnread) {
                ariaLabel += `, ${intl.formatMessage({id: 'accessibility.sidebar.types.unread', defaultMessage: 'unread'})}`;
            }

            content = (
                <Link
                    id={`sidebarItem_${space.name}`}
                    className='SidebarLink'
                    to={getSpaceUrl(teamName, space.name)}
                    aria-label={ariaLabel}
                    aria-current={isCurrent ? 'page' : undefined}
                    tabIndex={isCollapsed ? -1 : 0}
                >
                    <i className='icon icon-layers-outline'/>
                    {label}
                    <ChannelMentionBadge
                        unreadMentions={unread.mentions}
                        hasUrgent={unread.hasUrgent}
                    />
                </Link>
            );
        }
    }

    const renderRow = (snapshot?: DraggableStateSnapshot, provided?: DraggableProvided) => {
        const setRef = (element: HTMLLIElement | null) => {
            setChannelRef(itemId, element);
            provided?.innerRef(element);
        };

        return (
            <li
                draggable='false'
                ref={setRef}
                className={classNames('SidebarChannel SidebarSpaceRow', {
                    collapsed: isCollapsed,
                    expanded: !isCollapsed,
                    unread: unread.showUnread,
                    active: isCurrent,
                    dragging: snapshot?.isDragging,
                    selectedDragging: isSelected && draggingState.state && draggingState.id !== itemId,
                    noFloat: isAutoSortedCategory && !snapshot?.isDragging,
                    'SidebarSpaceRow--header': isHeader,
                    'SidebarSpaceRow--combineTarget': Boolean(snapshot?.combineTargetFor),
                })}
                {...provided?.draggableProps}
                {...provided?.dragHandleProps}
                onAnimationStart={handleAnimationStart}
                onAnimationEnd={handleAnimationEnd}
                role='listitem'
                tabIndex={-1}
                data-testid={isHeader ? 'sidebarSpaceHeader' : 'sidebarSpaceRow'}
            >
                {content}
            </li>
        );
    };

    if (!isInDroppable) {
        return renderRow();
    }

    return (
        <Draggable
            draggableId={itemId}
            index={index}
            isDragDisabled={isHeader}
        >
            {(provided, snapshot) => renderRow(snapshot, provided)}
        </Draggable>
    );
}
