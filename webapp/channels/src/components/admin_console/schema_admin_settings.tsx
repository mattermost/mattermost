// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';
import type {IntlShape, MessageDescriptor} from 'react-intl';
import {Link} from 'react-router-dom';

import {AlertOutlineIcon, CheckIcon, CloseCircleIcon, InformationOutlineIcon} from '@mattermost/compass-icons/components';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {CloudState} from '@mattermost/types/cloud';
import type {AdminConfig, ClientLicense, EnvironmentConfig} from '@mattermost/types/config';
import type {PluginRedux, PluginStatusRedux} from '@mattermost/types/plugins';
import type {Role} from '@mattermost/types/roles';
import type {DeepPartial} from '@mattermost/types/utilities';

import PluginState from 'mattermost-redux/constants/plugins';
import type {ActionResult} from 'mattermost-redux/types/actions';

import BooleanSetting from 'components/admin_console/boolean_setting';
import ColorSetting from 'components/admin_console/color_setting';
import PluginEnableButton from 'components/admin_console/custom_plugin_settings/enable_plugin_button';
import DropdownSetting from 'components/admin_console/dropdown_setting';
import FileUploadSetting from 'components/admin_console/file_upload_setting';
import GeneratedSetting from 'components/admin_console/generated_setting';
import JobsTable from 'components/admin_console/jobs';
import MultiSelectSetting from 'components/admin_console/multiselect_settings';
import RadioSetting from 'components/admin_console/radio_setting';
import RemoveFileSetting from 'components/admin_console/remove_file_setting';
import RequestButton from 'components/admin_console/request_button/request_button';
import SchemaText from 'components/admin_console/schema_text';
import SettingsGroup from 'components/admin_console/settings_group';
import TextSetting from 'components/admin_console/text_setting';
import UserAutocompleteSetting from 'components/admin_console/user_autocomplete_setting';
import FormError from 'components/form_error';
import Markdown from 'components/markdown';
import SaveButton from 'components/save_button';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';
import AdminSectionPanel from 'components/widgets/admin_console/admin_section_panel';
import WarningIcon from 'components/widgets/icons/fa_warning_icon';
import BetaTag from 'components/widgets/tag/beta_tag';

import * as I18n from 'i18n/i18n';
import {isUnlicensedAddOn} from 'utils/addons';
import Constants from 'utils/constants';
import {injectIntl} from 'utils/inject_intl';
import type {WrappedComponentProps} from 'utils/inject_intl';
import {mappingValueFromRoles, rolesFromMapping} from 'utils/policy_roles_adapter';

import PluginMetadataPanel from './plugin_metadata_panel/plugin_metadata_panel';
import ProductionWarning from './production_warning';
import {canViewPluginLogs, pluginLogsPath} from './server_logs/url_filters';
import Setting from './setting';
import type {AdminDefinitionConfigSchemaSection, AdminDefinitionSetting, AdminDefinitionSettingBanner, AdminDefinitionSettingDropdownOption, AdminDefinitionSubSectionSchema, ConsoleAccess} from './types';

import './schema_admin_settings.scss';

const emptyList: string[] = [];

export type SystemConsoleCustomSettingChangeHandler = (id: string, value: any, confirm?: boolean, doSubmit?: boolean, warning?: boolean) => void;

export type SystemConsoleCustomSettingsComponentProps = {
    id: string;
    label: string;
    helpText: string;
    value: unknown;
    disabled: boolean;
    config: Partial<AdminConfig>;
    license: ClientLicense;
    setByEnv: boolean;
    onChange: SystemConsoleCustomSettingChangeHandler;
    registerSaveAction: (saveAction: () => Promise<{error?: {message?: string}}>) => void;
    setSaveNeeded: () => void;
    unRegisterSaveAction: (saveAction: () => Promise<{error?: {message?: string}}>) => void;
    cancelSubmit: () => void;
    showConfirm: boolean;
};

export type SchemaAdminSettingsProps = {
    config: Partial<AdminConfig>;
    environmentConfig: Partial<EnvironmentConfig>;
    setNavigationBlocked: (blocked: boolean) => void;
    schema: AdminDefinitionSubSectionSchema | null;
    roles: Record<string, Role>;
    license: ClientLicense;
    editRole: (role: Role) => void;
    patchConfig: (config: DeepPartial<AdminConfig>) => Promise<ActionResult>;
    isDisabled: boolean;
    consoleAccess: ConsoleAccess;
    cloud: CloudState;
    isCurrentUserSystemAdmin: boolean;
    enterpriseReady: boolean;
    plugin?: PluginRedux;
    pluginStatus?: PluginStatusRedux;
    pluginVersion?: string;
} & WrappedComponentProps;

type State = {
    [x: string]: any;
    saveNeeded: false | 'both' | 'permissions' | 'config';
    saving: boolean;
    serverError: null;
    customComponentWrapperClass: string;
    confirmNeededId: string;
    showConfirmId: string;
    clientWarning: string;
    prevSchemaKey?: string;
    prevConfig?: Partial<AdminConfig>;
};

// Some path parts may contain periods (e.g. plugin ids), but path walking the configuration
// relies on splitting by periods. Use this pair of functions to allow such path parts.
//
// It is assumed that no path contains the symbol '+'.
export function escapePathPart(pathPart: string) {
    return pathPart.replace(/\./g, '+');
}

export function unescapePathPart(pathPart: string) {
    return pathPart.replace(/\+/g, '.');
}

export function getPluginEnabledConfigKey(pluginId: string) {
    return 'PluginSettings.PluginStates.' + escapePathPart(pluginId) + '.Enable';
}

export function descriptorOrStringToString(text: string | MessageDescriptor | undefined, intl: IntlShape, values?: {[key: string]: any}): string | undefined {
    if (!text) {
        return undefined;
    }

    return typeof text === 'string' ? text : intl.formatMessage(text, values);
}

export function resolveOptionDisplayNameValues(
    option: {display_name_values?: AdminDefinitionSettingDropdownOption['display_name_values']},
    config: Partial<AdminConfig>,
    state: State,
): {[key: string]: any} | undefined {
    if (!option.display_name_values) {
        return undefined;
    }

    if (typeof option.display_name_values === 'function') {
        return option.display_name_values(config, state);
    }

    return option.display_name_values;
}

function getSchemaSettings(schema: AdminDefinitionSubSectionSchema | null): AdminDefinitionSetting[] {
    if (!schema || !('settings' in schema || 'sections' in schema)) {
        return [];
    }

    const settings = 'settings' in schema && schema.settings ? [...schema.settings] : [];
    if ('sections' in schema && schema.sections) {
        schema.sections.forEach((section) => {
            if (section.settings) {
                settings.push(...section.settings);
            }
        });
    }

    return settings;
}

export class SchemaAdminSettings extends React.PureComponent<SchemaAdminSettingsProps, State> {
    private isPlugin: boolean;
    private saveActions: Array<() => Promise<{error?: {message?: string}}>>;
    private buildSettingFunctions: {[x: string]: (setting: any) => JSX.Element};

    constructor(props: SchemaAdminSettingsProps) {
        super(props);
        this.isPlugin = false;

        this.saveActions = [];

        this.buildSettingFunctions = {
            [Constants.SettingsTypes.TYPE_TEXT]: this.buildTextSetting,
            [Constants.SettingsTypes.TYPE_LONG_TEXT]: this.buildTextSetting,
            [Constants.SettingsTypes.TYPE_NUMBER]: this.buildTextSetting,
            [Constants.SettingsTypes.TYPE_COLOR]: this.buildColorSetting,
            [Constants.SettingsTypes.TYPE_BOOL]: this.buildBoolSetting,
            [Constants.SettingsTypes.TYPE_PERMISSION]: this.buildPermissionSetting,
            [Constants.SettingsTypes.TYPE_DROPDOWN]: this.buildDropdownSetting,
            [Constants.SettingsTypes.TYPE_RADIO]: this.buildRadioSetting,
            [Constants.SettingsTypes.TYPE_BANNER]: this.buildBannerSetting,
            [Constants.SettingsTypes.TYPE_GENERATED]: this.buildGeneratedSetting,
            [Constants.SettingsTypes.TYPE_USERNAME]: this.buildUsernameSetting,
            [Constants.SettingsTypes.TYPE_BUTTON]: this.buildButtonSetting,
            [Constants.SettingsTypes.TYPE_LANGUAGE]: this.buildLanguageSetting,
            [Constants.SettingsTypes.TYPE_JOBSTABLE]: this.buildJobsTableSetting,
            [Constants.SettingsTypes.TYPE_FILE_UPLOAD]: this.buildFileUploadSetting,
            [Constants.SettingsTypes.TYPE_ROLES]: this.buildRolesSetting,
            [Constants.SettingsTypes.TYPE_CUSTOM]: this.buildCustomSetting,
        };
        this.state = {
            saveNeeded: false,
            saving: false,
            serverError: null,
            customComponentWrapperClass: '',
            confirmNeededId: '',
            showConfirmId: '',
            clientWarning: '',
        };
    }

    static getDerivedStateFromProps(props: SchemaAdminSettingsProps, state: State) {
        const schemaKey = props.schema && (props.schema.stateKey || props.schema.id);
        if (props.schema && (schemaKey !== state.prevSchemaKey || (state.saveNeeded === false && props.config !== state.prevConfig))) {
            return {
                prevSchemaKey: schemaKey,
                prevConfig: props.config,
                saveNeeded: false,
                saving: false,
                serverError: null,
                ...SchemaAdminSettings.getStateFromConfig(props.config, props.schema, props.roles),
            };
        }
        return null;
    }

    handleSubmit = async (e: React.MouseEvent<HTMLButtonElement, MouseEvent> | React.FormEvent<HTMLFormElement>) => {
        e.preventDefault();

        if (this.state.confirmNeededId) {
            this.setState({
                showConfirmId: this.state.confirmNeededId,
            });
            return;
        }

        this.setState({
            saving: true,
            serverError: null,
        });

        if (this.state.saveNeeded === 'both' || this.state.saveNeeded === 'permissions') {
            const settings = getSchemaSettings(this.props.schema);
            const rolesBinding = settings.reduce<Record<string, string>>((acc, val) => {
                if (val.type === Constants.SettingsTypes.TYPE_PERMISSION) {
                    acc[val.permissions_mapping_name] = this.state[val.key].toString();
                }
                return acc;
            }, {});
            const updatedRoles = rolesFromMapping(rolesBinding, this.props.roles);

            let success = true;

            await Promise.all(Object.values(updatedRoles).map(async (item) => {
                try {
                    await this.props.editRole(item);
                } catch (err) {
                    success = false;
                    this.setState({
                        saving: false,
                        serverError: err.message,
                    });
                }
            }));

            if (!success) {
                return;
            }
        }

        if (this.state.saveNeeded === 'both' || this.state.saveNeeded === 'config') {
            this.doSubmit(SchemaAdminSettings.getStateFromConfig);
        } else {
            this.setState({
                saving: false,
                saveNeeded: false,
                serverError: null,
            });
            this.props.setNavigationBlocked(false);
        }
    };

    static getStateFromConfig(config: Partial<AdminConfig>, schema: AdminDefinitionSubSectionSchema, roles?: Record<string, Role>) {
        let state: Partial<State> = {};

        if (schema) {
            const settings = getSchemaSettings(schema);

            // Recursively collect settings from expandable settings
            const collectSettingsRecursively = (settingsArray: AdminDefinitionSetting[]): AdminDefinitionSetting[] => {
                const allSettings: AdminDefinitionSetting[] = [];
                settingsArray.forEach((setting) => {
                    allSettings.push(setting);
                    if (setting.type === Constants.SettingsTypes.TYPE_EXPANDABLE_SETTING && setting.settings) {
                        allSettings.push(...collectSettingsRecursively(setting.settings));
                    }
                });
                return allSettings;
            };

            const allSettings = collectSettingsRecursively(settings);

            allSettings.forEach((setting) => {
                if (!setting.key) {
                    return;
                }

                if (setting.type === Constants.SettingsTypes.TYPE_PERMISSION) {
                    try {
                        state[setting.key] = mappingValueFromRoles(setting.permissions_mapping_name, roles!) === 'true';
                    } catch {
                        state[setting.key] = false;
                    }
                    return;
                }

                let value = SchemaAdminSettings.getConfigValue(config, setting.key);

                if ('onConfigLoad' in setting && setting.onConfigLoad) {
                    value = setting.onConfigLoad(value, config);
                }

                state[setting.key] = value == null ? undefined : value;
            });

            if ('onConfigLoad' in schema && schema.onConfigLoad) {
                state = {...state, ...schema.onConfigLoad(config)};
            }
        }

        return state;
    }

    getSetting(key: string) {
        if (!this.props.schema) {
            return null;
        }

        if ('settings' in this.props.schema && this.props.schema.settings) {
            for (const setting of this.props.schema.settings) {
                if (setting.key === key) {
                    return setting;
                }
            }
        }

        return null;
    }

    renderTitle = () => {
        if (!this.props.schema) {
            return '';
        }

        let name: string | MessageDescriptor = this.props.schema.id;
        if (('name' in this.props.schema)) {
            name = this.props.schema.name;
        }

        const betaBadge = this.props.schema.isBeta && (
            <BetaTag
                variant='default'
                size='sm'
                className='admin-header-beta-badge'
            />
        );

        const pluginStateBadge = this.props.plugin && this.renderPluginStateBadge(
            this.props.pluginStatus?.state ?? (this.props.plugin.active ? PluginState.PLUGIN_STATE_RUNNING : PluginState.PLUGIN_STATE_NOT_RUNNING),
        );

        if (typeof name === 'string') {
            return (
                <AdminHeader>
                    <div className='admin-console__header-left'>
                        <span>{name}</span>
                        {pluginStateBadge}
                        {betaBadge}
                    </div>
                </AdminHeader>
            );
        }

        return (
            <AdminHeader>
                <div className='admin-console__header-left'>
                    <FormattedMessage
                        {...name}
                    />
                    {pluginStateBadge}
                    {betaBadge}
                </div>
            </AdminHeader>
        );
    };

    renderPluginMetadata = () => {
        if (!this.props.plugin) {
            return null;
        }

        const pluginState = this.props.pluginStatus?.state ?? (this.props.plugin.active ? PluginState.PLUGIN_STATE_RUNNING : PluginState.PLUGIN_STATE_NOT_RUNNING);
        const description = (this.props.plugin.description || this.props.pluginStatus?.description || '').trim();

        // Enabling an unlicensed add-on only ever returns 403, and the settings list
        // already shows an explanation in place of the toggle.
        const unlicensedAddOn = isUnlicensedAddOn(this.props.plugin.required_add_on, this.props.license);

        return (
            <div className='PluginMetadataPanel__settingsWrapper'>
                <AdminPanel
                    id='plugin_metadata_panel'
                    className='PluginMetadataPanel__actionsPanel'
                >
                    <div className='PluginMetadataPanel__actionsRow'>
                        <div className='PluginMetadataPanel__identity'>
                            <div className='PluginMetadataPanel__details'>
                                <PluginMetadataPanel
                                    name={this.props.plugin.name}
                                    id={this.props.plugin.id}
                                    version={this.props.pluginVersion || this.props.plugin.version}
                                    homepageUrl={this.props.plugin.homepage_url}
                                    releaseNotesUrl={this.props.plugin.release_notes_url}
                                    hideName={true}
                                />
                                {description && (
                                    <p className='PluginMetadataPanel__description'>
                                        {description}
                                    </p>
                                )}
                            </div>
                        </div>
                        {!unlicensedAddOn && (
                            <PluginEnableButton
                                id={getPluginEnabledConfigKey(this.props.plugin.id)}
                                disabled={this.props.isDisabled}
                                homepageUrl={this.props.plugin.homepage_url}
                                saveNeeded={this.state.saveNeeded}
                                value={this.props.plugin.active}
                                logsPath={canViewPluginLogs(this.props.config, this.props.consoleAccess) ? pluginLogsPath(this.props.plugin.id) : undefined}
                            />
                        )}
                    </div>
                    {this.renderPluginStateError(pluginState, this.props.pluginStatus?.error)}
                </AdminPanel>
            </div>
        );
    };

    renderPluginStateBadge = (state: number) => {
        const badge = (modifier: string, icon: React.ReactNode, message: React.ReactNode) => (
            <span
                className={`PluginMetadataPanel__statusBadge PluginMetadataPanel__statusBadge--${modifier}`}
                data-testid='plugin-metadata-status'
            >
                {icon}
                {message}
            </span>
        );

        switch (state) {
        case PluginState.PLUGIN_STATE_NOT_RUNNING:
            return badge(
                'not-running',
                <CloseCircleIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.not_running'
                    defaultMessage='Not running'
                />,
            );
        case PluginState.PLUGIN_STATE_STARTING:
            return badge(
                'starting',
                <InformationOutlineIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.starting'
                    defaultMessage='Starting'
                />,
            );
        case PluginState.PLUGIN_STATE_RUNNING:
            return badge(
                'running',
                <CheckIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.running'
                    defaultMessage='Running'
                />,
            );
        case PluginState.PLUGIN_STATE_FAILED_TO_START:
            return badge(
                'warning',
                <AlertOutlineIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.failed_to_start'
                    defaultMessage='Failed to start'
                />,
            );
        case PluginState.PLUGIN_STATE_FAILED_TO_STAY_RUNNING:
            return badge(
                'warning',
                <AlertOutlineIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.failed_to_stay_running'
                    defaultMessage='Crashing'
                />,
            );
        case PluginState.PLUGIN_STATE_STOPPING:
            return badge(
                'stopping',
                <InformationOutlineIcon size={12}/>,
                <FormattedMessage
                    id='admin.plugin.state.stopping'
                    defaultMessage='Stopping'
                />,
            );
        default:
            return null;
        }
    };

    renderPluginStateError = (state: number, error?: string) => {
        let title: React.ReactNode = null;
        let text: string | undefined;

        if (state === PluginState.PLUGIN_STATE_FAILED_TO_START) {
            title = (
                <FormattedMessage
                    id='admin.plugin.state.failed_to_start'
                    defaultMessage='Failed to start'
                />
            );
            text = error || this.props.intl.formatMessage({
                id: 'admin.plugin.state.failed_to_start.check_logs',
                defaultMessage: 'Check your system logs for errors.',
            });
        } else if (state === PluginState.PLUGIN_STATE_FAILED_TO_STAY_RUNNING) {
            title = (
                <FormattedMessage
                    id='admin.plugin.state.failed_to_stay_running'
                    defaultMessage='Crashing'
                />
            );
            text = this.props.intl.formatMessage({
                id: 'admin.plugin.state.failed_to_stay_running.description',
                defaultMessage: 'This plugin crashed multiple times and is no longer running. Check your system logs for errors.',
            });
        }

        if (!title) {
            return null;
        }

        return (
            <div
                className='PluginMetadataPanel__statusError'
                data-testid='plugin-metadata-status-error'
            >
                <SectionNotice
                    type='warning'
                    title={title}
                    description={text}
                />
            </div>
        );
    };

    renderBanner = (setting: AdminDefinitionSettingBanner) => {
        if (!this.props.schema || !('label' in setting)) {
            return <span>{''}</span>;
        }

        if (typeof setting.label === 'string') {
            if (setting.label_markdown) {
                return (<Markdown message={setting.label}/>);
            }
            return <span>{setting.label}</span>;
        }

        return (
            <FormattedMessage
                {...setting.label}
                values={setting.label_values}
            />
        );
    };

    isDisabled = (setting: AdminDefinitionSetting) => {
        if (typeof setting.isDisabled === 'function') {
            return setting.isDisabled(this.props.config, this.state, this.props.license, this.props.enterpriseReady, this.props.consoleAccess, this.props.cloud, this.props.isCurrentUserSystemAdmin);
        }
        return Boolean(setting.isDisabled);
    };

    isHidden = (setting: AdminDefinitionSetting) => {
        if (typeof setting.isHidden === 'function') {
            return setting.isHidden(this.props.config, this.state, this.props.license);
        }
        return Boolean(setting.isHidden);
    };

    isSectionHidden = (section: AdminDefinitionConfigSchemaSection) => {
        if (typeof section.isHidden === 'function') {
            return section.isHidden(this.props.config, this.state, this.props.license);
        }
        return Boolean(section.isHidden);
    };

    renderHelpTextWithWarning = (setting: AdminDefinitionSetting) => {
        const isDisabled = this.isDisabled(setting);
        return (
            <>
                <ProductionWarning
                    setting={setting}
                    config={this.props.config}
                    state={this.state}
                    license={this.props.license}
                    isDisabled={isDisabled}
                />
                {renderSettingHelpText(setting, this.props.schema, isDisabled)}
            </>
        );
    };

    buildButtonSetting = (setting: AdminDefinitionSetting) => {
        const schema = this.props.schema;
        if (!schema || setting.type !== 'button') {
            return (<></>);
        }

        const handleRequestAction = (success: () => void, error: (error: {message: string; detailed_error?: string}) => void) => {
            if (!setting.skipSaveNeeded && this.state.saveNeeded !== false) {
                error({
                    message: this.props.intl.formatMessage({id: 'admin_settings.save_unsaved_changes', defaultMessage: 'Please save unsaved changes first'}),
                });
                return;
            }
            const successCallback = (data: any) => {
                const metadata = new Map(Object.entries(data));
                const settings = (this.props.schema && 'settings' in this.props.schema && this.props.schema.settings) || [];
                settings.forEach((tsetting) => {
                    if (tsetting.key && 'setFromMetadataField' in tsetting && tsetting.setFromMetadataField) {
                        const inputData = metadata.get(tsetting.setFromMetadataField);

                        if (tsetting.type === Constants.SettingsTypes.TYPE_TEXT) {
                            this.setState({[tsetting.key]: inputData, [`${tsetting.key}Error`]: null});
                        } else if (tsetting.type === Constants.SettingsTypes.TYPE_FILE_UPLOAD) {
                            if (tsetting.set_action && tsetting.key) {
                                const key = tsetting.key;
                                const onSuccess = (filename: string) => {
                                    this.handleChange(key, filename);
                                    this.setState({[key]: filename, [`${key}Error`]: null});
                                };
                                const onError = (err: {message: string}) => {
                                    this.setState({[`${key}Error`]: err.message});
                                };
                                if (typeof inputData !== 'string' || inputData.trim() === '') {
                                    onError({
                                        message: this.props.intl.formatMessage({id: 'admin.saml.getSamlMetadataFromIDPFail', defaultMessage: 'SAML Metadata URL did not connect and pull data successfully'}),
                                    });
                                    return;
                                }
                                tsetting.set_action(onSuccess, onError, inputData);
                            }
                        }
                    }
                });

                if (success && typeof success === 'function') {
                    success();
                }
            };

            let sourceUrlKey = 'ServiceSettings.SiteURL';
            if (setting.sourceUrlKey) {
                sourceUrlKey = setting.sourceUrlKey;
            }

            // Only unsaved changes need the on-screen config; without them the action uses the saved one.
            const config = this.state.saveNeeded ? this.buildConfigFromState(schema) : undefined;
            setting.action(successCallback, error, this.state[sourceUrlKey], config);
        };

        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));
        const label = renderLabel(setting, this.props.schema, this.props.intl);

        return (
            <RequestButton
                id={setting.key}
                key={this.props.schema.id + '_text_' + setting.key}
                requestAction={handleRequestAction}
                helpText={helpText}
                loadingText={descriptorOrStringToString(setting.loading, this.props.intl)}
                buttonText={<span>{label}</span>}
                showSuccessMessage={Boolean(setting.success_message)}
                includeDetailedError={true}
                disabled={this.isDisabled(setting)}
                errorMessage={setting.error_message}
                successMessage={setting.success_message}
            />
        );
    };

    buildTextSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || (setting.type !== 'text' && setting.type !== 'longtext' && setting.type !== 'number')) {
            return (<></>);
        }

        let inputType: 'text' | 'number' | 'textarea' = 'text';
        if (setting.type === Constants.SettingsTypes.TYPE_NUMBER) {
            inputType = 'number';
        } else if (setting.type === Constants.SettingsTypes.TYPE_LONG_TEXT) {
            inputType = 'textarea';
        }

        let value = '';
        if (setting.dynamic_value) {
            value = setting.dynamic_value(value, this.props.config, this.state);
        } else if (setting.multiple) {
            value = this.state[setting.key] ? this.state[setting.key].join(',') : '';
        } else {
            value = this.state[setting.key] ?? (typeof setting.default === 'function' ? setting.default(value, this.props.config, this.state) : setting.default || '');
        }

        let footer = null;
        if (setting.validate) {
            const err = setting.validate(value).error(this.props.intl);
            footer = err ? (
                <FormError
                    type='backstrage'
                    error={err}
                />
            ) : footer;
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = this.renderHelpTextWithWarning(setting);

        return (
            <TextSetting
                key={this.props.schema.id + '_text_' + setting.key}
                id={setting.key}
                multiple={setting.multiple}
                type={inputType}
                label={label}
                helpText={helpText}
                placeholder={descriptorOrStringToString(setting.placeholder, this.props.intl, setting.placeholder_values)}
                value={value}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
                maxLength={setting.max_length}
                footer={footer}
            />
        );
    };

    buildColorSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'color') {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <ColorSetting
                key={this.props.schema.id + '_text_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                value={this.state[setting.key] || ''}
                disabled={this.isDisabled(setting)}
                onChange={this.handleChange}
            />
        );
    };

    buildBoolSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'bool') {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = this.renderHelpTextWithWarning(setting);

        return (
            <BooleanSetting
                key={this.props.schema.id + '_bool_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                value={this.state[setting.key] ?? (setting.default || false)}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
            />
        );
    };

    buildPermissionSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'permission') {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <BooleanSetting
                key={this.props.schema.id + '_bool_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                value={this.state[setting.key] || false}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handlePermissionChange}
            />
        );
    };

    buildDropdownSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'dropdown') {
            return (<></>);
        }

        const options: AdminDefinitionSettingDropdownOption[] = [];
        setting.options.forEach((option) => {
            if (!option.isHidden || (typeof option.isHidden === 'function' && !option.isHidden(this.props.config, this.state, this.props.license, this.props.enterpriseReady))) {
                options.push(option);
            }
        });

        const values = options.map((o) => ({
            value: o.value,
            text: descriptorOrStringToString(
                o.display_name,
                this.props.intl,
                resolveOptionDisplayNameValues(o, this.props.config, this.state),
            )!,
        }));
        const selectedValue = this.state[setting.key] ?? values[0].value;

        let selectedOptionForHelpText = null;
        for (const option of options) {
            if (option.help_text && option.value === selectedValue) {
                selectedOptionForHelpText = option;
                break;
            }
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);

        const helpText = selectedOptionForHelpText ? renderDropdownOptionHelpText(selectedOptionForHelpText) : renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));
        return (
            <DropdownSetting
                key={this.props.schema.id + '_dropdown_' + setting.key}
                id={setting.key}
                values={values}
                label={label}
                helpText={helpText}
                value={selectedValue}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
            />
        );
    };

    buildRolesSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'roles') {
            return (<></>);
        }
        const {roles} = this.props;

        const values = Object.keys(roles).map((r) => {
            return {
                value: roles[r].name,
                text: roles[r].name,
            };
        });

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        if (setting.multiple) {
            const noOptionsMessage = typeof setting.no_result === 'object' ? (
                <FormattedMessage {...setting.no_result}/>
            ) : setting.no_result;

            return (
                <MultiSelectSetting
                    key={this.props.schema.id + '_language_' + setting.key}
                    id={setting.key}
                    values={values}
                    label={label}
                    helpText={helpText}
                    selected={(this.state[setting.key] || emptyList)}
                    disabled={this.isDisabled(setting)}
                    setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                    onChange={this.handleChange}
                    noOptionsMessage={noOptionsMessage}
                />
            );
        }
        return (
            <DropdownSetting
                key={this.props.schema.id + '_language_' + setting.key}
                id={setting.key}
                values={values}
                label={label}
                helpText={helpText}
                value={this.state[setting.key] ?? values[0].value}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
            />
        );
    };

    buildLanguageSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'language') {
            return (<></>);
        }
        const locales = I18n.getAllLanguages();
        const values: Array<{value: string; text: string; order: number}> = [];
        for (const l of Object.values(locales)) {
            values.push({value: l.value, text: l.name, order: l.order});
        }
        values.sort((a, b) => a.order - b.order);

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        if (setting.multiple) {
            return (
                <MultiSelectSetting
                    key={this.props.schema.id + '_language_' + setting.key}
                    id={setting.key}
                    label={label}
                    values={values}
                    helpText={helpText}
                    selected={(this.state[setting.key] && this.state[setting.key].split(',')) || []}
                    disabled={this.isDisabled(setting)}
                    setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                    onChange={(changedId, value) => this.handleChange(changedId, value.join(','))}
                    noOptionsMessage={descriptorOrStringToString(setting.no_result, this.props.intl)}
                />
            );
        }
        return (
            <DropdownSetting
                key={this.props.schema.id + '_language_' + setting.key}
                id={setting.key}
                label={label}
                values={values}
                helpText={helpText}
                value={this.state[setting.key] ?? values[0].value}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
            />
        );
    };

    buildRadioSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'radio') {
            return (<></>);
        }

        const options = setting.options || [];
        const values = options.map((o) => ({
            value: o.value,
            text: descriptorOrStringToString(
                o.display_name,
                this.props.intl,
                resolveOptionDisplayNameValues(o, this.props.config, this.state),
            )!,
        }));
        const defaultOption = values.find((v) => v.value === setting.default)?.value || values[0].value;

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <RadioSetting
                key={this.props.schema.id + '_radio_' + setting.key}
                id={setting.key}
                values={values}
                label={label}
                helpText={helpText}
                value={this.state[setting.key] ?? defaultOption}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
            />
        );
    };

    buildBannerSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || setting.type !== 'banner' || this.isDisabled(setting)) {
            return (<></>);
        }

        return (
            <div
                className={'banner ' + setting.banner_type}
                key={this.props.schema.id + '_banner_' + (setting.key ?? (typeof setting.label === 'string' ? setting.label : setting.label.id))}
            >
                <div className='banner__content'>
                    <span>
                        {setting.banner_type === 'warning' ? <WarningIcon additionalClassName='banner__icon'/> : null}
                        {this.renderBanner(setting)}
                    </span>
                </div>
            </div>
        );
    };

    buildGeneratedSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== 'generated') {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <GeneratedSetting
                key={this.props.schema.id + '_generated_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                regenerateHelpText={setting.regenerate_help_text}
                placeholder={descriptorOrStringToString(setting.placeholder, this.props.intl)}
                value={this.state[setting.key] ?? (setting.default || '')}
                disabled={this.isDisabled(setting)}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleGeneratedChange}
            />
        );
    };

    handleGeneratedChange = (id: string, s: string) => {
        this.handleChange(id, s.replace(/\+/g, '-').replace(/\//g, '_'));
    };

    handleChange = (id: string, value: any, confirm = false, doSubmit = false, warning = false) => {
        const saveNeeded: State['saveNeeded'] = this.state.saveNeeded === 'permissions' ? 'both' : 'config';

        const clientWarning = warning === false ? this.state.clientWarning : warning;

        let confirmNeededId = confirm ? id : this.state.confirmNeededId;
        if (id === this.state.confirmNeededId && !confirm) {
            confirmNeededId = '';
        }

        this.setState({
            saveNeeded,
            confirmNeededId,
            clientWarning,
            [id]: value,
        });

        if (doSubmit) {
            this.doSubmit(SchemaAdminSettings.getStateFromConfig);
        }

        this.props.setNavigationBlocked(true);
    };

    handlePermissionChange = (id: string, value: any) => {
        let saveNeeded = 'permissions';
        if (this.state.saveNeeded === 'config') {
            saveNeeded = 'both';
        }
        this.setState({
            saveNeeded,
            [id]: value,
        });

        this.props.setNavigationBlocked(true);
    };

    buildUsernameSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !setting.key || setting.type !== Constants.SettingsTypes.TYPE_USERNAME) {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <UserAutocompleteSetting
                key={this.props.schema.id + '_userautocomplete_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                placeholder={setting.placeholder}
                value={this.state[setting.key] ?? (setting.default || '')}
                disabled={this.isDisabled(setting)}
                onChange={this.handleChange}
            />
        );
    };

    buildJobsTableSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || setting.type !== 'jobstable') {
            return (<></>);
        }

        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <JobsTable
                key={this.props.schema.id + '_jobstable_' + setting.key}
                jobType={setting.job_type}
                getExtraInfoText={setting.render_job}
                disabled={this.isDisabled(setting)}
                createJobButtonText={descriptorOrStringToString(setting.label, this.props.intl)}
                createJobHelpText={helpText}
            />
        );
    };

    buildFileUploadSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || setting.type !== 'fileupload' || !setting.key) {
            return (<></>);
        }

        if (this.state[setting.key]) {
            const removeFile = (id: string, callback: () => void) => {
                const successCallback = () => {
                    this.handleChange(setting.key!, '');
                    this.setState({[setting.key!]: null, [`${setting.key}Error`]: null});
                };
                const errorCallback = (error: any) => {
                    callback();
                    this.setState({[setting.key!]: null, [`${setting.key}Error`]: error.message});
                };
                setting.remove_action(successCallback, errorCallback);
            };

            const label = renderLabel(setting, this.props.schema, this.props.intl);
            const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

            return (
                <RemoveFileSetting
                    id={this.props.schema.id}
                    key={this.props.schema.id + '_fileupload_' + setting.key}
                    label={label}
                    helpText={helpText}
                    removeButtonText={descriptorOrStringToString(setting.remove_button_text, this.props.intl)}
                    removingText={descriptorOrStringToString(setting.removing_text, this.props.intl)}
                    fileName={this.state[setting.key]}
                    onSubmit={removeFile}
                    disabled={this.isDisabled(setting)}
                    setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                />
            );
        }
        const uploadFile = (id: string, file: File, callback: (error?: string) => void) => {
            const successCallback = (filename: string) => {
                this.handleChange(id, filename);
                this.setState({[setting.key!]: filename, [`${setting.key}Error`]: null});
                if (callback && typeof callback === 'function') {
                    callback();
                }
            };
            const errorCallback = (error: any) => {
                this.setState({[`${setting.key}Error`]: error.message});
                if (callback && typeof callback === 'function') {
                    callback(error.message);
                }
            };
            setting.upload_action(file, successCallback, errorCallback);
        };

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        return (
            <FileUploadSetting
                id={setting.key}
                key={this.props.schema.id + '_fileupload_' + setting.key}
                label={label}
                helpText={helpText}
                uploadingText={descriptorOrStringToString(setting.uploading_text, this.props.intl)}
                disabled={this.isDisabled(setting)}
                fileType={setting.fileType}
                onSubmit={uploadFile}
                error={this.state[`${setting.key}Error`]}
            />
        );
    };

    buildCustomSetting = (setting: AdminDefinitionSetting) => {
        if (!this.props.schema || !(setting.type === 'custom')) {
            return (<></>);
        }

        const label = renderLabel(setting, this.props.schema, this.props.intl);
        const helpText = renderSettingHelpText(setting, this.props.schema, this.isDisabled(setting));

        const CustomComponent = setting.component;

        const componentInstance = (
            <CustomComponent
                key={this.props.schema.id + '_custom_' + setting.key}
                id={setting.key}
                label={label}
                helpText={helpText}
                value={this.state[setting.key]}
                disabled={this.isDisabled(setting)}
                config={this.props.config}
                license={this.props.license}
                setByEnv={isSetByEnv(setting.key, this.props.environmentConfig)}
                onChange={this.handleChange}
                registerSaveAction={this.registerSaveAction}
                setSaveNeeded={this.setSaveNeeded}
                unRegisterSaveAction={this.unRegisterSaveAction}
                cancelSubmit={this.cancelSubmit}
                showConfirm={this.state.showConfirmId === setting.key}
            />);

        // Show the plugin custom setting title
        // consistently as other settings with the Setting component
        if (setting.showTitle) {
            return (
                <Setting
                    key={this.props.schema.id + '_custom_' + setting.key}
                    label={label}
                    inputId={setting.key}
                    helpText={helpText}
                >
                    {componentInstance}
                </Setting>
            );
        }
        return componentInstance;
    };

    unRegisterSaveAction = (saveAction: () => Promise<{error?: {message?: string}}>) => {
        const indexOfSaveAction = this.saveActions.indexOf(saveAction);
        this.saveActions.splice(indexOfSaveAction, 1);
    };

    registerSaveAction = (saveAction: () => Promise<{error?: {message?: string}}>) => {
        this.saveActions.push(saveAction);
    };

    setSaveNeeded = () => {
        this.setState({saveNeeded: 'config'});
        this.props.setNavigationBlocked(true);
    };

    renderSettings = () => {
        const schema = this.props.schema;
        if (!schema) {
            return null;
        }

        const buildSettingsList = (settings: AdminDefinitionSetting[] | undefined) => {
            const settingsList: React.ReactNode[] = [];
            if (settings) {
                settings.forEach((setting) => {
                    if (this.buildSettingFunctions[setting.type] && !this.isHidden(setting)) {
                        settingsList.push(this.buildSettingFunctions[setting.type](setting));
                    }
                });
            }

            return settingsList;
        };

        let header;
        if ('header' in schema && schema.header && !this.props.plugin) {
            header = (
                <div className='banner'>
                    <SchemaText
                        text={schema.header}
                        isMarkdown={true}
                    />
                </div>
            );
        }

        let footer;
        if ('footer' in schema && schema.footer) {
            footer = (
                <div className='banner'>
                    <SchemaText
                        text={schema.footer}
                        isMarkdown={true}
                    />
                </div>
            );
        }

        const schemaSections = 'sections' in schema ? schema.sections : undefined;
        if ('settings' in schema && schema.settings && !schemaSections) {
            const settingsList = buildSettingsList(schema.settings);

            // Custom settings without showTitle (e.g. Localization Languages /
            // Auto-translation) each render their own AdminPanel and must be
            // direct flex children so schema-sections gap separates panels.
            // Ordinary flat settings stay in SettingsGroup so the gap is between
            // groups, not every individual control.
            const visibleSettings = schema.settings.filter((setting) => !this.isHidden(setting));
            const settingsSelfRenderPanels = visibleSettings.length > 0 && visibleSettings.every(
                (setting) => setting.type === Constants.SettingsTypes.TYPE_CUSTOM && !setting.showTitle,
            );

            if (settingsSelfRenderPanels) {
                return (
                    <div className='admin-console__schema-sections'>
                        {header}
                        {settingsList}
                        {footer}
                    </div>
                );
            }

            return (
                <div className='admin-console__schema-sections'>
                    <SettingsGroup container={false}>
                        {header}
                        {settingsList}
                        {footer}
                    </SettingsGroup>
                </div>
            );
        } else if (schemaSections) {
            const sections: React.ReactNode[] = [];

            schemaSections.forEach((section) => {
                if (this.isSectionHidden(section)) {
                    return;
                }

                const settingsList = buildSettingsList(section.settings);

                if (section.component) {
                    const CustomComponent = section.component;
                    sections.push((
                        <div
                            key={section.key}
                            data-testid={section.key}
                        >
                            <CustomComponent
                                settingsList={settingsList}
                                sectionTitle={section.title}
                                sectionDescription={section.description}
                                {...section.componentProps}
                            />
                        </div>
                    ));
                    return;
                }

                let header;
                if (section.header) {
                    header = (
                        <div className='banner'>
                            <SchemaText
                                text={section.header}
                                isMarkdown={true}
                            />
                        </div>
                    );
                }

                let footer;
                if (section.footer) {
                    footer = (
                        <div className='banner'>
                            <SchemaText
                                text={section.footer}
                                isMarkdown={true}
                            />
                        </div>
                    );
                }

                // Plugin enable/disable is handled in the metadata panel. This leftover
                // section only exists to hold schema footer (or a disabled-plugin warning).
                if (section.key.startsWith('PluginSettings.PluginStates') && section.key.endsWith('Enable.Section')) {
                    if (header || footer || settingsList.length > 0) {
                        sections.push(
                            <SettingsGroup
                                container={false}
                                key={section.key}
                            >
                                {header}
                                {settingsList}
                                {footer}
                            </SettingsGroup>,
                        );
                    }

                    return;
                }

                // Prefer Compass AdminPanel chrome when the section has a title,
                // description/subtitle, or license badge. Map legacy `subtitle` to
                // AdminSectionPanel's `description` so LDAP wizard and similar
                // sections pick up AdminPanel without a separate migration.
                const sectionDescription = section.description || section.subtitle;
                const useAdminPanel = Boolean(section.title || sectionDescription || section.license_sku);

                if (useAdminPanel) {
                    sections.push(
                        <AdminSectionPanel
                            key={section.key}
                            title={section.title}
                            description={sectionDescription}
                            licenseSku={section.license_sku}
                            data-testid={section.key}
                        >
                            {header}
                            {settingsList}
                            {footer}
                        </AdminSectionPanel>,
                    );
                } else if (!section.title && !section.subtitle) {
                    // Untitled sections that self-render AdminPanel (e.g. Membership
                    // Policies list) must not get legacy config-section card chrome.
                    sections.push(
                        <React.Fragment key={section.key}>
                            {header}
                            {settingsList}
                            {footer}
                        </React.Fragment>,
                    );
                } else {
                    // Legacy SettingsGroup path for remaining titled sections.
                    sections.push(
                        <div
                            className={'config-section'}
                            key={section.key}
                        >
                            <SettingsGroup
                                show={true}
                                title={section.title}
                                subtitle={section.subtitle}
                            >
                                <div className={'section-body'}>
                                    {header}
                                    {settingsList}
                                    {footer}
                                </div>
                            </SettingsGroup>
                        </div>,
                    );
                }
            });

            // Stack sections with the same gap as admin-console__content. Without
            // this, AdminSectionPanel siblings sit flush because Compass AdminPanel
            // has no outer margin and this wrapper is a single flex child of content.
            return (
                <div className='admin-console__schema-sections'>
                    {header}
                    {'settings' in schema && schema.settings && schema.settings.length > 0 && (
                        <SettingsGroup container={false}>
                            {buildSettingsList(schema.settings)}
                        </SettingsGroup>
                    )}
                    {sections}
                    {footer}
                </div>
            );
        }

        return null;
    };

    // The config as it would be saved: the stored config with the on-screen values applied.
    // It's cloned so that we aren't modifying data in the stores.
    buildConfigFromState = (schema: AdminDefinitionSubSectionSchema) => {
        return getConfigFromState(JSON.parse(JSON.stringify(this.props.config)), this.state, schema, this.isDisabled);
    };

    doSubmit = async (getStateFromConfig: (config: Partial<AdminConfig>, schema: AdminDefinitionSubSectionSchema, roles?: Record<string, Role>) => Partial<State>) => {
        if (!this.props.schema) {
            return;
        }

        const config = this.buildConfigFromState(this.props.schema);

        const {error} = await this.props.patchConfig(config);
        if (error) {
            this.setState({
                serverError: error.message,
                serverErrorId: error.id,
            });
        } else {
            this.setState({
                serverError: null,
                serverErrirId: null,
            });
            this.setState(getStateFromConfig(config, this.props.schema));
        }

        const results = [];
        for (const saveAction of this.saveActions) {
            results.push(saveAction());
        }

        const hasSaveActionError = await Promise.all(results).then((values) => values.some(((value) => value.error && value.error.message)));

        const hasError = this.state.serverError || hasSaveActionError;
        if (hasError) {
            this.setState({saving: false});
        } else {
            this.setState({saving: false, saveNeeded: false, confirmNeededId: '', showConfirmId: '', clientWarning: ''});
            this.props.setNavigationBlocked(false);
        }
    };

    cancelSubmit = () => {
        this.setState({
            showConfirmId: '',
        });
    };

    static getConfigValue(config: any, path: string) {
        const pathParts = path.split('.');

        return pathParts.reduce((obj, pathPart) => {
            if (!obj) {
                return null;
            }

            return obj[unescapePathPart(pathPart)];
        }, config);
    }

    isSetByEnv = (path: string) => {
        return Boolean(SchemaAdminSettings.getConfigValue(this.props.environmentConfig, path));
    };

    hybridSchemaAndComponent = () => {
        const schema = this.props.schema;
        if (schema && 'component' in schema && schema.component) {
            const CustomComponent = schema.component;
            return (
                <CustomComponent
                    {...this.props}
                    disabled={this.props.isDisabled}
                />
            );
        }
        return null;
    };

    canSave = () => {
        for (const setting of getSchemaSettings(this.props.schema)) {
            // Some settings are actually not settings (banner)
            // and don't have a key, skip those ones
            if (!('key' in setting) || !setting.key) {
                continue;
            }

            // don't validate elements set by env.
            if (isSetByEnv(setting.key, this.props.environmentConfig)) {
                continue;
            }

            if ('validate' in setting && setting.validate) {
                if ('isHidden' in setting) {
                    let hidden = false;
                    if (typeof setting.isHidden === 'function') {
                        hidden = setting.isHidden?.(this.props.config, this.state, this.props.license, this.props.enterpriseReady, this.props.consoleAccess, this.props.cloud, this.props.isCurrentUserSystemAdmin);
                    } else {
                        hidden = Boolean(setting.isHidden);
                    }

                    // MM-50952
                    // If the setting is hidden, then it is not being set in state so there is
                    // nothing to validate, and validation would fail anyways and prevent saving
                    // In practice, this only happens in custom cloud setup environments like RFQA
                    // where it sets things in the config file directly instead of in the environment
                    // (like cloud Mattermost does)
                    if (hidden) {
                        continue;
                    }
                }
                const result = setting.validate(this.state[setting.key]);
                if (!result.isValid()) {
                    return false;
                }
            }
        }

        return true;
    };

    render = () => {
        const schema = this.props.schema;
        if (schema && 'component' in schema && schema.component && (!('settings' in schema))) {
            const CustomComponent = schema.component;
            return (
                <CustomComponent
                    {...this.props}
                    disabled={this.props.isDisabled}
                />
            );
        }

        if (!schema) {
            return (
                <div className={'wrapper--fixed'}>
                    <AdminHeader>
                        <FormattedMessage
                            id='error.plugin_not_found.title'
                            defaultMessage='Plugin Not Found'
                        />
                    </AdminHeader>
                    <div className='admin-console__wrapper'>
                        <div className='admin-console__content'>
                            <p>
                                <FormattedMessage
                                    id='error.plugin_not_found.desc'
                                    defaultMessage='The plugin you are looking for does not exist.'
                                />
                            </p>
                            <Link
                                to={'plugin_management'}
                            >
                                <FormattedMessage
                                    id='admin.plugin.backToPlugins'
                                    defaultMessage='Go back to the Plugins'
                                />
                            </Link>
                        </div>
                    </div>
                </div>
            );
        }

        return (
            <div
                className={'wrapper--fixed ' + this.state.customComponentWrapperClass}
                data-testid={`sysconsole_section_${this.props.schema.id}`}
            >
                {this.renderTitle()}
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'>
                        {this.renderPluginMetadata()}
                        <form
                            className='form-horizontal'
                            role='form'
                            onSubmit={this.handleSubmit}
                        >
                            {this.renderSettings()}
                        </form>
                        {this.hybridSchemaAndComponent()}
                    </div>
                </div>
                <div className='admin-console-save'>
                    <SaveButton
                        saving={this.state.saving}
                        disabled={!this.state.saveNeeded || (this.canSave && !this.canSave())}
                        onClick={this.handleSubmit}
                        savingMessage={this.props.intl.formatMessage({id: 'admin.saving', defaultMessage: 'Saving Config...'})}
                    />
                    <WithTooltip
                        title={this.state?.serverError ?? ''}
                    >
                        <div
                            className='error-message'
                            data-testid='errorMessage'
                        >
                            <FormError
                                iconClassName='fa-exclamation-triangle'
                                textClassName='has-warning'
                                error={this.state.clientWarning}
                            />

                            <FormError error={this.state.serverError}/>
                        </div>
                    </WithTooltip>
                </div>
            </div>
        );
    };
}

export const renderLabel = (
    setting: AdminDefinitionSetting,
    schema: AdminDefinitionSubSectionSchema | null,
    intl: IntlShape,
) => {
    if (!schema || !setting.label) {
        return '';
    }

    if (typeof setting.label === 'string') {
        return setting.label;
    }

    return intl.formatMessage(setting.label);
};

export const renderSettingHelpText = (
    setting: AdminDefinitionSetting,
    schema: AdminDefinitionSubSectionSchema | null,
    isDisabled: boolean,
) => {
    if (!schema || setting.type === 'banner' || !setting.help_text) {
        return <span>{''}</span>;
    }

    let helpText;
    let isMarkdown;
    let helpTextValues;
    if ('disabled_help_text' in setting && setting.disabled_help_text && isDisabled) {
        helpText = setting.disabled_help_text;
        isMarkdown = setting.disabled_help_text_markdown;
        helpTextValues = setting.disabled_help_text_values;
    } else {
        helpText = setting.help_text;
        isMarkdown = setting.help_text_markdown;
        helpTextValues = setting.help_text_values;
    }

    return (
        <SchemaText
            isMarkdown={isMarkdown}
            text={helpText}
            textValues={helpTextValues}
        />
    );
};

export const isSetByEnv = (path: string, environmentConfig: Partial<EnvironmentConfig>) => {
    return Boolean(SchemaAdminSettings.getConfigValue(environmentConfig, path));
};

export const renderDropdownOptionHelpText = (option: AdminDefinitionSettingDropdownOption) => {
    if (!option.help_text) {
        return <span>{''}</span>;
    }

    return (
        <SchemaText
            isMarkdown={option.help_text_markdown}
            text={option.help_text}
            textValues={option.help_text_values}
        />
    );
};

export const setConfigValue = (config: any, path: string, value: any) => {
    function setValue(obj: any, pathParts: string[]) {
        const part = unescapePathPart(pathParts[0]);

        if (pathParts.length === 1) {
            obj[part] = value;
        } else {
            if (obj[part] == null) {
                obj[part] = {};
            }

            setValue(obj[part], pathParts.slice(1));
        }
    }

    setValue(config, path.split('.'));
};

export const getSettingValue = (
    setting: AdminDefinitionSetting,
    state: any,
    config: Partial<AdminConfig>,
    isDisabled: (setting: AdminDefinitionSetting) => boolean,
) => {
    // Force boolean values to false when disabled.
    if (setting.type === Constants.SettingsTypes.TYPE_BOOL) {
        if (isDisabled(setting)) {
            return false;
        }
    }
    if (!setting.key) {
        return undefined;
    }

    if (setting.type === Constants.SettingsTypes.TYPE_TEXT && setting.dynamic_value) {
        return setting.dynamic_value(state[setting.key], config, state);
    }

    // A multiple text setting is typed as a comma-separated list, so discard the whitespace and
    // empty entries that separating the values leaves behind before saving.
    if (setting.type === Constants.SettingsTypes.TYPE_TEXT && setting.multiple && Array.isArray(state[setting.key])) {
        return state[setting.key].map((value: string) => value.trim()).filter((value: string) => value !== '');
    }

    return state[setting.key];
};

export const getConfigFromState = (
    config: Partial<AdminConfig>,
    state: any,
    schema: AdminDefinitionSubSectionSchema,
    isDisabled: (setting: AdminDefinitionSetting) => boolean,
) => {
    if (schema) {
        const settings = getSchemaSettings(schema);

        // Recursively collect settings from expandable settings
        const collectSettingsRecursively = (settingsArray: AdminDefinitionSetting[]): AdminDefinitionSetting[] => {
            const allSettings: AdminDefinitionSetting[] = [];
            settingsArray.forEach((setting) => {
                allSettings.push(setting);
                if (setting.type === Constants.SettingsTypes.TYPE_EXPANDABLE_SETTING && setting.settings) {
                    allSettings.push(...collectSettingsRecursively(setting.settings));
                }
            });
            return allSettings;
        };

        const allSettings = collectSettingsRecursively(settings);

        allSettings.forEach((setting) => {
            if (!setting.key) {
                return;
            }

            if (setting.type === Constants.SettingsTypes.TYPE_PERMISSION) {
                setConfigValue(config, setting.key, null);
                return;
            }

            let value = getSettingValue(setting, state, config, isDisabled);
            const previousValue = SchemaAdminSettings.getConfigValue(config, setting.key);

            if ('onConfigSave' in setting && setting.onConfigSave) {
                value = setting.onConfigSave(value, previousValue);
            }

            setConfigValue(config, setting.key, value);
        });

        if ('onConfigSave' in schema && schema.onConfigSave) {
            return schema.onConfigSave(config);
        }
    }

    return config;
};

export default injectIntl(SchemaAdminSettings);
