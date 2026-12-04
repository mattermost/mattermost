// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepEqual from 'fast-deep-equal';
import React from 'react';
import {FormattedMessage} from 'react-intl';

import {Checkbox} from '@mattermost/compass-ui/components/checkbox';

import type {saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';
import type {ActionResult} from 'mattermost-redux/types/actions';

import ExternalLink from 'components/external_link';
import SettingItemMax from 'components/setting_item_max';
import SettingItemMin from 'components/setting_item_min';

import {applyTheme, applyThemeStyles} from 'utils/utils';

import ThemePicker from './theme_picker';

import './user_settings_theme.scss';

type ThemeField = 'manualTheme' | 'lightTheme' | 'darkTheme';
type Settings = Record<ThemeField, Theme> & {
    syncEnabled: boolean;
    applyToAllTeams: boolean;
};

type Props = Settings & {
    currentTeamId: string;
    theme: Theme; // The effective persisted theme, which can change while the editor is open.
    systemDarkMode: boolean;
    selected: boolean;
    areAllSectionsInactive: boolean;
    updateSection: (section: string) => void;
    setRequireConfirm?: (requireConfirm: boolean) => void;
    allowCustomThemes: boolean;
    showAllTeamsCheckbox: boolean;
    actions: {
        saveTheme: (teamId: string, theme: Theme) => Promise<ActionResult>;
        deleteTeamSpecificThemes: () => Promise<ActionResult>;
        saveSystemThemePreferences: (selection: Parameters<typeof saveSystemThemePreferences>[0]) => Promise<ActionResult>;
    };
};

type State = {
    draft: Partial<Settings>;
    isSaving: boolean;
    saveFailed: boolean;
};

const initialState: State = {draft: {}, isSaving: false, saveFailed: false};

export default class ThemeSetting extends React.PureComponent<Props, State> {
    state = initialState;
    private minRef = React.createRef<SettingItemMin>();
    private saveRequest = 0;
    private previewFrame?: number;

    componentDidUpdate(prevProps: Props) {
        if (prevProps.selected && !this.props.selected) {
            this.restoreTheme();
            this.setState(initialState);
            this.props.setRequireConfirm?.(false);
            if (this.props.areAllSectionsInactive) {
                this.minRef.current?.focus();
            }
            return;
        }

        const appearanceChanged = prevProps.systemDarkMode !== this.props.systemDarkMode;
        const hasPreview = !this.state.saveFailed && !this.state.isSaving && Object.keys(this.state.draft).length > 0;
        if (this.props.selected && appearanceChanged && hasPreview) {
            // The theme provider also applies the persisted theme on an OS change.
            // Reapply an unsaved preview after that update, if the editor is still open.
            if (this.previewFrame !== undefined) {
                cancelAnimationFrame(this.previewFrame);
            }
            this.previewFrame = requestAnimationFrame(() => this.preview(this.settings));
        }
    }

    componentWillUnmount() {
        if (this.props.selected) {
            this.restoreTheme();
        }
    }

    private get settings(): Settings {
        return {...this.props, ...this.state.draft};
    }

    private restoreTheme() {
        this.saveRequest++;
        if (this.previewFrame !== undefined) {
            cancelAnimationFrame(this.previewFrame);
            this.previewFrame = undefined;
        }
        applyTheme(this.props.theme, this.props.syncEnabled);
    }

    private preview(settings: Settings) {
        const theme = settings.syncEnabled ? settings[this.props.systemDarkMode ? 'darkTheme' : 'lightTheme'] : settings.manualTheme;
        if (settings.syncEnabled && !this.props.syncEnabled) {
            // A draft palette must not pin Electron and change the media query selecting that palette.
            applyThemeStyles(theme);
            return;
        }
        applyTheme(theme, this.props.syncEnabled);
    }

    updateDraft = (change: Partial<Settings>, preview = false) => {
        this.setState(({draft}) => ({draft: {...draft, ...change}, saveFailed: false}), () => {
            const settings = this.settings;
            let dirty = false;
            if (settings.syncEnabled) {
                dirty = !deepEqual(settings.lightTheme, this.props.lightTheme) || !deepEqual(settings.darkTheme, this.props.darkTheme);
            } else {
                dirty = !deepEqual(settings.manualTheme, this.props.manualTheme) || settings.applyToAllTeams !== this.props.applyToAllTeams;
            }
            this.props.setRequireConfirm?.(dirty || settings.syncEnabled !== this.props.syncEnabled);
            if (preview) {
                this.preview(settings);
            }
        });
    };

    updateManualTheme = (manualTheme: Theme) => this.updateDraft({manualTheme}, true);
    updateLightTheme = (lightTheme: Theme) => this.updateDraft({lightTheme}, !this.props.systemDarkMode);
    updateDarkTheme = (darkTheme: Theme) => this.updateDraft({darkTheme}, this.props.systemDarkMode);

    private async saveSettings(): Promise<ActionResult> {
        const {actions, currentTeamId, syncEnabled: previouslySynced} = this.props;
        const {syncEnabled, lightTheme, darkTheme, manualTheme, applyToAllTeams} = this.settings;

        if (syncEnabled) {
            return actions.saveSystemThemePreferences({enabled: true, light: lightTheme, dark: darkTheme});
        }

        // Disabling sync alone restores existing team choices without rewriting them.
        if (previouslySynced && applyToAllTeams === this.props.applyToAllTeams && deepEqual(manualTheme, this.props.manualTheme)) {
            return actions.saveSystemThemePreferences({enabled: false});
        }

        const teamId = applyToAllTeams ? '' : currentTeamId;
        let result: ActionResult;
        if (previouslySynced) {
            result = await actions.saveSystemThemePreferences({enabled: false, manual: manualTheme, teamId});
        } else {
            result = await actions.saveTheme(teamId, manualTheme);
        }
        return result.data && applyToAllTeams ? actions.deleteTeamSpecificThemes() : result;
    }

    submitTheme = async () => {
        if (this.state.isSaving) {
            return;
        }
        const request = ++this.saveRequest;
        this.setState({isSaving: true, saveFailed: false});
        try {
            const {error} = await this.saveSettings();
            if (error) {
                throw error;
            }
        } catch {
            if (request === this.saveRequest) {
                this.restoreTheme();
                this.setState({isSaving: false, saveFailed: true});
            }
            return;
        }

        if (request === this.saveRequest) {
            this.props.setRequireConfirm?.(false);
            this.props.updateSection('');
            this.setState({isSaving: false});
        }
    };

    render() {
        const title = (
            <FormattedMessage
                id='user.settings.display.theme.title'
                defaultMessage='Theme'
            />
        );
        if (!this.props.selected) {
            return (
                <SettingItemMin
                    ref={this.minRef}
                    title={title}
                    describe={
                        <FormattedMessage
                            id='user.settings.display.theme.describe'
                            defaultMessage='Open to manage your theme'
                        />
                    }
                    section='theme'
                    updateSection={this.props.updateSection}
                />
            );
        }

        const {syncEnabled, lightTheme, darkTheme, manualTheme, applyToAllTeams} = this.settings;
        const {allowCustomThemes, showAllTeamsCheckbox, systemDarkMode} = this.props;
        return (
            <SettingItemMax
                title={title}
                inputs={
                    <fieldset
                        className='ThemeSetting'
                        disabled={this.state.isSaving}
                    >
                        <legend className='hidden-label'>{title}</legend>
                        <Checkbox
                            id='syncWithOSAppearance'
                            checked={syncEnabled}
                            aria-describedby='systemThemeDescription'
                            onChange={(e) => this.updateDraft({syncEnabled: e.target.checked}, true)}
                        >
                            <FormattedMessage
                                id='user.settings.display.theme.syncWithOS'
                                defaultMessage='Sync with OS appearance'
                                description='Checkbox label in Display settings for following the operating system appearance across all teams.'
                            />
                        </Checkbox>
                        <p
                            id='systemThemeDescription'
                            className='ThemeSetting__description'
                            aria-live='polite'
                        >
                            <FormattedMessage
                                id='user.settings.display.theme.syncWithOSDescription'
                                defaultMessage='Automatically switch between light and dark themes when your system does. Your OS is currently set to {mode, select, dark {dark} other {light}}.'
                                description='Help text under the sync checkbox in Display settings. Mode is the current operating system color scheme.'
                                values={{mode: systemDarkMode ? 'dark' : 'light'}}
                            />
                        </p>
                        {syncEnabled ? (
                            <>
                                <ThemePicker
                                    scheme='light'
                                    theme={lightTheme}
                                    updateTheme={this.updateLightTheme}
                                    allowCustomThemes={allowCustomThemes}
                                />
                                <ThemePicker
                                    scheme='dark'
                                    theme={darkTheme}
                                    updateTheme={this.updateDarkTheme}
                                    allowCustomThemes={allowCustomThemes}
                                />
                            </>
                        ) : (
                            <ThemePicker
                                theme={manualTheme}
                                updateTheme={this.updateManualTheme}
                                allowCustomThemes={allowCustomThemes}
                            />
                        )}
                        {allowCustomThemes && (
                            <div>
                                <br/>
                                <ExternalLink
                                    id='otherThemes'
                                    href='http://docs.mattermost.com/help/settings/theme-colors.html#custom-theme-examples'
                                    location='user_settings_theme'
                                >
                                    <FormattedMessage
                                        id='user.settings.display.theme.otherThemes'
                                        defaultMessage='See other themes'
                                    />
                                </ExternalLink>
                            </div>
                        )}
                    </fieldset>
                }
                submitExtra={!syncEnabled && showAllTeamsCheckbox && (
                    <div className='checkbox no-padding user-settings__submit-checkbox'>
                        <Checkbox
                            id='applyThemeToAllTeams'
                            checked={applyToAllTeams}
                            disabled={this.state.isSaving}
                            onChange={(e) => this.updateDraft({applyToAllTeams: e.target.checked})}
                        >
                            <FormattedMessage
                                id='user.settings.display.theme.applyToAllTeams'
                                defaultMessage='Apply new theme to all my teams'
                            />
                        </Checkbox>
                    </div>
                )}
                submit={this.submitTheme}
                disableEnterSubmit={true}
                saving={this.state.isSaving}
                serverError={this.state.saveFailed && (
                    <FormattedMessage
                        id='user.settings.display.theme.saveFailed'
                        defaultMessage='Could not save your theme settings. Try again.'
                        description='Error shown in Display settings when saving theme preferences fails.'
                    />
                )}
                isFullWidth={true}
                updateSection={this.props.updateSection}
            />
        );
    }
}
