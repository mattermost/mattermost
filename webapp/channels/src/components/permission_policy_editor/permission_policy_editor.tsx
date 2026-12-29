// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {forwardRef, useState, useEffect, useCallback, useMemo, useRef, type JSX} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';
import {useSelector} from 'react-redux';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {GenericModal} from '@mattermost/components';
import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';
import {
    ACCESS_CONTROL_ACTION_DOWNLOAD_FILE,
    ACCESS_CONTROL_ACTION_UPLOAD_FILE,
    ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS,
    ACCESS_CONTROL_ACTION_CHANNEL_WRITE_ACCESS,
    ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS,
    ACCESS_CONTROL_ACTION_CREATE_BURN_ON_READ,
    ACCESS_CONTROL_CHANNEL_PERMISSION_ACTIONS,
} from '@mattermost/types/access_control';
import type {AccessControlSettings} from '@mattermost/types/config';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {CHANNEL_ATTRIBUTES_OBJECT_TYPE} from '@mattermost/types/properties_user';

import {isChannelPermissionActionsEnabled, isPolicySimulationEnabled} from 'mattermost-redux/selectors/entities/general';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {SYSTEM_BOT_ROLE, getHiddenNativeReferences, getSyncedAttributeReferences} from 'components/admin_console/access_control/bot_scope';
import {everyPathRequires, referencedNativeUserAttributeNames, referencedSessionAttributeNames, referencedUserAttributeNames} from 'components/admin_console/access_control/cel_lexer';
import {hasControlledAttributeValues, hasUsableAttributes, isNativeField, isSimpleExpression, mergeSessionAttributes} from 'components/admin_console/access_control/editors/shared';
import SimulateAccessModal from 'components/admin_console/access_control/modals/simulate_access/simulate_access_modal';
import BlockableLink from 'components/admin_console/blockable_link';
import ChannelAccessConfirmModal from 'components/admin_console/permission_policies/modals/channel_access_confirm_modal';
import RuleEditorCard, {type EditorMode, type PolicyScope, type SimulateBlockedReason} from 'components/admin_console/permission_policies/policy_details/rule_editor_card';
import {roleMessages, type RoleDefinition} from 'components/admin_console/permission_policies/roles';
import Markdown from 'components/markdown';
import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu';
import SaveButton from 'components/save_button';
import AdminPanel from 'components/widgets/admin_console/admin_panel';
import TextSetting from 'components/widgets/settings/text_setting';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {useEnabledSessionAttributeFields} from 'hooks/useEnabledSessionAttributeFields';
import {getHistory} from 'utils/browser_history';
import {getUserPropertyFieldLabel} from 'utils/properties';

import 'components/admin_console/permission_policies/policy_details/permission_policy_details.scss';

export const SYSTEM_PERMISSION_POLICIES_PATH = '/admin_console/system_attributes/permission_policies';

const AddPermissionMenuTrigger = forwardRef<HTMLButtonElement, MenuButtonComponentProps>((props, ref) => {
    const {children, ...rest} = props;
    return (
        <Button
            {...rest}
            ref={ref}
            emphasis='tertiary'
            size='small'
            className='pp-add-permission-button'
            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
        >
            {children}
        </Button>
    );
});
AddPermissionMenuTrigger.displayName = 'AddPermissionMenuTrigger';

const permissionMessages = defineMessages({
    downloadLabel: {id: 'admin.permission_policies.permission.download_file.label', defaultMessage: 'Download Files'},
    downloadDescription: {id: 'admin.permission_policies.permission.download_file.description', defaultMessage: 'Allow users to download files to their device'},
    uploadLabel: {id: 'admin.permission_policies.permission.upload_file.label', defaultMessage: 'Upload Files'},
    uploadDescription: {id: 'admin.permission_policies.permission.upload_file.description', defaultMessage: 'Allow users to upload files while sending a message'},
    channelReadAccessLabel: {id: 'admin.permission_policies.permission.channel_read_access.label', defaultMessage: 'Channel Read Access'},
    channelReadAccessDescription: {id: 'admin.permission_policies.permission.channel_read_access.description', defaultMessage: 'Allow users to read the channel and its content'},
    channelWriteAccessLabel: {id: 'admin.permission_policies.permission.channel_write_access.label', defaultMessage: 'Channel Write Access'},
    channelWriteAccessDescription: {id: 'admin.permission_policies.permission.channel_write_access.description', defaultMessage: 'Allow users to post in the channel and change its content'},
    channelManagementAccessLabel: {id: 'admin.permission_policies.permission.channel_management_access.label', defaultMessage: 'Manage Channel'},
    channelManagementAccessDescription: {id: 'admin.permission_policies.permission.channel_management_access.description', defaultMessage: "Allow users to change the channel's settings, bookmarks, members and access rules"},
    createBorLabel: {id: 'admin.permission_policies.permission.create_bor.label', defaultMessage: 'Create Burn-on-Read Message'},
    createBorDescription: {id: 'admin.permission_policies.permission.create_bor.description', defaultMessage: 'Allow users to send burn-on-read messages'},
});

const whoSubtitleMessages = defineMessages({
    user: {id: 'admin.permission_policies.edit.who.subtitle', defaultMessage: 'Define rules based on user attributes and values'},
    bot: {id: 'admin.permission_policies.edit.who.subtitle_bot', defaultMessage: 'Define rules based on bot attributes and values'},
});

const syncedBotMessages = defineMessages({
    title: {
        id: 'admin.permission_policies.edit.notice.synced_bot.title',
        defaultMessage: 'Bots can\'t hold synced attributes',
    },
    text: {
        id: 'admin.permission_policies.edit.notice.synced_bot.text',
        defaultMessage: '{attributes} {count, plural, one {is} other {are}} synced from LDAP or SAML, and bots can\'t hold synced values. This policy will deny every bot.',
    },
});

const hiddenNativeBotMessages = defineMessages({
    title: {
        id: 'admin.permission_policies.edit.notice.hidden_native_bot.title',
        defaultMessage: 'Some attributes aren\'t available for bots',
    },
    text: {
        id: 'admin.permission_policies.edit.notice.hidden_native_bot.text',
        defaultMessage: '{count, plural, one {{attributes} can\'t be used in Bot accounts policies. Remove it from the rules to save this policy.} other {{attributes} can\'t be used in Bot accounts policies. Remove them from the rules to save this policy.}}',
    },
    error: {
        id: 'admin.permission_policies.edit.error.hidden_native_bot',
        defaultMessage: 'Remove {attributes} from the rules. Bot accounts policies can\'t use {count, plural, one {this attribute} other {these attributes}}.',
    },
});

// Measured by the server from the connection itself rather than reported by the client.
const SERVER_VERIFIED_SESSION_ATTRIBUTES = ['ip_address'];

const unverifiedAttributeMessages = defineMessages({
    title: {
        id: 'admin.permission_policies.edit.notice.unverified.title',
        defaultMessage: 'Some attributes in these rules aren\'t verified',
    },
    session: {
        id: 'admin.permission_policies.edit.notice.unverified.session',
        defaultMessage: 'Session attributes reported by the device: {attributes}',
    },
    userManaged: {
        id: 'admin.permission_policies.edit.notice.unverified.user_managed',
        defaultMessage: 'User-managed attributes that users can change themselves: {attributes}',
    },
    advice: {
        id: 'admin.permission_policies.edit.notice.unverified.advice',
        defaultMessage: 'Consider including other limiting attributes to ensure that only intended users are granted the permission listed below.',
    },
});

const panelMessages = defineMessages({
    whoTitle: {id: 'admin.permission_policies.edit.who.title', defaultMessage: 'Who this policy applies to'},
    permissionsTitle: {id: 'admin.permission_policies.edit.permissions.title', defaultMessage: 'What permissions are modified'},
    permissionsSubtitle: {id: 'admin.permission_policies.edit.permissions.subtitle', defaultMessage: 'These permissions override the default system permission scheme when policy conditions are met'},
    deleteTitle: {id: 'admin.permission_policies.edit.delete.title', defaultMessage: 'Delete policy'},
    deleteSubtitle: {id: 'admin.permission_policies.edit.delete.subtitle', defaultMessage: 'This policy will be deleted and cannot be recovered.'},
    deleteButton: {id: 'admin.permission_policies.edit.delete.button', defaultMessage: 'Delete'},
});

// The System Console's subtitle and info banner say a policy overrides the
// scheme, which is wrong: the scheme is checked first. Team scope uses its own copy.
const teamMessages = defineMessages({
    roleLabel: {
        id: 'admin.permission_policies.edit.who.role_label_team',
        defaultMessage: 'Select a role from the predefined list of team roles',
        description: 'Label above the role selector in the team permission policy editor in Team Settings.',
    },
    permissionsSubtitle: {
        id: 'admin.permission_policies.edit.permissions.subtitle_team',
        defaultMessage: 'People who don\'t meet the conditions lose these permissions. A policy can\'t grant a permission that the scheme doesn\'t allow.',
        description: 'Subtitle of the \'What permissions are modified\' section in the team permission policy editor in Team Settings.',
    },
    schemeNote: {
        id: 'admin.permission_policies.edit.scheme_note_team',
        defaultMessage: 'System and team permission schemes are checked first. System, team and channel policies can only restrict what the schemes allow.',
        description: 'Information notice at the top of the team permission policy editor in Team Settings, explaining that policies only restrict what permission schemes allow.',
    },
});

// The channel permission actions a permission policy can carry, at every owner
// scope. Actions that apply only to direct or group messages don't belong here:
// team policies must never offer them.
export const PERMISSION_POLICY_ACTIONS: PermissionDefinition[] = [
    {
        value: ACCESS_CONTROL_ACTION_DOWNLOAD_FILE,
        label: permissionMessages.downloadLabel,
        description: permissionMessages.downloadDescription,
    },
    {
        value: ACCESS_CONTROL_ACTION_UPLOAD_FILE,
        label: permissionMessages.uploadLabel,
        description: permissionMessages.uploadDescription,
    },
    {
        value: ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS,
        label: permissionMessages.channelReadAccessLabel,
        description: permissionMessages.channelReadAccessDescription,
    },
    {
        value: ACCESS_CONTROL_ACTION_CHANNEL_WRITE_ACCESS,
        label: permissionMessages.channelWriteAccessLabel,
        description: permissionMessages.channelWriteAccessDescription,
    },
    {
        value: ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS,
        label: permissionMessages.channelManagementAccessLabel,
        description: permissionMessages.channelManagementAccessDescription,
    },
    {
        value: ACCESS_CONTROL_ACTION_CREATE_BURN_ON_READ,
        label: permissionMessages.createBorLabel,
        description: permissionMessages.createBorDescription,
    },
];

export interface PermissionDefinition {
    value: string;
    label: MessageDescriptor;
    description: MessageDescriptor;
}

export type PermissionPolicyOwnerScope = {type: 'system'} | {type: 'team'; teamId: string; teamName: string};

// The one rule the editor edits. How it is stored (a `permission` row at system
// scope, a named rule on the team's policy at team scope) is the caller's job.
export interface PermissionPolicyRule {
    name: string;
    role: string;
    expression: string;
    actions: string[];
}

export interface PermissionPolicyEditorProps {
    ownerScope: PermissionPolicyOwnerScope;
    roles: RoleDefinition[];

    // Set when editing a stored rule: shows the delete section.
    policyId?: string;
    initialRule?: PermissionPolicyRule;
    accessControlSettings: AccessControlSettings;
    sessionAttributesEnabled: boolean;

    // Persists the rule. An error is shown in the save bar and keeps the editor open.
    onSave: (rule: PermissionPolicyRule) => Promise<ActionResult>;
    onDelete: () => Promise<ActionResult>;
    onDeleted: () => void;

    // Leaves the editor: Cancel, and after a successful save.
    onBack: () => void;
    onDirtyChange: (dirty: boolean) => void;

    // Builds what Simulate access evaluates for the rule being edited. Without
    // it the rule is simulated alone, as a `permission` row.
    buildSimulation?: (rule: PermissionPolicyRule) => {policy: AccessControlPolicy; channelId?: string};
}

export function getPermissionActions(rules: AccessControlPolicyRule[]): string[] {
    const allActions = rules.flatMap((r) => r.actions || []);
    return [...new Set(allActions)];
}

export function buildRulesWithActions(expression: string, selectedActions: string[]): AccessControlPolicyRule[] {
    const trimmed = expression.trim();
    if (!trimmed || selectedActions.length === 0) {
        return [];
    }
    return [{actions: selectedActions, expression: trimmed}];
}

function PermissionPolicyEditor({
    ownerScope,
    roles,
    policyId,
    initialRule,
    accessControlSettings,
    sessionAttributesEnabled,
    onSave,
    onDelete,
    onDeleted,
    onBack,
    onDirtyChange,
    buildSimulation,
}: PermissionPolicyEditorProps): JSX.Element {
    const [policyName, setPolicyName] = useState(initialRule?.name || '');
    const [expression, setExpression] = useState(initialRule?.expression || '');
    const [selectedRole, setSelectedRole] = useState(initialRule?.role || roles[0]?.value || '');
    const [selectedPermissions, setSelectedPermissions] = useState<string[]>(initialRule?.actions || []);
    const [serverError, setServerError] = useState<string | undefined>(undefined);
    const [editorMode, setEditorMode] = useState<EditorMode>(() => (isSimpleExpression(initialRule?.expression || '') ? 'table' : 'cel'));
    const [saveNeeded, setSaveNeeded] = useState(false);
    const [saving, setSaving] = useState(false);
    const [autocompleteResult, setAutocompleteResult] = useState<UserPropertyField[]>([]);
    const [attributesLoaded, setAttributesLoaded] = useState(false);

    // The form renders once the attribute request settles, whatever its outcome.
    const [fieldsRequestDone, setFieldsRequestDone] = useState(false);
    const [showDeleteConfirmationModal, setShowDeleteConfirmationModal] = useState(false);
    const [showChannelAccessConfirmModal, setShowChannelAccessConfirmModal] = useState(false);
    const [showTest, setShowTest] = useState(false);

    const isBotScope = selectedRole === SYSTEM_BOT_ROLE;
    const scope: PolicyScope = isBotScope ? 'bot' : 'user';

    const {formatMessage, formatList} = useIntl();
    const abacActions = useChannelAccessControlActions(undefined, ownerScope.type === 'team' ? ownerScope.teamId : undefined);

    // Gate the "Simulate rules" button + modal. The
    // /cel/simulate_users endpoint returns 501 when this is off, so
    // disabling the button keeps the author from clicking into a
    // backend error. Mirror gate exists on the channel-settings
    // Permissions Policy tab.
    const policySimulationEnabled = useSelector(isPolicySimulationEnabled);
    const channelPermissionActionsEnabled = useSelector(isChannelPermissionActionsEnabled);

    // /cel/simulate_users rejects an empty action list, so the simulator also needs a selected permission.
    let simulateBlockedBy: SimulateBlockedReason | undefined;
    if (!policySimulationEnabled) {
        simulateBlockedBy = 'simulation_disabled';
    } else if (selectedPermissions.length === 0) {
        simulateBlockedBy = 'no_permissions';
    }

    // The autocomplete mixes the requesting user's attributes (user.attributes.*)
    // and the accessed channel's attributes (resource.attributes.*), tagged by
    // object_type. Permission policies are channel-scoped, so they may reference
    // resource.attributes.*; split so user fields drive rules and channel fields
    // are comparison targets.
    const {userFields, resourceFields} = useMemo(() => {
        const uf: UserPropertyField[] = [];
        const rf: UserPropertyField[] = [];
        for (const f of autocompleteResult) {
            if (f.object_type === CHANNEL_ATTRIBUTES_OBJECT_TYPE) {
                rf.push(f);
            } else {
                uf.push(f);
            }
        }
        return {userFields: uf, resourceFields: rf};
    }, [autocompleteResult]);

    // Permission policies can reference session attributes (e.g. user.session.ip_address),
    // so the editor stays usable even without any configured user attributes when SessionAttributes is on.
    const noUsableAttributes = attributesLoaded && !sessionAttributesEnabled && !hasUsableAttributes(userFields, accessControlSettings.EnableUserManagedAttributes);

    const sessionFields = useEnabledSessionAttributeFields(sessionAttributesEnabled);
    const mergedAttributes = useMemo(
        () => mergeSessionAttributes(autocompleteResult, sessionFields),
        [autocompleteResult, sessionFields],
    );

    const syncedRefs = useMemo(
        () => (isBotScope ? getSyncedAttributeReferences(expression, userFields) : []),
        [isBotScope, expression, userFields],
    );

    const hiddenNativeLabels = useMemo(() => {
        if (!isBotScope) {
            return [];
        }
        return getHiddenNativeReferences(expression).map((name) => {
            const field = userFields.find((f) => f.name === name && isNativeField(f));
            return field ? getUserPropertyFieldLabel(field) : name;
        });
    }, [isBotScope, expression, userFields]);

    // Warn when the rules can pass without any condition on a value the user or
    // their device can't control. Unknown custom attributes count as trusted to avoid false alarms.
    const unverifiedNotice = useMemo(() => {
        const findCustomField = (name: string) => userFields.find((f) => f.name === name && !isNativeField(f));
        const isTrustedCondition = (condition: string) => referencedNativeUserAttributeNames(condition).length > 0 ||
            referencedSessionAttributeNames(condition).some((name) => SERVER_VERIFIED_SESSION_ATTRIBUTES.includes(name)) ||
            referencedUserAttributeNames(condition).some((name) => {
                const field = findCustomField(name);
                return !field || hasControlledAttributeValues(field);
            });
        if (everyPathRequires(expression, isTrustedCondition)) {
            return undefined;
        }

        const sessionLabels = isBotScope ? [] : referencedSessionAttributeNames(expression).flatMap((name) => {
            if (SERVER_VERIFIED_SESSION_ATTRIBUTES.includes(name)) {
                return [];
            }
            const field = sessionFields.find((f) => f.name === name);
            return [field ? getUserPropertyFieldLabel(field) : name];
        });
        const userManagedLabels = referencedUserAttributeNames(expression).flatMap((name) => {
            const field = findCustomField(name);
            return field && !hasControlledAttributeValues(field) ? [getUserPropertyFieldLabel(field)] : [];
        });

        const formatCodeList = (labels: string[]) => labels.map((label) => `\`${label.replace(/`/g, '')}\``).join(', ');
        const bullets: string[] = [];
        if (sessionLabels.length > 0) {
            bullets.push(`- ${formatMessage(unverifiedAttributeMessages.session, {attributes: formatCodeList(sessionLabels)})}`);
        }
        if (userManagedLabels.length > 0) {
            bullets.push(`- ${formatMessage(unverifiedAttributeMessages.userManaged, {attributes: formatCodeList(userManagedLabels)})}`);
        }
        if (bullets.length === 0) {
            return undefined;
        }
        return `${bullets.join('\n')}\n\n${formatMessage(unverifiedAttributeMessages.advice)}`;
    }, [expression, isBotScope, userFields, sessionFields, formatMessage]);

    useEffect(() => {
        // Permission policies can reference resource.attributes.* (the accessed
        // channel), so request channel fields too.
        abacActions.getAccessControlFields('', 100, true).then((result) => {
            if (result.data) {
                setAutocompleteResult(result.data);
            }
            setAttributesLoaded(true);
        }).finally(() => setFieldsRequestDone(true));
    }, []);

    const markDirty = useCallback(() => {
        setSaveNeeded(true);
        onDirtyChange(true);
    }, [onDirtyChange]);

    const handleExpressionChange = (value: string) => {
        setExpression(value);
        markDirty();
    };

    const preSaveCheck = () => {
        if (policyName.trim().length === 0) {
            setServerError(formatMessage({
                id: 'admin.permission_policies.edit.error.name_required',
                defaultMessage: 'Please add a name to the policy',
            }));
            return false;
        }
        if (expression.trim().length === 0) {
            setServerError(formatMessage({
                id: 'admin.permission_policies.edit.error.expression_required',
                defaultMessage: 'Please add an expression to the policy',
            }));
            return false;
        }
        if (!roles.some((role) => role.value === selectedRole)) {
            setServerError(formatMessage({
                id: 'admin.permission_policies.edit.error.role_required',
                defaultMessage: 'Please select a role',
            }));
            return false;
        }
        if (hiddenNativeLabels.length > 0) {
            setServerError(formatMessage(hiddenNativeBotMessages.error, {
                attributes: formatList(hiddenNativeLabels, {type: 'conjunction'}),
                count: hiddenNativeLabels.length,
            }));
            return false;
        }
        if (selectedPermissions.length === 0) {
            setServerError(formatMessage({
                id: 'admin.permission_policies.edit.error.permissions_required',
                defaultMessage: 'Please select at least one permission',
            }));
            return false;
        }
        return true;
    };

    // Guards against a second save while the first request is in flight. The
    // Save button stays clickable during a save (SaveButton only uses `saving`
    // for its label), and a duplicate POST would come back as a spurious
    // "name already exists".
    const saveInProgress = useRef(false);

    const savePolicy = async () => {
        if (saveInProgress.current) {
            return;
        }
        saveInProgress.current = true;
        setSaving(true);
        try {
            const result = await onSave({
                name: policyName,
                role: selectedRole,
                expression,
                actions: selectedPermissions,
            });

            if (result.error) {
                if (result.error.server_error_id === 'app.pap.save_policy.name_exists.app_error') {
                    setServerError(formatMessage({
                        id: 'admin.permission_policies.edit.name_exists',
                        defaultMessage: 'A policy with this name already exists. Please choose a different name.',
                    }));
                } else {
                    setServerError(result.error.message);
                }
                return;
            }

            setSaveNeeded(false);
            onDirtyChange(false);
            onBack();
        } finally {
            setSaving(false);
            saveInProgress.current = false;
        }
    };

    const handleTestClick = () => setShowTest(true);

    const simulation = useMemo(() => (showTest && buildSimulation ? buildSimulation({
        name: policyName,
        role: selectedRole,
        expression,
        actions: selectedPermissions,
    }) : undefined), [showTest, buildSimulation, policyName, selectedRole, expression, selectedPermissions]);

    // Channel Read Access hides channels from users without telling them, and Manage
    // Channel can take editing away from the people maintaining them, so either gets a
    // confirmation step. Other policies save straight through.
    const confirmableActions = useMemo(() => selectedPermissions.filter((permission) =>
        permission === ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS ||
        permission === ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS,
    ), [selectedPermissions]);

    const handleSubmit = async () => {
        if (!preSaveCheck()) {
            return;
        }

        if (confirmableActions.length > 0) {
            setShowChannelAccessConfirmModal(true);
            return;
        }

        await savePolicy();
    };

    const handleDelete = async () => {
        if (!policyId) {
            return;
        }
        try {
            const result = await onDelete();
            if (result.error) {
                setServerError(formatMessage({
                    id: 'admin.permission_policies.edit.error.delete',
                    defaultMessage: 'Error deleting policy: {error}',
                }, {error: String(result.error.message || result.error)}));
                return;
            }
            onDirtyChange(false);
            onDeleted();
        } catch (error: any) {
            setServerError(formatMessage({
                id: 'admin.permission_policies.edit.error.delete',
                defaultMessage: 'Error deleting policy: {error}',
            }, {error: error.message}));
        }
    };

    const addPermission = (permValue: string) => {
        if (!selectedPermissions.includes(permValue)) {
            setSelectedPermissions((prev) => [...prev, permValue]);
            markDirty();
        }
    };

    const removePermission = (permValue: string) => {
        setSelectedPermissions((prev) => prev.filter((p) => p !== permValue));
        markDirty();
    };

    const availableToAdd = PERMISSION_POLICY_ACTIONS.filter(
        (p) => !selectedPermissions.includes(p.value) &&
            (channelPermissionActionsEnabled || !ACCESS_CONTROL_CHANNEL_PERMISSION_ACTIONS.includes(p.value)),
    );

    if (!fieldsRequestDone) {
        return (
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'/>
            </div>
        );
    }

    const cancelLabel = (
        <FormattedMessage
            id='admin.permission_policies.edit.cancel'
            defaultMessage='Cancel'
        />
    );

    const saveButton = (
        <SaveButton
            disabled={!saveNeeded || saving}
            saving={saving}
            onClick={handleSubmit}
            defaultMessage={
                <FormattedMessage
                    id='admin.permission_policies.edit.save'
                    defaultMessage='Save'
                />
            }
        />
    );

    return (
        <>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    {/* Policy Name */}
                    <div className='admin-console__setting-group'>
                        <TextSetting
                            id='admin.permission_policies.edit.policyName'
                            label={
                                <FormattedMessage
                                    id='admin.permission_policies.edit.policyName.label'
                                    defaultMessage='Access policy name:'
                                />
                            }
                            value={policyName}
                            placeholder={formatMessage({
                                id: 'admin.permission_policies.edit.policyName.placeholder',
                                defaultMessage: 'Add a unique policy name',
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

                    {ownerScope.type === 'team' ? (
                        <div className='pp-info-notice'>
                            <SectionNotice
                                type='info'
                                title={formatMessage(teamMessages.schemeNote)}
                            />
                        </div>
                    ) : (
                        <div className='pp-info-notice'>
                            <SectionNotice
                                type='info'
                                title={
                                    <FormattedMessage
                                        id='admin.permission_policies.edit.info_banner.title'
                                        defaultMessage='The permissions defined in this policy override the {link} when its conditions are met'
                                        values={{
                                            link: (
                                                <BlockableLink to='/admin_console/user_management/permissions'>
                                                    <FormattedMessage
                                                        id='admin.permission_policies.edit.info_banner.link'
                                                        defaultMessage='system permission schemes'
                                                    />
                                                </BlockableLink>
                                            ),
                                        }}
                                    />
                                }
                                description={
                                    <FormattedMessage
                                        id='admin.permission_policies.edit.info_banner.evaluation_order'
                                        defaultMessage='Permissions evaluation order: Permission policies (evaluated first) → System scheme / Team override scheme (fallback when no policy applies).'
                                    />
                                }
                            />
                        </div>
                    )}

                    {noUsableAttributes && (
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='warning'
                                title={
                                    <FormattedMessage
                                        id='admin.permission_policies.edit.notice.title'
                                        defaultMessage='Please add user attributes and values to use Attribute-Based Access Control'
                                    />
                                }
                                description={formatMessage({
                                    id: 'admin.permission_policies.edit.notice.text',
                                    defaultMessage: 'You haven\'t configured any user attributes yet. Attribute-Based Access Control requires user attributes that are either synced from an external system (like LDAP or SAML) or manually configured and enabled on this server.',
                                })}

                                // A team admin can't open the System Console attributes page.
                                primaryButtonLabel={ownerScope.type === 'system' ? formatMessage({
                                    id: 'admin.permission_policies.edit.notice.button',
                                    defaultMessage: 'Configure user attributes',
                                }) : undefined}
                                onPrimaryAction={ownerScope.type === 'system' ? () => {
                                    getHistory().push('/admin_console/system_attributes/manage_attributes');
                                } : undefined}
                            />
                        </div>
                    )}

                    {/* "Who this policy applies to" */}
                    <AdminPanel
                        id='permission_policy_who'
                        title={panelMessages.whoTitle}
                        subtitle={whoSubtitleMessages[scope]}
                    >
                        <div className='pp-role-selector'>
                            <span className='pp-role-selector-label'>
                                {ownerScope.type === 'team' ? (
                                    <FormattedMessage {...teamMessages.roleLabel}/>
                                ) : (
                                    <FormattedMessage
                                        id='admin.permission_policies.edit.who.role_label'
                                        defaultMessage='Select a role from the predefined list of system roles'
                                    />
                                )}
                            </span>
                            <Menu.Container
                                menuButton={{
                                    id: 'pp-role-selector-btn',
                                    class: 'pp-role-dropdown-button',
                                    children: (
                                        <>
                                            <span>{(() => {
                                                const found = roles.find((r) => r.value === selectedRole);
                                                return found ? formatMessage(found.label) : formatMessage(roleMessages.selectRole);
                                            })()}</span>
                                            <i className='icon icon-chevron-down'/>
                                        </>
                                    ),
                                }}
                                menu={{
                                    id: 'pp-role-selector-menu',
                                    'aria-label': formatMessage({
                                        id: 'admin.permission_policies.edit.who.role_menu_aria',
                                        defaultMessage: 'Role selection menu',
                                    }),
                                }}
                            >
                                {roles.map((role) => (
                                    <Menu.Item
                                        key={role.value}
                                        id={`pp-role-option-${role.value}`}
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

                    {syncedRefs.length > 0 && (
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='warning'
                                title={formatMessage(syncedBotMessages.title)}
                                description={
                                    <Markdown
                                        message={formatMessage(syncedBotMessages.text, {
                                            attributes: formatList(syncedRefs.map((f) => `\`${getUserPropertyFieldLabel(f).replace(/`/g, '')}\``), {type: 'conjunction'}),
                                            count: syncedRefs.length,
                                        })}
                                    />
                                }
                            />
                        </div>
                    )}

                    {hiddenNativeLabels.length > 0 && (
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='warning'
                                title={formatMessage(hiddenNativeBotMessages.title)}
                                description={
                                    <Markdown
                                        message={formatMessage(hiddenNativeBotMessages.text, {
                                            attributes: formatList(hiddenNativeLabels.map((label) => `\`${label.replace(/`/g, '')}\``), {type: 'conjunction'}),
                                            count: hiddenNativeLabels.length,
                                        })}
                                    />
                                }
                            />
                        </div>
                    )}

                    <RuleEditorCard
                        scope={scope}
                        expression={expression}
                        editorMode={editorMode}
                        onExpressionChange={handleExpressionChange}
                        onEditorModeChange={setEditorMode}
                        disabled={saving}
                        noUsableAttributes={noUsableAttributes}
                        userFields={userFields}
                        sessionFields={sessionFields}
                        resourceFields={resourceFields}
                        mergedAttributes={mergedAttributes}
                        enableUserManagedAttributes={accessControlSettings.EnableUserManagedAttributes}
                        abacActions={abacActions}
                        onTestClick={handleTestClick}
                        teamId={ownerScope.type === 'team' ? ownerScope.teamId : undefined}
                        simulateBlockedBy={simulateBlockedBy}
                    >
                        {unverifiedNotice && (
                            <div className='pp-unverified-notice'>
                                <SectionNotice
                                    type='warning'
                                    title={formatMessage(unverifiedAttributeMessages.title)}
                                    description={<Markdown message={unverifiedNotice}/>}
                                />
                            </div>
                        )}
                    </RuleEditorCard>

                    {/* "What permissions are modified" */}
                    <AdminPanel
                        id='permission_policy_permissions'
                        title={panelMessages.permissionsTitle}
                        subtitle={ownerScope.type === 'team' ? teamMessages.permissionsSubtitle : panelMessages.permissionsSubtitle}
                    >
                        <div className='pp-permissions-table'>
                            <div className='pp-permissions-table-header'>
                                <FormattedMessage
                                    id='admin.permission_policies.edit.permissions.column_header'
                                    defaultMessage='Permission'
                                />
                            </div>
                            {selectedPermissions.length === 0 ? (
                                <div className='pp-permissions-table-empty'>
                                    <FormattedMessage
                                        id='admin.permission_policies.edit.permissions.empty'
                                        defaultMessage='Add a permission to this policy'
                                    />
                                </div>
                            ) : (
                                selectedPermissions.map((permValue) => {
                                    const permDef = PERMISSION_POLICY_ACTIONS.find((p) => p.value === permValue);
                                    return (
                                        <div
                                            key={permValue}
                                            className='pp-permissions-table-row'
                                        >
                                            <span className='pp-permission-label'>
                                                {permDef ? formatMessage(permDef.label) : permValue}
                                            </span>
                                            <button
                                                className='pp-permission-remove'
                                                onClick={() => removePermission(permValue)}
                                                aria-label={formatMessage({
                                                    id: 'admin.permission_policies.edit.permissions.remove_aria',
                                                    defaultMessage: 'Remove permission',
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
                                    id: 'pp-add-permission-btn',
                                    as: AddPermissionMenuTrigger,
                                    children: (
                                        <FormattedMessage
                                            id='admin.permission_policies.edit.permissions.add'
                                            defaultMessage='Add permission'
                                        />
                                    ),
                                }}
                                menu={{
                                    id: 'pp-add-permission-menu',
                                    'aria-label': formatMessage({
                                        id: 'admin.permission_policies.edit.permissions.menu_aria',
                                        defaultMessage: 'Add permission menu',
                                    }),
                                }}
                            >
                                {availableToAdd.map((perm) => (
                                    <Menu.Item
                                        key={perm.value}
                                        id={`pp-add-permission-${perm.value}`}
                                        onClick={() => addPermission(perm.value)}
                                        labels={
                                            <>
                                                <span>{formatMessage(perm.label)}</span>
                                                <span>{formatMessage(perm.description)}</span>
                                            </>
                                        }
                                    />
                                ))}
                            </Menu.Container>
                        )}
                    </AdminPanel>

                    {/* Delete Section */}
                    {policyId && (
                        <AdminPanel
                            id='permission_policy_delete'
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
                            id='admin.permission_policies.edit.delete_confirmation.title'
                            defaultMessage='Confirm Policy Deletion'
                        />
                    }
                    confirmButtonText={
                        <FormattedMessage
                            id='admin.permission_policies.edit.delete_confirmation.confirm'
                            defaultMessage='Delete Policy'
                        />
                    }
                    destructive={true}
                    compassDesign={true}
                >
                    <FormattedMessage
                        id='admin.permission_policies.edit.delete_confirmation.message'
                        defaultMessage='Are you sure you want to delete this policy? This action cannot be undone.'
                    />
                </GenericModal>
            )}

            {policySimulationEnabled && showTest && (
                <SimulateAccessModal
                    onExited={() => setShowTest(false)}
                    policy={simulation?.policy ?? {
                        id: policyId || '',
                        name: policyName,
                        type: 'permission',
                        roles: [selectedRole],
                        rules: buildRulesWithActions(expression, selectedPermissions),
                    }}
                    channelId={simulation?.channelId}
                    teamId={ownerScope.type === 'team' ? ownerScope.teamId : undefined}
                    actions={selectedPermissions}
                    ruleName={policyName.trim()}
                    actionLabels={{
                        [ACCESS_CONTROL_ACTION_UPLOAD_FILE]: formatMessage(permissionMessages.uploadLabel),
                        [ACCESS_CONTROL_ACTION_DOWNLOAD_FILE]: formatMessage(permissionMessages.downloadLabel),
                        [ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS]: formatMessage(permissionMessages.channelReadAccessLabel),
                        [ACCESS_CONTROL_ACTION_CHANNEL_WRITE_ACCESS]: formatMessage(permissionMessages.channelWriteAccessLabel),
                        [ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS]: formatMessage(permissionMessages.channelManagementAccessLabel),
                        [ACCESS_CONTROL_ACTION_CREATE_BURN_ON_READ]: formatMessage(permissionMessages.createBorLabel),
                    }}
                    targetRole={selectedRole}
                    targetScope={ownerScope.type}
                    accessControlFields={mergedAttributes}
                />
            )}

            {showChannelAccessConfirmModal && (
                <ChannelAccessConfirmModal
                    show={true}
                    targetScope={ownerScope.type}
                    teamName={ownerScope.type === 'team' ? ownerScope.teamName : undefined}
                    actions={confirmableActions}
                    isSaving={saving}
                    onHide={() => setShowChannelAccessConfirmModal(false)}
                    onConfirm={async () => {
                        // Close after the request, not before, so the
                        // dialog's buttons are disabled while it runs.
                        await savePolicy();
                        setShowChannelAccessConfirmModal(false);
                    }}
                />
            )}

            <div className='admin-console-save'>
                {ownerScope.type === 'system' ? (
                    <>
                        {saveButton}
                        <Button
                            asChild={true}
                            emphasis='tertiary'
                        >
                            <BlockableLink to={SYSTEM_PERMISSION_POLICIES_PATH}>
                                {cancelLabel}
                            </BlockableLink>
                        </Button>
                    </>
                ) : (

                    // Settings modals put Cancel before the primary action.
                    <>
                        <Button
                            emphasis='tertiary'
                            onClick={onBack}
                        >
                            {cancelLabel}
                        </Button>
                        {saveButton}
                    </>
                )}
                {serverError && (
                    <span className='pp-error'>
                        <i className='icon icon-alert-outline'/>
                        <FormattedMessage
                            id='admin.permission_policies.edit.serverError'
                            defaultMessage='There are errors in the form above: {serverError}'
                            values={{serverError}}
                        />
                    </span>
                )}
            </div>
        </>
    );
}

export default PermissionPolicyEditor;
