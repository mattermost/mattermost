// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {navigateTo} from 'utils/browser_utils';

import EmergencySetup from './emergency_setup';
import EmergencySignIn from './emergency_sign_in';
import SecondStep from './second_step';

// The pages read and rewrite the URL, so they need the real router.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

jest.mock('utils/browser_utils', () => ({
    navigateTo: jest.fn(),
}));

describe('multi-provider sign-in pages', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
        jest.mocked(navigateTo).mockClear();
    });

    test('a second step follows the redirect the server gives, with the client token taken out of the URL', async () => {
        jest.spyOn(Client4, 'getPendingSignIn').mockResolvedValue({purpose: 'second_step', desktop: true, expires_at: 1});
        const complete = jest.spyOn(Client4, 'completePendingSignIn').mockResolvedValue({redirect_url: 'https://mm.example.com/login/desktop?server_token=s'});
        const history = createMemoryHistory({initialEntries: ['/login/second_step?client_token=secret']});

        renderWithContext(<SecondStep/>, {}, {history});

        await userEvent.type(await screen.findByLabelText('Authenticator code'), '123 456');
        expect(history.location.search).toBe('');
        await userEvent.click(screen.getByRole('button', {name: 'Continue'}));

        await waitFor(() => expect(navigateTo).toHaveBeenCalledWith('https://mm.example.com/login/desktop?server_token=s'));
        expect(complete).toHaveBeenCalledWith('123456', 'secret');
    });

    test('a second step shows the authenticator app set-up, and a wrong code can be corrected', async () => {
        jest.spyOn(Client4, 'getPendingSignIn').mockResolvedValue({purpose: 'setup', desktop: false, expires_at: 1});
        jest.spyOn(Client4, 'generatePendingSignInMfaSecret').mockResolvedValue({secret: 'BASE32', qr_code: 'ZmFrZQ=='});
        jest.spyOn(Client4, 'completePendingSignIn').mockRejectedValue(new Error('Invalid code'));

        renderWithContext(<SecondStep/>);

        expect(await screen.findByAltText('QR code for your authenticator app')).toBeInTheDocument();
        expect(screen.getByText('BASE32')).toBeInTheDocument();
        await userEvent.type(screen.getByLabelText('Authenticator code'), '1');
        await userEvent.click(screen.getByRole('button', {name: 'Continue'}));

        expect(await screen.findByRole('alert')).toHaveTextContent('Invalid code');
        expect(screen.getByRole('button', {name: 'Continue'})).toBeEnabled();
        expect(navigateTo).not.toHaveBeenCalled();
    });

    test('an expired sign-in offers a way back instead of a code field', async () => {
        jest.spyOn(Client4, 'getPendingSignIn').mockRejectedValue(new Error('Expired'));

        renderWithContext(<SecondStep/>);

        expect(await screen.findByRole('alert')).toHaveTextContent('Expired');
        expect(screen.queryByLabelText('Authenticator code')).not.toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Back to sign-in'})).toHaveAttribute('href', '/login');
    });

    test('emergency sign-in sends all three values and opens the app', async () => {
        const login = jest.spyOn(Client4, 'loginEmergency').mockResolvedValue({} as any);

        renderWithContext(<EmergencySignIn/>);
        await userEvent.type(screen.getByLabelText('Username or email'), 'bg1');
        await userEvent.type(screen.getByLabelText('Password'), 'secret');
        await userEvent.type(screen.getByLabelText('Authenticator code'), '654321');
        await userEvent.click(screen.getByRole('button', {name: 'Sign in'}));

        await waitFor(() => expect(navigateTo).toHaveBeenCalledWith('/'));
        expect(login).toHaveBeenCalledWith('bg1', 'secret', '654321');
    });

    test('emergency setup spends the link only when asked, then confirms the code', async () => {
        const redeem = jest.spyOn(Client4, 'redeemEmergencySetupLink').mockResolvedValue({
            secret: 'BASE32',
            qr_code: 'ZmFrZQ==',
            confirm_token: 'ctok',
            confirm_expires_at: 1,
        });
        const confirm = jest.spyOn(Client4, 'confirmEmergencySetup').mockResolvedValue({status: 'OK'});
        const history = createMemoryHistory({initialEntries: ['/login/emergency/setup?token=tok1']});

        renderWithContext(<EmergencySetup/>, {}, {history});
        expect(history.location.search).toBe('');
        expect(redeem).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Start setup'}));
        expect(redeem).toHaveBeenCalledWith('tok1');
        await userEvent.type(await screen.findByLabelText('Authenticator code'), '111222');
        await userEvent.click(screen.getByRole('button', {name: 'Confirm'}));

        expect(await screen.findByRole('link', {name: 'Go to emergency access sign-in'})).toHaveAttribute('href', '/login/emergency');
        expect(confirm).toHaveBeenCalledWith('ctok', '111222');
    });
});
