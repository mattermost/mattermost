// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import AdminDefinition from './admin_definition';
import type {AdminDefinitionSetting, AdminDefinitionSettingInput} from './types';

describe('AdminDefinition - LogSettings.SlowRequestThresholdMilliseconds', () => {
    const getSetting = () => {
        const schema = AdminDefinition.environment.subsections.logging.schema;
        const settings = (schema && 'settings' in schema && schema.settings) ? schema.settings : [];
        return settings.find((s: AdminDefinitionSetting) => s.key === 'LogSettings.SlowRequestThresholdMilliseconds');
    };

    test('is a number setting on the Logging page', () => {
        expect(getSetting()?.type).toBe('number');
    });

    test('accepts 0 and positive values and rejects negative values', () => {
        const validate = (getSetting() as AdminDefinitionSettingInput | undefined)?.validate;
        expect(validate).toBeDefined();

        expect(validate!(0).isValid()).toBe(true);
        expect(validate!(1000).isValid()).toBe(true);
        expect(validate!(-1).isValid()).toBe(false);
    });
});
