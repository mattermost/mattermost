// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {useSelector, useStore} from 'react-redux';

import {getCurrentChannel, getMyCurrentChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {CallMenu} from 'components/call_menu';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

export default function ChannelHeaderCallMenuWrapper() {
    const store = useStore<GlobalState>();
    const currentChannel = useSelector(getCurrentChannel);
    const currentUserId = useSelector(getCurrentUserId);
    const isDM = Boolean(currentChannel && isDirectChannel(currentChannel));
    const otherUserId = isDM && currentChannel ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;

    const handleStartCall = useCallback((button: CallButtonAction) => {
        if (currentChannel) {
            // The membership is read on click rather than subscribed to, since it changes with nearly every post.
            button.startCallAction?.(currentChannel, getMyCurrentChannelMembership(store.getState()));
        }
    }, [currentChannel, store]);

    // The header calls into the channel it shows, so it has nothing to offer before one is loaded. CallMenu takes a
    // missing channel for a DM that doesn't exist yet, which only the profile popover passes it.
    if (!currentChannel) {
        return null;
    }

    return (
        <CallMenu
            key={currentChannel.id}
            menuId='startCallMenu'
            buttonId='startCallMenuButton'
            channel={currentChannel}
            dmUserId={otherUserId}
            onStartCall={handleStartCall}
        />
    );
}
