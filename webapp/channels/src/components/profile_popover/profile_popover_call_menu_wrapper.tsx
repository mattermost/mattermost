// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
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

const ProfilePopoverCallMenuWrapper = ({userId, currentUserId, hide}: Props) => {
    const dispatch = useDispatch();
    const store = useStore<GlobalState>();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(currentUserId, userId)));
    const canCall = useCanStartCall(dmChannel?.id ?? '', currentUserId);
    const hasMattermostCalls = useSelector((state: GlobalState) => getCallButtonPluginComponents(state).some((button) => button.pluginId === suitePluginIds.calls));

    // The DM may not exist yet, so it's created the first time a call needs it.
    const getDMChannel = useCallback(async () => {
        if (dmChannel) {
            return dmChannel;
        }

        const {data} = await dispatch(createDirectChannel(currentUserId, userId));
        return data;
    }, [dmChannel, dispatch, currentUserId, userId]);

    const startDMCall = useCallback(async (button: CallButtonAction) => {
        // CallMenu leaves out plugins that registered only a button, since getDMChannel is passed: their button would
        // start a call in the channel being viewed, not this DM.
        if (!button.startCallAction) {
            return;
        }

        // Awaits only when the DM has to be created, so an existing DM's call starts as soon as the menu runs the row.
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
        button.startCallAction(channel, member);
    }, [dmChannel, getDMChannel, store, dispatch]);

    // As before the menu, the popover offers calls only where Mattermost Calls can start one. Other calling
    // plugins then appear as extra rows.
    if (!hasMattermostCalls || !canCall) {
        return null;
    }

    return (
        <CallMenu
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            isSplitButton={false}
            channel={dmChannel}
            getDMChannel={getDMChannel}
            dmUserId={userId}
            onStartCall={startDMCall}
            closeContainer={hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
