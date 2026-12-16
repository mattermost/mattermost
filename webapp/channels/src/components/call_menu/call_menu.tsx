// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {getUser} from 'mattermost-redux/selectors/entities/users';
import {isDirectChannel} from 'mattermost-redux/utils/channel_utils';

import {areGroupCallsAllowed, callsChannelExplicitlyDisabled, isCallsEnabled} from 'selectors/calls';

import {suitePluginIds} from 'utils/constants';
import {copyToClipboard} from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast} from './call_link_copy_toast';
import type {CallMenuRows} from './call_menu_items';
import {getOtherPluginItems} from './call_menu_items_other_plugins';
import {CallMenuWithIconButton} from './call_menu_with_icon_button';
import {CallMenuWithSplitButton} from './call_menu_with_split_button';
import useIsInCall, {useCallConnecting, useJoinableCall} from './use_is_in_call';
import usePhoneCallOptions from './use_phone_call_options';
import type {DialablePhone} from './use_phone_call_options';
import useRhsJustClosed from './use_rhs_just_closed';

import './call_menu.scss';

type Props = {
    menuId: string;
    buttonId: string;

    /** Shows Start call beside a chevron, as in the channel header. Without Mattermost Calls, the icon button shows. */
    isSplitButton: boolean;

    /** The channel whose call the button shows. Missing for a DM that doesn't exist yet. */
    channel?: Channel | null;

    /**
     * Gets the DM to copy a call link for, creating it if it doesn't exist yet. Defaults to `channel`. Only Copy call
     * link uses it.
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

// A stable fallback, so the selector returns the same array while no calling plugin is registered.
const NO_CALL_BUTTONS: CallButtonAction[] = [];

// getPluginProvidedCallGroups groups the registrations into Mattermost Calls, which fills the "Mattermost call" group,
// and every other calling plugin, which gets its own row under "Others", even when it is the only one installed.
export function getPluginProvidedCallGroups(plugins: CallButtonAction[] = []) {
    const mattermostCallsPlugin = plugins.find((plugin) => plugin.pluginId === suitePluginIds.calls);
    return {mattermostCallsPlugin, otherPlugins: plugins.filter((plugin) => plugin !== mattermostCallsPlugin)};
}

// canMattermostCallsRunIn reports whether Mattermost Calls can run in the channel at all: the plugin is on, calls
// aren't turned off in the channel, and the license allows calls there. Group calls need a license that allows them;
// a missing channel is a DM that doesn't exist yet. Test mode doesn't count, so the plugin can explain it when clicked.
export function canMattermostCallsRunIn(state: GlobalState, channel?: Channel | null) {
    const isDM = !channel || isDirectChannel(channel);
    return isCallsEnabled(state) && !callsChannelExplicitlyDisabled(state, channel?.id ?? '') && (isDM || areGroupCallsAllowed(state));
}

/**
 * The call menu: the button for the call's state in this channel or DM, the menu of ways to call behind it, and the
 * toast that confirms Copy call link. It works out the state once and hands it to the button menu it shows.
 */
export const CallMenu = (props: Props) => {
    const {formatMessage} = useIntl();

    // Ignores clicks for a moment after the right-hand sidebar closes, so a quick second click on its close button
    // doesn't start a call.
    const rhsJustClosed = useRhsJustClosed();
    const callButtons = useSelector((state: GlobalState) => state.plugins.components.CallButton ?? NO_CALL_BUTTONS);
    const callGroups = getPluginProvidedCallGroups(callButtons);

    // Where Mattermost Calls can't run, it adds no rows, and only the other calling plugins show.
    const callsCanRun = useSelector((state: GlobalState) => canMattermostCallsRunIn(state, props.channel));
    const mattermostCallsPlugin = callsCanRun ? callGroups.mattermostCallsPlugin : undefined;
    const otherPlugins = callGroups.otherPlugins;

    // Why a call can't be started here: an archived channel or a deactivated user. It's read with the call button and
    // leaves out Start call and phone calls; Join call is still offered. An archived channel comes before a deactivated
    // user, since archiving rules out every call in the channel.
    const dmUserDeactivated = useSelector((state: GlobalState) => Boolean(props.dmUserId && getUser(state, props.dmUserId)?.delete_at));
    let startUnavailableReason: string | undefined;
    if (props.channel?.delete_at) {
        startUnavailableReason = formatMessage({
            id: 'call_menu.unavailable.archived_channel',
            defaultMessage: 'Calls are not available in archived channels.',
            description: 'Why a call cannot be started in an archived channel. Read by screen readers with the call button, and shown as its tooltip in the channel header.',
        });
    } else if (dmUserDeactivated) {
        startUnavailableReason = formatMessage({
            id: 'call_menu.unavailable.deactivated_user',
            defaultMessage: 'Calls are not available with a deactivated user.',
            description: 'Why a call cannot be started with a deactivated user, in their direct message or profile popover. Read by screen readers with the call button, and shown as its tooltip in the channel header.',
        });
    }

    const canStartCall = Boolean(mattermostCallsPlugin?.startCallAction && !startUnavailableReason);
    const getCallLink = mattermostCallsPlugin?.getCallLink;
    const openCallSettings = mattermostCallsPlugin?.callSettingsAction;
    const connected = useIsInCall(mattermostCallsPlugin, props.channel?.id, Boolean(mattermostCallsPlugin));
    const connecting = useCallConnecting(mattermostCallsPlugin, props.channel?.id, Boolean(mattermostCallsPlugin));
    const canJoin = useJoinableCall(mattermostCallsPlugin, props.channel?.id, Boolean(mattermostCallsPlugin) && !connected && !connecting);

    // Connecting counts as in the call for every row, so Start and Join can't be clicked again meanwhile.
    const inCall = connected || connecting;
    const phones = usePhoneCallOptions(props.dmUserId, Boolean(props.dmUserId && mattermostCallsPlugin?.startPhoneCallAction) && canStartCall && !inCall);
    const pluginItems = getOtherPluginItems(props.menuId, otherPlugins, handleStartCall);

    // Whether there was a call to join just before connecting began, so the spinner says Joining or Starting call
    // however the call was entered: this menu, the call post, the channel banner, or a slash command. It stops
    // updating once connecting begins, so the label doesn't flip when the new call appears.
    const [joinableBeforeConnecting, setJoinableBeforeConnecting] = useState(canJoin);
    if (!inCall && joinableBeforeConnecting !== canJoin) {
        setJoinableBeforeConnecting(canJoin);
    }

    // Whether the last Copy call link worked, while its toast shows. Each copy gets a new id, which remounts the toast
    // so its time starts over even when the result is the same as last time.
    const [callLinkToast, setCallLinkToast] = useState<{copied: boolean; id: number}>();
    const [toastAnchor, setToastAnchor] = useState<HTMLSpanElement | null>(null);

    function handleStartCall(button: CallButtonAction) {
        props.closeContainer?.();
        props.onStartCall(button);
    }

    function handleMattermostCall() {
        if (mattermostCallsPlugin) {
            handleStartCall(mattermostCallsPlugin);
        }
    }

    function handlePhoneCall(phone: DialablePhone) {
        if (!props.dmUserId) {
            return;
        }
        props.closeContainer?.();
        mattermostCallsPlugin?.startPhoneCallAction?.({number: phone.number, userId: props.dmUserId, label: phone.label, fieldId: phone.fieldId});
    }

    async function handleCopyCallLink() {
        if (!getCallLink) {
            return;
        }
        let copied = false;
        try {
            const resolvedChannel = props.getDMChannel ? await props.getDMChannel() : props.channel;
            if (resolvedChannel) {
                await copyToClipboard(getCallLink(resolvedChannel));
                copied = true;
            }
        } catch {
            // Report link and clipboard failures through the same toast.
        }
        setCallLinkToast((previous) => ({copied, id: (previous?.id ?? 0) + 1}));
    }

    // Stable, so the toast's timer doesn't restart when this menu re-renders.
    const hideCallLinkToast = useCallback(() => setCallLinkToast(undefined), []);

    function handleOpenCallSettings() {
        if (!openCallSettings) {
            return;
        }
        props.closeContainer?.();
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
        onStartCall: mattermostCallsPlugin && canStartCall && !canJoin && !inCall ? handleMattermostCall : undefined,
        onJoinCall: mattermostCallsPlugin && canJoin ? handleMattermostCall : undefined,
        onPhoneCall: handlePhoneCall,
        onCopyCallLink: handleCopyCallLink,
        onOpenCallSettings: handleOpenCallSettings,
    };
    let label: string;
    if (connecting && joinableBeforeConnecting) {
        label = formatMessage({
            id: 'call_menu.joining_call',
            defaultMessage: 'Joining call…',
            description: 'Call button label and tooltip, shown with a spinner, while the user is joining a Mattermost call that has not connected yet.',
        });
    } else if (connecting) {
        label = formatMessage({
            id: 'call_menu.starting_call',
            defaultMessage: 'Starting call…',
            description: 'Call button label and tooltip, shown with a spinner, while a Mattermost call is being started and has not connected yet.',
        });
    } else if (rows.inCall) {
        label = formatMessage({
            id: 'call_menu.in_call',
            defaultMessage: 'In call',
            description: 'Label of the call button once the user has started or joined a Mattermost call, including while it still rings the other person.',
        });
    } else if (canJoin) {
        label = formatMessage({
            id: 'call_menu.join_call',
            defaultMessage: 'Join call',
            description: 'Label of the call button when a call is already going in the channel and this user has not joined it.',
        });
    } else {
        label = formatMessage({
            id: 'call_menu.button',
            defaultMessage: 'Start call',
            description: 'Label of the channel header button that starts a Mattermost call, and the accessible name and tooltip of the profile popover button that opens the call menu.',
        });
    }

    // The reason a call can't be started applies only where Start call would otherwise be offered.
    const unavailableReason = mattermostCallsPlugin && !inCall && !canJoin ? startUnavailableReason : undefined;

    if (props.isSplitButton && mattermostCallsPlugin) {
        return (
            <span
                ref={setToastAnchor}
                className='CallMenu'
            >
                <CallMenuWithSplitButton
                    menuId={props.menuId}
                    buttonId={props.buttonId}
                    label={label}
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
    }

    return (
        <span
            ref={setToastAnchor}
            className='CallMenu'
        >
            <CallMenuWithIconButton
                menuId={props.menuId}
                buttonId={props.buttonId}
                label={label}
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
