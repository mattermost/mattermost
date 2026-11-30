// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef} from 'react';
import type {MessageDescriptor} from 'react-intl';
import {defineMessage} from 'react-intl';
import {connect, useDispatch, useSelector} from 'react-redux';

import type {PluginRedux, PluginSetting, PluginSettingSection} from '@mattermost/types/plugins';

import {getPlugins} from 'mattermost-redux/actions/admin';
import {createSelector} from 'mattermost-redux/selectors/create_selector';
import {appsFeatureFlagEnabled} from 'mattermost-redux/selectors/entities/apps';
import {isCurrentLicenseCloud} from 'mattermost-redux/selectors/entities/cloud';
import {getLicense} from 'mattermost-redux/selectors/entities/general';
import {getRoles} from 'mattermost-redux/selectors/entities/roles';

import {getAdminConsoleCustomComponents, getAdminConsoleCustomSections} from 'selectors/admin_console';

import usePluginStatusesSync from 'components/common/hooks/usePluginStatusesSync';

import {isUnlicensedAddOn} from 'utils/addons';
import {appsPluginID} from 'utils/apps';
import {Constants} from 'utils/constants';

import type {GlobalState} from 'types/store';
import type {AdminConsolePluginComponent, AdminConsolePluginCustomSection} from 'types/store/plugins';

import CustomPluginSettings from './custom_plugin_settings';
import getEnablePluginSetting from './enable_plugin_setting';

import {it} from '../admin_definition_helpers';
import {escapePathPart, getPluginEnabledConfigKey} from '../schema_admin_settings';
import type {AdminDefinitionSetting, AdminDefinitionSubSectionSchema, AdminDefinitionConfigSchemaSection} from '../types';

type OwnProps = {match: {params: {plugin_id: string}}};

function makeGetPluginSchema() {
    return createSelector(
        'makeGetPluginSchema',
        (state: GlobalState, pluginId: string) => state.entities.admin.plugins?.[pluginId],
        (state: GlobalState, pluginId: string) => getAdminConsoleCustomComponents(state, pluginId),
        (state: GlobalState, pluginId: string) => getAdminConsoleCustomSections(state, pluginId),
        (state) => appsFeatureFlagEnabled(state),
        isCurrentLicenseCloud,
        getLicense,
        (plugin: PluginRedux | undefined, customComponents: Record<string, AdminConsolePluginComponent>, customSections: Record<string, AdminConsolePluginCustomSection>, appsFeatureFlagIsEnabled, isCloudLicense, license) => {
            if (!plugin) {
                return null;
            }

            const unlicensedAddOn = isUnlicensedAddOn(plugin.required_add_on, license);

            const escapedPluginId = escapePathPart(plugin.id);
            const pluginEnabledConfigKey = getPluginEnabledConfigKey(plugin.id);

            const parsePluginSettings = (settings: PluginSetting[]) => {
                return settings.map((setting) => {
                    const key = setting.key.toLowerCase();
                    let component = null;
                    let bannerType = '';
                    let type = setting.type;
                    let displayName: string | MessageDescriptor = setting.display_name;
                    let isDisabled = it.any(it.stateIsFalse(pluginEnabledConfigKey), it.not(it.userHasWritePermissionOnResource('plugins')));

                    if (customComponents[key]) {
                        component = customComponents[key].component;
                        type = Constants.SettingsTypes.TYPE_CUSTOM;
                    } else if (setting.type === Constants.SettingsTypes.TYPE_CUSTOM) {
                        // Show a warning banner to enable the plugin in order to display the custom component.
                        type = Constants.SettingsTypes.TYPE_BANNER;
                        displayName = defineMessage({id: 'admin.plugin.customSetting.pluginDisabledWarning', defaultMessage: 'In order to view this setting, enable the plugin.'});
                        bannerType = 'warning';
                        isDisabled = it.any(
                            it.all(Boolean(plugin.active), it.stateIsTrue(pluginEnabledConfigKey)),
                            it.not(it.userHasWritePermissionOnResource('plugins')),
                        );
                    }

                    const isHidden = () => {
                        return (isCloudLicense && setting.hosting === 'on-prem') ||
                            (!isCloudLicense && setting.hosting === 'cloud');
                    };

                    return {
                        ...setting,
                        type,
                        key: 'PluginSettings.Plugins.' + escapedPluginId + '.' + key,
                        help_text_markdown: true,
                        label: displayName,
                        translate: Boolean(plugin.translate),
                        isDisabled,
                        isHidden,
                        banner_type: bannerType,
                        component,
                        showTitle: customComponents[key] ? customComponents[key].options.showTitle : false,
                    } as AdminDefinitionSetting;
                });
            };

            const parsePluginSettingSections = (sections: PluginSettingSection[]) => {
                return sections.map((section) => {
                    const key = section.key.toLowerCase();
                    let component;
                    let settings: AdminDefinitionSetting[] = [];
                    if (section.custom) {
                        if (customSections[key]) {
                            component = customSections[key]?.component;
                            settings = parsePluginSettings(section.settings);
                        } else if (section.fallback) {
                            settings = parsePluginSettings(section.settings);
                        } else {
                            // Show warning banner for custom sections when the plugin is disabled and there's no fallback.
                            settings = [{
                                key: key + 'disabledWarning',
                                type: Constants.SettingsTypes.TYPE_BANNER,
                                label: defineMessage({
                                    id: 'admin.plugin.customSection.pluginDisabledWarning',
                                    defaultMessage: 'In order to view this section, enable the plugin.',
                                }),
                                banner_type: 'warning',
                            }];
                        }
                    } else {
                        settings = parsePluginSettings(section.settings);
                    }

                    return {
                        key,
                        title: section.title,
                        subtitle: section.subtitle,
                        settings,
                        header: section.header,
                        footer: section.footer,
                        component,
                    } as AdminDefinitionConfigSchemaSection;
                });
            };

            let sections: AdminDefinitionConfigSchemaSection[] = [];
            let settings: AdminDefinitionSetting[] = [];
            if (plugin.settings_schema?.sections?.length) {
                sections = parsePluginSettingSections(plugin.settings_schema.sections);
            }
            if (plugin.settings_schema?.settings?.length) {
                settings = parsePluginSettings(plugin.settings_schema.settings);
            }

            if (unlicensedAddOn) {
                // Without this the page renders with no toggle at all.
                const addOnBanner = {
                    key: 'admin.plugin.addOn.notLicensedWarning',
                    type: Constants.SettingsTypes.TYPE_BANNER,
                    label: defineMessage({id: 'admin.plugin.addOn.notLicensedWarning', defaultMessage: 'This plugin is a licensed add-on. Your license does not include it, so it cannot be enabled. Contact your Mattermost account team to purchase it.'}),
                    banner_type: 'warning' as const,
                };

                sections = [{
                    key: pluginEnabledConfigKey + '.Section',
                    settings: [addOnBanner],
                }];
                settings = [];
            } else if (plugin.id !== appsPluginID || appsFeatureFlagIsEnabled) {
                const pluginEnableSetting = getEnablePluginSetting(plugin) as AdminDefinitionSetting;

                const hasAllCustomSectionsDisabled = Boolean(plugin.settings_schema?.sections?.length) && plugin.settings_schema?.sections?.every((s) => s.custom && !customSections[s.key.toLowerCase()]);
                const anyCustomSectionAllowsFallback = plugin.settings_schema?.sections?.some((s) => s.custom && s.fallback);

                if (plugin.settings_schema && hasAllCustomSectionsDisabled && !anyCustomSectionAllowsFallback) {
                    // If the plugin is composed of purely custom sections (e.g. Calls), it's disabled (custom components are not found), and none allow a fallback, we show a single warning. When a section allows a fallback we render the sections instead, so fallback-enabled ones stay configurable.
                    const warningBanner = {
                        key: 'admin.plugin.customSections.pluginDisabledWarning',
                        type: Constants.SettingsTypes.TYPE_BANNER,
                        label: defineMessage({id: 'admin.plugin.customSections.pluginDisabledWarning', defaultMessage: 'In order to view and configure plugin settings, enable the plugin.'}),
                        banner_type: 'warning' as const,
                    };

                    sections = [{
                        key: pluginEnabledConfigKey + '.Section',
                        settings: [pluginEnableSetting, warningBanner],
                    }];
                    settings = [];
                } else if (sections.length > 0) {
                    // The enable setting is hidden but must still be part of the schema so its config value seeds the form state; otherwise stateIsFalse(pluginEnabledConfigKey) reads undefined and disables every setting.
                    sections.unshift({
                        key: pluginEnabledConfigKey + '.Section',
                        settings: [pluginEnableSetting],
                    });
                } else {
                    // Otherwise we retain existing behaviour and add the setting in front.
                    settings.unshift(pluginEnableSetting);
                }
            }

            if (sections.length > 0 && settings.length > 0) {
                sections.unshift({
                    key: pluginEnabledConfigKey + '.Section',
                    settings,
                });
                settings = [];
            }

            const checkDisableSetting = (s: Partial<AdminDefinitionSetting>) => {
                if (s.isDisabled) {
                    s.isDisabled = it.any(s.isDisabled, it.not(it.userHasWritePermissionOnResource('plugins')));
                } else {
                    s.isDisabled = it.not(it.userHasWritePermissionOnResource('plugins'));
                }
            };

            // The unlicensed add-on page is a single banner, and buildBannerSetting
            // renders nothing for a disabled setting, so disabling it would leave a
            // read-only admin no toggle and no reason why.
            if (!unlicensedAddOn) {
                if (sections.length > 0) {
                    sections.forEach((section) => section.settings.forEach(checkDisableSetting));
                } else {
                    settings.forEach(checkDisableSetting);
                }
            }

            return {
                ...plugin.settings_schema,
                id: plugin.id,
                stateKey: plugin.id,
                name: plugin.name,
                header: undefined,
                footer: unlicensedAddOn ? undefined : plugin.settings_schema?.footer,
                settings: sections.length > 0 ? undefined : settings,
                sections: sections.length > 0 ? sections : undefined,
                translate: Boolean(plugin.translate),
            } as AdminDefinitionSubSectionSchema;
        },
    );
}

function makeMapStateToProps() {
    const getPluginSchema = makeGetPluginSchema();

    return (state: GlobalState, ownProps: OwnProps) => {
        const pluginId = ownProps.match.params.plugin_id;

        return {
            schema: getPluginSchema(state, pluginId),
            roles: getRoles(state),
            plugin: state.entities.admin.plugins?.[pluginId],
            pluginStatus: state.entities.admin.pluginStatuses?.[pluginId],
            pluginVersion: state.entities.admin.pluginStatuses?.[pluginId]?.version,
        };
    };
}

const ConnectedCustomPluginSettings = connect(makeMapStateToProps)(CustomPluginSettings);

// Wrap the legacy class-based settings component so it can subscribe to plugin status changes
// and refetch on demand while the page is mounted.
export default function CustomPluginSettingsWithStatusesSync(props: React.ComponentProps<typeof ConnectedCustomPluginSettings>) {
    const dispatch = useDispatch();
    const pluginId = props.match.params.plugin_id;
    const pluginStatuses = usePluginStatusesSync({fetchOnMount: true});
    const statusVersion = pluginStatuses?.[pluginId]?.version;
    const manifestVersion = useSelector((state: GlobalState) => state.entities.admin.plugins?.[pluginId]?.version);

    // The settings schema comes from the plugin manifests, which are only fetched when the System
    // Console loads. When the plugin is replaced by a different version (for example switching Calls
    // between v1 and v2), the statuses refresh but the manifests do not, so the page would show the
    // old version's settings until a reload. Refetch once per observed version to avoid looping if
    // the two never agree. A failed refetch clears the guard, so the next statuses update retries.
    const refetchedFor = useRef<string | undefined>(undefined);
    useEffect(() => {
        if (statusVersion && manifestVersion && statusVersion !== manifestVersion && refetchedFor.current !== statusVersion) {
            refetchedFor.current = statusVersion;
            (async () => {
                const result = await dispatch(getPlugins());
                if (result.error) {
                    refetchedFor.current = undefined;
                }
            })();
        }
    }, [dispatch, pluginStatuses, statusVersion, manifestVersion]);

    // The form state is only rebuilt from the config when the plugin id or the config object changes,
    // so remount it when the plugin version changes to rebuild it from the new schema.
    return (
        <ConnectedCustomPluginSettings
            key={`${pluginId}-${manifestVersion}`}
            {...props}
        />
    );
}
