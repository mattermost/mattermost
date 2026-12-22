// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {createIntl} from 'react-intl';

import type {AuthenticationPolicy, SignInEvent} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {fireEvent, renderWithContext, screen, waitFor, within} from 'tests/react_testing_utils';
import {LicenseSkus} from 'utils/constants';

import AuthenticationPoliciesList, {orderPoliciesForDisplay} from './authentication_policies_list';
import AuthenticationPolicyEditor from './authentication_policy_editor';
import {concurrentLabel, errorText, minutesLabel, onOffLabel, optionalLimitLabel, sessionLengthLabel} from './labels';
import {defaultSessionPolicy, testPolicy, testSessionPolicy, testSignInEvent} from './test_data';

import AuthenticationPoliciesPage, {EmergencyAccessPage, isAuthPolicyLicensed, isEnterpriseAdvancedOnly} from './index';

describe('AuthenticationPoliciesList', () => {
    const policies: AuthenticationPolicy[] = [
        testPolicy({id: 'def', name: 'Default', built_in: 'default', position: 99, allowed_provider_ids: []}),
        testPolicy({id: 'p2', name: 'Contractors', mode: 'report_only', position: 2, mfa_required: true, mfa_methods: ['totp'], session_policy_id: 'sp1', who: '"system_guest" in user.roles'}),
        testPolicy({id: 'emerg', name: 'Emergency access', built_in: 'emergency_access', position: 0, mfa_required: true, mfa_methods: ['totp'], named_account_ids: ['u1']}),
        testPolicy({id: 'p1', name: 'Admins', position: 1, mfa_required: true, mfa_methods: ['totp']}),
        testPolicy({id: 'p3', name: 'Disabled policy', mode: 'off', position: 3, who: 'user.attributes.Dept == "Ops"'}),
    ];

    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('orders Emergency access first, custom policies by position, Default last', () => {
        const ordered = orderPoliciesForDisplay(policies);
        expect(ordered.map((p) => p.id)).toEqual(['emerg', 'p1', 'p2', 'p3', 'def']);
    });

    test('renders ordered list, report-only summary, search filter, and supports reorder', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([testSessionPolicy({id: 'sp1', name: 'Short sessions'})]);
        jest.spyOn(Client4, 'getSignInLog').mockResolvedValue([]);
        const reorderSpy = jest.spyOn(Client4, 'reorderAuthenticationPolicies').mockResolvedValue([
            policies[2],
            {...policies[1], position: 1},
            {...policies[3], position: 2},
            policies[4],
            policies[0],
        ]);

        renderWithContext(
            <AuthenticationPoliciesList
                licensed={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        expect(screen.getByRole('region', {name: 'Report-only results'})).toHaveTextContent('1 policy is currently in report-only mode');

        fireEvent.click(screen.getByRole('button', {name: 'Move Contractors up'}));
        await waitFor(() => {
            expect(reorderSpy).toHaveBeenCalledWith(['p2', 'p1', 'p3']);
        });

        fireEvent.change(screen.getByPlaceholderText('Search policies'), {target: {value: 'Contractors'}});
        expect(screen.getAllByText('Contractors').length).toBeGreaterThanOrEqual(1);
        expect(screen.queryByText('Admins')).not.toBeInTheDocument();
        const row = screen.getByTestId('auth-policy-row-p2');
        expect(within(row).getAllByRole('cell').slice(0, 5).map((cell) => cell.textContent)).toEqual(['2', 'Contractors', 'Role is system_guest', 'Authenticator app', 'Short sessions']);
    });

    test('counts report-only results over all pages of the log, weighted by repeats', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([]);
        const pages: SignInEvent[][] = [
            Array.from({length: 200}, (_, i) => testSignInEvent({id: `a${i}`, report_only: [{policy_id: 'p2', result: 'success', reason: 'second_step'}]})),
            [
                testSignInEvent({id: 'b1', count: 5, report_only: [{policy_id: 'p2', result: 'refused', reason: 'some.error'}]}),
                testSignInEvent({id: 'b2', report_only: [{policy_id: 'p2', result: 'success'}]}),
            ],
        ];
        jest.spyOn(Client4, 'getSignInLog').mockImplementation(async (filter) => pages[filter!.page!]);

        renderWithContext(
            <AuthenticationPoliciesList
                licensed={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        const region = screen.getByRole('region', {name: 'Report-only results'});
        await waitFor(() => {
            expect(within(region).getAllByRole('cell').map((cell) => cell.textContent)).toEqual(['Contractors', '206', '5', '200']);
        });
    });

    test('offers no changes to an admin who may only read', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([]);
        jest.spyOn(Client4, 'getSignInLog').mockResolvedValue([]);

        renderWithContext(
            <AuthenticationPoliciesList
                licensed={true}
                disabled={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        expect(await screen.findByText('Admins')).toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Add policy'})).toBeDisabled();
        expect(screen.queryByRole('button', {name: /^(Edit|Turn off|Delete|Move .*)$/})).not.toBeInTheDocument();
    });

    test('licence-drop Option A disables Add but allows Turn off and Delete', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue({...policies[3], mode: 'off'});
        const deleteSpy = jest.spyOn(Client4, 'deleteAuthenticationPolicy').mockResolvedValue({status: 'OK'});

        renderWithContext(
            <AuthenticationPoliciesList
                licensed={false}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        expect(screen.getByRole('button', {name: 'Add policy'})).toBeDisabled();
        expect(screen.getByRole('status')).toHaveTextContent('view, turn off, or delete');

        const turnOffButtons = screen.getAllByRole('button', {name: 'Turn off'});
        fireEvent.click(turnOffButtons[0]);
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith('p1', expect.objectContaining({mode: 'off'}));
        });

        const deleteButtons = screen.getAllByRole('button', {name: 'Delete'});
        fireEvent.click(deleteButtons[0]);
        expect(deleteSpy).not.toHaveBeenCalled();
        fireEvent.click(await screen.findByRole('button', {name: 'Delete policy'}));
        await waitFor(() => {
            expect(deleteSpy).toHaveBeenCalledWith('p1');
        });
    });
});

describe('AuthenticationPolicyEditor', () => {
    const sessionPolicies = [
        testSessionPolicy({id: 'sp1', name: 'Admin sessions', max_length_web_hours: 12, max_length_mobile_hours: 0}),
    ];

    beforeEach(() => {
        jest.restoreAllMocks();
    });

    test('shows single-provider warning, session policy summary, and Test-with-users simulation', async () => {
        const verdict = {policy_id: 'random', policy_name: 'New Policy', built_in: '' as const, refusal: '' as const, mfa_required: true, mfa_methods: ['totp'], if_no_method: 'refuse' as const, session_policy_id: '', report_only: []};
        const simSpy = jest.spyOn(Client4, 'simulateAuthenticationPolicies').mockResolvedValue({
            users: [{user_id: 'u1', verdict, refusal: 'mfa_method_missing', set_up: false}],
            policies: [],
            warnings: [{kind: 'hides_stricter', policy_id: 'random', other_policy_id: 'p1', count: 1}],
            conditions_checked: false,
            system_admins: 0,
            system_admins_refused: 0,
            emergency_accounts_ready: 0,
            truncated: false,
        });
        jest.spyOn(Client4, 'getProfilesByUsernames').mockResolvedValue([{id: 'u1', username: 'alice'} as any]);
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue([testPolicy({id: 'p1', name: 'Admins'})]);
        const createSpy = jest.spyOn(Client4, 'createAuthenticationPolicy').mockResolvedValue(testPolicy({id: 'new1', name: 'New Policy'}));
        const onSaved = jest.fn();

        renderWithContext(
            <AuthenticationPolicyEditor
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        );

        expect(screen.getByRole('note')).toHaveTextContent('Only one sign-in method is allowed');

        fireEvent.change(screen.getByLabelText('Policy name'), {target: {value: 'New Policy'}});
        fireEvent.click(screen.getByRole('radio', {name: 'Enforce'}));
        fireEvent.click(screen.getByRole('button', {name: 'Switch to advanced mode'}));
        fireEvent.change(screen.getByLabelText('Expression'), {target: {value: 'user.attributes.Dept == "Eng"'}});

        fireEvent.click(screen.getByRole('button', {name: 'Add condition'}));
        fireEvent.change(screen.getByLabelText('Condition value'), {target: {value: '10.0.0.0/8'}});

        fireEvent.click(screen.getByRole('button', {name: 'Add provider'}));
        fireEvent.click(screen.getByRole('button', {name: 'SAML 2.0'}));

        fireEvent.click(screen.getByLabelText('Require MFA'));
        expect(screen.queryByLabelText('MFA at the sign-in provider')).not.toBeInTheDocument();
        fireEvent.click(screen.getByRole('combobox', {name: 'If a person has no method'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refuse the sign-in'}));

        fireEvent.click(screen.getByRole('combobox', {name: 'Session policy'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Admin sessions'}));
        const summary = screen.getByTestId('session-policy-summary');
        expect(summary).toHaveTextContent('12 hours');
        expect(summary).toHaveTextContent('Not allowed');

        fireEvent.click(screen.getByRole('button', {name: 'Test with users'}));
        fireEvent.change(screen.getByLabelText('Usernames to test'), {target: {value: '@alice, bob'}});
        fireEvent.click(screen.getByRole('button', {name: 'Test'}));
        await waitFor(() => {
            expect(simSpy).toHaveBeenCalledWith({user_ids: ['u1'], policy: expect.objectContaining({name: 'New Policy', who: 'user.attributes.Dept == "Eng"'})});
            const results = screen.getByTestId('simulation-results');
            expect(results).toHaveTextContent('@alice');
            expect(results).toHaveTextContent('Refused: no MFA method set up');
            expect(results).toHaveTextContent('Admins decides for 1 person before the stricter New Policy.');
            expect(results).toHaveTextContent('Not found: bob');
        });

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(createSpy).toHaveBeenCalledWith(expect.objectContaining({
                who: 'user.attributes.Dept == "Eng"',
                if_no_method: 'refuse',
                extra_conditions: [{expression: '!signin.ip_address.inCIDR("10.0.0.0/8")', outcome: 'refuse'}],
            }));
            expect(onSaved).toHaveBeenCalled();
        });
    });

    test('built-in Default policy shows Everyone else and All enabled providers instead of editable rows or unchecked checkboxes', () => {
        const defaultPolicy = testPolicy({id: 'def', name: 'Default', built_in: 'default', who: '', allowed_provider_ids: []});

        renderWithContext(
            <AuthenticationPolicyEditor
                policy={defaultPolicy}
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={false}
                onSaved={jest.fn()}
                onCancel={jest.fn()}
            />,
        );

        expect(screen.getByTestId('default-who-everyone-else')).toHaveTextContent('Everyone else');
        expect(screen.getByText('Default is always last and applies to anyone not matched by a policy above.')).toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Add role'})).not.toBeInTheDocument();
        expect(screen.getByRole('button', {name: 'Save'})).toBeDisabled();
        expect(screen.getByRole('link', {name: 'MFA page'})).toHaveAttribute('href', '/admin_console/authentication/mfa');
        expect(screen.queryByRole('button', {name: 'Switch to advanced mode'})).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Test with users'}));
        expect(screen.getByLabelText('Usernames to test')).toBeInTheDocument();

        expect(screen.getByTestId('default-all-providers')).toHaveTextContent('All enabled providers');
        expect(screen.queryByLabelText('Username and password')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('SAML 2.0')).not.toBeInTheDocument();
    });

    test('edits role rules and conditions as expressions the server understands', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue(testPolicy({id: 'p1'}));
        const onSaved = jest.fn();

        renderWithContext(
            <AuthenticationPolicyEditor
                policy={testPolicy({
                    id: 'p1',
                    allowed_provider_ids: ['email', 'saml'],
                    extra_conditions: [{expression: 'signin.client != "mobile"', outcome: 'require_mfa'}],
                })}
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        );

        fireEvent.click(screen.getByRole('button', {name: 'Add role'}));
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(await screen.findByRole('alert')).toHaveTextContent('Enter a value for every role and condition');
        expect(updateSpy).not.toHaveBeenCalled();

        fireEvent.click(screen.getAllByRole('combobox', {name: 'Operator'})[1]);
        fireEvent.pointerUp(screen.getByRole('option', {name: 'is not'}));
        fireEvent.change(screen.getAllByLabelText('Role name')[1], {target: {value: 'system_guest'}});

        fireEvent.click(screen.getByRole('combobox', {name: 'Condition operator'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'is in'}));
        fireEvent.click(screen.getByRole('combobox', {name: 'Condition action'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refuse the sign-in'}));
        fireEvent.click(screen.getByRole('button', {name: 'Remove Username and password'}));

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith('p1', expect.objectContaining({
                who: '"system_admin" in user.roles && !("system_guest" in user.roles)',
                allowed_provider_ids: ['saml'],
                extra_conditions: [{expression: 'signin.client == "mobile"', outcome: 'refuse'}],
            }));
            expect(onSaved).toHaveBeenCalled();
        });
    });

    test('keeps expressions it cannot show, and conditions the license cannot edit', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue(testPolicy({id: 'p1'}));
        const policy = testPolicy({
            id: 'p1',
            who: 'user.attributes.Dept == "Ops" || "system_admin" in user.roles',
            extra_conditions: [{expression: 'signin.browser == "Firefox"', outcome: 'refuse'}],
        });

        renderWithContext(
            <AuthenticationPolicyEditor
                policy={policy}
                sessionPolicies={[]}
                licensed={true}
                enterpriseAdvanced={false}
                onSaved={jest.fn()}
                onCancel={jest.fn()}
            />,
        );

        expect(screen.getByLabelText('Expression')).toHaveValue(policy.who);
        expect(screen.getByLabelText('Expression')).toBeDisabled();
        expect(screen.getByLabelText('Condition value')).toBeDisabled();
        expect(screen.getByRole('button', {name: 'Switch to simple mode'})).toBeDisabled();

        fireEvent.change(screen.getByLabelText('Policy name'), {target: {value: 'Renamed'}});
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith('p1', expect.objectContaining({name: 'Renamed', who: policy.who, extra_conditions: policy.extra_conditions}));
        });
    });
});

describe('AuthenticationPoliciesPage & EmergencyAccessPage', () => {
    const policies = [
        testPolicy({id: 'emerg', name: 'Emergency access', built_in: 'emergency_access', position: 0}),
        testPolicy({id: 'p1', name: 'Admins'}),
        testPolicy({id: 'def', name: 'Default', built_in: 'default', position: 99}),
    ];

    beforeEach(() => {
        jest.restoreAllMocks();
        jest.spyOn(Client4, 'getCopiedSettingsStatus').mockResolvedValue({copied_keys: [], drifted_keys: [], copied_at: 0});
    });

    test('computes Enterprise/Entry and Enterprise Advanced licensing correctly', () => {
        expect(isAuthPolicyLicensed(undefined)).toBe(false);
        expect(isAuthPolicyLicensed({IsLicensed: 'true', SkuShortName: LicenseSkus.Professional} as ClientLicense)).toBe(false);
        expect(isAuthPolicyLicensed({IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense)).toBe(true);
        expect(isAuthPolicyLicensed({IsLicensed: 'true', SkuShortName: LicenseSkus.Entry} as ClientLicense)).toBe(true);
        expect(isAuthPolicyLicensed({IsLicensed: 'true', SkuShortName: LicenseSkus.EnterpriseAdvanced} as ClientLicense)).toBe(true);

        expect(isEnterpriseAdvancedOnly({IsLicensed: 'true', SkuShortName: LicenseSkus.Entry} as ClientLicense)).toBe(false);
        expect(isEnterpriseAdvancedOnly({IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense)).toBe(false);
        expect(isEnterpriseAdvancedOnly({IsLicensed: 'true', SkuShortName: LicenseSkus.EnterpriseAdvanced} as ClientLicense)).toBe(true);
    });

    test('navigates between list, create, edit, and emergency access views', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([defaultSessionPolicy]);
        jest.spyOn(Client4, 'getEmergencyAccessAccounts').mockResolvedValue([]);

        renderWithContext(
            <AuthenticationPoliciesPage
                license={{IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense}
                isCurrentUserSystemAdmin={true}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        fireEvent.click(screen.getByRole('button', {name: 'Add policy'}));
        await waitFor(() => {
            expect(screen.getByText('New authentication policy')).toBeInTheDocument();
        });
        fireEvent.click(screen.getByRole('button', {name: 'Cancel'}));

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        const editButtons = screen.getAllByRole('button', {name: 'Edit'});
        fireEvent.click(editButtons[0]);
        await waitFor(() => {
            expect(screen.getByRole('heading', {name: 'Emergency access'})).toBeInTheDocument();
        });
        fireEvent.click(screen.getByRole('button', {name: 'Back to Authentication Policies'}));

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        jest.spyOn(Client4, 'getSessionPolicies').mockRejectedValueOnce(new Error('network'));
        fireEvent.click(screen.getAllByRole('button', {name: 'Edit'})[1]);
        await waitFor(() => {
            expect(screen.getByDisplayValue('Admins')).toBeInTheDocument();
        });
    });

    test('EmergencyAccessPage loads built-in emergency policy and handles missing/error states', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValueOnce(policies);
        jest.spyOn(Client4, 'getEmergencyAccessAccounts').mockResolvedValue([]);

        renderWithContext(<EmergencyAccessPage isCurrentUserSystemAdmin={true}/>);
        await waitFor(() => {
            expect(screen.getByRole('heading', {name: 'Emergency access'})).toBeInTheDocument();
        });

        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValueOnce([]);
        renderWithContext(<EmergencyAccessPage isCurrentUserSystemAdmin={false}/>);
        await waitFor(() => {
            expect(screen.getByText('The Emergency access policy was not found.')).toBeInTheDocument();
        });

        jest.spyOn(Client4, 'getAuthenticationPolicies').mockRejectedValueOnce(new Error('boom'));
        renderWithContext(<EmergencyAccessPage isCurrentUserSystemAdmin={false}/>);
        await waitFor(() => {
            expect(screen.getByText('boom')).toBeInTheDocument();
        });
    });

    test('label helpers format durations, limits and errors', () => {
        const intl = createIntl({locale: 'en', messages: {}});
        expect(onOffLabel(intl, null)).toBe('As Default');
        expect(onOffLabel(intl, true)).toBe('On');
        expect(onOffLabel(intl, false)).toBe('Off');
        expect(minutesLabel(intl, 1440)).toBe('1 day');
        expect(minutesLabel(intl, 120)).toBe('2 hours');
        expect(minutesLabel(intl, 30)).toBe('30 minutes');
        expect(sessionLengthLabel(intl, null)).toBe('As Default');
        expect(sessionLengthLabel(intl, 0)).toBe('Not allowed');
        expect(optionalLimitLabel(intl, null)).toBe('As Default');
        expect(optionalLimitLabel(intl, 0)).toBe('Not used');
        expect(optionalLimitLabel(intl, 45)).toBe('45 minutes');
        expect(concurrentLabel(intl, null)).toBe('As Default');
        expect(concurrentLabel(intl, 0)).toBe('No limit');
        expect(concurrentLabel(intl, 3)).toBe('3');
        expect(errorText(new Error('failed'), 'fallback')).toBe('failed');
        expect(errorText('other', 'fallback')).toBe('fallback');
    });

    test('toggles MFA requirement and methods in the policy editor', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue(testPolicy({id: 'p1'}));
        const onSaved = jest.fn();
        renderWithContext(
            <AuthenticationPolicyEditor
                policy={testPolicy({id: 'p1', name: 'Admins', mfa_required: true, mfa_methods: ['totp']})}
                sessionPolicies={[defaultSessionPolicy]}
                licensed={true}
                enterpriseAdvanced={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        );

        fireEvent.click(screen.getByText('Signing in with a passkey'));
        fireEvent.click(screen.getByText('Authenticator app'));
        fireEvent.click(screen.getByText('Authenticator app'));
        fireEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith('p1', expect.objectContaining({
                mfa_required: true,
                mfa_methods: expect.arrayContaining(['totp', 'passkey']),
            }));
        });
    });
});
