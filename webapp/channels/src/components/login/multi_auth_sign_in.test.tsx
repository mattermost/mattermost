// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {IntlProvider} from 'react-intl';
import {fireEvent, render, screen, waitFor} from '@testing-library/react';

import {Client4} from 'mattermost-redux/client';

import {
    EmergencyLoginForm,
    EmergencySetupPage,
    PendingSsoSecondStep,
    SignInRefusalBanner,
} from './multi_auth_sign_in';

const wrap = (ui: React.ReactElement) => (
    <IntlProvider locale='en'>
        {ui}
    </IntlProvider>
);

describe('Release 1A sign-in flows', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('PendingSsoSecondStep completes second step', async () => {
        jest.spyOn(Client4, 'getPendingSignIn').mockResolvedValue({purpose: 'second_step'});
        const completeSpy = jest.spyOn(Client4, 'completePendingSignIn').mockResolvedValue({} as any);
        const onComplete = jest.fn();

        render(wrap(<PendingSsoSecondStep onComplete={onComplete}/>));
        await waitFor(() => {
            expect(screen.getByText('Enter verification code')).toBeInTheDocument();
        });

        fireEvent.change(screen.getByLabelText('Verification code'), {target: {value: '123456'}});
        fireEvent.click(screen.getByRole('button', {name: 'Continue'}));
        await waitFor(() => {
            expect(completeSpy).toHaveBeenCalledWith('123456', '');
            expect(onComplete).toHaveBeenCalled();
        });
    });

    test('EmergencyLoginForm submits credentials and TOTP code', async () => {
        const loginSpy = jest.spyOn(Client4, 'loginEmergency').mockResolvedValue({} as any);
        const onSuccess = jest.fn();

        render(wrap(<EmergencyLoginForm onSuccess={onSuccess}/>));
        fireEvent.change(screen.getByLabelText('Username or email'), {target: {value: 'bg1'}});
        fireEvent.change(screen.getByLabelText('Password'), {target: {value: 'secret'}});
        fireEvent.change(screen.getByLabelText('Authenticator code'), {target: {value: '654321'}});
        fireEvent.click(screen.getByRole('button', {name: 'Sign in'}));

        await waitFor(() => {
            expect(loginSpy).toHaveBeenCalledWith('bg1', 'secret', '654321');
            expect(onSuccess).toHaveBeenCalled();
        });
    });

    test('EmergencySetupPage redeems token and confirms TOTP setup', async () => {
        jest.spyOn(Client4, 'redeemEmergencySetupLink').mockResolvedValue({
            secret: 'BASE32',
            qr_code: 'ZmFrZQ==',
            confirm_token: 'ctok',
        });
        const confirmSpy = jest.spyOn(Client4, 'confirmEmergencySetup').mockResolvedValue({status: 'OK'});
        const onComplete = jest.fn();

        render(wrap(
            <EmergencySetupPage
                token='tok1'
                onComplete={onComplete}
            />,
        ));
        await waitFor(() => {
            expect(screen.getByAltText('Emergency authenticator QR code')).toBeInTheDocument();
        });

        fireEvent.change(screen.getByLabelText('Authenticator code'), {target: {value: '111222'}});
        fireEvent.click(screen.getByRole('button', {name: 'Confirm setup'}));
        await waitFor(() => {
            expect(confirmSpy).toHaveBeenCalledWith('ctok', '111222');
            expect(onComplete).toHaveBeenCalled();
        });
    });

    test('SignInRefusalBanner renders unmasked refusal message', () => {
        render(wrap(
            <SignInRefusalBanner
                errorId='api.user.login.session_limit_reached.app_error'
                message='You have reached the maximum number of active sessions.'
            />,
        ));
        expect(screen.getByTestId('sign-in-refusal-banner')).toHaveTextContent('maximum number of active sessions');
    });
});
