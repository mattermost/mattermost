// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';

import {Combobox} from '@mattermost/compass-ui/components/combobox';
import type {ComboboxOption} from '@mattermost/compass-ui/components/combobox';
import {Select} from '@mattermost/compass-ui/components/select';
import type {SelectOption} from '@mattermost/compass-ui/components/select';
import type {AdminConfig} from '@mattermost/types/config';
import type {GlobalState} from '@mattermost/types/store';

import {Preferences} from 'mattermost-redux/constants';
import {getEnvironmentConfig} from 'mattermost-redux/selectors/entities/admin';
import type {Theme, ThemeKey} from 'mattermost-redux/selectors/entities/preferences';

import {ALL_THEME_KEYS, DARK_THEME_KEYS, LIGHT_THEME_KEYS, allowedFromValue, asThemeKey, clearThemeSettings, publishThemeSettings, useLiveThemeSettings} from './allowed_themes_store';

import './theme_pair_setting.scss';

export const DARK_THEME_SETTING_KEY = 'ThemeSettings.DefaultDarkTheme';

// The empty value of Default Light Theme and Default Dark Theme.
const AUTOMATIC = '';

// The Select treats an empty value as no selection and doesn't list it, so Automatic has its own value in
// the pickers, mapped to and from the empty setting.
const AUTOMATIC_OPTION = 'automatic';
const toOption = (value: string) => (value === AUTOMATIC ? AUTOMATIC_OPTION : value);
const fromOption = (value: string) => (value === AUTOMATIC_OPTION ? AUTOMATIC : value);

// The presets' brand names, which aren't translated.
const THEME_NAMES: Record<ThemeKey, string> = {
    denim: 'Denim',
    sapphire: 'Sapphire',
    quartz: 'Quartz',
    indigo: 'Indigo',
    onyx: 'Onyx',
};

const themeName = (key: ThemeKey) => THEME_NAMES[key];

// resolveAutomatic works out the theme users who sync get while a scheme's default is Automatic, as the
// webapp does: the Default Theme if it has that scheme, or else the fallback (Denim or Onyx), replaced by
// the first allowed theme of the scheme if it isn't allowed.
export function resolveAutomatic(defaultTheme: ThemeKey, allowed: ThemeKey[], schemeKeys: ThemeKey[], fallback: ThemeKey): ThemeKey {
    const key = schemeKeys.includes(defaultTheme) ? defaultTheme : fallback;
    const allowedOfScheme = allowed.filter((k) => schemeKeys.includes(k));
    return allowedOfScheme.length && !allowedOfScheme.includes(key) ? allowedOfScheme[0] : key;
}

// ThemeSwatch is a square preview of a theme (16px, or 24px when large): its sidebar, center channel text
// lines and button color.
const ThemeSwatch = ({theme, large}: {theme: Theme; large?: boolean}) => (
    <span
        className={'ThemeSwatch' + (large ? ' ThemeSwatch--large' : '')}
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
            <span style={{background: theme.buttonBg, width: '60%'}}/>
            <span style={{background: theme.centerChannelColor + '3d', width: '100%'}}/>
            <span style={{background: theme.centerChannelColor + '3d', width: '75%'}}/>
        </span>
    </span>
);

type PickerOption = {
    value: string;
    label: string;
    theme: ThemeKey;
};

const presetOption = (key: ThemeKey): PickerOption => ({value: key, label: themeName(key), theme: key});

type FieldProps = {
    id: string;
    caption?: React.ReactNode;
    note?: React.ReactNode;
    value: string;
    options: PickerOption[];
    disabled?: boolean;
    onChange: (value: string) => void;
};

// ThemeSelectField is a theme select with a swatch of the selected theme inside it, an optional label
// inside the field, and an optional note below.
const ThemeSelectField = ({id, caption, note, value, options, disabled, onChange}: FieldProps) => {
    const selectOptions: SelectOption[] = options.map((option) => ({
        value: option.value,
        label: option.label,
        leadingVisual: <ThemeSwatch theme={Preferences.THEMES[option.theme]}/>,
    }));
    const selected = options.find((option) => option.value === value) ?? options[0];

    return (
        <div className='ThemeSelectField'>
            <Select
                id={id}
                size='medium'
                label={caption}
                options={selectOptions}
                value={selected?.value}
                disabled={disabled}
                onChange={(next) => onChange(next as string)}
                leadingIcon={selected && (
                    <ThemeSwatch
                        theme={Preferences.THEMES[selected.theme]}
                        large={true}
                    />
                )}
            />
            {note && <p className='ThemeSelectField__note'>{note}</p>}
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

// AllowedThemesSetting edits ThemeSettings.AllowedThemes as chips, and publishes its value so the
// default theme pickers below only offer allowed themes, even before the page is saved.
export const AllowedThemesSetting = ({id, value, disabled, setByEnv, onChange}: SettingProps) => {
    const intl = useIntl();
    const [allowed, setAllowed] = useState<ThemeKey[]>(() => allowedFromValue(value as string[] | undefined));

    // Unsaved values must not carry over to the next visit to the page.
    useEffect(() => clearThemeSettings, []);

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
        publishThemeSettings({allowed: keys.length ? keys : ALL_THEME_KEYS});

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

// useAllowedValue keeps a picker's value among the allowed themes as the admin edits Allowed Themes.
// When the theme it holds stops being allowed, it switches to the first allowed choice and returns a note
// saying so. If that theme is allowed again before the admin picks another one, it switches back and the
// note goes away. It does nothing when the page loads, so opening the page never changes the configuration,
// and it leaves Automatic alone, which always resolves to an allowed theme.
function useAllowedValue(value: string, choices: ThemeKey[], onSwitch: (key: ThemeKey) => void) {
    const intl = useIntl();
    const [switchedFrom, setSwitchedFrom] = useState<ThemeKey>();
    const choicesKey = choices.join(',');
    const loadedChoices = useRef(choicesKey);
    useEffect(() => {
        if (choicesKey === loadedChoices.current) {
            return;
        }
        loadedChoices.current = '';

        if (switchedFrom && choices.includes(switchedFrom)) {
            setSwitchedFrom(undefined);
            onSwitch(switchedFrom);
            return;
        }
        const key = asThemeKey(value);
        if (!key || choices.includes(key) || !choices.length) {
            return;
        }
        setSwitchedFrom((previous) => previous ?? key);
        onSwitch(choices[0]);
    }, [choicesKey]);

    const current = asThemeKey(value);
    const note = switchedFrom && current && current !== switchedFrom ? intl.formatMessage(
        {id: 'admin.customization.themePair.switched', defaultMessage: '{previous} isn\'t allowed any more, so this is now {theme}.'},
        {previous: themeName(switchedFrom), theme: themeName(current)},
    ) : undefined;

    // Called when the admin picks a theme themselves, which ends the switch.
    const clear = () => setSwitchedFrom(undefined);
    return [note, clear] as const;
}

// SyncThemesSetting edits ThemeSettings.DefaultLightTheme (its own key) and ThemeSettings.DefaultDarkTheme.
// Each can be Automatic (empty), which follows the Default Theme, or a preset of its scheme.
export const SyncThemesSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const intl = useIntl();
    const {allowed, defaultTheme} = useLiveThemeSettings(config);
    const [themes, setThemes] = useState(() => ({
        light: asThemeKey(value as string | undefined, LIGHT_THEME_KEYS) ?? AUTOMATIC,
        dark: asThemeKey(config.ThemeSettings?.DefaultDarkTheme, DARK_THEME_KEYS) ?? AUTOMATIC,
    }));

    // The System Console passes setByEnv for this setting's own key, DefaultLightTheme, only.
    const darkSetByEnv = useSelector((state: GlobalState) => Boolean(getEnvironmentConfig(state)?.ThemeSettings?.DefaultDarkTheme));

    const lightChoices = allowed.filter((key) => LIGHT_THEME_KEYS.includes(key));
    const darkChoices = allowed.filter((key) => DARK_THEME_KEYS.includes(key));

    const setLight = (light: string) => {
        setThemes((prev) => ({...prev, light}));
        onChange(id, light);
    };
    const setDark = (dark: string) => {
        setThemes((prev) => ({...prev, dark}));
        onChange(DARK_THEME_SETTING_KEY, dark);
    };

    const [lightNote, clearLightNote] = useAllowedValue(themes.light, lightChoices, setLight);
    const [darkNote, clearDarkNote] = useAllowedValue(themes.dark, darkChoices, setDark);

    const automaticOption = (theme: ThemeKey): PickerOption => ({
        value: AUTOMATIC_OPTION,
        label: intl.formatMessage({id: 'admin.customization.themePair.automatic', defaultMessage: 'Automatic ({theme})'}, {theme: themeName(theme)}),
        theme,
    });
    const options = (choices: ThemeKey[], schemeKeys: ThemeKey[], fallback: ThemeKey, selected: string) => {
        const keys = choices.length ? choices : schemeKeys;

        // A saved theme that isn't allowed stays selectable, so the picker shows what is saved.
        const saved = asThemeKey(selected, schemeKeys);
        const shown = saved && !keys.includes(saved) ? [...keys, saved] : keys;
        return [automaticOption(resolveAutomatic(defaultTheme, allowed, schemeKeys, fallback)), ...shown.map(presetOption)];
    };

    return (
        <div className='ThemePairSetting'>
            <ThemeSelectField
                id={`${id}_light`}
                caption={
                    <FormattedMessage
                        id='admin.customization.themePair.light'
                        defaultMessage='Light'
                    />
                }
                note={lightNote}
                value={toOption(themes.light)}
                options={options(lightChoices, LIGHT_THEME_KEYS, 'denim', themes.light)}
                disabled={disabled || setByEnv || !lightChoices.length}
                onChange={(light) => {
                    clearLightNote();
                    setLight(fromOption(light));
                }}
            />
            <ThemeSelectField
                id={`${id}_dark`}
                caption={
                    <FormattedMessage
                        id='admin.customization.themePair.dark'
                        defaultMessage='Dark'
                    />
                }
                note={darkNote}
                value={toOption(themes.dark)}
                options={options(darkChoices, DARK_THEME_KEYS, 'onyx', themes.dark)}
                disabled={disabled || darkSetByEnv || !darkChoices.length}
                onChange={(dark) => {
                    clearDarkNote();
                    setDark(fromOption(dark));
                }}
            />
        </div>
    );
};

// DefaultThemeSetting edits ThemeSettings.DefaultTheme, which can be any allowed preset.
export const DefaultThemeSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const {allowed} = useLiveThemeSettings(config);
    const current = asThemeKey(value as string | undefined) ?? 'denim';
    const scheme = LIGHT_THEME_KEYS.includes(current) ? LIGHT_THEME_KEYS : DARK_THEME_KEYS;

    const setTheme = (key: ThemeKey) => {
        publishThemeSettings({defaultTheme: key});
        onChange(id, key);
    };

    // When the current theme stops being allowed, prefer an allowed theme of the same scheme.
    const preferred = [...allowed.filter((key) => scheme.includes(key)), ...allowed.filter((key) => !scheme.includes(key))];
    const [note, clearNote] = useAllowedValue(current, preferred, setTheme);

    // A saved theme that isn't allowed stays selectable, so the picker shows what is saved.
    const shown = allowed.includes(current) ? allowed : [...allowed, current];

    return (
        <div className='ThemePairSetting'>
            <ThemeSelectField
                id={id}
                note={note}
                value={current}
                options={shown.map(presetOption)}
                disabled={disabled || setByEnv}
                onChange={(key) => {
                    clearNote();
                    setTheme(key as ThemeKey);
                }}
            />

            {/* Keeps this select the width of the Light select above it. */}
            <span className='ThemePairSetting__spacer'/>
        </div>
    );
};
