// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig} from '@mattermost/types/config';

import AdminDefinition from './admin_definition';
import SchemaAdminSettings, {getConfigFromState} from './schema_admin_settings';
import type {AdminDefinitionSetting, AdminDefinitionSettingInput, AdminDefinitionSubSectionSchema, Check, ConsoleAccess} from './types';

const customizationSchema = AdminDefinition.site.subsections.customization.schema as AdminDefinitionSubSectionSchema;

const customizationSettings = ('settings' in customizationSchema && customizationSchema.settings) ? customizationSchema.settings : [];

const experimentalSchema = AdminDefinition.experimental.subsections.experimental_features.schema;
const experimentalSettings = (experimentalSchema && 'settings' in experimentalSchema && experimentalSchema.settings) ? experimentalSchema.settings : [];

const findSetting = (settings: AdminDefinitionSetting[], key: string) => settings.find((setting) => setting.key === key);

// getStateFromConfig is a static hoisted through injectIntl, so it isn't visible on the exported type.
const {getStateFromConfig} = SchemaAdminSettings as unknown as {
    getStateFromConfig: (config: Partial<AdminConfig>, schema: AdminDefinitionSubSectionSchema) => Record<string, unknown>;
};

describe('AdminDefinition - graduated theme and onboarding settings', () => {
    const graduatedKeys = [
        'ThemeSettings.EnableThemeSelection',
        'ThemeSettings.AllowCustomThemes',
        'ThemeSettings.AllowedThemes',
        'ThemeSettings.DefaultTheme',
        'ServiceSettings.EnableTutorial',
        'ServiceSettings.EnableOnboardingFlow',
    ];

    test.each(graduatedKeys)('%s is defined on Site Configuration > Customization', (key) => {
        expect(findSetting(customizationSettings, key)).toBeDefined();
    });

    test.each(graduatedKeys)('%s is no longer defined under Experimental > Features', (key) => {
        expect(findSetting(experimentalSettings, key)).toBeUndefined();
    });

    const boolGraduatedKeys = [
        'ThemeSettings.EnableThemeSelection',
        'ThemeSettings.AllowCustomThemes',
        'ServiceSettings.EnableTutorial',
        'ServiceSettings.EnableOnboardingFlow',
    ];

    test.each(boolGraduatedKeys)('%s is a bool control that round-trips its value through the admin console', (key) => {
        const setting = findSetting(customizationSettings, key) as AdminDefinitionSetting;

        expect(setting.type).toBe('bool');

        const schema = {...customizationSchema, settings: [setting]} as AdminDefinitionSubSectionSchema;
        const [section, field] = key.split('.') as [keyof AdminConfig, string];

        const stateFalse = getStateFromConfig(
            {[section]: {[field]: false}} as unknown as Partial<AdminConfig>,
            schema,
        );
        expect(stateFalse[key]).toBe(false);

        const stateTrue = getStateFromConfig(
            {[section]: {[field]: true}} as unknown as Partial<AdminConfig>,
            schema,
        );
        expect(stateTrue[key]).toBe(true);

        // The value chosen in the console must be the value written back to config, not the base config value.
        const config = getConfigFromState(
            {[section]: {[field]: true}} as unknown as Partial<AdminConfig>,
            stateFalse,
            schema,
            () => false,
        );
        expect((config[section] as Record<string, unknown>)[field]).toBe(false);
    });

    test('AllowedThemes round-trips through the admin console as a string array', () => {
        const setting = findSetting(customizationSettings, 'ThemeSettings.AllowedThemes') as AdminDefinitionSettingInput;

        expect(setting.type).toBe('text');
        expect(setting.multiple).toBe(true);

        const schema = {...customizationSchema, settings: [setting]} as AdminDefinitionSubSectionSchema;

        const state = getStateFromConfig(
            {ThemeSettings: {AllowedThemes: ['denim', 'onyx']}} as unknown as Partial<AdminConfig>,
            schema,
        );
        expect(state['ThemeSettings.AllowedThemes']).toEqual(['denim', 'onyx']);

        const config = getConfigFromState(
            {ThemeSettings: {AllowedThemes: []}} as unknown as Partial<AdminConfig>,
            state,
            schema,
            () => false,
        );
        expect(config.ThemeSettings?.AllowedThemes).toEqual(['denim', 'onyx']);
    });
});

describe('AdminDefinition - default light and dark themes', () => {
    test.each([
        ['ThemeSettings.DefaultLightTheme', ['', 'denim', 'sapphire', 'quartz']],
        ['ThemeSettings.DefaultDarkTheme', ['', 'indigo', 'onyx']],
    ])('%s offers Automatic and only presets of its scheme, and round-trips the choice', (key, values) => {
        const setting = findSetting(customizationSettings, key) as Extract<AdminDefinitionSetting, {type: 'dropdown'}>;

        expect(setting.type).toBe('dropdown');
        expect(setting.options.map((option) => option.value)).toEqual(values);

        const schema = {...customizationSchema, settings: [setting]} as AdminDefinitionSubSectionSchema;
        const field = key.split('.')[1];
        const state = getStateFromConfig({ThemeSettings: {[field]: values[1]}} as unknown as Partial<AdminConfig>, schema);
        expect(state[key]).toBe(values[1]);

        const config = getConfigFromState({ThemeSettings: {[field]: values[1]}} as unknown as Partial<AdminConfig>, {[key]: ''}, schema, () => false);
        expect((config.ThemeSettings as unknown as Record<string, unknown>)[field]).toBe('');
    });

    test.each(['ThemeSettings.DefaultLightTheme', 'ThemeSettings.DefaultDarkTheme'])('%s is disabled while theme selection is off', (key) => {
        const isDisabled = findSetting(customizationSettings, key)?.isDisabled as Exclude<Check, boolean>;
        const consoleAccess: ConsoleAccess = {read: {}, write: {'site.customization': true}};

        expect(isDisabled({}, {'ThemeSettings.EnableThemeSelection': false}, undefined, true, consoleAccess)).toBe(true);
        expect(isDisabled({}, {'ThemeSettings.EnableThemeSelection': true}, undefined, true, consoleAccess)).toBe(false);
    });
});
