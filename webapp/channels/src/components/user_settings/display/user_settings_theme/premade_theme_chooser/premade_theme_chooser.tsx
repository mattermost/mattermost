// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Preferences} from 'mattermost-redux/constants';
import {filterThemeKeysForScheme} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme, ThemeKey, ThemeScheme} from 'mattermost-redux/selectors/entities/preferences';
import {changeOpacity} from 'mattermost-redux/utils/theme_utils';

import {toTitleCase} from 'utils/utils';

import ThemeThumbnail from '../theme_thumbnail';

type Props = {
    idPrefix?: string;
    labelledBy?: string;
    theme: Theme;
    updateTheme: (theme: Theme) => void;
    allowedThemes: ThemeKey[];
    scheme?: ThemeScheme;
};

function getVisibleThemes(allowedThemes: ThemeKey[], theme: Theme, scheme?: ThemeScheme): ThemeKey[] {
    if (!scheme) {
        return allowedThemes;
    }

    const keysForScheme = filterThemeKeysForScheme(allowedThemes, scheme);
    const selected = theme.type?.toLowerCase();

    // A theme chosen before this section existed can belong to the other scheme.
    // Keep it listed until another is picked, so the section shows what is in use.
    return allowedThemes.filter((key) => keysForScheme.includes(key) || key === selected);
}

const PremadeThemeChooser = ({idPrefix = '', labelledBy, theme, updateTheme, allowedThemes, scheme}: Props) => {
    const premadeThemes = getVisibleThemes(allowedThemes, theme, scheme).map((k) => {
        const premadeTheme = Preferences.THEMES[k];
        const activeClass = premadeTheme.type === theme.type ? 'active' : '';
        return (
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
            </div>
        );
    });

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
