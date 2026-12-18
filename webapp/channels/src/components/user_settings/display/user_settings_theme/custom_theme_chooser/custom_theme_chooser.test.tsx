// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {Preferences} from 'mattermost-redux/constants';

import CustomThemeChooser from 'components/user_settings/display/user_settings_theme/custom_theme_chooser/custom_theme_chooser';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

describe('components/user_settings/display/CustomThemeChooser', () => {
    const baseProps = {
        theme: Preferences.THEMES.denim,
        updateTheme: jest.fn(),
    };

    it('should create a custom theme when the code theme changes', async () => {
        renderWithContext(
            <CustomThemeChooser {...baseProps}/>,
        );

        const codeThemeSelect = screen.getByRole('combobox', {name: 'Code Theme'});
        await userEvent.selectOptions(codeThemeSelect, 'monokai');

        expect(baseProps.updateTheme).toHaveBeenCalledTimes(1);
        expect(baseProps.updateTheme).toHaveBeenCalledWith({
            ...baseProps.theme,
            type: 'custom',
            codeTheme: 'monokai',
        });
    });

    it('should show the code theme preview when the code theme select gets keyboard focus', async () => {
        renderWithContext(
            <CustomThemeChooser {...baseProps}/>,
        );

        expect(screen.queryByRole('img', {name: 'GitHub code theme preview'})).not.toBeInTheDocument();

        act(() => screen.getByRole('button', {name: 'Link and Button Styles'}).focus());
        await userEvent.tab({shift: true});

        expect(screen.getByRole('combobox', {name: 'Code Theme'})).toHaveFocus();

        // WithTooltip mounts at opacity 0 during fade-in; wait until visible.
        await waitFor(() => {
            expect(screen.getByRole('img', {name: 'GitHub code theme preview'})).toBeVisible();
        });
    });

    it('should name each color picker button after its setting', () => {
        renderWithContext(
            <CustomThemeChooser {...baseProps}/>,
        );

        expect(screen.getByRole('button', {name: `Choose Sidebar BG color, current ${baseProps.theme.sidebarBg}`})).toHaveAttribute('aria-expanded', 'false');
        expect(screen.getByRole('button', {name: `Choose Button BG color, current ${baseProps.theme.buttonBg}`})).toHaveAttribute('aria-expanded', 'false');
    });
});

