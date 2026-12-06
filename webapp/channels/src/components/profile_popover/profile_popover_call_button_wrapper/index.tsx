// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useSelector} from 'react-redux';

import {getChannelByName} from 'mattermost-redux/selectors/entities/channels';

import {CallMenuButton, getCallMenuProviders, useCanStartCall, useDMCallActions} from 'components/call_options_menu';

import {suitePluginIds} from 'utils/constants';
import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';

type Props = {
    userId: string;
    currentUserId: string;
    fullname: string;
    username: string;
    hide?: () => void;
};

const CallButton = ({
    userId,
    currentUserId,
    hide,
}: Props) => {
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(currentUserId, userId)));
    const shouldRenderButton = useCanStartCall(dmChannel?.id ?? '', currentUserId);
    const callButtons = useSelector((state: GlobalState) => state.plugins.components?.CallButton);
    const {primary: callButtonAction, others} = getCallMenuProviders(callButtons);
    const isThirdParty = Boolean(callButtonAction?.pluginId && callButtonAction.pluginId !== suitePluginIds.calls);
    const {getDMChannel, startDMCall} = useDMCallActions(userId, dmChannel);

    // Hide the button when this person is not allowed to start a Mattermost call and nothing else is offered.
    if (!callButtons?.length || (!isThirdParty && !shouldRenderButton && others.length === 0)) {
        return null;
    }

    return (
        <CallMenuButton
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            callButton={callButtonAction}
            canStartCall={Boolean(callButtonAction?.startCallAction && (isThirdParty || shouldRenderButton))}
            otherCallButtons={others}
            dmUserId={userId}
            channel={dmChannel}
            getDMChannel={getDMChannel}
            onStartCall={startDMCall}
            onSelect={hide}
        />
    );
};

export default CallButton;
