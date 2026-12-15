// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import {getChannelByName} from 'mattermost-redux/selectors/entities/channels';
import {getUser} from 'mattermost-redux/selectors/entities/users';

import {
    CallMenuButton,
    callUnavailableReasons,
    getCallMenuProviders,
    useCanStartCall,
    useDMCallActions,
    useSidebarClickGuard,
} from 'components/call_options_menu';

import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';

type Props = {
    userId: string;
    currentUserId: string;
    fullname: string;
    username: string;
    hide?: () => void;
};

const ProfilePopoverCallMenuWrapper = ({
    userId,
    currentUserId,
    hide,
}: Props) => {
    const clickEnabled = useSidebarClickGuard();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(currentUserId, userId)));
    const canCall = useCanStartCall(dmChannel?.id ?? '', currentUserId);
    const userDeactivated = useSelector((state: GlobalState) => Boolean(getUser(state, userId)?.delete_at));
    const callButtons = useSelector((state: GlobalState) => state.plugins.components?.CallButton);
    const {primary: callButtonAction, others} = getCallMenuProviders(callButtons);
    const {getDMChannel, startDMCall} = useDMCallActions(userId, dmChannel);

    // As before the menu, the popover offers calls only where Mattermost Calls can start one. Other calling
    // plugins then appear as extra rows.
    if (!callButtons?.length || !callButtonAction || !canCall) {
        return null;
    }

    const startUnavailableReason = userDeactivated ? <FormattedMessage {...callUnavailableReasons.deactivatedUser}/> : undefined;

    return (
        <CallMenuButton
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            callButton={callButtonAction}
            canStartCall={Boolean(callButtonAction.startCallAction && !userDeactivated)}
            otherCallButtons={others}
            dmUserId={userId}
            channel={dmChannel}
            getDMChannel={getDMChannel}
            disabled={!clickEnabled}
            startUnavailableReason={startUnavailableReason}
            onStartCall={startDMCall}
            onSelect={hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
