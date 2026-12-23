// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useRef} from 'react';
import {useIntl} from 'react-intl';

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

const PremadeThemeChooser = ({idPrefix = '', labelledBy, theme, updateTheme, allowedThemes, scheme}: Props) => {
    const {formatMessage} = useIntl();
    const buttonRefs = useRef<Array<HTMLButtonElement | null>>([]);
    const visibleThemes = scheme ? filterThemeKeysForScheme(allowedThemes, scheme) : allowedThemes;
    const checkedIndex = visibleThemes.findIndex((k) => Preferences.THEMES[k].type === theme.type);
    const focusableIndex = Math.max(checkedIndex, 0);

    const handleKeyDown = (e: React.KeyboardEvent<HTMLButtonElement>, index: number) => {
        let step;
        if (e.key === 'ArrowRight' || e.key === 'ArrowDown') {
            step = 1;
        } else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') {
            step = -1;
        } else {
            return;
        }

        e.preventDefault();
        const nextIndex = (index + step + visibleThemes.length) % visibleThemes.length;
        updateTheme(Preferences.THEMES[visibleThemes[nextIndex]]);
        buttonRefs.current[nextIndex]?.focus();
    };

    const premadeThemes = visibleThemes.map((k, index) => {
        const premadeTheme = Preferences.THEMES[k];
        const isChecked = index === checkedIndex;
        return (
            <div
                className='premade-themes'
                key={'premade-theme-key' + k}
            >
                <button
                    ref={(button) => {
                        buttonRefs.current[index] = button;
                    }}
                    id={`${idPrefix}premadeTheme${premadeTheme.type?.replace(' ', '')}`}
                    className={`premadeThemeButton ${isChecked ? 'active' : ''}`}
                    role='radio'
                    aria-label={premadeTheme.type}
                    aria-checked={isChecked}
                    tabIndex={index === focusableIndex ? 0 : -1}
                    onClick={() => updateTheme(premadeTheme)}
                    onKeyDown={(e) => handleKeyDown(e, index)}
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
                        <div className='theme-label'>
                            <span className='theme-label__name'>{toTitleCase(premadeTheme.type || '')}</span>
                            {isChecked && (
                                <i
                                    className='icon icon-check-circle theme-label__check'
                                    aria-hidden={true}
                                />
                            )}
                        </div>
                    </label>
                </button>
            </div>
        );
    });

    return (
        <div
            id={`${idPrefix}premadeThemesSection`}
            className='row appearance-section'
            role='radiogroup'
            aria-labelledby={labelledBy}
            aria-label={labelledBy ? undefined : formatMessage({id: 'user.settings.display.theme.premadeThemes', defaultMessage: 'Premade themes'})}
        >
            <div className='premade-themes-grid'>
                {premadeThemes}
            </div>
        </div>
    );
};

export default PremadeThemeChooser;
