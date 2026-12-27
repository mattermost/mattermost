// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import type {ComponentProps} from 'react';

import {Preferences} from 'mattermost-redux/constants';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import PremadeThemeChooser from './index';

const allThemeKeys = Object.keys(Preferences.THEMES);

const renderChooser = (allowedThemes?: string, props: Partial<ComponentProps<typeof PremadeThemeChooser>> = {}) => {
    return renderWithContext(
        <PremadeThemeChooser
            theme={Preferences.THEMES.denim}
            updateTheme={jest.fn()}
            {...props}
        />,
        {
            entities: {
                general: {
                    config: allowedThemes === undefined ? {} : {AllowedThemes: allowedThemes},
                },
            },
        },
    );
};

const offeredThemes = () => screen.getAllByRole('radio').map((button) => button.getAttribute('aria-label'));

const StatefulChooser = ({updateTheme}: {updateTheme: (theme: Theme) => void}) => {
    const [theme, setTheme] = useState<Theme>(Preferences.THEMES.denim);
    return (
        <PremadeThemeChooser
            theme={theme}
            scheme='light'
            updateTheme={(newTheme) => {
                setTheme(newTheme);
                updateTheme(newTheme);
            }}
        />
    );
};

describe('components/user_settings/display/premade_theme_chooser', () => {
    test('renders every premade theme when ThemeSettings.AllowedThemes is unset', () => {
        renderChooser();

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(allThemeKeys.length);
    });

    test('renders every premade theme when ThemeSettings.AllowedThemes is empty', () => {
        renderChooser('');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(allThemeKeys.length);
    });

    test('renders only the themes listed in ThemeSettings.AllowedThemes', () => {
        renderChooser('denim,onyx');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(2);
        expect(screen.getByText('Denim')).toBeInTheDocument();
        expect(screen.getByText('Onyx')).toBeInTheDocument();
        expect(screen.queryByText('Sapphire')).not.toBeInTheDocument();
        expect(screen.queryByText('Quartz')).not.toBeInTheDocument();
        expect(screen.queryByText('Indigo')).not.toBeInTheDocument();
    });

    test('enforces a single allowed theme regardless of case or unrecognized entries', () => {
        renderChooser('unknown, OnYx');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(1);
        expect(screen.getByText('Onyx')).toBeInTheDocument();
        expect(screen.queryByText('Denim')).not.toBeInTheDocument();
    });

    test('offers the default theme rather than an empty picker for an old invalid list', () => {
        renderChooser('unknown');
        expect(screen.getAllByRole('radio')).toHaveLength(1);
        expect(screen.getByRole('radio', {name: 'Denim', checked: true})).toBeVisible();
    });

    test('ignores the whitespace surrounding the themes listed in ThemeSettings.AllowedThemes', () => {
        renderChooser(' denim , onyx ');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(2);
        expect(screen.getByText('Denim')).toBeInTheDocument();
        expect(screen.getByText('Onyx')).toBeInTheDocument();
        expect(screen.queryByText('Sapphire')).not.toBeInTheDocument();
    });

    test('ignores the empty entries in ThemeSettings.AllowedThemes', () => {
        renderChooser('onyx,,');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(1);
        expect(screen.getByText('Onyx')).toBeInTheDocument();
        expect(screen.queryByText('Denim')).not.toBeInTheDocument();
    });

    test('renders every premade theme when ThemeSettings.AllowedThemes is only whitespace', () => {
        renderChooser(' , ');

        expect(document.querySelectorAll('.premade-themes')).toHaveLength(allThemeKeys.length);
    });

    test.each([
        ['light', ['Denim', 'Sapphire', 'Quartz']],
        ['dark', ['Indigo', 'Onyx']],
    ] as const)('offers only the %s themes to the %s picker', (scheme, expected) => {
        renderChooser(undefined, {scheme, theme: Preferences.THEMES[scheme === 'dark' ? 'onyx' : 'denim']});

        expect(offeredThemes()).toEqual(expected);
    });

    test('never lists a theme from the other scheme, even the one in use', () => {
        renderChooser(undefined, {scheme: 'dark', theme: Preferences.THEMES.quartz});

        expect(offeredThemes()).toEqual(['Indigo', 'Onyx']);
        expect(screen.queryByRole('radio', {checked: true})).not.toBeInTheDocument();
    });

    test('offers only the scheme’s themes to a picker showing a custom theme', () => {
        renderChooser(undefined, {scheme: 'light', theme: {...Preferences.THEMES.onyx, type: 'custom'}});

        expect(offeredThemes()).toEqual(['Denim', 'Sapphire', 'Quartz']);
    });

    test('drops a theme the administrator no longer allows from the other scheme', () => {
        renderChooser('denim,indigo', {scheme: 'dark', theme: Preferences.THEMES.quartz});

        expect(offeredThemes()).toEqual(['Indigo']);
    });

    test('falls back to the allowed themes when the list has none of the scheme', () => {
        renderChooser('denim,quartz', {scheme: 'dark', theme: Preferences.THEMES.denim});

        expect(offeredThemes()).toEqual(['Denim', 'Quartz']);
    });

    test('exposes the premade themes as a labelled radio group with a visible check on the selected theme', () => {
        renderChooser(undefined, {scheme: 'light', theme: Preferences.THEMES.sapphire});

        expect(screen.getByRole('radiogroup', {name: 'Premade themes'})).toBeVisible();

        const sapphire = screen.getByRole('radio', {name: 'Sapphire'});
        expect(sapphire).toBeChecked();
        expect(sapphire.querySelector('.theme-label__check')).toBeVisible();

        for (const name of ['Denim', 'Quartz']) {
            const radio = screen.getByRole('radio', {name});
            expect(radio).not.toBeChecked();
            expect(radio.querySelector('.theme-label__check')).not.toBeInTheDocument();
        }
    });

    test('names the radio group after the element passed as its label', () => {
        renderWithContext(
            <>
                <span id='premadeLabel'>{'Light themes'}</span>
                <PremadeThemeChooser
                    labelledBy='premadeLabel'
                    theme={Preferences.THEMES.denim}
                    updateTheme={jest.fn()}
                />
            </>,
        );

        expect(screen.getByRole('radiogroup', {name: 'Light themes'})).toBeVisible();
    });

    test('keeps only the selected theme in the tab order', async () => {
        renderChooser(undefined, {scheme: 'light', theme: Preferences.THEMES.quartz});

        await userEvent.tab();

        expect(screen.getByRole('radio', {name: 'Quartz'})).toHaveFocus();
        expect(screen.getByRole('radio', {name: 'Denim'})).toHaveAttribute('tabindex', '-1');
        expect(screen.getByRole('radio', {name: 'Sapphire'})).toHaveAttribute('tabindex', '-1');
    });

    test('makes the first theme reachable by keyboard when none is selected', async () => {
        renderChooser(undefined, {scheme: 'light', theme: {...Preferences.THEMES.denim, type: 'custom'}});

        await userEvent.tab();

        expect(screen.getByRole('radio', {name: 'Denim'})).toHaveFocus();
        expect(screen.queryByRole('radio', {checked: true})).not.toBeInTheDocument();
    });

    test('moves focus and selection with the arrow keys, wrapping at both ends', async () => {
        const updateTheme = jest.fn();
        renderWithContext(<StatefulChooser updateTheme={updateTheme}/>);

        await userEvent.tab();
        await userEvent.keyboard('{ArrowRight}');

        expect(screen.getByRole('radio', {name: 'Sapphire'})).toHaveFocus();
        expect(screen.getByRole('radio', {name: 'Sapphire'})).toBeChecked();
        expect(updateTheme).toHaveBeenLastCalledWith(Preferences.THEMES.sapphire);

        await userEvent.keyboard('{ArrowDown}{ArrowDown}');

        expect(screen.getByRole('radio', {name: 'Denim'})).toHaveFocus();
        expect(screen.getByRole('radio', {name: 'Denim'})).toBeChecked();

        await userEvent.keyboard('{ArrowLeft}');

        expect(screen.getByRole('radio', {name: 'Quartz'})).toHaveFocus();
        expect(screen.getByRole('radio', {name: 'Quartz'})).toBeChecked();

        await userEvent.keyboard('{ArrowUp}');

        expect(screen.getByRole('radio', {name: 'Sapphire'})).toBeChecked();
        expect(updateTheme).toHaveBeenCalledTimes(5);
    });

    test('selects a theme on click', async () => {
        const updateTheme = jest.fn();
        renderWithContext(<StatefulChooser updateTheme={updateTheme}/>);

        await userEvent.click(screen.getByRole('radio', {name: 'Quartz'}));

        expect(updateTheme).toHaveBeenCalledWith(Preferences.THEMES.quartz);
        expect(screen.getByRole('radio', {name: 'Quartz'})).toBeChecked();
        expect(screen.getByRole('radio', {name: 'Denim'})).not.toBeChecked();
    });
});
