// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel, ChannelMembership} from '@mattermost/types/channels';
import type {UserProfile} from '@mattermost/types/users';

import type {ActionResult} from 'mattermost-redux/types/actions';

import ChannelMembersDropdown from 'components/channel_members_dropdown/channel_members_dropdown';

import {mockDispatch} from 'packages/mattermost-redux/test/test_store';
import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

jest.mock('react-redux', () => ({
    ...jest.requireActual('react-redux') as typeof import('react-redux'),
    useDispatch: () => mockDispatch,
}));

describe('components/channel_members_dropdown', () => {
    const user = {
        id: 'user-1',
        username: 'member-user',
        roles: 'system_user',
    } as UserProfile;

    const channel = {
        create_at: 1508265709607,
        creator_id: 'zaktnt8bpbgu8mb6ez9k64r7sa',
        delete_at: 0,
        display_name: 'testing',
        header: 'test',
        id: 'owsyt8n43jfxjpzh9np93mx1wa',
        last_post_at: 1508265709635,
        name: 'testing',
        purpose: 'test',
        team_id: 'eatxocwc3bg9ffo9xyybnj4omr',
        type: 'O',
        update_at: 1508265709607,
    } as Channel;

    const channelMember = {
        roles: 'channel_user',
        scheme_user: true,
        scheme_admin: false,
        scheme_restriction: '',
    } as ChannelMembership;

    const baseProps = {
        channel,
        user,
        channelMember,
        currentUserId: 'current-user-id',
        canChangeMemberRoles: false,
        canRemoveMember: true,
        actions: {
            removeChannelMember: jest.fn().mockImplementation(() => {
                const error = {
                    message: 'Failed',
                };

                return Promise.resolve({error});
            }),
            getChannelStats: jest.fn(),
            updateChannelMemberSchemeRoles: jest.fn(),
            getChannelMember: jest.fn(),
            openModal: jest.fn(),
        },
    };

    const openMenu = async (name: RegExp = /^Role of /) => {
        await userEvent.click(screen.getByRole('button', {name}));
    };

    const optionRoles = () => screen.getAllByRole('menuitemradio').map((option) => option.getAttribute('data-testid')?.replace('channelRoleOption-', ''));

    describe('removing a member', () => {
        const renderWith = (overrides: Partial<React.ComponentProps<typeof ChannelMembersDropdown>> = {}) => {
            const props = {...baseProps, canChangeMemberRoles: true, ...overrides};
            renderWithContext(<ChannelMembersDropdown {...props}/>);
            return props;
        };

        test('If a removal is in progress do not execute another removal', async () => {
            let resolveRemoval: (result: ActionResult) => void = () => {};
            const removeMock = jest.fn().mockImplementation(() => new Promise<ActionResult>((resolve) => {
                resolveRemoval = resolve;
            }));

            renderWith({actions: {...baseProps.actions, removeChannelMember: removeMock}});

            await openMenu();
            await userEvent.click(screen.getByTestId('removeFromChannel'));
            await userEvent.click(screen.getByTestId('removeFromChannel'));
            expect(removeMock).toHaveBeenCalledTimes(1);

            resolveRemoval({data: true});
            await waitFor(() => {
                expect(baseProps.actions.getChannelStats).toHaveBeenCalledWith(channel.id);
            });
        });

        test('should fail to remove channel member and keep the menu open with the error', async () => {
            const removeMock = jest.fn().mockResolvedValue({error: {message: 'Failed'}});
            renderWith({actions: {...baseProps.actions, removeChannelMember: removeMock}});

            await openMenu();
            await userEvent.click(screen.getByTestId('removeFromChannel'));

            expect(await screen.findByRole('alert')).toHaveTextContent('Failed');
            expect(removeMock).toHaveBeenCalledTimes(1);
            expect(screen.getByRole('menu')).toBeInTheDocument();
        });

        test('should remove the channel member', async () => {
            const removeMock = jest.fn().mockResolvedValue({data: true});
            renderWith({actions: {...baseProps.actions, removeChannelMember: removeMock}});

            await openMenu();
            expect(screen.getByRole('menuitem', {name: 'Remove from channel'})).toBeInTheDocument();
            await userEvent.click(screen.getByTestId('removeFromChannel'));

            await waitFor(() => {
                expect(removeMock).toHaveBeenCalledWith(channel.id, 'user-1');
            });
        });

        test('should open a confirmation modal when current user tries to remove themselves from a channel', async () => {
            const removeMock = jest.fn();
            const props = renderWith({
                currentUserId: 'user-1',
                actions: {...baseProps.actions, removeChannelMember: removeMock},
            });

            await openMenu();
            expect(screen.getByRole('menuitem', {name: 'Leave channel'})).toBeInTheDocument();
            await userEvent.click(screen.getByTestId('leaveChannel'));

            expect(removeMock).not.toHaveBeenCalled();
            expect(props.actions.openModal).toHaveBeenCalledWith(
                expect.objectContaining({
                    modalId: ModalIdentifiers.LEAVE_PRIVATE_CHANNEL_MODAL,
                    dialogProps: expect.objectContaining({
                        channel: expect.objectContaining({id: props.channel.id}),
                    }),
                }));
        });

        test('does not offer removing a regular member of the default channel', () => {
            renderWith({
                canChangeMemberRoles: false,
                channel: {...channel, name: 'town-square'} as Channel,
            });

            expect(screen.queryByRole('button')).not.toBeInTheDocument();
        });

        test('does not offer removing a member of a group constrained channel', async () => {
            renderWith({channel: {...channel, group_constrained: true} as Channel});

            await openMenu();
            expect(screen.queryByTestId('removeFromChannel')).not.toBeInTheDocument();
        });

        test('renders nothing for a remote user', () => {
            renderWith({user: {...user, remote_id: 'remote'} as UserProfile});

            expect(screen.queryByRole('button')).not.toBeInTheDocument();
        });
    });

    describe('channel roles', () => {
        const guestUser = {id: 'user-1', username: 'guest-user', roles: 'system_guest'} as UserProfile;

        const regularMember = {
            roles: 'channel_user',
            scheme_user: true,
            scheme_admin: false,
            scheme_restriction: '' as const,
        } as ChannelMembership;
        const adminMember = {
            roles: 'channel_user channel_admin',
            scheme_user: true,
            scheme_admin: true,
            scheme_restriction: '' as const,
        } as ChannelMembership;
        const commenterMember = {
            roles: 'channel_commenter',
            scheme_user: true,
            scheme_admin: false,
            scheme_restriction: 'commenter' as const,
        } as ChannelMembership;
        const readOnlyMember = {
            roles: 'channel_read_only',
            scheme_user: true,
            scheme_admin: false,
            scheme_restriction: 'read_only' as const,
        } as ChannelMembership;
        const guestMember = {
            roles: 'channel_guest',
            scheme_user: false,
            scheme_admin: false,
            scheme_restriction: '' as const,
        } as ChannelMembership;
        const readOnlyGuestMember = {
            roles: 'channel_read_only',
            scheme_user: false,
            scheme_admin: false,
            scheme_restriction: 'read_only' as const,
        } as ChannelMembership;

        const withDefaults = (defaults: Partial<Channel>) => ({...channel, ...defaults}) as Channel;

        const renderDropdown = (overrides: Partial<React.ComponentProps<typeof ChannelMembersDropdown>> = {}) => {
            const updateChannelMemberSchemeRoles = jest.fn().mockResolvedValue({data: true});
            const props = {
                ...baseProps,
                channel: withDefaults({default_user_restriction: 'read_only', default_guest_restriction: 'read_only'}),
                channelMember: regularMember,
                canChangeMemberRoles: true,
                readOnlyMembersEnabled: true,
                ...overrides,
                actions: {
                    ...baseProps.actions,
                    updateChannelMemberSchemeRoles,
                    ...overrides.actions,
                },
            };
            const result = renderWithContext(<ChannelMembersDropdown {...props}/>);
            return {...result, props, actions: props.actions};
        };

        describe('trigger', () => {
            test.each([
                ['an admin', adminMember, 'Admin'],
                ['a member', regularMember, 'Poster'],
                ['a commenter', commenterMember, 'Commenter'],
                ['a read-only member', readOnlyMember, 'Read-only'],
            ])('shows the role of %s', (_, member, label) => {
                renderDropdown({channelMember: member});

                expect(screen.getByRole('button', {name: `Role of member-user: ${label}`})).toHaveTextContent(label);
            });

            test('shows Poster for a guest', () => {
                renderDropdown({user: guestUser, channelMember: guestMember});

                expect(screen.getByRole('button', {name: 'Role of guest-user: Poster'})).toBeInTheDocument();
            });

            test('detects a restricted member from the roles string', () => {
                renderDropdown({channelMember: {...readOnlyMember, scheme_restriction: undefined}});

                expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
            });
        });

        describe('option sets per channel default', () => {
            test('a default of Poster offers Admin and Poster and shows the restricted roles as unavailable', async () => {
                renderDropdown({channel: withDefaults({})});

                await openMenu();

                expect(optionRoles()).toEqual(['admin', 'member', 'commenter', 'read_only']);
                expect(screen.getByTestId('channelRoleOption-admin')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-member')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByText('Set new members to join as Commenter or Read-only first')).toBeInTheDocument();
                expect(screen.getByText('Set new members to join as Read-only first')).toBeInTheDocument();
            });

            test('a default of Commenter offers Commenter only', async () => {
                renderDropdown({channel: withDefaults({default_user_restriction: 'commenter'})});

                await openMenu();

                expect(optionRoles()).toEqual(['admin', 'member', 'commenter', 'read_only']);
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByText('Set new members to join as Read-only first')).toBeInTheDocument();
            });

            test.each([
                ['Poster', ''],
                ['Commenter', 'commenter'],
                ['Read-only', 'read_only'],
            ] as const)('a private channel offers a member Commenter and Read-only with a default of %s', async (_, defaultUserRestriction) => {
                renderDropdown({channel: withDefaults({type: 'P', default_user_restriction: defaultUserRestriction})});

                await openMenu();

                expect(optionRoles()).toEqual(['admin', 'member', 'commenter', 'read_only']);
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
                expect(screen.queryByText(/Set new members to join/)).not.toBeInTheDocument();
            });

            test('a default of Read-only offers both restricted roles', async () => {
                renderDropdown();

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByText('Reply in threads and react; can\'t start threads')).toBeInTheDocument();
                expect(screen.getByText('Read and follow threads; no posting or reacting')).toBeInTheDocument();
            });

            test.each([
                ['Poster', ''],
                ['Commenter', 'commenter'],
                ['Read-only', 'read_only'],
            ] as const)('a guest is offered Poster, Commenter and Read-only with a guest default of %s', async (_, defaultGuestRestriction) => {
                renderDropdown({
                    channel: withDefaults({default_user_restriction: '', default_guest_restriction: defaultGuestRestriction}),
                    user: guestUser,
                    channelMember: guestMember,
                });

                await openMenu();

                expect(optionRoles()).toEqual(['guest', 'commenter', 'read_only']);
                expect(screen.getByTestId('channelRoleOption-guest')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
                expect(screen.queryByText(/Set new guests to join/)).not.toBeInTheDocument();
                expect(screen.getByText('Post and react, guest restrictions apply')).toBeInTheDocument();
            });

            test('the member default decides the options for a member, not the guest default', async () => {
                renderDropdown({channel: withDefaults({default_user_restriction: '', default_guest_restriction: 'read_only'})});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
            });

            test('updates the available options when the channel default changes', async () => {
                const {rerender, props} = renderDropdown({channel: withDefaults({})});

                await openMenu();
                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');

                rerender(
                    <ChannelMembersDropdown
                        {...props}
                        channel={withDefaults({default_user_restriction: 'read_only'})}
                    />,
                );
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
            });

            test('shows only Admin and Poster when the feature flag is off', async () => {
                renderDropdown({readOnlyMembersEnabled: false});

                await openMenu();

                expect(optionRoles()).toEqual(['admin', 'member']);
            });

            test.each([
                ['DM', 'D'],
                ['GM', 'G'],
            ])('shows only Admin and Poster in a %s', async (_, type) => {
                renderDropdown({channel: {...withDefaults({default_user_restriction: 'read_only'}), type} as Channel});

                await openMenu();

                expect(optionRoles()).toEqual(['admin', 'member']);
            });

            test('does not offer Admin to a guest', async () => {
                renderDropdown({user: guestUser, channelMember: guestMember});

                await openMenu();

                expect(screen.queryByTestId('channelRoleOption-admin')).not.toBeInTheDocument();
                expect(optionRoles()).toEqual(['guest', 'commenter', 'read_only']);
            });
        });

        describe('current role', () => {
            test('is checked in the menu', async () => {
                renderDropdown({channelMember: commenterMember});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-checked', 'true');
                expect(screen.getByTestId('channelRoleOption-member')).toHaveAttribute('aria-checked', 'false');
            });

            test.each([
                ['a commenter', commenterMember],
                ['a read-only member', readOnlyMember],
            ])('stays shown and selected for %s even when the default no longer allows it and the flag is off', async (_, member) => {
                renderDropdown({channel: withDefaults({}), channelMember: member, readOnlyMembersEnabled: false});

                await openMenu();

                const role = member === commenterMember ? 'commenter' : 'read_only';
                expect(screen.getByTestId(`channelRoleOption-${role}`)).toHaveAttribute('aria-checked', 'true');
                expect(screen.getByTestId(`channelRoleOption-${role}`)).not.toHaveAttribute('aria-disabled');
            });

            test('can always be switched back to Member', async () => {
                const {actions} = renderDropdown({channel: withDefaults({}), channelMember: readOnlyMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-member'));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, false, '');
                });
            });

            test('choosing the current role does not call the API', async () => {
                const {actions} = renderDropdown({channelMember: readOnlyMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-read_only'));

                expect(actions.updateChannelMemberSchemeRoles).not.toHaveBeenCalled();
            });
        });

        describe('unavailable options', () => {
            test('are focusable by keyboard, announced as disabled and do not change the role', async () => {
                const {actions} = renderDropdown({channel: withDefaults({})});

                await openMenu();
                const commenter = screen.getByTestId('channelRoleOption-commenter');
                expect(screen.getByTestId('channelRoleOption-member')).toHaveFocus();
                await userEvent.keyboard('{ArrowDown}');

                expect(commenter).toHaveFocus();
                expect(commenter).toHaveAttribute('aria-disabled', 'true');

                await userEvent.keyboard('{Enter}');
                await userEvent.click(screen.getByTestId('channelRoleOption-read_only'));

                expect(actions.updateChannelMemberSchemeRoles).not.toHaveBeenCalled();
                expect(screen.getByRole('menu')).toBeInTheDocument();
            });
        });

        describe('changing the role', () => {
            test.each([
                ['Admin', 'admin', [true, true, '']],
                ['Commenter', 'commenter', [true, false, 'commenter']],
                ['Read-only', 'read_only', [true, false, 'read_only']],
            ])('choosing %s for a member sends the matching update', async (_, role, expected) => {
                const {actions} = renderDropdown();

                await openMenu();
                await userEvent.click(screen.getByTestId(`channelRoleOption-${role}`));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', ...expected);
                });
                expect(actions.getChannelMember).toHaveBeenCalledWith(channel.id, 'user-1');
                expect(actions.getChannelStats).toHaveBeenCalledWith(channel.id);
            });

            test('choosing Admin for a restricted member clears the restriction', async () => {
                const {actions} = renderDropdown({channelMember: readOnlyMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-admin'));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, true, '');
                });
            });

            test('choosing Member for an admin removes admin', async () => {
                const {actions} = renderDropdown({channelMember: adminMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-member'));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, false, '');
                });
            });

            test('choosing Commenter for a guest keeps scheme_user false', async () => {
                const {actions} = renderDropdown({user: guestUser, channelMember: guestMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-commenter'));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', false, false, 'commenter');
                });
            });

            test('choosing Guest for a read-only guest clears the restriction', async () => {
                const {actions} = renderDropdown({user: guestUser, channelMember: readOnlyGuestMember});

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-guest'));

                await waitFor(() => {
                    expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', false, false, '');
                });
            });

            test('keeps the menu open and shows the error when the update fails', async () => {
                renderDropdown({
                    actions: {
                        ...baseProps.actions,
                        updateChannelMemberSchemeRoles: jest.fn().mockResolvedValue({error: {message: 'Not allowed'}}),
                    },
                });

                await openMenu();
                await userEvent.click(screen.getByTestId('channelRoleOption-read_only'));

                expect(await screen.findByRole('alert')).toHaveTextContent('Not allowed');
                expect(screen.getByRole('menu')).toBeInTheDocument();
            });
        });

        describe('elevated access', () => {
            test.each([
                ['team', 'Team admin permissions still let them post'],
                ['system', 'System admin permissions still let them post'],
            ])('explains on the restricted options that %s admin permissions still let them post', async (elevatedAccess, hint) => {
                renderDropdown({elevatedAccess: elevatedAccess as 'team' | 'system'});

                await openMenu();

                expect(screen.getAllByText(hint)).toHaveLength(2);
            });

            test('keeps the unavailable reason when a restricted option is not available yet', async () => {
                renderDropdown({channel: withDefaults({}), elevatedAccess: 'team'});

                await openMenu();

                expect(screen.queryByText('Team admin permissions still let them post')).not.toBeInTheDocument();
                expect(screen.getByText('Set new members to join as Commenter or Read-only first')).toBeInTheDocument();
            });
        });

        describe('without permission to change roles', () => {
            test.each([
                ['a member', regularMember, 'Poster'],
                ['a commenter', commenterMember, 'Commenter'],
                ['a read-only member', readOnlyMember, 'Read-only'],
                ['an admin', adminMember, 'Admin'],
            ])('shows the role of %s as plain text without a role menu', (_, member, label) => {
                renderDropdown({channelMember: member, canChangeMemberRoles: false, canRemoveMember: false});

                expect(screen.getByText(label)).toBeInTheDocument();
                expect(screen.queryByRole('button')).not.toBeInTheDocument();
            });

            test('still offers removing the member from a separate actions menu', async () => {
                renderDropdown({canChangeMemberRoles: false, canRemoveMember: true});

                expect(screen.getByText('Poster')).toBeInTheDocument();
                await userEvent.click(screen.getByRole('button', {name: 'Actions for member-user'}));

                expect(screen.queryByRole('menuitemradio')).not.toBeInTheDocument();
                expect(screen.getByRole('menuitem', {name: 'Remove from channel'})).toBeInTheDocument();
            });
        });
    });
});
