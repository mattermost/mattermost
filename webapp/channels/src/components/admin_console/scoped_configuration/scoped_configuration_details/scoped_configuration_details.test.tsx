// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessages} from 'react-intl';

import type {AccessControlSettings} from '@mattermost/types/config';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';

import ScopedConfigurationDetails from './scoped_configuration_details';

import {AVAILABLE_SYSTEM_SETTINGS} from '../settings';

jest.mock('hooks/useChannelAccessControlActions', () => ({
    useChannelAccessControlActions: () => ({
        getAccessControlFields: jest.fn().mockResolvedValue({
            data: [{id: 'attr1', name: 'Department', type: 'text', group_id: 'custom_profile_attributes', attrs: {value_type: ''}}],
        }),
        getVisualAST: jest.fn().mockResolvedValue({data: {conditions: []}}),
        validateExpressionAgainstRequester: jest.fn().mockResolvedValue({data: {requester_matches: true}}),
        searchUsers: jest.fn().mockResolvedValue({data: {users: [], total: 0}}),
    }),
}));

jest.mock('../../access_control/editors/table_editor/table_editor', () => ({
    __esModule: true,
    default: ({value, onChange}: {value: string; onChange: (val: string) => void}) => (
        <input
            data-testid='mock-table-editor'
            value={value}
            onChange={(e) => onChange(e.target.value)}
        />
    ),
}));

jest.mock('../../access_control/editors/cel_editor/editor', () => ({
    __esModule: true,
    default: ({value, onChange}: {value: string; onChange: (val: string) => void}) => (
        <textarea
            data-testid='mock-cel-editor'
            value={value}
            onChange={(e) => onChange(e.target.value)}
        />
    ),
}));

const testMessages = defineMessages({
    biometricsLabel: {
        id: 'test.sc_details.biometrics.label',
        defaultMessage: 'Enable Biometric Authentication',
    },
    biometricsDesc: {
        id: 'test.sc_details.biometrics.desc',
        defaultMessage: 'Require biometrics on mobile devices',
    },
    timeoutLabel: {
        id: 'test.sc_details.timeout.label',
        defaultMessage: 'Session Idle Minutes',
    },
    timeoutDesc: {
        id: 'test.sc_details.timeout.desc',
        defaultMessage: 'Idle timeout in minutes',
    },
});

const defaultAccessControlSettings: AccessControlSettings = {
    EnableAttributeBasedAccessControl: true,
    EnableUserManagedAttributes: true,
    EnableChannelPolicyIndicators: true,
    TrustProxyDeviceIdentityHeader: false,
    EnforceDeviceIDConsistency: false,
    EnableAccessControlAuditLogging: false,
    SyncJobIntervalSeconds: 3600,
    AttributeRefreshIntervalSeconds: 30,
};

const initialSettings = [...AVAILABLE_SYSTEM_SETTINGS];

describe('ScopedConfigurationDetails', () => {
    beforeEach(() => {
        AVAILABLE_SYSTEM_SETTINGS.length = 0;
        AVAILABLE_SYSTEM_SETTINGS.push(
            {
                key: 'MobileEnableBiometrics',
                label: testMessages.biometricsLabel,
                description: testMessages.biometricsDesc,
                valueType: 'bool',
                defaultValue: 'true',
            },
            {
                key: 'SessionIdleMinutes',
                label: testMessages.timeoutLabel,
                description: testMessages.timeoutDesc,
                valueType: 'number',
                defaultValue: '30',
            },
        );
    });

    afterEach(() => {
        AVAILABLE_SYSTEM_SETTINGS.length = 0;
        AVAILABLE_SYSTEM_SETTINGS.push(...initialSettings);
        jest.restoreAllMocks();
    });

    test('prefills setting from prefillSettingKey and saves typed metadata.values rules', async () => {
        const createPolicy = jest.fn().mockResolvedValue({data: {id: 'new-policy-id'}});
        const setNavigationBlocked = jest.fn();
        const pushSpy = jest.spyOn(getHistory(), 'push');

        renderWithContext(
            <ScopedConfigurationDetails
                prefillSettingKey='MobileEnableBiometrics'
                accessControlSettings={defaultAccessControlSettings}
                sessionAttributesEnabled={false}
                actions={{
                    fetchPolicy: jest.fn(),
                    createPolicy,
                    deletePolicy: jest.fn(),
                    setNavigationBlocked,
                }}
            />,
        );

        await waitFor(() => {
            expect(screen.getByTestId('sc-setting-row-MobileEnableBiometrics')).toBeInTheDocument();
        });

        await userEvent.click(screen.getByRole('button', {name: /add setting/i}));
        await userEvent.click(screen.getByText('Session Idle Minutes'));

        const timeoutInput = await screen.findByTestId('sc-setting-value-SessionIdleMinutes');
        await userEvent.clear(timeoutInput);
        await userEvent.type(timeoutInput, '45');

        await userEvent.type(
            screen.getByPlaceholderText('Add a unique policy name'),
            'Require Biometrics for Engineering',
        );
        await userEvent.type(
            screen.getByTestId('mock-table-editor'),
            'user.attributes.Department == "Engineering"',
        );

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        await waitFor(() => {
            expect(createPolicy).toHaveBeenCalledWith({
                id: '',
                name: 'Require Biometrics for Engineering',
                type: 'system_setting',
                roles: ['system_user'],
                rules: [
                    {
                        actions: ['MobileEnableBiometrics'],
                        expression: 'user.attributes.Department == "Engineering"',
                        metadata: {values: {MobileEnableBiometrics: true}},
                    },
                    {
                        actions: ['SessionIdleMinutes'],
                        expression: 'user.attributes.Department == "Engineering"',
                        metadata: {values: {SessionIdleMinutes: 45}},
                    },
                ],
            });
        });

        expect(setNavigationBlocked).toHaveBeenCalledWith(false);
        expect(pushSpy).toHaveBeenCalledWith('/admin_console/system_attributes/scoped_configuration');
    });

    test('validates required fields and invalid numeric values before calling createPolicy', async () => {
        const createPolicy = jest.fn();

        renderWithContext(
            <ScopedConfigurationDetails
                prefillSettingKey='SessionIdleMinutes'
                accessControlSettings={defaultAccessControlSettings}
                sessionAttributesEnabled={false}
                actions={{
                    fetchPolicy: jest.fn(),
                    createPolicy,
                    deletePolicy: jest.fn(),
                    setNavigationBlocked: jest.fn(),
                }}
            />,
        );

        await waitFor(() => {
            expect(screen.getByPlaceholderText('Add a unique policy name')).toBeInTheDocument();
        });

        await userEvent.type(
            screen.getByTestId('mock-table-editor'),
            'user.attributes.Department == "Finance"',
        );
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText(/Please add a name to the policy/)).toBeInTheDocument();
        expect(createPolicy).not.toHaveBeenCalled();

        await userEvent.type(screen.getByPlaceholderText('Add a unique policy name'), 'Finance Policy');
        await userEvent.clear(screen.getByTestId('sc-setting-value-SessionIdleMinutes'));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText(/Please enter a valid value for Session Idle Minutes/)).toBeInTheDocument();
        expect(createPolicy).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Remove configuration setting'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText(/Please select at least one configuration setting/)).toBeInTheDocument();
        expect(createPolicy).not.toHaveBeenCalled();
    });

    test('loads existing system_setting policy and deletes it after modal confirmation', async () => {
        const fetchPolicy = jest.fn().mockResolvedValue({
            data: {
                id: 'existing-id',
                name: 'Existing Policy',
                type: 'system_setting',
                roles: ['system_admin'],
                rules: [{
                    actions: ['MobileEnableBiometrics'],
                    expression: 'user.attributes.Department == "Security"',
                    metadata: {values: {MobileEnableBiometrics: false}},
                }],
            },
        });
        const deletePolicy = jest.fn().mockResolvedValue({data: {}});
        const pushSpy = jest.spyOn(getHistory(), 'push');

        renderWithContext(
            <ScopedConfigurationDetails
                policyId='existing-id'
                accessControlSettings={defaultAccessControlSettings}
                sessionAttributesEnabled={false}
                actions={{
                    fetchPolicy,
                    createPolicy: jest.fn(),
                    deletePolicy,
                    setNavigationBlocked: jest.fn(),
                }}
            />,
        );

        await waitFor(() => {
            expect(screen.getByDisplayValue('Existing Policy')).toBeInTheDocument();
        });
        expect(screen.getByText('System administrators')).toBeInTheDocument();
        expect(screen.getByText('False')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Delete'}));
        await userEvent.click(screen.getByRole('button', {name: 'Delete Policy'}));

        await waitFor(() => {
            expect(deletePolicy).toHaveBeenCalledWith('existing-id');
        });
        expect(pushSpy).toHaveBeenCalledWith('/admin_console/system_attributes/scoped_configuration');
    });

    test('shows error notice when loaded policy is not of type system_setting', async () => {
        const fetchPolicy = jest.fn().mockResolvedValue({
            data: {
                id: 'perm-id',
                name: 'Permission Policy',
                type: 'permission',
                roles: ['system_user'],
                rules: [],
            },
        });

        renderWithContext(
            <ScopedConfigurationDetails
                policyId='perm-id'
                accessControlSettings={defaultAccessControlSettings}
                sessionAttributesEnabled={false}
                actions={{
                    fetchPolicy,
                    createPolicy: jest.fn(),
                    deletePolicy: jest.fn(),
                    setNavigationBlocked: jest.fn(),
                }}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('The requested policy is not a scoped configuration policy.')).toBeInTheDocument();
        });
    });
});
