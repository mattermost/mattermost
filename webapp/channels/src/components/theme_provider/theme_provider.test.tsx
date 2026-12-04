// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cssVars from 'css-vars-ponyfill';
import React from 'react';

import {PreferenceTypes} from 'mattermost-redux/action_types';
import {Preferences} from 'mattermost-redux/constants';
import {getSystemDarkMode} from 'mattermost-redux/selectors/entities/general';
import {getTheme} from 'mattermost-redux/selectors/entities/preferences';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';

import configureStore from 'store';

import {act, renderWithContext} from 'tests/react_testing_utils';
import Constants from 'utils/constants';
import DesktopApp from 'utils/desktop_api';

import ThemeProvider, {WithUserTheme} from './index';

jest.mock('css-vars-ponyfill', () => jest.fn());

const syncPreference = (enabled: boolean) => ({
    user_id: 'user',
    category: Preferences.CATEGORY_DISPLAY_SETTINGS,
    name: Preferences.SYNC_THEME_WITH_OS,
    value: String(enabled),
});

const syncEnabled = {
    entities: {
        preferences: {
            myPreferences: {
                [getPreferenceKey(Preferences.CATEGORY_DISPLAY_SETTINGS, Preferences.SYNC_THEME_WITH_OS)]: syncPreference(true),
            },
        },
    },
};

function mockSystemAppearance(matches: boolean) {
    const query = Object.assign(new EventTarget(), {matches});
    window.matchMedia = jest.fn().mockReturnValue(query);
    return (dark: boolean) => {
        query.matches = dark;
        query.dispatchEvent(Object.assign(new Event('change'), {matches: dark}));
    };
}

describe('ThemeProvider', () => {
    const originalMatchMedia = window.matchMedia;
    const app = <ThemeProvider><WithUserTheme>{null}</WithUserTheme></ThemeProvider>;

    afterEach(() => {
        window.matchMedia = originalMatchMedia;
        jest.restoreAllMocks();
        jest.mocked(cssVars).mockClear();
    });

    it('uses the device snapshot before any theme consumers mount', () => {
        mockSystemAppearance(true);
        const store = configureStore(syncEnabled);
        expect(window.matchMedia).toHaveBeenCalledWith('(prefers-color-scheme: dark)');
        expect(getTheme(store.getState())).toBe(Preferences.THEMES.onyx);
    });

    it('updates all theme consumers, CSS and Desktop without reloading', () => {
        const changeAppearance = mockSystemAppearance(true);
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        const {store, unmount} = renderWithContext(app, syncEnabled);
        const {onyx, denim} = Preferences.THEMES;
        expect(desktop.mock.calls).toEqual([[{...onyx, isUsingSystemTheme: true}]]);
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': onyx.centerChannelBg})});

        act(() => changeAppearance(false));
        expect(getTheme(store.getState())).toBe(denim);
        expect(desktop).toHaveBeenLastCalledWith({...denim, isUsingSystemTheme: true});
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': denim.centerChannelBg})});

        // The visual theme stays Denim. Electron still needs the changed native-theme mode.
        act(() => {
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [syncPreference(false)]});
        });
        expect(desktop).toHaveBeenLastCalledWith({...denim, isUsingSystemTheme: false});

        desktop.mockClear();
        act(() => changeAppearance(true));
        expect(getSystemDarkMode(store.getState())).toBe(true);
        expect(getTheme(store.getState())).toBe(denim);
        expect(desktop).not.toHaveBeenCalled();

        act(() => {
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [syncPreference(true)]});
        });
        expect(getTheme(store.getState())).toBe(onyx);
        expect(desktop).toHaveBeenLastCalledWith({...onyx, isUsingSystemTheme: true});

        unmount();
        changeAppearance(false);
        expect(getSystemDarkMode(store.getState())).toBe(true);
    });

    it('does not change native appearance from a fixed-theme route while syncing', () => {
        mockSystemAppearance(true);
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        renderWithContext(<ThemeProvider>{null}</ThemeProvider>, syncEnabled);
        expect(desktop).not.toHaveBeenCalled();
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': Preferences.THEMES.denim.centerChannelBg})});
    });

    it('does not let a slower stylesheet from an earlier appearance replace the active code theme', () => {
        const codeThemes = Constants.THEME_ELEMENTS.find((element) => element.id === 'codeTheme')!.themes!;
        for (const theme of codeThemes) {
            jest.replaceProperty(theme, 'cssURL', `/${theme.id}.css`);
        }
        const requests: XMLHttpRequest[] = [];
        jest.spyOn(XMLHttpRequest.prototype, 'send').mockImplementation(function(this: XMLHttpRequest) {
            requests.push(this);
        });
        const link = document.createElement('link');
        link.className = 'code_theme';
        document.head.appendChild(link);
        try {
            const changeAppearance = mockSystemAppearance(false);
            renderWithContext(app, syncEnabled);
            act(() => changeAppearance(true));
            expect(requests).toHaveLength(2);
            requests[1].dispatchEvent(new Event('load'));
            requests[0].dispatchEvent(new Event('load'));
            expect(link).toHaveAttribute('href', `/${Preferences.THEMES.onyx.codeTheme}.css`);

            act(() => changeAppearance(false));
            act(() => changeAppearance(true));
            act(() => changeAppearance(false));
            expect(requests).toHaveLength(5);
            requests[2].dispatchEvent(new Event('error'));
            requests[4].dispatchEvent(new Event('load'));
            requests[3].dispatchEvent(new Event('load'));
            expect(link).toHaveAttribute('href', `/${Preferences.THEMES.denim.codeTheme}.css`);
        } finally {
            link.remove();
        }
    });

    it('snapshots and removes the listener in older media query implementations', () => {
        const query = {matches: true, addListener: jest.fn(), removeListener: jest.fn()};
        window.matchMedia = jest.fn().mockReturnValue(query);
        const {store, unmount} = renderWithContext(app, syncEnabled);
        const [listener] = query.addListener.mock.calls[0];
        expect(getSystemDarkMode(store.getState())).toBe(true);
        act(() => listener({matches: false}));
        expect(getSystemDarkMode(store.getState())).toBe(false);
        unmount();
        expect(query.removeListener).toHaveBeenCalledWith(listener);
    });

    it('falls back to the light slot without matchMedia, ignoring a stale snapshot', () => {
        Object.defineProperty(window, 'matchMedia', {configurable: true, writable: true, value: undefined});
        const {store} = renderWithContext(app, {
            entities: {...syncEnabled.entities, general: {systemDarkMode: true}},
        });
        expect(getSystemDarkMode(store.getState())).toBe(false);
        expect(getTheme(store.getState())).toBe(Preferences.THEMES.denim);
    });
});
