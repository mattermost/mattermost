// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {ChannelBookmark} from '@mattermost/types/channel_bookmarks';
import type {DeepPartial} from '@mattermost/types/utilities';

import Permissions from 'mattermost-redux/constants/permissions';

import {openModal} from 'actions/views/modals';
import {showChannelMembers} from 'actions/views/rhs';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';
import {copyToClipboard} from 'utils/utils';

import type {GlobalState} from 'types/store';

import SpaceView from './index';

jest.mock('@mattermost/compass-ui/components/scrollbar', () => ({
    Scrollbar: ({children, className}: {children: React.ReactNode; className?: string}) => <div className={className}>{children}</div>,
}));

jest.mock('components/widgets/users/avatars', () => ({userIds, totalUsers}: {userIds: string[]; totalUsers?: number}) => (
    <div
        data-testid='avatars'
        data-user-ids={userIds.join(',')}
        data-total={totalUsers}
    />
));

jest.mock('components/async_load', () => ({
    makeAsyncComponent: (name: string) => {
        const Component = () => <div data-testid={name}/>;
        Component.displayName = name;
        return Component;
    },
}));

jest.mock('mattermost-redux/actions/channels', () => ({
    ...jest.requireActual('mattermost-redux/actions/channels'),
    getChannelStats: jest.fn(() => () => Promise.resolve({data: {}})),
}));

jest.mock('mattermost-redux/actions/users', () => ({
    ...jest.requireActual('mattermost-redux/actions/users'),
    getProfilesInChannel: jest.fn(() => () => Promise.resolve({data: []})),
    getMissingProfilesByIds: jest.fn(() => () => Promise.resolve({data: []})),
}));

jest.mock('actions/channel_bookmarks', () => ({
    ...jest.requireActual('actions/channel_bookmarks'),
    fetchChannelBookmarks: jest.fn(() => () => Promise.resolve({data: []})),
}));

jest.mock('actions/views/modals', () => ({
    ...jest.requireActual('actions/views/modals'),
    openModal: jest.fn(() => ({type: 'MOCK_OPEN_MODAL'})),
}));

jest.mock('actions/views/rhs', () => ({
    ...jest.requireActual('actions/views/rhs'),
    showChannelMembers: jest.fn(() => ({type: 'MOCK_SHOW_CHANNEL_MEMBERS'})),
}));

jest.mock('utils/utils', () => ({
    ...jest.requireActual('utils/utils'),
    copyToClipboard: jest.fn(() => Promise.resolve()),
}));

function makeBookmark(overrides: Partial<ChannelBookmark>): ChannelBookmark {
    return {
        id: 'bookmark',
        channel_id: 'space1',
        owner_id: 'creator',
        type: 'link',
        display_name: 'Bookmark',
        sort_order: 0,
        create_at: 0,
        update_at: 0,
        delete_at: 0,
        ...overrides,
    };
}

const bookmarks: Record<string, ChannelBookmark> = {
    b1: makeBookmark({id: 'b1', display_name: 'Launch plan', link_url: 'https://www.example.com/plan', sort_order: 0}),
    b2: makeBookmark({id: 'b2', display_name: 'Roadmap', link_url: 'https://docs.example.org/roadmap', sort_order: 1}),
};

const managerPermissions = [
    Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES,
    Permissions.MANAGE_PUBLIC_CHANNEL_MEMBERS,
    Permissions.DELETE_PUBLIC_CHANNEL,
    Permissions.ADD_BOOKMARK_PUBLIC_CHANNEL,
    Permissions.EDIT_BOOKMARK_PUBLIC_CHANNEL,
    Permissions.DELETE_BOOKMARK_PUBLIC_CHANNEL,
];

type StateOptions = {
    permissions?: string[];
    channelName?: string;
    bookmarks?: Record<string, ChannelBookmark>;
    licensed?: boolean;
    deleteAt?: number;
    isMember?: boolean;
};

function buildState({
    permissions = managerPermissions,
    channelName = 'launch',
    bookmarks: spaceBookmarks = bookmarks,
    licensed = true,
    deleteAt = 0,
    isMember = true,
}: StateOptions = {}): DeepPartial<GlobalState> {
    return {
        entities: {
            general: {
                config: {FeatureFlagSpaces: 'true', TeammateNameDisplay: 'username'},
                license: {IsLicensed: licensed ? 'true' : 'false'},
            },
            channels: {
                channels: {
                    space1: {
                        id: 'space1',
                        team_id: 'team1',
                        name: channelName,
                        display_name: 'Launch',
                        type: 'O',
                        purpose: 'Where the launch work lives',
                        creator_id: 'creator',
                        create_at: Date.UTC(2025, 0, 15, 12),
                        delete_at: deleteAt,
                    },
                },
                myMembers: isMember ? {space1: {channel_id: 'space1', user_id: 'me', roles: 'channel_user'}} : {},
                roles: {},
                stats: {space1: {channel_id: 'space1', member_count: 12, guest_count: 0, pinnedpost_count: 0, files_count: 0}},
            },
            channelBookmarks: {byChannelId: {space1: spaceBookmarks}},
            spaces: {
                byTeam: {
                    team1: [{id: 'space1', team_id: 'team1', name: channelName, display_name: 'Launch', type: 'O', purpose: '', is_member: true}],
                },
            },
            teams: {
                currentTeamId: 'team1',
                myMembers: {team1: {roles: 'team_user'}},
                teams: {team1: {id: 'team1', name: 'team-one'}},
            },
            users: {
                currentUserId: 'me',
                profiles: {
                    me: {id: 'me', username: 'me', roles: 'system_user', locale: 'en'},
                    creator: {id: 'creator', username: 'alice', roles: 'system_user'},
                },
                profilesInChannel: {space1: new Set(['creator', 'me'])},
            },
            roles: {
                roles: {
                    channel_user: {permissions: []},
                    team_user: {permissions: []},
                    system_user: {permissions},
                },
            },
        },
    };
}

describe('components/space_view', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('shows the name, description, who created it and when, and the members', () => {
        renderWithContext(<SpaceView channelId='space1'/>, buildState());

        expect(screen.getByRole('heading', {level: 1, name: 'Launch'})).toBeInTheDocument();
        expect(screen.getByText('Where the launch work lives')).toBeInTheDocument();
        expect(screen.getByText('Created by alice · Jan 15, 2025')).toBeInTheDocument();
        expect(screen.getByTestId('avatars')).toHaveAttribute('data-user-ids', 'creator,me');
        expect(screen.getByTestId('avatars')).toHaveAttribute('data-total', '12');
        expect(screen.getByRole('button', {name: '12 members'})).toBeInTheDocument();
        expect(screen.getByTestId('avatars').parentElement).toBe(screen.getByRole('button', {name: '12 members'}).parentElement);
    });

    test('shows only the date when the creator is not known', () => {
        const state = buildState();
        state.entities!.channels!.channels!.space1!.creator_id = '';
        renderWithContext(<SpaceView channelId='space1'/>, state);

        expect(screen.getByText('Created Jan 15, 2025')).toBeInTheDocument();
    });

    test('has no post list, composer or channel header', () => {
        renderWithContext(<SpaceView channelId='space1'/>, buildState());

        expect(screen.queryByRole('textbox')).not.toBeInTheDocument();
        expect(document.getElementById('post-list')).toBeNull();
        expect(document.getElementById('post-create')).toBeNull();
        expect(screen.queryByTestId('channel-header')).not.toBeInTheDocument();
    });

    test('opens the members of the space from the member count', async () => {
        renderWithContext(<SpaceView channelId='space1'/>, buildState());

        await userEvent.click(screen.getByRole('button', {name: '12 members'}));

        expect(showChannelMembers).toHaveBeenCalledWith('space1');
    });

    describe('actions', () => {
        test('offers Invite and Add to space to people who can manage the space', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            expect(screen.getByRole('button', {name: 'Invite'})).toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Add to space'})).toBeInTheDocument();
        });

        test('does not offer Add to space to people who cannot manage the space', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_MEMBERS]}));

            expect(screen.queryByRole('button', {name: 'Add to space'})).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Invite'})).toBeInTheDocument();
        });

        test('does not offer Invite to people who cannot add members', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}));

            expect(screen.queryByRole('button', {name: 'Invite'})).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Add to space'})).toBeInTheDocument();
        });

        test('offers neither on an archived space', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({deleteAt: 5}));

            expect(screen.queryByRole('button', {name: 'Invite'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Add to space'})).not.toBeInTheDocument();
            expect(screen.getByText('You are viewing an archived space.')).toBeInTheDocument();
        });

        test('opens the add to space modal for this space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            await userEvent.click(screen.getByRole('button', {name: 'Add to space'}));

            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.ADD_TO_SPACE,
                dialogProps: {spaceId: 'space1'},
            }));
        });

        test('opens the invite modal for this space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            await userEvent.click(screen.getByRole('button', {name: 'Invite'}));

            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.CHANNEL_INVITE,
                dialogProps: {channel: expect.objectContaining({id: 'space1'})},
            }));
        });
    });

    describe('space menu', () => {
        const openMenu = async () => {
            await userEvent.click(screen.getByRole('button', {name: 'Launch'}));
            return screen.findByRole('menu', {name: 'Launch space menu'});
        };

        test('lists settings, copy link, leave and archive, all worded as a space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            const menu = await openMenu();

            expect(within(menu).getByRole('menuitem', {name: 'Space settings'})).toBeInTheDocument();
            expect(within(menu).getByRole('menuitem', {name: 'Copy link'})).toBeInTheDocument();
            expect(within(menu).getByRole('menuitem', {name: 'Leave space'})).toBeInTheDocument();
            expect(within(menu).getByRole('menuitem', {name: 'Archive space'})).toBeInTheDocument();
            expect(menu).not.toHaveTextContent(/channel/i);
        });

        test('opens the settings of the space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            const menu = await openMenu();
            await userEvent.click(within(menu).getByRole('menuitem', {name: 'Space settings'}));

            await waitFor(() => {
                expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                    modalId: ModalIdentifiers.CHANNEL_SETTINGS,
                    dialogProps: expect.objectContaining({channelId: 'space1'}),
                }));
            });
        });

        test('copies the link of the space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            const menu = await openMenu();
            await userEvent.click(within(menu).getByRole('menuitem', {name: 'Copy link'}));

            await waitFor(() => {
                expect(copyToClipboard).toHaveBeenCalledWith(expect.stringMatching(/\/team-one\/spaces\/launch$/));
            });
        });

        test('leaves out archive without permission', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}));

            const menu = await openMenu();

            expect(within(menu).queryByRole('menuitem', {name: 'Archive space'})).not.toBeInTheDocument();
            expect(within(menu).getByRole('menuitem', {name: 'Leave space'})).toBeInTheDocument();
        });

        test('leaves out leave and archive for the default space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({channelName: 'town-square'}));

            const menu = await openMenu();

            expect(within(menu).queryByRole('menuitem', {name: 'Leave space'})).not.toBeInTheDocument();
            expect(within(menu).queryByRole('menuitem', {name: 'Archive space'})).not.toBeInTheDocument();
        });

        test('offers Unarchive, and not Archive, on an archived space to people who can manage the team', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({deleteAt: 5, permissions: [...managerPermissions, Permissions.MANAGE_TEAM]}));

            const menu = await openMenu();

            expect(within(menu).getByRole('menuitem', {name: 'Unarchive space'})).toBeInTheDocument();
            expect(within(menu).queryByRole('menuitem', {name: 'Archive space'})).not.toBeInTheDocument();
            expect(within(menu).queryByRole('menuitem', {name: 'Space settings'})).not.toBeInTheDocument();
        });

        test('leaves out Unarchive without the manage team permission', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({deleteAt: 5}));

            const menu = await openMenu();

            expect(within(menu).queryByRole('menuitem', {name: 'Unarchive space'})).not.toBeInTheDocument();
        });

        test('leaves out Unarchive on an active space', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({permissions: [...managerPermissions, Permissions.MANAGE_TEAM]}));

            const menu = await openMenu();

            expect(within(menu).queryByRole('menuitem', {name: 'Unarchive space'})).not.toBeInTheDocument();
        });

        test('leaves out leave when the person is not a member', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({isMember: false}));

            const menu = await openMenu();

            expect(within(menu).queryByRole('menuitem', {name: 'Leave space'})).not.toBeInTheDocument();
        });
    });

    describe('bookmarks', () => {
        test('shows each bookmark as a card with its title and domain', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            expect(screen.getByRole('heading', {level: 2, name: 'Bookmarks'})).toBeInTheDocument();

            const cards = screen.getAllByTestId('space-bookmark');
            expect(cards).toHaveLength(2);
            expect(within(cards[0]).getByText('Launch plan')).toBeInTheDocument();
            expect(within(cards[0]).getByText('example.com')).toBeInTheDocument();
            expect(within(cards[1]).getByText('Roadmap')).toBeInTheDocument();
            expect(within(cards[1]).getByText('docs.example.org')).toBeInTheDocument();
        });

        test('opens a link bookmark in a new tab like the bookmarks bar does', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            const link = screen.getByRole('link', {name: /Launch plan/});
            expect(link).toHaveAttribute('href', 'https://www.example.com/plan');
            expect(link).toHaveAttribute('target', '_blank');
        });

        test('shows the card menus only while editing, and edits through the existing menu', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            expect(screen.queryByRole('button', {name: 'Bookmark menu'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Add a bookmark'})).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Edit'}));

            expect(screen.getAllByRole('button', {name: 'Bookmark menu'})).toHaveLength(2);
            expect(screen.getByRole('button', {name: 'Add a bookmark'})).toBeInTheDocument();

            await userEvent.click(screen.getAllByRole('button', {name: 'Bookmark menu'})[0]);
            expect(await screen.findByRole('menuitem', {name: 'Edit'})).toBeInTheDocument();
            expect(screen.getByRole('menuitem', {name: 'Delete'})).toBeInTheDocument();
        });

        test('leaves editing with Done', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            await userEvent.click(screen.getByRole('button', {name: 'Edit'}));
            await userEvent.click(screen.getByRole('button', {name: 'Done'}));

            expect(screen.queryByRole('button', {name: 'Bookmark menu'})).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Edit'})).toBeInTheDocument();
        });

        test('adds a link through the existing add flow', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState());

            await userEvent.click(screen.getByRole('button', {name: 'Edit'}));
            await userEvent.click(screen.getByRole('button', {name: 'Add a bookmark'}));
            await userEvent.click(await screen.findByRole('menuitem', {name: 'Add a link'}));

            await waitFor(() => {
                expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                    modalId: ModalIdentifiers.CHANNEL_BOOKMARK_CREATE,
                    dialogProps: expect.objectContaining({channelId: 'space1', bookmarkType: 'link'}),
                }));
            });
        });

        test('does not offer editing to people who cannot change bookmarks', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}));

            expect(screen.getAllByTestId('space-bookmark')).toHaveLength(2);
            expect(screen.queryByRole('button', {name: 'Edit'})).not.toBeInTheDocument();
        });

        test('invites the first bookmark when there are none and the person can add one', async () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({bookmarks: {}}));

            expect(screen.getByText('Save links and files that people in this space need often.')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Edit'})).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Add a bookmark'}));
            expect(await screen.findByRole('menuitem', {name: 'Add a link'})).toBeInTheDocument();
        });

        test('only says there are none when the person cannot add one', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({bookmarks: {}, permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]}));

            expect(screen.getByText('No bookmarks yet.')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Add a bookmark'})).not.toBeInTheDocument();
        });

        test('is left out when bookmarks are not licensed', () => {
            renderWithContext(<SpaceView channelId='space1'/>, buildState({licensed: false}));

            expect(screen.queryByRole('heading', {name: 'Bookmarks'})).not.toBeInTheDocument();
        });
    });
});
