// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import AdminDefinition from './admin_definition';
import {getSystemSettingDefinition} from './scoped_configuration/settings';
import type {AdminDefinitionConfigSchemaSection, AdminDefinitionSetting} from './types';

describe('AdminDefinition - Mobile Security Policy Scoping', () => {
    test.each([
        ['NativeAppSettings.MobileEnableBiometrics', 'MobileEnableBiometrics'],
        ['NativeAppSettings.MobilePreventScreenCapture', 'MobilePreventScreenCapture'],
    ])('links %s to %s policy_setting_key', (settingKey, policySettingKey) => {
        const mobileSecuritySection = AdminDefinition.environment.subsections.mobile_security;
        const sections = 'sections' in mobileSecuritySection.schema! ? mobileSecuritySection.schema.sections : undefined;
        const generalSection = sections?.find((section: AdminDefinitionConfigSchemaSection) => section.key === 'MobileSecuritySettings.General');
        const setting = generalSection?.settings.find((item: AdminDefinitionSetting) => item.key === settingKey);

        expect(setting).toBeDefined();
        expect(setting?.policy_setting_key).toBe(policySettingKey);
    });

    test.each([
        'MobileEnableBiometrics',
        'MobilePreventScreenCapture',
    ])('registers %s in AVAILABLE_SYSTEM_SETTINGS as a boolean setting', (policySettingKey) => {
        const def = getSystemSettingDefinition(policySettingKey);

        expect(def).toBeDefined();
        expect(def?.valueType).toBe('bool');
        expect(def?.defaultValue).toBe('true');
    });
});
