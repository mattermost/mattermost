// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {navigateTo} from 'utils/browser_utils';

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
});
