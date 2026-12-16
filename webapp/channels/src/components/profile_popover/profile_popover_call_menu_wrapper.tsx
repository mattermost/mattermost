// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useDispatch, useSelector, useStore} from 'react-redux';

import {createDirectChannel, getMyChannelMember} from 'mattermost-redux/actions/channels';
import {getChannelByName, getMyChannelMembership} from 'mattermost-redux/selectors/entities/channels';

import {getCallButtonPluginComponents} from 'selectors/plugins';

import {CallMenu, useCanStartCall} from 'components/call_menu';

import {suitePluginIds} from 'utils/constants';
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
    const store = useStore<GlobalState>();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(props.currentUserId, props.userId)));
    const canCall = useCanStartCall(dmChannel?.id ?? '', props.currentUserId);
    const hasMattermostCalls = useSelector((state: GlobalState) => getCallButtonPluginComponents(state).some((button) => button.pluginId === suitePluginIds.calls));

    // As before the menu, the popover offers calls only where Mattermost Calls can start one. Other calling
    // plugins then appear as extra rows.
    if (!hasMattermostCalls || !canCall) {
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
        // Awaits only when the DM has to be created, so an existing DM's call starts within the click.
        const channel = dmChannel ?? await getDMChannel();
        if (!channel) {
            return;
        }

        // Creating the DM stores the membership, but the DM can be loaded without it, so fetch it rather than start
        // the call without it.
        let member = getMyChannelMembership(store.getState(), channel.id);
        if (!member) {
            ({data: member} = await dispatch(getMyChannelMember(channel.id)));
        }
        button.startCallAction?.(channel, member);
    }

    return (
        <CallMenu
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            isSplitButton={false}
            channel={dmChannel}
            getDMChannel={getDMChannel}
            dmUserId={props.userId}
            onStartCall={startDMCall}
            closeContainer={props.hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
