// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {CheckIcon} from '@mattermost/compass-icons/components';

import * as Menu from 'components/menu';

type Props = {
    selectedFilter: string;
    getGroups: (page: number, groupType: string) => void;
    onToggle: (isOpen: boolean) => void;
};

const UserGroupsFilter = (props: Props) => {
    const {
        selectedFilter,
        getGroups,
    } = props;

    const intl = useIntl();

    const allGroupsOnClick = useCallback(() => {
        getGroups(0, 'all');
    }, [getGroups]);

    const myGroupsOnClick = useCallback(() => {
        getGroups(0, 'my');
    }, [getGroups]);

    const archivedGroupsOnClick = useCallback(() => {
        getGroups(0, 'archived');
    }, [getGroups]);

    const filterLabel = useCallback(() => {
        if (selectedFilter === 'all') {
            return intl.formatMessage({id: 'user_groups_modal.showAllGroups', defaultMessage: 'Show: All Groups'});
        } else if (selectedFilter === 'my') {
            return intl.formatMessage({id: 'user_groups_modal.showMyGroups', defaultMessage: 'Show: My Groups'});
        } else if (selectedFilter === 'archived') {
            return intl.formatMessage({id: 'user_groups_modal.showArchivedGroups', defaultMessage: 'Show: Archived Groups'});
        }
        return '';
    }, [selectedFilter]);

    return (
        <div className='more-modal__dropdown'>
            <Menu.Container
                menuButton={{
                    id: 'groupsFilterDropdown',
                    class: 'groups-filter-btn',
                    children: (
                        <>
                            <span>{filterLabel()}</span>
                            <span className='icon icon-chevron-down'/>
                        </>
                    ),
                }}
                menu={{
                    id: 'groupsFilterDropdownMenu',
                    onToggle: props.onToggle,
                    'aria-label': intl.formatMessage({id: 'user_groups_modal.filterAriaLabel', defaultMessage: 'Groups Filter'}),
                }}
            >
                <Menu.Item
                    id='groupsDropdownAll'
                    role='menuitemradio'
                    forceCloseOnSelect={true}
                    aria-checked={selectedFilter === 'all'}
                    onClick={allGroupsOnClick}
                    labels={
                        <FormattedMessage
                            id='user_groups_modal.allGroups'
                            defaultMessage='All Groups'
                        />
                    }
                    trailingElements={selectedFilter === 'all' && (
                        <CheckIcon
                            size={18}
                            aria-hidden='true'
                        />
                    )}
                />
                <Menu.Item
                    id='groupsDropdownMy'
                    role='menuitemradio'
                    forceCloseOnSelect={true}
                    aria-checked={selectedFilter === 'my'}
                    onClick={myGroupsOnClick}
                    labels={
                        <FormattedMessage
                            id='user_groups_modal.myGroups'
                            defaultMessage='My Groups'
                        />
                    }
                    trailingElements={selectedFilter === 'my' && (
                        <CheckIcon
                            size={18}
                            aria-hidden='true'
                        />
                    )}
                />
                <Menu.Separator/>
                <Menu.Item
                    id='groupsDropdownArchived'
                    role='menuitemradio'
                    forceCloseOnSelect={true}
                    aria-checked={selectedFilter === 'archived'}
                    onClick={archivedGroupsOnClick}
                    labels={
                        <FormattedMessage
                            id='user_groups_modal.archivedGroups'
                            defaultMessage='Archived Groups'
                        />
                    }
                    trailingElements={selectedFilter === 'archived' && (
                        <CheckIcon
                            size={18}
                            aria-hidden='true'
                        />
                    )}
                />
            </Menu.Container>
        </div>
    );
};

export default React.memo(UserGroupsFilter);
