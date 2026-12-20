// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useState} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {getOtherPluginsCallButtonAction} from 'selectors/calls';

import {useReadout} from 'hooks/useReadout';
import {copyPendingTextToClipboard} from 'utils/utils';

import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast, callLinkCopyMessages} from './call_link_copy_toast';
import type {CallMenuRows} from './call_menu_items';
import {getOtherPluginItems} from './call_menu_items_other_plugins';
import {CallMenuWithSplitIconButton} from './call_menu_with_split_icon_button';
import useMattermostCall from './use_mattermost_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';
import useRhsJustClosed from './use_rhs_just_closed';

import './call_menu.scss';

type Props = {
    menuId: string;
    buttonId: string;

    /** The channel whose call the button shows. Missing for a DM that doesn't exist yet. */
    channel?: Channel | null;

    /**
     * Gets the DM to copy a call link for, creating it if it doesn't exist yet. Defaults to `channel`. Copy call link
     * uses it.
     */
    getDMChannel?: () => Promise<Channel | null | undefined>;

    /**
     * The other person in a DM, whose phone numbers are offered as rows. A call can't be started with them once
     * they're deactivated.
     */
    dmUserId?: string;

    /** Starts or joins a call with the chosen plugin. The caller passes the plugin the channel and membership. */
    onStartCall: (button: CallButtonAction) => void;

    /**
     * Closes the container, such as the profile popover, before a call, phone call or settings row runs.
     * Not called for Copy call link, so its toast stays visible.
     */
    closeContainer?: () => void;
};

// getCallLinkForChannel is the call link for the channel, or for the DM, which may have to be created first.
async function getCallLinkForChannel(getLink: (channel: Channel) => string, channel?: Channel | null, getDMChannel?: Props['getDMChannel']) {
    const resolvedChannel = getDMChannel ? await getDMChannel() : channel;
    if (!resolvedChannel) {
        throw new Error('No channel to link to');
    }
    return getLink(resolvedChannel);
}

/**
 * The call menu: the button for the call's state in this channel or DM, the menu of ways to call behind it, and the
 * toast that confirms Copy call link. It works out the state once and hands it to the button menu it shows.
 */
export const CallMenu = (props: Props) => {
    const {menuId, channel, getDMChannel, dmUserId, onStartCall, closeContainer} = props;
    const {formatMessage} = useIntl();

    // Ignores clicks for a moment after the right-hand sidebar closes, so a quick second click on its close button
    // doesn't start a call.
    const rhsJustClosed = useRhsJustClosed();

    // Mattermost Calls, v1 or v2, fills the "Mattermost call" group. Every other calling plugin gets its own row under
    // "Others", even when it is the only one installed.
    const otherCallingPlugins = useSelector(getOtherPluginsCallButtonAction);
    const {
        plugin: mattermostCallsPlugin,
        callStatus,
        connecting,
        canJoin,
        canStartNewCall,
        startUnavailableReason,
        unavailableReason,
        label,
    } = useMattermostCall(channel, dmUserId);
    const getCallLink = mattermostCallsPlugin?.getCallLink;
    const openCallSettings = mattermostCallsPlugin?.callSettingsAction;

    const phones = usePhoneCallOptions(dmUserId, Boolean(dmUserId && mattermostCallsPlugin?.startPhoneCallAction) && canStartNewCall);

    // Whether the last Copy call link worked, while its toast shows. Each copy gets a new id, which remounts the toast
    // so its time starts over even when the result is the same as last time.
    const [callLinkToast, setCallLinkToast] = useState<{copied: boolean; id: number}>();
    const [toastAnchor, setToastAnchor] = useState<HTMLSpanElement | null>(null);
    const readAloud = useReadout();

    const handleStartCall = useCallback((button: CallButtonAction) => {
        closeContainer?.();
        onStartCall(button);
    }, [closeContainer, onStartCall]);

    const pluginItems = useMemo(() => getOtherPluginItems(menuId, otherCallingPlugins, handleStartCall), [menuId, otherCallingPlugins, handleStartCall]);

    const handleMattermostCall = useCallback(() => {
        if (mattermostCallsPlugin) {
            handleStartCall(mattermostCallsPlugin);
        }
    }, [mattermostCallsPlugin, handleStartCall]);

    const handlePhoneCall = useCallback((phone: DialablePhone) => {
        if (!dmUserId) {
            return;
        }
        closeContainer?.();
        mattermostCallsPlugin?.startPhoneCallAction?.({number: phone.number, userId: dmUserId, label: phone.label, fieldId: phone.fieldId});
    }, [dmUserId, closeContainer, mattermostCallsPlugin]);

    const handleCopyCallLink = useCallback(async () => {
        if (!getCallLink) {
            return;
        }
        let copied = false;
        try {
            // Starts the copy before the DM is created, passing the link as a promise. The menu runs the row once it has
            // closed, about 100ms after the click, which browsers still count as part of it for a clipboard write.
            await copyPendingTextToClipboard(getCallLinkForChannel(getCallLink, channel, getDMChannel));
            copied = true;
        } catch {
            // Report link and clipboard failures through the same toast.
        }
        setCallLinkToast((previous) => ({copied, id: (previous?.id ?? 0) + 1}));

        // The toast's status region is new for each copy, so a screen reader may skip it. The app's own live region
        // stays on the page, so it is read every time.
        readAloud(formatMessage(copied ? callLinkCopyMessages.copied : callLinkCopyMessages.failed));
    }, [getCallLink, channel, getDMChannel, readAloud, formatMessage]);

    // Stable, so the toast's timer doesn't restart when this menu re-renders.
    const hideCallLinkToast = useCallback(() => setCallLinkToast(undefined), []);

    const handleOpenCallSettings = useCallback(() => {
        if (!openCallSettings) {
            return;
        }
        closeContainer?.();
        openCallSettings();
    }, [openCallSettings, closeContainer]);

    const rows = useMemo((): CallMenuRows => ({
        phones,
        pluginItems,
        onPhoneCall: handlePhoneCall,

        // A link isn't offered where a call can't be started, such as an archived channel: it couldn't be used.
        onCopyCallLink: getCallLink && !startUnavailableReason ? handleCopyCallLink : undefined,
        onOpenCallSettings: openCallSettings ? handleOpenCallSettings : undefined,
    }), [
        phones,
        pluginItems,
        handlePhoneCall,
        getCallLink,
        startUnavailableReason,
        handleCopyCallLink,
        openCallSettings,
        handleOpenCallSettings,
    ]);

    if (!mattermostCallsPlugin && !pluginItems.length) {
        return null;
    }

    let onCall: (() => void) | undefined;
    if (canJoin || canStartNewCall) {
        onCall = handleMattermostCall;
    }

    return (
        <span
            ref={setToastAnchor}
            className='CallMenu'
        >
            <CallMenuWithSplitIconButton
                menuId={menuId}
                buttonId={props.buttonId}
                label={label}
                onCall={onCall}
                inCall={callStatus === 'connected'}
                callOngoing={callStatus === 'connected' || canJoin}
                disabled={rhsJustClosed}
                connecting={connecting}
                startUnavailableReason={unavailableReason}
                rows={rows}
            />
            {callLinkToast && (
                <CallLinkCopyToast
                    key={callLinkToast.id}
                    anchor={toastAnchor}
                    copied={callLinkToast.copied}
                    onHide={hideCallLinkToast}
                />
            )}
        </span>
    );
};
