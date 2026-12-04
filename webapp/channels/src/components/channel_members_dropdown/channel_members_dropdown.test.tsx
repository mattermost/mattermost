// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage} from 'react-intl';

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
        roles: 'channel_admin',
        scheme_admin: true,
    } as ChannelMembership;

    const baseProps = {
        channel,
        user,
        channelMember,
        currentUserId: 'current-user-id',
        canChangeMemberRoles: false,
        canRemoveMember: true,
        index: 0,
        totalUsers: 10,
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

    test('If a removal is in progress do not execute another removal', async () => {
        const removeMock = jest.fn().mockImplementation(() => {
            const myPromise = new Promise<ActionResult>((resolve) => {
                setTimeout(() => {
                    resolve({data: {}});
                }, 3000);
            });
            return myPromise;
        });

        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                removeChannelMember: removeMock,
            },
        };

        const {container} = renderWithContext(
            <ChannelMembersDropdown {...props}/>,
        );

        // Open the dropdown menu and click remove
        const dropdownToggle = container.querySelector('button.dropdown-toggle') as HTMLElement;
        await userEvent.click(dropdownToggle);
        await userEvent.click(screen.getByText('Remove from Channel'));

        // Try to remove again
        await userEvent.click(dropdownToggle);
        await userEvent.click(screen.getByText('Remove from Channel'));
        expect(removeMock).toHaveBeenCalledTimes(1);
    });

    test('should fail to remove channel member', async () => {
        const removeMock = jest.fn().mockImplementation(() => {
            return Promise.resolve({error: {message: 'Failed'}});
        });

        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                removeChannelMember: removeMock,
            },
        };

        const {container} = renderWithContext(
            <ChannelMembersDropdown {...props}/>,
        );

        const dropdownToggle = container.querySelector('button.dropdown-toggle') as HTMLElement;
        await userEvent.click(dropdownToggle);
        await userEvent.click(screen.getByText('Remove from Channel'));

        await waitFor(() => {
            expect(removeMock).toHaveBeenCalledTimes(1);
            expect(screen.getByText('Failed')).toBeInTheDocument();
        });
    });

    test('should remove the channel member', async () => {
        const removeMock = jest.fn().mockImplementation(() => {
            return Promise.resolve({data: true});
        });

        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                removeChannelMember: removeMock,
            },
        };

        const {container} = renderWithContext(
            <ChannelMembersDropdown {...props}/>,
        );

        const dropdownToggle = container.querySelector('button.dropdown-toggle') as HTMLElement;
        await userEvent.click(dropdownToggle);
        await userEvent.click(screen.getByText('Remove from Channel'));

        await waitFor(() => {
            expect(removeMock).toHaveBeenCalledTimes(1);
        });
    });

    test('should open a confirmation modal when current user tries to remove themselves from a channel', async () => {
        const removeMock = jest.fn().mockImplementation(() => {
            const myPromise = new Promise<ActionResult>((resolve) => {
                setTimeout(() => {
                    resolve({data: {}});
                }, 3000);
            });
            return myPromise;
        });

        const props = {
            ...baseProps,
            currentUserId: 'user-1',
            channel: {
                ...baseProps.channel,
                group_constrained: false,
            },
            actions: {
                ...baseProps.actions,
                removeChannelMember: removeMock,
            },
        };
        const {container} = renderWithContext(
            <ChannelMembersDropdown {...props}/>,
        );

        const dropdownToggle = container.querySelector('button.dropdown-toggle') as HTMLElement;
        await userEvent.click(dropdownToggle);
        expect(screen.getByText('Leave Channel')).toBeInTheDocument();
        await userEvent.click(screen.getByText('Leave Channel'));

        expect(removeMock).not.toHaveBeenCalled();
        expect(props.actions.openModal).toHaveBeenCalledWith(
            expect.objectContaining({
                modalId: ModalIdentifiers.LEAVE_PRIVATE_CHANNEL_MODAL,
                dialogProps: expect.objectContaining({
                    channel: expect.objectContaining({id: props.channel.id}),
                }),
            }));
    });

    describe('read-only members', () => {
        const memberUser = {id: 'user-1', username: 'member-user', roles: 'system_user'} as UserProfile;
        const guestUser = {id: 'user-1', username: 'guest-user', roles: 'system_guest'} as UserProfile;

        const regularMember = {
            roles: 'channel_user',
            scheme_user: true,
            scheme_admin: false,
            scheme_restriction: '' as const,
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

        const channelWithReadOnlyDefaults = {...channel, default_user_restriction: 'read_only' as const, default_guest_restriction: 'read_only' as const} as Channel;

        const renderDropdown = (overrides: Partial<React.ComponentProps<typeof ChannelMembersDropdown>>) => {
            const updateChannelMemberSchemeRoles = jest.fn().mockResolvedValue({data: true});
            const props = {
                ...baseProps,
                channel: channelWithReadOnlyDefaults,
                user: memberUser,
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
            renderWithContext(<ChannelMembersDropdown {...props}/>);
            return props.actions;
        };

        const openMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: /Channel Member|Channel Guest|Channel Admin|Read-only/}));
        };

        test('shows the Read-only label instead of Channel Member', () => {
            renderDropdown({channelMember: readOnlyMember});

            expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
            expect(screen.queryByText('Channel Member')).not.toBeInTheDocument();
        });

        test('uses the custom read-only label when provided', () => {
            const customLabel = {id: 'test.custom_read_only', defaultMessage: 'Custom read-only'};
            renderDropdown({channelMember: readOnlyMember, readOnlyLabel: <FormattedMessage {...customLabel}/>});

            expect(screen.getByText('Custom read-only')).toBeInTheDocument();
        });

        test('detects a read-only member from the roles string', () => {
            renderDropdown({channelMember: {...readOnlyMember, scheme_restriction: undefined}});

            expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
        });

        test('offers making a member read-only and keeps scheme_user', async () => {
            const actions = renderDropdown({});

            await openMenu();
            expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
            await userEvent.click(screen.getByText('Make read-only'));

            await waitFor(() => {
                expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, false, 'read_only');
            });
            expect(actions.getChannelMember).toHaveBeenCalledWith(channel.id, 'user-1');
            expect(actions.getChannelStats).toHaveBeenCalledWith(channel.id);
        });

        describe('per-channel read-only defaults', () => {
            const channelWith = (defaults: Partial<Channel>) => ({...channel, ...defaults}) as Channel;

            test.each([
                ['both defaults are off', {}],
                ['only the guest default is on', {default_guest_restriction: 'read_only' as const}],
                ['both defaults are explicitly false', {default_user_restriction: '' as const, default_guest_restriction: '' as const}],
            ])('hides making a member read-only when %s', async (_, defaults) => {
                renderDropdown({channel: channelWith(defaults)});

                await openMenu();
                expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
                expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            });

            test('shows making a member read-only when the user default is on', async () => {
                renderDropdown({channel: channelWith({default_user_restriction: 'read_only' as const})});

                await openMenu();
                expect(screen.getByText('Make read-only')).toBeInTheDocument();
            });

            test('updates the available options when the channel default changes', async () => {
                const props = {
                    ...baseProps,
                    channel: channelWith({default_user_restriction: '' as const}),
                    user: memberUser,
                    channelMember: regularMember,
                    canChangeMemberRoles: true,
                    readOnlyMembersEnabled: true,
                };
                const {rerender} = renderWithContext(<ChannelMembersDropdown {...props}/>);

                await openMenu();
                expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();

                rerender(
                    <ChannelMembersDropdown
                        {...props}
                        channel={channelWith({default_user_restriction: 'read_only' as const})}
                    />,
                );
                expect(screen.getByText('Make read-only')).toBeInTheDocument();

                rerender(
                    <ChannelMembersDropdown
                        {...props}
                        channel={channelWith({default_user_restriction: '' as const})}
                    />,
                );
                expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            });

            test.each([
                ['both defaults are off', {}],
                ['only the user default is on', {default_user_restriction: 'read_only' as const}],
            ])('hides making a guest read-only when %s', async (_, defaults) => {
                renderDropdown({channel: channelWith(defaults), user: guestUser, channelMember: guestMember});

                await openMenu();
                expect(screen.getByText('Remove from Channel')).toBeInTheDocument();
                expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            });

            test('shows making a guest read-only when the guest default is on', async () => {
                renderDropdown({channel: channelWith({default_guest_restriction: 'read_only' as const}), user: guestUser, channelMember: guestMember});

                await openMenu();
                expect(screen.getByText('Make read-only')).toBeInTheDocument();
            });

            test.each([
                ['both defaults are off', {}],
                ['both defaults are on', {default_user_restriction: 'read_only' as const, default_guest_restriction: 'read_only' as const}],
            ])('always offers removing read-only from a read-only member when %s', async (_, defaults) => {
                renderDropdown({channel: channelWith(defaults), channelMember: readOnlyMember});

                await openMenu();
                expect(screen.getByText('Remove read-only')).toBeInTheDocument();
                expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            });

            test.each([
                ['both defaults are off', {}],
                ['both defaults are on', {default_user_restriction: 'read_only' as const, default_guest_restriction: 'read_only' as const}],
            ])('always offers removing read-only from a read-only guest when %s', async (_, defaults) => {
                renderDropdown({channel: channelWith(defaults), user: guestUser, channelMember: readOnlyGuestMember});

                await openMenu();
                expect(screen.getByText('Remove read-only')).toBeInTheDocument();
            });
        });

        test('hides making a member read-only when the feature flag is off', async () => {
            renderDropdown({readOnlyMembersEnabled: false});

            await openMenu();
            expect(screen.getByText('Make Channel Admin')).toBeInTheDocument();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
        });

        test.each([
            ['DM', 'D'],
            ['GM', 'G'],
        ])('hides making a member read-only in a %s', async (_, type) => {
            renderDropdown({channel: {...channelWithReadOnlyDefaults, type} as Channel});

            await openMenu();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
        });

        test.each([
            ['a regular member', regularMember],
            ['a read-only member', readOnlyMember],
        ])('hides read-only actions for %s without permission to change roles', async (_, member) => {
            renderDropdown({channelMember: member, canChangeMemberRoles: false, canRemoveMember: true});

            await openMenu();
            expect(screen.getByText('Remove from Channel')).toBeInTheDocument();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            expect(screen.queryByText('Remove read-only')).not.toBeInTheDocument();
        });

        test('offers removing read-only and making an admin for a read-only member', async () => {
            const actions = renderDropdown({channelMember: readOnlyMember});

            await openMenu();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            expect(screen.queryByText('Make Channel Member')).not.toBeInTheDocument();
            await userEvent.click(screen.getByText('Remove read-only'));

            await waitFor(() => {
                expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, false, '');
            });
        });

        test('still offers removing read-only when the feature flag is off', async () => {
            renderDropdown({channelMember: readOnlyMember, readOnlyMembersEnabled: false});

            await openMenu();
            expect(screen.getByText('Remove read-only')).toBeInTheDocument();
        });

        test('makes a read-only member an admin without sending a read-only flag', async () => {
            const actions = renderDropdown({channelMember: readOnlyMember});

            await openMenu();
            await userEvent.click(screen.getByText('Make Channel Admin'));

            await waitFor(() => {
                expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', true, true, undefined);
            });
        });

        test('shows the error when the update fails', async () => {
            renderDropdown({
                actions: {
                    ...baseProps.actions,
                    updateChannelMemberSchemeRoles: jest.fn().mockResolvedValue({error: {message: 'Not allowed'}}),
                },
            });

            await openMenu();
            await userEvent.click(screen.getByText('Make read-only'));

            expect(await screen.findByText('Not allowed')).toBeInTheDocument();
        });

        test('a guest can be made read-only with scheme_user kept false and cannot be made admin', async () => {
            const actions = renderDropdown({user: guestUser, channelMember: guestMember});

            expect(screen.getByRole('button', {name: /Channel Guest/})).toBeInTheDocument();
            await openMenu();
            expect(screen.queryByText('Make Channel Admin')).not.toBeInTheDocument();
            await userEvent.click(screen.getByText('Make read-only'));

            await waitFor(() => {
                expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', false, false, 'read_only');
            });
        });

        test('a read-only guest can have read-only removed but cannot be made admin', async () => {
            const actions = renderDropdown({user: guestUser, channelMember: readOnlyGuestMember});

            expect(screen.getByRole('button', {name: /Read-only/})).toBeInTheDocument();
            await openMenu();
            expect(screen.queryByText('Make Channel Admin')).not.toBeInTheDocument();
            await userEvent.click(screen.getByText('Remove read-only'));

            await waitFor(() => {
                expect(actions.updateChannelMemberSchemeRoles).toHaveBeenCalledWith(channel.id, 'user-1', false, false, '');
            });
        });

        test('channel admins keep their existing options', async () => {
            renderDropdown({channelMember: {roles: 'channel_user channel_admin', scheme_user: true, scheme_admin: true, scheme_restriction: '' as const} as ChannelMembership});

            await openMenu();
            expect(screen.getByText('Make Channel Member')).toBeInTheDocument();
            expect(screen.queryByText('Make read-only')).not.toBeInTheDocument();
            expect(screen.queryByText('Remove read-only')).not.toBeInTheDocument();
        });
    });
});
