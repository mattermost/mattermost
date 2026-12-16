// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {createDirectChannel, getMyChannelMember} from 'mattermost-redux/actions/channels';
import {getChannelByName, getMyChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {getUser} from 'mattermost-redux/selectors/entities/users';

import {CallMenu, getPluginProvidedCallGroups, useCanStartCall} from 'components/call_menu';

import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

type Props = {
    userId: string;
    currentUserId: string;
    hide?: () => void;
};

const ProfilePopoverCallMenuWrapper = (props: Props) => {
    const dispatch = useDispatch();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(props.currentUserId, props.userId)));
    const dmMember = useSelector((state: GlobalState) => (dmChannel ? getMyChannelMembership(state, dmChannel.id) : undefined));
    const canCall = useCanStartCall(dmChannel?.id ?? '', props.currentUserId);
    const userDeactivated = useSelector((state: GlobalState) => Boolean(getUser(state, props.userId)?.delete_at));
    const callButtons = useSelector((state: GlobalState) => state.plugins.components?.CallButton);
    const {mattermostCallsPlugin} = getPluginProvidedCallGroups(callButtons);

    // As before the menu, the popover offers calls only where Mattermost Calls can start one. Other calling
    // plugins then appear as extra rows.
    if (!callButtons?.length || !mattermostCallsPlugin || !canCall) {
        return null;
    }

    // The DM may not exist yet, so it's created the first time a call needs it.
    async function getDMChannel() {
        if (dmChannel) {
            return dmChannel;
        }

        const {data} = await dispatch(createDirectChannel(props.currentUserId, props.userId));
        return data;
    }

    async function startDMCall(button: CallButtonAction) {
        if (dmChannel && dmMember) {
            button.startCallAction?.(dmChannel, dmMember);
            return;
        }

        const channel = await getDMChannel();
        if (!channel) {
            return;
        }

        // The DM can be loaded without the current user's membership, so fetch it rather than start the call without it.
        const {data: member} = await dispatch(getMyChannelMember(channel.id));
        button.startCallAction?.(channel, member);
    }

    const startUnavailableReason = userDeactivated ? (
        <FormattedMessage
            id='call_menu.unavailable.deactivated_user'
            defaultMessage='Calls are not available with a deactivated user.'
            description='Why a call cannot be started with a deactivated user, in their direct message or profile popover. Read by screen readers with the call button, and shown as its tooltip in the channel header.'
        />
    ) : undefined;

    return (
        <CallMenu
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            isSplitButton={false}
            channel={dmChannel}
            getChannel={getDMChannel}
            dmUserId={props.userId}
            showMattermostCalls={true}
            startUnavailableReason={startUnavailableReason}
            onStartCall={startDMCall}
            closeContainer={props.hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
