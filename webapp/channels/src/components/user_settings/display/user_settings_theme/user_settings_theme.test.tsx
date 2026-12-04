// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import type {ComponentProps} from 'react';

import {Preferences} from 'mattermost-redux/constants';

import {renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {applyTheme, applyThemeStyles} from 'utils/utils';

import UserSettingsTheme from './user_settings_theme';

jest.mock('utils/utils', () => ({
    applyTheme: jest.fn(),
    applyThemeStyles: jest.fn(),
    toTitleCase: jest.fn(),
    a11yFocus: jest.fn(),
}));

describe('components/user_settings/display/user_settings_theme/user_settings_theme', () => {
    const requiredProps: ComponentProps<typeof UserSettingsTheme> = {
        theme: Preferences.THEMES.denim,
        manualTheme: Preferences.THEMES.denim,
        lightTheme: Preferences.THEMES.sapphire,
        darkTheme: Preferences.THEMES.onyx,
        syncEnabled: false,
        systemDarkMode: false,
        currentTeamId: 'teamId',
        selected: false,
        updateSection: jest.fn(),
        setRequireConfirm: jest.fn(),
        actions: {
            saveTheme: jest.fn().mockResolvedValue({data: true}),
            deleteTeamSpecificThemes: jest.fn().mockResolvedValue({data: true}),
            saveSystemThemePreferences: jest.fn().mockResolvedValue({data: true}),
        },
        allowCustomThemes: true,
        showAllTeamsCheckbox: true,
        applyToAllTeams: true,
        areAllSectionsInactive: false,
    };

    beforeEach(() => {
        jest.clearAllMocks();
    });

    it('should saveTheme', async () => {
        const props = {
            ...requiredProps,
            selected: true,
        };

        renderWithContext(
            <UserSettingsTheme {...props}/>,
        );

        // Click the Save button to trigger submitTheme
        const saveButton = screen.getByText('Save');
        await userEvent.click(saveButton);

        await waitFor(() => {
            expect(requiredProps.setRequireConfirm).toHaveBeenCalledWith(false);
        });

        expect(requiredProps.updateSection).toHaveBeenCalledWith('');
        expect(requiredProps.actions.saveTheme).toHaveBeenCalled();
    });

    it('should show premade themes when custom themes are disabled', () => {
        const props = {
            ...requiredProps,
            selected: true,
            allowCustomThemes: false,
        };

        renderWithContext(
            <UserSettingsTheme {...props}/>,
        );

        // Premade theme chooser should still be rendered
        expect(screen.getByText('Save')).toBeInTheDocument();
        expect(screen.queryByLabelText('Premade Themes')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('Custom Theme')).not.toBeInTheDocument();

        // The premade themes should be visible (theme thumbnails are rendered)
        const premadeThemes = document.querySelectorAll('.premade-themes');
        expect(premadeThemes.length).toBeGreaterThan(0);
    });

    it('should switch between premade and custom theme radios', async () => {
        const props = {
            ...requiredProps,
            selected: true,
        };

        renderWithContext(
            <UserSettingsTheme {...props}/>,
        );

        const premadeRadio = screen.getByLabelText('Premade Themes');
        const customRadio = screen.getByLabelText('Custom Theme');

        expect(premadeRadio).toBeChecked();
        expect(customRadio).not.toBeChecked();
        expect(document.querySelectorAll('.premade-themes').length).toBeGreaterThan(0);

        await userEvent.click(customRadio);

        expect(customRadio).toBeChecked();
        expect(premadeRadio).not.toBeChecked();
        expect(document.getElementById('customThemesSection')).toBeInTheDocument();
        expect(document.querySelectorAll('.premade-themes').length).toBe(0);

        await userEvent.click(premadeRadio);

        expect(premadeRadio).toBeChecked();
        expect(document.querySelectorAll('.premade-themes').length).toBeGreaterThan(0);
    });

    it('should deleteTeamSpecificThemes if applyToAllTeams is enabled', async () => {
        const props = {
            ...requiredProps,
            selected: true,
            actions: {
                saveTheme: jest.fn().mockResolvedValue({data: true}),
                deleteTeamSpecificThemes: jest.fn().mockResolvedValue({data: true}),
                saveSystemThemePreferences: jest.fn(),
            },
        };

        renderWithContext(
            <UserSettingsTheme {...props}/>,
        );

        // The applyToAllTeams checkbox should be checked by default (from props)
        const checkbox = screen.getByRole('checkbox', {name: 'Apply new theme to all my teams'});
        expect(checkbox).toBeChecked();

        // Click Save to trigger submitTheme
        const saveButton = screen.getByText('Save');
        await userEvent.click(saveButton);

        await waitFor(() => {
            expect(props.actions.deleteTeamSpecificThemes).toHaveBeenCalled();
        });
    });

    const syncCheckbox = () => screen.getByRole('checkbox', {name: 'Sync with OS appearance'});
    const lightPicker = () => within(screen.getByRole('group', {name: 'Choose a light theme'}));
    const darkPicker = () => within(screen.getByRole('group', {name: 'Choose a dark theme'}));

    it('saves independent themes across teams and previews only the active scheme', async () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
            />,
        );

        expect(syncCheckbox()).not.toBeChecked();
        expect(syncCheckbox()).toHaveAccessibleDescription(/Your OS is currently set to light/);
        await userEvent.click(syncCheckbox());
        expect(applyThemeStyles).toHaveBeenLastCalledWith(requiredProps.lightTheme);
        expect(screen.queryByRole('checkbox', {name: /all my teams/})).not.toBeInTheDocument();

        await userEvent.click(lightPicker().getByRole('button', {name: 'Indigo'}));
        expect(applyThemeStyles).toHaveBeenLastCalledWith(Preferences.THEMES.indigo);
        jest.mocked(applyThemeStyles).mockClear();
        await userEvent.click(darkPicker().getByRole('button', {name: 'Quartz'}));
        expect(applyThemeStyles).not.toHaveBeenCalled();
        expect(applyTheme).not.toHaveBeenCalled();
        expect(lightPicker().getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        expect(darkPicker().getByRole('button', {name: 'Quartz', pressed: true})).toBeVisible();
        expect(requiredProps.actions.saveSystemThemePreferences).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, light: Preferences.THEMES.indigo, dark: Preferences.THEMES.quartz});
        expect(requiredProps.actions.saveTheme).not.toHaveBeenCalled();
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
    });

    it('keeps both custom pickers independently labelled and editable', async () => {
        const {container} = renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
                systemDarkMode={true}
            />,
        );
        expect(syncCheckbox()).toHaveAccessibleDescription(/Your OS is currently set to dark/);
        await userEvent.click(lightPicker().getByRole('radio', {name: 'Custom Theme'}));
        expect(darkPicker().getByRole('radio', {name: 'Premade Themes'})).toBeChecked();
        await userEvent.click(darkPicker().getByRole('radio', {name: 'Custom Theme'}));
        expect(lightPicker().getByRole('radio', {name: 'Custom Theme'})).toBeChecked();
        const ids = Array.from(container.querySelectorAll('[id]'), (node) => node.id);
        expect(new Set(ids).size).toBe(ids.length);

        await userEvent.click(lightPicker().getByRole('button', {name: /Center Channel Styles/}));
        await userEvent.selectOptions(lightPicker().getByRole('combobox', {name: 'Code Theme'}), 'monokai');
        expect(applyTheme).not.toHaveBeenCalled();
        await userEvent.click(darkPicker().getByRole('button', {name: /Center Channel Styles/}));
        await userEvent.selectOptions(darkPicker().getByRole('combobox', {name: 'Code Theme'}), 'github');
        const light = {...requiredProps.lightTheme, codeTheme: 'monokai', type: 'custom'};
        const dark = {...requiredProps.darkTheme, codeTheme: 'github', type: 'custom'};
        expect(applyTheme).toHaveBeenLastCalledWith(dark, true);
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, light, dark});
    });

    it('respects disabled custom themes and the administrator’s allowed list in both pickers', () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
                allowCustomThemes={false}
            />,
            {entities: {general: {config: {AllowedThemes: 'denim,onyx'}}}},
        );
        for (const picker of [lightPicker(), darkPicker()]) {
            expect(picker.queryByRole('radio', {name: 'Custom Theme'})).not.toBeInTheDocument();
            expect(picker.getByRole('button', {name: 'Onyx'})).toBeVisible();
            expect(picker.getByRole('button', {name: 'Denim'})).toBeVisible();
            expect(picker.queryByRole('button', {name: 'Quartz'})).not.toBeInTheDocument();
        }
    });

    it('returns to the manual team theme when disabling sync without rewriting any overrides', async () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
                theme={requiredProps.darkTheme}
                systemDarkMode={true}
                applyToAllTeams={false}
            />,
        );
        await userEvent.click(syncCheckbox());
        expect(screen.getByRole('checkbox', {name: /all my teams/})).not.toBeChecked();
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.manualTheme, true);
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: false});
        expect(requiredProps.actions.saveTheme).not.toHaveBeenCalled();
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
    });

    it('saves an explicitly changed global manual theme together with disabling sync', async () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
            />,
        );
        await userEvent.click(syncCheckbox());
        await userEvent.click(screen.getByRole('button', {name: 'Quartz'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: false, manual: Preferences.THEMES.quartz, teamId: ''});
        expect(requiredProps.actions.saveTheme).not.toHaveBeenCalled();
        await waitFor(() => expect(requiredProps.actions.deleteTeamSpecificThemes).toHaveBeenCalledTimes(1));
    });

    it.each([true, false])('saves a scope-only change to all teams: %s when disabling sync', async (allTeams) => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
                applyToAllTeams={!allTeams}
            />,
        );
        await userEvent.click(syncCheckbox());
        await userEvent.click(screen.getByRole('checkbox', {name: /all my teams/}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({
            enabled: false,
            manual: requiredProps.manualTheme,
            teamId: allTeams ? '' : requiredProps.currentTeamId,
        });
        expect(requiredProps.actions.deleteTeamSpecificThemes).toHaveBeenCalledTimes(allTeams ? 1 : 0);
    });

    it('does not write or delete a team override when disabling sync fails', async () => {
        const save = jest.fn().mockResolvedValue({error: new Error('offline')});
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
                applyToAllTeams={false}
                theme={requiredProps.lightTheme}
                actions={{...requiredProps.actions, saveSystemThemePreferences: save}}
            />,
        );
        await userEvent.click(syncCheckbox());
        await userEvent.click(screen.getByRole('button', {name: 'Quartz'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText('Could not save your theme settings. Try again.')).toBeVisible();
        expect(save).toHaveBeenCalledWith({enabled: false, manual: Preferences.THEMES.quartz, teamId: 'teamId'});
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.lightTheme, true);
        expect(requiredProps.actions.saveTheme).not.toHaveBeenCalled();
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
    });

    it('restores the latest effective theme on cancel and on close', async () => {
        function Settings({dark}: {dark: boolean}) {
            const [selected, setSelected] = useState(true);
            return (
                <UserSettingsTheme
                    {...requiredProps}
                    syncEnabled={true}
                    theme={dark ? requiredProps.darkTheme : requiredProps.lightTheme}
                    systemDarkMode={dark}
                    selected={selected}
                    updateSection={(section) => setSelected(section === 'theme')}
                />
            );
        }

        const {rerender, unmount} = renderWithContext(<Settings dark={false}/>);
        await userEvent.click(darkPicker().getByRole('button', {name: 'Quartz'}));
        rerender(<Settings dark={true}/>);
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.quartz, true));

        await userEvent.click(screen.getByRole('button', {name: 'Cancel'}));
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.darkTheme, true);
        await userEvent.click(screen.getByRole('button', {name: /Edit/}));
        expect(darkPicker().getByRole('button', {name: 'Onyx', pressed: true})).toBeVisible();
        await userEvent.click(syncCheckbox());
        unmount();
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.darkTheme, true);
        expect(requiredProps.actions.saveSystemThemePreferences).not.toHaveBeenCalled();
        expect(requiredProps.actions.saveTheme).not.toHaveBeenCalled();
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
    });

    it('restores the effective theme on save failure and lets the user retry', async () => {
        const save = jest.fn().mockResolvedValueOnce({error: new Error('offline')}).mockResolvedValue({data: true});
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                actions={{...requiredProps.actions, saveSystemThemePreferences: save}}
            />,
        );
        await userEvent.click(syncCheckbox());
        await userEvent.click(lightPicker().getByRole('button', {name: 'Indigo'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText('Could not save your theme settings. Try again.')).toBeVisible();
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.theme, false);
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
        expect(requiredProps.updateSection).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(save).toHaveBeenLastCalledWith({enabled: true, light: Preferences.THEMES.indigo, dark: requiredProps.darkTheme});
        expect(requiredProps.updateSection).toHaveBeenCalledWith('');
    });
});
