// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepEqual from 'fast-deep-equal';
import React from 'react';
import {useIntl} from 'react-intl';

import {Preferences} from 'mattermost-redux/constants';
import {filterThemeKeysForScheme, getThemeScheme} from 'mattermost-redux/selectors/entities/preferences';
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

    // The admin's Default Theme when it is a custom theme. Users can always pick it.
    customDefault?: Theme;
};

const PremadeThemeChooser = ({idPrefix = '', labelledBy, theme, updateTheme, allowedThemes, scheme, customDefault}: Props) => {
    const intl = useIntl();
    const visibleThemes = scheme ? filterThemeKeysForScheme(allowedThemes, scheme) : allowedThemes;
    const premadeThemes = visibleThemes.map((k) => {
        const premadeTheme = Preferences.THEMES[k];
        const activeClass = premadeTheme.type === theme.type ? 'active' : '';
        return (
            <div
                className='premade-themes'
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

    if (customDefault && (!scheme || getThemeScheme(customDefault) === scheme)) {
        const name = intl.formatMessage({
            id: 'user.settings.display.theme.customDefaultName',
            defaultMessage: 'Organization theme',
            description: "Name under the thumbnail of the organization's custom default theme in the premade theme list of Settings > Display > Theme.",
        });
        const active = deepEqual(customDefault, theme);
        premadeThemes.push(
            <div
                className='premade-themes'
                key='premade-theme-key-custom-default'
            >
                <button
                    id={`${idPrefix}premadeThemeCustomDefault`}
                    className={`premadeThemeButton ${active ? 'active' : ''}`}
                    aria-label={name}
                    aria-pressed={active}
                    onClick={() => updateTheme(customDefault)}
                >
                    <label>
                        <ThemeThumbnail
                            themeKey={`${idPrefix}customDefault`}
                            themeName={name}
                            sidebarBg={customDefault.sidebarBg}
                            sidebarText={changeOpacity(customDefault.sidebarText, 0.48)}
                            sidebarUnreadText={customDefault.sidebarUnreadText}
                            onlineIndicator={customDefault.onlineIndicator}
                            awayIndicator={customDefault.awayIndicator}
                            dndIndicator={customDefault.dndIndicator}
                            centerChannelColor={changeOpacity(customDefault.centerChannelColor, 0.16)}
                            centerChannelBg={customDefault.centerChannelBg}
                            newMessageSeparator={customDefault.newMessageSeparator}
                            buttonBg={customDefault.buttonBg}
                        />
                        <div className='theme-label'>{name}</div>
                    </label>
                </button>
            </div>,
        );
    }

    return (
        <div
            id={`${idPrefix}premadeThemesSection`}
            className='row appearance-section'
            aria-labelledby={labelledBy}
        >
            <div className='premade-themes-grid'>
                {premadeThemes}
            </div>
        </div>
    );
};

export default PremadeThemeChooser;
