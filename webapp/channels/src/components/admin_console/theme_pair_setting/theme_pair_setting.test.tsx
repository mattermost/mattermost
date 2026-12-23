// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import {Preferences} from 'mattermost-redux/constants';
import {getSyncedDefaultTheme} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';

import {act, fireEvent, renderWithContext, screen, userEvent, within} from 'tests/react_testing_utils';

import {DARK_THEME_KEYS, LIGHT_THEME_KEYS, clearThemeSettings, publishThemeSettings} from './allowed_themes_store';
import {AllowedThemesSetting, DefaultThemeSetting, SyncThemesSetting} from './theme_pair_setting';

const configWith = (themeSettings: Record<string, unknown>) => ({ThemeSettings: themeSettings} as unknown as Partial<AdminConfig>);

const brandLight = {...Preferences.THEMES.denim, type: 'custom', sidebarBg: '#7a1f3d', centerChannelBg: '#fff8f0'} as Theme;
const brandDark = {...Preferences.THEMES.onyx, type: 'custom', sidebarBg: '#3d0f1f', centerChannelBg: '#1a1012'} as Theme;

describe('getSyncedDefaultTheme with Automatic', () => {
    test.each([
        ['the Default Theme when it has the scheme', Preferences.THEMES.quartz, [], 'light', Preferences.THEMES.quartz],
        ['the fallback when the Default Theme has the other scheme', Preferences.THEMES.indigo, [], 'light', Preferences.THEMES.denim],
        ['the Default Theme for dark', Preferences.THEMES.indigo, [], 'dark', Preferences.THEMES.indigo],
        ['the first allowed theme when the result is not allowed', Preferences.THEMES.quartz, ['sapphire', 'indigo'], 'light', Preferences.THEMES.sapphire],
        ['a theme of the other scheme when no theme of the scheme is allowed, as users get', Preferences.THEMES.quartz, ['indigo'], 'light', Preferences.THEMES.indigo],
        ['a custom Default Theme of the scheme, even when presets are restricted', brandLight, ['sapphire', 'indigo'], 'light', brandLight],
        ['the fallback when a custom Default Theme has the other scheme', brandLight, [], 'dark', Preferences.THEMES.onyx],
    ] as const)('returns %s', (_, defaultTheme, allowed, scheme, expected) => {
        const allowedKeys = allowed.length ? [...allowed] : [...LIGHT_THEME_KEYS, ...DARK_THEME_KEYS];
        expect(getSyncedDefaultTheme(undefined, defaultTheme, scheme, allowedKeys)).toBe(expected);
    });
});

describe('SyncThemesSetting', () => {
    afterEach(clearThemeSettings);

    test('shows Same as Default theme where it fits and the resolved preset where it does not, and changes nothing when the page loads', () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                config={configWith({DefaultTheme: 'quartz', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['sapphire', 'indigo']})}
                onChange={onChange}
            />,
        );

        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Same as Default theme');
        expect(screen.getAllByRole('combobox')[1]).toHaveTextContent('Indigo');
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
        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Same as Default theme');
        expect(screen.getAllByRole('combobox')[1]).toHaveTextContent('Onyx');

        act(() => publishThemeSettings({defaultTheme: Preferences.THEMES.indigo}));

        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Denim');
        expect(screen.getAllByRole('combobox')[1]).toHaveTextContent('Same as Default theme');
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

describe('SyncThemesSetting Same as Default theme option', () => {
    afterEach(clearThemeSettings);

    test('lists Same as Default theme in the menu and saves it as an empty value', async () => {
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
        await userEvent.click(screen.getByRole('option', {name: 'Same as Default theme'}));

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

    test('switches the server default value, which shows as Denim, when the admin stops allowing Denim', () => {
        const onChange = jest.fn();
        renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value='default'
                config={configWith({DefaultTheme: 'default'})}
                onChange={onChange}
            />,
        );

        act(() => publishThemeSettings({allowed: ['indigo', 'sapphire']}));

        expect(onChange).toHaveBeenCalledWith('ThemeSettings.DefaultTheme', 'sapphire');
    });
});

describe('custom default themes', () => {
    afterEach(clearThemeSettings);

    const pasteTheme = (pasteBox: HTMLElement, theme: Partial<Theme>) => {
        fireEvent.paste(pasteBox, {clipboardData: {getData: () => JSON.stringify(theme)}});
    };

    test('saves the Default Theme as custom theme JSON, starting from the colours of the selected preset', async () => {
        const onChange = jest.fn();
        const {rerender} = renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value='sapphire'
                config={configWith({DefaultTheme: 'sapphire'})}
                onChange={onChange}
            />,
        );
        expect(screen.queryByLabelText('Copy and paste to share theme colors:')).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('combobox'));
        await userEvent.click(screen.getByRole('option', {name: 'Custom'}));

        const saved = JSON.parse(onChange.mock.calls[0][1]);
        expect(onChange.mock.calls[0][0]).toBe('ThemeSettings.DefaultTheme');
        expect(saved).toEqual({...Preferences.THEMES.sapphire, type: 'custom'});

        rerender(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value={onChange.mock.calls[0][1]}
                config={configWith({DefaultTheme: 'sapphire'})}
                onChange={onChange}
            />,
        );
        pasteTheme(screen.getByLabelText('Copy and paste to share theme colors:'), {sidebarBg: '#7A1F3D', centerChannelBg: '#fff8f0'});
        await userEvent.click(screen.getByRole('button', {name: 'Done'}));

        const pasted = JSON.parse(onChange.mock.lastCall[1]);
        expect(pasted).toMatchObject({type: 'custom', sidebarBg: '#7a1f3d', centerChannelBg: '#fff8f0', buttonBg: Preferences.THEMES.denim.buttonBg});
    });

    test('shows a saved custom Default Theme as Custom, with an Edit button for its editor, and changes nothing when the page loads', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value={JSON.stringify(brandDark)}
                config={configWith({DefaultTheme: JSON.stringify(brandDark), AllowedThemes: ['sapphire']})}
                onChange={onChange}
            />,
        );

        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Custom');
        expect(screen.queryByLabelText('Copy and paste to share theme colors:')).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: 'Edit custom default theme'}));
        expect(screen.getByRole('dialog')).toHaveTextContent('Custom default theme');
        expect((screen.getByLabelText('Copy and paste to share theme colors:') as HTMLTextAreaElement).value).toContain('"sidebarBg":"#3d0f1f"');

        // Closing without Done discards the draft.
        await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));
        expect(screen.queryByLabelText('Copy and paste to share theme colors:')).not.toBeInTheDocument();
        expect(onChange).not.toHaveBeenCalled();
    });

    test('keeps a custom Default Theme when the admin restricts the allowed themes', () => {
        const onChange = jest.fn();
        renderWithContext(
            <DefaultThemeSetting
                id='ThemeSettings.DefaultTheme'
                value={JSON.stringify(brandLight)}
                config={configWith({DefaultTheme: JSON.stringify(brandLight)})}
                onChange={onChange}
            />,
        );

        act(() => publishThemeSettings({allowed: ['indigo']}));

        expect(onChange).not.toHaveBeenCalled();
        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Custom');
    });

    test('offers a custom Default Theme of the scheme as Same as Default theme', () => {
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                config={configWith({DefaultTheme: JSON.stringify(brandLight), DefaultLightTheme: '', DefaultDarkTheme: ''})}
                onChange={jest.fn()}
            />,
        );

        expect(screen.getAllByRole('combobox')[0]).toHaveTextContent('Same as Default theme');
        expect(screen.getAllByRole('combobox')[1]).toHaveTextContent('Onyx');
    });

    test('saves a custom dark theme from the Dark picker, and warns when its colours make it light', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value=''
                config={configWith({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: 'indigo'})}
                onChange={onChange}
            />,
        );

        await userEvent.click(screen.getAllByRole('combobox')[1]);
        await userEvent.click(screen.getByRole('option', {name: 'Custom'}));

        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.DefaultDarkTheme', JSON.stringify({...Preferences.THEMES.indigo, type: 'custom'}));
        expect(screen.getByRole('dialog')).toHaveTextContent('Custom dark theme');
        expect(screen.queryByRole('alert')).not.toBeInTheDocument();

        pasteTheme(screen.getByLabelText('Copy and paste to share theme colors:'), {centerChannelBg: '#ffffff'});
        await userEvent.click(screen.getByRole('button', {name: 'Done'}));

        expect(JSON.parse(onChange.mock.lastCall[1])).toMatchObject({type: 'custom', centerChannelBg: '#ffffff'});
        expect(screen.getByRole('alert')).toHaveTextContent('This theme is light. Choose a darker Center Channel BG.');
    });

    test('restores the last custom theme when the admin picks Custom again', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value={JSON.stringify(brandLight)}
                config={configWith({DefaultTheme: 'denim', DefaultLightTheme: JSON.stringify(brandLight), DefaultDarkTheme: ''})}
                onChange={onChange}
            />,
        );

        await userEvent.click(screen.getAllByRole('combobox')[0]);
        await userEvent.click(screen.getByRole('option', {name: 'Quartz'}));
        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.DefaultLightTheme', 'quartz');
        expect(screen.queryByRole('button', {name: 'Edit custom light theme'})).not.toBeInTheDocument();

        await userEvent.click(screen.getAllByRole('combobox')[0]);
        await userEvent.click(screen.getByRole('option', {name: 'Custom'}));
        expect(JSON.parse(onChange.mock.lastCall[1])).toMatchObject({sidebarBg: brandLight.sidebarBg, centerChannelBg: brandLight.centerChannelBg});
    });

    test('keeps a custom light theme editable when no light preset is allowed', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <SyncThemesSetting
                id='ThemeSettings.DefaultLightTheme'
                value={JSON.stringify(brandLight)}
                config={configWith({DefaultTheme: 'denim', DefaultLightTheme: JSON.stringify(brandLight), DefaultDarkTheme: '', AllowedThemes: ['onyx']})}
                onChange={onChange}
            />,
        );

        const light = screen.getAllByRole('combobox')[0];
        expect(light.hasAttribute('disabled') || light.getAttribute('aria-disabled') === 'true').toBe(false);
        expect(screen.getByRole('button', {name: 'Edit custom light theme'})).toBeInTheDocument();

        // Only Same as Default theme and Custom: no light preset is allowed.
        await userEvent.click(light);
        expect(within(screen.getByRole('listbox')).getAllByRole('option').map((option) => option.textContent)).toEqual(['Same as Default theme', 'Custom']);

        await userEvent.click(screen.getByRole('option', {name: 'Same as Default theme'}));
        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.DefaultLightTheme', '');

        await userEvent.click(screen.getAllByRole('combobox')[0]);
        await userEvent.click(screen.getByRole('option', {name: 'Custom'}));
        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.DefaultLightTheme', JSON.stringify(brandLight));
    });
});

describe('AllowedThemesSetting warning', () => {
    afterEach(clearThemeSettings);

    const renderAllowed = (themeSettings: Record<string, unknown>) => renderWithContext(
        <AllowedThemesSetting
            id='ThemeSettings.AllowedThemes'
            value={themeSettings.AllowedThemes as string[]}
            config={configWith(themeSettings)}
            onChange={jest.fn()}
        />,
    );

    test('shows an Organization theme chip only while the Default theme is custom, and keeps it when others change', async () => {
        const onChange = jest.fn();
        const {unmount} = renderWithContext(
            <AllowedThemesSetting
                id='ThemeSettings.AllowedThemes'
                value={['denim', 'onyx']}
                config={configWith({DefaultTheme: JSON.stringify(brandLight), DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['denim', 'onyx']})}
                onChange={onChange}
            />,
        );
        expect(screen.getByText('Organization theme')).toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: /^Denim/}).querySelector('button')!);
        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.AllowedThemes', ['onyx']);
        expect(screen.getByText('Organization theme')).toBeInTheDocument();
        unmount();

        renderAllowed({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: []});
        expect(screen.queryByText('Organization theme')).not.toBeInTheDocument();
    });

    test('says all themes are allowed when none is selected, even with the Organization theme chip', async () => {
        renderWithContext(
            <AllowedThemesSetting
                id='ThemeSettings.AllowedThemes'
                value={['denim']}
                config={configWith({DefaultTheme: JSON.stringify(brandLight), DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['denim']})}
                onChange={jest.fn()}
            />,
        );
        expect(screen.queryByText('All themes are allowed')).not.toBeInTheDocument();

        await userEvent.click(screen.getByRole('button', {name: /^Denim/}).querySelector('button')!);
        expect(screen.getByText('All themes are allowed')).toBeInTheDocument();
    });

    test('names the theme users who sync get when no light theme is allowed', () => {
        renderAllowed({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['onyx']});

        expect(screen.getByText('Add a light theme or a custom Light default. Users who sync with their OS get Onyx in light mode until you do.')).toBeInTheDocument();
    });

    test('names the theme users who sync get when no dark theme is allowed', () => {
        renderAllowed({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['sapphire', 'quartz']});

        expect(screen.getByText('Add a dark theme or a custom Dark default. Users who sync with their OS get Sapphire in dark mode until you do.')).toBeInTheDocument();
    });

    test.each([
        ['a custom Light default', {DefaultTheme: 'denim', DefaultLightTheme: JSON.stringify(brandLight), DefaultDarkTheme: ''}],
        ['Automatic with a custom light Default Theme', {DefaultTheme: JSON.stringify(brandLight), DefaultLightTheme: '', DefaultDarkTheme: ''}],
    ])('does not warn about light themes with %s', (_, themeSettings) => {
        renderAllowed({...themeSettings, AllowedThemes: ['onyx']});

        expect(screen.queryByText(/Add a light theme/)).not.toBeInTheDocument();
    });

    test('follows an unsaved custom Light default', async () => {
        const onChange = jest.fn();
        const config = configWith({DefaultTheme: 'denim', DefaultLightTheme: '', DefaultDarkTheme: '', AllowedThemes: ['onyx']});
        renderWithContext(
            <>
                <AllowedThemesSetting
                    id='ThemeSettings.AllowedThemes'
                    value={['onyx']}
                    config={config}
                    onChange={jest.fn()}
                />
                <SyncThemesSetting
                    id='ThemeSettings.DefaultLightTheme'
                    value=''
                    config={config}
                    onChange={onChange}
                />
            </>,
        );
        expect(screen.getByText(/Add a light theme/)).toBeInTheDocument();

        // Automatic shows Onyx here, but a custom light theme starts from Denim's colours, not Onyx's.
        await userEvent.click(screen.getAllByRole('combobox')[1]);
        await userEvent.click(within(screen.getByRole('listbox')).getByRole('option', {name: 'Custom'}));

        expect(onChange).toHaveBeenLastCalledWith('ThemeSettings.DefaultLightTheme', JSON.stringify({...Preferences.THEMES.denim, type: 'custom'}));
        expect(screen.queryByText(/Add a light theme/)).not.toBeInTheDocument();
    });
});
