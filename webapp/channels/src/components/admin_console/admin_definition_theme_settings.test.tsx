// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AdminConfig, ClientLicense} from '@mattermost/types/config';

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
    const license = {IsLicensed: 'true', SkuShortName: 'enterprise'} as ClientLicense;
    const consoleAccess: ConsoleAccess = {read: {}, write: {'site.customization': true}};
    const check = (key: string, field: 'isHidden' | 'isDisabled', state: Record<string, unknown>) => {
        const fn = findSetting(customizationSettings, key)?.[field] as Exclude<Check, boolean>;
        return fn({}, state, license, true, consoleAccess);
    };
    const loadValue = (key: string, themeSettings: Record<string, unknown>) => {
        const setting = findSetting(customizationSettings, key) as AdminDefinitionSetting;
        const schema = {...customizationSchema, settings: [setting]} as AdminDefinitionSubSectionSchema;
        return getStateFromConfig({ThemeSettings: themeSettings} as unknown as Partial<AdminConfig>, schema)[key];
    };

    test.each([
        ['ThemeSettings.DefaultLightTheme', ['denim', 'sapphire', 'quartz']],
        ['ThemeSettings.DefaultDarkTheme', ['indigo', 'onyx']],
    ])('%s offers only presets of its scheme and saves the choice', (key, values) => {
        const setting = findSetting(customizationSettings, key) as Extract<AdminDefinitionSetting, {type: 'dropdown'}>;
        expect(setting.options.map((option) => option.value)).toEqual(values);

        const schema = {...customizationSchema, settings: [setting]} as AdminDefinitionSubSectionSchema;
        const field = key.split('.')[1];
        const config = getConfigFromState({ThemeSettings: {[field]: ''}} as unknown as Partial<AdminConfig>, {[key]: values[1]}, schema, () => false);
        expect((config.ThemeSettings as unknown as Record<string, unknown>)[field]).toBe(values[1]);
    });

    test.each([
        ['unset with a light Default Theme', {DefaultTheme: 'quartz', DefaultLightTheme: '', DefaultDarkTheme: ''}, 'quartz', 'onyx'],
        ['unset with a dark Default Theme', {DefaultTheme: 'indigo'}, 'denim', 'indigo'],
        ['unset with the legacy Default Theme', {DefaultTheme: 'default'}, 'denim', 'onyx'],
        ['configured', {DefaultTheme: 'quartz', DefaultLightTheme: 'sapphire', DefaultDarkTheme: 'indigo'}, 'sapphire', 'indigo'],
        ['configured with the other scheme', {DefaultTheme: 'quartz', DefaultLightTheme: 'onyx', DefaultDarkTheme: 'denim'}, 'quartz', 'onyx'],
    ])('shows the effective light and dark themes when %s', (_, themeSettings, light, dark) => {
        expect(loadValue('ThemeSettings.DefaultLightTheme', themeSettings)).toBe(light);
        expect(loadValue('ThemeSettings.DefaultDarkTheme', themeSettings)).toBe(dark);
    });

    test('Follow OS appearance by default round-trips through the admin console', () => {
        expect(findSetting(customizationSettings, 'ThemeSettings.DefaultFollowOSAppearance')?.type).toBe('bool');
        expect(loadValue('ThemeSettings.DefaultFollowOSAppearance', {DefaultFollowOSAppearance: false})).toBe(false);
        expect(loadValue('ThemeSettings.DefaultFollowOSAppearance', {DefaultFollowOSAppearance: true})).toBe(true);
    });

    test.each([
        ['following the OS', true, true, {DefaultTheme: true, DefaultLightTheme: false, DefaultDarkTheme: false}, false],
        ['not following the OS', true, false, {DefaultTheme: false, DefaultLightTheme: true, DefaultDarkTheme: true}, false],
        ['theme selection disabled', false, true, {DefaultTheme: false, DefaultLightTheme: true, DefaultDarkTheme: true}, true],
    ])('shows the right theme fields when %s', (_, selection, follow, hidden, followDisabled) => {
        const state = {'ThemeSettings.EnableThemeSelection': selection, 'ThemeSettings.DefaultFollowOSAppearance': follow};
        for (const [field, isHidden] of Object.entries(hidden)) {
            expect(check(`ThemeSettings.${field}`, 'isHidden', state)).toBe(isHidden);
        }
        expect(check('ThemeSettings.DefaultFollowOSAppearance', 'isHidden', state)).toBe(false);
        expect(check('ThemeSettings.DefaultFollowOSAppearance', 'isDisabled', state)).toBe(followDisabled);
    });

    test.each([
        ['ThemeSettings.DefaultFollowOSAppearance', true],
        ['ThemeSettings.DefaultTheme', false],
        ['ThemeSettings.DefaultLightTheme', true],
        ['ThemeSettings.DefaultDarkTheme', true],
    ])('%s is hidden without a qualifying license', (key, follow) => {
        const fn = findSetting(customizationSettings, key)?.isHidden as Exclude<Check, boolean>;
        const state = {'ThemeSettings.EnableThemeSelection': true, 'ThemeSettings.DefaultFollowOSAppearance': follow};
        expect(fn({}, state, license, true, consoleAccess)).toBe(false);
        expect(fn({}, state, {IsLicensed: 'false'} as ClientLicense, true, consoleAccess)).toBe(true);
        expect(fn({}, state, {IsLicensed: 'true', SkuShortName: 'starter'} as ClientLicense, true, consoleAccess)).toBe(true);
    });
});
