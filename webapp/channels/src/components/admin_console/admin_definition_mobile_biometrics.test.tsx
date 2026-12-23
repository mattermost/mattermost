// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import AdminDefinition from './admin_definition';
import {getSystemSettingDefinition} from './scoped_configuration/settings';
import type {AdminDefinitionConfigSchemaSection, AdminDefinitionSetting} from './types';

describe('AdminDefinition - MobileEnableBiometrics Policy Scoping', () => {
    test('links NativeAppSettings.MobileEnableBiometrics to MobileEnableBiometrics policy_setting_key', () => {
        const mobileSecuritySection = AdminDefinition.environment.subsections.mobile_security;
        const sections = 'sections' in mobileSecuritySection.schema! ? mobileSecuritySection.schema.sections : undefined;
        const generalSection = sections?.find((section: AdminDefinitionConfigSchemaSection) => section.key === 'MobileSecuritySettings.General');
        const biometricsSetting = generalSection?.settings.find((setting: AdminDefinitionSetting) => setting.key === 'NativeAppSettings.MobileEnableBiometrics');

        expect(biometricsSetting).toBeDefined();
        expect(biometricsSetting?.policy_setting_key).toBe('MobileEnableBiometrics');
    });

    test('registers MobileEnableBiometrics in AVAILABLE_SYSTEM_SETTINGS as a boolean setting', () => {
        const def = getSystemSettingDefinition('MobileEnableBiometrics');

        expect(def).toBeDefined();
        expect(def?.valueType).toBe('bool');
        expect(def?.defaultValue).toBe('true');
    });
});
