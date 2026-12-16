// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import {useIntl} from 'react-intl';

import type {Channel} from '@mattermost/types/channels';

import {copyToClipboard} from 'utils/utils';

import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast} from './call_link_copy_toast';
import {CallMenuIconButtonMenu} from './call_menu_icon_button_menu';
import type {CallMenuRows} from './call_menu_items';
import {getCallButtonMessage} from './call_menu_messages';
import type {CallConnecting} from './call_menu_messages';
import {CallMenuSplitButtonMenu} from './call_menu_split_button_menu';
import {getCallPluginItems} from './call_plugin_items';
import useIsInCall, {useCallConnecting, useJoinableCall} from './use_is_in_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';

import './call_menu.scss';

const CALL_LINK_TOAST_DURATION = 3000;

type Props = {
    menuId: string;
    buttonId: string;
    isSplitButton: boolean;
    mattermostCallsPlugin?: CallButtonAction;
    canStartCall?: boolean;
    otherPlugins: CallButtonAction[];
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

/**
 * The call menu: the button for the call's state in this channel or DM, the menu of ways to call behind it, and the
 * toast that confirms Copy call link. It works out the state once and hands it to the button menu it shows.
 */
export const CallMenu = ({
    menuId,
    buttonId,
    isSplitButton,
    mattermostCallsPlugin,
    canStartCall = true,
    otherPlugins,
    dmUserId,
    channel,
    getDMChannel,
    disabled,
    startUnavailableReason,
    onStartCall,
    onSelect,
}: Props) => {
    const {formatMessage} = useIntl();
    const getCallLink = mattermostCallsPlugin?.getCallLink;
    const openCallSettings = mattermostCallsPlugin?.callSettingsAction;
    const connected = useIsInCall(mattermostCallsPlugin, channel?.id, Boolean(mattermostCallsPlugin));
    const connecting = useCallConnecting(mattermostCallsPlugin, channel?.id, Boolean(mattermostCallsPlugin));
    const canJoin = useJoinableCall(mattermostCallsPlugin, channel?.id, Boolean(mattermostCallsPlugin) && !connected && !connecting);

    // Connecting counts as in the call for every row, so Start and Join can't be clicked again meanwhile.
    const inCall = connected || connecting;
    const phones = usePhoneCallOptions(dmUserId, Boolean(dmUserId && mattermostCallsPlugin?.startPhoneCallAction) && canStartCall && !inCall);
    const pluginItems = getCallPluginItems(menuId, otherPlugins, handleStartCall);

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
        mattermostCallsPlugin?.startPhoneCallAction?.({number: phone.number, userId: dmUserId, label: phone.label, fieldId: phone.fieldId});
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

    if (!mattermostCallsPlugin && !pluginItems.length) {
        return null;
    }

    const rows: CallMenuRows = {
        phones,
        pluginItems,
        inCall: connected && !connecting,
        canJoin,
        showCopyCallLink: Boolean(getCallLink),
        showCallSettings: Boolean(openCallSettings),
        onStartCall: mattermostCallsPlugin && canStartCall && !canJoin && !inCall ? () => handleStartCall(mattermostCallsPlugin) : undefined,
        onJoinCall: mattermostCallsPlugin && canJoin ? () => handleStartCall(mattermostCallsPlugin) : undefined,
        onPhoneCall: handlePhoneCall,
        onCopyCallLink: handleCopyCallLink,
        onOpenCallSettings: handleOpenCallSettings,
    };
    const label = formatMessage(getCallButtonMessage(connecting ? connectingAs : undefined, rows.inCall, canJoin));

    // The reason a call can't be started applies only where Start call would otherwise be offered.
    const unavailableReason = mattermostCallsPlugin && !inCall && !canJoin ? startUnavailableReason : undefined;

    if (isSplitButton && mattermostCallsPlugin) {
        return (
            <span
                ref={setToastAnchor}
                className='CallMenu'
            >
                <CallMenuSplitButtonMenu
                    menuId={menuId}
                    buttonId={buttonId}
                    label={label}
                    disabled={disabled}
                    connecting={connecting}
                    startUnavailableReason={unavailableReason}
                    rows={rows}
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
    }

    return (
        <span
            ref={setToastAnchor}
            className='CallMenu'
        >
            <CallMenuIconButtonMenu
                menuId={menuId}
                buttonId={buttonId}
                label={label}
                disabled={disabled}
                connecting={connecting}
                startUnavailableReason={unavailableReason}
                rows={rows}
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
