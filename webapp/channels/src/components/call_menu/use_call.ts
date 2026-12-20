// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import type {Channel} from '@mattermost/types/channels';

import {getUser} from 'mattermost-redux/selectors/entities/users';

import {canMattermostCallsRunIn, getCallStatus, getMattermostCallsRegisteredCallButtonAction, isCallsEnabled} from 'selectors/calls';

import type {GlobalState} from 'types/store';

/**
 * useCall works out Mattermost Calls' call in a channel or DM: whether Calls can run there, the call's state,
 * the label of the control that starts or joins it, and why that control can't be used, if it can't. The call menu's
 * button and the mobile channel menu's row both show it.
 */
export default function useCall(channel?: Channel | null, dmUserId?: string) {
    const {formatMessage} = useIntl();

    // Where Mattermost Calls, v1 or v2, can't run, it has no call to offer.
    const registeredMattermostCalls = useSelector(getMattermostCallsRegisteredCallButtonAction);
    const callsCanRun = useSelector((state: GlobalState) => canMattermostCallsRunIn(state, channel));
    const plugin = callsCanRun ? registeredMattermostCalls : undefined;
    const callsInstalled = useSelector((state: GlobalState) => isCallsEnabled(state));

    // Why a call can't be started here: an archived channel or a deactivated user. It leaves out Start call and phone
    // calls. Join call is still offered with a deactivated user, but not in an archived channel, where the server
    // refuses it. An archived channel comes before a deactivated user, since archiving rules out every call in the
    // channel.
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

    const canStartCall = Boolean(plugin?.startCallAction && !startUnavailableReason);
    const callStatus = useSelector((state: GlobalState) => getCallStatus(state, plugin, channel?.id));
    const connecting = callStatus === 'starting' || callStatus === 'joining';
    const canJoin = callStatus === 'joinable' && !channel?.delete_at;

    // Connecting counts as in the call, so the control gives no reason a call can't be started or joined meanwhile.
    const inCall = connecting || callStatus === 'connected';

    // Start call and phone calls are offered only with no call in the channel: not while connecting, in the call, or
    // while there is one to join, even one that can't be joined.
    const canStartNewCall = canStartCall && callStatus === 'idle';

    // The plugin says whether it is starting or joining, however the call was entered: a call menu, the call post, the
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
            description: 'Accessible name and tooltip of the call button, in the channel header and profile popover, that starts a Mattermost call.',
        });
    }

    // Why the control can't start or join a call, where it would otherwise: the reason a call can't be started, or, for
    // a call to join, that it is full. Without Mattermost Calls, there is no call of its own, and only other plugins
    // can be used: either Calls isn't on the server, or it is but can't run in this channel.
    let unavailableReason: string | undefined;
    if (!plugin) {
        if (startUnavailableReason) {
            unavailableReason = startUnavailableReason;
        } else if (callsInstalled) {
            unavailableReason = formatMessage({
                id: 'call_menu.unavailable.no_mattermost_calls',
                defaultMessage: 'Mattermost calls are not available here.',
                description: 'Why the call button cannot start a call: Mattermost Calls is on the server but cannot be used in this channel, such as when it is turned off for the channel, so only other calling plugins, such as Zoom, can be used from the menu beside it. Read by screen readers with the call button, and shown as its tooltip.',
            });
        } else {
            unavailableReason = formatMessage({
                id: 'call_menu.unavailable.calls_not_installed',
                defaultMessage: 'Mattermost Calls is not installed.',
                description: 'Why the call button cannot start a call: the Mattermost Calls plugin is not installed or enabled on the server, so only other calling plugins, such as Zoom, can be used from the menu beside it. Read by screen readers with the call button, and shown as its tooltip.',
            });
        }
    } else if (!inCall && !canJoin) {
        unavailableReason = startUnavailableReason;
        if (!unavailableReason && callStatus === 'full') {
            unavailableReason = formatMessage({
                id: 'call_menu.unavailable.call_full',
                defaultMessage: 'This call is full.',
                description: 'Why a call going in the channel cannot be joined: it already has as many participants as the server allows. Read by screen readers with the call button, and shown as its tooltip.',
            });
        }
    }

    return {
        plugin,
        callStatus,
        connecting,
        canJoin,
        canStartNewCall,
        startUnavailableReason,
        unavailableReason,
        label,
    };
}
