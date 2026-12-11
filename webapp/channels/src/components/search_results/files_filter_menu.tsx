// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {defineMessages, useIntl} from 'react-intl';

import {CheckIcon, FilterVariantIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

import * as Menu from 'components/menu';
import type {SearchFilterType} from 'components/search/types';

const FilesFilterMenuTrigger = Menu.createMenuIconButtonTrigger({size: 'small'});

const messages = defineMessages({
    filter: {id: 'channel_info_rhs.menu.files.filter', defaultMessage: 'Filter'},
    activeFilter: {
        id: 'channel_info_rhs.menu.files.filter.active',
        defaultMessage: 'Filter: {fileType}',
        description: 'Screen reader label for the file-type filter button while a file type other than "All file types" is selected; {fileType} is the selected type, such as "Images".',
    },
    fileMenu: {id: 'channel_info_rhs.menu.files.filter.file_menu', defaultMessage: 'file menu'},
    all: {id: 'channel_info_rhs.menu.files.filter.all_file_types', defaultMessage: 'All file types'},
    documents: {id: 'channel_info_rhs.menu.files.filter.documents', defaultMessage: 'Documents'},
    spreadsheets: {id: 'channel_info_rhs.menu.files.filter.spreadsheets', defaultMessage: 'Spreadsheets'},
    presentations: {id: 'channel_info_rhs.menu.files.filter.presentations', defaultMessage: 'Presentations'},
    code: {id: 'channel_info_rhs.menu.files.filter.code', defaultMessage: 'Code'},
    images: {id: 'channel_info_rhs.menu.files.filter.images', defaultMessage: 'Images'},
    audio: {id: 'channel_info_rhs.menu.files.filter.audio', defaultMessage: 'Audio'},
    video: {id: 'channel_info_rhs.menu.files.filter.videos', defaultMessage: 'Videos'},
});

const filters: SearchFilterType[] = ['all', 'documents', 'spreadsheets', 'presentations', 'code', 'images', 'audio', 'video'];

type Props = {
    selectedFilter: string;
    onFilter: (filter: SearchFilterType) => void;
};

export default function FilesFilterMenu(props: Props): JSX.Element {
    const {formatMessage} = useIntl();
    const filterLabel = formatMessage(messages.filter);
    const activeFilter = filters.find((filter) => filter !== 'all' && filter === props.selectedFilter);
    const triggerLabel = activeFilter ? formatMessage(messages.activeFilter, {fileType: formatMessage(messages[activeFilter])}) : filterLabel;

    return (
        <div className='FilesFilterMenu'>
            <Menu.Container
                menuButton={{
                    id: 'filesFilterButton',
                    as: FilesFilterMenuTrigger,
                    'aria-label': triggerLabel,
                    unreadBadge: props.selectedFilter !== 'all',
                    children: <Icon glyph={<FilterVariantIcon/>}/>,
                }}
                menuButtonTooltip={{text: filterLabel}}
                menu={{
                    id: 'filesFilterMenu',
                    'aria-label': formatMessage(messages.fileMenu),
                }}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            >
                {filters.map((filter) => {
                    const isSelected = props.selectedFilter === filter;
                    return (
                        <Menu.Item
                            key={filter}
                            id={`filesFilter_${filter}`}
                            role='menuitemradio'
                            aria-checked={isSelected}
                            forceCloseOnSelect={true}
                            labels={<span>{formatMessage(messages[filter])}</span>}
                            trailingElements={isSelected && (
                                <CheckIcon
                                    size={16}
                                    color='var(--button-bg)'
                                />
                            )}
                            onClick={() => props.onFilter(filter)}
                        />
                    );
                })}
            </Menu.Container>
        </div>
    );
}
