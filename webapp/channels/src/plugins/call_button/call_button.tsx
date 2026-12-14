// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {CSSProperties} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel, ChannelMembership} from '@mattermost/types/channels';

import {getCurrentUserId, getUser} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {areGroupCallsAllowed, callsChannelExplicitlyDisabled, isCallsEnabled} from 'selectors/calls';

import {CallMenuButton, callUnavailableReasons, getCallMenuProviders, useSidebarClickGuard} from 'components/call_options_menu';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import './call_button.scss';

type Props = {
    currentChannel?: Channel;
    channelMember?: ChannelMembership;
    pluginCallComponents: CallButtonAction[];
};

const style: CSSProperties = {
    marginTop: 16,
    height: 32,
};

export default function CallButton({pluginCallComponents, currentChannel, channelMember}: Props) {
    const clickEnabled = useSidebarClickGuard();
    const currentUserId = useSelector(getCurrentUserId);
    const {primary, others} = getCallMenuProviders(pluginCallComponents);
    const isDM = Boolean(currentChannel && isDirectChannel(currentChannel));
    const otherUserId = isDM && currentChannel ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;
    const otherUserDeactivated = useSelector((state: GlobalState) => Boolean(otherUserId && getUser(state, otherUserId)?.delete_at));
    const archived = Boolean(currentChannel?.delete_at);

    // Mattermost Calls stays out of the header where it can't run at all, as the plugin's own button did: calls
    // turned off in the channel, or a channel other than a DM when the license only allows DM calls. In test mode
    // Start stays enabled so the plugin can explain test mode when clicked.
    const callsOffered = useSelector((state: GlobalState) => Boolean(primary && currentChannel && isCallsEnabled(state) &&
        !callsChannelExplicitlyDisabled(state, currentChannel.id) && (isDM || areGroupCallsAllowed(state))));

    if (pluginCallComponents.length === 0) {
        return null;
    }

    let startUnavailableReason;
    if (archived) {
        startUnavailableReason = <FormattedMessage {...callUnavailableReasons.archivedChannel}/>;
    } else if (otherUserDeactivated) {
        startUnavailableReason = <FormattedMessage {...callUnavailableReasons.deactivatedUser}/>;
    }

    function handleStartCall(button: CallButtonAction) {
        button.startCallAction?.(currentChannel, channelMember);
    }

    return (
        <div
            style={style}
            className='flex-child'
        >
            <CallMenuButton
                key={currentChannel?.id}
                menuId='startCallMenu'
                buttonId='startCallMenuButton'
                split={true}
                callButton={callsOffered ? primary : undefined}
                canStartCall={Boolean(primary?.startCallAction && !startUnavailableReason)}
                otherCallButtons={others}
                dmUserId={otherUserDeactivated || archived ? undefined : otherUserId}
                channel={currentChannel}
                disabled={!clickEnabled}
                startUnavailableReason={startUnavailableReason}
                onStartCall={handleStartCall}
            />
        </div>
    );
}
