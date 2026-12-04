// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';

import {toggleSpacesSectionCollapsed} from 'actions/views/spaces';
import {getVisibleSpaceGroupsForCurrentTeam} from 'selectors/views/channel_sidebar';
import {getSidebarSpaceGroups, getSpacesSectionCollapsed} from 'selectors/views/space_sidebar';

import SidebarSpace from './sidebar_space';

import {SidebarCategoryHeader} from '../sidebar_category_header';

import './sidebar_spaces.scss';

type Props = {
    setChannelRef: (channelId: string, ref: HTMLElement | null) => void;
};

export default function SidebarSpaces({setChannelRef}: Props) {
    const intl = useIntl();
    const dispatch = useDispatch();
    const currentTeam = useSelector(getCurrentTeam);
    const groups = useSelector(getSidebarSpaceGroups);
    const visibleGroups = useSelector(getVisibleSpaceGroupsForCurrentTeam);
    const isCollapsed = useSelector(getSpacesSectionCollapsed);

    const handleToggle = useCallback(() => {
        dispatch(toggleSpacesSectionCollapsed());
    }, [dispatch]);

    if (groups.length === 0 || !currentTeam) {
        return null;
    }

    const visibleSpaceIds = new Set(visibleGroups.map(({group}) => group.space.id));
    const displayName = intl.formatMessage({id: 'sidebar.types.spaces.displayName', defaultMessage: 'SPACES'});

    return (
        <div
            className='SidebarChannelGroup SidebarSpaces dropDisabled a11y__section'
            data-testid='sidebarSpaces'
        >
            <SidebarCategoryHeader
                displayName={displayName}
                isCollapsed={isCollapsed}
                isCollapsible={true}
                muted={false}
                onClick={handleToggle}
            />
            <div className='SidebarChannelGroup_content'>
                <ul
                    className='NavGroupContent'
                    role='list'
                    aria-label={displayName}
                >
                    {groups.map((group) => (
                        <SidebarSpace
                            key={group.space.id}
                            group={group}
                            teamName={currentTeam.name}
                            isSectionCollapsed={isCollapsed}
                            isRowCollapsed={!visibleSpaceIds.has(group.space.id)}
                            setChannelRef={setChannelRef}
                        />
                    ))}
                </ul>
            </div>
        </div>
    );
}
