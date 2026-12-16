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
import {ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, ACCESS_CONTROL_ACTION_DM_GM_START} from '@mattermost/types/access_control';

import {getChannelByName} from 'mattermost-redux/selectors/entities/channels';
import {canStartDmGm, isDmGmReadDeniedWith, isDmGmStartDeniedForUsers} from 'mattermost-redux/selectors/entities/render_permissions';

import {
    isCallsEnabled as getIsCallsEnabled,
    getSessionsInCalls,
} from 'selectors/calls';

import type {DialablePhone} from 'components/call_options_menu';
import CallOptionsMenu, {useCanStartCall, usePhoneCallOptions, useStartDMCall} from 'components/call_options_menu';
import {useDmGmDecisionWith} from 'components/common/hooks/useDmGmDecisionWith';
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

    // A call takes place in the DM, which a Read rule about this person may keep the user out of.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS, undefined, [userId]);
    const dmGmReadDenied = useSelector((state: GlobalState) => isDmGmReadDeniedWith(state, [userId]));

    // A call takes place in the DM, so calling someone without one starts a conversation, which a
    // Start rule about them may refuse.
    useDmGmDecisionWith(ACCESS_CONTROL_ACTION_DM_GM_START, undefined, dmChannel ? undefined : [userId]);
    const startDenied = useSelector((state: GlobalState) => !dmChannel && !canStartDmGm(state, [userId]));
    const startDeniedForUser = useSelector((state: GlobalState) => startDenied && isDmGmStartDeniedForUsers(state, [userId]));

    const hasDMCall = useSelector((state: GlobalState) => {
        if (isCallsEnabled && dmChannel) {
            return isUserInCall(state, currentUserId, dmChannel.id) || isUserInCall(state, userId, dmChannel.id);
        }
        return false;
    });

    // With a phone number for the user, the button opens a menu offering a call or a phone call.
    const callButtonAction = useSelector((state: GlobalState) => state.plugins.components?.CallButton?.[0]);
    const phoneAction = callButtonAction?.phoneAction;
    const phones = usePhoneCallOptions(userId, Boolean(phoneAction) && shouldRenderButton && !hasDMCall);
    const startDMCall = useStartDMCall(userId, dmChannel);

    function handleStartCall() {
        hide?.();
        startDMCall();
    }

    function handlePhoneCall(phone: DialablePhone) {
        hide?.();
        phoneAction?.({number: phone.number, userId, label: phone.label, fieldId: phone.fieldId});
    }

    if (!shouldRenderButton || dmGmReadDenied) {
        return null;
    }

    const startDeniedMessage = startDeniedForUser ? formatMessage({
        id: 'user_profile.send.dm.start_denied_for_user',
        defaultMessage: 'You can\'t start a conversation with this person',
    }) : formatMessage({
        id: 'user_profile.send.dm.start_denied',
        defaultMessage: 'You can\'t start new direct messages',
    });

    if (phoneAction && phones.length > 0) {
        return (
            <CallOptionsMenu
                menuId='profilePopoverCallOptionsMenu'
                buttonId='startCallButton'
                button={CallOptionsMenuButton}
                phones={phones}
                onStartCall={handleStartCall}
                onPhoneCall={handlePhoneCall}
                startCallDisabledReason={startDenied ? startDeniedMessage : undefined}
                anchorOrigin={{vertical: 'bottom', horizontal: 'right'}}
                transformOrigin={{vertical: 'top', horizontal: 'right'}}
            />
        );
    }

    if (startDenied) {
        // aria-disabled rather than disabled, so the button stays focusable and its tooltip
        // can explain why.
        return (
            <WithTooltip title={startDeniedMessage}>
                <button
                    id='startCallButton'
                    type='button'
                    aria-disabled={true}
                    className='btn btn-icon btn-sm style--none'
                    aria-label={startDeniedMessage}
                >
                    <span
                        className='icon icon-phone'
                        aria-hidden='true'
                    />
                </button>
            </WithTooltip>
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
