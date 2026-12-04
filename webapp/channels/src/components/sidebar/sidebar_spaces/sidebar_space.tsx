// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {useState} from 'react';
import type {AnimationEvent} from 'react';
import {useIntl} from 'react-intl';
import {shallowEqual, useSelector} from 'react-redux';
import {Link} from 'react-router-dom';

import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {getCurrentChannelId} from 'mattermost-redux/selectors/entities/channels';

import {getSpaceUnreadState} from 'selectors/views/space_sidebar';
import type {SidebarSpaceGroup} from 'selectors/views/space_sidebar';

import ChannelMentionBadge from 'components/sidebar/sidebar_channel/channel_mention_badge';

import {getSpaceUrl} from 'utils/url';

import type {GlobalState} from 'types/store';

import SidebarChannel from '../sidebar_channel';

type Props = {
    group: SidebarSpaceGroup;
    teamName: string;
    isSectionCollapsed: boolean;
    isRowCollapsed: boolean;
    setChannelRef: (channelId: string, ref: HTMLElement) => void;
};

export default function SidebarSpace({group, teamName, isSectionCollapsed, isRowCollapsed, setChannelRef}: Props) {
    const intl = useIntl();
    const [show, setShow] = useState(true);

    const {space, isMember, children} = group;
    const channelIds = [...(isMember ? [space.id] : []), ...children.map((child) => child.id)];
    const unread = useSelector((state: GlobalState) => getSpaceUnreadState(state, channelIds), shallowEqual);
    const isCurrent = useSelector((state: GlobalState) => getCurrentChannelId(state) === space.id);

    const handleAnimationStart = (event: AnimationEvent) => {
        if (event.animationName === 'toOpaqueAnimation' && !isRowCollapsed) {
            setShow(true);
        }
    };

    const handleAnimationEnd = (event: AnimationEvent) => {
        if (event.animationName === 'toTransparentAnimation' && isRowCollapsed) {
            setShow(false);
        }
    };

    const setRowRef = (element: HTMLDivElement | null) => {
        if (element) {
            setChannelRef(space.id, element);
        }
    };

    let row: React.ReactNode = null;
    if (show || !isRowCollapsed) {
        const label = (
            <div className='SidebarChannelLinkLabel_wrapper'>
                <span className='SidebarChannelLinkLabel'>{space.display_name}</span>
            </div>
        );

        if (isMember) {
            let ariaLabel = intl.formatMessage({id: 'sidebar.space.ariaLabel', defaultMessage: '{name} space'}, {name: space.display_name});
            if (unread.mentions > 0) {
                ariaLabel += `, ${unread.mentions} ${intl.formatMessage({id: 'accessibility.sidebar.types.mentions', defaultMessage: 'mentions'})}`;
            } else if (unread.showUnread) {
                ariaLabel += `, ${intl.formatMessage({id: 'accessibility.sidebar.types.unread', defaultMessage: 'unread'})}`;
            }

            row = (
                <Link
                    id={`sidebarItem_${space.name}`}
                    className='SidebarLink'
                    to={getSpaceUrl(teamName, space.name)}
                    aria-label={ariaLabel}
                    aria-current={isCurrent ? 'page' : undefined}
                    tabIndex={isRowCollapsed ? -1 : 0}
                >
                    <i className='icon icon-layers-outline'/>
                    {label}
                    <ChannelMentionBadge
                        unreadMentions={unread.mentions}
                        hasUrgent={unread.hasUrgent}
                    />
                </Link>
            );
        } else {
            const notMemberMessage = intl.formatMessage({id: 'sidebar.space.notMember', defaultMessage: 'You\'re not a member of this space'});
            const descriptionId = `sidebarSpaceDescription_${space.id}`;
            row = (
                <WithTooltip title={notMemberMessage}>
                    <div
                        id={`sidebarItem_${space.name}`}
                        className='SidebarSpace__static'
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
                            className='SidebarSpace__description'
                        >
                            {notMemberMessage}
                        </span>
                    </div>
                </WithTooltip>
            );
        }
    }

    return (
        <li
            className='SidebarSpace'
            role='listitem'
        >
            {row && (
                <div
                    ref={setRowRef}
                    className={classNames('SidebarChannel SidebarSpace__row', {
                        collapsed: isRowCollapsed,
                        expanded: !isRowCollapsed,
                        unread: unread.showUnread,
                        active: isMember && isCurrent,
                    })}
                    onAnimationStart={handleAnimationStart}
                    onAnimationEnd={handleAnimationEnd}
                >
                    {row}
                </div>
            )}
            {children.length > 0 && (
                <ul
                    className='SidebarSpace__children'
                    role='list'
                    aria-label={intl.formatMessage({id: 'sidebar.space.childrenAriaLabel', defaultMessage: 'Channels in {name}'}, {name: space.display_name})}
                >
                    {children.map((child, index) => (
                        <SidebarChannel
                            key={child.id}
                            channelId={child.id}
                            channelIndex={index}
                            isCategoryCollapsed={isSectionCollapsed}
                            isCategoryDragged={false}
                            isDraggable={false}
                            isAutoSortedCategory={true}
                            setChannelRef={setChannelRef}
                        />
                    ))}
                </ul>
            )}
        </li>
    );
}
