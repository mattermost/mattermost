// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, render, screen, waitFor} from '@testing-library/react';
import React from 'react';
import {IntlProvider} from 'react-intl';

import type {AuthenticationPolicy, EmergencyAccessAccount} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import EmergencyAccessEditor from './emergency_access_editor';

const wrap = (ui: React.ReactElement) => (
    <IntlProvider locale='en'>
        {ui}
    </IntlProvider>
);

describe('EmergencyAccessEditor', () => {
    const policy: AuthenticationPolicy = {
        id: 'emerg',
        name: 'Emergency access',
        built_in: 'emergency_access',
        mode: 'enforced',
        position: 0,
        mfa_required: true,
    };

    const accounts: EmergencyAccessAccount[] = [
        {user_id: 'u1', username: 'breakglass1', email: 'bg1@example.com', has_password: true, has_second_step: true, ready: true},
        {user_id: 'u2', username: 'breakglass2', email: 'bg2@example.com', has_password: true, has_second_step: false, ready: false},
    ];

    beforeEach(() => {
        jest.restoreAllMocks();
        jest.spyOn(Client4, 'getEmergencyAccessAccounts').mockResolvedValue(accounts);
    });

    test('renders locked password checkbox, not-ready warning, and one-time setup link modal for sysadmin', async () => {
        const issueSpy = jest.spyOn(Client4, 'issueEmergencySetupLink').mockResolvedValue({
            url: 'https://mm.example.com/login/emergency/setup?token=abc',
            expires_at: Date.now() + 900_000,
        });

        render(wrap(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={true}
                siteUrl='https://mm.example.com'
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('@breakglass2')).toBeInTheDocument();
        });

        expect(screen.getByLabelText('Username and password')).toBeDisabled();
        expect(screen.getByLabelText('Username and password')).toBeChecked();
        expect(screen.getByLabelText('Direct sign-in link')).toHaveValue('https://mm.example.com/login/emergency');
        expect(screen.getByRole('alert')).toHaveTextContent('1 emergency account is not ready');

        fireEvent.click(screen.getByRole('button', {name: 'Create one-time setup link'}));
        await waitFor(() => {
            expect(issueSpy).toHaveBeenCalledWith('u2');
            expect(screen.getByTestId('emergency-setup-link-url')).toHaveTextContent('https://mm.example.com/login/emergency/setup?token=abc');
        });
    });

    test('is read-only for delegated admins', async () => {
        render(wrap(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={false}
                siteUrl='https://mm.example.com'
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('@breakglass1')).toBeInTheDocument();
        });

        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        expect(screen.queryByRole('button', {name: 'Create one-time setup link'})).not.toBeInTheDocument();
    });

    test('saves updated mode and added emergency account ID for system admins', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateEmergencyAccessPolicy').mockResolvedValue({...policy, mode: 'off'});
        const onSaved = jest.fn();

        render(wrap(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={true}
                siteUrl='https://mm.example.com'
                onSaved={onSaved}
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('@breakglass1')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByLabelText('Enable emergency access'));
        fireEvent.change(screen.getByLabelText('Add emergency account user ID'), {target: {value: 'u3'}});
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith({
                mode: 'off',
                named_account_ids: ['u1', 'u2', 'u3'],
            });
            expect(onSaved).toHaveBeenCalled();
        });
    });
});
