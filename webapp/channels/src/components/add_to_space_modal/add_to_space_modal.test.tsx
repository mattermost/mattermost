// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Channel} from '@mattermost/types/channels';
import type {DeepPartial} from '@mattermost/types/utilities';

import {searchChannels} from 'mattermost-redux/actions/channels';
import {addSpaceChildren} from 'mattermost-redux/actions/spaces';
import Permissions from 'mattermost-redux/constants/permissions';

import {openModal} from 'actions/views/modals';

import NewChannelModal from 'components/new_channel_modal/new_channel_modal';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

import AddToSpaceModal from './index';

jest.mock('mattermost-redux/actions/channels', () => ({
    ...jest.requireActual('mattermost-redux/actions/channels'),
    searchChannels: jest.fn(),
    getChannelsMemberCount: jest.fn(() => () => Promise.resolve({data: true})),
}));

jest.mock('@mattermost/compass-ui/components/scrollbar', () => ({
    Scrollbar: ({children, className}: {children: React.ReactNode; className?: string}) => <div className={className}>{children}</div>,
}));

jest.mock('mattermost-redux/actions/spaces');

jest.mock('actions/views/modals', () => ({
    ...jest.requireActual('actions/views/modals'),
    openModal: jest.fn(() => ({type: 'OPEN_MODAL'})),
}));

function makeChannel(overrides: Partial<Channel>): Channel {
    return {
        id: 'id',
        team_id: 'team1',
        name: 'name',
        display_name: 'Name',
        type: 'O',
        delete_at: 0,
        space_id: '',
        ...overrides,
    } as Channel;
}

const channels: Channel[] = [
    makeChannel({id: 'space1', name: 'launch', display_name: 'Launch'}),
    makeChannel({id: 'space2', name: 'other-space', display_name: 'Other space'}),
    makeChannel({id: 'c_free', name: 'free', display_name: 'Free channel'}),
    makeChannel({id: 'c_free2', name: 'free2', display_name: 'Second free channel'}),
    makeChannel({id: 'c_in', name: 'in', display_name: 'Already here channel', space_id: 'space1'}),
    makeChannel({id: 'c_other', name: 'other', display_name: 'Elsewhere channel', space_id: 'space2'}),
    makeChannel({id: 'c_locked', name: 'locked', display_name: 'Locked channel', type: 'P'}),
    makeChannel({id: 'c_private_other', name: 'case-0417-soc', display_name: 'case-0417-soc', type: 'P', space_id: 'space2'}),
    makeChannel({id: 'c_private_in', name: 'case-0417-hr', display_name: 'case-0417-hr', type: 'P', space_id: 'space1'}),
    makeChannel({id: 'c_archived', name: 'archived', display_name: 'Archived channel', delete_at: 5}),
    makeChannel({id: 'dm1', name: 'me__you', display_name: 'You', type: 'D', team_id: ''}),
];

const publicFromServer = makeChannel({id: 'c_public', name: 'town-hall', display_name: 'Town hall'});

function buildState(): DeepPartial<GlobalState> {
    const byId: Record<string, Channel> = {};
    const members: Record<string, {channel_id: string; user_id: string; roles: string}> = {};
    for (const channel of channels) {
        byId[channel.id] = channel;
        members[channel.id] = {channel_id: channel.id, user_id: 'me', roles: 'channel_user'};
    }

    return {
        entities: {
            general: {config: {FeatureFlagSpaces: 'true'}},
            channels: {
                channels: byId,
                channelsInTeam: {team1: new Set(channels.filter((channel) => channel.team_id).map((channel) => channel.id))},
                myMembers: members,
                roles: {},
                channelsMemberCount: {c_free: 24, c_free2: 1},
            },
            spaces: {
                byTeam: {
                    team1: [
                        {id: 'space1', team_id: 'team1', name: 'launch', display_name: 'Launch', type: 'O', purpose: '', is_member: true},
                        {id: 'space2', team_id: 'team1', name: 'other-space', display_name: 'Other space', type: 'O', purpose: '', is_member: true},
                    ],
                },
            },
            teams: {
                currentTeamId: 'team1',
                myMembers: {team1: {roles: 'team_user'}},
                teams: {team1: {id: 'team1', name: 'team-one'}},
            },
            users: {
                currentUserId: 'me',
                profiles: {me: {id: 'me', roles: 'system_user', locale: 'en'}},
            },
            roles: {
                roles: {
                    channel_user: {permissions: []},
                    team_user: {permissions: []},
                    system_user: {permissions: [Permissions.MANAGE_PUBLIC_CHANNEL_PROPERTIES]},
                },
            },
        },
    };
}

describe('components/add_to_space_modal', () => {
    const onExited = jest.fn();

    const renderModal = (state = buildState()) => renderWithContext(
        <AddToSpaceModal
            spaceId='space1'
            onExited={onExited}
        />,
        state,
    );

    beforeEach(() => {
        jest.clearAllMocks();
        (searchChannels as jest.Mock).mockReturnValue(() => Promise.resolve({data: [publicFromServer]}));
    });

    test('names the space in the title and explains that access does not change', () => {
        renderModal();

        expect(screen.getByRole('heading', {name: 'Add to Launch'})).toBeInTheDocument();
        expect(screen.getByText("Adding something doesn't change who can open it. People in this space who can't open an item won't see it here.")).toBeInTheDocument();
        expect(screen.getByLabelText('Find channels, boards and runs')).toBeInTheDocument();
    });

    test('offers only channels that can be added: no spaces, direct messages, archived channels or the space itself', () => {
        renderModal();

        const list = screen.getByRole('list', {name: 'Items to add'});
        const names = within(list).getAllByRole('checkbox').map((checkbox) => checkbox.closest('label')?.textContent);

        expect(names).toHaveLength(7);
        expect(within(list).getByText('Free channel')).toBeInTheDocument();
        expect(within(list).queryByText('Launch')).not.toBeInTheDocument();
        expect(within(list).queryByText('Other space')).not.toBeInTheDocument();
        expect(within(list).queryByText('You')).not.toBeInTheDocument();
        expect(within(list).queryByText('Archived channel')).not.toBeInTheDocument();
    });

    test('lists channels that are already in a space as disabled rows that say which space', () => {
        renderModal();

        const list = screen.getByRole('list', {name: 'Items to add'});

        const privateInOther = within(list).getByRole('checkbox', {name: /case-0417-soc/});
        expect(privateInOther).toBeDisabled();
        expect(privateInOther.closest('label')).toHaveTextContent('Already in Other space');

        const privateInThis = within(list).getByRole('checkbox', {name: /case-0417-hr/});
        expect(privateInThis).toBeDisabled();
        expect(privateInThis.closest('label')).toHaveTextContent('Already in this space');
    });

    test('shows the kind and the member count under a row that can be added', () => {
        renderModal();

        expect(screen.getByText('Channel · 24 members')).toBeInTheDocument();
        expect(screen.getByText('Channel · 1 member')).toBeInTheDocument();
    });

    test('dims and explains rows that cannot be added', () => {
        renderModal();

        const inSpace = screen.getByRole('checkbox', {name: /Already here channel/});
        expect(inSpace).toBeDisabled();
        expect(inSpace.closest('label')).toHaveTextContent('Already in this space');

        const elsewhere = screen.getByRole('checkbox', {name: /Elsewhere channel/});
        expect(elsewhere).toBeDisabled();
        expect(elsewhere.closest('label')).toHaveTextContent('Already in Other space');

        const locked = screen.getByRole('checkbox', {name: /Locked channel/});
        expect(locked).toBeDisabled();
        expect(locked.closest('label')).toHaveTextContent("You can't manage this, so you can't add it");

        expect(screen.getByRole('checkbox', {name: /Free channel/})).toBeEnabled();
    });

    test('falls back to "another space" when the other space has no summary', () => {
        const state = buildState();
        state.entities!.spaces!.byTeam!.team1 = [state.entities!.spaces!.byTeam!.team1![0]!];
        renderModal(state);

        expect(screen.getByRole('checkbox', {name: /Elsewhere channel/}).closest('label')).toHaveTextContent('Already in another space');
    });

    test('lists the rows that can be added before the ones that cannot', () => {
        renderModal();

        const rows = within(screen.getByRole('list', {name: 'Items to add'})).getAllByRole('checkbox');
        expect(rows.slice(0, 2).map((row) => row.closest('label')?.textContent)).toEqual([
            expect.stringContaining('Free channel'),
            expect.stringContaining('Second free channel'),
        ]);
        expect(rows.slice(2).every((row) => (row as HTMLInputElement).disabled)).toBe(true);
    });

    test('enables Add once something is selected and counts the selection', async () => {
        renderModal();

        expect(screen.getByRole('button', {name: 'Add'})).toBeDisabled();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        expect(screen.getByRole('button', {name: 'Add 1'})).toBeEnabled();

        await userEvent.click(screen.getByRole('checkbox', {name: /Second free channel/}));
        expect(screen.getByRole('button', {name: 'Add 2'})).toBeEnabled();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        expect(screen.getByRole('button', {name: 'Add 1'})).toBeEnabled();
    });

    test('adds the selection to the space and closes when everything was added', async () => {
        (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve({data: [
            {channel_id: 'c_free'},
            {channel_id: 'c_free2'},
        ]}));
        renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        await userEvent.click(screen.getByRole('checkbox', {name: /Second free channel/}));
        await userEvent.click(screen.getByRole('button', {name: 'Add 2'}));

        await waitFor(() => {
            expect(addSpaceChildren).toHaveBeenCalledWith('space1', ['c_free', 'c_free2']);
        });
        await waitFor(() => {
            expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
        });
    });

    test('stays open on partial failure, explains each failed row and unchecks the ones that were added', async () => {
        (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve({data: [
            {channel_id: 'c_free'},
            {channel_id: 'c_free2', error: 'api.space.child.no_permission'},
        ]}));
        renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        await userEvent.click(screen.getByRole('checkbox', {name: /Second free channel/}));
        await userEvent.click(screen.getByRole('button', {name: 'Add 2'}));

        expect(await screen.findByRole('alert')).toHaveTextContent("1 item couldn't be added");
        expect(screen.getByRole('checkbox', {name: /Second free channel/}).closest('label')).toHaveTextContent("You can't manage this, so you can't add it");
        expect(screen.getByRole('checkbox', {name: /Second free channel/})).toBeChecked();
        expect(screen.getByRole('checkbox', {name: /^Free channel/})).not.toBeChecked();
        expect(screen.getByRole('button', {name: 'Add 1'})).toBeEnabled();
        expect(screen.getByRole('dialog')).toBeInTheDocument();
    });

    test.each([
        ['api.space.child.not_found', 'This item no longer exists'],
        ['api.space.child_in_other_space', 'This item is already in another space'],
        ['app.space.validate_child.child_is_space.app_error', "A space can't be added to another space"],
        ['something.unknown', "Couldn't add this item. Try again."],
    ])('words the server error %s for people', async (errorId, expected) => {
        (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve({data: [{channel_id: 'c_free', error: errorId}]}));
        renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        await userEvent.click(screen.getByRole('button', {name: 'Add 1'}));

        await waitFor(() => {
            expect(screen.getByRole('checkbox', {name: /^Free channel/}).closest('label')).toHaveTextContent(expected);
        });
    });

    test('shows an error and keeps the selection when the request fails', async () => {
        (addSpaceChildren as jest.Mock).mockReturnValue(() => Promise.resolve({error: {message: 'boom'}}));
        renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        await userEvent.click(screen.getByRole('button', {name: 'Add 1'}));

        expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't add to this space. Try again.");
        expect(screen.getByRole('checkbox', {name: /^Free channel/})).toBeChecked();
    });

    test('locks the rows while the add is in flight and unlocks them when the request fails', async () => {
        let finish: (value: unknown) => void = () => {};
        (addSpaceChildren as jest.Mock).mockReturnValue(() => new Promise((resolve) => {
            finish = resolve;
        }));
        renderModal();

        await userEvent.click(screen.getByRole('checkbox', {name: /^Free channel/}));
        expect(screen.getByRole('checkbox', {name: /Second free channel/})).toBeEnabled();

        await userEvent.click(screen.getByRole('button', {name: 'Add 1'}));

        await waitFor(() => {
            expect(screen.getByRole('checkbox', {name: /^Free channel/})).toBeDisabled();
        });
        expect(screen.getByRole('checkbox', {name: /Second free channel/})).toBeDisabled();
        expect(screen.getByRole('checkbox', {name: /^Free channel/})).toBeChecked();

        await act(async () => {
            finish({error: {message: 'boom'}});
        });

        expect(await screen.findByRole('alert')).toHaveTextContent("Couldn't add to this space. Try again.");
        expect(screen.getByRole('checkbox', {name: /^Free channel/})).toBeEnabled();
        expect(screen.getByRole('checkbox', {name: /Second free channel/})).toBeEnabled();
    });

    test('narrows your own channels as you type and searches public channels on the server', async () => {
        renderModal();

        await userEvent.type(screen.getByLabelText('Find channels, boards and runs'), 'town');

        await waitFor(() => {
            expect(searchChannels).toHaveBeenCalledWith('team1', 'town');
        });
        expect(searchChannels).toHaveBeenCalledTimes(1);

        const list = await screen.findByRole('list', {name: 'Items to add'});
        expect(within(list).getAllByRole('checkbox')).toHaveLength(1);
        expect(within(list).getByRole('checkbox', {name: /Town hall/})).toBeEnabled();
    });

    test('lists a public channel the user has not joined as disabled when the server search finds it inside another space', async () => {
        (searchChannels as jest.Mock).mockReturnValue(() => Promise.resolve({data: [
            makeChannel({id: 'c_unjoined', name: 'town-archive', display_name: 'Town archive', space_id: 'space2'}),
            publicFromServer,
        ]}));
        renderModal();

        await userEvent.type(screen.getByLabelText('Find channels, boards and runs'), 'town');

        const unjoined = await screen.findByRole('checkbox', {name: /Town archive/});
        expect(unjoined).toBeDisabled();
        expect(unjoined.closest('label')).toHaveTextContent('Already in Other space');
        expect(screen.getByRole('checkbox', {name: /Town hall/})).toBeEnabled();
    });

    test('never offers spaces, direct messages or private channels from a server search', async () => {
        (searchChannels as jest.Mock).mockReturnValue(() => Promise.resolve({data: [
            makeChannel({id: 'space2', display_name: 'Other space', name: 'other-space'}),
            makeChannel({id: 'dm_found', display_name: 'Other space DM', name: 'a__b', type: 'D'}),
            makeChannel({id: 'private_found', display_name: 'Other space private', name: 'p', type: 'P'}),
            makeChannel({id: 'archived_found', display_name: 'Other space archived', name: 'q', delete_at: 3}),
        ]}));
        renderModal();

        await userEvent.type(screen.getByLabelText('Find channels, boards and runs'), 'other');

        await waitFor(() => {
            expect(searchChannels).toHaveBeenCalled();
        });

        // Only the member's own "Elsewhere channel" (name "other") matches and it is explained, not offered.
        const list = await screen.findByRole('list', {name: 'Items to add'});
        expect(within(list).getAllByRole('checkbox')).toHaveLength(1);
        expect(within(list).queryByText('Other space')).not.toBeInTheDocument();
        expect(within(list).queryByText('Other space DM')).not.toBeInTheDocument();
        expect(within(list).queryByText('Other space private')).not.toBeInTheDocument();
        expect(within(list).queryByText('Other space archived')).not.toBeInTheDocument();
    });

    test('says so when nothing matches', async () => {
        (searchChannels as jest.Mock).mockReturnValue(() => Promise.resolve({data: []}));
        renderModal();

        await userEvent.type(screen.getByLabelText('Find channels, boards and runs'), 'zzz');

        expect(await screen.findByText('No channels, boards or runs found')).toBeInTheDocument();
    });

    test('creates a new channel inside the space from the Create new control', async () => {
        renderModal();

        await userEvent.click(screen.getByRole('button', {name: 'Create new'}));
        await userEvent.click(await screen.findByRole('menuitem', {name: 'New channel'}));

        await waitFor(() => {
            expect(openModal).toHaveBeenCalledWith({
                modalId: ModalIdentifiers.NEW_CHANNEL_MODAL,
                dialogType: NewChannelModal,
                dialogProps: {spaceId: 'space1'},
            });
        });
    });

    test('lists an item registered by a plugin after New channel and calls it with the space and its team', async () => {
        const action = jest.fn();
        const state = buildState();
        state.plugins = {
            components: {
                AddToSpaceCreateAction: [
                    {id: 'board-action', pluginId: 'boards', text: 'New board', icon: <i className='icon-product-boards'/>, action},
                ],
            },
        } as unknown as GlobalState['plugins'];
        renderModal(state);

        await userEvent.click(screen.getByRole('button', {name: 'Create new'}));
        const items = await screen.findAllByRole('menuitem');
        expect(items.map((item) => item.textContent)).toEqual(['New channel', 'New board']);

        await userEvent.click(screen.getByRole('menuitem', {name: 'New board'}));

        await waitFor(() => expect(action).toHaveBeenCalledTimes(1));
        expect(action).toHaveBeenCalledWith('space1', 'team1');
    });
});
