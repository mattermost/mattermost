// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {DeepPartial} from '@mattermost/types/utilities';

import {createSpace} from 'mattermost-redux/actions/spaces';
import Permissions from 'mattermost-redux/constants/permissions';

import {closeModal, openModal} from 'actions/views/modals';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

import NewSpaceModal from './index';

jest.mock('actions/views/channel', () => ({
    switchToChannel: jest.fn((channel) => ({type: 'SWITCH_TO_CHANNEL', channel})),
}));

jest.mock('actions/views/modals', () => ({
    closeModal: jest.fn((id) => ({type: 'CLOSE_MODAL', modalId: id})),
    openModal: jest.fn(() => ({type: 'OPEN_MODAL'})),
}));

jest.mock('mattermost-redux/actions/spaces');

describe('components/new_space_modal', () => {
    const initialState: DeepPartial<GlobalState> = {
        entities: {
            general: {config: {UseAnonymousURLs: 'false', FeatureFlagSpaces: 'true'}},
            channels: {
                currentChannelId: 'current_channel_id',
                channels: {current_channel_id: {id: 'current_channel_id', display_name: 'Current channel', name: 'current_channel'}},
                roles: {current_channel_id: new Set(['channel_user'])},
            },
            teams: {
                currentTeamId: 'current_team_id',
                myMembers: {current_team_id: {roles: 'team_user'}},
                teams: {current_team_id: {id: 'current_team_id', name: 'current-team'}},
            },
            users: {
                currentUserId: 'current_user_id',
                profiles: {current_user_id: {roles: 'system_user'}},
            },
            roles: {
                roles: {
                    channel_user: {permissions: []},
                    team_user: {permissions: [Permissions.CREATE_PUBLIC_CHANNEL, Permissions.CREATE_PRIVATE_CHANNEL]},
                    system_user: {permissions: []},
                },
            },
        },
    };

    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('words everything as a space', () => {
        renderWithContext(<NewSpaceModal/>, initialState);

        expect(screen.getByRole('heading', {name: 'Create a new space'})).toBeInTheDocument();
        expect(screen.getByPlaceholderText('Enter a name for your new space')).toBeInTheDocument();
        expect(screen.getByText('Space name')).toBeInTheDocument();
        expect(screen.getByLabelText('Description')).toBeInTheDocument();
        expect(screen.getByText('Shown at the top of the space.')).toBeInTheDocument();
        expect(screen.queryByText(/browsing/i)).not.toBeInTheDocument();
        expect(screen.getByText('Anyone on the team can find and join')).toBeInTheDocument();
        expect(screen.getByText('Only invited members')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Create space'})).toBeDisabled();
        expect(screen.queryByText(/channel/i)).not.toBeInTheDocument();
    });

    test('shows the URL of the space as it is typed', async () => {
        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');

        expect(screen.getByTestId('urlInputLabel')).toHaveTextContent('/current-team/spaces/incident-response');
    });

    test('creates the space, goes to it and opens the add to space modal', async () => {
        const created = {id: 'new_space_id', name: 'incident-response', display_name: 'Incident Response', team_id: 'current_team_id', type: 'O'};
        (createSpace as jest.Mock).mockReturnValue(() => Promise.resolve({data: created}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');
        await userEvent.type(screen.getByLabelText('Description'), 'Where we run incidents');
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        await waitFor(() => {
            expect(createSpace).toHaveBeenCalledWith('current_team_id', {
                team_id: 'current_team_id',
                name: 'incident-response',
                display_name: 'Incident Response',
                purpose: 'Where we run incidents',
                type: 'O',
            });
        });

        await waitFor(() => {
            expect(openModal).toHaveBeenCalledWith(expect.objectContaining({
                modalId: ModalIdentifiers.ADD_TO_SPACE,
                dialogProps: {spaceId: 'new_space_id'},
            }));
        });
        expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_SPACE_MODAL);
    });

    test('creates a private space when chosen', async () => {
        (createSpace as jest.Mock).mockReturnValue(() => Promise.resolve({data: {id: 'new_space_id'}}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Secrets');
        await userEvent.click(screen.getByText('Private space'));
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        await waitFor(() => {
            expect(createSpace).toHaveBeenCalledWith('current_team_id', expect.objectContaining({type: 'P'}));
        });
    });

    test('stays open and shows a space-worded error when the URL is taken', async () => {
        (createSpace as jest.Mock).mockReturnValue(() => Promise.resolve({error: {server_error_id: 'store.sql_channel.save_channel.exists.app_error', message: 'exists'}}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        expect(await screen.findByText('A space with that URL already exists')).toBeInTheDocument();
        expect(openModal).not.toHaveBeenCalled();
        expect(closeModal).not.toHaveBeenCalled();
    });

    test('lets the person try again after a request error, and clears the error when retrying', async () => {
        (createSpace as jest.Mock).
            mockReturnValueOnce(() => Promise.resolve({error: {message: 'Network down'}})).
            mockReturnValueOnce(() => Promise.resolve({data: {id: 'space_id', name: 'incident-response'}}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        expect(await screen.findByText('Network down')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Create space'})).toBeEnabled();

        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        await waitFor(() => {
            expect(createSpace).toHaveBeenCalledTimes(2);
        });
        await waitFor(() => {
            expect(closeModal).toHaveBeenCalledWith(ModalIdentifiers.NEW_SPACE_MODAL);
        });
        expect(screen.queryByText('Network down')).not.toBeInTheDocument();
    });

    test('clears a request error when the name is edited', async () => {
        (createSpace as jest.Mock).mockReturnValue(() => Promise.resolve({error: {message: 'Network down'}}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));
        expect(await screen.findByText('Network down')).toBeInTheDocument();

        await userEvent.type(screen.getByRole('textbox', {name: /name/i}), '2');

        expect(screen.queryByText('Network down')).not.toBeInTheDocument();
    });

    test('keeps blocking submission while a field error from the server stands', async () => {
        (createSpace as jest.Mock).mockReturnValue(() => Promise.resolve({error: {server_error_id: 'store.sql_channel.save_channel.exists.app_error', message: 'exists'}}));

        renderWithContext(<NewSpaceModal/>, initialState);

        await userEvent.type(screen.getByPlaceholderText('Enter a name for your new space'), 'Incident Response');
        await userEvent.click(screen.getByRole('button', {name: 'Create space'}));

        expect(await screen.findByText('A space with that URL already exists')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Create space'})).toBeDisabled();
    });
});
