// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useSelector} from 'react-redux';

import {Scrollbar} from '@mattermost/compass-ui/components/scrollbar';

import {getChannel} from 'mattermost-redux/selectors/entities/channels';

import type {GlobalState} from 'types/store';

import SpaceBookmarks from './space_bookmarks';
import SpaceViewDetails from './space_view_details';
import SpaceViewHeader from './space_view_header';

import './space_view.scss';

type Props = {

    /** The id of the space. A space is stored as a channel. */
    channelId: string;
};

/**
 * The center view of a space: who it is for and what it holds. It replaces the post list, the
 * composer and the channel header, because a space has no conversation of its own.
 */
export default function SpaceView({channelId}: Props) {
    const channel = useSelector((state: GlobalState) => getChannel(state, channelId));

    if (!channel) {
        return null;
    }

    return (
        <Scrollbar
            className='SpaceView__scroll'
            size='wide'
        >
            <div
                className='SpaceView'
                data-testid='space-view'
            >
                <div className='SpaceView__intro'>
                    <SpaceViewHeader channel={channel}/>
                    <SpaceViewDetails channel={channel}/>
                </div>
                <SpaceBookmarks channelId={channel.id}/>
            </div>
        </Scrollbar>
    );
}
