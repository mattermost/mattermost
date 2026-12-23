// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useContext, useEffect, useLayoutEffect} from 'react';

export const ThemeContext = React.createContext({
    startUsingUserTheme: () => {},
    stopUsingUserTheme: () => {},
    startUsingGlobalTheme: () => {},
    stopUsingGlobalTheme: () => {},
});

/**
 * useUserTheme makes it so that the app will apply the user's theme instead of the default one for as long as the
 * calling component remains mounted.
 */
export function useUserTheme() {
    const context = useContext(ThemeContext);

    useLayoutEffect(() => {
        context.startUsingUserTheme();

        return () => {
            context.stopUsingUserTheme();
        };
    }, [context]);
}

/**
 * useGlobalUserTheme makes it so that the app will apply the user's global theme, ignoring any team theme, for as long
 * as the calling component remains mounted. It's for pages that don't belong to a team, such as the System Console.
 */
export function useGlobalUserTheme() {
    const context = useContext(ThemeContext);

    useLayoutEffect(() => {
        context.startUsingGlobalTheme();

        return () => {
            context.stopUsingGlobalTheme();
        };
    }, [context]);
}

/**
 * useAppBodyClass manages the `app__body` class on the document body for the current route while the calling
 * component remains mounted. That class is required for theme CSS, including on integrations and custom emoji.
 */
export function useAppBodyClass() {
    useEffect(() => {
        document.body.classList.add('app__body');

        return () => {
            document.body.classList.remove('app__body');
        };
    }, []);
}

/**
 * WithUserTheme makes it so that the app will apply the user's theme instead of the default one for as long as it
 * remains mounted. It's used to wrap multiple routes in the Root component instead of having each of them call
 * useUserTheme separately.
 */
export function WithUserTheme({children}: {children: React.ReactNode}) {
    useUserTheme();
    useAppBodyClass();

    return children;
}
