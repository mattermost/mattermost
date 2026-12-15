// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {useEffect, useState} from 'react';

import type {AdminConfig} from '@mattermost/types/config';

import type {ThemeKey} from 'mattermost-redux/selectors/entities/preferences';

export const LIGHT_THEME_KEYS: ThemeKey[] = ['denim', 'sapphire', 'quartz'];
export const DARK_THEME_KEYS: ThemeKey[] = ['indigo', 'onyx'];
export const ALL_THEME_KEYS: ThemeKey[] = [...LIGHT_THEME_KEYS, ...DARK_THEME_KEYS];

// allowedFromValue turns an Allowed Themes value into the presets it allows, in display order.
// An empty value allows every preset.
export function allowedFromValue(value: string[] | undefined): ThemeKey[] {
    // Older configurations may hold names joined by commas in one entry, as the server also accepts.
    const keys = (value ?? []).join(',').split(',').map((key) => key.trim().toLowerCase());
    const allowed = ALL_THEME_KEYS.filter((key) => keys.includes(key));
    return allowed.length ? allowed : ALL_THEME_KEYS;
}

// The System Console gives each setting only the saved configuration, so the theme pickers can't see
// unsaved changes to Allowed Themes. The Allowed Themes setting publishes its current value here, and
// the pickers follow it.
let current: ThemeKey[] | undefined;
const listeners = new Set<(allowed: ThemeKey[]) => void>();

export function publishAllowedThemes(allowed: ThemeKey[]) {
    current = allowed;
    listeners.forEach((listener) => listener(allowed));
}

export function useAllowedThemes(config: Partial<AdminConfig>): ThemeKey[] {
    const [allowed, setAllowed] = useState<ThemeKey[]>(() => current ?? allowedFromValue(config.ThemeSettings?.AllowedThemes));
    useEffect(() => {
        listeners.add(setAllowed);

        // The Allowed Themes setting is rendered first and publishes on mount, so this picks up its value.
        setAllowed(current ?? allowedFromValue(config.ThemeSettings?.AllowedThemes));
        return () => {
            listeners.delete(setAllowed);
        };
    }, []);
    return allowed;
}
