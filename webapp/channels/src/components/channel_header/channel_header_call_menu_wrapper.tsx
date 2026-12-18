// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {useSelector, useStore} from 'react-redux';

import {getCurrentChannel, getMyCurrentChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {getCallButtonPluginComponents} from 'selectors/plugins';

import {CallMenu} from 'components/call_menu';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import './channel_header_call_menu_wrapper.scss';

export default function ChannelHeaderCallMenuWrapper() {
    const store = useStore<GlobalState>();
    const currentChannel = useSelector(getCurrentChannel);
    const hasCallPluggableComponents = useSelector((state: GlobalState) => getCallButtonPluginComponents(state).length > 0);
    const currentUserId = useSelector(getCurrentUserId);
    const isDM = Boolean(currentChannel && isDirectChannel(currentChannel));
    const otherUserId = isDM && currentChannel ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;

    // The membership is read on click rather than subscribed to, since it changes with nearly every post.
    const handleStartCall = useCallback((button: CallButtonAction) => {
        if (currentChannel) {
            button.startCallAction?.(currentChannel, getMyCurrentChannelMembership(store.getState()));
        }
    }, [currentChannel, store]);

    // The header calls into the channel it shows, so it has nothing to offer before one is loaded. CallMenu takes a
    // missing channel for a DM that doesn't exist yet, which only the profile popover can mean.
    if (!currentChannel || !hasCallPluggableComponents) {
        return null;
    }

    return (
        <div className='flex-child ChannelHeaderCallMenuWrapper'>
            <CallMenu
                key={currentChannel.id}
                menuId='startCallMenu'
                buttonId='startCallMenuButton'
                isSplitButton={true}
                channel={currentChannel}
                dmUserId={otherUserId}
                onStartCall={handleStartCall}
            />
        </div>
    );
}
