// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Client4} from 'mattermost-redux/client';

import {testPolicy, testSignInEvent} from 'components/admin_console/authentication_policies/test_data';

import {fireEvent, renderWithContext, screen, waitFor} from 'tests/react_testing_utils';

import {ConfigDriftBanner, OidcIdTokenWarningBanner} from './auth_status_banners';
import SignInLogPage from './sign_in_log';

describe('Sign-in Log, MFA toggle, config-drift & OIDC warning banners', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('SignInLogPage renders events, resolves usernames and policy names with fallbacks, filters, and CSV export link', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue([
            testPolicy({id: 'p1', name: 'Admins'}),
            testPolicy({id: 'ro1', name: 'Contractors', mode: 'report_only'}),
        ]);
        const profilesSpy = jest.spyOn(Client4, 'getProfilesByIds').mockResolvedValue([
            {id: 'u1', username: 'm.chen'} as any,
        ]);
        const logSpy = jest.spyOn(Client4, 'getSignInLog').mockResolvedValue([
            testSignInEvent({id: 'e1', user_id: 'u1', provider_id: 'openid', policy_id: 'p1', report_only: [{policy_id: 'ro1', result: 'refused'}]}),
            testSignInEvent({id: 'e2', count: 7, result: 'refused', reason: 'policy_denied', user_id: 'u_deleted', provider_id: 'email', policy_id: 'p_deleted'}),
            testSignInEvent({id: 'e3', event_type: 'emergency_setup_issued', user_id: ''}),
        ]);

        renderWithContext(<SignInLogPage/>);

        await waitFor(() => {
            expect(screen.getByText('@m.chen')).toBeInTheDocument();
            expect(screen.getByText('Admins')).toBeInTheDocument();
            expect(screen.getByText('OpenID Connect')).toBeInTheDocument();
            expect(screen.getByTestId('report-only-ro1')).toHaveTextContent('Contractors: would be refused');
        });
        expect(profilesSpy).toHaveBeenCalledWith(['u1', 'u_deleted']);
        expect(screen.getByText('Deleted user')).toBeInTheDocument();
        expect(screen.getByText('Deleted policy')).toBeInTheDocument();
        expect(screen.getByText('Unknown account')).toBeInTheDocument();
        expect(screen.queryByText('u_deleted')).not.toBeInTheDocument();
        expect(screen.queryByText('p_deleted')).not.toBeInTheDocument();
        expect(screen.getByText('policy_denied')).toBeInTheDocument();
        expect(screen.getByText(/^7 times, last /)).toBeInTheDocument();
        expect(screen.getByText('Emergency setup link created')).toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Export CSV'}).getAttribute('href')).toContain('format=csv');

        fireEvent.click(screen.getByLabelText('Filter by result'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refused'}));
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({result: 'refused'}));
        });

        fireEvent.click(screen.getByLabelText('Filter by provider'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'OpenID Connect'}));
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({provider_id: 'openid'}));
        });

        fireEvent.click(screen.getByLabelText('Filter by policy'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Admins'}));
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({policy_id: 'p1'}));
        });
    });

    test('SignInLogPage pages through the log, and starts over when a filter changes', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue([]);
        jest.spyOn(Client4, 'getProfilesByIds').mockResolvedValue([]);
        const logSpy = jest.spyOn(Client4, 'getSignInLog').mockImplementation(async (filter) => (
            Array.from({length: filter?.page ? 1 : 100}, (_, i) => testSignInEvent({id: `e${i}`}))
        ));

        renderWithContext(<SignInLogPage/>);

        await waitFor(() => expect(screen.getByRole('button', {name: 'Next'})).toBeEnabled());
        expect(screen.getByRole('button', {name: 'Previous'})).toBeDisabled();
        fireEvent.click(screen.getByRole('button', {name: 'Next'}));
        await waitFor(() => expect(screen.getByRole('button', {name: 'Next'})).toBeDisabled());
        expect(logSpy).toHaveBeenLastCalledWith(expect.objectContaining({page: 1}));

        fireEvent.click(screen.getByLabelText('Filter by event'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Sign-in'}));
        await waitFor(() => expect(logSpy).toHaveBeenLastCalledWith(expect.objectContaining({page: 0, event_type: 'sign_in'})));
    });

    test('SignInLogPage renders error notice when loading fails', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockRejectedValue(new Error('policies failed'));
        jest.spyOn(Client4, 'getSignInLog').mockRejectedValue(new Error('load failed'));
        renderWithContext(<SignInLogPage/>);
        await waitFor(() => {
            expect(screen.getByRole('alert')).toHaveTextContent('load failed');
        });
    });

    test('ConfigDriftBanner and OidcIdTokenWarningBanner render warnings when present', async () => {
        jest.spyOn(Client4, 'getCopiedSettingsStatus').mockResolvedValue({
            copied_keys: ['ServiceSettings.SessionLengthWebInHours'],
            drifted_keys: ['ServiceSettings.SessionLengthWebInHours'],
            copied_at: 1000,
        });
        jest.spyOn(Client4, 'getOIDCIDTokenWarnings').mockResolvedValue({
            failed: 3,
            unverifiable: 1,
        });

        renderWithContext(
            <>
                <ConfigDriftBanner/>
                <OidcIdTokenWarningBanner/>
            </>,
        );

        await waitFor(() => {
            const alerts = screen.getAllByRole('alert');
            expect(alerts).toHaveLength(2);
            expect(alerts[0]).toHaveTextContent('ServiceSettings.SessionLengthWebInHours');
            expect(alerts[1]).toHaveTextContent('3 failed, 1 unverifiable');
        });
    });
});
