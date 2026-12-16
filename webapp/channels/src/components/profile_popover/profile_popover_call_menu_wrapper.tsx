// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import {getChannelByName} from 'mattermost-redux/selectors/entities/channels';
import {getUser} from 'mattermost-redux/selectors/entities/users';

import {
    CallMenu,
    callUnavailableReasons,
    getPluginProvidedCallGroups,
    useCanStartCall,
    useDMCallActions,
    useSidebarClickGuard,
} from 'components/call_menu';

import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';

type Props = {
    userId: string;
    currentUserId: string;
    hide?: () => void;
};

const ProfilePopoverCallMenuWrapper = (props: Props) => {
    const clickEnabled = useSidebarClickGuard();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(props.currentUserId, props.userId)));
    const canCall = useCanStartCall(dmChannel?.id ?? '', props.currentUserId);
    const userDeactivated = useSelector((state: GlobalState) => Boolean(getUser(state, props.userId)?.delete_at));
    const callButtons = useSelector((state: GlobalState) => state.plugins.components?.CallButton);
    const {mattermostCallsPlugin, otherPlugins} = getPluginProvidedCallGroups(callButtons);
    const {getDMChannel, startDMCall} = useDMCallActions(props.userId, dmChannel);

    // As before the menu, the popover offers calls only where Mattermost Calls can start one. Other calling
    // plugins then appear as extra rows.
    if (!callButtons?.length || !mattermostCallsPlugin || !canCall) {
        return null;
    }

    const startUnavailableReason = userDeactivated ? <FormattedMessage {...callUnavailableReasons.deactivatedUser}/> : undefined;

    return (
        <CallMenu
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            isSplitButton={false}
            mattermostCallsPlugin={mattermostCallsPlugin}
            otherPlugins={otherPlugins}
            canStartCall={Boolean(mattermostCallsPlugin.startCallAction && !userDeactivated)}
            dmUserId={props.userId}
            channel={dmChannel}
            getDMChannel={getDMChannel}
            disabled={!clickEnabled}
            startUnavailableReason={startUnavailableReason}
            onStartCall={startDMCall}
            onSelect={props.hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
