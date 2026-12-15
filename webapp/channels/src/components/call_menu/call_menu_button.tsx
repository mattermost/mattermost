// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';

import type {Channel} from '@mattermost/types/channels';

import {copyToClipboard} from 'utils/utils';

import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast} from './call_link_copy_toast';
import {getCallPluginItems} from './call_plugin_items';
import StartCallMenu from './start_call_menu';
import type {CallConnecting} from './start_call_menu';
import useIsInCall, {useCallConnecting, useJoinableCall} from './use_is_in_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';

const CALL_LINK_TOAST_DURATION = 3000;

type Props = {
    menuId: string;
    buttonId: string;

    // Shows Start call beside a chevron that opens the menu, in the channel header. Without Mattermost Calls there is
    // no call to start, so the button falls back to one that only opens the menu.
    split?: boolean;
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
    split = false,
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
    const getCallLink = callButton?.getCallLink;
    const openCallSettings = callButton?.callSettingsAction;
    const connected = useIsInCall(callButton, channel?.id, Boolean(callButton));
    const connecting = useCallConnecting(callButton, channel?.id, Boolean(callButton));
    const canJoin = useJoinableCall(callButton, channel?.id, Boolean(callButton) && !connected && !connecting);

    // Connecting counts as in the call for every row, so Start and Join can't be clicked again meanwhile.
    const inCall = connected || connecting;
    const phones = usePhoneCallOptions(dmUserId, Boolean(dmUserId && callButton?.startPhoneCallAction) && canStartCall && !inCall);
    const pluginItems = getCallPluginItems(menuId, otherCallButtons, handleStartCall);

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

    // When the toast is due to hide, and how long it had left when the pointer paused it.
    const callLinkToastHidesAt = useRef(0);
    const callLinkToastRemaining = useRef(CALL_LINK_TOAST_DURATION);

    const [toastAnchor, setToastAnchor] = useState<HTMLSpanElement | null>(null);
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
        hideCallLinkToastIn(CALL_LINK_TOAST_DURATION);
    }

    function hideCallLinkToastIn(duration: number) {
        window.clearTimeout(callLinkToastTimer.current);
        callLinkToastHidesAt.current = Date.now() + duration;
        callLinkToastTimer.current = window.setTimeout(() => setCallLinkCopied(undefined), duration);
    }

    // The toast waits while the pointer is over it, so it isn't hidden mid-read, and then takes up where it left off.
    function pauseCallLinkToast() {
        window.clearTimeout(callLinkToastTimer.current);
        callLinkToastRemaining.current = Math.max(callLinkToastHidesAt.current - Date.now(), 0);
    }

    function resumeCallLinkToast() {
        hideCallLinkToastIn(callLinkToastRemaining.current);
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

    if (!callButton && !pluginItems.length) {
        return null;
    }

    return (
        <span
            ref={setToastAnchor}
            className='CallMenuButton'
        >
            <StartCallMenu
                menuId={menuId}
                buttonId={buttonId}
                split={split && Boolean(callButton)}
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
                <CallLinkCopyToast
                    anchor={toastAnchor}
                    copied={callLinkCopied}
                    onDismiss={dismissCallLinkToast}
                    onPause={pauseCallLinkToast}
                    onResume={resumeCallLinkToast}
                />
            )}
        </span>
    );
};

export default CallMenuButton;
