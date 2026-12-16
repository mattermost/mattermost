// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

// Set while Mattermost Calls is starting or joining a call here, and which of the two it is.
export type CallConnecting = 'start' | 'join';

export const callMenuMessages = defineMessages({
    startCall: {
        id: 'call_menu.button',
        defaultMessage: 'Start call',
        description: 'Label of the channel header button that starts a Mattermost call, and the accessible name and tooltip of the profile popover button that opens the call menu.',
    },
    callOptions: {
        id: 'call_menu.call_options',
        defaultMessage: 'Call options',
        description: 'Accessible name and tooltip of the chevron button, beside Start call in the channel header, that opens the menu of ways to call.',
    },
    inCall: {
        id: 'call_menu.in_call',
        defaultMessage: 'In call',
        description: 'Label for the call button or menu item once the user has started or joined a Mattermost call, including while it still rings the other person.',
    },
    joinCall: {
        id: 'call_menu.join_call',
        defaultMessage: 'Join call',
        description: 'Call button and menu item when a call is already going in the channel and this user has not joined it.',
    },
    startingCall: {
        id: 'call_menu.starting_call',
        defaultMessage: 'Starting call…',
        description: 'Call button label and tooltip, shown with a spinner, while a Mattermost call is being started and has not connected yet.',
    },
    joiningCall: {
        id: 'call_menu.joining_call',
        defaultMessage: 'Joining call…',
        description: 'Call button label and tooltip, shown with a spinner, while the user is joining a Mattermost call that has not connected yet.',
    },
});

// getCallButtonMessage names the call button for the call's state: connecting comes first, then in call, then a
// call to join, and otherwise Start call.
export function getCallButtonMessage(connecting: CallConnecting | undefined, inCall: boolean, canJoin: boolean): MessageDescriptor {
    if (connecting === 'start') {
        return callMenuMessages.startingCall;
    }
    if (connecting === 'join') {
        return callMenuMessages.joiningCall;
    }
    if (inCall) {
        return callMenuMessages.inCall;
    }
    if (canJoin) {
        return callMenuMessages.joinCall;
    }
    return callMenuMessages.startCall;
}
