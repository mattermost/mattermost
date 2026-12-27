// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import {DARK_THEME_KEYS, LIGHT_THEME_KEYS, clearThemeSettings, publishThemeSettings} from './allowed_themes_store';
import {DefaultThemeSetting, SyncThemesSetting, resolveAutomatic} from './theme_pair_setting';

const configWith = (themeSettings: Record<string, unknown>) => ({ThemeSettings: themeSettings} as unknown as Partial<AdminConfig>);

describe('resolveAutomatic', () => {
    test.each([
        ['the Default Theme when it has the scheme', 'quartz', [], LIGHT_THEME_KEYS, 'denim', 'quartz'],
        ['the fallback when the Default Theme has the other scheme', 'indigo', [], LIGHT_THEME_KEYS, 'denim', 'denim'],
        ['the Default Theme for dark', 'indigo', [], DARK_THEME_KEYS, 'onyx', 'indigo'],
        ['the first allowed theme when the result is not allowed', 'quartz', ['sapphire', 'indigo'], LIGHT_THEME_KEYS, 'denim', 'sapphire'],
        ['the result when no theme of the scheme is allowed', 'quartz', ['indigo'], LIGHT_THEME_KEYS, 'denim', 'quartz'],
    ] as const)('returns %s', (_, defaultTheme, allowed, scheme, fallback, expected) => {
        const allowedKeys = allowed.length ? [...allowed] : [...LIGHT_THEME_KEYS, ...DARK_THEME_KEYS];
        expect(resolveAutomatic(defaultTheme, allowedKeys, scheme, fallback)).toBe(expected);
    });
});

describe('SyncThemesSetting', () => {
    afterEach(clearThemeSettings);

    test('shows Automatic with the theme it resolves to, and changes nothing when the page loads', () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                config={configWith({DefaultTheme: 'quartz', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['sapphire', 'indigo']})}
                onChange={onChange}
            />,
        );

        expect(screen.getByText('Automatic (Sapphire)')).toBeInTheDocument();
        expect(screen.getByText('Automatic (Indigo)')).toBeInTheDocument();
        expect(onChange).not.toHaveBeenCalled();
    });

    test('follows unsaved changes to the Default Theme', () => {
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                config={configWith({DefaultTheme: 'quartz', DefaultLightTheme: '', DefaultDarkTheme: ''})}
                onChange={jest.fn()}
            />,
        );
        expect(screen.getByText('Automatic (Quartz)')).toBeInTheDocument();

        act(() => publishThemeSettings({defaultTheme: 'indigo'}));

        expect(screen.getByText('Automatic (Denim)')).toBeInTheDocument();
        expect(screen.getByText('Automatic (Indigo)')).toBeInTheDocument();
    });

    test('switches a chosen theme that the admin stops allowing, and leaves Automatic alone', () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value='quartz'
                config={configWith({DefaultTheme: 'denim', DefaultLightTheme: 'quartz', DefaultDarkTheme: ''})}
                onChange={onChange}
            />,
        );

        act(() => publishThemeSettings({allowed: ['sapphire', 'onyx']}));

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('ThemeSettings.DefaultLightTheme', 'sapphire');
        expect(screen.getByText('Quartz isn\'t allowed any more, so this is now Sapphire.')).toBeInTheDocument();
    });
});

describe('SyncThemesSetting Automatic option', () => {
    afterEach(clearThemeSettings);

    test('lists Automatic in the menu and saves it as an empty value', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value='sapphire'
                config={configWith({DefaultTheme: 'quartz', DefaultLightTheme: 'sapphire', DefaultDarkTheme: ''})}
                onChange={onChange}
            />,
        );

        await userEvent.click(screen.getAllByRole('combobox')[0]);
        await userEvent.click(screen.getByRole('option', {name: 'Automatic (Quartz)'}));

        expect(onChange).toHaveBeenCalledWith('ThemeSettings.DefaultLightTheme', '');
    });
});

describe('SyncThemesSetting environment overrides', () => {
    afterEach(clearThemeSettings);

    test.each([
        ['dark', {DefaultDarkTheme: true}, false, true],
        ['light', {}, true, false],
    ])('locks only the %s picker when its default is set by an environment variable', (_, environmentThemeSettings, setByEnv, darkDisabled) => {
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                setByEnv={setByEnv}
                config={configWith({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: ''})}
                onChange={jest.fn()}
            />,
            {entities: {admin: {environmentConfig: {ThemeSettings: environmentThemeSettings}}}},
        );

        const [light, dark] = screen.getAllByRole('combobox');
        expect(light.hasAttribute('disabled') || light.getAttribute('aria-disabled') === 'true').toBe(setByEnv);
        expect(dark.hasAttribute('disabled') || dark.getAttribute('aria-disabled') === 'true').toBe(darkDisabled);
    });
});

describe('DefaultThemeSetting', () => {
    afterEach(clearThemeSettings);

    test('changes nothing when the page loads with a Default Theme that is not allowed', () => {
        const onChange = jest.fn();
        renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value='quartz'
                config={configWith({DefaultTheme: 'quartz', AllowedThemes: ['sapphire', 'indigo']})}
                onChange={onChange}
            />,
        );

        expect(onChange).not.toHaveBeenCalled();
    });

    test('switches to an allowed theme of the same scheme when the admin stops allowing it', () => {
        const onChange = jest.fn();
        renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value='quartz'
                config={configWith({DefaultTheme: 'quartz'})}
                onChange={onChange}
            />,
        );

        act(() => publishThemeSettings({allowed: ['indigo', 'sapphire']}));

        expect(onChange).toHaveBeenCalledWith('ThemeSettings.DefaultTheme', 'sapphire');
    });
});
