// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessages} from 'react-intl';

import type {AccessControlPolicy} from '@mattermost/types/access_control';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';

import ScopedConfigurationList from './scoped_configuration';
import {AVAILABLE_SYSTEM_SETTINGS} from './settings';

const testMessages = defineMessages({
    biometricsLabel: {
        id: 'test.scoped_configuration.biometrics.label',
        defaultMessage: 'Enable Biometric Authentication',
    },
    biometricsDesc: {
        id: 'test.scoped_configuration.biometrics.desc',
        defaultMessage: 'Biometrics description',
    },
    timeoutLabel: {
        id: 'test.scoped_configuration.timeout.label',
        defaultMessage: 'Session Timeout Minutes',
    },
    timeoutDesc: {
        id: 'test.scoped_configuration.timeout.desc',
        defaultMessage: 'Timeout description',
    },
});

const initialSettings = [...AVAILABLE_SYSTEM_SETTINGS];

describe('ScopedConfigurationList', () => {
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
                key: 'SessionTimeoutMinutes',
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

    test('renders policies with formatted metadata.values configuration summaries and navigates on click', async () => {
        const policies: AccessControlPolicy[] = [
            {
                id: 'policy1',
                name: 'Contractor Mobile Security',
                type: 'system_setting',
                roles: ['system_user'],
                rules: [
                    {
                        actions: ['MobileEnableBiometrics'],
                        expression: 'user.attributes.Department == "Engineering"',
                        metadata: {values: {MobileEnableBiometrics: true}},
                    },
                    {
                        actions: ['SessionTimeoutMinutes'],
                        expression: 'user.attributes.Department == "Engineering"',
                        metadata: {values: {SessionTimeoutMinutes: 15}},
                    },
                ],
            },
        ];

        const searchPolicies = jest.fn().mockResolvedValue({
            data: {policies, total: 1},
        });
        const deletePolicy = jest.fn().mockResolvedValue({data: {}});
        const pushSpy = jest.spyOn(getHistory(), 'push');

        renderWithContext(
            <ScopedConfigurationList
                actions={{searchPolicies, deletePolicy}}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Contractor Mobile Security')).toBeInTheDocument();
        });

        expect(screen.getByText('Members')).toBeInTheDocument();
        expect(screen.getByText('Enable Biometric Authentication: True, Session Timeout Minutes: 15')).toBeInTheDocument();

        await userEvent.click(screen.getByText('Contractor Mobile Security'));
        expect(pushSpy).toHaveBeenCalledWith('/admin_console/system_attributes/scoped_configuration/edit_policy/policy1');

        await userEvent.click(screen.getByRole('button', {name: /add policy/i}));
        expect(pushSpy).toHaveBeenCalledWith('/admin_console/system_attributes/scoped_configuration/edit_policy');
    });

    test('renders empty and error states', async () => {
        const searchPolicies = jest.fn().mockResolvedValueOnce({
            data: {policies: [], total: 0},
        });
        const deletePolicy = jest.fn();

        const {unmount} = renderWithContext(
            <ScopedConfigurationList
                actions={{searchPolicies, deletePolicy}}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('No scoped configuration policies found')).toBeInTheDocument();
        });

        unmount();

        const failingSearch = jest.fn().mockResolvedValueOnce({error: {message: 'Server error'}});
        renderWithContext(
            <ScopedConfigurationList
                actions={{searchPolicies: failingSearch, deletePolicy}}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Something went wrong. Try again')).toBeInTheDocument();
        });
    });

    test('deletes a policy from the row actions menu and refetches', async () => {
        const searchPolicies = jest.fn().mockResolvedValue({
            data: {
                policies: [
                    {
                        id: 'policy-del',
                        name: 'Temporary Policy',
                        type: 'system_setting',
                        roles: ['system_guest'],
                        rules: [{
                            actions: ['MobileEnableBiometrics'],
                            expression: 'true',
                            metadata: {values: {MobileEnableBiometrics: false}},
                        }],
                    },
                ],
                total: 1,
            },
        });
        const deletePolicy = jest.fn().mockResolvedValue({data: {}});

        renderWithContext(
            <ScopedConfigurationList
                actions={{searchPolicies, deletePolicy}}
            />,
        );

        await waitFor(() => {
            expect(screen.getByText('Temporary Policy')).toBeInTheDocument();
        });
        expect(screen.getByText('Enable Biometric Authentication: False')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Policy actions menu'}));
        await userEvent.click(screen.getByText('Delete'));

        await waitFor(() => {
            expect(deletePolicy).toHaveBeenCalledWith('policy-del');
        });
        expect(searchPolicies).toHaveBeenCalledTimes(2);
    });
});
