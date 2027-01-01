// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {PreferencesType} from '@mattermost/types/preferences';
import type {GlobalState} from '@mattermost/types/store';

import {General, Preferences} from 'mattermost-redux/constants';
import * as Selectors from 'mattermost-redux/selectors/entities/preferences';
import deepFreezeAndThrowOnMutation from 'mattermost-redux/utils/deep_freeze';
import {getPreferenceKey} from 'mattermost-redux/utils/preference_utils';
import * as ThemeUtils from 'mattermost-redux/utils/theme_utils';

import mergeObjects from '../../../test/merge_objects';

describe('Selectors.Preferences', () => {
    const category1 = 'testcategory1';
    const category2 = 'testcategory2';
    const directCategory = Preferences.CATEGORY_DIRECT_CHANNEL_SHOW;
    const groupCategory = Preferences.CATEGORY_GROUP_CHANNEL_SHOW;

    const name1 = 'testname1';
    const value1 = 'true';
    const pref1 = {category: category1, name: name1, value: value1, user_id: ''};

    const name2 = 'testname2';
    const value2 = '42';
    const pref2 = {category: category2, name: name2, value: value2, user_id: ''};

    const dm1 = 'teammate1';
    const dmPref1 = {category: directCategory, name: dm1, value: 'true', user_id: ''};
    const dm2 = 'teammate2';
    const dmPref2 = {category: directCategory, name: dm2, value: 'false', user_id: ''};

    const gp1 = 'group1';
    const prefGp1 = {category: groupCategory, name: gp1, value: 'true', user_id: ''};
    const gp2 = 'group2';
    const prefGp2 = {category: groupCategory, name: gp2, value: 'false', user_id: ''};

    const currentUserId = 'currentuserid';

    const myPreferences: PreferencesType = {};
    myPreferences[`${category1}--${name1}`] = pref1;
    myPreferences[`${category2}--${name2}`] = pref2;
    myPreferences[`${directCategory}--${dm1}`] = dmPref1;
    myPreferences[`${directCategory}--${dm2}`] = dmPref2;
    myPreferences[`${groupCategory}--${gp1}`] = prefGp1;
    myPreferences[`${groupCategory}--${gp2}`] = prefGp2;

    const testState = deepFreezeAndThrowOnMutation({
        entities: {
            users: {
                currentUserId,
            },
            preferences: {
                myPreferences,
            },
        },
    });

    describe('get preference', () => {
        it('should return the requested value', () => {
            expect(Selectors.get(testState, category1, name1)).toEqual('true');
        });

        describe('should fallback to the default', () => {
            it('if name unknown', () => {
                expect(Selectors.get(testState, category1, 'unknown name')).toEqual('');
            });

            it('if category unknown', () => {
                expect(Selectors.get(testState, 'unknown category', name1)).toEqual('');
            });
        });

        describe('should fallback to the overridden default', () => {
            it('if name unknown', () => {
                expect(Selectors.get(testState, category1, 'unknown name', 'fallback')).toEqual('fallback');
            });

            it('if category unknown', () => {
                expect(Selectors.get(testState, 'unknown category', name1, 'fallback')).toEqual('fallback');
            });
        });
    });

    describe('get bool preference', () => {
        it('should return the requested value', () => {
            expect(Selectors.getBool(testState, category1, name1)).toEqual(value1 === 'true');
        });

        describe('should fallback to the default', () => {
            it('if name unknown', () => {
                expect(Selectors.getBool(testState, category1, 'unknown name')).toEqual(false);
            });

            it('if category unknown', () => {
                expect(Selectors.getBool(testState, 'unknown category', name1)).toEqual(false);
            });
        });

        describe('should fallback to the overridden default', () => {
            it('if name unknown', () => {
                expect(Selectors.getBool(testState, category1, 'unknown name', true)).toEqual(true);
            });

            it('if category unknown', () => {
                expect(Selectors.getBool(testState, 'unknown category', name1, true)).toEqual(true);
            });
        });
    });

    describe('get int preference', () => {
        it('should return the requested value', () => {
            expect(Selectors.getInt(testState, category2, name2)).toEqual(parseInt(value2, 10));
        });

        describe('should fallback to the default', () => {
            it('if name unknown', () => {
                expect(Selectors.getInt(testState, category2, 'unknown name')).toEqual(0);
            });

            it('if category unknown', () => {
                expect(Selectors.getInt(testState, 'unknown category', name2)).toEqual(0);
            });
        });

        describe('should fallback to the overridden default', () => {
            it('if name unknown', () => {
                expect(Selectors.getInt(testState, category2, 'unknown name', 100)).toEqual(100);
            });

            it('if category unknown', () => {
                expect(Selectors.getInt(testState, 'unknown category', name2, 100)).toEqual(100);
            });
        });
    });

    it('get direct channel show preferences', () => {
        expect(Selectors.getDirectShowPreferences(testState)).toEqual([dmPref1, dmPref2]);
    });

    it('get group channel show preferences', () => {
        expect(Selectors.getGroupShowPreferences(testState)).toEqual([prefGp1, prefGp2]);
    });

    it('get teammate name display setting', () => {
        expect(
            Selectors.getTeammateNameDisplaySetting({
                entities: {
                    general: {
                        config: {
                            TeammateNameDisplay: General.TEAMMATE_NAME_DISPLAY.SHOW_NICKNAME_FULLNAME,
                        },
                    },
                    preferences: {
                        myPreferences: {},
                    },
                },
            } as unknown as GlobalState)).toEqual(
            General.TEAMMATE_NAME_DISPLAY.SHOW_NICKNAME_FULLNAME,
        );
    });

    describe('get theme', () => {
        it('default theme', () => {
            const currentTeamId = '1234';

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                        },
                    },
                },
            } as unknown as GlobalState)).toEqual(Preferences.THEMES.denim);
        });

        it('custom theme', () => {
            const currentTeamId = '1234';
            const theme = {sidebarBg: '#ff0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).sidebarBg).toEqual(theme.sidebarBg);
        });

        it('team-specific theme', () => {
            const currentTeamId = '1234';
            const otherTeamId = 'abcd';
            const theme = {sidebarBg: '#ff0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify({}),
                            },
                            [getPreferenceKey(Preferences.CATEGORY_THEME, currentTeamId)]: {
                                category: Preferences.CATEGORY_THEME, name: currentTeamId, value: JSON.stringify(theme),
                            },
                            [getPreferenceKey(Preferences.CATEGORY_THEME, otherTeamId)]: {
                                category: Preferences.CATEGORY_THEME, name: otherTeamId, value: JSON.stringify({}),
                            },
                        },
                    },
                },
            } as GlobalState).sidebarBg).toEqual(theme.sidebarBg);
        });

        it('mentionBj backwards compatability theme', () => {
            const currentTeamId = '1234';
            const theme: {mentionBj: string; mentionBg?: string} = {mentionBj: '#ff0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).mentionBg).toEqual(theme.mentionBj);

            theme.mentionBg = '#ff0001';
            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).mentionBg).toEqual(theme.mentionBg);
        });

        it('updates sideBarTeamBarBg variable when its not present', () => {
            const currentTeamId = '1234';
            const theme = {sidebarHeaderBg: '#ff0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).sidebarTeamBarBg).toEqual(ThemeUtils.blendColors(theme.sidebarHeaderBg, '#000000', 0.2, true));
        });

        it('memoization', () => {
            const currentTeamId = '1234';
            const otherTeamId = 'abcd';

            let state = {
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify({}),
                            },
                            [getPreferenceKey(Preferences.CATEGORY_THEME, currentTeamId)]: {
                                category: Preferences.CATEGORY_THEME, name: currentTeamId, value: JSON.stringify({sidebarBg: '#ff0000'}),
                            },
                            [getPreferenceKey(Preferences.CATEGORY_THEME, otherTeamId)]: {
                                category: Preferences.CATEGORY_THEME, name: otherTeamId, value: JSON.stringify({}),
                            },
                        },
                    },
                },
            } as GlobalState;

            const before = Selectors.getTheme(state);

            expect(before).toBe(Selectors.getTheme(state));

            state = {
                ...state,
                entities: {
                    ...state.entities,
                    preferences: {
                        ...state.entities.preferences,
                        myPreferences: {
                            ...state.entities.preferences.myPreferences,
                            somethingUnrelated: {
                                category: 'somethingUnrelated', name: '', value: JSON.stringify({}), user_id: '',
                            },
                        },
                    },
                },
            };

            expect(before).toBe(Selectors.getTheme(state));

            state = {
                ...state,
                entities: {
                    ...state.entities,
                    preferences: {
                        ...state.entities.preferences,
                        myPreferences: {
                            ...state.entities.preferences.myPreferences,
                            [getPreferenceKey(Preferences.CATEGORY_THEME, currentTeamId)]: {
                                category: Preferences.CATEGORY_THEME, name: currentTeamId, value: JSON.stringify({sidebarBg: '#0000ff'}), user_id: '',
                            },
                        },
                    },
                },
            };

            expect(before).not.toBe(Selectors.getTheme(state));
            expect(before).not.toEqual(Selectors.getTheme(state));
        });

        it('custom theme with upper case colours', () => {
            const currentTeamId = '1234';
            const theme = {sidebarBg: '#FF0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).sidebarBg).toEqual(theme.sidebarBg.toLowerCase());
        });

        it('custom theme with missing colours', () => {
            const currentTeamId = '1234';
            const theme = {sidebarBg: '#ff0000'};

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).mentionHighlightLink).toEqual(Preferences.THEMES.denim.mentionHighlightLink);
        });

        it('system theme with missing colours', () => {
            const currentTeamId = '1234';
            const theme = {
                type: Preferences.THEMES.indigo.type,
                sidebarBg: '#ff0000',
            };

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).sidebarText).toEqual(Preferences.THEMES.indigo.sidebarText);
        });

        it('non-default system theme', () => {
            const currentTeamId = '1234';
            const theme = {
                type: Preferences.THEMES.onyx.type,
            };

            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'default',
                        },
                    },
                    teams: {
                        currentTeamId,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                                category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                            },
                        },
                    },
                },
            } as GlobalState).codeTheme).toEqual(Preferences.THEMES.onyx.codeTheme);
        });

        it('should return the server-configured theme by default', () => {
            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'indigo',
                        },
                    },
                    teams: {
                        currentTeamId: null,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: null,
                        },
                    },
                },
            } as unknown as GlobalState).codeTheme).toEqual(Preferences.THEMES.indigo.codeTheme);

            // Opposite case
            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'onyx',
                        },
                    },
                    teams: {
                        currentTeamId: null,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: null,
                        },
                    },
                },
            } as unknown as GlobalState).codeTheme).not.toEqual(Preferences.THEMES.indigo.codeTheme);
        });

        it('returns the "default" theme if the server-configured value is not present', () => {
            expect(Selectors.getTheme({
                entities: {
                    general: {
                        config: {
                            DefaultTheme: 'fakedoesnotexist',
                        },
                    },
                    teams: {
                        currentTeamId: null,
                    },
                    preferences: {
                        myPreferences: {
                            [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: null,
                        },
                    },
                },
            } as unknown as GlobalState).codeTheme).toEqual(Preferences.THEMES.denim.codeTheme);
        });
    });

    describe('system theme preferences', () => {
        function stateWith(preferences: Record<string, {value: string}>, allowedThemes?: string, defaultTheme = 'quartz') {
            return {
                entities: {
                    general: {config: {DefaultTheme: defaultTheme, AllowedThemes: allowedThemes}},
                    teams: {currentTeamId: 'team1'},
                    preferences: {myPreferences: preferences},
                },
            } as GlobalState;
        }

        it('resolves the light and dark slots independently of the manual themes', () => {
            const state = stateWith({
                'theme--': {value: JSON.stringify({type: 'Onyx'})},
                'theme--team1': {value: JSON.stringify({type: 'Sapphire'})},
                'light_theme--': {value: JSON.stringify({sidebarBg: '#ABCDEF'})},
                'dark_theme--': {value: JSON.stringify({type: 'Mattermost Dark'})},
            });

            expect(Selectors.getLightTheme(state).sidebarBg).toBe('#abcdef');
            expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.indigo);
            expect(Selectors.getGlobalTheme(state)).toEqual(Preferences.THEMES.onyx);
            expect(Selectors.getManualTheme(state)).toEqual(Preferences.THEMES.sapphire);
        });

        it('ignores team themes for pages outside any team', () => {
            const state = stateWith({
                'theme--': {value: JSON.stringify({type: 'Onyx'})},
                'theme--team1': {value: JSON.stringify({type: 'Sapphire'})},
            });

            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.sapphire);
            expect(Selectors.getGlobalUserTheme(state)).toEqual(Preferences.THEMES.onyx);
        });

        it('uses the server default and Onyx when nothing is saved', () => {
            const state = stateWith({'theme--team1': {value: JSON.stringify({type: 'Indigo'})}});

            expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.onyx);
        });

        it('carries a light manual theme into the light slot only', () => {
            const state = stateWith({'theme--': {value: JSON.stringify({type: 'Sapphire'})}});

            expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.sapphire);
            expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.onyx);
        });

        it('carries a dark manual theme into the dark slot only', () => {
            const state = stateWith({'theme--': {value: JSON.stringify({type: 'Indigo'})}});

            expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.indigo);
        });

        it('sorts a custom manual theme by its background', () => {
            const dark = {...Preferences.THEMES.onyx, type: 'custom', sidebarBg: '#123456'};
            const light = {...Preferences.THEMES.denim, type: 'custom', sidebarBg: '#654321'};

            expect(Selectors.getDarkTheme(stateWith({'theme--': {value: JSON.stringify(dark)}}))).toEqual(dark);
            expect(Selectors.getLightTheme(stateWith({'theme--': {value: JSON.stringify(dark)}}))).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getLightTheme(stateWith({'theme--': {value: JSON.stringify(light)}}))).toEqual(light);
            expect(Selectors.getDarkTheme(stateWith({'theme--': {value: JSON.stringify(light)}}))).toEqual(Preferences.THEMES.onyx);
        });

        it('uses Denim for the light slot when the server default is dark', () => {
            const state = stateWith({'theme--': {value: JSON.stringify({type: 'Indigo'})}});
            state.entities.general.config.DefaultTheme = 'onyx';

            expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.denim);
        });

        describe('configured default light and dark themes', () => {
            function withDefaults(preferences: Record<string, {value: string}>, defaults: {light?: string; dark?: string; theme?: string; allowed?: string}) {
                const state = stateWith({'display_settings--sync_theme_with_os': {value: 'true'}, ...preferences}, defaults.allowed, defaults.theme);
                state.entities.general.config = {...state.entities.general.config, DefaultLightTheme: defaults.light, DefaultDarkTheme: defaults.dark};
                return state;
            }

            it('applies them to synced users who have not chosen a theme', () => {
                const state = withDefaults({}, {light: 'sapphire', dark: 'indigo'});

                expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.sapphire);
                expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.indigo);
                expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.sapphire);
                state.entities.general.systemDarkMode = true;
                expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.indigo);
            });

            it('takes precedence over a Default Theme of the same scheme', () => {
                const state = withDefaults({}, {light: 'denim', dark: 'onyx', theme: 'indigo'});

                expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.denim);
                expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.onyx);
                expect(Selectors.getManualTheme(state)).toEqual(Preferences.THEMES.indigo);
            });

            it('never replaces a theme the user saved', () => {
                const saved = withDefaults({
                    'light_theme--': {value: JSON.stringify({type: 'Quartz'})},
                    'dark_theme--': {value: JSON.stringify({type: 'Onyx'})},
                }, {light: 'sapphire', dark: 'indigo'});
                expect(Selectors.getLightTheme(saved)).toEqual(Preferences.THEMES.quartz);
                expect(Selectors.getDarkTheme(saved)).toEqual(Preferences.THEMES.onyx);

                const manual = withDefaults({'theme--': {value: JSON.stringify({type: 'Onyx'})}}, {light: 'sapphire', dark: 'indigo'});
                expect(Selectors.getLightTheme(manual)).toEqual(Preferences.THEMES.sapphire);
                expect(Selectors.getDarkTheme(manual)).toEqual(Preferences.THEMES.onyx);
            });

            it.each([
                ['empty', '', ''],
                ['of the wrong scheme', 'onyx', 'quartz'],
                ['unknown', 'mattermost', 'dark'],
            ])('falls back to Default Theme or the built-in preset when %s', (_, light, dark) => {
                const lightDefault = withDefaults({}, {light, dark, theme: 'quartz'});
                expect(Selectors.getLightTheme(lightDefault)).toEqual(Preferences.THEMES.quartz);
                expect(Selectors.getDarkTheme(lightDefault)).toEqual(Preferences.THEMES.onyx);

                const darkDefault = withDefaults({}, {light, dark, theme: 'indigo'});
                expect(Selectors.getLightTheme(darkDefault)).toEqual(Preferences.THEMES.denim);
                expect(Selectors.getDarkTheme(darkDefault)).toEqual(Preferences.THEMES.indigo);
            });

            it('matches names case-insensitively', () => {
                const state = withDefaults({}, {light: ' Sapphire ', dark: 'INDIGO'});

                expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.sapphire);
                expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.indigo);
            });

            it('replaces a saved theme that is no longer allowed with the configured default', () => {
                const preferences = {
                    'light_theme--': {value: JSON.stringify({type: 'Denim'})},
                    'dark_theme--': {value: JSON.stringify({type: 'Quartz'})},
                };

                const quartzAllowed = withDefaults(preferences, {light: 'sapphire', dark: 'indigo', allowed: 'sapphire,quartz,indigo,onyx'});
                expect(Selectors.getSyncedLightTheme(quartzAllowed)).toBe(Preferences.THEMES.sapphire);
                expect(Selectors.getSyncedDarkTheme(quartzAllowed)).toBe(Preferences.THEMES.quartz);

                const quartzRestricted = withDefaults(preferences, {light: 'sapphire', dark: 'indigo', allowed: 'sapphire,indigo,onyx'});
                expect(Selectors.getSyncedDarkTheme(quartzRestricted)).toBe(Preferences.THEMES.indigo);
            });
        });

        describe('custom default themes', () => {
            const brandLight = {sidebarBg: '#7A1F3D', centerChannelBg: '#fff8f0'};
            const brandDark = {type: 'custom', sidebarBg: '#3d0f1f', centerChannelBg: '#1a1012'};
            const json = (theme: object) => JSON.stringify(theme);

            function withDefaults(preferences: Record<string, {value: string}>, defaults: {theme: string; light?: string; dark?: string; allowed?: string; custom?: string; selection?: string}) {
                const state = stateWith(preferences, defaults.allowed, defaults.theme);
                state.entities.general.config = {
                    ...state.entities.general.config,
                    DefaultLightTheme: defaults.light ?? '',
                    DefaultDarkTheme: defaults.dark ?? '',
                    AllowCustomThemes: defaults.custom ?? 'true',
                    EnableThemeSelection: defaults.selection ?? 'true',
                };
                return state;
            }
            const synced = {'display_settings--sync_theme_with_os': {value: 'true'}};

            it('resolves a preset name or theme JSON filled with the built-in defaults, and falls back for anything else', () => {
                expect(Selectors.parseConfiguredTheme(' Onyx ')).toBe(Preferences.THEMES.onyx);
                expect(Selectors.parseConfiguredTheme(json(brandLight))).toEqual({
                    ...Preferences.THEMES.denim,
                    type: 'custom',
                    sidebarBg: '#7a1f3d',
                    centerChannelBg: '#fff8f0',
                });
                expect(Selectors.parseConfiguredTheme(json({type: 'Onyx', centerChannelBg: '#fff8f0'}))).toMatchObject({type: 'custom', centerChannelBg: '#fff8f0'});
                for (const value of [undefined, '', 'mattermost', '{bad', '[]', 'null', '{"sidebarBg":1}']) {
                    expect(Selectors.parseConfiguredTheme(value)).toBeUndefined();
                    expect(Selectors.resolveConfiguredTheme(value)).toBe(Preferences.THEMES.denim);
                    expect(Selectors.resolveConfiguredTheme(value, 'dark')).toBe(Preferences.THEMES.onyx);
                }
            });

            it('gives a custom Default Theme to users who have not chosen a theme, and to synced users for its scheme', () => {
                const state = withDefaults({}, {theme: json(brandLight)});

                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', sidebarBg: '#7a1f3d'});
                expect(Selectors.getGlobalUserTheme(state)).toBe(Selectors.getTheme(state));

                const syncedState = withDefaults(synced, {theme: json(brandLight)});
                expect(Selectors.getTheme(syncedState)).toMatchObject({type: 'custom', sidebarBg: '#7a1f3d'});
                syncedState.entities.general.systemDarkMode = true;
                expect(Selectors.getTheme(syncedState)).toBe(Preferences.THEMES.onyx);
            });

            it('gives custom Default Light and Dark Themes to synced users, and ignores one of the wrong scheme', () => {
                const state = withDefaults(synced, {theme: 'quartz', light: json(brandLight), dark: json(brandDark)});
                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#fff8f0'});
                state.entities.general.systemDarkMode = true;
                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#1a1012'});

                const swapped = withDefaults({}, {theme: 'quartz', light: json(brandDark), dark: json(brandLight)});
                expect(Selectors.getLightTheme(swapped)).toBe(Preferences.THEMES.quartz);
                expect(Selectors.getDarkTheme(swapped)).toBe(Preferences.THEMES.onyx);
            });

            it('never replaces a theme the user saved', () => {
                const state = withDefaults({
                    ...synced,
                    'theme--': {value: json({type: 'Sapphire'})},
                    'light_theme--': {value: json({type: 'Quartz'})},
                }, {theme: json(brandLight), light: json(brandLight), dark: json(brandDark)});

                expect(Selectors.getGlobalTheme(state)).toBe(Preferences.THEMES.sapphire);
                expect(Selectors.getSyncedLightTheme(state)).toBe(Preferences.THEMES.quartz);
                state.entities.general.systemDarkMode = true;
                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#1a1012'});
            });

            it('gives synced users an allowed preset of the other scheme when Allowed Themes has none of the scheme', () => {
                const state = withDefaults(synced, {theme: 'denim', allowed: 'onyx'});

                expect(Selectors.getSyncedLightTheme(state)).toBe(Preferences.THEMES.onyx);
            });

            it('keeps a custom default that neither Allowed Themes nor Allow Custom Themes includes', () => {
                const state = withDefaults(synced, {theme: 'quartz', light: json(brandLight), dark: json(brandDark), allowed: 'quartz,onyx', custom: 'false'});

                expect(Selectors.getSyncedLightTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#fff8f0'});
                state.entities.general.systemDarkMode = true;
                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#1a1012'});
            });

            it('replaces a saved theme that is no longer allowed with the custom default', () => {
                const state = withDefaults({
                    ...synced,
                    'light_theme--': {value: json({type: 'custom', sidebarBg: '#000000'})},
                    'dark_theme--': {value: json({type: 'Indigo'})},
                }, {theme: json(brandLight), dark: json(brandDark), allowed: 'denim,onyx', custom: 'false'});

                expect(Selectors.getSyncedLightTheme(state)).toMatchObject({type: 'custom', sidebarBg: '#7a1f3d'});
                expect(Selectors.getSyncedDarkTheme(state)).toMatchObject({type: 'custom', sidebarBg: '#3d0f1f'});
            });

            it('uses Denim as the preset fallback for an invalid Allowed Themes list when the default is custom', () => {
                const state = withDefaults({}, {theme: json(brandDark), allowed: 'unknown'});

                expect(Selectors.getAllowedThemeKeys(state)).toEqual(['denim']);
            });

            it('gives the custom default to users who have not chosen a theme while theme selection is disabled', () => {
                const state = withDefaults(synced, {theme: json(brandDark), selection: 'false'});

                expect(Selectors.getTheme(state)).toMatchObject({type: 'custom', centerChannelBg: '#1a1012'});
            });

            it('resolves the same custom default only once', () => {
                const state = withDefaults({}, {theme: json(brandLight)});
                const theme = Selectors.getTheme(state);

                expect(Selectors.getTheme({...state, entities: {...state.entities, general: {...state.entities.general, config: {...state.entities.general.config}}}})).toBe(theme);
            });
        });

        it('treats a legacy null team theme as unset', () => {
            const state = stateWith({'theme--team1': {value: 'null'}, 'theme--': {value: '{"type":"Sapphire"}'}});

            expect(Selectors.getManualTheme(state)).toEqual(Preferences.THEMES.sapphire);
        });

        it('normalizes null properties in live theme preferences as the server does on save', () => {
            const live = stateWith({
                'light_theme--': {value: '{"type":"Quartz","image":null}'},
                'dark_theme--': {value: '{"type":"custom","sidebarBg":null,"codeTheme":null}'},
            });
            expect(Selectors.getLightTheme(live)).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getDarkTheme(live)).toMatchObject({type: 'custom', sidebarBg: '#ffffff', codeTheme: ''});
        });

        it('prefers an allowed dark built-in over a light one for the dark slot', () => {
            const state = stateWith({'display_settings--sync_theme_with_os': {value: 'true'}}, 'quartz,indigo');

            expect(Selectors.getSyncedLightTheme(state)).toBe(Preferences.THEMES.quartz);
            expect(Selectors.getSyncedDarkTheme(state)).toBe(Preferences.THEMES.indigo);
        });

        it('never falls back to a dark theme for the light slot', () => {
            const state = stateWith({'light_theme--': {value: '{"type":"Sapphire"}'}}, 'denim,onyx', 'onyx');

            expect(Selectors.getSyncedLightTheme(state)).toBe(Preferences.THEMES.denim);
        });

        it('sorts presets into schemes by their background', () => {
            expect(Selectors.filterThemeKeysForScheme(['denim', 'indigo', 'quartz', 'onyx'], 'light')).toEqual(['denim', 'quartz']);
            expect(Selectors.filterThemeKeysForScheme(['denim', 'indigo', 'quartz', 'onyx'], 'dark')).toEqual(['indigo', 'onyx']);
            expect(Selectors.filterThemeKeysForScheme(['denim'], 'dark')).toEqual(['denim']);
        });

        it('keeps Onyx for the dark slot whenever it is allowed', () => {
            const state = stateWith({'dark_theme--': {value: '{"type":"Quartz"}'}}, 'sapphire,indigo,onyx');

            expect(Selectors.getSyncedDarkTheme(state)).toBe(Preferences.THEMES.onyx);
        });

        it('keeps a light theme saved in the dark slot while it is allowed', () => {
            const state = stateWith({'dark_theme--': {value: '{"type":"Quartz"}'}}, 'quartz,onyx');

            expect(Selectors.getSyncedDarkTheme(state)).toEqual(Preferences.THEMES.quartz);
        });

        it('uses an available built-in for both missing slots, including the effective theme', () => {
            const state = stateWith({'display_settings--sync_theme_with_os': {value: 'true'}});
            state.entities.general.config.AllowedThemes = ' DeNiM, unknown, DENIM, ,';
            expect(Selectors.getAllowedThemeKeys(state)).toEqual(['denim']);
            expect(Selectors.getSyncedLightTheme(state)).toBe(Preferences.THEMES.denim);
            expect(Selectors.getSyncedDarkTheme(state)).toBe(Preferences.THEMES.denim);
            state.entities.general.systemDarkMode = true;
            expect(Selectors.getTheme(state)).toBe(Preferences.THEMES.denim);
        });

        it('uses only the server default as a built-in fallback for an invalid legacy list', () => {
            const preferences = {
                'display_settings--sync_theme_with_os': {value: 'true'},
                'dark_theme--': {value: '{"type":"Indigo"}'},
            };
            const state = stateWith(preferences, 'unknown');
            state.entities.general.systemDarkMode = true;
            expect(Selectors.getAllowedThemeKeys(state)).toEqual(['quartz']);
            expect(Selectors.getTheme(state)).toBe(Preferences.THEMES.quartz);
            const correctedState = stateWith(preferences, 'INDIGO');
            correctedState.entities.general.systemDarkMode = true;
            expect(Selectors.getTheme(correctedState)).toBe(Preferences.THEMES.indigo);
        });

        it('keeps the picker choices stable when an unused default changes', () => {
            const allowed = Selectors.getAllowedThemeKeys(stateWith({}, 'onyx'));
            expect(Selectors.getAllowedThemeKeys(stateWith({}, 'onyx', 'denim'))).toBe(allowed);
        });

        it('respects the allowed list and custom policy without modifying the saved manual theme', () => {
            const preferences = {
                'theme--': {value: JSON.stringify({sidebarBg: '#abcdef'})},
                'dark_theme--': {value: JSON.stringify({type: 'Windows Dark'})},
            };
            const withPolicy = (custom: string, allowed: string) => {
                const state = stateWith(preferences);
                state.entities.general.config = {...state.entities.general.config, AllowCustomThemes: custom, AllowedThemes: allowed};
                return state;
            };

            const allowed = withPolicy('true', 'quartz,onyx');
            expect(Selectors.getSyncedLightTheme(allowed).sidebarBg).toBe('#abcdef');
            expect(Selectors.getSyncedDarkTheme(allowed)).toBe(Preferences.THEMES.onyx);

            const restricted = withPolicy('false', 'quartz');
            expect(Selectors.getSyncedLightTheme(restricted)).toBe(Preferences.THEMES.quartz);
            expect(Selectors.getSyncedDarkTheme(restricted)).toBe(Preferences.THEMES.quartz);
            expect(Selectors.getTheme(restricted).sidebarBg).toBe('#abcdef');
        });

        it.each(['invalid JSON', 'null', '[]', '{"sidebarBg":42}', '{"type":"Indigo","image":{}}'])('falls back for a malformed slot: %s', (value) => {
            const state = stateWith({'theme--': {value}, 'light_theme--': {value}, 'dark_theme--': {value}});

            expect(Selectors.getGlobalTheme(state)).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getLightTheme(state)).toEqual(Preferences.THEMES.quartz);
            expect(Selectors.getDarkTheme(state)).toEqual(Preferences.THEMES.onyx);
        });

        it('enables system theme only for an explicitly true flag', () => {
            expect(Selectors.getIsSystemThemeEnabled(stateWith({}))).toBe(false);
            for (const value of ['false', '', '1', 'TRUE', 'true']) {
                const state = stateWith({'display_settings--sync_theme_with_os': {value}});
                expect(Selectors.getIsSystemThemeEnabled(state)).toBe(value === 'true');
            }
        });

        it('uses the device scheme only while sync is enabled and restores the team override', () => {
            const state = stateWith({
                'theme--team1': {value: JSON.stringify({type: 'Indigo'})},
                'display_settings--sync_theme_with_os': {value: 'true'},
            });
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.quartz);
            state.entities.general.systemDarkMode = true;
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.onyx);
            delete state.entities.preferences.myPreferences['display_settings--sync_theme_with_os'];
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.indigo);
        });

        it('turning sync on keeps a dark manual theme for dark mode and the default light theme for light mode', () => {
            const state = stateWith({
                'theme--': {value: JSON.stringify({type: 'Onyx'})},
                'display_settings--sync_theme_with_os': {value: 'true'},
            });
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.quartz);
            state.entities.general.systemDarkMode = true;
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.onyx);
        });

        it('keeps the configured theme when administrators disable theme selection', () => {
            const state = stateWith({'display_settings--sync_theme_with_os': {value: 'true'}});
            state.entities.general.config.EnableThemeSelection = 'false';
            state.entities.general.systemDarkMode = true;
            expect(Selectors.getIsSystemThemeEnabled(state)).toBe(false);
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.quartz);
            state.entities.general.config.EnableThemeSelection = 'true';
            expect(Selectors.getTheme(state)).toEqual(Preferences.THEMES.onyx);
        });
    });

    it('get theme from style', () => {
        const theme = {themeColor: '#ffffff'};
        const currentTeamId = '1234';

        const state = {
            entities: {
                general: {
                    config: {
                        DefaultTheme: 'default',
                    },
                },
                teams: {
                    currentTeamId,
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_THEME, '')]: {
                            category: Preferences.CATEGORY_THEME, name: '', value: JSON.stringify(theme),
                        },
                    },
                },
            },
        } as GlobalState;

        function testStyleFunction(myTheme: Selectors.Theme) {
            return {
                container: {
                    backgroundColor: myTheme.themeColor,
                    height: 100,
                },
            };
        }

        const expected = {
            container: {
                backgroundColor: theme.themeColor,
                height: 100,
            },
        };

        const getStyleFromTheme = Selectors.makeGetStyleFromTheme();

        expect(getStyleFromTheme(state, testStyleFunction)).toEqual(expected);
    });
});

describe('makeGetCategory', () => {
    const category1 = 'category1';
    const category2 = 'category2';
    const name1 = 'name1';
    const name2 = 'name2';

    function getBaseState() {
        return deepFreezeAndThrowOnMutation({
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(category1, name1)]: {
                            category: category1,
                            name: name1,
                            value: 'value1',
                        },
                        [getPreferenceKey(category2, name1)]: {
                            category: category2,
                            name: name1,
                            value: 'value2',
                        },
                        [getPreferenceKey(category1, name2)]: {
                            category: category1,
                            name: name2,
                            value: 'value3',
                        },
                    },
                },
            },
        }) as GlobalState;
    }

    it('should return preferences in a category', () => {
        const state = getBaseState();

        const getCategory1 = Selectors.makeGetCategory('getCategory1', category1);
        const getCategory2 = Selectors.makeGetCategory('getCategory2', category2);

        expect(getCategory1(state)).toEqual([
            {
                category: category1,
                name: name1,
                value: 'value1',
            },
            {
                category: category1,
                name: name2,
                value: 'value3',
            },
        ]);
        expect(getCategory2(state)).toEqual([
            {
                category: category2,
                name: name1,
                value: 'value2',
            },
        ]);
    });

    it('should return the same preference objects unless they change', () => {
        let state = getBaseState();

        const preference1 = state.entities.preferences.myPreferences[getPreferenceKey(category1, name1)];
        const preference2 = state.entities.preferences.myPreferences[getPreferenceKey(category1, name2)];

        const getCategory1 = Selectors.makeGetCategory('getCategory1', category1);

        expect(getCategory1(state)[0]).toBe(preference1);
        expect(getCategory1(state)[1]).toBe(preference2);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(category1, name1)]: {
                            category: category1,
                            name: name1,
                            value: 'new value',
                        },
                    },
                },
            },
        });

        expect(getCategory1(state)[0]).not.toBe(preference1);
        expect(getCategory1(state)[1]).toBe(preference2);
    });

    it('should only return a new array when one of the preferences in that category changes', () => {
        let state = getBaseState();

        const getCategory1 = Selectors.makeGetCategory('getCategory1', category1);
        const getCategory2 = Selectors.makeGetCategory('getCategory2', category2);

        const originalResult1 = getCategory1(state);
        const originalResult2 = getCategory2(state);

        expect(getCategory1(state)).toBe(originalResult1);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(category2, name2)]: {
                            category: category2,
                            name: name2,
                            value: 'value4',
                        },
                    },
                },
            },
        });

        expect(getCategory1(state)).toBe(originalResult1);
        expect(getCategory2(state)).not.toBe(originalResult2);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(category1, name1)]: {
                            category: category1,
                            name: name1,
                            value: 'new value',
                        },
                    },
                },
            },
        });

        expect(getCategory1(state)).not.toBe(originalResult1);
        expect(getCategory2(state)).not.toBe(originalResult2);
    });
});

describe('shouldShowJoinLeaveMessages', () => {
    it('should default to true', () => {
        const state = {
            entities: {
                general: {
                    config: {
                        EnableJoinLeaveMessageByDefault: 'true',
                    },
                },
                preferences: {
                    myPreferences: {},
                },
            },
        } as unknown as GlobalState;

        // Defaults to show post
        const show = Selectors.shouldShowJoinLeaveMessages(state);
        expect(show).toEqual(true);
    });

    it('set config to false, return false', () => {
        const state = {
            entities: {
                general: {
                    config: {
                        EnableJoinLeaveMessageByDefault: 'false',
                    },
                },
                preferences: {
                    myPreferences: {},
                },
            },
        } as unknown as GlobalState;

        // Defaults to show post
        const show = Selectors.shouldShowJoinLeaveMessages(state);
        expect(show).toEqual(false);
    });

    it('if user preference, set default wont be used', () => {
        const state = {
            entities: {
                general: {
                    config: {
                        EnableJoinLeaveMessageByDefault: 'false',
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.ADVANCED_FILTER_JOIN_LEAVE)]: {
                            category: Preferences.CATEGORY_ADVANCED_SETTINGS,
                            name: Preferences.ADVANCED_FILTER_JOIN_LEAVE,
                            value: 'true',
                        },

                    },
                },
            },
        } as unknown as GlobalState;

        // Defaults to show post
        const show = Selectors.shouldShowJoinLeaveMessages(state);
        expect(show).toEqual(true);
    });

    it('if user preference, set default wont be used', () => {
        const state = {
            entities: {
                general: {
                    config: {
                        EnableJoinLeaveMessageByDefault: 'true',
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_ADVANCED_SETTINGS, Preferences.ADVANCED_FILTER_JOIN_LEAVE)]: {
                            category: Preferences.CATEGORY_ADVANCED_SETTINGS,
                            name: Preferences.ADVANCED_FILTER_JOIN_LEAVE,
                            value: 'false',
                        },

                    },
                },
            },
        } as unknown as GlobalState;

        // Defaults to show post
        const show = Selectors.shouldShowJoinLeaveMessages(state);
        expect(show).toEqual(false);
    });
});

describe('shouldShowUnreadsCategory', () => {
    test('should return value from the preference if set', () => {
        const state = {
            entities: {
                general: {
                    config: {},
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(true);
    });

    test('should fall back properly from the new preference to the old one and then to the server default', () => {
        // With the new preference set
        let state = {
            entities: {
                general: {
                    config: {
                        ExperimentalGroupUnreadChannels: 'default_off',
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, '')]: {value: JSON.stringify({unreads_at_top: 'false'})},
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(true);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'false'},
                    },
                },
            },
        });

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(false);

        // With only the old preference set
        state = {
            entities: {
                general: {
                    config: {
                        ExperimentalGroupUnreadChannels: 'default_off',
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, '')]: {value: JSON.stringify({unreads_at_top: 'true'})},
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(true);

        state = mergeObjects(state, {
            entities: {
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, '')]: {value: JSON.stringify({unreads_at_top: 'false'})},
                    },
                },
            },
        });

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(false);

        // Fall back from there to the server default
        state = {
            entities: {
                general: {
                    config: {
                        ExperimentalGroupUnreadChannels: 'default_on',
                    },
                },
                preferences: {
                    myPreferences: {},
                },
            },
        } as GlobalState;

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(true);

        state = mergeObjects(state, {
            entities: {
                general: {
                    config: {
                        ExperimentalGroupUnreadChannels: 'default_off',
                    },
                },
            },
        });

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(false);
    });

    test('should not let admins fully disable the unread section', () => {
        // With the old sidebar, setting ExperimentalGroupUnreadChannels to disabled has an effect
        const state = {
            entities: {
                general: {
                    config: {
                        ExperimentalGroupUnreadChannels: 'disabled',
                    },
                },
                preferences: {
                    myPreferences: {
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, Preferences.SHOW_UNREAD_SECTION)]: {value: 'true'},
                        [getPreferenceKey(Preferences.CATEGORY_SIDEBAR_SETTINGS, '')]: {value: JSON.stringify({unreads_at_top: 'true'})},
                    },
                },
            },
        } as GlobalState;

        expect(Selectors.shouldShowUnreadsCategory(state)).toBe(true);
    });
});
