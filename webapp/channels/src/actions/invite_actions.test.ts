// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {Channel} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import {Permissions} from 'mattermost-redux/constants';

import {sendMembersInvites, sendGuestsInvites} from 'actions/invite_actions';

import mockStore from 'tests/test_store';
import {ConsolePages} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

jest.mock('actions/team_actions', () => ({
    addUsersToTeam: () => ({
        // since we are using addUsersToTeamGracefully, this call will always succeed
        type: 'MOCK_RECEIVED_ME',
    }),
}));

jest.mock('mattermost-redux/actions/channels', () => ({
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    joinChannel: (_userId: string, _teamId: string, channelId: string, _channelName: string) => {
        if (channelId === 'correct') {
            return {type: 'MOCK_RECEIVED_ME'};
        }
        if (channelId === 'correct2') {
            return {type: 'MOCK_RECEIVED_ME'};
        }
        throw new Error('ERROR');
    },
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    getChannelMembersByIds: (channelId: string, userIds: string[]) => {
        return {type: 'MOCK_RECEIVED_CHANNEL_MEMBERS'};
    },
}));

const mockSendEmailInvitesCalls: Array<{team: string; emails: string[]; profiles?: unknown}> = [];

jest.mock('mattermost-redux/actions/teams', () => ({
    getTeamMembersByIds: () => ({type: 'MOCK_RECEIVED_ME'}),
    sendEmailInvitesToTeamGracefully: (team: string, emails: string[], profiles?: unknown) => {
        mockSendEmailInvitesCalls.push({team, emails, profiles});
        if (team === 'incorrect-default-smtp') {
            return {
                type: 'MOCK_RECEIVED_ME',
                data: emails.map((email) => ({
                    email,
                    error: {
                        message: '(From server) SMTP is not configured in System Console.',
                        id: 'api.team.invite_members.unable_to_send_email_with_defaults.app_error',
                    },
                })),
            };
        } else if (emails.length > 21) {
            // Poor attempt to mock rate limiting.
            return {type: 'MOCK_RECEIVED_ME', data: emails.map((email) => ({email, error: {message: '(From server) Invite emails rate limit exceeded.'}}))};
        } else if (team === 'error') {
            return {type: 'MOCK_RECEIVED_ME', data: emails.map((email) => ({email, error: {message: '(From server) Unable to add the user to the team.'}}))};
        }

        // team === 'correct' i.e no error
        return {type: 'MOCK_RECEIVED_ME', data: emails.map((email) => ({email, error: undefined}))};
    },
    // eslint-disable-next-line @typescript-eslint/no-unused-vars
    sendEmailGuestInvitesToChannelsGracefully: (teamId: string, _channelIds: string[], emails: string[], _message: string, _guestMagicLink = false) => {
        if (teamId === 'incorrect-default-smtp') {
            return {
                type: 'MOCK_RECEIVED_ME',
                data: emails.map((email) => ({
                    email,
                    error: {
                        message: '(From server) SMTP is not configured in System Console.',
                        id: 'api.team.invite_members.unable_to_send_email_with_defaults.app_error',
                    },
                })),
            };
        } else if (emails.length > 21) {
            // Poor attempt to mock rate limiting.
            return {type: 'MOCK_RECEIVED_ME', data: emails.map((email) => ({email, error: {message: '(From server) Invite emails rate limit exceeded.'}}))};
        } else if (teamId === 'error') {
            return {
                type: 'MOCK_RECEIVED_ME',
                data: emails.map((email) => ({email, error: {message: '(From server) Unable to add the guest to the channels.'}})),
            };
        }

        // teamId === 'correct' i.e no error
        return {type: 'MOCK_RECEIVED_ME', data: emails.map((email) => ({email, error: undefined}))};
    },
}));

describe('actions/invite_actions', () => {
    const store = mockStore({
        entities: {
            general: {
                config: {
                    DefaultClientLocale: 'en',
                },
            },
            teams: {
                teams: {
                    correct: {id: 'correct'},
                    error: {id: 'error'},
                },
                membersInTeam: {
                    correct: {
                        user1: TestHelper.getTeamMembershipMock({user_id: 'user1', team_id: 'correct'}),
                        user2: TestHelper.getTeamMembershipMock({user_id: 'user2', team_id: 'correct'}),
                        guest1: TestHelper.getTeamMembershipMock({user_id: 'guest1', team_id: 'correct'}),
                        guest2: TestHelper.getTeamMembershipMock({user_id: 'guest2', team_id: 'correct'}),
                        guest3: TestHelper.getTeamMembershipMock({user_id: 'guest3', team_id: 'correct'}),
                    },
                    error: {
                        user1: TestHelper.getTeamMembershipMock({user_id: 'user1', team_id: 'error'}),
                        user2: TestHelper.getTeamMembershipMock({user_id: 'user2', team_id: 'error'}),
                        guest1: TestHelper.getTeamMembershipMock({user_id: 'guest1', team_id: 'error'}),
                        guest2: TestHelper.getTeamMembershipMock({user_id: 'guest2', team_id: 'error'}),
                        guest3: TestHelper.getTeamMembershipMock({user_id: 'guest3', team_id: 'error'}),
                    },
                },
                myMembers: {},
            },
            channels: {
                myMembers: {},
                channels: {},
                membersInChannel: {
                    correct: {
                        guest2: TestHelper.getChannelMembershipMock({user_id: 'guest2', channel_id: 'correct'}),
                        guest3: TestHelper.getChannelMembershipMock({user_id: 'guest3', channel_id: 'correct'}),
                    },
                    correct2: {
                        guest2: TestHelper.getChannelMembershipMock({user_id: 'guest2', channel_id: 'correct2'}),
                    },
                    error: {
                        guest2: TestHelper.getChannelMembershipMock({user_id: 'guest2', channel_id: 'error'}),
                        guest3: TestHelper.getChannelMembershipMock({user_id: 'guest3', channel_id: 'error'}),
                    },
                },
            },
            users: {
                currentUserId: 'user1',
                profiles: {
                    user1: {
                        roles: 'system_admin',
                    },
                },
            },
            roles: {
                roles: {
                    system_admin: {permissions: [Permissions.ADD_USER_TO_TEAM, Permissions.INVITE_GUEST]},
                },
            },
        },
    });

    const guestOnlyInviterStore = mockStore({
        entities: {
            general: {
                config: {
                    DefaultClientLocale: 'en',
                },
            },
            teams: {
                teams: {
                    correct: {id: 'correct'},
                },
                membersInTeam: {},
                myMembers: {
                    correct: TestHelper.getTeamMembershipMock({user_id: 'inviter', team_id: 'correct', roles: 'team_user'}),
                },
            },
            channels: {
                myMembers: {},
                channels: {},
                membersInChannel: {},
            },
            users: {
                currentUserId: 'inviter',
                profiles: {
                    inviter: {
                        roles: 'system_user',
                    },
                },
            },
            roles: {
                roles: {
                    system_user: {permissions: []},
                    team_user: {permissions: [Permissions.INVITE_GUEST]},
                },
            },
        },
    });

    // Grants add_user_to_team through a team role rather than a system role, so
    // haveITeamPermission cannot resolve it without the team id.
    const teamScopedInviterStore = mockStore({
        entities: {
            general: {
                config: {
                    DefaultClientLocale: 'en',
                },
            },
            teams: {
                teams: {
                    correct: {id: 'correct'},
                },
                membersInTeam: {},
                myMembers: {
                    correct: TestHelper.getTeamMembershipMock({user_id: 'inviter', team_id: 'correct', roles: 'team_user team_admin'}),
                },
            },
            channels: {
                myMembers: {},
                channels: {},
                membersInChannel: {},
            },
            users: {
                currentUserId: 'inviter',
                profiles: {
                    inviter: {
                        roles: 'system_user',
                    },
                },
            },
            roles: {
                roles: {
                    system_user: {permissions: []},
                    team_user: {permissions: [Permissions.INVITE_GUEST]},
                    team_admin: {permissions: [Permissions.ADD_USER_TO_TEAM]},
                },
            },
        },
    });

    describe('sendMembersInvites', () => {
        it('should generate and empty list if nothing is passed', async () => {
            const response = await store.dispatch(sendMembersInvites('correct', [], []));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [],
                },
            });
        });

        it('should generate list of success for emails', async () => {
            const emails = ['email-one@email-one.com', 'email-two@email-two.com', 'email-three@email-three.com'];
            const response = await store.dispatch(sendMembersInvites('correct', [], emails));
            expect(response).toEqual({
                data: {
                    notSent: [],
                    sent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: {
                                id: 'invite.members.invite-sent',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                        {
                            email: 'email-two@email-two.com',
                            reason: {
                                id: 'invite.members.invite-sent',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                        {
                            email: 'email-three@email-three.com',
                            reason: {
                                id: 'invite.members.invite-sent',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                    ],
                },
            });
        });

        it('should pass only the filled-in profiles of invited emails to the invite request', async () => {
            mockSendEmailInvitesCalls.length = 0;
            const emails = ['email-one@email-one.com', 'email-two@email-two.com'];
            const profiles = {
                'email-one@email-one.com': {
                    email: 'email-one@email-one.com',
                    username: 'email.one',
                    first_name: 'Email',
                    last_name: 'One',
                },
                'email-two@email-two.com': {
                    email: 'email-two@email-two.com',
                    username: '',
                    first_name: '',
                    last_name: '',
                },
                'not-invited@example.com': {
                    email: 'not-invited@example.com',
                    username: 'not.invited',
                    first_name: 'Not',
                    last_name: 'Invited',
                },
            };
            await store.dispatch(sendMembersInvites('correct', [], emails, profiles));
            expect(mockSendEmailInvitesCalls).toHaveLength(1);
            expect(mockSendEmailInvitesCalls[0].profiles).toEqual([
                {
                    email: 'email-one@email-one.com',
                    username: 'email.one',
                    first_name: 'Email',
                    last_name: 'One',
                },
            ]);
        });

        it('should pass no profiles when none are provided', async () => {
            mockSendEmailInvitesCalls.length = 0;
            await store.dispatch(sendMembersInvites('correct', [], ['email-one@email-one.com']));
            expect(mockSendEmailInvitesCalls).toHaveLength(1);
            expect(mockSendEmailInvitesCalls[0].profiles).toEqual([]);
        });

        it('should generate list of failures for emails on invite fails', async () => {
            const emails = ['email-one@email-one.com', 'email-two@email-two.com', 'email-three@email-three.com'];
            const response = await store.dispatch(sendMembersInvites('error', [], emails));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: '(From server) Unable to add the user to the team.',
                        },
                        {
                            email: 'email-two@email-two.com',
                            reason: '(From server) Unable to add the user to the team.',
                        },
                        {
                            email: 'email-three@email-three.com',
                            reason: '(From server) Unable to add the user to the team.',
                        },
                    ],
                },
            });
        });

        it('should generate list of failures and success for regular users and guests', async () => {
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'other-guest', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendMembersInvites('correct', users, []));
            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            reason: {
                                id: 'invite.members.added-to-team',
                                defaultMessage: 'This member has been added to the team.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                    ],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.already-member',
                                defaultMessage: 'This person is already a team member.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-guest',
                                defaultMessage: 'Contact your admin to make this guest a full member.',
                            },
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-guest',
                                defaultMessage: 'Contact your admin to make this guest a full member.',
                            },
                            user: {
                                id: 'other-guest',
                                roles: 'system_guest',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for problems adding a user', async () => {
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'other-guest', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendMembersInvites('error', users, []));
            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            reason: {
                                id: 'invite.members.added-to-team',
                                defaultMessage: 'This member has been added to the team.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                    ],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.already-member',
                                defaultMessage: 'This person is already a team member.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-guest',
                                defaultMessage: 'Contact your admin to make this guest a full member.',
                            },
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-guest',
                                defaultMessage: 'Contact your admin to make this guest a full member.',
                            },
                            user: {
                                id: 'other-guest',
                                roles: 'system_guest',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for rate limits', async () => {
            const emails = [];
            const expectedNotSent = [];
            for (let i = 0; i < 22; i++) {
                emails.push('email-' + i + '@example.com');
                expectedNotSent.push({
                    email: 'email-' + i + '@example.com',
                    reason: '(From server) Invite emails rate limit exceeded.',
                });
            }
            const response = await store.dispatch(sendMembersInvites('correct', [], emails));
            expect(response).toEqual({
                data: {
                    notSent: expectedNotSent,
                    sent: [],
                },
            });
        });

        it('should generate a failure for smtp config', async () => {
            const emails = ['email-one@email-one.com'];
            const response = await store.dispatch(sendMembersInvites('incorrect-default-smtp', [], emails));
            expect(response).toEqual({
                data: {
                    notSent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: {
                                id: 'admin.environment.smtp.smtpFailure',
                                defaultMessage: 'SMTP is not configured in System Console. Can be configured <a>here</a>.',
                            },
                            path: ConsolePages.SMTP,
                        },
                    ],
                    sent: [],
                },
            });
        });
    });

    describe('sendGuestsInvites', () => {
        it('should generate and empty list if nothing is passed', async () => {
            const response = await store.dispatch(sendGuestsInvites('correct', [], [], [], ''));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [],
                },
            });
        });

        it('should generate list of success for emails', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const emails = ['email-one@email-one.com', 'email-two@email-two.com', 'email-three@email-three.com'];
            const response = await store.dispatch(sendGuestsInvites('correct', channels, [], emails, 'message'));
            expect(response).toEqual({
                data: {
                    notSent: [],
                    sent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: {
                                id: 'invite.guests.added-to-channel',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                        {
                            email: 'email-two@email-two.com',
                            reason: {
                                id: 'invite.guests.added-to-channel',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                        {
                            email: 'email-three@email-three.com',
                            reason: {
                                id: 'invite.guests.added-to-channel',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate list of failures for emails on invite fails', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const emails = ['email-one@email-one.com', 'email-two@email-two.com', 'email-three@email-three.com'];
            const response = await store.dispatch(sendGuestsInvites('error', channels, [], emails, 'message'));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: '(From server) Unable to add the guest to the channels.',
                        },
                        {
                            email: 'email-two@email-two.com',
                            reason: '(From server) Unable to add the guest to the channels.',
                        },
                        {
                            email: 'email-three@email-three.com',
                            reason: '(From server) Unable to add the guest to the channels.',
                        },
                    ],
                },
            });
        });

        it('should generate list of failures and success for regular users and guests', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'other-guest', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendGuestsInvites('correct', channels, users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            reason: {
                                id: 'invite.guests.new-member',
                                defaultMessage: 'This guest has been added to the team and {count, plural, one {channel} other {channels}}.',
                                values: {count: channels.length},
                            },
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.guests.new-member',
                                defaultMessage: 'This guest has been added to the team and {count, plural, one {channel} other {channels}}.',
                                values: {count: channels.length},
                            },
                            user: {
                                id: 'other-guest',
                                roles: 'system_guest',
                            },
                        },
                    ],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure pointing to an administrator for regular users when the inviter cannot add members', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await guestOnlyInviterStore.dispatch(sendGuestsInvites('correct', channels, users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            reason: {
                                id: 'invite.guests.new-member',
                                defaultMessage: 'This guest has been added to the team and {count, plural, one {channel} other {channels}}.',
                                values: {count: channels.length},
                            },
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                        },
                    ],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest-no-permission',
                                defaultMessage:
                                    'This person is already a member of the workspace and cannot be invited as a guest. Please contact your system administrator to invite them as a member.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest-no-permission',
                                defaultMessage:
                                    'This person is already a member of the workspace and cannot be invited as a guest. Please contact your system administrator to invite them as a member.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                    ],
                },
            });
        });

        it('should keep the invite-as-member advice when the inviter may add members to the team', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const users = [{id: 'user1', roles: 'system_user'}] as UserProfile[];
            const response = await teamScopedInviterStore.dispatch(sendGuestsInvites('correct', channels, users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure pointing to an administrator when the inviter has no membership in the invited team', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const users = [{id: 'user1', roles: 'system_user'}] as UserProfile[];
            const response = await teamScopedInviterStore.dispatch(sendGuestsInvites('other-team', channels, users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest-no-permission',
                                defaultMessage:
                                    'This person is already a member of the workspace and cannot be invited as a guest. Please contact your system administrator to invite them as a member.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for users that are part of all or some of the channels', async () => {
            const users = [
                {id: 'guest2', roles: 'system_guest'},
                {id: 'guest3', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendGuestsInvites('correct', [{id: 'correct'}, {id: 'correct2'}] as Channel[], users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.guests.already-all-channels-member',
                                defaultMessage: 'This person is already a member of all the channels.',
                            },
                            user: {
                                id: 'guest2',
                                roles: 'system_guest',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.guests.already-some-channels-member',
                                defaultMessage: 'This person is already a member of some of the channels.',
                            },
                            user: {
                                id: 'guest3',
                                roles: 'system_guest',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for problems adding a user to team', async () => {
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'other-guest', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendGuestsInvites('error', [{id: 'correct'}] as Channel[], users, [], 'message'));

            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                            reason: {
                                id: 'invite.guests.new-member',
                                defaultMessage: 'This guest has been added to the team and {count, plural, one {channel} other {channels}}.',
                                values: {
                                    count: 1,
                                },
                            },
                        },
                        {
                            user: {
                                id: 'other-guest',
                                roles: 'system_guest',
                            },
                            reason: {
                                id: 'invite.guests.new-member',
                                defaultMessage: 'This guest has been added to the team and {count, plural, one {channel} other {channels}}.',
                                values: {
                                    count: 1,
                                },
                            },
                        },
                    ],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for problems adding a user to channels', async () => {
            const users = [
                {id: 'user1', roles: 'system_user'},
                {id: 'guest1', roles: 'system_guest'},
                {id: 'other-user', roles: 'system_user'},
                {id: 'other-guest', roles: 'system_guest'},
            ] as UserProfile[];
            const response = await store.dispatch(sendGuestsInvites('correct', [{id: 'error'}] as Channel[], users, [], 'message'));
            expect(response).toEqual({
                data: {
                    sent: [],
                    notSent: [
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'user1',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.guests.unable-to-add-the-user-to-the-channels',
                                defaultMessage: 'Unable to add the guest to the channels.',
                            },
                            user: {
                                id: 'guest1',
                                roles: 'system_guest',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.members.user-is-not-guest',
                                defaultMessage: 'This person is already a member of the workspace. Invite them as a member instead of a guest.',
                            },
                            user: {
                                id: 'other-user',
                                roles: 'system_user',
                            },
                        },
                        {
                            reason: {
                                id: 'invite.guests.unable-to-add-the-user-to-the-channels',
                                defaultMessage: 'Unable to add the guest to the channels.',
                            },
                            user: {
                                id: 'other-guest',
                                roles: 'system_guest',
                            },
                        },
                    ],
                },
            });
        });

        it('should generate a failure for rate limits', async () => {
            const emails = [];
            const expectedNotSent = [];
            for (let i = 0; i < 22; i++) {
                emails.push('email-' + i + '@example.com');
                expectedNotSent.push({
                    email: 'email-' + i + '@example.com',
                    reason: '(From server) Invite emails rate limit exceeded.',
                });
            }

            const response = await store.dispatch(sendGuestsInvites('correct', [{id: 'correct'}] as Channel[], [], emails, 'message'));
            expect(response).toEqual({
                data: {
                    notSent: expectedNotSent,
                    sent: [],
                },
            });
        });

        it('should generate a failure for smtp config', async () => {
            const emails = ['email-one@email-one.com'];
            const response = await store.dispatch(sendGuestsInvites('incorrect-default-smtp', [{id: 'error'}] as Channel[], [], emails, 'message'));
            expect(response).toEqual({
                data: {
                    notSent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: {
                                id: 'admin.environment.smtp.smtpFailure',
                                defaultMessage: 'SMTP is not configured in System Console. Can be configured <a>here</a>.',
                            },
                            path: ConsolePages.SMTP,
                        },
                    ],
                    sent: [],
                },
            });
        });

        it('should accept guestMagicLink parameter', async () => {
            const channels = [{id: 'correct'}] as Channel[];
            const emails = ['email-one@email-one.com'];
            const response = await store.dispatch(sendGuestsInvites('correct', channels, [], emails, 'message', true));
            expect(response).toEqual({
                data: {
                    sent: [
                        {
                            email: 'email-one@email-one.com',
                            reason: {
                                id: 'invite.guests.added-to-channel',
                                defaultMessage: 'An invitation email has been sent.',
                            },
                        },
                    ],
                    notSent: [],
                },
            });
        });
    });
});
