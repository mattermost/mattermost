// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useRef} from 'react';
import type {CSSProperties} from 'react';
import {useSelector} from 'react-redux';

import type {Channel, ChannelMembership} from '@mattermost/types/channels';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {canOfferGroupStartCallMenu} from 'selectors/calls';

import {CallMenuButton, getCallMenuProviders, useCanStartCall} from 'components/call_options_menu';

import {Constants, suitePluginIds} from 'utils/constants';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import './call_button.scss';

type Props = {
    currentChannel?: Channel;
    channelMember?: ChannelMembership;
    pluginCallComponents: CallButtonAction[];
    sidebarOpen: boolean;
};

export default function CallButton({pluginCallComponents, currentChannel, channelMember, sidebarOpen}: Props) {
    const [clickEnabled, setClickEnabled] = useState(true);
    const prevSidebarOpen = useRef(sidebarOpen);

    const currentUserId = useSelector(getCurrentUserId);
    const {primary, others} = getCallMenuProviders(pluginCallComponents);
    const isDM = currentChannel && isDirectChannel(currentChannel);
    const dmUserId = isDM && !currentChannel.delete_at ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;
    const canOfferStartHere = useSelector((state: GlobalState) => Boolean(primary && currentChannel && !currentChannel.delete_at &&
        (isDM || canOfferGroupStartCallMenu(state, currentChannel.id))));
    const isThirdParty = Boolean(primary?.pluginId && primary.pluginId !== suitePluginIds.calls);
    const canCall = useCanStartCall(currentChannel?.id ?? '', currentUserId, !isThirdParty);

    useEffect(() => {
        if (prevSidebarOpen.current && !sidebarOpen) {
            setClickEnabled(false);
            setTimeout(() => {
                setClickEnabled(true);
            }, Constants.CHANNEL_HEADER_BUTTON_DISABLE_TIMEOUT);
        }
        prevSidebarOpen.current = sidebarOpen;
    }, [sidebarOpen]);

    if (pluginCallComponents.length === 0) {
        return null;
    }

    const style = {
        container: {
            marginTop: 16,
            height: 32,
        } as CSSProperties,
    };

    function handleStartCall(button: CallButtonAction) {
        button.startCallAction?.(currentChannel, channelMember);
    }

    return (
        <div
            style={style.container}
            className='flex-child'
        >
            <CallMenuButton
                key={currentChannel?.id}
                menuId='startCallMenu'
                buttonId='startCallMenuButton'
                callButton={primary}
                canStartCall={Boolean(primary?.startCallAction && (isThirdParty || (canOfferStartHere && canCall)))}
                otherCallButtons={others}
                dmUserId={dmUserId}
                channel={currentChannel}
                disabled={!clickEnabled}
                onStartCall={handleStartCall}
            />
        </div>
    );
}
