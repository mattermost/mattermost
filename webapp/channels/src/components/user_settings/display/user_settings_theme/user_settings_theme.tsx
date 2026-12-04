// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepEqual from 'fast-deep-equal';
import React from 'react';
import {FormattedMessage} from 'react-intl';

import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import type {saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import type {Theme} from 'mattermost-redux/selectors/entities/preferences';
import type {ActionResult} from 'mattermost-redux/types/actions';

import ExternalLink from 'components/external_link';
import SettingItemMax from 'components/setting_item_max';
import SettingItemMin from 'components/setting_item_min';

import {applyTheme} from 'utils/utils';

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
        deleteTeamSpecificThemes: (isCurrent?: () => boolean) => Promise<ActionResult>;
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

        const appearanceChanged = prevProps.systemDarkMode !== this.props.systemDarkMode ||
            prevProps.theme !== this.props.theme || prevProps.syncEnabled !== this.props.syncEnabled;
        const hasPreview = !this.state.saveFailed && !this.state.isSaving && Object.keys(this.state.draft).length > 0;
        if (this.props.selected && appearanceChanged && hasPreview) {
            // The provider applies OS changes and remote preference updates, too.
            // Keep the draft visible until the user finishes editing.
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

        // Release Electron's manual override on opt-in, and never let a preview palette pin the media query.
        applyTheme(theme, settings.syncEnabled || this.props.syncEnabled);
    }

    private manualSelectionChanged(settings: Settings) {
        return !deepEqual(settings.manualTheme, this.props.manualTheme) || settings.applyToAllTeams !== this.props.applyToAllTeams;
    }

    updateDraft = <K extends keyof Settings>(key: K, value: Settings[K], preview = false) => {
        const resumePreview = this.state.saveFailed;
        this.setState(({draft}) => {
            const nextDraft = {...draft};
            if (deepEqual(value, this.props[key])) {
                delete nextDraft[key];
            } else {
                nextDraft[key] = value;
            }
            return {draft: nextDraft, saveFailed: false};
        }, () => {
            const settings = this.settings;
            let dirty = false;
            if (settings.syncEnabled) {
                dirty = !deepEqual(settings.lightTheme, this.props.lightTheme) || !deepEqual(settings.darkTheme, this.props.darkTheme);
            } else {
                dirty = this.manualSelectionChanged(settings);
            }
            this.props.setRequireConfirm?.(dirty || settings.syncEnabled !== this.props.syncEnabled);
            if (preview || resumePreview) {
                this.preview(settings);
            }
        });
    };

    updateManualTheme = (theme: Theme) => this.updateDraft('manualTheme', theme, true);
    updateLightTheme = (theme: Theme) => this.updateDraft('lightTheme', theme, !this.props.systemDarkMode);
    updateDarkTheme = (theme: Theme) => this.updateDraft('darkTheme', theme, this.props.systemDarkMode);

    private async saveSettings(isCurrent: () => boolean): Promise<ActionResult> {
        const {actions, currentTeamId, syncEnabled: previouslySynced} = this.props;
        const settings = this.settings;
        const {syncEnabled, manualTheme, applyToAllTeams} = settings;

        if (syncEnabled) {
            const {lightTheme, darkTheme} = this.state.draft;
            return actions.saveSystemThemePreferences({enabled: true, light: lightTheme, dark: darkTheme});
        }

        // Disabling sync alone restores existing team choices without rewriting them.
        if (previouslySynced && !this.manualSelectionChanged(settings)) {
            return actions.saveSystemThemePreferences({enabled: false});
        }

        const teamId = applyToAllTeams ? '' : currentTeamId;
        let result: ActionResult;
        if (previouslySynced) {
            result = await actions.saveSystemThemePreferences({enabled: false, manual: manualTheme, teamId});
        } else {
            result = await actions.saveTheme(teamId, manualTheme);
        }
        return result.data && applyToAllTeams && isCurrent() ? actions.deleteTeamSpecificThemes(isCurrent) : result;
    }

    submitTheme = async () => {
        if (this.state.isSaving) {
            return;
        }
        const request = ++this.saveRequest;
        const isCurrent = () => this.saveRequest === request;
        this.setState({isSaving: true, saveFailed: false});
        try {
            const {error} = await this.saveSettings(isCurrent);
            if (error) {
                throw error;
            }
        } catch {
            if (isCurrent()) {
                this.restoreTheme();
                this.setState({isSaving: false, saveFailed: true});
            }
            return;
        }

        if (isCurrent()) {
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
                            onChange={(e) => this.updateDraft('syncEnabled', e.target.checked, true)}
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
                            {isDesktopApp() && !this.props.syncEnabled && (!syncEnabled || this.state.saveFailed) ? (
                                <FormattedMessage
                                    id='user.settings.display.theme.syncWithOSHelp'
                                    defaultMessage='Automatically switch between light and dark themes when your system does.'
                                    description='Help text in desktop Display settings when the operating system appearance is not known.'
                                />
                            ) : (
                                <FormattedMessage
                                    id='user.settings.display.theme.syncWithOSDescription'
                                    defaultMessage='Automatically switch between light and dark themes when your system does. Your OS is currently set to {mode, select, dark {dark} other {light}}.'
                                    description='Help text under the sync checkbox in Display settings. Mode is the current operating system color scheme.'
                                    values={{mode: systemDarkMode ? 'dark' : 'light'}}
                                />
                            )}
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
                            onChange={(e) => this.updateDraft('applyToAllTeams', e.target.checked)}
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
