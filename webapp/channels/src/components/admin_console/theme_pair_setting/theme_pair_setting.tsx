// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {Combobox} from '@mattermost/compass-ui/components/combobox';
import type {ComboboxOption} from '@mattermost/compass-ui/components/combobox';
import {Select} from '@mattermost/compass-ui/components/select';
import type {SelectOption} from '@mattermost/compass-ui/components/select';
import type {AdminConfig} from '@mattermost/types/config';

import {Preferences} from 'mattermost-redux/constants';
import type {Theme, ThemeKey} from 'mattermost-redux/selectors/entities/preferences';

import {ALL_THEME_KEYS, DARK_THEME_KEYS, LIGHT_THEME_KEYS, allowedFromValue, publishAllowedThemes, useAllowedThemes} from './allowed_themes_store';

import './theme_pair_setting.scss';

export const DARK_THEME_SETTING_KEY = 'ThemeSettings.DefaultDarkTheme';

function asKey(value: string | undefined, keys: ThemeKey[]): ThemeKey | undefined {
    const key = value?.trim().toLowerCase() as ThemeKey | undefined;
    return key && keys.includes(key) ? key : undefined;
}

// resolveSyncThemes works out the light and dark themes users who sync get for a saved configuration:
// the configured theme, or else the Default Theme if it has that scheme, or else Denim or Onyx.
export function resolveSyncThemes(config: Partial<AdminConfig>): {light: ThemeKey; dark: ThemeKey} {
    const settings = config.ThemeSettings;
    return {
        light: asKey(settings?.DefaultLightTheme, LIGHT_THEME_KEYS) ?? asKey(settings?.DefaultTheme, LIGHT_THEME_KEYS) ?? 'denim',
        dark: asKey(settings?.DefaultDarkTheme, DARK_THEME_KEYS) ?? asKey(settings?.DefaultTheme, DARK_THEME_KEYS) ?? 'onyx',
    };
}

function hexToRgb(hex: string): string {
    const value = hex.replace('#', '');
    const full = value.length === 3 ? value.split('').map((c) => c + c).join('') : value.slice(0, 6);
    const n = parseInt(full, 16);
    return `${(n >> 16) & 255}, ${(n >> 8) & 255}, ${n & 255}`;
}

// ThemeSwatch is a 16px square preview of a theme: its sidebar, center channel and button colors.
const ThemeSwatch = ({theme}: {theme: Theme}) => (
    <span
        className='ThemeSwatch'
        aria-hidden='true'
        style={{borderColor: theme.centerChannelColor + '29'}}
    >
        <span
            className='ThemeSwatch__sidebar'
            style={{background: theme.sidebarBg}}
        />
        <span
            className='ThemeSwatch__center'
            style={{background: theme.centerChannelBg}}
        >
            <span style={{background: theme.buttonBg}}/>
        </span>
    </span>
);

type CardProps = {
    id: string;
    caption?: React.ReactNode;
    note?: React.ReactNode;
    value: ThemeKey;
    options: ThemeKey[];
    disabled?: boolean;
    onChange: (value: ThemeKey) => void;
};

// ThemeSelectCard is a theme select with a swatch of the selected theme. The card, and the select
// in it, are drawn in the selected theme's colors.
const ThemeSelectCard = ({id, caption, note, value, options, disabled, onChange}: CardProps) => {
    const theme = Preferences.THEMES[value];
    const selectOptions: SelectOption[] = options.map((key) => ({
        value: key,
        label: Preferences.THEMES[key].type,
        leadingVisual: (
            <ThemeSwatch theme={Preferences.THEMES[key]}/>
        ),
    }));

    // The select reads these theme variables, so overriding them on the card draws it in the selected theme.
    const themeVariables = {
        '--center-channel-bg': theme.centerChannelBg,
        '--center-channel-color': theme.centerChannelColor,
        '--center-channel-color-rgb': hexToRgb(theme.centerChannelColor),
        '--button-bg': theme.buttonBg,
        '--button-bg-rgb': hexToRgb(theme.buttonBg),
    } as React.CSSProperties;

    return (
        <div
            className='ThemeSelectCard'
            style={{...themeVariables, background: theme.centerChannelBg, color: theme.centerChannelColor, borderColor: theme.centerChannelColor + '29'}}
        >
            {caption && (
                <label
                    className='ThemeSelectCard__caption'
                    htmlFor={id}
                >
                    {caption}
                </label>
            )}
            <div className='ThemeSelectCard__control'>
                <Select
                    id={id}
                    className='ThemeSelectCard__select'
                    size='medium'
                    leadingIcon={<ThemeSwatch theme={theme}/>}
                    options={selectOptions}
                    value={value}
                    disabled={disabled}
                    onChange={(key) => onChange(key as ThemeKey)}
                />
            </div>
            {note && <p className='ThemeSelectCard__note'>{note}</p>}
        </div>
    );
};

type SettingProps = {
    id: string;
    value?: string | string[];
    disabled?: boolean;
    setByEnv?: boolean;
    config: Partial<AdminConfig>;
    onChange: (id: string, value: unknown) => void;
};

const themeName = (key: ThemeKey) => Preferences.THEMES[key].type;

// AllowedThemesSetting edits ThemeSettings.AllowedThemes as chips, and publishes its value so the
// default theme pickers below only offer allowed themes, even before the page is saved.
export const AllowedThemesSetting = ({id, value, disabled, setByEnv, onChange}: SettingProps) => {
    const intl = useIntl();
    const [allowed, setAllowed] = useState<ThemeKey[]>(() => allowedFromValue(value as string[] | undefined));

    useEffect(() => {
        publishAllowedThemes(allowed);
    }, []);

    const options: ComboboxOption[] = ALL_THEME_KEYS.map((key) => ({
        value: key,
        label: themeName(key),
        leadingVisual: (
            <ThemeSwatch theme={Preferences.THEMES[key]}/>
        ),
    }));

    const handleChange = (next: string | string[] | null) => {
        const keys = ALL_THEME_KEYS.filter((key) => (Array.isArray(next) ? next : []).includes(key));
        setAllowed(keys);
        publishAllowedThemes(keys.length ? keys : ALL_THEME_KEYS);

        // Every preset allowed is saved as an empty list, which also allows presets added later.
        onChange(id, keys.length === ALL_THEME_KEYS.length ? [] : keys);
    };

    let message;
    if (allowed.length && !allowed.some((key) => LIGHT_THEME_KEYS.includes(key))) {
        message = intl.formatMessage({id: 'admin.customization.allowedThemes.noLight', defaultMessage: 'Add a light theme. Users who sync with their OS need one, so they get Denim until you do.'});
    } else if (allowed.length && !allowed.some((key) => DARK_THEME_KEYS.includes(key))) {
        message = intl.formatMessage({id: 'admin.customization.allowedThemes.noDark', defaultMessage: 'Add a dark theme. Users who sync with their OS need one, so they get Onyx until you do.'});
    }

    return (
        <Combobox
            id={id}
            className='AllowedThemesSetting'
            multiple={true}
            size='medium'
            options={options}
            value={allowed}
            onChange={handleChange}
            disabled={disabled || setByEnv}
            placeholder={allowed.length ? undefined : intl.formatMessage({id: 'admin.customization.allowedThemes.placeholder', defaultMessage: 'All themes are allowed'})}
            selectionsLabel={intl.formatMessage({id: 'admin.customization.allowedThemes.selections', defaultMessage: 'Allowed themes'})}
            message={message}
            messageTone='error'
        />
    );
};

// useAllowedValue keeps a picker's value among the allowed themes. When the theme it holds stops being
// allowed, it switches to the first allowed choice (or a fallback) and returns a note saying so. If that
// theme is allowed again before the admin picks another one, it switches back and the note goes away.
function useAllowedValue(value: ThemeKey, choices: ThemeKey[], fallbacks: ThemeKey[], onSwitch: (key: ThemeKey) => void) {
    const intl = useIntl();
    const [switchedFrom, setSwitchedFrom] = useState<ThemeKey>();
    useEffect(() => {
        if (switchedFrom && choices.includes(switchedFrom)) {
            setSwitchedFrom(undefined);
            onSwitch(switchedFrom);
            return;
        }
        if (choices.includes(value)) {
            return;
        }
        const next = choices[0] ?? fallbacks[0];
        if (next && next !== value) {
            setSwitchedFrom((previous) => previous ?? value);
            onSwitch(next);
        }
    }, [choices.join(',')]);

    const note = switchedFrom && value !== switchedFrom ? intl.formatMessage(
        {id: 'admin.customization.themePair.switched', defaultMessage: '{previous} isn\'t allowed any more, so this is now {theme}.'},
        {previous: themeName(switchedFrom), theme: themeName(value)},
    ) : undefined;

    // Called when the admin picks a theme themselves, which ends the switch.
    const clear = () => setSwitchedFrom(undefined);
    return [note, clear] as const;
}

// SyncThemesSetting edits ThemeSettings.DefaultLightTheme (its own key) and ThemeSettings.DefaultDarkTheme.
export const SyncThemesSetting = ({id, disabled, setByEnv, config, onChange}: SettingProps) => {
    const allowed = useAllowedThemes(config);
    const [themes, setThemes] = useState(() => resolveSyncThemes(config));
    const isDisabled = disabled || setByEnv;

    const lightChoices = allowed.filter((key) => LIGHT_THEME_KEYS.includes(key));
    const darkChoices = allowed.filter((key) => DARK_THEME_KEYS.includes(key));

    const setLight = (light: ThemeKey) => {
        setThemes((prev) => ({...prev, light}));
        onChange(id, light);
    };
    const setDark = (dark: ThemeKey) => {
        setThemes((prev) => ({...prev, dark}));
        onChange(DARK_THEME_SETTING_KEY, dark);
    };

    const [lightNote, clearLightNote] = useAllowedValue(themes.light, lightChoices, ['denim'], setLight);
    const [darkNote, clearDarkNote] = useAllowedValue(themes.dark, darkChoices, ['onyx'], setDark);

    return (
        <div className='ThemePairSetting'>
            <ThemeSelectCard
                id={`${id}_light`}
                caption={
                    <FormattedMessage
                        id='admin.customization.themePair.light'
                        defaultMessage='Light'
                    />
                }
                note={lightNote}
                value={themes.light}
                options={lightChoices.length ? lightChoices : LIGHT_THEME_KEYS}
                disabled={isDisabled || !lightChoices.length}
                onChange={(light) => {
                    clearLightNote();
                    setLight(light);
                }}
            />
            <ThemeSelectCard
                id={`${id}_dark`}
                caption={
                    <FormattedMessage
                        id='admin.customization.themePair.dark'
                        defaultMessage='Dark'
                    />
                }
                note={darkNote}
                value={themes.dark}
                options={darkChoices.length ? darkChoices : DARK_THEME_KEYS}
                disabled={isDisabled || !darkChoices.length}
                onChange={(dark) => {
                    clearDarkNote();
                    setDark(dark);
                }}
            />
        </div>
    );
};

// DefaultThemeSetting edits ThemeSettings.DefaultTheme, which can be any allowed preset.
export const DefaultThemeSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const allowed = useAllowedThemes(config);
    const current = asKey(value as string | undefined, ALL_THEME_KEYS) ?? 'denim';
    const scheme = LIGHT_THEME_KEYS.includes(current) ? LIGHT_THEME_KEYS : DARK_THEME_KEYS;

    // When the current theme stops being allowed, prefer an allowed theme of the same scheme.
    const preferred = [...allowed.filter((key) => scheme.includes(key)), ...allowed.filter((key) => !scheme.includes(key))];
    const [note, clearNote] = useAllowedValue(current, preferred, [], (key) => onChange(id, key));

    return (
        <div className='ThemePairSetting ThemePairSetting--single'>
            <ThemeSelectCard
                id={id}
                note={note}
                value={current}
                options={allowed}
                disabled={disabled || setByEnv}
                onChange={(key) => {
                    clearNote();
                    onChange(id, key);
                }}
            />
        </div>
    );
};
