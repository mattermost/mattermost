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
import {getPresetKey, getThemeScheme, parseConfiguredTheme, resolveConfiguredTheme} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme, ThemeKey, ThemeScheme} from 'mattermost-redux/selectors/entities/preferences';

import CustomThemeChooser from 'components/user_settings/display/user_settings_theme/custom_theme_chooser/custom_theme_chooser';

import {ALL_THEME_KEYS, DARK_THEME_KEYS, LIGHT_THEME_KEYS, allowedFromValue, asThemeKey, clearThemeSettings, publishThemeSettings, useLiveThemeSettings} from './allowed_themes_store';

import './theme_pair_setting.scss';

export const DARK_THEME_SETTING_KEY = 'ThemeSettings.DefaultDarkTheme';

// The empty value of Default Light Theme and Default Dark Theme.
const AUTOMATIC = '';

// The Select treats an empty value as no selection and doesn't list it, so Automatic has its own value in
// the pickers, mapped to and from the empty setting.
const AUTOMATIC_OPTION = 'automatic';

// A custom theme is saved as JSON, in the format of a theme preference, and has one option in the pickers.
const CUSTOM_OPTION = 'custom';

// customThemeFrom returns the custom theme a setting holds, or undefined for a preset or any other value.
export function customThemeFrom(value: string | undefined): Theme | undefined {
    const theme = parseConfiguredTheme(value);
    return theme && !getPresetKey(theme) ? theme : undefined;
}

const serializeCustomTheme = (theme: Theme) => JSON.stringify({...theme, type: 'custom'});

const toOption = (value: string) => {
    if (value === AUTOMATIC) {
        return AUTOMATIC_OPTION;
    }
    return customThemeFrom(value) ? CUSTOM_OPTION : value;
};

// The presets' brand names, which aren't translated.
const THEME_NAMES: Record<ThemeKey, string> = {
    denim: 'Denim',
    sapphire: 'Sapphire',
    quartz: 'Quartz',
    indigo: 'Indigo',
    onyx: 'Onyx',
};

const themeName = (key: ThemeKey) => THEME_NAMES[key];

const SCHEME_KEYS: Record<ThemeScheme, ThemeKey[]> = {light: LIGHT_THEME_KEYS, dark: DARK_THEME_KEYS};
const SCHEME_FALLBACK: Record<ThemeScheme, ThemeKey> = {light: 'denim', dark: 'onyx'};

// resolveAutomatic works out the theme users who sync get while a scheme's default is Automatic, as the
// webapp does: the Default Theme if it has that scheme, or else Denim (light) or Onyx (dark). A preset is
// replaced by the first allowed theme of the scheme if it isn't allowed. A custom Default Theme is always
// allowed.
export function resolveAutomatic(defaultTheme: Theme, allowed: ThemeKey[], scheme: ThemeScheme): Theme {
    const defaultKey = getPresetKey(defaultTheme);
    if (!defaultKey && getThemeScheme(defaultTheme) === scheme) {
        return defaultTheme;
    }
    const schemeKeys = SCHEME_KEYS[scheme];
    const key = defaultKey && schemeKeys.includes(defaultKey) ? defaultKey : SCHEME_FALLBACK[scheme];
    const allowedOfScheme = allowed.filter((k) => schemeKeys.includes(k));
    return Preferences.THEMES[allowedOfScheme.length && !allowedOfScheme.includes(key) ? allowedOfScheme[0] : key];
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
    theme: Theme;
};

const presetOption = (key: ThemeKey): PickerOption => ({value: key, label: themeName(key), theme: Preferences.THEMES[key]});

function useThemeOptions() {
    const intl = useIntl();
    const customLabel = intl.formatMessage({
        id: 'admin.customization.themePair.custom',
        defaultMessage: 'Custom',
        description: 'Option in the default theme pickers in System Console > Site Configuration > Customization that opens a custom theme editor. Also stands in for a theme name in "Automatic ({theme})" when the Default Theme is custom.',
    });
    return {
        themeLabel: (theme: Theme) => {
            const key = getPresetKey(theme);
            return key ? themeName(key) : customLabel;
        },
        customOption: (theme: Theme): PickerOption => ({value: CUSTOM_OPTION, label: customLabel, theme}),
    };
}

type FieldProps = {
    id: string;
    caption?: React.ReactNode;
    note?: React.ReactNode;
    noteIsError?: boolean;
    value: string;
    options: PickerOption[];
    disabled?: boolean;
    onChange: (value: string) => void;
};

// ThemeSelectField is a theme select with a swatch of the selected theme inside it, an optional label
// inside the field, and an optional note below.
const ThemeSelectField = ({id, caption, note, noteIsError, value, options, disabled, onChange}: FieldProps) => {
    const selectOptions: SelectOption[] = options.map((option) => ({
        value: option.value,
        label: option.label,
        leadingVisual: <ThemeSwatch theme={option.theme}/>,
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
                        theme={selected.theme}
                        large={true}
                    />
                )}
            />
            {note && (
                <p
                    className={'ThemeSelectField__note' + (noteIsError ? ' ThemeSelectField__note--error' : '')}
                    role={noteIsError ? 'alert' : undefined}
                >
                    {note}
                </p>
            )}
        </div>
    );
};

type EditorProps = {
    id: string;
    heading?: React.ReactNode;
    theme: Theme;
    onChange: (theme: Theme) => void;
};

// CustomThemeEditor is the colour pickers and paste box of the user's custom theme page, for a custom default.
const CustomThemeEditor = ({id, heading, theme, onChange}: EditorProps) => (
    <div
        className='CustomThemeEditor'
        role='group'
        aria-labelledby={heading ? `${id}-heading` : undefined}
    >
        {heading && (
            <p
                id={`${id}-heading`}
                className='CustomThemeEditor__heading'
            >
                {heading}
            </p>
        )}
        <CustomThemeChooser
            idPrefix={`${id}-`}
            theme={theme}
            updateTheme={onChange}
        />
    </div>
);

// useCustomTheme remembers the last custom theme of a picker, so it comes back when the admin picks Custom again.
function useCustomTheme(value: string | undefined) {
    const [custom, setCustom] = useState(() => customThemeFrom(value));

    // Starts from the colours of the theme shown when the admin first picks Custom.
    const pick = (shown: Theme): Theme => custom ?? {...shown, type: 'custom'};
    return [setCustom, pick] as const;
}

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
// and it leaves Automatic alone, which always resolves to an allowed theme, and a custom theme, which is
// always allowed.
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
// Each can be Automatic (empty), which follows the Default Theme, a preset of its scheme, or a custom theme
// of its scheme.
export const SyncThemesSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const intl = useIntl();
    const {themeLabel, customOption} = useThemeOptions();
    const {allowed, defaultTheme} = useLiveThemeSettings(config);
    const [themes, setThemes] = useState(() => ({
        light: schemeValue(value as string | undefined, LIGHT_THEME_KEYS),
        dark: schemeValue(config.ThemeSettings?.DefaultDarkTheme, DARK_THEME_KEYS),
    }));
    const [setLightCustom, pickLightCustom] = useCustomTheme(themes.light);
    const [setDarkCustom, pickDarkCustom] = useCustomTheme(themes.dark);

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

    const shownTheme = (selected: string, scheme: ThemeScheme) => parseConfiguredTheme(selected) ?? resolveAutomatic(defaultTheme, allowed, scheme);

    const options = (choices: ThemeKey[], scheme: ThemeScheme, selected: string, pickCustom: (shown: Theme) => Theme) => {
        const schemeKeys = SCHEME_KEYS[scheme];
        const keys = choices.length ? choices : schemeKeys;

        // A saved theme that isn't allowed stays selectable, so the picker shows what is saved.
        const saved = asThemeKey(selected, schemeKeys);
        const shown = saved && !keys.includes(saved) ? [...keys, saved] : keys;
        const automatic = resolveAutomatic(defaultTheme, allowed, scheme);
        return [
            {
                value: AUTOMATIC_OPTION,
                label: intl.formatMessage({id: 'admin.customization.themePair.automatic', defaultMessage: 'Automatic ({theme})'}, {theme: themeLabel(automatic)}),
                theme: automatic,
            },
            ...shown.map(presetOption),
            customOption(pickCustom(shownTheme(selected, scheme))),
        ];
    };

    const pickTheme = (picked: string, scheme: ThemeScheme, selected: string, pickCustom: (shown: Theme) => Theme, setCustom: (theme: Theme) => void) => {
        if (picked === AUTOMATIC_OPTION) {
            return AUTOMATIC;
        }
        if (picked === CUSTOM_OPTION) {
            const custom = pickCustom(shownTheme(selected, scheme));
            setCustom(custom);
            return serializeCustomTheme(custom);
        }
        return picked;
    };

    const schemeNote = (selected: string, scheme: ThemeScheme) => {
        const custom = customThemeFrom(selected);
        if (!custom || getThemeScheme(custom) === scheme) {
            return undefined;
        }
        return intl.formatMessage({
            id: 'admin.customization.themePair.wrongScheme',
            defaultMessage: '{scheme, select, dark {This theme is light. Choose a darker Center Channel BG.} other {This theme is dark. Choose a lighter Center Channel BG.}}',
            description: 'Error under the Light or Dark default theme picker in the System Console when the custom theme has the other scheme. Scheme is dark for the Dark picker. Center Channel BG names the colour setting in the custom theme editor.',
        }, {scheme});
    };

    const lightCustomTheme = customThemeFrom(themes.light);
    const darkCustomTheme = customThemeFrom(themes.dark);
    const lightSchemeNote = schemeNote(themes.light, 'light');
    const darkSchemeNote = schemeNote(themes.dark, 'dark');
    const lightDisabled = disabled || setByEnv || !lightChoices.length;
    const darkDisabled = disabled || darkSetByEnv || !darkChoices.length;

    return (
        <div className='DefaultThemeSetting'>
            <div className='ThemePairSetting'>
                <ThemeSelectField
                    id={`${id}_light`}
                    caption={
                        <FormattedMessage
                            id='admin.customization.themePair.light'
                            defaultMessage='Light'
                        />
                    }
                    note={lightSchemeNote ?? lightNote}
                    noteIsError={Boolean(lightSchemeNote)}
                    value={toOption(themes.light)}
                    options={options(lightChoices, 'light', themes.light, pickLightCustom)}
                    disabled={lightDisabled}
                    onChange={(light) => {
                        clearLightNote();
                        setLight(pickTheme(light, 'light', themes.light, pickLightCustom, setLightCustom));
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
                    note={darkSchemeNote ?? darkNote}
                    noteIsError={Boolean(darkSchemeNote)}
                    value={toOption(themes.dark)}
                    options={options(darkChoices, 'dark', themes.dark, pickDarkCustom)}
                    disabled={darkDisabled}
                    onChange={(dark) => {
                        clearDarkNote();
                        setDark(pickTheme(dark, 'dark', themes.dark, pickDarkCustom, setDarkCustom));
                    }}
                />
            </div>
            {lightCustomTheme && !lightDisabled && (
                <CustomThemeEditor
                    id={`${id}_light_custom`}
                    heading={
                        <FormattedMessage
                            id='admin.customization.themePair.customLight'
                            defaultMessage='Custom light theme'
                            description='Heading above the colour editor for a custom Light default theme in System Console > Site Configuration > Customization.'
                        />
                    }
                    theme={lightCustomTheme}
                    onChange={(theme) => {
                        setLightCustom(theme);
                        setLight(serializeCustomTheme(theme));
                    }}
                />
            )}
            {darkCustomTheme && !darkDisabled && (
                <CustomThemeEditor
                    id={`${id}_dark_custom`}
                    heading={
                        <FormattedMessage
                            id='admin.customization.themePair.customDark'
                            defaultMessage='Custom dark theme'
                            description='Heading above the colour editor for a custom Dark default theme in System Console > Site Configuration > Customization.'
                        />
                    }
                    theme={darkCustomTheme}
                    onChange={(theme) => {
                        setDarkCustom(theme);
                        setDark(serializeCustomTheme(theme));
                    }}
                />
            )}
        </div>
    );
};

// schemeValue is the picker value of a Default Light Theme or Default Dark Theme: a preset of the scheme,
// a custom theme, or else Automatic.
function schemeValue(value: string | undefined, schemeKeys: ThemeKey[]): string {
    return asThemeKey(value, schemeKeys) ?? (customThemeFrom(value) ? value!.trim() : AUTOMATIC);
}

// DefaultThemeSetting edits ThemeSettings.DefaultTheme, which can be any allowed preset or a custom theme.
export const DefaultThemeSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const {customOption} = useThemeOptions();
    const {allowed} = useLiveThemeSettings(config);
    const saved = value as string | undefined;
    const [setCustom, pickCustom] = useCustomTheme(saved);
    const customTheme = customThemeFrom(saved);
    const current = asThemeKey(saved) ?? (customTheme ? undefined : 'denim');
    const currentTheme = customTheme ?? Preferences.THEMES[current!];
    const schemeKeys = SCHEME_KEYS[getThemeScheme(currentTheme)];

    const setValue = (next: string) => {
        publishThemeSettings({defaultTheme: resolveConfiguredTheme(next)});
        onChange(id, next);
    };
    const setCustomTheme = (theme: Theme) => {
        setCustom(theme);
        setValue(serializeCustomTheme(theme));
    };

    // When the current theme stops being allowed, prefer an allowed theme of the same scheme. A custom theme
    // is always allowed. An unset or unknown Default Theme ("default" on a new server) is Denim, so it switches too.
    const preferred = [...allowed.filter((key) => schemeKeys.includes(key)), ...allowed.filter((key) => !schemeKeys.includes(key))];
    const [note, clearNote] = useAllowedValue(current ?? saved ?? '', preferred, setValue);

    // A saved theme that isn't allowed stays selectable, so the picker shows what is saved.
    const shown = !current || allowed.includes(current) ? allowed : [...allowed, current];
    const options = [
        ...shown.map(presetOption),
        customOption(pickCustom(currentTheme)),
    ];

    return (
        <div className='DefaultThemeSetting'>
            <div className='ThemePairSetting'>
                <ThemeSelectField
                    id={id}
                    note={note}
                    value={current ?? CUSTOM_OPTION}
                    options={options}
                    disabled={disabled || setByEnv}
                    onChange={(picked) => {
                        clearNote();
                        if (picked === CUSTOM_OPTION) {
                            setCustomTheme(pickCustom(currentTheme));
                        } else {
                            setValue(picked);
                        }
                    }}
                />

                {/* Keeps this select the width of the Light select above it. */}
                <span className='ThemePairSetting__spacer'/>
            </div>
            {customTheme && !disabled && !setByEnv && (
                <CustomThemeEditor
                    id={`${id}_custom`}
                    theme={customTheme}
                    onChange={setCustomTheme}
                />
            )}
        </div>
    );
};
