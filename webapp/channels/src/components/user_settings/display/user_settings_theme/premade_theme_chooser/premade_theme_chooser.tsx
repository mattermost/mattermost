// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Preferences} from 'mattermost-redux/constants';
import type {Theme, ThemeKey} from 'mattermost-redux/selectors/entities/preferences';
import {changeOpacity} from 'mattermost-redux/utils/theme_utils';

import {toTitleCase} from 'utils/utils';

import ThemeThumbnail from '../theme_thumbnail';

type Props = {
    idPrefix?: string;
    labelledBy?: string;
    theme: Theme;
    updateTheme: (theme: Theme) => void;
    allowedThemes: string[];
};

const PremadeThemeChooser = ({idPrefix = '', labelledBy, theme, updateTheme, allowedThemes = []}: Props) => {
    const premadeThemes = [];
    const hasAllowedThemes = allowedThemes.length > 0;

    for (const k in Preferences.THEMES) {
        if (Object.hasOwn(Preferences.THEMES, k)) {
            if (hasAllowedThemes && !allowedThemes.includes(k)) {
                continue;
            }

            const premadeTheme: Theme = Object.assign({}, Preferences.THEMES[k as ThemeKey]);

            let activeClass = '';
            if (premadeTheme.type === theme.type) {
                activeClass = 'active';
            }

            premadeThemes.push(
                <div
                    className='col-xs-6 col-sm-3 premade-themes'
                    key={'premade-theme-key' + k}
                >
                    <button
                        id={`${idPrefix}premadeTheme${premadeTheme.type?.replace(' ', '')}`}
                        className={`premadeThemeButton ${activeClass}`}
                        aria-label={premadeTheme.type}
                        aria-pressed={premadeTheme.type === theme.type}
                        onClick={() => updateTheme(premadeTheme)}
                    >
                        <label>
                            <ThemeThumbnail
                                themeKey={idPrefix + k}
                                themeName={premadeTheme.type}
                                sidebarBg={premadeTheme.sidebarBg}
                                sidebarText={changeOpacity(premadeTheme.sidebarText, 0.48)}
                                sidebarUnreadText={premadeTheme.sidebarUnreadText}
                                onlineIndicator={premadeTheme.onlineIndicator}
                                awayIndicator={premadeTheme.awayIndicator}
                                dndIndicator={premadeTheme.dndIndicator}
                                centerChannelColor={changeOpacity(premadeTheme.centerChannelColor, 0.16)}
                                centerChannelBg={premadeTheme.centerChannelBg}
                                newMessageSeparator={premadeTheme.newMessageSeparator}
                                buttonBg={premadeTheme.buttonBg}
                            />
                            <div className='theme-label'>{toTitleCase(premadeTheme.type || '')}</div>
                        </label>
                    </button>
                </div>,
            );
        }
    }

    return (
        <div
            id={`${idPrefix}premadeThemesSection`}
            className='row appearance-section'
            aria-labelledby={labelledBy}
        >
            <div className='clearfix'>
                {premadeThemes}
            </div>
        </div>
    );
};

export default PremadeThemeChooser;
