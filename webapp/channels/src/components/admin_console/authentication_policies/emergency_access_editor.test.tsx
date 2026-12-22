// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {EmergencyAccessAccount} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {fireEvent, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import EmergencyAccessEditor from './emergency_access_editor';
import {testPolicy} from './test_data';

describe('EmergencyAccessEditor', () => {
    const policy = testPolicy({
        id: 'emerg',
        name: 'Emergency access',
        built_in: 'emergency_access',
        allowed_provider_ids: ['email', 'saml'],
        mfa_required: true,
        mfa_methods: ['totp'],
    });

    const accounts: EmergencyAccessAccount[] = [
        {user_id: 'u1', username: 'breakglass1', active: true, has_password: true, authenticator_app: true, ready: true},
        {user_id: 'u2', username: 'breakglass2', active: true, has_password: true, authenticator_app: false, ready: false},
    ];

    beforeEach(() => {
        jest.restoreAllMocks();
        jest.spyOn(Client4, 'getEmergencyAccessAccounts').mockResolvedValue(accounts);
    });

    test('renders locked password checkbox, not-ready warning, and one-time setup link modal for sysadmin', async () => {
        const issueSpy = jest.spyOn(Client4, 'issueEmergencySetupLink').mockResolvedValue({
            link: 'https://mm.example.com/login/emergency/setup?token=abc',
            expires_at: Date.now() + 900_000,
        });

        renderWithContext(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={true}
                siteUrl='https://mm.example.com'
            />,
        );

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
        renderWithContext(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={false}
                siteUrl='https://mm.example.com'
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('@breakglass1')).toBeInTheDocument();
        });

        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        expect(screen.queryByRole('button', {name: 'Create one-time setup link'})).not.toBeInTheDocument();
    });

    test('saves the mode, an account added by username and an account removed', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateEmergencyAccessPolicy').mockResolvedValue({...policy, mode: 'off'});
        jest.spyOn(Client4, 'getProfilesByUsernames').mockResolvedValue([{id: 'u3', username: 'breakglass3'} as any]);
        const onSaved = jest.fn();

        renderWithContext(
            <EmergencyAccessEditor
                policy={policy}
                isSystemAdmin={true}
                siteUrl='https://mm.example.com'
                onSaved={onSaved}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('@breakglass1')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByLabelText('Enable emergency access'));
        fireEvent.click(screen.getByRole('button', {name: 'Remove breakglass1'}));
        fireEvent.change(screen.getByLabelText('Username of the account to add'), {target: {value: '@breakglass3'}});
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith({
                mode: 'off',
                named_account_ids: ['u2', 'u3'],
                allowed_provider_ids: ['email', 'saml'],
            });
            expect(onSaved).toHaveBeenCalled();
        });
    });
});
