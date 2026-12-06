// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useLayoutEffect, useRef, useState} from 'react';
import type {FocusEvent, RefObject} from 'react';
import {FormattedMessage} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {getMaxCallParticipants, isCallFull} from 'selectors/calls';

import {copyToClipboard} from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import CallLinkToast from './call_link_toast';
import {getCallPluginItems} from './call_plugin_items';
import InCallButton from './in_call_button';
import StartCallMenu from './start_call_menu';
import type {CallConnecting} from './start_call_menu';
import useIsInCall, {isCallsProvider, useCallConnecting, useJoinableCall} from './use_is_in_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';

const CALL_LINK_TOAST_DURATION = 3000;

type Props = {
    menuId: string;
    buttonId: string;
    callButton?: CallButtonAction;
    canStartCall?: boolean;
    otherCallButtons: CallButtonAction[];
    nativeCallButton?: CallButtonAction;
    dmUserId?: string;
    channel?: Channel | null;
    getDMChannel?: () => Promise<Channel | undefined>;
    disabled?: boolean;

    // Why Start call is disabled here, such as an archived channel or a deactivated user, shown under the row.
    startUnavailableReason?: React.ReactNode;
    onStartCall: (button: CallButtonAction) => void;

    // Close the profile popover for calls and settings. Copy feedback stays in the popover.
    onSelect?: () => void;
};

const CallMenuButton = ({
    menuId,
    buttonId,
    callButton,
    canStartCall = true,
    otherCallButtons,
    nativeCallButton,
    dmUserId,
    channel,
    getDMChannel,
    disabled,
    startUnavailableReason,
    onStartCall,
    onSelect,
}: Props) => {
    const containerRef = useRef<HTMLSpanElement>(null);
    const getCallLink = callButton?.getCallLink;
    const openCallSettings = callButton?.callSettingsAction;
    const connected = useIsInCall(callButton, channel?.id, Boolean(callButton));
    const connecting = useCallConnecting(callButton, channel?.id, Boolean(callButton));
    const canJoin = useJoinableCall(callButton, channel?.id, Boolean(callButton) && !connected && !connecting);

    // Connecting counts as in the call for every row, so Start and Join can't be clicked again meanwhile.
    const inCall = connected || connecting;
    const callFull = useSelector((state: GlobalState) => Boolean(channel?.id && canJoin && isCallsProvider(callButton) && isCallFull(state, channel.id)));
    const maxParticipants = useSelector(getMaxCallParticipants);
    const phones = usePhoneCallOptions(dmUserId, Boolean(dmUserId && callButton?.startPhoneCallAction) && canStartCall && !inCall);
    const pluginItems = getCallPluginItems(menuId, otherCallButtons, handleStartCall, nativeCallButton);

    // While connecting, the menu button stays so its spinner shows. Once connected, the In call button takes over.
    const showInCallButton = connected && !connecting && pluginItems.length === 0;
    const focusHandlers = useKeepFocusOnCallButton(containerRef, showInCallButton);

    // Whether the last click started or joined a call, so the label doesn't flip once the new call appears.
    const [connectingAs, setConnectingAs] = useState<CallConnecting>('start');

    // Whether the last Copy call link worked, while its toast shows.
    const [callLinkCopied, setCallLinkCopied] = useState<boolean>();
    const callLinkToastTimer = useRef<number | undefined>(undefined);
    useEffect(() => () => window.clearTimeout(callLinkToastTimer.current), []);

    function handleStartCall(button: CallButtonAction) {
        if (button === callButton) {
            setConnectingAs(canJoin ? 'join' : 'start');
        }
        onSelect?.();
        onStartCall(button);
    }

    function handlePhoneCall(phone: DialablePhone) {
        if (!dmUserId) {
            return;
        }
        onSelect?.();
        callButton?.startPhoneCallAction?.({number: phone.number, userId: dmUserId, label: phone.label, fieldId: phone.fieldId});
    }

    async function handleCopyCallLink() {
        if (!getCallLink) {
            return;
        }
        let copied = false;
        try {
            const target = channel ?? await getDMChannel?.();
            if (target) {
                await copyToClipboard(getCallLink(target));
                copied = true;
            }
        } catch {
            // Report link and clipboard failures through the same toast.
        }
        setCallLinkCopied(copied);
        window.clearTimeout(callLinkToastTimer.current);
        callLinkToastTimer.current = window.setTimeout(() => setCallLinkCopied(undefined), CALL_LINK_TOAST_DURATION);
    }

    function dismissCallLinkToast() {
        window.clearTimeout(callLinkToastTimer.current);
        setCallLinkCopied(undefined);
    }

    function handleOpenCallSettings() {
        if (!openCallSettings) {
            return;
        }
        onSelect?.();
        openCallSettings();
    }

    if (showInCallButton) {
        return (
            <span
                ref={containerRef}
                className='CallMenuButton'
                {...focusHandlers}
            >
                <InCallButton id={buttonId}/>
            </span>
        );
    }

    if (!callButton && !pluginItems.length) {
        return null;
    }

    return (
        <span
            ref={containerRef}
            className='CallMenuButton'
            {...focusHandlers}
        >
            <StartCallMenu
                menuId={menuId}
                buttonId={buttonId}
                disabled={disabled}
                phones={phones}
                pluginItems={pluginItems}
                inCall={connected && !connecting}
                canJoin={canJoin}
                connecting={connecting ? connectingAs : undefined}
                showStartCall={Boolean(callButton)}
                showCopyCallLink={Boolean(getCallLink)}
                showCallSettings={Boolean(openCallSettings)}
                onStartCall={callButton && canStartCall && !canJoin && !inCall ? () => handleStartCall(callButton) : undefined}
                onJoinCall={callButton && canJoin && !callFull ? () => handleStartCall(callButton) : undefined}
                startUnavailableReason={startUnavailableReason}
                joinUnavailableReason={callFull ? (
                    <FormattedMessage
                        id='start_call_menu.call_full'
                        defaultMessage='This call is at its maximum capacity of {count, plural, one {# participant} other {# participants}}.'
                        description='Shown under the disabled Join call menu item when the call already has as many participants as the server allows.'
                        values={{count: maxParticipants}}
                    />
                ) : undefined}
                onPhoneCall={handlePhoneCall}
                onCopyCallLink={handleCopyCallLink}
                onOpenCallSettings={handleOpenCallSettings}
            />
            {callLinkCopied !== undefined && (
                <CallLinkToast
                    copied={callLinkCopied}
                    onDismiss={dismissCallLinkToast}
                />
            )}
        </span>
    );
};

/**
 * Moves focus to the new button when the Start call menu and the In call button swap while the old button, or the
 * menu it opened, had focus. Without this, focus falls back to the page when the focused button is removed.
 * React focus events bubble through portals, so focus inside the menu reaches the container too.
 */
function useKeepFocusOnCallButton(containerRef: RefObject<HTMLElement | null>, inCall: boolean) {
    const hadFocus = useRef(false);

    const prevInCall = useRef(inCall);
    useLayoutEffect(() => {
        if (prevInCall.current === inCall) {
            return;
        }
        prevInCall.current = inCall;

        const active = document.activeElement;
        if (hadFocus.current && (!active || active === document.body)) {
            containerRef.current?.querySelector<HTMLElement>('button')?.focus();
        }
    }, [containerRef, inCall]);

    return {
        onFocus: () => {
            hadFocus.current = true;
        },
        onBlur: (event: FocusEvent<HTMLElement>) => {
            // relatedTarget is null when the focused button is removed, which is when focus needs to come back.
            if (event.relatedTarget) {
                hadFocus.current = false;
            }
        },
    };
}

export default CallMenuButton;
