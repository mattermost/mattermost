// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {
    PhoneIcon,
} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';

import {getChannelByName} from 'mattermost-redux/selectors/entities/channels';

import {
    isCallsEnabled as getIsCallsEnabled,
    getSessionsInCalls,
} from 'selectors/calls';

import type {DialablePhone} from 'components/call_options_menu';
import CallOptionsMenu, {CallMenuButton, getCallMenuProviders, hasStartCallMenu, useCanStartCall, useDMCallActions, usePhoneCallOptions} from 'components/call_options_menu';
import type {MenuButtonComponentProps} from 'components/menu';
import ProfilePopoverCallButton from 'components/profile_popover/profile_popover_calls_button';

import {getDirectChannelName} from 'utils/utils';

import type {GlobalState} from 'types/store';

type Props = {
    userId: string;
    currentUserId: string;
    fullname: string;
    username: string;
    hide?: () => void;
};

export function isUserInCall(state: GlobalState, userId: string, channelId: string) {
    const sessionsInCall = getSessionsInCalls(state)[channelId] || {};

    for (const session of Object.values(sessionsInCall)) {
        if (session.user_id === userId) {
            return true;
        }
    }

    return false;
}

const CallButton = ({
    userId,
    currentUserId,
    fullname,
    username,
    hide,
}: Props) => {
    const {formatMessage} = useIntl();

    const isCallsEnabled = useSelector((state: GlobalState) => getIsCallsEnabled(state));
    const dmChannel = useSelector((state: GlobalState) => getChannelByName(state, getDirectChannelName(currentUserId, userId)));
    const shouldRenderButton = useCanStartCall(dmChannel?.id ?? '', currentUserId);

    const hasDMCall = useSelector((state: GlobalState) => {
        if (isCallsEnabled && dmChannel) {
            return isUserInCall(state, currentUserId, dmChannel.id) || isUserInCall(state, userId, dmChannel.id);
        }
        return false;
    });

    // A plugin that supports it gets the Start call menu. With an older plugin that can dial, and a phone number
    // for the user, the button opens a menu offering a call or a phone call.
    const callButtons = useSelector((state: GlobalState) => state.plugins.components?.CallButton);
    const {primary: callButtonAction, others} = getCallMenuProviders(callButtons);
    const multiple = (callButtons?.length ?? 0) > 1;
    const startPhoneCallAction = callButtonAction?.startPhoneCallAction;
    const offerStartMenu = shouldRenderButton && (hasStartCallMenu(callButtonAction) || (multiple && Boolean(callButtonAction) && hasDMCall));
    const phones = usePhoneCallOptions(userId, !multiple && !offerStartMenu && Boolean(startPhoneCallAction) && shouldRenderButton && !hasDMCall);
    const {getDMChannel, startDMCall} = useDMCallActions(userId, dmChannel);

    function handleStartCall() {
        hide?.();
        if (callButtonAction) {
            startDMCall(callButtonAction);
        }
    }

    function handlePhoneCall(phone: DialablePhone) {
        hide?.();
        startPhoneCallAction?.({number: phone.number, userId, label: phone.label, fieldId: phone.fieldId});
    }

    if (!shouldRenderButton && !multiple) {
        return null;
    }

    if (offerStartMenu || multiple) {
        return (
            <CallMenuButton
                menuId='profilePopoverStartCallMenu'
                buttonId='startCallButton'
                callButton={offerStartMenu ? callButtonAction : undefined}
                otherCallButtons={callButtonAction && shouldRenderButton && !offerStartMenu ? [callButtonAction, ...others] : others}
                dmUserId={userId}
                channel={dmChannel}
                getDMChannel={getDMChannel}
                onStartCall={startDMCall}
                onSelect={hide}
            />
        );
    }

    if (startPhoneCallAction && phones.length > 0) {
        return (
            <CallOptionsMenu
                menuId='profilePopoverCallOptionsMenu'
                buttonId='startCallButton'
                button={CallOptionsMenuButton}
                phones={phones}
                onStartCall={handleStartCall}
                onPhoneCall={handlePhoneCall}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            />
        );
    }

    // We disable the button if there's already a call ongoing with the user.
    const disabled = hasDMCall;
    const startCallMessage = hasDMCall ? formatMessage({
        id: 'user_profile.call.ongoing',
        defaultMessage: 'Call with {user} is ongoing',
    }, {user: fullname || username},
    ) : formatMessage({
        id: 'user_profile.call.start',
        defaultMessage: 'Start Call',
    });
    const callButton = (
        <WithTooltip
            title={startCallMessage}
        >
            <IconButton
                id='startCallButton'
                size='small'
                icon={<Icon glyph={<PhoneIcon/>}/>}
                disabled={disabled}
                aria-label={startCallMessage}
            />
        </WithTooltip>
    );

    if (disabled) {
        return callButton;
    }

    return (
        <ProfilePopoverCallButton
            dmChannel={dmChannel}
            userId={userId}
            customButton={callButton}
        />
    );
};

const CallOptionsMenuButton = (props: MenuButtonComponentProps) => (
    <button
        {...props}
        type='button'
        className='btn btn-icon btn-sm style--none user-popover__call-options-button'
    >
        <i
            className='icon icon-phone'
            aria-hidden='true'
        />
        <i
            className='icon icon-chevron-down'
            aria-hidden='true'
        />
    </button>
);

export default CallButton;
