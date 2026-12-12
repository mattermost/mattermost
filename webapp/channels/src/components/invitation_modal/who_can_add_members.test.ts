// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Role} from '@mattermost/types/roles';
import type {Team} from '@mattermost/types/teams';

import {Permissions} from 'mattermost-redux/constants';

import {whoCanAddMembers} from './who_can_add_members';

describe('whoCanAddMembers', () => {
    const team = {scheme_id: ''} as Team;
    const role = (permissions: string[]) => ({permissions} as Role);

    const cases: Array<[string, Team | null, Role | null, string]> = [
        ['team admins when the default team admin role can add members', team, role([Permissions.ADD_USER_TO_TEAM]), 'teamAdmins'],
        ['system admins when that role no longer includes the permission', team, role(['invite_guest']), 'systemAdmins'],
        ['admins when the team uses an override scheme', {scheme_id: 'scheme'} as Team, role([Permissions.ADD_USER_TO_TEAM]), 'admins'],
        ['admins when the team admin role has not loaded', team, null, 'admins'],
        ['admins when there is no team', null, role([Permissions.ADD_USER_TO_TEAM]), 'admins'],
    ];

    test.each(cases)('%s', (_name, nextTeam, nextRole, expected) => {
        expect(whoCanAddMembers(nextTeam, nextRole)).toBe(expected);
    });
});
