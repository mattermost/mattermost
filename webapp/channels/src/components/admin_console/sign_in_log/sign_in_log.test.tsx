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

    test('SignInLogPage renders events, report-only badges, filters, and CSV export link', async () => {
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
                user_id: 'u2',
                provider_id: 'email',
                policy_id: 'p2',
            },
            {
                id: 'e3',
                create_at: 3000,
                last_at: 3000,
                count: 1,
                event_type: 'emergency_link',
                result: 'info',
                user_id: 'u3',
                provider_id: 'email',
            },
        ]);

        render(wrap(<SignInLogPage/>));

        await waitFor(() => {
            expect(screen.getByTestId('report-only-ro1')).toHaveTextContent('ro1: refused');
        });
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
    });

    test('SignInLogPage renders error notice when loading fails', async () => {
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
