// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {forwardRef, useState, useEffect, useCallback, useMemo, useRef, type JSX} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {GenericModal} from '@mattermost/components';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import {
    ACCESS_CONTROL_POLICY_TYPE_SYSTEM_SETTING,
    type AccessControlPolicy,
    type AccessControlPolicyRule,
} from '@mattermost/types/access_control';
import type {AccessControlSettings} from '@mattermost/types/config';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {CHANNEL_ATTRIBUTES_OBJECT_TYPE} from '@mattermost/types/properties_user';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BlockableLink from 'components/admin_console/blockable_link';
import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu';
import SaveButton from 'components/save_button';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';
import TextSetting from 'components/widgets/settings/text_setting';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {useEnabledSessionAttributeFields} from 'hooks/useEnabledSessionAttributeFields';
import {getHistory} from 'utils/browser_history';

import CELEditor from '../../access_control/editors/cel_editor/editor';
import {hasUsableAttributes, isSimpleExpression, mergeSessionAttributes, toCELEditorAttributes} from '../../access_control/editors/shared';
import TableEditor from '../../access_control/editors/table_editor/table_editor';
import {roleMessages} from '../../permission_policies/roles';
import {
    AVAILABLE_SYSTEM_SETTINGS,
    SCOPED_CONFIGURATION_EDIT_ROUTE,
    SCOPED_CONFIGURATION_LIST_ROUTE,
    SCOPED_CONFIGURATION_ROLES,
    getSystemSettingDefinition,
    stringifySystemSettingValue,
    type SystemSettingConfigDefinition,
} from '../settings';

import './scoped_configuration_details.scss';

const AddSettingMenuTrigger = forwardRef<HTMLButtonElement, MenuButtonComponentProps>((props, ref) => {
    const {children, ...rest} = props;
    return (
        <Button
            {...rest}
            ref={ref}
            emphasis='tertiary'
            size='small'
            className='sc-add-setting-button'
            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
        >
            {children}
        </Button>
    );
});
AddSettingMenuTrigger.displayName = 'AddSettingMenuTrigger';

const panelMessages = defineMessages({
    whoTitle: {
        id: 'admin.scoped_configuration.edit.who.title',
        defaultMessage: 'Who this policy applies to',
        description: 'Section title for selecting the target role in the Scoped Configuration policy editor',
    },
    whoSubtitle: {
        id: 'admin.scoped_configuration.edit.who.subtitle',
        defaultMessage: 'Define rules based on user and session attributes and values',
        description: 'Section subtitle explaining how Scoped Configuration policies target users and sessions',
    },
    attributesTitle: {
        id: 'admin.scoped_configuration.edit.who.attributes_title',
        defaultMessage: 'Attribute requirements',
        description: 'Panel title for the attribute rule editor in Scoped Configuration',
    },
    attributesSubtitle: {
        id: 'admin.scoped_configuration.edit.who.attributes_subtitle',
        defaultMessage: 'Select attributes and values that users or sessions must match for this policy',
        description: 'Panel subtitle for the attribute rule editor in Scoped Configuration',
    },
    switchToAdvanced: {
        id: 'admin.scoped_configuration.edit.switch_to_advanced',
        defaultMessage: 'Switch to Advanced Mode',
        description: 'Button label to switch the attribute rule editor from table mode to CEL mode',
    },
    switchToSimple: {
        id: 'admin.scoped_configuration.edit.switch_to_simple',
        defaultMessage: 'Switch to Simple Mode',
        description: 'Button label to switch the attribute rule editor from CEL mode to table mode',
    },
    settingsTitle: {
        id: 'admin.scoped_configuration.edit.settings.title',
        defaultMessage: 'What configuration settings are overridden',
        description: 'Panel title for selecting overridden configuration settings and values',
    },
    settingsSubtitle: {
        id: 'admin.scoped_configuration.edit.settings.subtitle',
        defaultMessage: 'These values override the default System Console settings when policy conditions are met',
        description: 'Panel subtitle explaining how overridden configuration values apply',
    },
    deleteTitle: {
        id: 'admin.scoped_configuration.edit.delete.title',
        defaultMessage: 'Delete policy',
        description: 'Panel title for deleting an existing scoped configuration policy',
    },
    deleteSubtitle: {
        id: 'admin.scoped_configuration.edit.delete.subtitle',
        defaultMessage: 'This policy will be deleted and cannot be recovered.',
        description: 'Panel subtitle warning that policy deletion is permanent',
    },
    deleteButton: {
        id: 'admin.scoped_configuration.edit.delete.button',
        defaultMessage: 'Delete',
        description: 'Button label to open the delete confirmation modal for a scoped configuration policy',
    },
    boolTrue: {
        id: 'admin.true',
        defaultMessage: 'True',
    },
    boolFalse: {
        id: 'admin.false',
        defaultMessage: 'False',
    },
});

type EditorMode = 'cel' | 'table';

interface SettingEntry {
    key: string;
    value: string;
}

interface PolicyActions {
    fetchPolicy: (id: string) => Promise<ActionResult>;
    createPolicy: (policy: AccessControlPolicy) => Promise<ActionResult>;
    deletePolicy: (id: string) => Promise<ActionResult>;
    setNavigationBlocked: (blocked: boolean) => void;
}

export interface ScopedConfigurationDetailsProps {
    policy?: AccessControlPolicy;
    policyId?: string;
    prefillSettingKey?: string;
    accessControlSettings: AccessControlSettings;
    sessionAttributesEnabled: boolean;
    actions: PolicyActions;
}

function extractSettingEntries(rules: AccessControlPolicyRule[]): SettingEntry[] {
    const entries: SettingEntry[] = [];
    const seen = new Set<string>();
    for (const rule of rules) {
        const values = rule.metadata?.values;
        for (const key of rule.actions || []) {
            if (seen.has(key)) {
                continue;
            }
            seen.add(key);
            const def = getSystemSettingDefinition(key);
            const strValue = stringifySystemSettingValue(values?.[key]);
            entries.push({
                key,
                value: strValue ?? def?.defaultValue ?? '',
            });
        }
    }
    return entries;
}

function ScopedConfigurationDetails({
    policy,
    policyId,
    prefillSettingKey,
    actions,
    accessControlSettings,
    sessionAttributesEnabled,
}: ScopedConfigurationDetailsProps): JSX.Element {
    const [policyName, setPolicyName] = useState(policy?.name || '');
    const [expression, setExpression] = useState('');
    const [selectedRole, setSelectedRole] = useState(policy?.roles?.[0] || 'system_user');
    const [selectedSettings, setSelectedSettings] = useState<SettingEntry[]>(() => {
        if (policyId) {
            return extractSettingEntries(policy?.rules || []);
        }
        if (prefillSettingKey) {
            const def = getSystemSettingDefinition(prefillSettingKey);
            if (def) {
                return [{key: def.key, value: def.defaultValue}];
            }
        }
        return [];
    });
    const [serverError, setServerError] = useState<string | undefined>(undefined);
    const [editorMode, setEditorMode] = useState<EditorMode>('table');
    const [saveNeeded, setSaveNeeded] = useState(false);
    const [saving, setSaving] = useState(false);
    const [autocompleteResult, setAutocompleteResult] = useState<UserPropertyField[]>([]);
    const [attributesLoaded, setAttributesLoaded] = useState(false);
    const [showDeleteConfirmationModal, setShowDeleteConfirmationModal] = useState(false);
    const [pageLoaded, setPageLoaded] = useState(false);
    const [loadFailed, setLoadFailed] = useState(false);

    const {formatMessage} = useIntl();
    const abacActions = useChannelAccessControlActions();

    const userFields = useMemo(
        () => autocompleteResult.filter((f) => f.object_type !== CHANNEL_ATTRIBUTES_OBJECT_TYPE),
        [autocompleteResult],
    );
    const sessionFields = useEnabledSessionAttributeFields(sessionAttributesEnabled);
    const mergedAttributes = useMemo(
        () => mergeSessionAttributes(userFields, sessionFields),
        [userFields, sessionFields],
    );
    const celUserAttributes = useMemo(
        () => toCELEditorAttributes(mergedAttributes, accessControlSettings.EnableUserManagedAttributes),
        [mergedAttributes, accessControlSettings.EnableUserManagedAttributes],
    );

    const noUsableAttributes = attributesLoaded && !sessionAttributesEnabled && !hasUsableAttributes(userFields, accessControlSettings.EnableUserManagedAttributes);

    useEffect(() => {
        setPageLoaded(false);
        if (!policyId) {
            setPolicyName('');
            setExpression('');
            setSelectedRole('system_user');
            setEditorMode('table');
            setSaveNeeded(false);
            setServerError(undefined);
            if (prefillSettingKey) {
                const def = getSystemSettingDefinition(prefillSettingKey);
                setSelectedSettings(def ? [{key: def.key, value: def.defaultValue}] : []);
            } else {
                setSelectedSettings([]);
            }
        }
        loadPage().finally(() => setPageLoaded(true));
    }, [policyId, prefillSettingKey]);

    const loadPage = async (): Promise<void> => {
        setLoadFailed(false);

        const fieldsPromise = abacActions.getAccessControlFields('', 100).then((result) => {
            if (result.data) {
                setAutocompleteResult(result.data);
            }
            setAttributesLoaded(true);
        });

        if (policyId) {
            const policyPromise = actions.fetchPolicy(policyId).then((result: ActionResult) => {
                if (result.error) {
                    setLoadFailed(true);
                    setServerError(result.error.message || formatMessage({
                        id: 'admin.scoped_configuration.edit.error.load',
                        defaultMessage: 'Failed to load policy',
                        description: 'Error title when fetching a scoped configuration policy fails',
                    }));
                    return;
                }
                const loaded: AccessControlPolicy | undefined = result.data;
                if (loaded && loaded.type !== ACCESS_CONTROL_POLICY_TYPE_SYSTEM_SETTING) {
                    setLoadFailed(true);
                    setServerError(formatMessage({
                        id: 'admin.scoped_configuration.edit.error.wrong_type',
                        defaultMessage: 'The requested policy is not a scoped configuration policy.',
                        description: 'Error message when navigating to the Scoped Configuration editor with a non-system_setting policy ID',
                    }));
                    return;
                }
                const rules = loaded?.rules || [];
                const loadedExpression = rules[0]?.expression || '';

                setPolicyName(loaded?.name || '');
                setSelectedRole(loaded?.roles?.[0] || 'system_user');
                setExpression(loadedExpression);
                setSelectedSettings(extractSettingEntries(rules));
                setEditorMode(isSimpleExpression(loadedExpression) ? 'table' : 'cel');
            });
            await Promise.all([fieldsPromise, policyPromise]);
        } else {
            await fieldsPromise;
        }
    };

    const markDirty = useCallback(() => {
        setSaveNeeded(true);
        actions.setNavigationBlocked(true);
    }, [actions]);

    const preSaveCheck = () => {
        if (policyName.trim().length === 0) {
            setServerError(formatMessage({
                id: 'admin.scoped_configuration.edit.error.name_required',
                defaultMessage: 'Please add a name to the policy',
                description: 'Validation error when saving a scoped configuration policy without a name',
            }));
            return false;
        }
        if (expression.trim().length === 0) {
            setServerError(formatMessage({
                id: 'admin.scoped_configuration.edit.error.expression_required',
                defaultMessage: 'Please add an expression to the policy',
                description: 'Validation error when saving a scoped configuration policy without an attribute expression',
            }));
            return false;
        }
        if (!SCOPED_CONFIGURATION_ROLES.some((role) => role.value === selectedRole)) {
            setServerError(formatMessage({
                id: 'admin.scoped_configuration.edit.error.role_required',
                defaultMessage: 'Please select a role',
                description: 'Validation error when saving a scoped configuration policy without a valid target role',
            }));
            return false;
        }
        if (selectedSettings.length === 0) {
            setServerError(formatMessage({
                id: 'admin.scoped_configuration.edit.error.settings_required',
                defaultMessage: 'Please select at least one configuration setting',
                description: 'Validation error when saving a scoped configuration policy without any overridden settings',
            }));
            return false;
        }
        for (const entry of selectedSettings) {
            const def = getSystemSettingDefinition(entry.key);
            if (!def) {
                continue;
            }
            let valid = false;
            if (def.valueType === 'bool') {
                valid = entry.value === 'true' || entry.value === 'false';
            } else if (def.valueType === 'number') {
                const trimmed = entry.value.trim();
                valid = (/^-?\d+$/).test(trimmed) && Number.isSafeInteger(Number(trimmed));
            } else if (def.valueType === 'select') {
                valid = Boolean(def.options?.some((opt) => opt.value === entry.value));
            } else if (def.valueType === 'string') {
                valid = true;
            }
            if (!valid) {
                setServerError(formatMessage({
                    id: 'admin.scoped_configuration.edit.error.invalid_value',
                    defaultMessage: 'Please enter a valid value for {setting}',
                    description: 'Validation error when an overridden setting value is invalid for its data type',
                }, {setting: formatMessage(def.label)}));
                return false;
            }
        }
        return true;
    };

    const saveInProgress = useRef(false);

    const handleSubmit = async () => {
        if (saveInProgress.current || !preSaveCheck()) {
            return;
        }
        saveInProgress.current = true;
        setSaving(true);
        setServerError(undefined);

        try {
            const trimmedExpression = expression.trim();
            const rules: AccessControlPolicyRule[] = selectedSettings.map((entry) => {
                const def = getSystemSettingDefinition(entry.key);
                let typedValue: boolean | number | string = entry.value;
                if (def?.valueType === 'bool') {
                    typedValue = entry.value === 'true';
                } else if (def?.valueType === 'number') {
                    typedValue = Number(entry.value.trim());
                }
                return {
                    actions: [entry.key],
                    expression: trimmedExpression,
                    metadata: {
                        values: {[entry.key]: typedValue},
                    },
                };
            });

            const result = await actions.createPolicy({
                id: policyId || '',
                name: policyName.trim(),
                rules,
                roles: [selectedRole],
                type: ACCESS_CONTROL_POLICY_TYPE_SYSTEM_SETTING,
            });

            if (result.error) {
                if (result.error.server_error_id === 'app.pap.save_policy.name_exists.app_error') {
                    setServerError(formatMessage({
                        id: 'admin.scoped_configuration.edit.name_exists',
                        defaultMessage: 'A policy with this name already exists. Please choose a different name.',
                        description: 'Error message when saving a scoped configuration policy with a duplicate name',
                    }));
                } else {
                    setServerError(result.error.message);
                }
                return;
            }

            setSaveNeeded(false);
            actions.setNavigationBlocked(false);
            if (!policyId && result.data?.id) {
                getHistory().replace(`${SCOPED_CONFIGURATION_EDIT_ROUTE}/${result.data.id}`);
            }
            getHistory().push(SCOPED_CONFIGURATION_LIST_ROUTE);
        } finally {
            setSaving(false);
            saveInProgress.current = false;
        }
    };

    const handleDelete = async () => {
        if (!policyId) {
            return;
        }
        try {
            const result = await actions.deletePolicy(policyId);
            if (result.error) {
                setServerError(formatMessage({
                    id: 'admin.scoped_configuration.edit.error.delete',
                    defaultMessage: 'Error deleting policy: {error}',
                    description: 'Error message when deleting a scoped configuration policy fails',
                }, {error: String(result.error.message || result.error)}));
                return;
            }
            actions.setNavigationBlocked(false);
            getHistory().push(SCOPED_CONFIGURATION_LIST_ROUTE);
        } catch (error: unknown) {
            setServerError(formatMessage({
                id: 'admin.scoped_configuration.edit.error.delete',
                defaultMessage: 'Error deleting policy: {error}',
                description: 'Error message when deleting a scoped configuration policy fails',
            }, {error: error instanceof Error ? error.message : String(error)}));
        }
    };

    const addSetting = (def: SystemSettingConfigDefinition) => {
        if (!selectedSettings.some((item) => item.key === def.key)) {
            setSelectedSettings((prev) => [...prev, {key: def.key, value: def.defaultValue}]);
            markDirty();
        }
    };

    const updateSettingValue = (key: string, value: string) => {
        setSelectedSettings((prev) => prev.map((item) => (item.key === key ? {...item, value} : item)));
        markDirty();
    };

    const removeSetting = (key: string) => {
        setSelectedSettings((prev) => prev.filter((item) => item.key !== key));
        markDirty();
    };

    const renderSettingValueControl = (entry: SettingEntry, def?: SystemSettingConfigDefinition) => {
        const settingLabel = def ? formatMessage(def.label) : entry.key;

        if (!def || def.valueType === 'string' || def.valueType === 'number') {
            return (
                <input
                    id={`sc-setting-value-${entry.key}`}
                    data-testid={`sc-setting-value-${entry.key}`}
                    type={def?.valueType === 'number' ? 'number' : 'text'}
                    className='form-control sc-setting-input'
                    value={entry.value}
                    aria-label={settingLabel}
                    onChange={(e) => updateSettingValue(entry.key, e.target.value)}
                />
            );
        }

        if (def.valueType === 'bool') {
            const currentLabel = entry.value === 'true' ? formatMessage(panelMessages.boolTrue) : formatMessage(panelMessages.boolFalse);
            return (
                <Menu.Container
                    menuButton={{
                        id: `sc-setting-value-btn-${entry.key}`,
                        class: 'sc-value-dropdown-button',
                        children: (
                            <>
                                <span>{currentLabel}</span>
                                <i className='icon icon-chevron-down'/>
                            </>
                        ),
                    }}
                    menu={{
                        id: `sc-setting-value-menu-${entry.key}`,
                        'aria-label': settingLabel,
                    }}
                >
                    {(['true', 'false'] as const).map((boolVal) => {
                        const optionLabel = boolVal === 'true' ? formatMessage(panelMessages.boolTrue) : formatMessage(panelMessages.boolFalse);
                        return (
                            <Menu.Item
                                key={boolVal}
                                id={`sc-setting-option-${entry.key}-${boolVal}`}
                                onClick={() => updateSettingValue(entry.key, boolVal)}
                                labels={<span>{optionLabel}</span>}
                                trailingElements={entry.value === boolVal ? <i className='icon icon-check'/> : undefined}
                            />
                        );
                    })}
                </Menu.Container>
            );
        }

        const options = def.options || [];
        const selectedOption = options.find((opt) => opt.value === entry.value);
        const currentLabel = selectedOption ? formatMessage(selectedOption.label) : entry.value;

        return (
            <Menu.Container
                menuButton={{
                    id: `sc-setting-value-btn-${entry.key}`,
                    class: 'sc-value-dropdown-button',
                    children: (
                        <>
                            <span>{currentLabel}</span>
                            <i className='icon icon-chevron-down'/>
                        </>
                    ),
                }}
                menu={{
                    id: `sc-setting-value-menu-${entry.key}`,
                    'aria-label': settingLabel,
                }}
            >
                {options.map((opt) => (
                    <Menu.Item
                        key={opt.value}
                        id={`sc-setting-option-${entry.key}-${opt.value}`}
                        onClick={() => updateSettingValue(entry.key, opt.value)}
                        labels={<span>{formatMessage(opt.label)}</span>}
                        trailingElements={entry.value === opt.value ? <i className='icon icon-check'/> : undefined}
                    />
                ))}
            </Menu.Container>
        );
    };

    const availableToAdd = AVAILABLE_SYSTEM_SETTINGS.filter(
        (def) => !selectedSettings.some((entry) => entry.key === def.key),
    );

    const complexInCEL = editorMode === 'cel' && !isSimpleExpression(expression);
    let toggleTooltip: string | undefined;
    if (noUsableAttributes) {
        toggleTooltip = formatMessage({
            id: 'admin.scoped_configuration.edit.no_usable_attributes_tooltip',
            defaultMessage: 'Please configure user attributes to use the editor.',
            description: 'Tooltip shown on the mode toggle button when no user or session attributes are available',
        });
    } else if (complexInCEL) {
        toggleTooltip = formatMessage({
            id: 'admin.scoped_configuration.edit.complex_expression_tooltip',
            defaultMessage: 'Complex expression detected. Simple expressions editor is not available at the moment.',
            description: 'Tooltip shown on the mode toggle button when the CEL expression cannot be represented in simple table mode',
        });
    }

    let editorModeButton = (
        <Button
            disabled={noUsableAttributes || complexInCEL}
            emphasis='primary'
            onClick={() => setEditorMode(editorMode === 'table' ? 'cel' : 'table')}
        >
            <FormattedMessage {...(editorMode === 'table' ? panelMessages.switchToAdvanced : panelMessages.switchToSimple)}/>
        </Button>
    );
    if (toggleTooltip) {
        editorModeButton = (
            <WithTooltip title={toggleTooltip}>
                {editorModeButton}
            </WithTooltip>
        );
    }

    const selectedRoleDef = SCOPED_CONFIGURATION_ROLES.find((r) => r.value === selectedRole);

    return (
        <div className='wrapper--fixed ScopedConfigurationSettings'>
            <AdminHeader withBackButton={true}>
                <div>
                    <BlockableLink
                        to={SCOPED_CONFIGURATION_LIST_ROUTE}
                        className='fa fa-angle-left back'
                    />
                    <FormattedMessage
                        id='admin.scoped_configuration.edit.title'
                        defaultMessage='Scoped Configuration Policy'
                        description='Page header title when creating or editing a scoped configuration policy'
                    />
                </div>
            </AdminHeader>
            {pageLoaded && loadFailed && (
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'>
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='danger'
                                title={formatMessage({
                                    id: 'admin.scoped_configuration.edit.error.load',
                                    defaultMessage: 'Failed to load policy',
                                    description: 'Error title when fetching a scoped configuration policy fails',
                                })}
                                description={serverError}
                            />
                        </div>
                    </div>
                </div>
            )}
            {pageLoaded && !loadFailed && (
                <>
                    <div className='admin-console__wrapper'>
                        <div className='admin-console__content'>
                            <div className='admin-console__setting-group'>
                                <TextSetting
                                    id='admin.scoped_configuration.edit.policyName'
                                    label={
                                        <FormattedMessage
                                            id='admin.scoped_configuration.edit.policyName.label'
                                            defaultMessage='Policy name:'
                                            description='Input label for the name of a scoped configuration policy'
                                        />
                                    }
                                    value={policyName}
                                    placeholder={formatMessage({
                                        id: 'admin.scoped_configuration.edit.policyName.placeholder',
                                        defaultMessage: 'Add a unique policy name',
                                        description: 'Placeholder text for the scoped configuration policy name input',
                                    })}
                                    onChange={(_, value) => {
                                        setPolicyName(value);
                                        markDirty();
                                    }}
                                    labelClassName='col-sm-4 vertically-centered-label'
                                    inputClassName='col-sm-8'
                                    autoFocus={policyId === undefined}
                                />
                            </div>

                            <div className='sc-info-notice'>
                                <SectionNotice
                                    type='info'
                                    title={
                                        <FormattedMessage
                                            id='admin.scoped_configuration.edit.info_banner.title'
                                            defaultMessage='Configuration settings defined in this policy override the default System Console values when its conditions are met'
                                            description='Info banner title explaining how scoped configuration policies override System Console defaults'
                                        />
                                    }
                                    description={
                                        <FormattedMessage
                                            id='admin.scoped_configuration.edit.info_banner.evaluation_order'
                                            defaultMessage='Evaluation order: Matching scoped configuration policy (most recently updated policy wins if multiple match) -> System Console default setting.'
                                            description='Info banner description explaining the precedence order for scoped configuration overrides'
                                        />
                                    }
                                />
                            </div>

                            {noUsableAttributes && (
                                <div className='admin-console__warning-notice'>
                                    <SectionNotice
                                        type='warning'
                                        title={
                                            <FormattedMessage
                                                id='admin.scoped_configuration.edit.notice.title'
                                                defaultMessage='Please add user attributes and values to use Attribute-Based Access Control'
                                                description='Warning notice title when no user attributes are configured for Scoped Configuration'
                                            />
                                        }
                                        description={formatMessage({
                                            id: 'admin.scoped_configuration.edit.notice.text',
                                            defaultMessage: 'You haven\'t configured any user attributes yet. Attribute-Based Access Control requires user attributes that are either synced from an external system (like LDAP or SAML) or manually configured and enabled on this server.',
                                            description: 'Warning notice body explaining how to configure user attributes before authoring policies',
                                        })}
                                        primaryButtonLabel={formatMessage({
                                            id: 'admin.scoped_configuration.edit.notice.button',
                                            defaultMessage: 'Configure user attributes',
                                            description: 'Button label in the warning notice navigating to the user attributes configuration page',
                                        })}
                                        onPrimaryAction={() => {
                                            getHistory().push('/admin_console/system_attributes/manage_attributes');
                                        }}
                                    />
                                </div>
                            )}

                            <AdminPanel
                                id='scoped_configuration_who'
                                title={panelMessages.whoTitle}
                                subtitle={panelMessages.whoSubtitle}
                            >
                                <div className='sc-role-selector'>
                                    <span className='sc-role-selector-label'>
                                        <FormattedMessage
                                            id='admin.scoped_configuration.edit.who.role_label'
                                            defaultMessage='Select a role from the predefined list of system roles'
                                            description='Label beside the target system role dropdown in Scoped Configuration'
                                        />
                                    </span>
                                    <Menu.Container
                                        menuButton={{
                                            id: 'sc-role-selector-btn',
                                            class: 'sc-role-dropdown-button',
                                            children: (
                                                <>
                                                    <span>
                                                        {selectedRoleDef ? formatMessage(selectedRoleDef.label) : formatMessage(roleMessages.selectRole)}
                                                    </span>
                                                    <i className='icon icon-chevron-down'/>
                                                </>
                                            ),
                                        }}
                                        menu={{
                                            id: 'sc-role-selector-menu',
                                            'aria-label': formatMessage({
                                                id: 'admin.scoped_configuration.edit.who.role_menu_aria',
                                                defaultMessage: 'Role selection menu',
                                                description: 'Accessible label for the system role dropdown menu in Scoped Configuration',
                                            }),
                                        }}
                                    >
                                        {SCOPED_CONFIGURATION_ROLES.map((role) => (
                                            <Menu.Item
                                                key={role.value}
                                                id={`sc-role-option-${role.value}`}
                                                onClick={() => {
                                                    setSelectedRole(role.value);
                                                    markDirty();
                                                }}
                                                labels={
                                                    <>
                                                        <span>{formatMessage(role.label)}</span>
                                                        <span>{formatMessage(role.description)}</span>
                                                    </>
                                                }
                                                trailingElements={selectedRole === role.value ? <i className='icon icon-check'/> : undefined}
                                            />
                                        ))}
                                    </Menu.Container>
                                </div>
                            </AdminPanel>

                            <AdminPanel
                                id='scoped_configuration_attributes'
                                title={panelMessages.attributesTitle}
                                subtitle={panelMessages.attributesSubtitle}
                                button={editorModeButton}
                            >
                                {editorMode === 'cel' ? (
                                    <CELEditor
                                        value={expression}
                                        onChange={(val) => {
                                            setExpression(val);
                                            markDirty();
                                        }}
                                        disabled={noUsableAttributes || saving}
                                        userAttributes={celUserAttributes}
                                        resourceAttributes={[]}
                                    />
                                ) : (
                                    <TableEditor
                                        value={expression}
                                        onChange={(val) => {
                                            setExpression(val);
                                            markDirty();
                                        }}
                                        disabled={noUsableAttributes || saving}
                                        userAttributes={mergedAttributes}
                                        onParseError={() => setEditorMode('cel')}
                                        enableUserManagedAttributes={accessControlSettings.EnableUserManagedAttributes}
                                        actions={abacActions}
                                    />
                                )}
                            </AdminPanel>

                            <AdminPanel
                                id='scoped_configuration_settings'
                                title={panelMessages.settingsTitle}
                                subtitle={panelMessages.settingsSubtitle}
                            >
                                <div className='sc-settings-table'>
                                    <div className='sc-settings-table-header'>
                                        <span className='sc-settings-col-setting'>
                                            <FormattedMessage
                                                id='admin.scoped_configuration.edit.settings.column_setting'
                                                defaultMessage='Configuration setting'
                                                description='Column header for the configuration setting name in the policy editor'
                                            />
                                        </span>
                                        <span className='sc-settings-col-value'>
                                            <FormattedMessage
                                                id='admin.scoped_configuration.edit.settings.column_value'
                                                defaultMessage='Override value'
                                                description='Column header for the overridden setting value in the policy editor'
                                            />
                                        </span>
                                        <span className='sc-settings-col-actions'/>
                                    </div>
                                    {selectedSettings.length === 0 ? (
                                        <div className='sc-settings-table-empty'>
                                            <FormattedMessage
                                                id='admin.scoped_configuration.edit.settings.empty'
                                                defaultMessage='Add a configuration setting to this policy'
                                                description='Empty state prompt when no configuration settings have been added to the policy yet'
                                            />
                                        </div>
                                    ) : (
                                        selectedSettings.map((entry) => {
                                            const def = getSystemSettingDefinition(entry.key);
                                            return (
                                                <div
                                                    key={entry.key}
                                                    className='sc-settings-table-row'
                                                    data-testid={`sc-setting-row-${entry.key}`}
                                                >
                                                    <div className='sc-setting-info'>
                                                        <span className='sc-setting-label'>
                                                            {def ? formatMessage(def.label) : entry.key}
                                                        </span>
                                                        {def && (
                                                            <span className='sc-setting-description'>
                                                                {formatMessage(def.description)}
                                                            </span>
                                                        )}
                                                    </div>
                                                    <div className='sc-setting-value'>
                                                        {renderSettingValueControl(entry, def)}
                                                    </div>
                                                    <button
                                                        type='button'
                                                        className='sc-setting-remove'
                                                        onClick={() => removeSetting(entry.key)}
                                                        aria-label={formatMessage({
                                                            id: 'admin.scoped_configuration.edit.settings.remove_aria',
                                                            defaultMessage: 'Remove configuration setting',
                                                            description: 'Accessible label for the button removing a configuration setting row from the policy',
                                                        })}
                                                    >
                                                        <i className='icon icon-trash-can-outline'/>
                                                    </button>
                                                </div>
                                            );
                                        })
                                    )}
                                </div>

                                {availableToAdd.length > 0 && (
                                    <Menu.Container
                                        menuButton={{
                                            id: 'sc-add-setting-btn',
                                            as: AddSettingMenuTrigger,
                                            children: (
                                                <FormattedMessage
                                                    id='admin.scoped_configuration.edit.settings.add'
                                                    defaultMessage='Add setting'
                                                    description='Button label to open the menu of configuration settings that can be added to the policy'
                                                />
                                            ),
                                        }}
                                        menu={{
                                            id: 'sc-add-setting-menu',
                                            'aria-label': formatMessage({
                                                id: 'admin.scoped_configuration.edit.settings.menu_aria',
                                                defaultMessage: 'Add configuration setting menu',
                                                description: 'Accessible label for the dropdown menu of available configuration settings',
                                            }),
                                        }}
                                    >
                                        {availableToAdd.map((def) => (
                                            <Menu.Item
                                                key={def.key}
                                                id={`sc-add-setting-${def.key}`}
                                                onClick={() => addSetting(def)}
                                                labels={
                                                    <>
                                                        <span>{formatMessage(def.label)}</span>
                                                        <span>{formatMessage(def.description)}</span>
                                                    </>
                                                }
                                            />
                                        ))}
                                    </Menu.Container>
                                )}
                            </AdminPanel>

                            {policyId && (
                                <AdminPanel
                                    id='scoped_configuration_delete'
                                    className='delete-policy'
                                    title={panelMessages.deleteTitle}
                                    subtitle={panelMessages.deleteSubtitle}
                                    button={
                                        <Button
                                            emphasis='primary'
                                            destructive={true}
                                            onClick={() => setShowDeleteConfirmationModal(true)}
                                        >
                                            <FormattedMessage {...panelMessages.deleteButton}/>
                                        </Button>
                                    }
                                />
                            )}
                        </div>
                    </div>

                    {showDeleteConfirmationModal && (
                        <GenericModal
                            onExited={() => setShowDeleteConfirmationModal(false)}
                            handleConfirm={handleDelete}
                            handleCancel={() => setShowDeleteConfirmationModal(false)}
                            modalHeaderText={
                                <FormattedMessage
                                    id='admin.scoped_configuration.edit.delete_confirmation.title'
                                    defaultMessage='Confirm Policy Deletion'
                                    description='Modal header title confirming deletion of a scoped configuration policy'
                                />
                            }
                            confirmButtonText={
                                <FormattedMessage
                                    id='admin.scoped_configuration.edit.delete_confirmation.confirm'
                                    defaultMessage='Delete Policy'
                                    description='Destructive confirm button label in the delete policy confirmation modal'
                                />
                            }
                            destructive={true}
                            compassDesign={true}
                        >
                            <FormattedMessage
                                id='admin.scoped_configuration.edit.delete_confirmation.message'
                                defaultMessage='Are you sure you want to delete this policy? This action cannot be undone.'
                                description='Confirmation prompt body warning that deleting the scoped configuration policy is irreversible'
                            />
                        </GenericModal>
                    )}

                    <div className='admin-console-save'>
                        <SaveButton
                            disabled={!saveNeeded || saving}
                            saving={saving}
                            onClick={handleSubmit}
                            defaultMessage={
                                <FormattedMessage
                                    id='admin.scoped_configuration.edit.save'
                                    defaultMessage='Save'
                                    description='Save button label on the Scoped Configuration policy editor'
                                />
                            }
                        />
                        <Button
                            asChild={true}
                            emphasis='tertiary'
                        >
                            <BlockableLink to={SCOPED_CONFIGURATION_LIST_ROUTE}>
                                <FormattedMessage
                                    id='admin.scoped_configuration.edit.cancel'
                                    defaultMessage='Cancel'
                                    description='Cancel button label on the Scoped Configuration policy editor'
                                />
                            </BlockableLink>
                        </Button>
                        {serverError && (
                            <span className='sc-error'>
                                <i className='icon icon-alert-outline'/>
                                <FormattedMessage
                                    id='admin.scoped_configuration.edit.serverError'
                                    defaultMessage='There are errors in the form above: {serverError}'
                                    description='Form footer error banner displaying validation or server errors when saving a scoped configuration policy'
                                    values={{serverError}}
                                />
                            </span>
                        )}
                    </div>
                </>
            )}
            {!pageLoaded && (
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'/>
                </div>
            )}
        </div>
    );
}

export default ScopedConfigurationDetails;
