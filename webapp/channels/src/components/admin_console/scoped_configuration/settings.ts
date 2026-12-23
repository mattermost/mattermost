// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import {roleMessages, type RoleDefinition} from '../permission_policies/roles';

export type SystemSettingValueType = 'bool' | 'string' | 'number' | 'select';

export interface SystemSettingSelectOption {
    value: string;
    label: MessageDescriptor;
}

export interface SystemSettingConfigDefinition {
    key: string;
    label: MessageDescriptor;
    description: MessageDescriptor;
    valueType: SystemSettingValueType;
    defaultValue: string;
    options?: SystemSettingSelectOption[];
}

export const SCOPED_CONFIGURATION_LIST_ROUTE = '/admin_console/system_attributes/scoped_configuration';
export const SCOPED_CONFIGURATION_EDIT_ROUTE = '/admin_console/system_attributes/scoped_configuration/edit_policy';

const scopedRoleMessages = defineMessages({
    memberDescription: {
        id: 'admin.scoped_configuration.role.system_user.description',
        defaultMessage: 'Applies to regular members. System administrators fall back to this policy if no administrator-specific policy overrides the same setting.',
        description: 'Description of the Members role option when configuring who a scoped configuration policy applies to',
    },
});

export const SCOPED_CONFIGURATION_ROLES: RoleDefinition[] = [
    {value: 'system_user', label: roleMessages.memberLabel, description: scopedRoleMessages.memberDescription},
    {value: 'system_admin', label: roleMessages.adminLabel, description: roleMessages.adminDescription},
    {value: 'system_guest', label: roleMessages.guestLabel, description: roleMessages.guestDescription},
];

const systemSettingMessages = defineMessages({
    mobileEnableBiometricsLabel: {
        id: 'admin.scoped_configuration.setting.mobile_enable_biometrics.label',
        defaultMessage: 'Enable Biometric Authentication',
        description: 'Setting name in Scoped Configuration for enforcing biometric authentication on mobile apps',
    },
    mobileEnableBiometricsDescription: {
        id: 'admin.scoped_configuration.setting.mobile_enable_biometrics.description',
        defaultMessage: 'Enforce biometric authentication (with PIN/passcode fallback) before accessing the mobile app',
        description: 'Setting description in Scoped Configuration explaining mobile biometric authentication override',
    },
    mobilePreventScreenCaptureLabel: {
        id: 'admin.scoped_configuration.setting.mobile_prevent_screen_capture.label',
        defaultMessage: 'Prevent Screen Capture',
        description: 'Setting name in Scoped Configuration for blocking screenshots and screen recordings on mobile apps',
    },
    mobilePreventScreenCaptureDescription: {
        id: 'admin.scoped_configuration.setting.mobile_prevent_screen_capture.description',
        defaultMessage: 'Block screenshots and screen recordings when using the mobile app',
        description: 'Setting description in Scoped Configuration explaining mobile screen capture prevention override',
    },
});

export const AVAILABLE_SYSTEM_SETTINGS: SystemSettingConfigDefinition[] = [
    {
        key: 'MobileEnableBiometrics',
        label: systemSettingMessages.mobileEnableBiometricsLabel,
        description: systemSettingMessages.mobileEnableBiometricsDescription,
        valueType: 'bool',
        defaultValue: 'true',
    },
    {
        key: 'MobilePreventScreenCapture',
        label: systemSettingMessages.mobilePreventScreenCaptureLabel,
        description: systemSettingMessages.mobilePreventScreenCaptureDescription,
        valueType: 'bool',
        defaultValue: 'true',
    },
];

export function getSystemSettingDefinition(key: string): SystemSettingConfigDefinition | undefined {
    return AVAILABLE_SYSTEM_SETTINGS.find((item) => item.key === key);
}

export function stringifySystemSettingValue(raw: unknown): string | undefined {
    if (typeof raw === 'boolean') {
        return raw ? 'true' : 'false';
    }
    if (typeof raw === 'number') {
        return String(raw);
    }
    if (typeof raw === 'string') {
        return raw;
    }
    return undefined;
}
