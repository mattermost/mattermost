// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useMemo, useState} from 'react';
import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {General} from 'mattermost-redux/constants';
import {getUser} from 'mattermost-redux/selectors/entities/users';

import {areGroupCallsAllowed, callsChannelExplicitlyDisabled, isCallsEnabled} from 'selectors/calls';
import {getCallButtonPluginComponents} from 'selectors/plugins';

import {useReadout} from 'hooks/useReadout';
import {suitePluginIds} from 'utils/constants';
import {copyPendingTextToClipboard} from 'utils/utils';

import type {GlobalState} from 'types/store';
import type {CallButtonAction} from 'types/store/plugins';

import {CallLinkCopyToast, callLinkCopyMessages} from './call_link_copy_toast';
import type {CallMenuRows} from './call_menu_items';
import {getOtherPluginItems} from './call_menu_items_other_plugins';
import {CallMenuWithIconButton} from './call_menu_with_icon_button';
import {CallMenuWithSplitButton} from './call_menu_with_split_button';
import useCallStatus from './use_call_status';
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
     * Gets the DM to copy a call link for, creating it if it doesn't exist yet. Defaults to `channel`. Copy call link
     * uses it. Passing it also means calls go to that DM rather than the channel being viewed, so other plugins that
     * registered only a button, which starts its call in the channel being viewed, are left out.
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

// getPluginProvidedCallGroups groups the registrations into Mattermost Calls, which fills the "Mattermost call" group,
// and every other calling plugin, which gets its own row under "Others", even when it is the only one installed.
export function getPluginProvidedCallGroups(plugins: CallButtonAction[] = []) {
    const mattermostCallsPlugin = plugins.find((plugin) => plugin.pluginId === suitePluginIds.calls);
    return {mattermostCallsPlugin, otherPlugins: plugins.filter((plugin) => plugin !== mattermostCallsPlugin)};
}

// A DM that doesn't exist yet, as the plugin is asked about it.
const NEW_DM: Pick<Channel, 'id' | 'type'> = {id: '', type: General.DM_CHANNEL};

// canMattermostCallsRunIn reports whether Mattermost Calls can run in the channel at all: the plugin is on, and it says
// calls are available there, such as not turned off in the channel and allowed by the license. A missing channel is a
// DM that doesn't exist yet. Test mode doesn't count, so the plugin can explain it when clicked. Calls versions that
// don't pass isCallsAvailable have their state read directly.
function canMattermostCallsRunIn(state: GlobalState, plugin: CallButtonAction | undefined, channel?: Channel | null) {
    if (!plugin || !isCallsEnabled(state)) {
        return false;
    }
    const target = channel ?? NEW_DM;
    if (plugin.isCallsAvailable) {
        return plugin.isCallsAvailable(state, target);
    }

    // TODO(MM-73083): remove this fallback once every supported Calls version passes isCallsAvailable.
    return !callsChannelExplicitlyDisabled(state, target.id) && (target.type === General.DM_CHANNEL || areGroupCallsAllowed(state));
}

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
    const callButtons = useSelector(getCallButtonPluginComponents);
    const callGroups = useMemo(() => getPluginProvidedCallGroups(callButtons), [callButtons]);

    // Where Mattermost Calls can't run, it adds no rows, and only the other calling plugins show.
    const callsCanRun = useSelector((state: GlobalState) => canMattermostCallsRunIn(state, callGroups.mattermostCallsPlugin, channel));
    const mattermostCallsPlugin = callsCanRun ? callGroups.mattermostCallsPlugin : undefined;

    // A plugin that registered only a button starts its call from that button in the channel being viewed, so it can't
    // call the DM's other person from their profile popover.
    const callsGoToDM = Boolean(getDMChannel);
    const otherPlugins = useMemo(() => (callsGoToDM ? callGroups.otherPlugins.filter((plugin) => plugin.startCallAction) : callGroups.otherPlugins), [callsGoToDM, callGroups]);

    // Why a call can't be started here: an archived channel or a deactivated user. It's read with the call button and
    // leaves out Start call and phone calls. Join call is still offered with a deactivated user, but not in an archived
    // channel, where the server refuses it. An archived channel comes before a deactivated user, since archiving rules
    // out every call in the channel.
    const dmUserDeactivated = useSelector((state: GlobalState) => Boolean(dmUserId && getUser(state, dmUserId)?.delete_at));
    let startUnavailableReason: string | undefined;
    if (channel?.delete_at) {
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
    const callStatus = useCallStatus(mattermostCallsPlugin, channel?.id);
    const connecting = callStatus === 'starting' || callStatus === 'joining';
    const canJoin = callStatus === 'joinable' && !channel?.delete_at;

    // Connecting counts as in the call for every row, so Start and Join can't be clicked again meanwhile.
    const inCall = connecting || callStatus === 'connected';

    // Start call and phone calls are offered only with no call in the channel: not while connecting, in the call, or
    // while there is one to join, even one that can't be joined.
    const canStartNewCall = canStartCall && callStatus === 'idle';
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

    const pluginItems = useMemo(() => getOtherPluginItems(menuId, otherPlugins, handleStartCall), [menuId, otherPlugins, handleStartCall]);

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
        inCall: callStatus === 'connected',
        onStartCall: canStartNewCall ? handleMattermostCall : undefined,
        onJoinCall: canJoin ? handleMattermostCall : undefined,
        onPhoneCall: handlePhoneCall,

        // A link isn't offered where a call can't be started, such as an archived channel: it couldn't be used.
        onCopyCallLink: getCallLink && !startUnavailableReason ? handleCopyCallLink : undefined,
        onOpenCallSettings: openCallSettings ? handleOpenCallSettings : undefined,
    }), [
        phones,
        pluginItems,
        callStatus,
        canStartNewCall,
        canJoin,
        handleMattermostCall,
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

    // The plugin says whether it is starting or joining, however the call was entered: this menu, the call post, the
    // channel banner, or a slash command.
    let label: string;
    switch (callStatus) {
    case 'joining':
        label = formatMessage({
            id: 'call_menu.joining_call',
            defaultMessage: 'Joining call…',
            description: 'Call button label and tooltip, shown with a spinner, while the user is joining a Mattermost call that has not connected yet.',
        });
        break;
    case 'starting':
        label = formatMessage({
            id: 'call_menu.starting_call',
            defaultMessage: 'Starting call…',
            description: 'Call button label and tooltip, shown with a spinner, while a Mattermost call is being started and has not connected yet.',
        });
        break;
    case 'connected':
        label = formatMessage({
            id: 'call_menu.in_call',
            defaultMessage: 'In call',
            description: 'Label of the call button once the user has started or joined a Mattermost call, including while it still rings the other person.',
        });
        break;
    case 'joinable':
    case 'full':
        label = formatMessage({
            id: 'call_menu.join_call',
            defaultMessage: 'Join call',
            description: 'Label of the call button when a call is already going in the channel and this user has not joined it.',
        });
        break;
    default:
        label = formatMessage({
            id: 'call_menu.button',
            defaultMessage: 'Start call',
            description: 'Label of the channel header button that starts a Mattermost call, and the accessible name and tooltip of the profile popover button that opens the call menu.',
        });
    }

    // Why the button can't start or join a call, where it would otherwise: the reason a call can't be started, or, for
    // a call to join, that it is full.
    let unavailableReason: string | undefined;
    if (mattermostCallsPlugin && !inCall && !canJoin) {
        unavailableReason = startUnavailableReason;
        if (!unavailableReason && callStatus === 'full') {
            unavailableReason = formatMessage({
                id: 'call_menu.unavailable.call_full',
                defaultMessage: 'This call is full.',
                description: 'Why a call going in the channel cannot be joined: it already has as many participants as the server allows. Read by screen readers with the call button, and shown as its tooltip.',
            });
        }
    }

    // The split button's left half starts Mattermost Calls' call, so without it there is only the icon button.
    // TODO(compass-design#454): once compass-ui includes #456, the header (isSplitButton) uses the split button even
    // without Mattermost Calls: its left half aria-disabled with a reason tooltip, its chevron opening the other
    // plugins' menu. The profile popover keeps the icon button.
    const CallMenuVariant = props.isSplitButton && mattermostCallsPlugin ? CallMenuWithSplitButton : CallMenuWithIconButton;

    return (
        <span
            ref={setToastAnchor}
            className='CallMenu'
        >
            <CallMenuVariant
                menuId={menuId}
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
