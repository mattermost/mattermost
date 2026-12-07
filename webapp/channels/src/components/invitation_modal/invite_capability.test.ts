// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {inviteEntryMode} from './invite_capability';

describe('inviteEntryMode', () => {
    test.each([
        {canAddUsers: true, canInviteGuests: true, expected: 'people'},
        {canAddUsers: true, canInviteGuests: false, expected: 'people'},
        {canAddUsers: false, canInviteGuests: true, expected: 'guests'},
        {canAddUsers: false, canInviteGuests: false, expected: 'none'},
    ])('canAddUsers=$canAddUsers canInviteGuests=$canInviteGuests → $expected', ({canAddUsers, canInviteGuests, expected}) => {
        expect(inviteEntryMode(canAddUsers, canInviteGuests)).toBe(expected);
    });
});
