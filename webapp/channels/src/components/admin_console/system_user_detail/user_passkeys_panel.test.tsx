// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {Passkey} from '@mattermost/types/passkeys';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';

import UserPasskeysPanel from './user_passkeys_panel';

const passkeys: Passkey[] = [
    {id: 'pk1', user_id: 'u1', name: 'Laptop', create_at: Date.UTC(2025, 0, 15, 12), last_used_at: 0, credential_id: 'Y3JlZC1wazE', user_handle: 'aGFuZGxl'},
    {id: 'pk2', user_id: 'u1', name: 'Phone', create_at: Date.UTC(2025, 1, 20, 12), last_used_at: Date.UTC(2025, 2, 5, 12), credential_id: 'Y3JlZC1wazI', user_handle: 'aGFuZGxl'},
];

describe('UserPasskeysPanel', () => {
    let getPasskeys: jest.SpyInstance;
    let deletePasskey: jest.SpyInstance;

    beforeEach(() => {
        getPasskeys = jest.spyOn(Client4, 'getPasskeys').mockResolvedValue(passkeys);
        deletePasskey = jest.spyOn(Client4, 'deletePasskey').mockResolvedValue({status: 'OK'} as never);
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    const renderPanel = () => renderWithContext(
        <UserPasskeysPanel
            userId='u1'
            username='alice'
        />,
    );

    test('lists the user\'s passkeys with when each was added and last used', async () => {
        renderPanel();

        expect(await screen.findByText('Laptop')).toBeInTheDocument();
        expect(getPasskeys).toHaveBeenCalledWith('u1');
        expect(screen.getByText('Phone')).toBeInTheDocument();
        expect(screen.getByText(/Created Jan 15, 2025/)).toBeInTheDocument();
        expect(screen.getByText(/Never used/)).toBeInTheDocument();
        expect(screen.getByText(/Last used Mar 5, 2025/)).toBeInTheDocument();
    });

    test('says when the user has no passkeys', async () => {
        getPasskeys.mockResolvedValue([]);
        renderPanel();

        expect(await screen.findByText('This user has no passkeys.')).toBeInTheDocument();
    });

    test('shows the error when the list cannot be loaded', async () => {
        getPasskeys.mockRejectedValue(new Error('Load failed.'));
        renderPanel();

        expect(await screen.findByText('Load failed.')).toBeInTheDocument();
    });

    test('deletes the user\'s passkey after confirming, then reloads the list', async () => {
        renderPanel();
        await userEvent.click(await screen.findByRole('button', {name: 'Delete passkey Laptop'}));

        const dialog = await screen.findByRole('dialog');
        expect(within(dialog).getByText('alice will no longer be able to log in with "Laptop". Any session started with it will be logged out, and alice will be sent an email that it was removed, if email is set up.')).toBeInTheDocument();
        expect(deletePasskey).not.toHaveBeenCalled();

        getPasskeys.mockResolvedValue([passkeys[1]]);
        await userEvent.click(within(dialog).getByRole('button', {name: 'Delete'}));

        expect(deletePasskey).toHaveBeenCalledWith('u1', 'pk1');
        await waitFor(() => expect(screen.queryByText('Laptop')).not.toBeInTheDocument());
        expect(getPasskeys).toHaveBeenCalledTimes(2);
    });

    test('disables every Delete button until a delete and its reload finish', async () => {
        let finishDelete: () => void = () => {};
        deletePasskey.mockReturnValue(new Promise((resolve) => {
            finishDelete = () => resolve({status: 'OK'});
        }));
        renderPanel();
        await userEvent.click(await screen.findByRole('button', {name: 'Delete passkey Laptop'}));
        await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Delete'}));

        await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
        expect(screen.getByRole('button', {name: 'Delete passkey Laptop'})).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Delete passkey Phone'})).toBeDisabled();

        getPasskeys.mockResolvedValue([passkeys[1]]);
        finishDelete();

        await waitFor(() => expect(screen.queryByText('Laptop')).not.toBeInTheDocument());
        expect(screen.getByRole('button', {name: 'Delete passkey Phone'})).toBeEnabled();
    });

    test('cancelling the dialog deletes nothing', async () => {
        renderPanel();
        await userEvent.click(await screen.findByRole('button', {name: 'Delete passkey Laptop'}));
        await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Cancel'}));

        expect(deletePasskey).not.toHaveBeenCalled();
    });

    test('shows a refused delete\'s error and reloads, since the passkey may be gone', async () => {
        deletePasskey.mockRejectedValue(new Error('Unable to log out the sessions.'));
        renderPanel();
        await userEvent.click(await screen.findByRole('button', {name: 'Delete passkey Laptop'}));

        getPasskeys.mockResolvedValue([passkeys[1]]);
        await userEvent.click(within(await screen.findByRole('dialog')).getByRole('button', {name: 'Delete'}));

        expect(await screen.findByText('Unable to log out the sessions.')).toBeInTheDocument();
        await waitFor(() => expect(screen.queryByText('Laptop')).not.toBeInTheDocument());
    });
});
