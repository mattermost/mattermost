// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import deepEqual from 'fast-deep-equal';
import React from 'react';
import {defineMessage, FormattedMessage} from 'react-intl';

import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import type {saveSystemThemePreferences} from 'mattermost-redux/actions/preferences';
import {Preferences} from 'mattermost-redux/constants';
import {isThemeAllowed} from 'mattermost-redux/selectors/entities/preferences';
import type {Theme, ThemeKey} from 'mattermost-redux/selectors/entities/preferences';
import type {ActionResult} from 'mattermost-redux/types/actions';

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
    currentUserId: string;
    allowedThemeKeys: ThemeKey[];
    savedLightTheme: Theme;
    savedDarkTheme: Theme;
    theme: Theme; // The effective persisted theme, which can change while the editor is open.
    systemDarkMode: boolean;
    hasManualTheme: boolean;
    selected: boolean;
    areAllSectionsInactive: boolean;
    updateSection: (section: string) => void;
    setRequireConfirm?: (requireConfirm: boolean) => void;
    allowCustomThemes: boolean;
    customDefaultLight?: Theme;
    customDefaultDark?: Theme;
    customDefaultManual?: Theme;
    showAllTeamsCheckbox: boolean;
    actions: {
        saveTheme: (teamId: string, theme: Theme) => Promise<ActionResult>;
        deleteTeamSpecificThemes: (expectedUserId: string) => Promise<ActionResult>;
        saveSystemThemePreferences: (selection: Parameters<typeof saveSystemThemePreferences>[0]) => Promise<ActionResult>;
        notifySaveFailed: (userId: string) => void;
    };
};

type State = {
    draft: Partial<Settings>;
    isSaving: boolean;
    saveFailed: boolean;
};

export const saveFailedMessage = defineMessage({
    id: 'user.settings.display.theme.saveFailed',
    defaultMessage: 'Could not save your theme settings. Try again.',
    description: 'Error shown in Display settings when saving theme preferences fails.',
});

const initialState: State = {draft: {}, isSaving: false, saveFailed: false};

function getPreviewField(settings: Settings, systemDarkMode: boolean): ThemeField {
    if (!settings.syncEnabled) {
        return 'manualTheme';
    }
    return systemDarkMode ? 'darkTheme' : 'lightTheme';
}

function ThemeName({theme}: {theme: Theme}) {
    const key = theme.type?.toLowerCase();
    if (!key || !Object.hasOwn(Preferences.THEMES, key)) {
        return (
            <FormattedMessage
                id='user.settings.display.theme.customThemeName'
                defaultMessage='Custom Theme'
                description='Stands in for a preset name in the collapsed Display settings row when a custom theme is in use.'
            />
        );
    }

    return <>{theme.type}</>;
}

function manualSelectionChanged(settings: Settings, props: Props) {
    return !deepEqual(settings.manualTheme, props.manualTheme) || settings.applyToAllTeams !== props.applyToAllTeams;
}

function isDirty(draft: Partial<Settings>, props: Props) {
    const settings = {...props, ...draft};
    if (settings.syncEnabled !== props.syncEnabled) {
        return true;
    }

    if (settings.syncEnabled) {
        return Boolean((draft.lightTheme && !deepEqual(draft.lightTheme, props.savedLightTheme)) ||
            (draft.darkTheme && !deepEqual(draft.darkTheme, props.savedDarkTheme)));
    }

    return manualSelectionChanged(settings, props);
}

export default class ThemeSetting extends React.PureComponent<Props, State> {
    state = initialState;
    private minRef = React.createRef<SettingItemMin>();
    private saveRequest = 0;
    private previewFrame?: number;

    componentDidUpdate(prevProps: Props, prevState: State) {
        if (prevProps.selected && !this.props.selected) {
            this.restoreTheme();
            this.setState(initialState);
            this.props.setRequireConfirm?.(false);
            if (this.props.areAllSectionsInactive) {
                this.minRef.current?.focus();
            }
            return;
        }

        if (!this.props.selected || this.state.isSaving) {
            return;
        }

        const dirty = isDirty(this.state.draft, this.props);
        if (dirty !== isDirty(prevState.draft, prevProps) || (prevState.isSaving && this.state.saveFailed)) {
            this.props.setRequireConfirm?.(dirty);
        }

        const hasPreview = !this.state.saveFailed && Object.keys(this.state.draft).length > 0;
        if (!hasPreview) {
            return;
        }

        const settings = this.settings;
        const field = getPreviewField(settings, this.props.systemDarkMode);
        const inheritedThemeChanged = settings[field] !== this.state.draft[field] && !deepEqual(prevProps[field], this.props[field]);
        const appearanceChanged = prevProps.systemDarkMode !== this.props.systemDarkMode || prevProps.theme !== this.props.theme ||
            prevProps.syncEnabled !== this.props.syncEnabled || prevProps.allowedThemeKeys !== this.props.allowedThemeKeys ||
            prevProps.allowCustomThemes !== this.props.allowCustomThemes;
        if (appearanceChanged || inheritedThemeChanged) {
            // The provider may have applied the committed theme, or a remote update may
            // have changed the palette shown by the draft without affecting the provider.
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
        const {draft} = this.state;
        return {
            syncEnabled: draft.syncEnabled ?? this.props.syncEnabled,
            applyToAllTeams: draft.applyToAllTeams ?? this.props.applyToAllTeams,
            manualTheme: draft.manualTheme ?? this.props.manualTheme,
            lightTheme: this.themeForSlot('lightTheme'),
            darkTheme: this.themeForSlot('darkTheme'),
        };
    }

    private themeForSlot(slot: 'lightTheme' | 'darkTheme') {
        const draft = this.state.draft[slot];
        return draft && !this.isSlotInvalid(slot) ? draft : this.props[slot];
    }

    private isSlotInvalid(slot: 'lightTheme' | 'darkTheme') {
        const draft = this.state.draft[slot];
        const customDefault = (slot === 'lightTheme' ? this.props.customDefaultLight : this.props.customDefaultDark);
        const isCustomDefault = Boolean(draft && customDefault && deepEqual(draft, customDefault));
        return Boolean(draft && !isCustomDefault && !isThemeAllowed(draft, this.props.allowedThemeKeys, this.props.allowCustomThemes));
    }

    private get hasInvalidSelection() {
        return (this.state.draft.syncEnabled ?? this.props.syncEnabled) && (this.isSlotInvalid('lightTheme') || this.isSlotInvalid('darkTheme'));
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
        const theme = settings[getPreviewField(settings, this.props.systemDarkMode)];

        // Release Electron's manual override on opt-in, and never let a preview palette pin the media query.
        applyTheme(theme, settings.syncEnabled || this.props.syncEnabled);
    }

    updateDraft = <K extends keyof Settings>(key: K, value: Settings[K], preview = false) => {
        this.updateDrafts({[key]: value} as Pick<Settings, K>, preview);
    };

    private updateDrafts(values: Partial<Settings>, preview = false) {
        const resumePreview = this.state.saveFailed;
        this.setState(({draft}) => {
            const nextDraft = {...draft};
            const saved = {...this.props, lightTheme: this.props.savedLightTheme, darkTheme: this.props.savedDarkTheme};
            for (const key of Object.keys(values) as Array<keyof Settings>) {
                if (deepEqual(values[key], saved[key])) {
                    delete nextDraft[key];
                } else {
                    Object.assign(nextDraft, {[key]: values[key]});
                }
            }
            return {draft: nextDraft, saveFailed: false};
        }, () => {
            if (preview || resumePreview) {
                this.preview(this.settings);
            }
        });
    }

    updateSyncEnabled = (enabled: boolean) => {
        if (enabled || !this.props.syncEnabled || this.props.hasManualTheme) {
            this.updateDraft('syncEnabled', enabled, true);
            return;
        }

        // Someone who has always synced, such as a new user, has never chosen a theme for when sync is off.
        // Start from the one on screen rather than the server default.
        const {lightTheme, darkTheme} = this.settings;
        this.updateDrafts({syncEnabled: enabled, manualTheme: this.props.systemDarkMode ? darkTheme : lightTheme}, true);
    };

    updateManualTheme = (theme: Theme) => this.updateDraft('manualTheme', theme, true);
    updateLightTheme = (theme: Theme) => this.updateDraft('lightTheme', theme, !this.props.systemDarkMode);
    updateDarkTheme = (theme: Theme) => this.updateDraft('darkTheme', theme, this.props.systemDarkMode);

    private async saveSettings(): Promise<ActionResult> {
        const {actions, currentTeamId, currentUserId, syncEnabled: previouslySynced} = this.props;
        const settings = this.settings;
        const {syncEnabled, manualTheme, applyToAllTeams} = settings;

        if (syncEnabled) {
            // Turning sync on saves the pair shown, so later changes to the manual theme don't move it.
            const {lightTheme, darkTheme} = previouslySynced ? this.state.draft : settings;
            return actions.saveSystemThemePreferences({enabled: true, light: lightTheme, dark: darkTheme});
        }

        // Disabling sync alone restores existing team choices without rewriting them.
        if (previouslySynced && !manualSelectionChanged(settings, this.props)) {
            return actions.saveSystemThemePreferences({enabled: false});
        }

        const teamId = applyToAllTeams ? '' : currentTeamId;
        let result: ActionResult;
        if (previouslySynced) {
            result = await actions.saveSystemThemePreferences({enabled: false, manual: manualTheme, teamId});
        } else {
            result = await actions.saveTheme(teamId, manualTheme);
        }
        return result.data && applyToAllTeams ? actions.deleteTeamSpecificThemes(currentUserId) : result;
    }

    submitTheme = async () => {
        if (this.state.isSaving || this.hasInvalidSelection) {
            return;
        }
        const request = ++this.saveRequest;
        const {currentUserId, actions} = this.props;
        const isCurrent = () => this.saveRequest === request;
        this.props.setRequireConfirm?.(false);
        this.setState({isSaving: true, saveFailed: false});
        try {
            const {error} = await this.saveSettings();
            if (error) {
                throw error;
            }
        } catch {
            if (isCurrent()) {
                this.restoreTheme();
                this.setState({isSaving: false, saveFailed: true});
            } else {
                actions.notifySaveFailed(currentUserId);
            }
            return;
        }

        if (isCurrent()) {
            this.props.updateSection('');
            this.setState({isSaving: false});
        }
    };

    private describeSelection() {
        const {syncEnabled, lightTheme, darkTheme, manualTheme} = this.props;
        if (!syncEnabled) {
            return <ThemeName theme={manualTheme}/>;
        }

        return (
            <FormattedMessage
                id='user.settings.display.theme.describeSync'
                defaultMessage='Sync with OS: {light} (light), {dark} (dark)'
                description='Summary in the collapsed Display settings row when the theme follows the operating system. The values are theme names.'
                values={{
                    light: (
                        <ThemeName
                            key='light'
                            theme={lightTheme}
                        />
                    ),
                    dark: (
                        <ThemeName
                            key='dark'
                            theme={darkTheme}
                        />
                    ),
                }}
            />
        );
    }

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
                    describe={this.describeSelection()}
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
                            onChange={(e) => this.updateSyncEnabled(e.target.checked)}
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
                                    defaultMessage='Automatically switch between light and dark themes when your operating system does.'
                                    description='Help text in desktop Display settings when the operating system appearance is not known.'
                                />
                            ) : (
                                <FormattedMessage
                                    id='user.settings.display.theme.syncWithOSDescription'
                                    defaultMessage='Automatically switch between light and dark themes when your operating system does. Your operating system is currently set to {mode, select, dark {dark} other {light}}.'
                                    description='Help text under the sync checkbox in Display settings. Mode is the current operating system color scheme.'
                                    values={{mode: systemDarkMode ? 'dark' : 'light'}}
                                />
                            )}
                        </p>
                        {syncEnabled ? (
                            <>
                                <ThemePicker
                                    scheme='light'
                                    invalid={this.isSlotInvalid('lightTheme')}
                                    theme={lightTheme}
                                    updateTheme={this.updateLightTheme}
                                    allowCustomThemes={allowCustomThemes}
                                    customDefault={this.props.customDefaultLight}
                                />
                                <ThemePicker
                                    scheme='dark'
                                    invalid={this.isSlotInvalid('darkTheme')}
                                    theme={darkTheme}
                                    updateTheme={this.updateDarkTheme}
                                    allowCustomThemes={allowCustomThemes}
                                    customDefault={this.props.customDefaultDark}
                                />
                            </>
                        ) : (
                            <ThemePicker
                                theme={manualTheme}
                                updateTheme={this.updateManualTheme}
                                allowCustomThemes={allowCustomThemes}
                                customDefault={this.props.customDefaultManual}
                            />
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
                disableCancel={this.state.isSaving}
                isValid={!this.hasInvalidSelection}
                serverError={this.state.saveFailed && (
                    <FormattedMessage {...saveFailedMessage}/>
                )}
                isFullWidth={true}
                updateSection={this.props.updateSection}
            />
        );
    }
}
