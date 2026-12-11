// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import type {ComponentProps} from 'react';

import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import {Preferences} from 'mattermost-redux/constants';

import {act, renderWithContext, screen, userEvent, waitFor, within} from 'tests/react_testing_utils';
import {applyTheme} from 'utils/utils';

import UserSettingsTheme from './user_settings_theme';

import ConnectedUserSettingsTheme from './index';

jest.mock('utils/utils', () => ({
    applyTheme: jest.fn(),
    toTitleCase: jest.fn(),
    a11yFocus: jest.fn(),
}));

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    ...jest.requireActual('@mattermost/shared/utils/user_agent'),
    isDesktopApp: jest.fn(),
}));

describe('components/user_settings/display/user_settings_theme/user_settings_theme', () => {
    const requiredProps: ComponentProps<typeof UserSettingsTheme> = {
        theme: Preferences.THEMES.denim,
        manualTheme: Preferences.THEMES.denim,
        lightTheme: Preferences.THEMES.sapphire,
        darkTheme: Preferences.THEMES.onyx,
        savedLightTheme: Preferences.THEMES.sapphire,
        savedDarkTheme: Preferences.THEMES.onyx,
        syncEnabled: false,
        systemDarkMode: false,
        hasManualTheme: true,
        currentTeamId: 'teamId',
        currentUserId: 'userId',
        allowedThemeKeys: ['denim', 'onyx', 'quartz', 'sapphire', 'indigo'],
        selected: false,
        updateSection: jest.fn(),
        setRequireConfirm: jest.fn(),
        actions: {
            saveTheme: jest.fn().mockResolvedValue({data: true}),
            deleteTeamSpecificThemes: jest.fn().mockResolvedValue({data: true}),
            saveSystemThemePreferences: jest.fn().mockResolvedValue({data: true}),
            notifySaveFailed: jest.fn(),
        },
        allowCustomThemes: true,
        showAllTeamsCheckbox: true,
        applyToAllTeams: true,
        areAllSectionsInactive: false,
    };

    beforeEach(() => {
        jest.clearAllMocks();
        jest.mocked(isDesktopApp).mockReturnValue(false);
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
        expect(screen.queryByLabelText('Premade themes')).not.toBeInTheDocument();
        expect(screen.queryByLabelText('Custom theme')).not.toBeInTheDocument();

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

        const premadeRadio = screen.getByLabelText('Premade themes');
        const customRadio = screen.getByLabelText('Custom theme');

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

    it('follows a remote switch between premade and custom themes in the open picker', () => {
        const props = {...requiredProps, selected: true, manualTheme: Preferences.THEMES.onyx};
        const {rerender} = renderWithContext(<UserSettingsTheme {...props}/>);
        expect(screen.getByLabelText('Premade themes')).toBeChecked();

        const customTheme = {...Preferences.THEMES.onyx, type: 'custom' as const, sidebarBg: '#aa0000'};
        rerender(
            <UserSettingsTheme
                {...props}
                manualTheme={customTheme}
            />,
        );
        expect(screen.getByLabelText('Custom theme')).toBeChecked();
        expect(document.getElementById('customThemesSection')).toBeInTheDocument();

        rerender(
            <UserSettingsTheme
                {...props}
                manualTheme={Preferences.THEMES.indigo}
            />,
        );
        expect(screen.getByLabelText('Premade themes')).toBeChecked();
        expect(screen.getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
    });

    it('should deleteTeamSpecificThemes if applyToAllTeams is enabled', async () => {
        const props = {
            ...requiredProps,
            selected: true,
            actions: {
                ...requiredProps.actions,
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
    const presets = (idPrefix: string) => Array.from(
        document.getElementById(`${idPrefix}premadeThemesSection`)!.querySelectorAll('button'),
        (button) => button.getAttribute('aria-label'),
    );

    it('saves independent themes across teams and previews only the active scheme', async () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
            />,
        );

        expect(syncCheckbox()).not.toBeChecked();
        expect(syncCheckbox()).toHaveAccessibleDescription(/Your operating system is currently set to light/);
        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.lightTheme, true);
        expect(screen.queryByRole('checkbox', {name: /all my teams/})).not.toBeInTheDocument();

        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.quartz, true);
        jest.mocked(applyTheme).mockClear();
        await userEvent.click(darkPicker().getByRole('button', {name: 'Indigo'}));
        expect(applyTheme).not.toHaveBeenCalled();
        expect(lightPicker().getByRole('button', {name: 'Quartz', pressed: true})).toBeVisible();
        expect(darkPicker().getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        expect(requiredProps.actions.saveSystemThemePreferences).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(requiredProps.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, light: Preferences.THEMES.quartz, dark: Preferences.THEMES.indigo});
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
        expect(syncCheckbox()).toHaveAccessibleDescription(/Your operating system is currently set to dark/);
        await userEvent.click(lightPicker().getByRole('radio', {name: 'Custom theme'}));
        expect(darkPicker().getByRole('radio', {name: 'Premade themes'})).toBeChecked();
        await userEvent.click(darkPicker().getByRole('radio', {name: 'Custom theme'}));
        expect(lightPicker().getByRole('radio', {name: 'Custom theme'})).toBeChecked();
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
            expect(picker.queryByRole('radio', {name: 'Custom theme'})).not.toBeInTheDocument();
            expect(picker.queryByRole('button', {name: 'Quartz'})).not.toBeInTheDocument();
        }
        expect(lightPicker().getByRole('button', {name: 'Denim'})).toBeVisible();
        expect(lightPicker().queryByRole('button', {name: 'Onyx'})).not.toBeInTheDocument();
        expect(darkPicker().getByRole('button', {name: 'Onyx'})).toBeVisible();
        expect(darkPicker().queryByRole('button', {name: 'Denim'})).not.toBeInTheDocument();
    });

    it('offers each scheme only its own presets', () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
                syncEnabled={true}
            />,
        );

        expect(presets('light-')).toEqual(['Denim', 'Sapphire', 'Quartz']);
        expect(presets('dark-')).toEqual(['Indigo', 'Onyx']);
    });

    it('lists every allowed preset in the single picker shown when sync is off', () => {
        renderWithContext(
            <UserSettingsTheme
                {...requiredProps}
                selected={true}
            />,
        );
        expect(presets('')).toEqual(['Denim', 'Sapphire', 'Quartz', 'Indigo', 'Onyx']);
    });

    it('selects and previews an allowed fallback when a fresh account enables sync on a dark device', async () => {
        renderWithContext(
            <ConnectedUserSettingsTheme
                selected={true}
                areAllSectionsInactive={false}
                updateSection={jest.fn()}
                allowCustomThemes={false}
            />,
            {entities: {general: {systemDarkMode: true, config: {AllowedThemes: 'denim', AllowCustomThemes: 'false'}}}},
        );
        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.denim, true);
        for (const picker of [lightPicker(), darkPicker()]) {
            expect(picker.getByRole('button', {name: 'Denim', pressed: true})).toBeVisible();
            expect(picker.queryByRole('button', {name: 'Onyx'})).not.toBeInTheDocument();
        }
    });

    it('carries a dark manual theme into the dark slot when sync is turned on', async () => {
        const manual = {user_id: 'userId', category: 'theme', name: '', value: JSON.stringify(Preferences.THEMES.indigo)};
        renderWithContext(
            <ConnectedUserSettingsTheme
                selected={true}
                areAllSectionsInactive={false}
                updateSection={jest.fn()}
                allowCustomThemes={true}
            />,
            {entities: {preferences: {myPreferences: {'theme--': manual}}}},
        );
        await userEvent.click(syncCheckbox());
        expect(lightPicker().getByRole('button', {name: 'Denim', pressed: true})).toBeVisible();
        expect(darkPicker().getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        expect(lightPicker().queryByRole('button', {name: 'Indigo'})).not.toBeInTheDocument();
    });

    it('revalidates an active draft when the allowed built-ins change and keeps a valid edit in the other slot', async () => {
        const props = {...requiredProps, selected: true, syncEnabled: true, theme: requiredProps.lightTheme};
        const {rerender, updateStoreState} = renderWithContext(<UserSettingsTheme {...props}/>);
        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        await userEvent.click(darkPicker().getByRole('button', {name: 'Indigo'}));
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.quartz, true);

        updateStoreState({entities: {general: {config: {AllowedThemes: 'denim,indigo,onyx'}}}});
        rerender(
            <UserSettingsTheme
                {...props}
                allowedThemeKeys={['denim', 'indigo', 'onyx']}
                lightTheme={Preferences.THEMES.denim}
            />,
        );
        expect(lightPicker().getByRole('alert')).toHaveTextContent(/no longer allows your selected light theme/);
        expect(lightPicker().queryByRole('button', {name: 'Quartz'})).not.toBeInTheDocument();
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.denim, true));
        expect(darkPicker().getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        const save = screen.getByRole('button', {name: 'Save'});
        expect(save).toBeDisabled();
        await userEvent.click(save);
        expect(props.actions.saveSystemThemePreferences).not.toHaveBeenCalled();

        await userEvent.click(lightPicker().getByRole('button', {name: 'Denim'}));
        expect(lightPicker().queryByRole('alert')).not.toBeInTheDocument();
        await userEvent.click(save);
        expect(props.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, light: Preferences.THEMES.denim, dark: Preferences.THEMES.indigo});
    });

    it('requires a valid replacement for a revoked custom draft without writing an untouched slot', async () => {
        const props = {...requiredProps, selected: true, syncEnabled: true, systemDarkMode: true, theme: requiredProps.darkTheme};
        const {rerender} = renderWithContext(<UserSettingsTheme {...props}/>);
        await userEvent.click(darkPicker().getByRole('radio', {name: 'Custom theme'}));
        await userEvent.click(darkPicker().getByRole('button', {name: /Center Channel Styles/}));
        await userEvent.selectOptions(darkPicker().getByRole('combobox', {name: 'Code Theme'}), 'github');
        expect(applyTheme).toHaveBeenLastCalledWith(expect.objectContaining({type: 'custom'}), true);

        rerender(
            <UserSettingsTheme
                {...props}
                allowCustomThemes={false}
            />,
        );
        expect(darkPicker().queryByRole('radio', {name: 'Custom theme'})).not.toBeInTheDocument();
        expect(darkPicker().getByRole('alert')).toHaveTextContent(/no longer allows your selected dark theme/);
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(props.darkTheme, true));
        const save = screen.getByRole('button', {name: 'Save'});
        expect(save).toBeDisabled();
        await userEvent.click(darkPicker().getByRole('button', {name: 'Indigo'}));
        await userEvent.click(save);
        expect(props.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, dark: Preferences.THEMES.indigo});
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

    it.each([
        ['dark', true, 'darkTheme'],
        ['light', false, 'lightTheme'],
    ] as const)('keeps the %s theme on screen when sync is disabled with nothing saved to restore', async (name, systemDarkMode, slot) => {
        const props = {...requiredProps, selected: true, syncEnabled: true, hasManualTheme: false, systemDarkMode, theme: requiredProps[slot]};
        renderWithContext(<UserSettingsTheme {...props}/>);

        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(props[slot], true);
        expect(screen.getByRole('button', {name: props[slot].type!, pressed: true})).toBeVisible();

        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(props.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: false, manual: props[slot], teamId: ''});
        expect(props.actions.saveTheme).not.toHaveBeenCalled();
    });

    it('leaves the manual theme untouched when sync is only toggled within the editor', async () => {
        const props = {...requiredProps, selected: true, hasManualTheme: false, systemDarkMode: true};
        renderWithContext(<UserSettingsTheme {...props}/>);

        await userEvent.click(syncCheckbox());
        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(props.manualTheme, false);
        expect(screen.getByRole('button', {name: 'Denim', pressed: true})).toBeVisible();
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(false);
    });

    it('summarizes the saved selection while the section is collapsed', () => {
        const {rerender} = renderWithContext(<UserSettingsTheme {...requiredProps}/>);
        expect(screen.getByText('Denim')).toBeVisible();

        rerender(
            <UserSettingsTheme
                {...requiredProps}
                syncEnabled={true}
            />,
        );
        expect(screen.getByText('Sync with OS: Sapphire (light), Onyx (dark)')).toBeVisible();

        rerender(
            <UserSettingsTheme
                {...requiredProps}
                manualTheme={{...Preferences.THEMES.denim, type: 'custom'}}
            />,
        );
        expect(screen.getByText('Custom Theme')).toBeVisible();
    });

    it('follows remote changes to the previewed manual theme until the user edits it', async () => {
        const props = {...requiredProps, selected: true, syncEnabled: true, systemDarkMode: true, theme: requiredProps.darkTheme};
        const {rerender} = renderWithContext(<UserSettingsTheme {...props}/>);
        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(props.manualTheme, true);

        const updated = {...props, manualTheme: Preferences.THEMES.quartz};
        rerender(<UserSettingsTheme {...updated}/>);
        expect(screen.getByRole('button', {name: 'Quartz', pressed: true})).toBeVisible();
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(updated.manualTheme, true));

        jest.mocked(applyTheme).mockClear();
        const inactiveUpdate = {...updated, lightTheme: Preferences.THEMES.indigo, savedLightTheme: Preferences.THEMES.indigo};
        rerender(<UserSettingsTheme {...inactiveUpdate}/>);
        await new Promise(requestAnimationFrame);
        expect(applyTheme).not.toHaveBeenCalled();

        await userEvent.click(screen.getByRole('button', {name: 'Indigo'}));
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.indigo, true);
        jest.mocked(applyTheme).mockClear();
        rerender(
            <UserSettingsTheme
                {...inactiveUpdate}
                manualTheme={props.manualTheme}
            />,
        );
        await new Promise(requestAnimationFrame);
        expect(screen.getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        expect(applyTheme).not.toHaveBeenCalled();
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
        await userEvent.click(darkPicker().getByRole('button', {name: 'Indigo'}));
        rerender(<Settings dark={true}/>);
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.indigo, true));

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

    it.each([
        ['close section', true],
        ['unmount', true],
        ['unmount', false],
    ] as const)('finishes a submitted all-teams save after %s only on success: %s', async (exit, succeeds) => {
        let finishSave!: (result: {data: true} | {error: Error}) => void;
        const save = jest.fn(() => new Promise<{data: true} | {error: Error}>((resolve) => {
            finishSave = resolve;
        }));
        const props = {...requiredProps, syncEnabled: true, applyToAllTeams: false, actions: {...requiredProps.actions, saveSystemThemePreferences: save}};
        const {rerender, unmount} = renderWithContext(
            <UserSettingsTheme
                {...props}
                selected={true}
            />,
        );
        await userEvent.click(syncCheckbox());
        await userEvent.click(screen.getByRole('checkbox', {name: /all my teams/}));
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(true);
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(save).toHaveBeenCalledWith({enabled: false, manual: props.manualTheme, teamId: ''});
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(false);
        expect(screen.getByRole('button', {name: 'Cancel'})).toBeDisabled();
        jest.mocked(props.setRequireConfirm!).mockClear();
        rerender(
            <UserSettingsTheme
                {...props}
                selected={true}
                syncEnabled={false}
                applyToAllTeams={true}
            />,
        );
        rerender(
            <UserSettingsTheme
                {...props}
                selected={true}
            />,
        );
        expect(props.setRequireConfirm).not.toHaveBeenCalled();
        if (exit === 'close section') {
            rerender(
                <UserSettingsTheme
                    {...props}
                    selected={false}
                />,
            );
        } else {
            unmount();
        }
        await act(async () => finishSave(succeeds ? {data: true} : {error: new Error('offline')}));
        if (succeeds) {
            expect(props.actions.deleteTeamSpecificThemes).toHaveBeenCalledWith(props.currentUserId);
            expect(props.actions.notifySaveFailed).not.toHaveBeenCalled();
        } else {
            expect(props.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
            expect(props.actions.notifySaveFailed).toHaveBeenCalledWith(props.currentUserId);
        }
        expect(props.updateSection).not.toHaveBeenCalled();
    });

    it('saves only edited slots and reapplies the draft when the persisted palette changes', async () => {
        const props = {...requiredProps, selected: true, syncEnabled: true, theme: requiredProps.lightTheme};
        const {rerender, unmount} = renderWithContext(<UserSettingsTheme {...props}/>);
        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        jest.mocked(applyTheme).mockClear();
        rerender(
            <UserSettingsTheme
                {...props}
                theme={Preferences.THEMES.denim}
                lightTheme={Preferences.THEMES.denim}
                darkTheme={Preferences.THEMES.indigo}
            />,
        );
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.quartz, true));
        expect(darkPicker().getByRole('button', {name: 'Indigo', pressed: true})).toBeVisible();
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(props.actions.saveSystemThemePreferences).toHaveBeenCalledWith({enabled: true, light: Preferences.THEMES.quartz});
        unmount();
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.denim, true);
    });

    it('recalculates the discard prompt for changes to the saved mode and to an inactive slot', async () => {
        const props = {...requiredProps, selected: true, systemDarkMode: true};
        const {rerender} = renderWithContext(<UserSettingsTheme {...props}/>);
        await userEvent.click(syncCheckbox());
        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        await userEvent.click(syncCheckbox());
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(false);

        const synced = {...props, syncEnabled: true, theme: props.darkTheme};
        rerender(<UserSettingsTheme {...synced}/>);
        expect(lightPicker().getByRole('button', {name: 'Quartz', pressed: true})).toBeVisible();
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(true);
        rerender(
            <UserSettingsTheme
                {...synced}
                lightTheme={Preferences.THEMES.quartz}
                savedLightTheme={Preferences.THEMES.quartz}
            />,
        );
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(false);
        rerender(<UserSettingsTheme {...synced}/>);
        expect(props.setRequireConfirm).toHaveBeenLastCalledWith(true);
    });

    it('releases the desktop pin on opt-in, follows the resulting scheme change, and restores manual mode on close', async () => {
        jest.mocked(isDesktopApp).mockReturnValue(true);

        // A light slot may contain a dark palette: applying it must not pin the media query back to dark.
        const props = {...requiredProps, selected: true, systemDarkMode: true, lightTheme: Preferences.THEMES.onyx, savedLightTheme: Preferences.THEMES.onyx};
        const {rerender, unmount} = renderWithContext(<UserSettingsTheme {...props}/>);
        expect(syncCheckbox()).not.toHaveAccessibleDescription(/currently set to/);
        await userEvent.click(syncCheckbox());
        expect(applyTheme).toHaveBeenLastCalledWith(props.darkTheme, true);
        rerender(
            <UserSettingsTheme
                {...props}
                systemDarkMode={false}
            />,
        );
        await waitFor(() => expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.onyx, true));
        expect(syncCheckbox()).toHaveAccessibleDescription(/currently set to light/);

        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        expect(applyTheme).toHaveBeenLastCalledWith(Preferences.THEMES.quartz, true);
        expect(jest.mocked(applyTheme).mock.calls.every(([, system]) => system)).toBe(true);
        unmount();
        expect(applyTheme).toHaveBeenLastCalledWith(props.theme, false);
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
        await userEvent.click(lightPicker().getByRole('button', {name: 'Quartz'}));
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));
        expect(screen.getByText('Could not save your theme settings. Try again.')).toBeVisible();
        expect(applyTheme).toHaveBeenLastCalledWith(requiredProps.theme, false);
        expect(requiredProps.setRequireConfirm).toHaveBeenLastCalledWith(true);
        expect(requiredProps.actions.deleteTeamSpecificThemes).not.toHaveBeenCalled();
        expect(requiredProps.updateSection).not.toHaveBeenCalled();
        await userEvent.click(screen.getByRole('button', {name: 'Save'}));

        // Turning sync on saves the whole pair shown.
        expect(save).toHaveBeenLastCalledWith({enabled: true, light: Preferences.THEMES.quartz, dark: Preferences.THEMES.onyx});
        expect(requiredProps.updateSection).toHaveBeenCalledWith('');
        expect(requiredProps.setRequireConfirm).toHaveBeenLastCalledWith(false);
    });
});
