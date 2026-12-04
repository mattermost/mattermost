// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useRef} from 'react';
import type {CSSProperties} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import ChevronDownIcon from '@mattermost/compass-icons/components/chevron-down';
import PhoneIcon from '@mattermost/compass-icons/components/phone';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import type {Channel, ChannelMembership} from '@mattermost/types/channels';

import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';
import {getUserIdFromChannelName, isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {canOfferGroupStartCallMenu, channelHasCall, getSessionsInCalls} from 'selectors/calls';

import type {DialablePhone} from 'components/call_options_menu';
import CallOptionsMenu, {CallMenuButton, getCallMenuProviders, hasStartCallMenu, useCanStartCall, usePhoneCallOptions} from 'components/call_options_menu';
import type {MenuButtonComponentProps} from 'components/menu';

import {Constants} from 'utils/constants';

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
    const multiple = pluginCallComponents.length > 1;
    const isDM = currentChannel && isDirectChannel(currentChannel);
    const dmUserId = isDM && !currentChannel.delete_at ? getUserIdFromChannelName(currentUserId, currentChannel.name) : undefined;
    const canOfferStartHere = useSelector((state: GlobalState) => Boolean(primary && currentChannel && !currentChannel.delete_at &&
        (isDM || canOfferGroupStartCallMenu(state, currentChannel.id))));
    const canCall = useCanStartCall(currentChannel?.id ?? '', currentUserId, Boolean(primary));
    const callInChannel = useSelector((state: GlobalState) => Boolean(currentChannel && channelHasCall(state, currentChannel.id)));
    const showPrimaryMenu = (canOfferStartHere || callInChannel) && canCall && hasStartCallMenu(primary);
    const mayOfferPhone = !multiple && !showPrimaryMenu && Boolean(primary?.startPhoneCallAction && dmUserId);
    const callOngoing = useSelector((state: GlobalState) => !showPrimaryMenu && (mayOfferPhone || (multiple && Boolean(primary))) &&
        Object.keys(getSessionsInCalls(state)[currentChannel?.id ?? ''] ?? {}).length > 0);
    const phones = usePhoneCallOptions(dmUserId, mayOfferPhone && canCall && !callOngoing);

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

    function handlePhoneCall(phone: DialablePhone) {
        primary?.startPhoneCallAction?.({number: phone.number, userId: dmUserId ?? '', label: phone.label, fieldId: phone.fieldId});
    }

    if (multiple || showPrimaryMenu) {
        const nativeCallButton = !showPrimaryMenu && (!canOfferStartHere || !canCall || callOngoing) ? primary : undefined;
        return (
            <div
                style={style.container}
                className='flex-child'
            >
                <CallMenuButton
                    key={currentChannel?.id}
                    menuId='startCallMenu'
                    buttonId='startCallMenuButton'
                    callButton={showPrimaryMenu ? primary : undefined}
                    otherCallButtons={primary && !showPrimaryMenu && !nativeCallButton ? [primary, ...others] : others}
                    nativeCallButton={nativeCallButton}
                    dmUserId={dmUserId}
                    channel={currentChannel}
                    disabled={!clickEnabled}
                    onStartCall={handleStartCall}
                />
            </div>
        );
    }

    if (primary && phones.length > 0) {
        return (
            <div
                style={style.container}
                className='flex-child'
            >
                <CallOptionsMenu
                    menuId='callOptionsMenu'
                    buttonId='callOptionsButton'
                    button={StartCallMenuButton}
                    disabled={!clickEnabled}
                    phones={phones}
                    onStartCall={() => handleStartCall(primary)}
                    onPhoneCall={handlePhoneCall}
                    anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                    transformOrigin={{vertical: 'top', horizontal: 'right'}}
                />
            </div>
        );
    }

    const item = pluginCallComponents[0];
    const clickHandler = () => handleStartCall(item);
    return (
        <div
            style={style.container}
            className='flex-child'
            onClick={clickEnabled ? clickHandler : undefined}
            onTouchEnd={clickEnabled ? clickHandler : undefined}
        >
            {item.button}
        </div>
    );
}

const StartCallMenuButton = (props: MenuButtonComponentProps) => (
    <Button
        {...props}
        emphasis='quaternary'
        size='small'
        leadingIcon={<Icon glyph={<PhoneIcon/>}/>}
        trailingIcon={<Icon glyph={<ChevronDownIcon/>}/>}
    >
        <FormattedMessage
            id='call_button.start_call'
            defaultMessage='Start call'
            description='Label on the channel header button that opens a menu of ways to call the other user in a DM: a Mattermost call or a phone call.'
        />
    </Button>
);
