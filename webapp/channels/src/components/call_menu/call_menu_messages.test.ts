// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {callMenuMessages, getCallButtonMessage} from './call_menu_messages';

describe('getCallButtonMessage', () => {
    test.each([
        ['starting a call', 'start', false, false, callMenuMessages.startingCall],
        ['joining a call', 'join', false, true, callMenuMessages.joiningCall],
        ['connecting while already counted in the call', 'start', true, false, callMenuMessages.startingCall],
        ['in a call', undefined, true, false, callMenuMessages.inCall],
        ['in a call that could also be joined', undefined, true, true, callMenuMessages.inCall],
        ['a call to join', undefined, false, true, callMenuMessages.joinCall],
        ['no call', undefined, false, false, callMenuMessages.startCall],
    ] as const)('names the button for %s', (_label, connecting, inCall, canJoin, expected) => {
        expect(getCallButtonMessage(connecting, inCall, canJoin)).toBe(expected);
    });
});
