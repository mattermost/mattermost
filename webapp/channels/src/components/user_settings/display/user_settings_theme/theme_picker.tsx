// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepEqual from 'fast-deep-equal';
import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {Radio} from '@mattermost/compass-ui/components/radio';

import type {Theme, ThemeScheme} from 'mattermost-redux/selectors/entities/preferences';

import ExternalLink from 'components/external_link';

import CustomThemeChooser from './custom_theme_chooser/custom_theme_chooser';
import PremadeThemeChooser from './premade_theme_chooser';

type Props = {
    theme: Theme;
    updateTheme: (theme: Theme) => void;
    allowCustomThemes: boolean;
    scheme?: ThemeScheme;

    // The admin's custom Default Theme. It is listed with the premade themes, so choosing it stays in that view.
    customDefault?: Theme;
    invalid?: boolean;
};

export default function ThemePicker({theme, updateTheme, allowCustomThemes, scheme, customDefault, invalid}: Props) {
    const isCustomDefault = Boolean(customDefault) && deepEqual(theme, customDefault);
    const isCustomTheme = !isCustomDefault && (theme.type === 'custom' || (Boolean(scheme) && !theme.type));
    const [showCustom, setShowCustom] = useState(isCustomTheme);

    // Follow the kind of theme shown when it changes outside this picker, such as a
    // custom theme saved from another session. Switching tabs alone keeps the theme type.
    useEffect(() => {
        setShowCustom(isCustomTheme);
    }, [isCustomTheme]);
    const showPremade = useCallback(() => setShowCustom(false), []);
    const showCustomChooser = useCallback(() => setShowCustom(true), []);
    const idPrefix = scheme ? `${scheme}-` : '';
    const headingId = `${idPrefix}themeHeading`;

    return (
        <div
            className='ThemePicker'
            role={scheme ? 'group' : undefined}
            aria-labelledby={scheme ? headingId : undefined}
        >
            {scheme && (
                <div
                    id={headingId}
                    className='ThemePicker__heading'
                >
                    <FormattedMessage
                        id='user.settings.display.theme.chooseScheme'
                        defaultMessage='Choose a {scheme, select, dark {dark} other {light}} theme'
                        description='Heading for an OS theme picker. Scheme is dark for the picker used in dark mode, light otherwise.'
                        values={{scheme}}
                    />
                </div>
            )}
            {invalid && (
                <p role='alert'>
                    <FormattedMessage
                        id='user.settings.display.theme.selectionNoLongerAllowed'
                        defaultMessage='Your organization no longer allows your selected {scheme, select, dark {dark theme} other {light theme}}. Choose another theme to save.'
                        description='Warning in an OS theme picker when an admin policy change disallows the unsaved selection. Scheme identifies the light or dark picker.'
                        values={{scheme}}
                    />
                </p>
            )}
            {allowCustomThemes && (
                <div className='settings-radio-group-inline'>
                    <Radio
                        id={`${idPrefix}standardThemes`}
                        name={`${idPrefix}theme`}
                        value='premade'
                        checked={!showCustom}
                        onChange={showPremade}
                    >
                        <FormattedMessage
                            id='user.settings.display.theme.premadeThemes'
                            defaultMessage='Premade themes'
                        />
                    </Radio>
                    <Radio
                        id={`${idPrefix}customThemes`}
                        name={`${idPrefix}theme`}
                        value='custom'
                        checked={showCustom}
                        onChange={showCustomChooser}
                    >
                        <FormattedMessage
                            id='user.settings.display.theme.customTheme'
                            defaultMessage='Custom theme'
                        />
                    </Radio>
                </div>
            )}
            {allowCustomThemes && showCustom ? (
                <>
                    <CustomThemeChooser
                        idPrefix={idPrefix}
                        theme={theme}
                        updateTheme={updateTheme}
                    />
                    <div className='ThemePicker__otherThemes'>
                        <ExternalLink
                            id={`${idPrefix}otherThemes`}
                            href='http://docs.mattermost.com/help/settings/theme-colors.html#custom-theme-examples'
                            location='user_settings_theme'
                        >
                            <FormattedMessage
                                id='user.settings.display.theme.otherThemes'
                                defaultMessage='See other themes'
                            />
                        </ExternalLink>
                    </div>
                </>
            ) : (
                <PremadeThemeChooser
                    idPrefix={idPrefix}
                    labelledBy={allowCustomThemes ? `${idPrefix}standardThemes` : undefined}
                    theme={theme}
                    updateTheme={updateTheme}
                    scheme={scheme}
                />
            )}
        </div>
    );
}
