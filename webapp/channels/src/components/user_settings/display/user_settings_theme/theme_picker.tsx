// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {Radio} from '@mattermost/compass-ui/components/radio';

import type {Theme} from 'mattermost-redux/selectors/entities/preferences';

import CustomThemeChooser from './custom_theme_chooser/custom_theme_chooser';
import PremadeThemeChooser from './premade_theme_chooser';

type Props = {
    theme: Theme;
    updateTheme: (theme: Theme) => void;
    allowCustomThemes: boolean;
    scheme?: 'light' | 'dark';
    invalid?: boolean;
};

export default function ThemePicker({theme, updateTheme, allowCustomThemes, scheme, invalid}: Props) {
    const isCustomTheme = theme.type === 'custom' || (Boolean(scheme) && !theme.type);
    const [showCustom, setShowCustom] = useState(isCustomTheme);

    // Follow the kind of theme shown when it changes outside this picker, such as a
    // custom theme saved from another session. Switching tabs alone keeps the theme type.
    useEffect(() => {
        setShowCustom(isCustomTheme);
    }, [isCustomTheme]);
    const idPrefix = scheme ? `${scheme}-` : '';
    const Group = scheme ? 'fieldset' : 'div';

    return (
        <Group className='ThemePicker'>
            {scheme && (
                <legend className='ThemePicker__heading'>
                    <FormattedMessage
                        id='user.settings.display.theme.chooseScheme'
                        defaultMessage='Choose a {scheme, select, dark {dark} other {light}} theme'
                        description='Heading for an OS theme picker. Scheme is dark for the picker used in dark mode, light otherwise.'
                        values={{scheme}}
                    />
                </legend>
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
                        onChange={() => setShowCustom(false)}
                    >
                        <FormattedMessage
                            id='user.settings.display.theme.premadeThemes'
                            defaultMessage='Premade Themes'
                        />
                    </Radio>
                    <Radio
                        id={`${idPrefix}customThemes`}
                        name={`${idPrefix}theme`}
                        value='custom'
                        checked={showCustom}
                        onChange={() => setShowCustom(true)}
                    >
                        <FormattedMessage
                            id='user.settings.display.theme.customTheme'
                            defaultMessage='Custom Theme'
                        />
                    </Radio>
                </div>
            )}
            {allowCustomThemes && showCustom ? (
                <CustomThemeChooser
                    idPrefix={idPrefix}
                    theme={theme}
                    updateTheme={updateTheme}
                />
            ) : (
                <div>
                    <br/>
                    <PremadeThemeChooser
                        idPrefix={idPrefix}
                        labelledBy={allowCustomThemes ? `${idPrefix}standardThemes` : undefined}
                        theme={theme}
                        updateTheme={updateTheme}
                    />
                </div>
            )}
        </Group>
    );
}
