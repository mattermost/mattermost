// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {memo} from 'react';
import {defineMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {ChannelBookmark} from '@mattermost/types/channel_bookmarks';

import {getFile} from 'mattermost-redux/selectors/entities/files';

import BookmarkItemDotMenu from 'components/channel_bookmarks/bookmark_dot_menu';
import {DynamicLink, useBookmarkLink} from 'components/channel_bookmarks/bookmark_item_content';
import {bookmarkHasLinkUrl} from 'components/channel_bookmarks/utils';

import {getSiteURL} from 'utils/url';
import {fileSizeToString} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {getBookmarkDomain} from './utils';

const boardSubtitle = defineMessage({
    id: 'space_view.bookmarks.subtitle.board',
    defaultMessage: 'Board',
});

type Props = {
    bookmark: ChannelBookmark;
    isEditing: boolean;
};

function SpaceBookmarkCard({bookmark, isEditing}: Props) {
    const {formatMessage} = useIntl();
    const {href, onClick, linkRef, isFile, icon, displayName, open} = useBookmarkLink(bookmark, false);
    const fileInfo = useSelector((state: GlobalState) => (bookmark.file_id && getFile(state, bookmark.file_id)) || undefined);

    let subtitle = '';
    if (bookmark.type === 'board') {
        subtitle = formatMessage(boardSubtitle);
    } else if (bookmarkHasLinkUrl(bookmark)) {
        subtitle = getBookmarkDomain(bookmark.link_url!, getSiteURL());
    } else if (fileInfo) {
        subtitle = [fileInfo.extension?.toUpperCase(), fileSizeToString(fileInfo.size)].filter(Boolean).join(' · ');
    }

    return (
        <li
            className={classNames('SpaceView__bookmark', {'SpaceView__bookmark--editing': isEditing})}
            data-testid='space-bookmark'
        >
            <DynamicLink
                href={href}
                onClick={onClick}
                ref={linkRef}
                isFile={isFile}
                draggable={false}
                className='SpaceView__bookmarkLink'
            >
                <span className='SpaceView__bookmarkIcon'>{icon}</span>
                <span className='SpaceView__bookmarkText'>
                    <span className='SpaceView__bookmarkTitle'>{displayName}</span>
                    {subtitle && <span className='SpaceView__bookmarkSubtitle'>{subtitle}</span>}
                </span>
            </DynamicLink>
            {isEditing && (
                <div className='SpaceView__bookmarkMenu'>
                    <BookmarkItemDotMenu
                        bookmark={bookmark}
                        open={open}
                    />
                </div>
            )}
        </li>
    );
}

export default memo(SpaceBookmarkCard);
