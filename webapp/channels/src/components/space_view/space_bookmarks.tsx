// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {LinkVariantIcon, PaperclipIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';

import {useBookmarkAddActions} from 'components/channel_bookmarks/channel_bookmarks_menu';
import {
    getIsChannelBookmarksEnabled,
    MAX_BOOKMARKS_PER_CHANNEL,
    useCanUploadFiles,
    useChannelBookmarkPermission,
    useChannelBookmarks,
} from 'components/channel_bookmarks/utils';
import * as Menu from 'components/menu';

import SpaceBookmarkCard from './space_bookmark_card';

const messages = defineMessages({
    addBookmark: {
        id: 'channel_bookmarks.addBookmark',
        defaultMessage: 'Add a bookmark',
    },
    addLink: {
        id: 'channel_bookmarks.addLink',
        defaultMessage: 'Add a link',
    },
    attachFile: {
        id: 'channel_bookmarks.attachFile',
        defaultMessage: 'Attach a file',
    },
    limitReached: {
        id: 'channel_bookmarks.addBookmarkLimitReached',
        defaultMessage: 'Cannot add more than {limit} bookmarks',
    },
    list: {
        id: 'space_view.bookmarks.list',
        defaultMessage: 'Bookmarks',
    },
});

function AddBookmarkTrigger({children, ...props}: Menu.MenuButtonComponentProps) {
    return (
        <Button
            {...props}
            emphasis='tertiary'
            size='small'
            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
        >
            {children}
        </Button>
    );
}

type SectionProps = {
    channelId: string;
};

function AddBookmarkMenu({channelId, limitReached}: {channelId: string; limitReached: boolean}) {
    const {formatMessage} = useIntl();
    const canUploadFiles = useCanUploadFiles();
    const {handleCreateLink, handleCreateFile} = useBookmarkAddActions(channelId);

    return (
        <Menu.Container
            menuButton={{
                id: 'spaceBookmarksAddMenuButton',
                as: AddBookmarkTrigger,
                children: formatMessage(messages.addBookmark),
                disabled: limitReached,
            }}
            menuButtonTooltip={limitReached ? {text: formatMessage(messages.limitReached, {limit: MAX_BOOKMARKS_PER_CHANNEL})} : undefined}
            menu={{
                id: 'spaceBookmarksAddMenu',
                'aria-label': formatMessage(messages.addBookmark),
                compass: true,
            }}
        >
            <Menu.Item
                id='spaceBookmarksAddLink'
                onClick={handleCreateLink}
                leadingElement={<LinkVariantIcon size={18}/>}
                labels={<span>{formatMessage(messages.addLink)}</span>}
            />
            {canUploadFiles && (
                <Menu.Item
                    id='spaceBookmarksAttachFile'
                    onClick={handleCreateFile}
                    leadingElement={<PaperclipIcon size={18}/>}
                    labels={<span>{formatMessage(messages.attachFile)}</span>}
                />
            )}
        </Menu.Container>
    );
}

function BookmarksSection({channelId}: SectionProps) {
    const {formatMessage} = useIntl();
    const {order, bookmarks} = useChannelBookmarks(channelId);
    const canAdd = Boolean(useChannelBookmarkPermission(channelId, 'add'));
    const canEdit = Boolean(useChannelBookmarkPermission(channelId, 'edit'));
    const canDelete = Boolean(useChannelBookmarkPermission(channelId, 'delete'));
    const [isEditing, setIsEditing] = useState(false);

    const toggleEditing = useCallback(() => {
        setIsEditing((editing) => !editing);
    }, []);

    const hasBookmarks = order.length > 0;
    const canChangeBookmarks = canAdd || canEdit || canDelete;
    const showEditControls = isEditing && hasBookmarks;
    const limitReached = order.length >= MAX_BOOKMARKS_PER_CHANNEL;

    return (
        <section
            className='SpaceView__bookmarks'
            aria-labelledby='spaceBookmarksTitle'
        >
            <div className='SpaceView__sectionHeader'>
                <h2
                    id='spaceBookmarksTitle'
                    className='SpaceView__sectionTitle'
                >
                    <FormattedMessage
                        id='space_view.bookmarks.title'
                        defaultMessage='Bookmarks'
                    />
                </h2>
                {hasBookmarks && canChangeBookmarks && (
                    <div className='SpaceView__sectionActions'>
                        {showEditControls && canAdd && (
                            <AddBookmarkMenu
                                channelId={channelId}
                                limitReached={limitReached}
                            />
                        )}
                        <Button
                            emphasis='quaternary'
                            size='small'
                            onClick={toggleEditing}
                            aria-pressed={isEditing}
                        >
                            {isEditing ? (
                                <FormattedMessage
                                    id='space_view.bookmarks.done'
                                    defaultMessage='Done'
                                />
                            ) : (
                                <FormattedMessage
                                    id='space_view.bookmarks.edit'
                                    defaultMessage='Edit'
                                />
                            )}
                        </Button>
                    </div>
                )}
            </div>
            {hasBookmarks ? (
                <ul
                    className='SpaceView__bookmarkGrid'
                    aria-label={formatMessage(messages.list)}
                >
                    {order.map((id) => {
                        const bookmark = bookmarks[id];
                        if (!bookmark) {
                            return null;
                        }
                        return (
                            <SpaceBookmarkCard
                                key={id}
                                bookmark={bookmark}
                                isEditing={isEditing}
                            />
                        );
                    })}
                </ul>
            ) : (
                <div className='SpaceView__bookmarksEmpty'>
                    <p className='SpaceView__bookmarksEmptyText'>
                        {canAdd ? (
                            <FormattedMessage
                                id='space_view.bookmarks.empty.can_add'
                                defaultMessage='Save links and files that people in this space need often.'
                            />
                        ) : (
                            <FormattedMessage
                                id='space_view.bookmarks.empty'
                                defaultMessage='No bookmarks yet.'
                            />
                        )}
                    </p>
                    {canAdd && (
                        <AddBookmarkMenu
                            channelId={channelId}
                            limitReached={limitReached}
                        />
                    )}
                </div>
            )}
        </section>
    );
}

export default function SpaceBookmarks({channelId}: SectionProps) {
    const enabled = useSelector(getIsChannelBookmarksEnabled);
    if (!enabled) {
        return null;
    }

    return <BookmarksSection channelId={channelId}/>;
}
