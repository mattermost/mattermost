// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {searchSystemSettingPolicies} from 'mattermost-redux/actions/access_control';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {getHistory} from 'utils/browser_history';
import {LicenseSkus} from 'utils/constants';

import SettingPolicyControl from './setting_policy_control';

jest.mock('mattermost-redux/actions/access_control', () => ({
    searchSystemSettingPolicies: jest.fn(),
}));

function buildState(overrides?: {
    featureEnabled?: boolean;
    abacEnabled?: boolean;
    isSystemAdmin?: boolean;
    isLicensed?: boolean;
}) {
    const {
        featureEnabled = true,
        abacEnabled = true,
        isSystemAdmin = true,
        isLicensed = true,
    } = overrides || {};

    return {
        entities: {
            general: {
                config: {
                    FeatureFlagSystemSettingPolicies: featureEnabled ? 'true' : 'false',
                },
                license: isLicensed ? {
                    IsLicensed: 'true',
                    SkuShortName: LicenseSkus.EnterpriseAdvanced,
                } : {
                    IsLicensed: 'false',
                },
            },
            admin: {
                config: {
                    AccessControlSettings: {
                        EnableAttributeBasedAccessControl: abacEnabled,
                    },
                },
            },
            users: {
                currentUserId: 'admin_id',
                profiles: {
                    admin_id: {
                        id: 'admin_id',
                        roles: isSystemAdmin ? 'system_admin system_user' : 'system_user',
                    },
                },
            },
            roles: {
                roles: {
                    system_admin: {id: 'system_admin', name: 'system_admin', permissions: ['manage_system']},
                    system_user: {id: 'system_user', name: 'system_user', permissions: []},
                },
            },
        },
    };
}

describe('SettingPolicyControl', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('renders nothing when feature flag, ABAC, license, or system admin check is not satisfied', () => {
        const cases = [
            buildState({featureEnabled: false}),
            buildState({abacEnabled: false}),
            buildState({isLicensed: false}),
            buildState({isSystemAdmin: false}),
        ];

        for (const state of cases) {
            const {unmount} = renderWithContext(
                <SettingPolicyControl settingKey='MobileEnableBiometrics'/>,
                state,
            );
            expect(screen.queryByTestId('setting-policy-control-MobileEnableBiometrics')).not.toBeInTheDocument();
            unmount();
        }
        expect(jest.mocked(searchSystemSettingPolicies)).not.toHaveBeenCalled();
    });

    test('renders "Scope by policy" link when no policies target the setting', async () => {
        jest.mocked(searchSystemSettingPolicies).mockReturnValue(() => Promise.resolve({
            data: {policies: [], total: 0},
        }));

        renderWithContext(
            <SettingPolicyControl settingKey='MobileEnableBiometrics'/>,
            buildState(),
        );

        await waitFor(() => {
            expect(screen.getByText('Scope by policy')).toBeInTheDocument();
        });

        const link = screen.getByRole('link', {name: /scope by policy/i});
        expect(link).toHaveAttribute(
            'href',
            '/admin_console/system_attributes/scoped_configuration/edit_policy/setting/MobileEnableBiometrics',
        );
    });

    test('renders direct policy link when exactly one policy targets the setting', async () => {
        jest.mocked(searchSystemSettingPolicies).mockReturnValue(() => Promise.resolve({
            data: {
                policies: [
                    {
                        id: 'pol1',
                        name: 'Contractor Biometrics',
                        type: 'system_setting',
                        rules: [{
                            actions: ['MobileEnableBiometrics'],
                            expression: 'true',
                            metadata: {values: {MobileEnableBiometrics: true}},
                        }],
                    },
                ],
                total: 1,
            },
        }));

        renderWithContext(
            <SettingPolicyControl settingKey='MobileEnableBiometrics'/>,
            buildState(),
        );

        await waitFor(() => {
            expect(screen.getByText('Contractor Biometrics')).toBeInTheDocument();
        });

        const link = screen.getByRole('link', {name: 'Contractor Biometrics'});
        expect(link).toHaveAttribute(
            'href',
            '/admin_console/system_attributes/scoped_configuration/edit_policy/pol1',
        );
    });

    test('renders dropdown menu when multiple policies target the setting', async () => {
        const pushSpy = jest.spyOn(getHistory(), 'push');
        jest.mocked(searchSystemSettingPolicies).mockReturnValue(() => Promise.resolve({
            data: {
                policies: [
                    {
                        id: 'pol1',
                        name: 'Contractor Biometrics',
                        type: 'system_setting',
                        rules: [{
                            actions: ['MobileEnableBiometrics'],
                            expression: 'true',
                            metadata: {values: {MobileEnableBiometrics: true}},
                        }],
                    },
                    {
                        id: 'pol2',
                        name: 'Executive Biometrics',
                        type: 'system_setting',
                        rules: [{
                            actions: ['MobileEnableBiometrics'],
                            expression: 'true',
                            metadata: {values: {MobileEnableBiometrics: false}},
                        }],
                    },
                ],
                total: 2,
            },
        }));

        renderWithContext(
            <SettingPolicyControl settingKey='MobileEnableBiometrics'/>,
            buildState(),
        );

        await waitFor(() => {
            expect(screen.getByText('Scoped by 2 policies')).toBeInTheDocument();
        });

        await userEvent.click(screen.getByRole('button', {name: /scoped by 2 policies/i}));
        await userEvent.click(screen.getByText('Executive Biometrics'));
        await waitFor(() => {
            expect(pushSpy).toHaveBeenCalledWith('/admin_console/system_attributes/scoped_configuration/edit_policy/pol2');
        });
    });
});
