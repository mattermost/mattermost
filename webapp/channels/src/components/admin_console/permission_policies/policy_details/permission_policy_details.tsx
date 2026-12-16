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
    ACCESS_CONTROL_ACTION_DM_GM_START,
    ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
    ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS,
    ACCESS_CONTROL_CHANNEL_PERMISSION_ACTIONS,
} from '@mattermost/types/access_control';
import type {AccessControlSettings} from '@mattermost/types/config';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {CHANNEL_ATTRIBUTES_OBJECT_TYPE} from '@mattermost/types/properties_user';

import {isChannelPermissionActionsEnabled, isPolicySimulationEnabled} from 'mattermost-redux/selectors/entities/general';
import type {ActionResult} from 'mattermost-redux/types/actions';

import SimulateAccessModal from 'components/admin_console/access_control/modals/simulate_access/simulate_access_modal';
import BlockableLink from 'components/admin_console/blockable_link';
import ChannelAccessConfirmModal from 'components/admin_console/permission_policies/modals/channel_access_confirm_modal';
import Markdown from 'components/markdown';
import * as Menu from 'components/menu';
import type {MenuButtonComponentProps} from 'components/menu';
import SaveButton from 'components/save_button';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';
import TextSetting from 'components/widgets/settings/text_setting';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {useEnabledSessionAttributeFields} from 'hooks/useEnabledSessionAttributeFields';
import {getHistory} from 'utils/browser_history';
import {getUserPropertyFieldLabel} from 'utils/properties';

import RuleEditorCard, {type EditorMode, type PolicyScope, type SimulateBlockedReason} from './rule_editor_card';

import {SYSTEM_BOT_ROLE, getHiddenNativeReferences, getSyncedAttributeReferences} from '../../access_control/bot_scope';
import {everyPathRequires, referencedNativeUserAttributeNames, referencedOtherUserAttributeNames, referencedOtherUserNativeAttributeNames, referencedSessionAttributeNames, referencedUserAttributeNames, referencesOtherUser} from '../../access_control/cel_lexer';
import {hasControlledAttributeValues, hasUsableAttributes, isNativeField, isSimpleExpression, mergeSessionAttributes, referencesResourceAttributes} from '../../access_control/editors/shared';
import {AVAILABLE_ROLES, roleMessages} from '../roles';

import './permission_policy_details.scss';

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
    dmGmStartLabel: {id: 'admin.permission_policies.permission.dm_gm_start.label', defaultMessage: 'Start Direct and Group Messages'},
    dmGmStartDescription: {id: 'admin.permission_policies.permission.dm_gm_start.description', defaultMessage: 'Allow users to start new direct and group messages'},
    dmGmReadAccessLabel: {id: 'admin.permission_policies.permission.dm_gm_read_access.label', defaultMessage: 'Read Direct and Group Messages'},
    dmGmReadAccessDescription: {id: 'admin.permission_policies.permission.dm_gm_read_access.description', defaultMessage: 'Allow users to read direct and group messages and their content'},
    dmGmWriteAccessLabel: {id: 'admin.permission_policies.permission.dm_gm_write_access.label', defaultMessage: 'Write Direct and Group Messages'},
    dmGmWriteAccessDescription: {id: 'admin.permission_policies.permission.dm_gm_write_access.description', defaultMessage: 'Allow users to post in direct and group messages and change their content'},
    dmGmHeading: {id: 'admin.permission_policies.edit.permissions.dm_gm_heading', defaultMessage: 'Direct and Group Messages'},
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

// A rule may read the other participant of a direct or group message
// (context.other_user) only for the direct and group message permissions: a
// channel has no other participant, and a conversation has no channel
// attributes. The server refuses the rest on save.
const recipientMessages = defineMessages({
    recipientWithChannelPermission: {
        id: 'admin.permission_policies.edit.recipient.unavailable_with_channel_permission',
        defaultMessage: 'Recipient attributes only work with the direct and group message permissions',
    },
    channelAttributesWithDmGm: {
        id: 'admin.permission_policies.edit.recipient.channel_attributes_with_dm_gm',
        defaultMessage: 'Channel attributes don\'t apply to direct and group message permissions',
    },
    permissionWithRecipient: {
        id: 'admin.permission_policies.edit.recipient.permission_unavailable_with_recipient',
        defaultMessage: 'Can\'t be used with rules about the recipient',
    },
    permissionWithChannelAttributes: {
        id: 'admin.permission_policies.edit.recipient.permission_unavailable_with_channel_attributes',
        defaultMessage: 'Can\'t be used with rules about channel attributes',
    },
    notAvailable: {
        id: 'admin.permission_policies.edit.permissions.not_available',
        defaultMessage: 'Not available ({count})',
    },
    conflictTitle: {
        id: 'admin.permission_policies.edit.recipient.conflict.title',
        defaultMessage: 'This policy can\'t be saved',
    },
    mixedAttributes: {
        id: 'admin.permission_policies.edit.recipient.conflict.mixed_attributes',
        defaultMessage: 'The rules use both recipient attributes and channel attributes. Remove one of them.',
    },
    recipientWithPermissions: {
        id: 'admin.permission_policies.edit.recipient.conflict.permissions',
        defaultMessage: 'The rules use recipient attributes, which only work with the direct and group message permissions. Remove {permissions}, or the recipient attributes.',
    },
    groupInfoTitle: {
        id: 'admin.permission_policies.edit.recipient.group_info.title',
        defaultMessage: 'Recipient rules check everyone in the conversation',
    },
    groupInfoText: {
        id: 'admin.permission_policies.edit.recipient.group_info.text',
        defaultMessage: 'In a group message, every other member must meet the recipient conditions. If any member doesn\'t, the permission doesn\'t apply to the whole conversation.',
    },
    recipientLabel: {
        id: 'admin.permission_policies.edit.recipient.attribute_label',
        defaultMessage: 'Recipient: {name}',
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

const AVAILABLE_PERMISSIONS: PermissionDefinition[] = [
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
    {
        value: ACCESS_CONTROL_ACTION_DM_GM_START,
        label: permissionMessages.dmGmStartLabel,
        description: permissionMessages.dmGmStartDescription,
        group: 'dm_gm',
    },
    {
        value: ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
        label: permissionMessages.dmGmReadAccessLabel,
        description: permissionMessages.dmGmReadAccessDescription,
        group: 'dm_gm',
    },
    {
        value: ACCESS_CONTROL_ACTION_DM_GM_WRITE_ACCESS,
        label: permissionMessages.dmGmWriteAccessLabel,
        description: permissionMessages.dmGmWriteAccessDescription,
        group: 'dm_gm',
    },
];

const DM_GM_PERMISSIONS = new Set(AVAILABLE_PERMISSIONS.filter((p) => p.group === 'dm_gm').map((p) => p.value));

interface PermissionDefinition {
    value: string;
    label: MessageDescriptor;
    description: MessageDescriptor;

    // Listed under their own heading. These are evaluated against the system, never a channel.
    group?: 'dm_gm';
}

interface PolicyActions {
    fetchPolicy: (id: string) => Promise<ActionResult>;
    createPolicy: (policy: AccessControlPolicy) => Promise<ActionResult>;
    deletePolicy: (id: string) => Promise<ActionResult>;
    setNavigationBlocked: (blocked: boolean) => void;
}

export interface PermissionPolicyDetailsProps {
    policy?: AccessControlPolicy;
    policyId?: string;
    accessControlSettings: AccessControlSettings;
    sessionAttributesEnabled: boolean;
    actions: PolicyActions;
}

function getPermissionActions(rules: AccessControlPolicyRule[]): string[] {
    const allActions = rules.flatMap((r) => r.actions || []);
    return [...new Set(allActions)];
}

function buildRulesWithActions(expression: string, selectedActions: string[]): AccessControlPolicyRule[] {
    const trimmed = expression.trim();
    if (!trimmed || selectedActions.length === 0) {
        return [];
    }
    return [{actions: selectedActions, expression: trimmed}];
}

function PermissionPolicyDetails({
    policy,
    policyId,
    actions,
    accessControlSettings,
    sessionAttributesEnabled,
}: PermissionPolicyDetailsProps): JSX.Element {
    const [policyName, setPolicyName] = useState(policy?.name || '');

    // Not seeded from `policy`: the list leaves the search endpoint's copy in the
    // store, and search returns rules in their stored form — a rank comparison is
    // stored desugared as `_rank_ge(...)`, which /cel/visual_ast rejects, so the
    // editor would fire a doomed parse on mount. fetchPolicy below is the only
    // source; it also sets the name, role and permissions seeded here.
    const [expression, setExpression] = useState('');
    const [selectedRole, setSelectedRole] = useState(policy?.roles?.[0] || 'system_user');
    const [selectedPermissions, setSelectedPermissions] = useState<string[]>(
        getPermissionActions(policy?.rules || []),
    );
    const [serverError, setServerError] = useState<string | undefined>(undefined);
    const [editorMode, setEditorMode] = useState<EditorMode>('table');
    const [saveNeeded, setSaveNeeded] = useState(false);
    const [saving, setSaving] = useState(false);
    const [autocompleteResult, setAutocompleteResult] = useState<UserPropertyField[]>([]);
    const [attributesLoaded, setAttributesLoaded] = useState(false);
    const [showDeleteConfirmationModal, setShowDeleteConfirmationModal] = useState(false);
    const [showChannelAccessConfirmModal, setShowChannelAccessConfirmModal] = useState(false);
    const [pageLoaded, setPageLoaded] = useState(false);
    const [loadFailed, setLoadFailed] = useState(false);
    const [showTest, setShowTest] = useState(false);

    const isBotScope = selectedRole === SYSTEM_BOT_ROLE;
    const scope: PolicyScope = isBotScope ? 'bot' : 'user';

    const {formatMessage, formatList} = useIntl();
    const abacActions = useChannelAccessControlActions();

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
        const isControlled = (name: string) => {
            const field = findCustomField(name);
            return !field || hasControlledAttributeValues(field);
        };
        const isTrustedCondition = (condition: string) => referencedNativeUserAttributeNames(condition).length > 0 ||
            referencedOtherUserNativeAttributeNames(condition).length > 0 ||
            referencedSessionAttributeNames(condition).some((name) => SERVER_VERIFIED_SESSION_ATTRIBUTES.includes(name)) ||
            referencedUserAttributeNames(condition).some(isControlled) ||
            referencedOtherUserAttributeNames(condition).some(isControlled);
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

        // The recipient can change their own user-managed attributes too.
        userManagedLabels.push(...referencedOtherUserAttributeNames(expression).flatMap((name) => {
            const field = findCustomField(name);
            return field && !hasControlledAttributeValues(field) ? [formatMessage(recipientMessages.recipientLabel, {name: getUserPropertyFieldLabel(field)})] : [];
        }));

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
        loadPage().finally(() => setPageLoaded(true));
    }, [policyId]);

    const loadPage = async (): Promise<void> => {
        setLoadFailed(false);

        // Permission policies can reference resource.attributes.* (the accessed
        // channel), so request channel fields too.
        const fieldsPromise = abacActions.getAccessControlFields('', 100, true).then((result) => {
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
                        id: 'admin.permission_policies.edit.error.load',
                        defaultMessage: 'Failed to load policy',
                    }));
                    return;
                }
                const loaded: AccessControlPolicy | undefined = result.data;
                const rules = loaded?.rules || [];
                const loadedExpression = rules[0]?.expression || '';

                setPolicyName(loaded?.name || '');
                setSelectedRole(loaded?.roles?.[0] || 'system_user');
                setExpression(loadedExpression);
                setSelectedPermissions(getPermissionActions(rules));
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
        if (!AVAILABLE_ROLES.some((role) => role.value === selectedRole)) {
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
        if (recipientConflicts.length > 0) {
            setServerError(recipientConflicts[0]);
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
            const result = await actions.createPolicy({
                id: policyId || '',
                name: policyName,
                rules: buildRulesWithActions(expression, selectedPermissions),
                roles: [selectedRole],
                type: 'permission',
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
            actions.setNavigationBlocked(false);
            getHistory().push('/admin_console/system_attributes/permission_policies');
        } finally {
            setSaving(false);
            saveInProgress.current = false;
        }
    };

    const handleTestClick = () => setShowTest(true);

    // Channel Read Access and Read Direct and Group Messages hide content from users
    // without telling them, and Manage Channel can take editing away from the people
    // maintaining channels, so any of them gets a confirmation step. Other policies save
    // straight through.
    const confirmableActions = useMemo(() => selectedPermissions.filter((permission) =>
        permission === ACCESS_CONTROL_ACTION_CHANNEL_READ_ACCESS ||
        permission === ACCESS_CONTROL_ACTION_CHANNEL_MANAGEMENT_ACCESS ||
        permission === ACCESS_CONTROL_ACTION_DM_GM_READ_ACCESS,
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
            const result = await actions.deletePolicy(policyId);
            if (result.error) {
                setServerError(formatMessage({
                    id: 'admin.permission_policies.edit.error.delete',
                    defaultMessage: 'Error deleting policy: {error}',
                }, {error: String(result.error.message || result.error)}));
                return;
            }
            actions.setNavigationBlocked(false);
            getHistory().push('/admin_console/system_attributes/permission_policies');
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

    const availableToAdd = AVAILABLE_PERMISSIONS.filter(
        (p) => !selectedPermissions.includes(p.value) &&

            // The direct and group message actions are enforced through the channel
            // access gates, which the same flag switches on.
            (channelPermissionActionsEnabled || (!ACCESS_CONTROL_CHANNEL_PERMISSION_ACTIONS.includes(p.value) && !DM_GM_PERMISSIONS.has(p.value))),
    );

    // A rule about the recipient works only with the direct and group message
    // permissions, and a rule about the channel only without them. Whatever the
    // rules rule out is listed as not available, with why.
    const usesRecipient = channelPermissionActionsEnabled && referencesOtherUser(expression);
    const usesChannelAttributes = referencesResourceAttributes(expression);
    const unavailableReasonFor = (p: PermissionDefinition): string | undefined => {
        if (usesRecipient && p.group !== 'dm_gm') {
            return formatMessage(recipientMessages.permissionWithRecipient);
        }
        if (usesChannelAttributes && p.group === 'dm_gm') {
            return formatMessage(recipientMessages.permissionWithChannelAttributes);
        }
        return undefined;
    };
    const unavailableToAdd = availableToAdd.filter((p) => unavailableReasonFor(p));
    const channelPermissionsToAdd = availableToAdd.filter((p) => !p.group && !unavailableReasonFor(p));
    const dmGmPermissionsToAdd = availableToAdd.filter((p) => p.group === 'dm_gm' && !unavailableReasonFor(p));

    const selectedNonDmGmPermissions = selectedPermissions.filter((p) => !DM_GM_PERMISSIONS.has(p));
    const hasDmGmPermission = selectedPermissions.some((p) => DM_GM_PERMISSIONS.has(p));

    // What the rule editor offers as not available.
    const recipientUnavailableReason = selectedNonDmGmPermissions.length > 0 ? formatMessage(recipientMessages.recipientWithChannelPermission) : undefined;
    const channelAttributesUnavailableReason = hasDmGmPermission ? formatMessage(recipientMessages.channelAttributesWithDmGm) : undefined;

    // Rules and permissions that can't be saved together, typically from
    // editing the expression by hand. Save is blocked until they are fixed.
    const recipientConflicts: string[] = [];
    if (usesRecipient && usesChannelAttributes) {
        recipientConflicts.push(formatMessage(recipientMessages.mixedAttributes));
    }
    if (usesRecipient && selectedNonDmGmPermissions.length > 0) {
        recipientConflicts.push(formatMessage(recipientMessages.recipientWithPermissions, {
            permissions: formatList(selectedNonDmGmPermissions.map((p) => {
                const def = AVAILABLE_PERMISSIONS.find((d) => d.value === p);
                return def ? formatMessage(def.label) : p;
            }), {type: 'conjunction'}),
        }));
    }

    const selectedChannelPermissions = selectedPermissions.filter((p) => !DM_GM_PERMISSIONS.has(p));
    const selectedDmGmPermissions = selectedPermissions.filter((p) => DM_GM_PERMISSIONS.has(p));

    const actionLabels = useMemo(() => Object.fromEntries(AVAILABLE_PERMISSIONS.map((p) => [p.value, formatMessage(p.label)])), [formatMessage]);

    const renderPermissionRow = (permValue: string) => {
        const permDef = AVAILABLE_PERMISSIONS.find((p) => p.value === permValue);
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
    };

    const renderAddPermissionItem = (perm: PermissionDefinition) => (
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
    );

    return (
        <div className='wrapper--fixed PermissionPolicySettings'>
            <AdminHeader withBackButton={true}>
                <div>
                    <BlockableLink
                        to='/admin_console/system_attributes/permission_policies'
                        className='fa fa-angle-left back'
                    />
                    <FormattedMessage
                        id='admin.permission_policies.edit.title'
                        defaultMessage='Attribute-Based Permission Policy'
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
                                    id: 'admin.permission_policies.edit.error.load',
                                    defaultMessage: 'Failed to load policy',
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
                                        primaryButtonLabel={formatMessage({
                                            id: 'admin.permission_policies.edit.notice.button',
                                            defaultMessage: 'Configure user attributes',
                                        })}
                                        onPrimaryAction={() => {
                                            getHistory().push('/admin_console/system_attributes/manage_attributes');
                                        }}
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
                                        <FormattedMessage
                                            id='admin.permission_policies.edit.who.role_label'
                                            defaultMessage='Select a role from the predefined list of system roles'
                                        />
                                    </span>
                                    <Menu.Container
                                        menuButton={{
                                            id: 'pp-role-selector-btn',
                                            class: 'pp-role-dropdown-button',
                                            children: (
                                                <>
                                                    <span>{(() => {
                                                        const found = AVAILABLE_ROLES.find((r) => r.value === selectedRole);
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
                                        {AVAILABLE_ROLES.map((role) => (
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
                                simulateBlockedBy={simulateBlockedBy}
                                enableRecipientAttributes={channelPermissionActionsEnabled}
                                recipientUnavailableReason={recipientUnavailableReason}
                                channelAttributesUnavailableReason={channelAttributesUnavailableReason}
                            >
                                {recipientConflicts.length > 0 && (
                                    <div className='pp-unverified-notice'>
                                        <SectionNotice
                                            type='danger'
                                            title={formatMessage(recipientMessages.conflictTitle)}
                                            description={recipientConflicts.join(' ')}
                                        />
                                    </div>
                                )}
                                {usesRecipient && recipientConflicts.length === 0 && (
                                    <div className='pp-unverified-notice'>
                                        <SectionNotice
                                            type='info'
                                            title={formatMessage(recipientMessages.groupInfoTitle)}
                                            description={formatMessage(recipientMessages.groupInfoText)}
                                        />
                                    </div>
                                )}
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
                                subtitle={panelMessages.permissionsSubtitle}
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
                                        <>
                                            {selectedChannelPermissions.map(renderPermissionRow)}
                                            {selectedDmGmPermissions.length > 0 && (
                                                <div className='pp-permissions-table-group-header'>
                                                    {formatMessage(permissionMessages.dmGmHeading)}
                                                </div>
                                            )}
                                            {selectedDmGmPermissions.map(renderPermissionRow)}
                                        </>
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
                                        {channelPermissionsToAdd.map(renderAddPermissionItem)}
                                        {channelPermissionsToAdd.length > 0 && dmGmPermissionsToAdd.length > 0 && <Menu.Separator/>}
                                        {dmGmPermissionsToAdd.length > 0 && (
                                            <Menu.Title role='presentation'>
                                                {formatMessage(permissionMessages.dmGmHeading)}
                                            </Menu.Title>
                                        )}
                                        {dmGmPermissionsToAdd.map(renderAddPermissionItem)}
                                        {unavailableToAdd.length > 0 && (channelPermissionsToAdd.length + dmGmPermissionsToAdd.length) > 0 && <Menu.Separator/>}
                                        {unavailableToAdd.length > 0 && (
                                            <Menu.SubMenu
                                                id='pp-add-permission-unavailable'
                                                menuId='pp-add-permission-unavailable-menu'
                                                menuAriaLabel={formatMessage(recipientMessages.notAvailable, {count: unavailableToAdd.length})}
                                                labels={<span>{formatMessage(recipientMessages.notAvailable, {count: unavailableToAdd.length})}</span>}
                                            >
                                                {unavailableToAdd.map((perm) => (
                                                    <Menu.Item
                                                        key={perm.value}
                                                        id={`pp-add-permission-unavailable-${perm.value}`}
                                                        disabled={true}
                                                        labels={
                                                            <>
                                                                <span>{formatMessage(perm.label)}</span>
                                                                <span>{unavailableReasonFor(perm)}</span>
                                                            </>
                                                        }
                                                    />
                                                ))}
                                            </Menu.SubMenu>
                                        )}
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
                            policy={{
                                id: policyId || '',
                                name: policyName,
                                type: 'permission',
                                roles: [selectedRole],
                                rules: buildRulesWithActions(expression, selectedPermissions),
                            }}
                            actions={selectedPermissions}
                            ruleName={policyName}
                            actionLabels={actionLabels}
                            targetRole={selectedRole}
                            targetScope='system'
                            accessControlFields={mergedAttributes}
                            simulateRecipients={usesRecipient}
                        />
                    )}

                    {showChannelAccessConfirmModal && (
                        <ChannelAccessConfirmModal
                            show={true}
                            targetScope='system'
                            actions={confirmableActions}
                            usesRecipient={usesRecipient}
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
                        <Button
                            asChild={true}
                            emphasis='tertiary'
                        >
                            <BlockableLink to='/admin_console/system_attributes/permission_policies'>
                                <FormattedMessage
                                    id='admin.permission_policies.edit.cancel'
                                    defaultMessage='Cancel'
                                />
                            </BlockableLink>
                        </Button>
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
            )}
            {!pageLoaded && (
                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'/>
                </div>
            )}
        </div>
    );
}

export default PermissionPolicyDetails;
