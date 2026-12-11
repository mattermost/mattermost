// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, render, screen, waitFor} from '@testing-library/react';
import React from 'react';
import {IntlProvider} from 'react-intl';

import type {AuthenticationPolicy, SessionPolicy} from '@mattermost/types/authentication_policies';
import type {ClientLicense} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';

import {LicenseSkus} from 'utils/constants';

import AuthenticationPoliciesList, {orderPoliciesForDisplay} from './authentication_policies_list';
import AuthenticationPolicyEditor from './authentication_policy_editor';

import AuthenticationPoliciesPage, {EmergencyAccessPage, isAuthPolicyLicensed, isEnterpriseAdvancedOnly} from './index';

const wrap = (ui: React.ReactElement) => (
    <IntlProvider locale='en'>
        {ui}
    </IntlProvider>
);

describe('AuthenticationPoliciesList', () => {
    const policies: AuthenticationPolicy[] = [
        {id: 'def', name: 'Default', built_in: 'default', mode: 'enforced', position: 99, mfa_required: false},
        {id: 'p2', name: 'Contractors', mode: 'report_only', position: 2, mfa_required: true, allowed_provider_ids: ['saml'], mfa_methods: ['totp'], session_policy_id: 'sp1', roles: ['guest']},
        {id: 'emerg', name: 'Emergency access', built_in: 'emergency_access', mode: 'enforced', position: 0, mfa_required: true},
        {id: 'p1', name: 'Admins', mode: 'enforced', position: 1, mfa_required: true, named_account_ids: ['u1']},
        {id: 'p3', name: 'Disabled policy', mode: 'off', position: 3, mfa_required: false, attribute_expression: 'user.attributes.Dept == "Ops"'},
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
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([{id: 'sp1', name: 'Short sessions'}]);
        jest.spyOn(Client4, 'getSignInLog').mockResolvedValue([
            {
                id: 'e1',
                create_at: Date.now(),
                last_at: Date.now(),
                count: 1,
                event_type: 'sign_in',
                result: 'success',
                user_id: 'u1',
                report_only: [
                    {policy_id: 'p2', result: 'refused'},
                    {policy_id: 'p2', result: 'require_mfa'},
                ],
            },
        ]);
        const reorderSpy = jest.spyOn(Client4, 'reorderAuthenticationPolicies').mockResolvedValue([
            policies[2],
            {...policies[1], position: 1},
            {...policies[3], position: 2},
            policies[4],
            policies[0],
        ]);

        render(wrap(
            <AuthenticationPoliciesList
                licensed={true}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        ));

        await waitFor(() => {
            expect(screen.getByText('Admins')).toBeInTheDocument();
        });

        expect(screen.getByRole('region', {name: 'Report-only summary'})).toHaveTextContent('1 policy is currently in report-only mode');

        fireEvent.click(screen.getByRole('button', {name: 'Move Contractors up'}));
        await waitFor(() => {
            expect(reorderSpy).toHaveBeenCalledWith(['p2', 'p1', 'p3']);
        });

        fireEvent.change(screen.getByPlaceholderText('Search policies'), {target: {value: 'Contractors'}});
        expect(screen.getAllByText('Contractors').length).toBeGreaterThanOrEqual(1);
        expect(screen.queryByText('Admins')).not.toBeInTheDocument();
    });

    test('licence-drop Option A disables Add but allows Turn off and Delete', async () => {
        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValue(policies);
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue({...policies[3], mode: 'off'});
        const deleteSpy = jest.spyOn(Client4, 'deleteAuthenticationPolicy').mockResolvedValue({status: 'OK'});

        render(wrap(
            <AuthenticationPoliciesList
                licensed={false}
                onEditPolicy={jest.fn()}
                onCreatePolicy={jest.fn()}
            />,
        ));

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
        await waitFor(() => {
            expect(deleteSpy).toHaveBeenCalledWith('p1');
        });
    });
});

describe('AuthenticationPolicyEditor', () => {
    const sessionPolicies: SessionPolicy[] = [
        {id: 'sp1', name: 'Admin sessions', web_length_hours: 12, mobile_length_hours: 0},
    ];

    test('shows single-provider warning, session policy summary, and Test-with-users simulation', async () => {
        const simSpy = jest.spyOn(Client4, 'simulateAuthenticationPolicies').mockResolvedValue({
            users: [{user_id: 'u1', verdict: {policy_id: 'p1'}}],
        });
        const createSpy = jest.spyOn(Client4, 'createAuthenticationPolicy').mockResolvedValue({
            id: 'new1',
            name: 'New Policy',
            mode: 'report_only',
            position: 1,
            mfa_required: false,
        });
        const onSaved = jest.fn();

        render(wrap(
            <AuthenticationPolicyEditor
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        ));

        expect(screen.getByRole('note')).toHaveTextContent('Only one sign-in method is allowed');

        fireEvent.change(screen.getByLabelText('Policy name'), {target: {value: 'New Policy'}});
        fireEvent.click(screen.getByRole('radio', {name: 'Enforce'}));
        fireEvent.click(screen.getByRole('button', {name: 'Switch to advanced mode'}));
        expect(screen.getByLabelText('Attribute expression')).toBeInTheDocument();
        fireEvent.change(screen.getByLabelText('Roles (comma-separated)'), {target: {value: 'system_admin'}});
        fireEvent.change(screen.getByLabelText('Attribute expression'), {target: {value: 'user.attributes.Dept == "Eng"'}});

        fireEvent.click(screen.getByRole('button', {name: 'Add condition'}));
        fireEvent.change(screen.getByLabelText('Condition value'), {target: {value: '10.0.0.0/8'}});

        fireEvent.click(screen.getByRole('button', {name: 'Add provider'}));
        fireEvent.click(screen.getByRole('button', {name: 'SAML 2.0'}));

        fireEvent.click(screen.getByLabelText('Require MFA'));
        fireEvent.click(screen.getByLabelText('MFA at the sign-in provider'));
        fireEvent.click(screen.getByLabelText('Authenticator app'));
        fireEvent.click(screen.getByRole('combobox', {name: 'If a person has no method'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refuse the sign-in'}));

        fireEvent.click(screen.getByRole('combobox', {name: 'Session policy'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Admin sessions'}));
        const summary = screen.getByTestId('session-policy-summary');
        expect(summary).toHaveTextContent('12 hours');
        expect(summary).toHaveTextContent('Not allowed');

        fireEvent.click(screen.getByRole('button', {name: 'Test with users'}));
        fireEvent.change(screen.getByLabelText('User IDs to test'), {target: {value: 'u1'}});
        fireEvent.click(screen.getByRole('button', {name: 'Test'}));
        await waitFor(() => {
            expect(simSpy).toHaveBeenCalledWith({user_ids: ['u1']});
            expect(screen.getByTestId('simulation-results')).toHaveTextContent('u1: p1');
        });

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(createSpy).toHaveBeenCalledWith(expect.objectContaining({
                if_no_method: 'refuse',
                extra_conditions: [{expression: '!inCIDR(request.ip, "10.0.0.0/8")', outcome: 'refuse'}],
            }));
            expect(onSaved).toHaveBeenCalled();
        });
    });

    test('built-in Default policy shows Everyone else and All enabled providers instead of editable rows or unchecked checkboxes', () => {
        const defaultPolicy: AuthenticationPolicy = {
            id: 'def',
            name: 'Default',
            built_in: 'default',
            mode: 'enforced',
            position: 99,
            allowed_provider_ids: [],
            mfa_required: false,
        };

        render(wrap(
            <AuthenticationPolicyEditor
                policy={defaultPolicy}
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={false}
                onSaved={jest.fn()}
                onCancel={jest.fn()}
            />,
        ));

        expect(screen.getByTestId('default-who-everyone-else')).toHaveTextContent('Everyone else');
        expect(screen.getByText('Default is always last and applies to anyone not matched by a policy above.')).toBeInTheDocument();
        expect(screen.queryByRole('combobox', {name: 'Attribute field'})).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Add attribute'})).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Switch to advanced mode'})).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Test with users'}));
        expect(screen.getByLabelText('User IDs to test')).toBeInTheDocument();

        expect(screen.getByTestId('default-all-providers')).toHaveTextContent('All enabled providers');
        expect(screen.queryByLabelText('Username and password')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('SAML 2.0')).not.toBeInTheDocument();
    });

    test('supports structured Who rules, extra conditions editing/removal, and provider chip removal', async () => {
        const updateSpy = jest.spyOn(Client4, 'updateAuthenticationPolicy').mockResolvedValue({
            id: 'p1',
            name: 'Admins',
            mode: 'enforced',
            position: 1,
            mfa_required: false,
        });
        const onSaved = jest.fn();
        const existingPolicy: AuthenticationPolicy = {
            id: 'p1',
            name: 'Admins',
            mode: 'enforced',
            position: 1,
            roles: ['system_admin'],
            allowed_provider_ids: ['email', 'saml'],
            extra_conditions: [
                {expression: 'request.client_type != "mobile"', outcome: 'require_mfa'},
            ],
            mfa_required: false,
        };

        render(wrap(
            <AuthenticationPolicyEditor
                policy={existingPolicy}
                sessionPolicies={sessionPolicies}
                licensed={true}
                enterpriseAdvanced={true}
                onSaved={onSaved}
                onCancel={jest.fn()}
            />,
        ));

        fireEvent.click(screen.getByRole('button', {name: 'Add attribute'}));
        const fieldSelects = screen.getAllByRole('combobox', {name: 'Attribute field'});
        fireEvent.click(fieldSelects[1]);
        fireEvent.pointerUp(screen.getByRole('option', {name: 'User attribute'}));
        const opSelects = screen.getAllByRole('combobox', {name: 'Operator'});
        fireEvent.click(opSelects[1]);
        fireEvent.pointerUp(screen.getByRole('option', {name: 'is not'}));
        const valInputs = screen.getAllByLabelText('Attribute value');
        fireEvent.change(valInputs[1], {target: {value: 'user.attributes.Dept == "Temp"'}});

        fireEvent.click(screen.getByRole('combobox', {name: 'Condition field'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Client type'}));
        fireEvent.click(screen.getByRole('combobox', {name: 'Condition operator'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'is in'}));
        fireEvent.click(screen.getByRole('combobox', {name: 'Condition action'}));
        fireEvent.pointerUp(screen.getByRole('option', {name: 'Refuse the sign-in'}));
        fireEvent.click(screen.getByRole('button', {name: 'Remove Username and password'}));

        fireEvent.click(screen.getByRole('button', {name: 'Save'}));
        await waitFor(() => {
            expect(updateSpy).toHaveBeenCalledWith('p1', expect.objectContaining({
                who: 'user.roles.contains("system_admin") && !(user.attributes.Dept == "Temp")',
                allowed_provider_ids: ['saml'],
                extra_conditions: [{expression: 'request.client_type == "mobile"', outcome: 'refuse'}],
            }));
            expect(onSaved).toHaveBeenCalled();
        });

        fireEvent.click(screen.getAllByRole('button', {name: 'Remove attribute'})[1]);
        fireEvent.click(screen.getByRole('button', {name: 'Remove condition'}));
        expect(screen.queryByLabelText('Condition value')).not.toBeInTheDocument();
    });
});

describe('AuthenticationPoliciesPage & EmergencyAccessPage', () => {
    const policies: AuthenticationPolicy[] = [
        {id: 'emerg', name: 'Emergency access', built_in: 'emergency_access', mode: 'enforced', position: 0, mfa_required: true},
        {id: 'p1', name: 'Admins', mode: 'enforced', position: 1, mfa_required: true},
        {id: 'def', name: 'Default', built_in: 'default', mode: 'enforced', position: 99, mfa_required: false},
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
        jest.spyOn(Client4, 'getSessionPolicies').mockResolvedValue([{id: 'sp1', name: 'Default'}]);
        jest.spyOn(Client4, 'getEmergencyAccessAccounts').mockResolvedValue([]);

        render(wrap(
            <AuthenticationPoliciesPage
                license={{IsLicensed: 'true', SkuShortName: LicenseSkus.Enterprise} as ClientLicense}
                isCurrentUserSystemAdmin={true}
            />,
        ));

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

        render(wrap(<EmergencyAccessPage isCurrentUserSystemAdmin={true}/>));
        await waitFor(() => {
            expect(screen.getByText('Emergency access')).toBeInTheDocument();
        });

        jest.spyOn(Client4, 'getAuthenticationPolicies').mockResolvedValueOnce([]);
        render(wrap(<EmergencyAccessPage isCurrentUserSystemAdmin={false}/>));
        await waitFor(() => {
            expect(screen.getByText('Emergency access policy not found')).toBeInTheDocument();
        });

        jest.spyOn(Client4, 'getAuthenticationPolicies').mockRejectedValueOnce(new Error('boom'));
        render(wrap(<EmergencyAccessPage isCurrentUserSystemAdmin={false}/>));
        await waitFor(() => {
            expect(screen.getByText('boom')).toBeInTheDocument();
        });
    });
});
