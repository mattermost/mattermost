// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {CSSProperties} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import {getCurrentChannel, getMyCurrentChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getCurrentUserId, getUser} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {areGroupCallsAllowed, callsChannelExplicitlyDisabled, isCallsEnabled} from 'selectors/calls';

import {CallMenu, getPluginProvidedCallGroups} from 'components/call_menu';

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
    const {mattermostCallsPlugin} = getPluginProvidedCallGroups(pluginCallComponents);
    const isDM = Boolean(currentChannel && isDirectChannel(currentChannel));
    const otherUserId = isDM && currentChannel ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;
    const otherUserDeactivated = useSelector((state: GlobalState) => Boolean(otherUserId && getUser(state, otherUserId)?.delete_at));
    const archived = Boolean(currentChannel?.delete_at);

    // Mattermost Calls stays out of the header where it can't run at all, as the plugin's own button did: calls
    // turned off in the channel, or a channel other than a DM when the license only allows DM calls. In test mode
    // Start stays enabled so the plugin can explain test mode when clicked.
    const callsOffered = useSelector((state: GlobalState) => Boolean(mattermostCallsPlugin && currentChannel && isCallsEnabled(state) &&
        !callsChannelExplicitlyDisabled(state, currentChannel.id) && (isDM || areGroupCallsAllowed(state))));

    if (pluginCallComponents.length === 0) {
        return null;
    }

    let startUnavailableReason;
    if (archived) {
        startUnavailableReason = (
            <FormattedMessage
                id='call_menu.unavailable.archived_channel'
                defaultMessage='Calls are not available in archived channels.'
                description='Why a call cannot be started in an archived channel. Read by screen readers with the call button, and shown as its tooltip in the channel header.'
            />
        );
    } else if (otherUserDeactivated) {
        startUnavailableReason = (
            <FormattedMessage
                id='call_menu.unavailable.deactivated_user'
                defaultMessage='Calls are not available with a deactivated user.'
                description='Why a call cannot be started with a deactivated user, in their direct message or profile popover. Read by screen readers with the call button, and shown as its tooltip in the channel header.'
            />
        );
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
                key={currentChannel?.id}
                menuId='startCallMenu'
                buttonId='startCallMenuButton'
                isSplitButton={true}
                channel={currentChannel}
                dmUserId={otherUserId}
                showMattermostCalls={callsOffered}
                startUnavailableReason={startUnavailableReason}
                onStartCall={handleStartCall}
            />
        </div>
    );
}
