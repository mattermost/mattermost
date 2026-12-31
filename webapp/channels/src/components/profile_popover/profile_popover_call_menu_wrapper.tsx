// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {useIntl} from 'react-intl';
import {useDispatch, useSelector, useStore} from 'react-redux';

import {ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_START} from '@mattermost/types/access_control';

import {createDirectChannel, getMyChannelMember} from 'mattermost-redux/actions/channels';
import {getChannelByName, getMyChannelMembership} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, isDmGmReadDeniedWith, isDmGmStartDeniedForUsers} from 'mattermost-redux/selectors/entities/render_permissions';

import {CallMenu} from 'components/call_menu';
import {useDmGmDecisionWith} from 'components/common/hooks/useDmGmDecisionWith';

import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

type Props = {
    userId: string;
    currentUserId: string;
    hide?: () => void;
};

const ProfilePopoverCallMenuWrapper = (props: Props) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const store = useStore<GlobalState>();
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(props.currentUserId, props.userId)));

    // A call takes place in the DM, which a Read rule about this person may keep the user out of.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, undefined, [props.userId]);
    const dmGmReadDenied = useSelector((state: GlobalState) => isDmGmReadDeniedWith(state, [props.userId]));

    // A call takes place in the DM, so calling someone without one starts a conversation, which a Start rule about
    // them may refuse.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_START, undefined, dmChannel ? undefined : [props.userId]);
    const startDenied = useSelector((state: GlobalState) => !dmChannel && !canStartDmGm(state, [props.userId]));
    const startDeniedForUser = useSelector((state: GlobalState) => startDenied && isDmGmStartDeniedForUsers(state, [props.userId]));

    // The DM may not exist yet, so it's created the first time a call needs it, unless starting it is refused.
    const getDMChannel = useCallback(async () => {
        if (dmChannel) {
            return dmChannel;
        }

        if (!canStartDmGm(store.getState(), [props.userId])) {
            return undefined;
        }

        const {data} = await dispatch(createDirectChannel(props.currentUserId, props.userId));
        return data;
    }, [dmChannel, store, dispatch, props.currentUserId, props.userId]);

    const startDMCall = useCallback(async (button: CallButtonAction) => {
        // CallMenu leaves out plugins with no start action, so every row it runs has one.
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

    if (dmGmReadDenied) {
        return null;
    }

    let startDeniedReason: string | undefined;
    if (startDeniedForUser) {
        startDeniedReason = formatMessage({
            id: 'user_profile.send.dm.start_denied_for_user',
            defaultMessage: 'You can\'t start a conversation with this person',
        });
    } else if (startDenied) {
        startDeniedReason = formatMessage({
            id: 'user_profile.send.dm.start_denied',
            defaultMessage: 'You can\'t start new direct messages',
        });
    }

    return (
        <CallMenu
            key={props.userId}
            menuId='profilePopoverStartCallMenu'
            buttonId='startCallButton'
            channel={dmChannel}
            getDMChannel={getDMChannel}
            dmUserId={props.userId}
            hideCallsWhenTestModeBlocksStart={true}
            startDeniedReason={startDeniedReason}
            onStartCall={startDMCall}
            closeContainer={props.hide}
        />
    );
};

export default ProfilePopoverCallMenuWrapper;
