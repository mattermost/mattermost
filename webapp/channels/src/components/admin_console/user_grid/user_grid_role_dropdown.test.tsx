// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import UserGridRoleDropdown from './user_grid_role_dropdown';
import type {BaseMembership} from './user_grid_role_dropdown';

describe('components/admin_console/user_grid/UserGridRoleDropdown', () => {
    const member = TestHelper.getUserMock({id: 'user-id', username: 'member-user', roles: 'system_user'});
    const guest = TestHelper.getUserMock({id: 'user-id', username: 'guest-user', roles: 'system_guest'});

    const memberMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false, scheme_restriction: '' as const};
    const adminMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: true, scheme_restriction: '' as const};
    const commenterMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false, scheme_restriction: 'commenter' as const};
    const readOnlyMembership: BaseMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false, scheme_restriction: 'read_only' as const};
    const guestMembership: BaseMembership = {user_id: 'user-id', scheme_user: false, scheme_admin: false, scheme_restriction: '' as const};
    const readOnlyGuestMembership: BaseMembership = {user_id: 'user-id', scheme_user: false, scheme_admin: false, scheme_restriction: 'read_only' as const};

    const channelWith = (defaults: Partial<Channel>) => TestHelper.getChannelMock({id: 'channel-id', ...defaults});
    const channelWithReadOnlyDefaults = channelWith({default_user_restriction: 'read_only' as const, default_guest_restriction: 'read_only' as const});

    const renderDropdown = (props: Partial<React.ComponentProps<typeof UserGridRoleDropdown>> = {}) => {
        const handleUpdateMembership = jest.fn();
        renderWithContext(
            <UserGridRoleDropdown
                user={member}
                membership={memberMembership}
                scope='channel'
                channel={channelWithReadOnlyDefaults}
                readOnlyMembersEnabled={true}
                handleUpdateMembership={handleUpdateMembership}
                {...props}
            />,
        );
        return handleUpdateMembership;
    };

    const openMenu = async () => {
        await userEvent.click(screen.getByRole('button', {name: /^Role of /}));
    };

    const optionRoles = () => screen.getAllByRole('menuitemradio').map((option) => option.getAttribute('data-testid')?.replace('channelRoleOption-', ''));

    describe('channel scope', () => {
        test.each([
            ['an admin', adminMembership, 'Admin'],
            ['a member', memberMembership, 'Poster'],
            ['a commenter', commenterMembership, 'Commenter'],
            ['a read-only member', readOnlyMembership, 'Read-only'],
        ])('shows the role of %s on the trigger', (_, membership, label) => {
            renderDropdown({membership});

            expect(screen.getByRole('button', {name: `Role of member-user: ${label}`})).toHaveTextContent(label);
        });

        test('shows a pending change to Poster even though the saved roles still list channel_admin', () => {
            const pendingMember = {...memberMembership, roles: 'channel_user channel_admin'} as BaseMembership;

            renderDropdown({membership: pendingMember});

            expect(screen.getByRole('button', {name: 'Role of member-user: Poster'})).toHaveTextContent('Poster');
        });

        test('offers the same options, labels and hints as the members panel', async () => {
            renderDropdown();

            await openMenu();

            expect(optionRoles()).toEqual(['admin', 'member', 'commenter', 'read_only']);
            expect(screen.getByText('Post, manage members and channel settings')).toBeInTheDocument();
            expect(screen.getByText('Post, reply, react and upload')).toBeInTheDocument();
            expect(screen.getByText('Reply in threads and react; can\'t start threads')).toBeInTheDocument();
            expect(screen.getByText('Read and follow threads; no posting or reacting')).toBeInTheDocument();
            expect(screen.getByTestId('channelRoleOption-member')).toHaveAttribute('aria-checked', 'true');
        });

        test.each([
            ['Admin', 'admin', {scheme_user: true, scheme_admin: true, scheme_restriction: ''}],
            ['Commenter', 'commenter', {scheme_user: true, scheme_admin: false, scheme_restriction: 'commenter'}],
            ['Read-only', 'read_only', {scheme_user: true, scheme_admin: false, scheme_restriction: 'read_only'}],
        ])('choosing %s queues the matching membership update', async (_, role, expected) => {
            const handleUpdateMembership = renderDropdown();

            await openMenu();
            await userEvent.click(screen.getByTestId(`channelRoleOption-${role}`));

            await waitFor(() => {
                expect(handleUpdateMembership).toHaveBeenCalledWith({user_id: 'user-id', ...expected});
            });
        });

        test('choosing Member for a read-only member clears the restriction', async () => {
            const handleUpdateMembership = renderDropdown({membership: readOnlyMembership, channel: channelWith({})});

            await openMenu();
            await userEvent.click(screen.getByTestId('channelRoleOption-member'));

            await waitFor(() => {
                expect(handleUpdateMembership).toHaveBeenCalledWith({
                    user_id: 'user-id',
                    scheme_user: true,
                    scheme_admin: false,
                    scheme_restriction: '',
                });
            });
        });

        test('choosing Admin for a read-only member clears the restriction', async () => {
            const handleUpdateMembership = renderDropdown({membership: readOnlyMembership});

            await openMenu();
            await userEvent.click(screen.getByTestId('channelRoleOption-admin'));

            await waitFor(() => {
                expect(handleUpdateMembership).toHaveBeenCalledWith({
                    user_id: 'user-id',
                    scheme_user: true,
                    scheme_admin: true,
                    scheme_restriction: '',
                });
            });
        });

        test('shows only Admin and Poster when the feature flag is off', async () => {
            renderDropdown({readOnlyMembersEnabled: false});

            await openMenu();

            expect(optionRoles()).toEqual(['admin', 'member']);
        });

        test('keeps the current restricted role visible and selected when the feature flag is off', async () => {
            renderDropdown({membership: readOnlyMembership, readOnlyMembersEnabled: false});

            await openMenu();

            expect(optionRoles()).toEqual(['admin', 'member', 'read_only']);
            expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-checked', 'true');
        });

        test('keeps the menu usable without a channel, with restricted roles unavailable', async () => {
            renderDropdown({channel: undefined});

            await openMenu();

            expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');
            expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
        });

        describe('gating by the channel default', () => {
            test.each([
                ['both defaults are off', {}],
                ['only the guest default is on', {default_guest_restriction: 'read_only' as const}],
            ])('shows Commenter and Read-only as unavailable for a member when %s', async (_, defaults) => {
                const handleUpdateMembership = renderDropdown({channel: channelWith(defaults)});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
                expect(screen.getByText('Set new members to join as Commenter or Read-only first')).toBeInTheDocument();
                expect(screen.getByText('Set new members to join as Read-only first')).toBeInTheDocument();

                await userEvent.click(screen.getByTestId('channelRoleOption-commenter'));
                expect(handleUpdateMembership).not.toHaveBeenCalled();
            });

            test.each([
                ['off', {}],
                ['Commenter', {default_user_restriction: 'commenter' as const}],
            ])('a private channel offers a member Commenter and Read-only with a member default of %s', async (_, defaults) => {
                const handleUpdateMembership = renderDropdown({channel: channelWith({type: 'P', ...defaults})});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
                expect(screen.queryByText(/Set new members to join/)).not.toBeInTheDocument();

                await userEvent.click(screen.getByTestId('channelRoleOption-read_only'));
                await waitFor(() => {
                    expect(handleUpdateMembership).toHaveBeenCalledWith(expect.objectContaining({scheme_restriction: 'read_only'}));
                });
            });

            test('a member default of Commenter makes only Commenter available', async () => {
                renderDropdown({channel: channelWith({default_user_restriction: 'commenter' as const})});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).toHaveAttribute('aria-disabled', 'true');
            });

            test('a member default of Read-only makes both available', async () => {
                renderDropdown({channel: channelWith({default_user_restriction: 'read_only' as const})});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
            });

            test.each([
                ['off', {}],
                ['Commenter', {default_guest_restriction: 'commenter' as const}],
                ['Read-only', {default_guest_restriction: 'read_only' as const}],
            ])('a guest is offered Commenter and Read-only whatever the guest default is (%s)', async (_, defaults) => {
                renderDropdown({
                    user: guest,
                    membership: guestMembership,
                    channel: channelWith(defaults),
                });

                await openMenu();

                expect(optionRoles()).toEqual(['guest', 'commenter', 'read_only']);
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-read_only')).not.toHaveAttribute('aria-disabled');
                expect(screen.queryByText(/Set new guests to join/)).not.toBeInTheDocument();
            });

            test.each([
                ['both defaults are off', {}],
                ['both defaults are on', {default_user_restriction: 'read_only' as const, default_guest_restriction: 'read_only' as const}],
            ])('keeps the current role available when %s', async (_, defaults) => {
                renderDropdown({membership: commenterMembership, channel: channelWith(defaults)});

                await openMenu();

                expect(screen.getByTestId('channelRoleOption-commenter')).toHaveAttribute('aria-checked', 'true');
                expect(screen.getByTestId('channelRoleOption-commenter')).not.toHaveAttribute('aria-disabled');
                expect(screen.getByTestId('channelRoleOption-member')).not.toHaveAttribute('aria-disabled');
            });
        });

        describe('guests', () => {
            test('never offer Admin and keep scheme_user false when restricted', async () => {
                const handleUpdateMembership = renderDropdown({user: guest, membership: guestMembership});

                expect(screen.getByRole('button', {name: 'Role of guest-user: Poster'})).toBeInTheDocument();
                await openMenu();
                expect(optionRoles()).toEqual(['guest', 'commenter', 'read_only']);

                await userEvent.click(screen.getByTestId('channelRoleOption-commenter'));
                await waitFor(() => {
                    expect(handleUpdateMembership).toHaveBeenCalledWith({
                        user_id: 'user-id',
                        scheme_user: false,
                        scheme_admin: false,
                        scheme_restriction: 'commenter',
                    });
                });
            });

            test('a read-only guest can go back to Poster', async () => {
                const handleUpdateMembership = renderDropdown({user: guest, membership: readOnlyGuestMembership});

                expect(screen.getByRole('button', {name: 'Role of guest-user: Read-only'})).toBeInTheDocument();
                await userEvent.click(screen.getByRole('button'));
                await userEvent.click(screen.getByTestId('channelRoleOption-guest'));

                await waitFor(() => {
                    expect(handleUpdateMembership).toHaveBeenCalledWith({
                        user_id: 'user-id',
                        scheme_user: false,
                        scheme_admin: false,
                        scheme_restriction: '',
                    });
                });
            });

            test('are a plain label when the feature flag is off', () => {
                renderDropdown({user: guest, membership: guestMembership, readOnlyMembersEnabled: false});

                expect(screen.queryByRole('button')).not.toBeInTheDocument();
                expect(screen.getByText('Poster')).toBeInTheDocument();
            });
        });

        test('disables the trigger when the grid is read-only', () => {
            renderDropdown({isDisabled: true});

            expect(screen.getByRole('button', {name: /^Role of /})).toBeDisabled();
        });

        test('a system admin shows as a plain label', () => {
            renderDropdown({user: TestHelper.getUserMock({id: 'user-id', username: 'admin-user', roles: 'system_user system_admin'})});

            expect(screen.queryByRole('button')).not.toBeInTheDocument();
            expect(screen.getByText('System Admin')).toBeInTheDocument();
        });

        test('a shared user shows as a plain label', () => {
            renderDropdown({user: TestHelper.getUserMock({id: 'user-id', username: 'remote-user', roles: 'system_user', remote_id: 'remote'})});

            expect(screen.queryByRole('button')).not.toBeInTheDocument();
            expect(screen.getByText('Shared Member')).toBeInTheDocument();
        });
    });

    describe('team scope', () => {
        const teamMembership = {user_id: 'user-id', scheme_user: true, scheme_admin: false};

        test('keeps the Make Team Admin and Make Team Member menu without restricted roles', async () => {
            const handleUpdateMembership = renderDropdown({scope: 'team', membership: teamMembership});

            await userEvent.click(screen.getByRole('button'));
            expect(screen.queryByRole('menuitemradio')).not.toBeInTheDocument();
            expect(screen.queryByText('Make Team Member')).not.toBeInTheDocument();

            await userEvent.click(screen.getByText('Make Team Admin'));
            expect(handleUpdateMembership).toHaveBeenCalledWith({
                user_id: 'user-id',
                scheme_user: true,
                scheme_admin: true,
            });
        });

        test('offers Make Team Member to a team admin', async () => {
            const handleUpdateMembership = renderDropdown({scope: 'team', membership: {...teamMembership, scheme_admin: true}});

            await userEvent.click(screen.getByRole('button'));
            await userEvent.click(screen.getByText('Make Team Member'));

            expect(handleUpdateMembership).toHaveBeenCalledWith({
                user_id: 'user-id',
                scheme_user: true,
                scheme_admin: false,
            });
        });
    });
});
