// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cloneDeep from 'lodash/cloneDeep';
import React, {useState, useEffect, useMemo, type JSX} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {GenericModal} from '@mattermost/components';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {AccessControlPolicy, AccessControlPolicyActiveUpdate, AccessControlPolicyRule} from '@mattermost/types/access_control';
import {getMembershipRule, buildRulesWithMembership, getAutoAddFromRules} from '@mattermost/types/access_control';
import type {ChannelSearchOpts, ChannelWithTeamData} from '@mattermost/types/channels';
import type {AccessControlSettings} from '@mattermost/types/config';
import type {JobTypeBase} from '@mattermost/types/jobs';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import {CHANNEL_ATTRIBUTES_OBJECT_TYPE} from '@mattermost/types/properties_user';
import type {Team} from '@mattermost/types/teams';

import type {ActionResult} from 'mattermost-redux/types/actions';

import BlockableLink from 'components/admin_console/blockable_link';
import ChannelSelectorModal from 'components/channel_selector_modal';
import SaveButton from 'components/save_button';
import AdminHeader from 'components/widgets/admin_console/admin_header';
import AdminPanel from 'components/widgets/admin_console/admin_panel';
import TextSetting from 'components/widgets/settings/text_setting';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import {getHistory} from 'utils/browser_history';
import Constants from 'utils/constants';

import ChannelList from './channel_list';

import CELEditor from '../editors/cel_editor/editor';
import {
    excludeSessionAttributes,
    hasUsableAttributes,
    isSimpleExpression,
    referencesResourceAttributes,
    toCELEditorAttributes,
    MASKED_VALUE_TOKEN_LITERAL,
} from '../editors/shared';
import TableEditor from '../editors/table_editor/table_editor';
import PolicyConfirmationModal from '../modals/confirmation/confirmation_modal';

import './policy_details.scss';

const panelMessages = defineMessages({
    accessRulesTitle: {
        id: 'admin.access_control.policy.edit_policy.access_rules.title',
        defaultMessage: 'Attribute-based membership rules',
    },
    accessRulesSubtitle: {
        id: 'admin.access_control.policy.edit_policy.access_rules.subtitle',
        defaultMessage: 'Select user attributes and values that qualifying users must have',
    },
    switchToAdvanced: {
        id: 'admin.access_control.policy.edit_policy.switch_to_advanced',
        defaultMessage: 'Switch to Advanced Mode',
    },
    switchToSimple: {
        id: 'admin.access_control.policy.edit_policy.switch_to_simple',
        defaultMessage: 'Switch to Simple Mode',
    },
    channelSelectorTitle: {
        id: 'admin.access_control.policy.edit_policy.channel_selector.title',
        defaultMessage: 'Assigned channels',
    },
    channelSelectorSubtitle: {
        id: 'admin.access_control.policy.edit_policy.channel_selector.subtitle',
        defaultMessage: 'Add channels that this membership policy will apply to.',
    },
    addChannels: {
        id: 'admin.access_control.policy.edit_policy.channel_selector.addChannels',
        defaultMessage: 'Add channels',
    },
    deleteTitle: {
        id: 'admin.access_control.policy.edit_policy.delete_policy.title',
        defaultMessage: 'Delete policy',
    },
    deleteSubtitle: {
        id: 'admin.access_control.policy.edit_policy.delete_policy.subtitle',
        defaultMessage: 'This policy will be deleted and cannot be recovered.',
    },
    deleteSubtitleHasResources: {
        id: 'admin.access_control.policy.edit_policy.delete_policy.subtitle.has_resources',
        defaultMessage: 'Remove all assigned resources (eg. Channels and Teams) to be able to delete this policy',
    },
    deleteButton: {
        id: 'admin.access_control.policy.edit_policy.delete_policy.delete',
        defaultMessage: 'Delete',
    },
});

interface PolicyActions {
    fetchPolicy: (id: string) => Promise<ActionResult>;
    createPolicy: (policy: AccessControlPolicy) => Promise<ActionResult>;
    deletePolicy: (id: string) => Promise<ActionResult>;
    searchChannels: (id: string, term: string, opts: ChannelSearchOpts) => Promise<ActionResult>;
    setNavigationBlocked: (blocked: boolean) => void;
    assignChannelsToAccessControlPolicy: (policyId: string, channelIds: string[]) => Promise<ActionResult>;
    unassignChannelsFromAccessControlPolicy: (policyId: string, channelIds: string[]) => Promise<ActionResult>;
    createJob: (job: JobTypeBase & {data: any}) => Promise<ActionResult>;
    updateAccessControlPoliciesActive: (states: AccessControlPolicyActiveUpdate[]) => Promise<ActionResult>;
    getTeam: (teamId: string) => Promise<ActionResult>;
}

type AssignedTeam = {
    id: string;
    display_name: string;
};

export interface PolicyDetailsProps {
    policy?: AccessControlPolicy;
    policyId?: string;
    accessControlSettings: AccessControlSettings;
    actions: PolicyActions;
}

interface ChannelChanges {
    removed: Record<string, ChannelWithTeamData>;
    added: Record<string, ChannelWithTeamData>;
    removedCount: number;
}

interface PolicyActiveStatus {
    id: string;
    active: boolean;
}

function PolicyDetails({policy, policyId, actions, accessControlSettings}: PolicyDetailsProps): JSX.Element {
    const [policyName, setPolicyName] = useState(policy?.name || '');

    // Deliberately not seeded from `policy`: that copy comes from the policies
    // list, which is filled by the search endpoint, and search returns a rule in
    // its *stored* form. A rank comparison is stored desugared into the marker
    // call `_rank_ge(user.attributes.x, "Secret", "<fieldID>")`, which
    // /cel/visual_ast rejects — so seeding it makes TableEditor fire a doomed
    // parse on mount, and whether that 400 or fetchPolicy below resolves first
    // decides whether the editor flips to Advanced mode. fetchPolicy (the single
    // GET, which rehydrates markers back to operators) is the only source, and it
    // sets every other field seeded here too.
    const [expression, setExpression] = useState('');
    const [existingRules, setExistingRules] = useState<AccessControlPolicyRule[]>(policy?.rules || []);
    const [autoSyncMembership, setAutoSyncMembership] = useState(getAutoAddFromRules(policy?.rules));
    const [serverError, setServerError] = useState<string | undefined>(undefined);
    const [addChannelOpen, setAddChannelOpen] = useState(false);
    const [editorMode, setEditorMode] = useState<'cel' | 'table'>('table');

    // Check for masked values using existingRules when available (updated after each fetch),
    // falling back to the prop. The "--------" sentinel may be absent from a locally rebuilt
    // CEL string even when masked values are present, so we rely on the server-sourced rules.
    const hasMaskedRows = useMemo(
        () => (existingRules.length > 0 ? existingRules : (policy?.rules ?? [])).some((rule) => rule.expression?.includes(MASKED_VALUE_TOKEN_LITERAL)),
        [existingRules, policy],
    );
    const [channelChanges, setChannelChanges] = useState<ChannelChanges>({
        removed: {},
        added: {},
        removedCount: 0,
    });
    const [policyActiveStatusChanges, setPolicyActiveStatusChanges] = useState<PolicyActiveStatus[]>([]);
    const [saveNeeded, setSaveNeeded] = useState(false);
    const [saving, setSaving] = useState(false);
    const [channelsCount, setChannelsCount] = useState(0);

    // Teams assigned to this policy. In MVF teams are not editable from the policy
    // editor (assignment is done from the per-team System Console page), so this is
    // a static count read from the policy Props — used only to block deletion while
    // any team is still linked, matching how channels gate deletion.
    const [teamsCount, setTeamsCount] = useState(0);

    // The teams linked to this policy, resolved to id + name so the delete
    // gate can list them with links to their System Console pages. Assignment
    // itself lives on the per-team page (MVF), so this is display-only.
    const [assignedTeams, setAssignedTeams] = useState<AssignedTeam[]>([]);

    // Map of saved channelId → channel type. Lets the confirmation modal show
    // the right messaging for mixed / public-only / private-only policies.
    const [savedChannelTypes, setSavedChannelTypes] = useState<Record<string, string>>({});
    const [autocompleteResult, setAutocompleteResult] = useState<UserPropertyField[]>([]);
    const [attributesLoaded, setAttributesLoaded] = useState(false);
    const [showConfirmationModal, setShowConfirmationModal] = useState(false);
    const [showDeleteConfirmationModal, setShowDeleteConfirmationModal] = useState(false);
    const {formatMessage} = useIntl();

    const abacActions = useChannelAccessControlActions();

    // Memoize the custom no options message to avoid recreating it on every render
    const customNoChannelsMessage = useMemo(
        () => (
            <div
                key='no-channels-available'
                className='no-channel-message'
            >
                <p className='primary-message'>
                    <FormattedMessage
                        id='admin.access_control.policy.edit_policy.no_channels_available'
                        defaultMessage='There are no channels available to add to this policy.'
                    />
                </p>
            </div>
        ),
        [],
    );

    // The autocomplete mixes the requesting user's attributes (user.attributes.*)
    // and the accessed channel's attributes (resource.attributes.*), tagged by
    // object_type. Split them: user fields drive the left picker and the
    // user.attributes.* autocomplete; channel fields back resource.attributes.*.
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

    // Check if there are any usable user attributes for ABAC (channel fields
    // are comparison targets, not standalone rules, so they don't count).
    const noUsableAttributes = attributesLoaded && !hasUsableAttributes(userFields, accessControlSettings.EnableUserManagedAttributes);

    useEffect(() => {
        loadPage();
    }, [policyId]);

    // Clear any navigation-block flag inherited from the linking page (e.g. the
    // per-team System Console page). This editor tracks its own unsaved changes,
    // so a stale flag would raise a spurious "Discard changes?" prompt on exit.
    useEffect(() => {
        actions.setNavigationBlocked(false);
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    // isSimpleExpression imported from ../editors/shared

    const loadPage = async (): Promise<void> => {
        // Fetch autocomplete fields first, as they are general and needed for both new and existing policies.
        // Parent policies reference resource.attributes.* against many channels, so request channel fields too.
        const fieldsPromise = abacActions.getAccessControlFields('', 100, true).then((result) => {
            if (result.data) {
                setAutocompleteResult(excludeSessionAttributes(result.data));
            }
            setAttributesLoaded(true);
        });

        if (policyId) {
            // For existing policies, fetch policy details and channels
            const policyPromise = actions.fetchPolicy(policyId).then(async (result) => {
                setPolicyName(result.data?.name || '');
                setExpression(getMembershipRule(result.data?.rules)?.expression || '');
                setExistingRules(result.data?.rules || []);
                setAutoSyncMembership(getAutoAddFromRules(result.data?.rules));

                // Child counts + ids are stamped by the GET handler (see
                // PopulateAccessControlPolicyChildCounts): child_ids lists channels
                // first, then teams, so the team ids are the tail after channel_count.
                // Teams aren't editable here — the count gates deletion and the ids
                // let us list the linked teams in the delete warning below.
                const policyProps = result.data?.props ?? {};
                const teamCount = (policyProps.team_count as unknown as number) || 0;
                const channelCount = (policyProps.channel_count as unknown as number) || 0;
                const childIds = (policyProps.child_ids as unknown as string[]) || [];
                setTeamsCount(teamCount);

                const teamIds = teamCount > 0 ? childIds.slice(channelCount) : [];
                if (teamIds.length > 0) {
                    const teamResults = await Promise.all(teamIds.map((id) => actions.getTeam(id)));
                    setAssignedTeams(
                        teamResults
                            .map((r) => r.data)
                            .filter((team): team is Team => Boolean(team))
                            .map((team) => ({id: team.id, display_name: team.display_name})),
                    );
                }
            });

            // Fetch the full assigned-channel list (not just a page) to know
            // the public/private split for the confirmation modal. The policy
            // assignment permission limits this to 1000; match that ceiling.
            const channelsPromise = actions.searchChannels(policyId, '', {per_page: 1000}).then((result) => {
                const channels: ChannelWithTeamData[] = result.data?.channels || [];
                setChannelsCount(result.data?.total_count || 0);
                setSavedChannelTypes(Object.fromEntries(channels.map((ch) => [ch.id, ch.type])));
            });

            // Wait for all fetches for an existing policy
            await Promise.all([fieldsPromise, policyPromise, channelsPromise]);
        } else {
            // For new policies, just ensure general fields are fetched.
            // Policy name, expression, etc., are already initialized from props or defaults by useState.
            await fieldsPromise;
        }
    };

    const preSaveCheck = () => {
        if (policyName.length === 0) {
            setServerError(
                formatMessage({
                    id: 'admin.access_control.policy.edit_policy.error.name_required',
                    defaultMessage: 'Please add a name to the policy',
                }),
            );
            return false;
        }
        if (expression.length === 0) {
            setServerError(
                formatMessage({
                    id: 'admin.access_control.policy.edit_policy.error.expression_required',
                    defaultMessage: 'Please add an expression to the policy',
                }),
            );
            return false;
        }

        return true;
    };

    const handleSubmit = async (apply = false) => {
        setSaving(true);
        try {
            let success = true;
            let currentPolicyId = policyId;

            // --- Step 1: Create/Update Policy ---
            await actions
                .createPolicy({
                    id: currentPolicyId || '',
                    name: policyName,
                    rules: buildRulesWithMembership(existingRules, expression),
                    type: 'parent',
                })
                .then((result) => {
                    if (result.error) {
                        if (result.error.server_error_id === 'app.pap.save_policy.name_exists.app_error') {
                            setServerError(
                                formatMessage({
                                    id: 'admin.access_control.edit_policy.name_exists',
                                    defaultMessage: 'A policy with this name already exists. Please choose a different name.',
                                }),
                            );
                        } else if (result.error.server_error_id === 'app.pap.save_policy.invalid_value') {
                            setServerError(formatMessage({id: 'admin.access_control.edit_policy.invalid_value', defaultMessage: 'Invalid value.'}));
                        } else if (result.error.server_error_id === 'app.pap.save_policy.self_exclusion') {
                            setServerError(
                                formatMessage({
                                    id: 'admin.access_control.edit_policy.self_exclusion',
                                    defaultMessage: 'You do not satisfy one or more conditions in this policy. Contact a System Admin for assistance.',
                                }),
                            );
                        } else if (result.error.server_error_id === 'app.pap.save_policy.forbidden') {
                            setServerError(
                                formatMessage({
                                    id: 'admin.access_control.edit_policy.forbidden',
                                    defaultMessage: 'You do not have permission to make this change to the policy. Contact a System Admin for assistance.',
                                }),
                            );
                        } else {
                            setServerError(result.error.message);
                        }
                        setShowConfirmationModal(false);
                        success = false;
                        return;
                    }
                    currentPolicyId = result.data?.id;
                    setPolicyName(result.data?.name || '');
                    setExpression(getMembershipRule(result.data?.rules)?.expression || '');
                    setExistingRules(result.data?.rules || []);
                    setAutoSyncMembership(getAutoAddFromRules(result.data?.rules));
                });

            if (!currentPolicyId || !success) {
                setShowConfirmationModal(false);
                return;
            }

            // --- Step 2: Assign Channels ---
            if (success) {
                try {
                    if (channelChanges.removedCount > 0) {
                        await actions.unassignChannelsFromAccessControlPolicy(currentPolicyId, Object.keys(channelChanges.removed));
                    }
                    if (Object.keys(channelChanges.added).length > 0) {
                        await actions.assignChannelsToAccessControlPolicy(currentPolicyId, Object.keys(channelChanges.added));
                    }

                    setChannelChanges({removed: {}, added: {}, removedCount: 0});
                } catch (error) {
                    setServerError(
                        formatMessage(
                            {
                                id: 'admin.access_control.policy.edit_policy.error.assign_channels',
                                defaultMessage: 'Error assigning channels: {error}',
                            },
                            {error: error.message},
                        ),
                    );
                    setShowConfirmationModal(false);
                    success = false;
                    return;
                }
            }

            // --- Step 3: Handle Auto-add Changes ---
            if (success && policyActiveStatusChanges.length > 0) {
                // The action resolves with an error rather than throwing, so a
                // rejected update has to be read off the result.
                const autoAddResult = await actions.updateAccessControlPoliciesActive(policyActiveStatusChanges);
                if (autoAddResult.error) {
                    setServerError(
                        formatMessage(
                            {
                                id: 'admin.access_control.policy.edit_policy.error.update_active_status',
                                defaultMessage: 'Error updating auto-add members: {error}',
                            },
                            {error: autoAddResult.error.message},
                        ),
                    );
                    setShowConfirmationModal(false);
                    success = false;
                    return;
                }
                setPolicyActiveStatusChanges([]);
            }

            // --- Step 4: Create Job if necessary ---
            if (apply) {
                try {
                    await abacActions.createAccessControlSyncJob({
                        policy_id: currentPolicyId,
                    });
                } catch (error) {
                    setServerError(
                        formatMessage(
                            {
                                id: 'admin.access_control.policy.edit_policy.error.create_job',
                                defaultMessage: 'Error creating job: {error}',
                            },
                            {error: error.message},
                        ),
                    );
                    setShowConfirmationModal(false);
                    success = false;
                    return;
                }
            }

            // --- Step 5: Navigate lastly ---
            setSaveNeeded(false);
            setShowConfirmationModal(false);
            actions.setNavigationBlocked(false);
            getHistory().push('/admin_console/system_attributes/membership_policies');
        } finally {
            setSaving(false);
        }
    };

    const handleDelete = async () => {
        if (!policyId) {
            return; // Should not happen if delete button is enabled correctly
        }

        let success = true;

        // --- Step 1: Unassign Channels (if necessary) ---
        if (channelChanges.removedCount > 0) {
            try {
                await actions.unassignChannelsFromAccessControlPolicy(policyId, Object.keys(channelChanges.removed));
            } catch (error) {
                setServerError(
                    formatMessage(
                        {
                            id: 'admin.access_control.policy.edit_policy.error.unassign_channels',
                            defaultMessage: 'Error unassigning channels: {error}',
                        },
                        {error: error.message},
                    ),
                );
                success = false;
            }
        }

        // --- Step 2: Delete Policy and Navigate ---
        if (success) {
            try {
                await actions.deletePolicy(policyId);
            } catch (error) {
                setServerError(
                    formatMessage(
                        {
                            id: 'admin.access_control.policy.edit_policy.error.delete_policy',
                            defaultMessage: 'Error deleting policy: {error}',
                        },
                        {error: error.message},
                    ),
                );
            }
        }

        if (success) {
            getHistory().push('/admin_console/system_attributes/membership_policies');
        }
    };

    const addToNewChannels = (channels: ChannelWithTeamData[]) => {
        setChannelChanges((prev) => {
            const newChanges = cloneDeep(prev);
            channels.forEach((channel: ChannelWithTeamData) => {
                if (newChanges.removed[channel.id]?.id === channel.id) {
                    delete newChanges.removed[channel.id];
                    newChanges.removedCount--;
                } else {
                    newChanges.added[channel.id] = channel;
                }
            });
            return newChanges;
        });
        setSaveNeeded(true);
        actions.setNavigationBlocked(true);
    };

    const addToRemovedChannels = (channel: ChannelWithTeamData) => {
        setChannelChanges((prev) => {
            const newChanges = cloneDeep(prev);
            if (newChanges.added[channel.id]?.id === channel.id) {
                delete newChanges.added[channel.id];
            } else if (newChanges.removed[channel.id]?.id !== channel.id) {
                newChanges.removedCount++;
                newChanges.removed[channel.id] = channel;
            }
            return newChanges;
        });
        setSaveNeeded(true);
        actions.setNavigationBlocked(true);
    };

    const handlePolicyActiveStatusChange = (changes: PolicyActiveStatus[]) => {
        setPolicyActiveStatusChanges(changes);
        setSaveNeeded(true);
        actions.setNavigationBlocked(true);
    };

    const hasChannels = () => {
        // If there are channels on the server (minus any pending removals) or newly added channels
        return channelsCount > channelChanges.removedCount || Object.keys(channelChanges.added).length > 0;
    };

    // A channel that has no value for a referenced channel attribute cannot be
    // evaluated, and the server fails closed by denying the whole rule — so every
    // member of that channel loses access. Warn as soon as the rule references any
    // channel attribute, before any channel is assigned, without checking which
    // channels actually carry a value: reading that would cost one property-values
    // request per assigned channel (the endpoint takes a single target id).
    const showChannelAttributeWarning = referencesResourceAttributes(expression);

    // Deletion is blocked while the policy still has ANY assigned resource —
    // channels or teams. Teams aren't editable from this editor (MVF), so a
    // linked team must be removed from the per-team System Console page first.
    const hasAssignedResources = () => hasChannels() || teamsCount > 0;

    // Effective channel mix = (saved - removed) + added. Reused by the
    // mixed-channel notice below the channel list and by the confirmation
    // modal so both surfaces stay in sync.
    const channelTypeCounts = useMemo(() => {
        let publicCount = 0;
        let privateCount = 0;
        for (const [id, type] of Object.entries(savedChannelTypes)) {
            if (channelChanges.removed[id]) {
                continue;
            }
            if (type === Constants.OPEN_CHANNEL) {
                publicCount++;
            } else if (type === Constants.PRIVATE_CHANNEL) {
                privateCount++;
            }
        }
        for (const ch of Object.values(channelChanges.added)) {
            if (ch.type === Constants.OPEN_CHANNEL) {
                publicCount++;
            } else if (ch.type === Constants.PRIVATE_CHANNEL) {
                privateCount++;
            }
        }
        return {publicCount, privateCount};
    }, [savedChannelTypes, channelChanges.removed, channelChanges.added]);

    const hasMixedChannels = channelTypeCounts.publicCount > 0 && channelTypeCounts.privateCount > 0;

    return (
        <div className='wrapper--fixed AccessControlPolicySettings'>
            <AdminHeader withBackButton={true}>
                <div>
                    <BlockableLink
                        to='/admin_console/system_attributes/membership_policies'
                        className='fa fa-angle-left back'
                    />
                    <FormattedMessage
                        id='admin.access_control.policy.edit_policy.title'
                        defaultMessage='Edit Membership Policy'
                    />
                </div>
            </AdminHeader>
            <div className='admin-console__wrapper'>
                <div className='admin-console__content'>
                    <div className='admin-console__setting-group'>
                        <TextSetting
                            id='admin.access_control.policy.edit_policy.policyName'
                            label={
                                <FormattedMessage
                                    id='admin.access_control.policy.edit_policy.policyName'
                                    defaultMessage='Membership policy name:'
                                />
                            }
                            value={policyName}
                            placeholder={formatMessage({
                                id: 'admin.access_control.policy.edit_policy.policyName.placeholder',
                                defaultMessage: 'Add a unique policy name',
                            })}
                            onChange={(_, value) => {
                                setPolicyName(value);
                                setSaveNeeded(true);
                                actions.setNavigationBlocked(true);
                            }}
                            labelClassName='col-sm-4 vertically-centered-label'
                            inputClassName='col-sm-8'
                            autoFocus={policyId === undefined}
                        />
                    </div>
                    {noUsableAttributes && (
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='warning'
                                title={
                                    <FormattedMessage
                                        id='admin.access_control.policy.edit_policy.notice.title'
                                        defaultMessage='Please add user attributes and values to use Attribute-Based Access Control'
                                    />
                                }
                                description={formatMessage({
                                    id: 'admin.access_control.policy.edit_policy.notice.text',
                                    defaultMessage:
                                        'You havent configured any user attributes yet. Attribute-Based Access Control requires user attributes that are either synced from an external system (like LDAP or SAML) or manually configured and enabled on this server. To start using attribute based access, please configure user attributes in System Attributes.',
                                })}
                                primaryButtonLabel={formatMessage({
                                    id: 'admin.access_control.policy.edit_policy.notice.button',
                                    defaultMessage: 'Configure user attributes',
                                })}
                                onPrimaryAction={() => {
                                    getHistory().push('/admin_console/system_attributes/manage_attributes');
                                }}
                            />
                        </div>
                    )}
                    {showChannelAttributeWarning && (
                        <div className='admin-console__warning-notice'>
                            <SectionNotice
                                type='warning'
                                title={
                                    <FormattedMessage
                                        id='admin.access_control.policy.edit_policy.channel_attribute_notice.title'
                                        defaultMessage='Channels without this attribute lose all members'
                                    />
                                }
                                description={formatMessage({
                                    id: 'admin.access_control.policy.edit_policy.channel_attribute_notice.text',
                                    defaultMessage: 'If an assigned channel is missing the referenced attribute, every member of that channel is removed.',
                                })}
                            />
                        </div>
                    )}
                    {(() => {
                        const editorModeDisabled = noUsableAttributes || (editorMode === 'cel' && !isSimpleExpression(expression));
                        let editorModeTooltip: string | undefined;
                        if (noUsableAttributes) {
                            editorModeTooltip = formatMessage({
                                id: 'admin.access_control.policy.edit_policy.no_usable_attributes_tooltip',
                                defaultMessage: 'Please configure user attributes to use the editor.',
                            });
                        } else if (editorMode === 'cel' && !isSimpleExpression(expression)) {
                            editorModeTooltip = formatMessage({
                                id: 'admin.access_control.policy.edit_policy.complex_expression_tooltip',
                                defaultMessage: 'Complex expression detected. Simple expressions editor is not available at the moment.',
                            });
                        }
                        let editorModeButton = (
                            <Button
                                disabled={editorModeDisabled}
                                emphasis='primary'
                                onClick={() => setEditorMode(editorMode === 'table' ? 'cel' : 'table')}
                            >
                                <FormattedMessage {...(editorMode === 'table' ? panelMessages.switchToAdvanced : panelMessages.switchToSimple)} />
                            </Button>
                        );
                        if (editorModeDisabled && editorModeTooltip) {
                            editorModeButton = <WithTooltip title={editorModeTooltip}>{editorModeButton}</WithTooltip>;
                        }
                        return (
                            <AdminPanel
                                id='access_control_membership_rules'
                                title={panelMessages.accessRulesTitle}
                                subtitle={panelMessages.accessRulesSubtitle}
                                button={editorModeButton}
                            >
                                {hasMaskedRows && (
                                    <div className='admin-console__warning-notice EditPolicy__masked-values-warning'>
                                        <SectionNotice
                                            type='warning'
                                            title={
                                                <FormattedMessage
                                                    id='admin.access_control.policy.edit_policy.masked_values_warning.title'
                                                    defaultMessage='This policy contains restricted values'
                                                />
                                            }
                                            description={formatMessage({
                                                id: 'admin.access_control.policy.edit_policy.masked_values_warning.text',
                                                defaultMessage:
                                                    'Some rules include attribute values you cannot see. Editing or deleting these rules may change who has access in ways you cannot fully anticipate.',
                                            })}
                                        />
                                    </div>
                                )}
                                {editorMode === 'cel' ? (
                                    <CELEditor
                                        value={expression}
                                        onChange={(value) => {
                                            setExpression(value);
                                            setSaveNeeded(true);
                                            actions.setNavigationBlocked(true);
                                        }}
                                        onValidate={() => {}}
                                        disabled={noUsableAttributes}
                                        hasMaskedRows={hasMaskedRows}
                                        userAttributes={toCELEditorAttributes(userFields, accessControlSettings.EnableUserManagedAttributes)}
                                        resourceAttributes={resourceFields.map((attr) => ({
                                            attribute: attr.name,
                                        }))}
                                    />
                                ) : (
                                    <TableEditor
                                        value={expression}
                                        onChange={(value) => {
                                            setExpression(value);
                                            setSaveNeeded(true);
                                            actions.setNavigationBlocked(true);
                                        }}
                                        onValidate={() => {}}
                                        disabled={noUsableAttributes}
                                        userAttributes={autocompleteResult}
                                        onParseError={() => {
                                            setEditorMode('cel');
                                        }}
                                        enableUserManagedAttributes={accessControlSettings.EnableUserManagedAttributes}
                                        actions={abacActions}
                                    />
                                )}
                            </AdminPanel>
                        );
                    })()}

                    <AdminPanel
                        id='access_control_assigned_channels'
                        className='add-channels'
                        title={panelMessages.channelSelectorTitle}
                        subtitle={panelMessages.channelSelectorSubtitle}
                        button={
                            <Button
                                emphasis='primary'
                                onClick={() => setAddChannelOpen(true)}
                            >
                                <FormattedMessage {...panelMessages.addChannels} />
                            </Button>
                        }
                    >
                        <ChannelList
                            onRemoveCallback={(channel) => addToRemovedChannels(channel)}
                            channelsToRemove={channelChanges.removed}
                            channelsToAdd={channelChanges.added}
                            policyId={policyId}
                            policyActiveStatusChanges={policyActiveStatusChanges}
                            onPolicyActiveStatusChange={handlePolicyActiveStatusChange}
                            saving={saving}
                        />
                        {hasMixedChannels && (
                            <div className='AccessControlPolicySettings__mixedChannelsNotice'>
                                <SectionNotice
                                    type='warning'
                                    title={
                                        <FormattedMessage
                                            id='admin.access_control.policy.edit_policy.mixed_channels.title'
                                            defaultMessage='Membership policies affect public and private channels differently'
                                        />
                                    }
                                    description={formatMessage({
                                        id: 'admin.access_control.policy.edit_policy.mixed_channels.text',
                                        defaultMessage:
                                            'On private channels, only matching users can join and non-matching members are removed. On public channels, matching users are recommended or auto-added, but the channel stays open to everyone.',
                                    })}
                                />
                            </div>
                        )}
                    </AdminPanel>
                    {policyId && (
                        <AdminPanel
                            id='access_control_delete_policy'
                            className='delete-policy'
                            title={panelMessages.deleteTitle}
                            subtitle={hasAssignedResources() ? panelMessages.deleteSubtitleHasResources : panelMessages.deleteSubtitle}
                            button={
                                <Button
                                    emphasis='primary'
                                    disabled={hasAssignedResources() || hasMaskedRows}
                                    onClick={() => {
                                        if (hasAssignedResources()) {
                                            return;
                                        }
                                        setShowDeleteConfirmationModal(true);
                                    }}
                                >
                                    <FormattedMessage {...panelMessages.deleteButton} />
                                </Button>
                            }
                        >
                            {hasMaskedRows && (
                                <div className='admin-console__warning-notice EditPolicy__delete-masked-values-warning'>
                                    <SectionNotice
                                        type='warning'
                                        title={
                                            <FormattedMessage
                                                id='admin.access_control.policy.edit_policy.delete_policy.masked_values_warning.title'
                                                defaultMessage='This policy contains restricted values - Deletion not allowed'
                                            />
                                        }
                                        description={formatMessage({
                                            id: 'admin.access_control.policy.edit_policy.delete_policy.masked_values_warning.text',
                                            defaultMessage: 'Removing this policy could affect access for users you cannot fully account for.',
                                        })}
                                    />
                                </div>
                            )}
                            {teamsCount > 0 && (
                                <div className='admin-console__warning-notice EditPolicy__delete-linked-teams-warning'>
                                    <SectionNotice
                                        type='warning'
                                        title={
                                            <FormattedMessage
                                                id='admin.access_control.policy.edit_policy.delete_policy.linked_teams_warning.title'
                                                defaultMessage='This policy is assigned to teams - Deletion not allowed'
                                            />
                                        }
                                        description={
                                            <>
                                                {formatMessage({
                                                    id: 'admin.access_control.policy.edit_policy.delete_policy.linked_teams_warning.text',
                                                    defaultMessage:
                                                        "Remove this policy from the following teams before deleting it. Team assignment is managed from each team's System Console page.",
                                                })}
                                                {assignedTeams.length > 0 && (
                                                    <ul className='EditPolicy__delete-linked-teams-list'>
                                                        {assignedTeams.map((team) => (
                                                            <li key={team.id}>
                                                                <BlockableLink to={`/admin_console/user_management/teams/${team.id}`}>
                                                                    {team.display_name}
                                                                </BlockableLink>
                                                            </li>
                                                        ))}
                                                    </ul>
                                                )}
                                            </>
                                        }
                                    />
                                </div>
                            )}
                        </AdminPanel>
                    )}
                </div>
            </div>

            {addChannelOpen && (
                <ChannelSelectorModal
                    onModalDismissed={() => setAddChannelOpen(false)}
                    onChannelsSelected={(channels) => addToNewChannels(channels)}
                    groupID={''}
                    alreadySelected={Object.values(channelChanges.added).map((channel) => channel.id)}
                    excludeTypes={['D', 'G']}
                    customNoOptionsMessage={customNoChannelsMessage}
                    excludeGroupConstrained={true}
                    excludeDefaultChannels={true}
                />
            )}

            {showConfirmationModal && (
                <PolicyConfirmationModal
                    autoAdd={autoSyncMembership}
                    onExited={() => setShowConfirmationModal(false)}
                    onConfirm={handleSubmit}
                    channelsAffected={channelsCount - channelChanges.removedCount + Object.keys(channelChanges.added).length}
                    publicChannelsAffected={channelTypeCounts.publicCount}
                    privateChannelsAffected={channelTypeCounts.privateCount}
                />
            )}

            {showDeleteConfirmationModal && (
                <GenericModal
                    onExited={() => setShowDeleteConfirmationModal(false)}
                    handleConfirm={handleDelete}
                    handleCancel={() => setShowDeleteConfirmationModal(false)}
                    modalHeaderText={
                        <FormattedMessage
                            id='admin.access_control.policy.edit_policy.delete_confirmation.title'
                            defaultMessage='Confirm Policy Deletion'
                        />
                    }
                    confirmButtonText={
                        <FormattedMessage
                            id='admin.access_control.policy.edit_policy.delete_confirmation.confirm_button'
                            defaultMessage='Delete Policy'
                        />
                    }
                    destructive={true}
                    compassDesign={true}
                >
                    <>
                        <FormattedMessage
                            id='admin.access_control.policy.edit_policy.delete_confirmation.message'
                            defaultMessage='Are you sure you want to delete this policy? This action cannot be undone.'
                        />
                    </>
                </GenericModal>
            )}

            <div className='admin-console-save'>
                <SaveButton
                    disabled={!saveNeeded}
                    saving={saving}
                    onClick={() => {
                        if (!preSaveCheck()) {
                            return;
                        }
                        if (hasChannels()) {
                            setShowConfirmationModal(true);
                        } else {
                            handleSubmit();
                        }
                    }}
                    defaultMessage={
                        <FormattedMessage
                            id='admin.access_control.edit_policy.save'
                            defaultMessage='Save'
                        />
                    }
                />
                <Button
                    asChild={true}
                    emphasis='tertiary'
                >
                    <BlockableLink to='/admin_console/system_attributes/membership_policies'>
                        <FormattedMessage
                            id='admin.access_control.edit_policy.cancel'
                            defaultMessage='Cancel'
                        />
                    </BlockableLink>
                </Button>
                {serverError && (
                    <span className='EditPolicy__error'>
                        <i className='icon icon-alert-outline' />
                        <FormattedMessage
                            id='admin.access_control.edit_policy.serverError'
                            defaultMessage='There are errors in the form above: {serverError}'
                            values={{serverError}}
                        />
                    </span>
                )}
            </div>
        </div>
    );
}

export default PolicyDetails;
