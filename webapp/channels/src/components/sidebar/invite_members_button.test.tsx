// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as teams from 'mattermost-redux/selectors/entities/teams';

import InviteMembersButton from 'components/sidebar/invite_members_button';

import {renderWithContext, screen} from 'tests/react_testing_utils';

describe('components/sidebar/invite_members_button', () => {
    // required state to mount using the provider
    const state = {
        entities: {
            teams: {
                teams: {
                    team_id: {id: 'team_id', delete_at: 0},
                    team_id2: {id: 'team_id2', delete_at: 0},
                },
                myMembers: {
                    team_id: {team_id: 'team_id', roles: 'team_role'},
                    team_id2: {team_id: 'team_id2', roles: 'team_role2'},
                },
            },
            users: {
                currentUserId: 'user_id',
                profiles: {
                    user_id: {
                        id: 'user_id',
                        roles: 'system_role',
                    },
                },
                stats: {
                    total_users_count: 10,
                },
            },
            roles: {
                roles: {
                    system_role: {permissions: ['test_system_permission', 'add_user_to_team', 'invite_guest']},
                    team_role: {permissions: ['test_team_no_permission']},
                },
            },
        },
    };

    const props = {};

    jest.spyOn(teams, 'getCurrentTeamId').mockReturnValue('team_id2sss');

    test('should return nothing when user does not have permissions', () => {
        const guestUser = {
            currentUserId: 'guest_user_id',
            profiles: {
                user_id: {
                    id: 'guest_user_id',
                    roles: 'team_role',
                },
            },
        };
        const noPermissionsState = {...state, entities: {...state.entities, users: guestUser}};

        const {container} = renderWithContext(
            <InviteMembersButton {...props}/>,
            noPermissionsState,
        );
        expect(container.querySelector('i')).toBeNull();
    });

    test('says Invite Guests when that is the only invite permission', () => {
        jest.spyOn(teams, 'getCurrentTeamId').mockReturnValue('team_id');
        const guestOnlyState = {
            ...state,
            entities: {
                ...state.entities,
                general: {
                    config: {
                        EnableGuestAccounts: 'true',
                        BuildEnterpriseReady: 'true',
                    },
                },
                teams: {
                    ...state.entities.teams,
                    currentTeamId: 'team_id',
                },
                roles: {
                    roles: {
                        system_role: {permissions: []},
                        team_role: {permissions: ['invite_guest']},
                    },
                },
            },
        };

        renderWithContext(
            <InviteMembersButton {...props}/>,
            guestOnlyState,
        );
        expect(screen.getByText('Invite Guests')).toBeInTheDocument();
        jest.spyOn(teams, 'getCurrentTeamId').mockReturnValue('team_id2sss');
    });
});
