// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, render, screen, waitFor} from '@testing-library/react';
import React from 'react';
import {IntlProvider} from 'react-intl';

import {Client4} from 'mattermost-redux/client';

import {AskMfaAfterSsoToggle, ConfigDriftBanner, OidcIdTokenWarningBanner} from './auth_status_banners';
import SignInLogPage from './sign_in_log';

const wrap = (ui: React.ReactElement) => (
    <IntlProvider locale='en'>
        {ui}
    </IntlProvider>
);

describe('Sign-in Log, MFA toggle, config-drift & OIDC warning banners', () => {
    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('SignInLogPage renders events, resolves usernames and policy names with fallbacks, filters, and CSV export link', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue([
            {id: 'p1', name: 'Admins', mode: 'enforced', position: 1, mfa_required: true},
            {id: 'ro1', name: 'Contractors', mode: 'report_only', position: 2, mfa_required: true},
        ]);
        const profilesSpy = jest.spyOn(Client4, 'getProfilesByIds').mockResolvedValue([
            {id: 'u1', username: 'm.chen'} as any,
        ]);
        const logSpy = jest.spyOn(Client4, 'getSignInLog').mockResolvedValue([
            {
                id: 'e1',
                create_at: 1000,
                last_at: 1000,
                count: 1,
                event_type: 'sign_in',
                result: 'success',
                user_id: 'u1',
                provider_id: 'openid',
                policy_id: 'p1',
                report_only: [{policy_id: 'ro1', result: 'refused'}],
            },
            {
                id: 'e2',
                create_at: 2000,
                last_at: 2000,
                count: 1,
                event_type: 'sign_in',
                result: 'refused',
                reason: 'policy_denied',
                user_id: 'u_deleted',
                provider_id: 'email',
                policy_id: 'p_deleted',
            },
            {
                id: 'e3',
                create_at: 3000,
                last_at: 3000,
                count: 1,
                event_type: 'emergency_link',
                result: 'info',
                user_id: '',
                provider_id: 'email',
            },
        ]);

        render(wrap(<SignInLogPage/>));

        await waitFor(() => {
            expect(screen.getByText('@m.chen')).toBeInTheDocument();
            expect(screen.getByText('Admins')).toBeInTheDocument();
            expect(screen.getByText('OpenID Connect')).toBeInTheDocument();
            expect(screen.getByTestId('report-only-ro1')).toHaveTextContent('Contractors: Refused');
        });
        expect(profilesSpy).toHaveBeenCalledWith(['u1', 'u_deleted']);
        expect(screen.getByText('Deleted user')).toBeInTheDocument();
        expect(screen.getByText('Deleted policy')).toBeInTheDocument();
        expect(screen.getByText('Unknown account')).toBeInTheDocument();
        expect(screen.queryByText('u_deleted')).not.toBeInTheDocument();
        expect(screen.queryByText('p_deleted')).not.toBeInTheDocument();
        expect(screen.getByText('policy_denied')).toBeInTheDocument();
        expect(screen.getByRole('link', {name: 'Export CSV'}).getAttribute('href')).toContain('format=csv');

        fireEvent.click(screen.getByLabelText('Filter by result'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refused'}));
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({result: 'refused'}));
        });

        fireEvent.change(screen.getByLabelText('Filter by provider'), {target: {value: 'openid'}});
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({provider_id: 'openid'}));
        });

        fireEvent.click(screen.getByLabelText('Filter by policy'));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Admins'}));
        await waitFor(() => {
            expect(logSpy).toHaveBeenCalledWith(expect.objectContaining({policy_id: 'p1'}));
        });
    });

    test('SignInLogPage renders error notice when loading fails', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockRejectedValue(new Error('policies failed'));
        jest.spyOn(Client4, 'getSignInLog').mockRejectedValue(new Error('load failed'));
        render(wrap(<SignInLogPage/>));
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

        render(wrap(
            <>
                <ConfigDriftBanner/>
                <OidcIdTokenWarningBanner/>
            </>,
        ));

        await waitFor(() => {
            const alerts = screen.getAllByRole('alert');
            expect(alerts).toHaveLength(2);
            expect(alerts[0]).toHaveTextContent('ServiceSettings.SessionLengthWebInHours');
            expect(alerts[1]).toHaveTextContent('3 failed, 1 unverifiable');
        });
    });

    test('AskMfaAfterSsoToggle respects env-var read-only state', () => {
        const onChange = jest.fn();
        render(wrap(
            <AskMfaAfterSsoToggle
                value={true}
                envOverridden={true}
                onChange={onChange}
            />,
        ));
        const checkbox = screen.getByLabelText('Also ask after a single sign-on sign-in');
        expect(checkbox).toBeChecked();
        expect(checkbox).toBeDisabled();
    });
});
