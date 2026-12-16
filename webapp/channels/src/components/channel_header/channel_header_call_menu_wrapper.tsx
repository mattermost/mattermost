// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {CSSProperties} from 'react';
import {useSelector} from 'react-redux';

import {getCurrentChannel, getMyCurrentChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {CallMenu} from 'components/call_menu';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

const style: CSSProperties = {
    marginTop: 16,
    height: 32,
};

// A stable fallback, so the selector returns the same array while no calling plugin is registered.
const NO_CALL_BUTTONS: CallButtonAction[] = [];

export default function ChannelHeaderCallMenuWrapper() {
    const currentChannel = useSelector(getCurrentChannel);
    const channelMember = useSelector(getMyCurrentChannelMembership);
    const pluginCallComponents = useSelector((state: GlobalState) => state.plugins.components.CallButton ?? NO_CALL_BUTTONS);
    const currentUserId = useSelector(getCurrentUserId);
    const isDM = Boolean(currentChannel && isDirectChannel(currentChannel));
    const otherUserId = isDM && currentChannel ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;

    // The header calls into the channel it shows, so it has nothing to offer before one is loaded. CallMenu takes a
    // missing channel for a DM that doesn't exist yet, which only the profile popover can mean.
    if (!currentChannel || pluginCallComponents.length === 0) {
        return null;
    }

    function handleStartCall(button: CallButtonAction) {
        button.startCallAction?.(currentChannel, channelMember);
    }

    return (
        <div
            style={style}
            className='flex-child'
        >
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
