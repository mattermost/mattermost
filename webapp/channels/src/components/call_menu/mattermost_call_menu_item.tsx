// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import PhoneIcon from '@mattermost/compass-icons/components/phone';
import PhoneInTalkIcon from '@mattermost/compass-icons/components/phone-in-talk';
import type {Channel} from '@mattermost/types/channels';

import * as Menu from 'components/menu';

import type {CallButtonAction} from 'types/store/plugins';

import useMattermostCall from './use_mattermost_call';

type Props = Omit<React.ComponentProps<typeof Menu.Item>, 'labels' | 'leadingElement' | 'onClick'> & {
    channel: Channel;
    dmUserId?: string;
    onStartCall: (button: CallButtonAction) => void;
};

/**
 * MattermostCallMenuItem is Mattermost Calls' row in a menu, as the call menu's button is on desktop: Start call, Join
 * call, or the call's state while connecting or in it, drawn by Mattermost rather than from the plugin's markup. It
 * can't be chosen when there is no call to start or join, and then says why, if there is a reason. Where Mattermost
 * Calls can't run, it shows nothing. It reads the call's state itself, so it stays current in a menu that copies its
 * rows when it opens, as the mobile one does.
 */
export default function MattermostCallMenuItem({channel, dmUserId, onStartCall, ...menuItemProps}: Props) {
    const {plugin, callStatus, canJoin, canStartNewCall, unavailableReason, label} = useMattermostCall(channel, dmUserId);
    if (!plugin) {
        return null;
    }

    const canCall = canJoin || canStartNewCall;
    const callOngoing = callStatus === 'connected' || callStatus === 'joinable' || callStatus === 'full';
    const icon = callOngoing ? <PhoneInTalkIcon size={18}/> : <PhoneIcon size={18}/>;

    return (
        <Menu.Item
            {...menuItemProps}
            leadingElement={<span aria-hidden='true'>{icon}</span>}
            labels={unavailableReason ? (
                <>
                    <span>{label}</span>
                    <span>{unavailableReason}</span>
                </>
            ) : <span>{label}</span>}
            disabled={!canCall}
            onClick={() => onStartCall(plugin)}
        />
    );
}
