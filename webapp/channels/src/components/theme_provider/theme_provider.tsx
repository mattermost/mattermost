// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useLayoutEffect, useMemo, useState} from 'react';
import {shallowEqual, useDispatch, useSelector} from 'react-redux';

import {Preferences} from 'mattermost-redux/constants';
import {getGlobalUserTheme, getIsSystemThemeEnabled, getTheme} from 'mattermost-redux/selectors/entities/preferences';

import {getSystemColorSchemeQuery, setSystemDarkMode} from 'actions/views/theme';

import {applyThemeStyles, updateDesktopTheme} from 'utils/utils';

import {ThemeContext} from './theme_context';

export default function ThemeProvider({children}: {children: React.ReactNode}) {
    const dispatch = useDispatch();
    const [ready, setReady] = useState(false);
    useLayoutEffect(() => {
        const query = getSystemColorSchemeQuery();
        const onChange = (event: MediaQueryListEvent) => dispatch(setSystemDarkMode(event.matches));

        query?.addEventListener('change', onChange);

        // Keep the snapshot current even in manual mode so enabling sync applies the right slot immediately.
        dispatch(setSystemDarkMode(query?.matches ?? false));

        // Child routes register their theme in layout effects, too. Wait for those updates and the
        // snapshot before applying or publishing anything; a transient Denim can change Electron's appearance.
        setReady(true);
        return () => query?.removeEventListener('change', onChange);
    }, [dispatch]);

    // This keeps track of if we're in a themed part of the app. Realistically, it should only ever be 0 (unthemed) or
    // 1 (themed), but using a counter lets us handle cases where the start/stop functions are called multiple times or
    // in the wrong order.
    const [usingUserTheme, setUsingUserTheme] = useState(0);

    // The same for pages outside any team, which use the user's global theme instead of the current team's.
    const [usingGlobalTheme, setUsingGlobalTheme] = useState(0);

    // The light and manual selectors can resolve the same custom palette to separate objects.
    const accountTheme = useSelector(getTheme, shallowEqual);
    const globalTheme = useSelector(getGlobalUserTheme, shallowEqual);
    const syncWithOS = useSelector(getIsSystemThemeEnabled);
    let pageTheme = Preferences.THEMES.denim;
    if (usingUserTheme > 0) {
        pageTheme = accountTheme;
    } else if (usingGlobalTheme > 0) {
        pageTheme = globalTheme;
    }
    const desktopTheme = syncWithOS ? accountTheme : pageTheme;

    useLayoutEffect(() => {
        if (ready) {
            applyThemeStyles(pageTheme);
        }
    }, [pageTheme, ready]);
    useLayoutEffect(() => {
        if (ready) {
            updateDesktopTheme(desktopTheme, syncWithOS);
        }
    }, [desktopTheme, syncWithOS, ready]);

    const context = useMemo(() => ({
        startUsingUserTheme: () => setUsingUserTheme((count) => count + 1),
        stopUsingUserTheme: () => setUsingUserTheme((count) => count - 1),
        startUsingGlobalTheme: () => setUsingGlobalTheme((count) => count + 1),
        stopUsingGlobalTheme: () => setUsingGlobalTheme((count) => count - 1),
    }), []);

    return (
        <ThemeContext.Provider value={context}>
            {children}
        </ThemeContext.Provider>
    );
}
