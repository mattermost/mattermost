// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useMemo, useRef, useState} from 'react';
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
import {getPresetKey, getSyncedDefaultTheme, getThemeScheme, parseConfiguredTheme, resolveConfiguredTheme} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme, ThemeKey, ThemeScheme} from 'mattermost-redux/selectors/entities/preferences';

import CustomThemeChooser from 'components/user_settings/display/user_settings_theme/custom_theme_chooser/custom_theme_chooser';

import {ALL_THEME_KEYS, DARK_THEME_KEYS, LIGHT_THEME_KEYS, allowedFromValue, clearThemeSettings, publishThemeSettings, useLiveThemeSettings} from './allowed_themes_store';
import type {LiveThemeSettings} from './allowed_themes_store';

import './theme_pair_setting.scss';

export const DARK_THEME_SETTING_KEY = 'ThemeSettings.DefaultDarkTheme';

// The empty value of Default Light Theme and Default Dark Theme.
const AUTOMATIC = '';

// The Select treats an empty value as no selection and doesn't list it, so Automatic has its own value in
// the pickers, mapped to and from the empty setting.
const AUTOMATIC_OPTION = 'automatic';

// A custom theme is saved as JSON, in the format of a theme preference, and has one option in the pickers.
const CUSTOM_OPTION = 'custom';

const serializeCustomTheme = (theme: Theme) => JSON.stringify({...theme, type: 'custom'});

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
export const AllowedThemesSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const intl = useIntl();
    const live = useLiveThemeSettings(config);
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

    // missingScheme returns the preset users who sync get for a scheme with no allowed preset, which then has
    // the other scheme. A custom Light or Dark default covers its scheme, so there is nothing to warn about.
    const missingScheme = (scheme: ThemeScheme) => {
        if (!allowed.length || allowed.some((key) => SCHEME_KEYS[scheme].includes(key))) {
            return undefined;
        }
        const configured = scheme === 'light' ? live.lightTheme : live.darkTheme;
        return getPresetKey(getSyncedDefaultTheme(configured, live.defaultTheme, scheme, allowed));
    };
    const noLight = missingScheme('light');
    const noDark = missingScheme('dark');
    let message;
    if (noLight) {
        message = intl.formatMessage({
            id: 'admin.customization.allowedThemes.noLight',
            defaultMessage: 'Add a light theme or a custom Light default. Users who sync with their OS get {theme} in light mode until you do.',
            description: "Warning under the 'Allowed themes' field in System Console > Site Configuration > Customization when no light theme is allowed. Light names the Light picker under 'Default themes when syncing'. {theme} is the name of the dark theme users get instead, a brand name that stays in English.",
        }, {theme: themeName(noLight)});
    } else if (noDark) {
        message = intl.formatMessage({
            id: 'admin.customization.allowedThemes.noDark',
            defaultMessage: 'Add a dark theme or a custom Dark default. Users who sync with their OS get {theme} in dark mode until you do.',
            description: "Warning under the 'Allowed themes' field in System Console > Site Configuration > Customization when no dark theme is allowed. Dark names the Dark picker under 'Default themes when syncing'. {theme} is the name of the light theme users get instead, a brand name that stays in English.",
        }, {theme: themeName(noDark)});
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
function useAllowedValue(current: ThemeKey | undefined, choices: ThemeKey[], onSwitch: (key: ThemeKey) => void) {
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
        if (!current || choices.includes(current) || !choices.length) {
            return;
        }
        setSwitchedFrom((previous) => previous ?? current);
        onSwitch(choices[0]);
    }, [choicesKey]);

    const note = switchedFrom && current && current !== switchedFrom ? intl.formatMessage(
        {id: 'admin.customization.themePair.switched', defaultMessage: '{previous} isn\'t allowed any more, so this is now {theme}.'},
        {previous: themeName(switchedFrom), theme: themeName(current)},
    ) : undefined;

    // Called when the admin picks a theme themselves, which ends the switch.
    const clear = () => setSwitchedFrom(undefined);
    return [note, clear] as const;
}

// useSchemePicker holds one picker of SyncThemesSetting, for Default Light Theme or Default Dark Theme: Automatic
// (empty), which follows the Default Theme, a preset of its scheme, or a custom theme of its scheme. It returns
// the props of its select and, while it holds a custom theme, of the colour editor.
function useSchemePicker(id: string, scheme: ThemeScheme, saved: string | undefined, live: LiveThemeSettings, disabled: boolean, onSave: (value: string) => void) {
    const intl = useIntl();
    const {themeLabel, customOption} = useThemeOptions();
    const schemeKeys = SCHEME_KEYS[scheme];
    const [value, setValue] = useState(() => schemeValue(saved, schemeKeys));
    const theme = useMemo(() => parseConfiguredTheme(value), [value]);
    const key = theme && getPresetKey(theme);
    const custom = key ? undefined : theme;

    // The last custom theme comes back when the admin picks Custom again. The first starts from the colours shown,
    // or from Denim or Onyx when those have the other scheme, as Automatic can when no preset of the scheme is allowed.
    const [lastCustom, setLastCustom] = useState(custom);
    const automatic = getSyncedDefaultTheme(undefined, live.defaultTheme, scheme, live.allowed);
    const shownTheme = theme ?? automatic;
    const seed = getThemeScheme(shownTheme) === scheme ? shownTheme : resolveConfiguredTheme(undefined, scheme);
    const nextCustom = lastCustom ?? {...seed, type: 'custom'};

    const choices = live.allowed.filter((k) => schemeKeys.includes(k));
    const save = (next: string) => {
        setValue(next);
        publishThemeSettings(scheme === 'light' ? {lightTheme: next} : {darkTheme: next});
        onSave(next);
    };
    const saveCustom = (next: Theme) => {
        setLastCustom(next);
        save(serializeCustomTheme(next));
    };
    const [allowedNote, clearNote] = useAllowedValue(key, choices, save);

    const schemeNote = custom && getThemeScheme(custom) !== scheme ? intl.formatMessage({
        id: 'admin.customization.themePair.wrongScheme',
        defaultMessage: '{scheme, select, dark {This theme is light. Choose a darker Center Channel BG.} other {This theme is dark. Choose a lighter Center Channel BG.}}',
        description: 'Error under the Light or Dark default theme picker in the System Console when the custom theme has the other scheme. Scheme is dark for the Dark picker. Center Channel BG names the colour setting in the custom theme editor.',
    }, {scheme}) : undefined;

    // A saved theme that isn't allowed stays selectable, so the picker shows what is saved. With no allowed
    // preset of the scheme, Automatic and Custom are still choices, since a custom default is always allowed.
    const shown = key && !choices.includes(key) ? [...choices, key] : choices;
    const options: PickerOption[] = [
        {
            value: AUTOMATIC_OPTION,
            label: intl.formatMessage({id: 'admin.customization.themePair.automatic', defaultMessage: 'Automatic ({theme})'}, {theme: themeLabel(automatic)}),
            theme: automatic,
        },
        ...shown.map(presetOption),
        customOption(nextCustom),
    ];

    let option = value;
    if (value === AUTOMATIC) {
        option = AUTOMATIC_OPTION;
    } else if (custom) {
        option = CUSTOM_OPTION;
    }

    const field = {
        id: `${id}_${scheme}`,
        note: schemeNote ?? allowedNote,
        noteIsError: Boolean(schemeNote),
        value: option,
        options,
        disabled,
        onChange: (picked: string) => {
            clearNote();
            if (picked === AUTOMATIC_OPTION) {
                save(AUTOMATIC);
            } else if (picked === CUSTOM_OPTION) {
                saveCustom(nextCustom);
            } else {
                save(picked);
            }
        },
    };
    const editor = custom && !disabled ? {id: `${id}_${scheme}_custom`, theme: custom, onChange: saveCustom} : undefined;
    return {field, editor};
}

// SyncThemesSetting edits ThemeSettings.DefaultLightTheme (its own key) and ThemeSettings.DefaultDarkTheme.
export const SyncThemesSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const live = useLiveThemeSettings(config);

    // The System Console passes setByEnv for this setting's own key, DefaultLightTheme, only.
    const darkSetByEnv = useSelector((state: GlobalState) => Boolean(getEnvironmentConfig(state)?.ThemeSettings?.DefaultDarkTheme));

    const light = useSchemePicker(id, 'light', value as string | undefined, live, Boolean(disabled || setByEnv), (next) => onChange(id, next));
    const dark = useSchemePicker(id, 'dark', config.ThemeSettings?.DefaultDarkTheme, live, Boolean(disabled || darkSetByEnv), (next) => onChange(DARK_THEME_SETTING_KEY, next));

    return (
        <div className='DefaultThemeSetting'>
            <div className='ThemePairSetting'>
                <ThemeSelectField
                    {...light.field}
                    caption={
                        <FormattedMessage
                            id='admin.customization.themePair.light'
                            defaultMessage='Light'
                        />
                    }
                />
                <ThemeSelectField
                    {...dark.field}
                    caption={
                        <FormattedMessage
                            id='admin.customization.themePair.dark'
                            defaultMessage='Dark'
                        />
                    }
                />
            </div>
            {light.editor && (
                <CustomThemeEditor
                    {...light.editor}
                    heading={
                        <FormattedMessage
                            id='admin.customization.themePair.customLight'
                            defaultMessage='Custom light theme'
                            description='Heading above the colour editor for a custom Light default theme in System Console > Site Configuration > Customization.'
                        />
                    }
                />
            )}
            {dark.editor && (
                <CustomThemeEditor
                    {...dark.editor}
                    heading={
                        <FormattedMessage
                            id='admin.customization.themePair.customDark'
                            defaultMessage='Custom dark theme'
                            description='Heading above the colour editor for a custom Dark default theme in System Console > Site Configuration > Customization.'
                        />
                    }
                />
            )}
        </div>
    );
};

// schemeValue is the picker value of a Default Light Theme or Default Dark Theme: a preset of the scheme,
// a custom theme, or else Automatic.
function schemeValue(value: string | undefined, schemeKeys: ThemeKey[]): string {
    const theme = parseConfiguredTheme(value);
    const key = theme && getPresetKey(theme);
    if (key) {
        return schemeKeys.includes(key) ? key : AUTOMATIC;
    }
    return theme ? value!.trim() : AUTOMATIC;
}

// DefaultThemeSetting edits ThemeSettings.DefaultTheme, which can be any allowed preset or a custom theme.
export const DefaultThemeSetting = ({id, value, disabled, setByEnv, config, onChange}: SettingProps) => {
    const {customOption} = useThemeOptions();
    const {allowed} = useLiveThemeSettings(config);
    const saved = value as string | undefined;

    // An unset or unknown Default Theme ("default" on a new server) is Denim.
    const currentTheme = useMemo(() => resolveConfiguredTheme(saved), [saved]);
    const current = getPresetKey(currentTheme);
    const customTheme = current ? undefined : currentTheme;
    const schemeKeys = SCHEME_KEYS[getThemeScheme(currentTheme)];

    // The last custom theme comes back when the admin picks Custom again. The first starts from the colours shown.
    const [lastCustom, setLastCustom] = useState(customTheme);
    const nextCustom = lastCustom ?? {...currentTheme, type: 'custom'};

    const setValue = (next: string) => {
        publishThemeSettings({defaultTheme: resolveConfiguredTheme(next)});
        onChange(id, next);
    };
    const setCustomTheme = (theme: Theme) => {
        setLastCustom(theme);
        setValue(serializeCustomTheme(theme));
    };

    // When the current theme stops being allowed, prefer an allowed theme of the same scheme. A custom theme
    // is always allowed.
    const preferred = [...allowed.filter((key) => schemeKeys.includes(key)), ...allowed.filter((key) => !schemeKeys.includes(key))];
    const [note, clearNote] = useAllowedValue(current, preferred, setValue);

    // A saved theme that isn't allowed stays selectable, so the picker shows what is saved.
    const shown = !current || allowed.includes(current) ? allowed : [...allowed, current];
    const options = [
        ...shown.map(presetOption),
        customOption(nextCustom),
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
                            setCustomTheme(nextCustom);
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
