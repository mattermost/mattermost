// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useLayoutEffect, useRef, useState} from 'react';
import type {FocusEvent, RefObject} from 'react';

import type {Channel} from '@mattermost/types/channels';

import {copyToClipboard} from 'utils/utils';

import type {CallButtonAction} from 'types/store/plugins';

import CallLinkToast from './call_link_toast';
import {getCallPluginItems} from './call_plugin_items';
import InCallButton from './in_call_button';
import StartCallMenu from './start_call_menu';
import type {CallConnecting} from './start_call_menu';
import useIsInCall, {useCallConnecting, useJoinableCall} from './use_is_in_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';

const CALL_LINK_TOAST_DURATION = 3000;

type Props = {
    menuId: string;
    buttonId: string;
    callButton?: CallButtonAction;
    canStartCall?: boolean;
    otherCallButtons: CallButtonAction[];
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
    const phones = usePhoneCallOptions(dmUserId, Boolean(dmUserId && callButton?.startPhoneCallAction) && canStartCall && !inCall);
    const pluginItems = getCallPluginItems(menuId, otherCallButtons, handleStartCall);

    // While connecting, the menu button stays so its spinner shows. Once connected, the In call button takes over.
    const showInCallButton = connected && !connecting && pluginItems.length === 0;
    const focusHandlers = useKeepFocusOnCallButton(containerRef, showInCallButton);

    // Whether there was a call to join just before connecting began, so the spinner says Joining or Starting call
    // however the call was entered: this menu, the call post, the channel banner, or a slash command. It stops
    // updating once connecting begins, so the label doesn't flip when the new call appears.
    const [joinableBeforeConnecting, setJoinableBeforeConnecting] = useState(canJoin);
    if (!inCall && joinableBeforeConnecting !== canJoin) {
        setJoinableBeforeConnecting(canJoin);
    }
    const connectingAs: CallConnecting = joinableBeforeConnecting ? 'join' : 'start';

    // Whether the last Copy call link worked, while its toast shows.
    const [callLinkCopied, setCallLinkCopied] = useState<boolean>();
    const callLinkToastTimer = useRef<number | undefined>(undefined);
    useEffect(() => () => window.clearTimeout(callLinkToastTimer.current), []);

    function handleStartCall(button: CallButtonAction) {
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
                onJoinCall={callButton && canJoin ? () => handleStartCall(callButton) : undefined}
                startUnavailableReason={startUnavailableReason}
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
