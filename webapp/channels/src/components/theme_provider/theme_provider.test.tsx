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
import {applyThemeStyles} from 'utils/utils';

import ThemeProvider, {useGlobalUserTheme, WithUserTheme} from './index';

jest.mock('css-vars-ponyfill', () => jest.fn());

const syncPreference = (enabled: boolean) => ({
    user_id: 'user',
    category: Preferences.CATEGORY_DISPLAY_SETTINGS,
    name: Preferences.SYNC_THEME_WITH_OS,
    value: String(enabled),
});

const syncEnabled = {
    entities: {
        users: {currentUserId: 'user'},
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

        // The OS switched after store creation, before the themed route registered.
        jest.mocked(window.matchMedia).mockReturnValueOnce({matches: false} as MediaQueryList);
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        const {store, unmount} = renderWithContext(app, syncEnabled);
        const {onyx, denim} = Preferences.THEMES;
        expect(desktop.mock.calls).toEqual([[{...onyx, isUsingSystemTheme: true}]]);
        expect(cssVars).toHaveBeenCalledTimes(1);
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': onyx.centerChannelBg, 'admin-color-scheme': 'dark'})});

        act(() => changeAppearance(false));
        expect(getTheme(store.getState())).toBe(denim);
        expect(desktop).toHaveBeenLastCalledWith({...denim, isUsingSystemTheme: true});
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': denim.centerChannelBg, 'admin-color-scheme': 'light'})});

        // The visual theme stays Denim. Electron still needs the changed native-theme mode.
        jest.mocked(cssVars).mockClear();
        act(() => {
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [syncPreference(false)]});
        });
        expect(desktop).toHaveBeenLastCalledWith({...denim, isUsingSystemTheme: false});
        expect(cssVars).not.toHaveBeenCalled();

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

    it('keeps fixed routes Denim while Desktop follows the synced account palette', () => {
        const changeAppearance = mockSystemAppearance(true);
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        renderWithContext(<ThemeProvider>{null}</ThemeProvider>, syncEnabled);
        expect(desktop.mock.calls).toEqual([[{...Preferences.THEMES.onyx, isUsingSystemTheme: true}]]);
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': Preferences.THEMES.denim.centerChannelBg})});
        act(() => changeAppearance(false));
        expect(desktop).toHaveBeenLastCalledWith({...Preferences.THEMES.denim, isUsingSystemTheme: true});
        expect(cssVars).toHaveBeenCalledTimes(1);
    });

    it('does not publish an intermediate Denim on a themed manual-mode mount', () => {
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        renderWithContext(app, {entities: {general: {config: {DefaultTheme: 'indigo'}}}});
        expect(desktop.mock.calls).toEqual([[{...Preferences.THEMES.indigo, isUsingSystemTheme: false}]]);
        expect(cssVars).toHaveBeenCalledTimes(1);
    });

    it('can enable sync without reapplying a light custom palette that the light slot inherits', () => {
        mockSystemAppearance(false);
        const desktop = jest.spyOn(DesktopApp, 'updateTheme');
        const preference = {
            user_id: 'user',
            category: Preferences.CATEGORY_THEME,
            name: '',
            value: JSON.stringify({...Preferences.THEMES.sapphire, type: 'custom'}),
        };
        const {store} = renderWithContext(app, {entities: {
            general: {config: {AllowCustomThemes: 'true'}},
            preferences: {myPreferences: {
                [getPreferenceKey(preference.category, preference.name)]: preference,
            }},
        }});
        jest.mocked(cssVars).mockClear();
        desktop.mockClear();
        act(() => {
            store.dispatch({type: PreferenceTypes.RECEIVED_PREFERENCES, data: [syncPreference(true)]});
        });
        expect(desktop.mock.calls).toEqual([[{...getTheme(store.getState()), isUsingSystemTheme: true}]]);
        expect(cssVars).not.toHaveBeenCalled();
    });

    it('applies the global theme, not the current team\'s, on pages outside any team', () => {
        const themePreference = (teamId: string, theme: object) => ({
            user_id: 'user',
            category: Preferences.CATEGORY_THEME,
            name: teamId,
            value: JSON.stringify(theme),
        });
        const global = themePreference('', Preferences.THEMES.onyx);
        const team = themePreference('team1', Preferences.THEMES.indigo);
        const state = {entities: {
            users: {currentUserId: 'user'},
            teams: {currentTeamId: 'team1'},
            preferences: {myPreferences: {
                [getPreferenceKey(global.category, global.name)]: global,
                [getPreferenceKey(team.category, team.name)]: team,
            }},
        }};
        const GlobalPage = () => {
            useGlobalUserTheme();
            return null;
        };

        const {unmount} = renderWithContext(<ThemeProvider><GlobalPage/></ThemeProvider>, state);
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': Preferences.THEMES.onyx.centerChannelBg})});
        unmount();

        renderWithContext(app, state);
        expect(cssVars).toHaveBeenLastCalledWith({variables: expect.objectContaining({'center-channel-bg': Preferences.THEMES.indigo.centerChannelBg})});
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

describe('code theme stylesheet', () => {
    const requests: XMLHttpRequest[] = [];
    const link = () => document.querySelector<HTMLLinkElement>('link.code_theme')!;

    function codeVisibility() {
        const code = document.createElement('code');
        code.className = 'hljs';
        document.body.appendChild(code);
        const visibility = getComputedStyle(code).visibility;
        code.remove();
        return visibility;
    }

    function finishRequest(index: number, status: number) {
        Object.defineProperty(requests[index], 'status', {value: status});
        requests[index].dispatchEvent(new Event('load'));
    }

    beforeEach(() => {
        for (const theme of Constants.THEME_ELEMENTS.find((element) => element.id === 'codeTheme')!.themes!) {
            jest.replaceProperty(theme, 'cssURL', `/${theme.id}.css`);
        }
        jest.spyOn(XMLHttpRequest.prototype, 'send').mockImplementation(function(this: XMLHttpRequest) {
            requests.push(this);
        });
        const placeholder = document.createElement('link');
        placeholder.className = 'code_theme';
        document.head.appendChild(placeholder);
    });

    afterEach(() => {
        link().remove();
        requests.length = 0;
        jest.restoreAllMocks();
    });

    it('recovers and retries the same theme after either an HTTP failure or a stylesheet error', () => {
        const theme = Preferences.THEMES.onyx;
        applyThemeStyles(theme);
        expect(codeVisibility()).toBe('hidden');
        finishRequest(0, 503);
        expect(link()).not.toHaveAttribute('href');
        expect(codeVisibility()).toBe('visible');

        applyThemeStyles(theme);
        finishRequest(1, 200);
        expect(codeVisibility()).toBe('hidden');
        link().dispatchEvent(new Event('error'));
        expect(codeVisibility()).toBe('visible');

        applyThemeStyles(theme);
        finishRequest(2, 200);
        expect(link()).toHaveAttribute('href', `/${theme.codeTheme}.css`);
        link().dispatchEvent(new Event('load'));
        expect(codeVisibility()).toBe('visible');
        applyThemeStyles(theme);
        expect(requests).toHaveLength(3);
    });

    it('ignores stale requests and link events even when returning to the same palette', () => {
        const {denim, onyx} = Preferences.THEMES;
        applyThemeStyles(denim);
        applyThemeStyles(onyx);
        applyThemeStyles(denim);
        finishRequest(2, 200);
        const firstDenim = link();
        finishRequest(0, 200);
        requests[1].dispatchEvent(new Event('error'));
        expect(link()).toBe(firstDenim);

        applyThemeStyles(onyx);
        applyThemeStyles(denim);
        finishRequest(4, 200);
        finishRequest(3, 200);
        expect(link()).toHaveAttribute('href', `/${denim.codeTheme}.css`);
        expect(link()).not.toBe(firstDenim);

        firstDenim.dispatchEvent(new Event('load'));
        firstDenim.dispatchEvent(new Event('error'));
        expect(codeVisibility()).toBe('hidden');
        link().dispatchEvent(new Event('load'));
        expect(codeVisibility()).toBe('visible');
        applyThemeStyles(denim);
        expect(requests).toHaveLength(5);
    });
});
