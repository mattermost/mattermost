// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useLayoutEffect, useMemo, useState} from 'react';
import {useDispatch, useSelector} from 'react-redux';

import {Preferences} from 'mattermost-redux/constants';
import {getIsSystemThemeEnabled, getTheme} from 'mattermost-redux/selectors/entities/preferences';

import {getSystemColorSchemeQuery, setSystemDarkMode} from 'actions/views/theme';

import {applyTheme, applyThemeStyles} from 'utils/utils';

import type {GlobalState} from 'types/store';

import {ThemeContext} from './theme_context';

export default function ThemeProvider({children}: {children: React.ReactNode}) {
    const dispatch = useDispatch();
    useLayoutEffect(() => {
        const query = getSystemColorSchemeQuery();
        const onChange = (event: MediaQueryListEvent) => dispatch(setSystemDarkMode(event.matches));

        if (query?.addEventListener) {
            query.addEventListener('change', onChange);
        } else {
            query?.addListener?.(onChange);
        }

        // Keep the snapshot current even in manual mode so enabling sync applies the right slot immediately.
        dispatch(setSystemDarkMode(query?.matches ?? false));
        return () => {
            if (query?.removeEventListener) {
                query.removeEventListener('change', onChange);
            } else {
                query?.removeListener?.(onChange);
            }
        };
    }, [dispatch]);

    // This keeps track of if we're in a themed part of the app. Realistically, it should only ever be 0 (unthemed) or
    // 1 (themed), but using a counter lets us handle cases where the start/stop functions are called multiple times or
    // in the wrong order.
    const [usingUserTheme, setUsingUserTheme] = useState(0);

    const themed = usingUserTheme > 0;
    const theme = useSelector((state: GlobalState) => (themed ? getTheme(state) : Preferences.THEMES.denim));
    const syncWithOS = useSelector(getIsSystemThemeEnabled);

    useLayoutEffect(() => {
        if (!themed && syncWithOS) {
            // Fixed-theme routes (and the first render before a route claims the user theme)
            // must not force Electron's nativeTheme out of system mode.
            applyThemeStyles(theme);
        } else {
            applyTheme(theme, syncWithOS);
        }
    }, [theme, themed, syncWithOS]);

    const context = useMemo(() => ({
        startUsingUserTheme: () => setUsingUserTheme((count) => count + 1),
        stopUsingUserTheme: () => setUsingUserTheme((count) => count - 1),
    }), []);

    return (
        <ThemeContext.Provider value={context}>
            {children}
        </ThemeContext.Provider>
    );
}
