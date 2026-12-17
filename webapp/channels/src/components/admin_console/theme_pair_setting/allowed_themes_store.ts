// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import {getPresetKey, parseConfiguredTheme, resolveConfiguredTheme} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme, ThemeKey} from 'mattermost-redux/selectors/entities/preferences';

export const LIGHT_THEME_KEYS: ThemeKey[] = ['denim', 'sapphire', 'quartz'];
export const DARK_THEME_KEYS: ThemeKey[] = ['indigo', 'onyx'];
export const ALL_THEME_KEYS: ThemeKey[] = [...LIGHT_THEME_KEYS, ...DARK_THEME_KEYS];

// asThemeKey returns the preset a theme setting names, if it is one of the given keys.
export function asThemeKey(value: string | undefined, keys: ThemeKey[] = ALL_THEME_KEYS): ThemeKey | undefined {
    const theme = parseConfiguredTheme(value);
    const key = theme && getPresetKey(theme);
    return key && keys.includes(key) ? key : undefined;
}

// allowedFromValue turns an Allowed Themes value into the presets it allows, in display order.
// An empty value allows every preset.
export function allowedFromValue(value: string[] | undefined): ThemeKey[] {
    // Older configurations may hold names joined by commas in one entry, as the server also accepts.
    const keys = (value ?? []).join(',').split(',').map((key) => key.trim().toLowerCase());
    const allowed = ALL_THEME_KEYS.filter((key) => keys.includes(key));
    return allowed.length ? allowed : ALL_THEME_KEYS;
}

export type LiveThemeSettings = {
    allowed: ThemeKey[];
    defaultTheme: Theme;
};

function fromConfig(config: Partial<AdminConfig>): LiveThemeSettings {
    return {
        allowed: allowedFromValue(config.ThemeSettings?.AllowedThemes),
        defaultTheme: resolveConfiguredTheme(config.ThemeSettings?.DefaultTheme),
    };
}

// The System Console gives each setting only the saved configuration, so the theme pickers can't see
// unsaved changes to Allowed Themes or Default Theme. Those settings publish their current values here,
// and the pickers follow them. The Allowed Themes setting clears the store when the page closes, so
// unsaved values don't outlive the page.
let current: Partial<LiveThemeSettings> = {};
const listeners = new Set<() => void>();

export function publishThemeSettings(values: Partial<LiveThemeSettings>) {
    current = {...current, ...values};
    listeners.forEach((listener) => listener());
}

export function clearThemeSettings() {
    current = {};
}

export function useLiveThemeSettings(config: Partial<AdminConfig>): LiveThemeSettings {
    const read = () => ({...fromConfig(config), ...current});
    const [values, setValues] = useState<LiveThemeSettings>(read);
    useEffect(() => {
        const listener = () => setValues(read());
        listeners.add(listener);
        listener();
        return () => {
            listeners.delete(listener);
        };
    }, [config]);
    return values;
}
