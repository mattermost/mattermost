// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Team} from '@mattermost/types/teams';

import {Permissions} from 'mattermost-redux/constants';

import {renderWithContext} from 'tests/react_testing_utils';

import {channelInvitePermissions} from './index';

describe('channelInvitePermissions', () => {
    const state = {
        entities: {
            general: {
                config: {
                    EnableGuestAccounts: 'true',
                },
                license: {
                    IsLicensed: 'true',
                },
            },
            users: {
                currentUserId: 'user_id',
                profiles: {
                    user_id: {id: 'user_id', roles: 'system_user'},
                },
            },
            teams: {
                currentTeamId: 'current-team',
                myMembers: {
                    'current-team': {roles: 'team_user'},
                    'channel-team': {roles: 'channel_team_admin'},
                },
            },
            roles: {
                roles: {
                    system_user: {permissions: []},
                    team_user: {permissions: []},
                    channel_team_admin: {permissions: [Permissions.ADD_USER_TO_TEAM, Permissions.INVITE_GUEST]},
                },
            },
        },
    };

    function permissionsFor(team: Partial<Team>) {
        const {store} = renderWithContext(React.createElement('div'), state);
        return channelInvitePermissions(store.getState(), team as Team);
    }

    test('uses the team the channel belongs to', () => {
        expect(permissionsFor({id: 'channel-team'})).toEqual({
            canAddUsers: true,
            canInviteGuests: true,
        });
        expect(permissionsFor({id: 'current-team'})).toEqual({
            canAddUsers: false,
            canInviteGuests: false,
        });
    });

    test('does not invite guests on a group-constrained team', () => {
        expect(permissionsFor({id: 'channel-team', group_constrained: true})).toEqual({
            canAddUsers: true,
            canInviteGuests: false,
        });
    });
});
