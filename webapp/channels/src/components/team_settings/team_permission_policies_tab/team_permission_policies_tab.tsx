// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {GenericModal} from '@mattermost/components';
import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';
import {
    ACCESS_CONTROL_POLICY_VERSION_V0_4,
    buildRulesWithPermissionRules,
    getPermissionRules,
    hasEffectiveRules,
} from '@mattermost/types/access_control';
import type {Team} from '@mattermost/types/teams';

import {getTeamAccessControlPolicy} from 'mattermost-redux/actions/access_control';
import {getAccessControlSettings} from 'mattermost-redux/selectors/entities/access_control';
import {getChannel, getChannelsInTeam, getCurrentChannelId} from 'mattermost-redux/selectors/entities/channels';
import {getFeatureFlagValue} from 'mattermost-redux/selectors/entities/general';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {TEAM_ROLES} from 'components/admin_console/permission_policies/roles';
import PermissionPolicyEditor, {type PermissionPolicyRule} from 'components/permission_policy_editor/permission_policy_editor';
import PermissionPolicyList, {type PermissionPolicyListItem} from 'components/permission_policy_list/permission_policy_list';

import {useChannelAccessControlActions} from 'hooks/useChannelAccessControlActions';
import Constants from 'utils/constants';

import type {GlobalState} from 'types/store';

import './team_permission_policies_tab.scss';

export const PAGE_SIZE = 10;

const NAME_EXISTS_ERROR_ID = 'app.pap.save_policy.name_exists.app_error';

const messages = defineMessages({
    title: {
        id: 'admin.permission_policies.title',
        defaultMessage: 'Permission Policies',
    },
    description: {
        id: 'team_settings.permission_policies.description',
        defaultMessage: 'These policies can restrict permissions across all channels in {teamName}. They can\'t grant permissions.',
        description: 'Description under the Permission Policies heading in Team Settings. {teamName} is the team\'s display name.',
    },
    addPolicy: {
        id: 'admin.permission_policies.add_policy',
        defaultMessage: 'Add policy',
    },
    unsaved: {
        id: 'saveChangesPanel.message',
        defaultMessage: 'You have unsaved changes',
    },
    deleteTitle: {
        id: 'admin.permission_policies.edit.delete_confirmation.title',
        defaultMessage: 'Confirm Policy Deletion',
    },
    deleteConfirm: {
        id: 'admin.permission_policies.edit.delete_confirmation.confirm',
        defaultMessage: 'Delete Policy',
    },
    deleteError: {
        id: 'admin.permission_policies.edit.error.delete',
        defaultMessage: 'Error deleting policy: {error}',
    },
    deleteMessage: {
        id: 'admin.permission_policies.edit.delete_confirmation.message',
        defaultMessage: 'Are you sure you want to delete this policy? This action cannot be undone.',
    },
});

type TeamPolicyResponse = {policy: AccessControlPolicy | null};

type Props = {
    team: Team;
    setAreThereUnsavedChanges: (unsaved: boolean) => void;
    showTabSwitchError?: boolean;

    // A stored rule to open in the editor; the list shows if it no longer exists.
    initialRuleName?: string;
};

type View = {mode: 'list'} | {mode: 'edit'; ruleName?: string};

const RESOURCE_ATTRIBUTES = /\bresource\.attributes\b/;

function toRule(rule: PermissionPolicyRule): AccessControlPolicyRule {
    return {
        name: rule.name.trim(),
        role: rule.role,
        expression: rule.expression.trim(),
        actions: rule.actions,
    };
}

function toEditorRule(rule: AccessControlPolicyRule): PermissionPolicyRule {
    return {
        name: rule.name || '',
        role: rule.role || '',
        expression: rule.expression,
        actions: rule.actions || [],
    };
}

// Simulating a rule that reads the accessed channel's attributes needs a
// channel of this team: the one in view when it is in the team, otherwise any
// public or private channel of the team the client holds.
function pickTeamChannelId(state: GlobalState, teamId: string): string | undefined {
    const isCandidate = (channelId: string) => {
        const channel = getChannel(state, channelId);
        return Boolean(channel && channel.team_id === teamId && channel.delete_at === 0 &&
            (channel.type === Constants.OPEN_CHANNEL || channel.type === Constants.PRIVATE_CHANNEL));
    };
    const currentChannelId = getCurrentChannelId(state);
    if (currentChannelId && isCandidate(currentChannelId)) {
        return currentChannelId;
    }
    const inTeam = getChannelsInTeam(state)[teamId];
    return inTeam ? [...inTeam].find(isCandidate) : undefined;
}

// Team permission rules are named v0.4 rules on the team's own policy row. The
// membership rule on the same row belongs to the Team Membership tab and never
// shows here; every save keeps it, its metadata and the row's imports as stored.
export default function TeamPermissionPoliciesTab({team, setAreThereUnsavedChanges, showTabSwitchError, initialRuleName}: Props) {
    const dispatch = useDispatch();
    const {formatMessage} = useIntl();
    const actions = useChannelAccessControlActions(undefined, team.id);
    const accessControlSettings = useSelector(getAccessControlSettings);
    const sessionAttributesEnabled = useSelector((state: GlobalState) => getFeatureFlagValue(state, 'SessionAttributes') === 'true');
    const teamChannelId = useSelector((state: GlobalState) => pickTeamChannelId(state, team.id));

    const [policy, setPolicy] = useState<AccessControlPolicy | null>(null);
    const [loading, setLoading] = useState(true);
    const [loadFailed, setLoadFailed] = useState(false);
    const [term, setTerm] = useState('');
    const [page, setPage] = useState(0);
    const [view, setView] = useState<View>(initialRuleName === undefined ? {mode: 'list'} : {mode: 'edit', ruleName: initialRuleName});
    const [dirty, setDirty] = useState(false);
    const [pendingDelete, setPendingDelete] = useState<string | undefined>(undefined);
    const [deleteError, setDeleteError] = useState<string | undefined>(undefined);

    // Ignores a load that finishes after a later one started (a save refetches too).
    const latestLoad = useRef(0);

    const fetchPolicy = useCallback(async (): Promise<ActionResult<AccessControlPolicy | null>> => {
        const result = await dispatch(getTeamAccessControlPolicy(team.id)) as ActionResult<TeamPolicyResponse>;
        if (result.error) {
            return {error: result.error};
        }
        return {data: result.data?.policy ?? null};
    }, [dispatch, team.id]);

    useEffect(() => {
        const loadId = ++latestLoad.current;
        setLoading(true);
        setLoadFailed(false);
        fetchPolicy().then((result) => {
            if (loadId !== latestLoad.current) {
                return;
            }
            if (result.error) {
                setLoadFailed(true);
            } else {
                setPolicy(result.data ?? null);
            }
            setLoading(false);
        });
    }, [fetchPolicy]);

    const handleDirtyChange = useCallback((value: boolean) => {
        setDirty(value);
        setAreThereUnsavedChanges(value);
    }, [setAreThereUnsavedChanges]);

    useEffect(() => () => setAreThereUnsavedChanges(false), [setAreThereUnsavedChanges]);

    // Each save rewrites the whole row, so saves run one at a time: two
    // overlapping deletes would otherwise each write back the other's rule.
    const saveQueue = useRef<Promise<unknown>>(Promise.resolve());

    // Rebuilds the team row from a fresh copy, so a change saved meanwhile in
    // the Team Membership tab (or by another admin) isn't overwritten, and
    // replaces only its permission rules.
    const writePermissionRules = useCallback(async (edit: (stored: AccessControlPolicyRule[]) => AccessControlPolicyRule[] | ActionResult): Promise<ActionResult> => {
        latestLoad.current++;
        const fresh = await fetchPolicy();
        if (fresh.error) {
            return {error: fresh.error};
        }
        const stored = fresh.data ?? null;
        const storedRules = stored?.rules ?? [];
        const imports = stored?.imports ?? [];

        const edited = edit(getPermissionRules(storedRules));
        if (!Array.isArray(edited)) {
            return edited;
        }

        const rules = buildRulesWithPermissionRules(storedRules, edited);
        if (!hasEffectiveRules(rules) && imports.length === 0) {
            // Nothing would be left on the row: delete it, as the Team Membership tab does.
            if (stored) {
                const result = await actions.deleteChannelPolicy(team.id);
                if (result.error && result.error.status_code !== 404) {
                    return {error: result.error};
                }
            }
            setPolicy(null);
            return {data: true};
        }

        const next: AccessControlPolicy = {
            id: team.id,
            name: team.display_name,
            type: 'team',
            version: ACCESS_CONTROL_POLICY_VERSION_V0_4,
            rules,
            imports,
        };
        const result = await actions.saveChannelPolicy(next);
        if (result.error) {
            return {error: result.error};
        }
        setPolicy(result.data ?? next);
        return {data: true};
    }, [actions, fetchPolicy, team.id, team.display_name]);

    const savePermissionRules = useCallback((edit: (stored: AccessControlPolicyRule[]) => AccessControlPolicyRule[] | ActionResult): Promise<ActionResult> => {
        const run = saveQueue.current.then(() => writePermissionRules(edit));
        saveQueue.current = run.catch(() => undefined);
        return run;
    }, [writePermissionRules]);

    const saveRule = useCallback((originalName: string | undefined, rule: PermissionPolicyRule) => savePermissionRules((stored) => {
        const saved = toRule(rule);
        if (stored.some((r) => r.name?.trim() === saved.name && r.name !== originalName)) {
            return {error: {server_error_id: NAME_EXISTS_ERROR_ID, message: ''}};
        }
        const index = originalName === undefined ? -1 : stored.findIndex((r) => r.name === originalName);
        if (index === -1) {
            return [...stored, saved];
        }
        return stored.map((r, i) => (i === index ? saved : r));
    }), [savePermissionRules]);

    const deleteRule = useCallback((name: string) => savePermissionRules((stored) => stored.filter((r) => r.name !== name)), [savePermissionRules]);

    const permissionRules = useMemo(() => getPermissionRules(policy?.rules), [policy]);

    // Simulate access evaluates the whole team row with the edited rule in
    // place, so roles the rule doesn't cover are answered by the stored rules.
    const buildSimulation = useCallback((originalName: string | undefined, rule: PermissionPolicyRule) => {
        const draft = toRule(rule);
        const others = permissionRules.filter((r) => r.name !== originalName);
        const draftRules = draft.expression && draft.actions?.length ? [...others, draft] : others;
        const rules = buildRulesWithPermissionRules(policy?.rules ?? [], draftRules);
        const needsChannel = draftRules.some((r) => RESOURCE_ATTRIBUTES.test(r.expression));
        return {
            policy: {
                id: team.id,
                name: team.display_name,
                type: 'team',
                version: ACCESS_CONTROL_POLICY_VERSION_V0_4,
                rules,
                imports: policy?.imports ?? [],
            },
            channelId: needsChannel ? teamChannelId : undefined,
        };
    }, [permissionRules, policy, team.id, team.display_name, teamChannelId]);

    const filtered: PermissionPolicyListItem[] = useMemo(() => {
        const q = term.trim().toLowerCase();
        return permissionRules.
            filter((rule) => !q || (rule.name || '').toLowerCase().includes(q)).
            map((rule) => ({
                id: rule.name || '',
                name: rule.name || '',
                role: rule.role,
                actions: rule.actions || [],
            }));
    }, [permissionRules, term]);

    const pageItems = filtered.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE);

    const onSearch = useCallback((value: string) => {
        setTerm(value);
        setPage(0);
    }, []);

    const nextPage = useCallback(() => {
        setPage((p) => ((p + 1) * PAGE_SIZE < filtered.length ? p + 1 : p));
    }, [filtered.length]);

    const previousPage = useCallback(() => {
        setPage((p) => Math.max(0, p - 1));
    }, []);

    const backToList = useCallback(() => {
        handleDirtyChange(false);
        setView({mode: 'list'});
    }, [handleDirtyChange]);

    const confirmDelete = useCallback(async () => {
        if (pendingDelete === undefined) {
            return;
        }
        const name = pendingDelete;
        setPendingDelete(undefined);
        setDeleteError(undefined);
        const result = await deleteRule(name);
        if (result.error) {
            setDeleteError(formatMessage(messages.deleteError, {error: result.error.message}));
            return;
        }
        setPage(0);
    }, [pendingDelete, deleteRule, formatMessage]);

    const unsavedNotice = dirty && showTabSwitchError && (
        <div
            className='TeamPermissionPoliciesTab__unsaved'
            role='alert'
        >
            <i className='icon icon-alert-outline'/>
            <FormattedMessage {...messages.unsaved}/>
        </div>
    );

    const stored = view.mode === 'edit' && view.ruleName !== undefined ? permissionRules.find((r) => r.name === view.ruleName) : undefined;

    // A named rule that isn't loaded yet, or no longer exists, shows the list.
    if (view.mode === 'edit' && (view.ruleName === undefined || stored)) {
        const ruleName = stored ? view.ruleName : undefined;
        return (
            <div
                className='TeamPermissionPoliciesTab TeamPermissionPoliciesTab--editor PermissionPolicySettings user-settings'
                id='permissionPoliciesSettings'
                aria-labelledby='permission_policiesButton'
                role='tabpanel'
            >
                {unsavedNotice}
                <PermissionPolicyEditor
                    key={ruleName ?? 'new'}
                    ownerScope={{type: 'team', teamId: team.id, teamName: team.display_name}}
                    roles={TEAM_ROLES}
                    policyId={ruleName}
                    initialRule={stored ? toEditorRule(stored) : undefined}
                    accessControlSettings={accessControlSettings}
                    sessionAttributesEnabled={sessionAttributesEnabled}
                    onSave={(rule) => saveRule(ruleName, rule)}
                    onDelete={() => deleteRule(ruleName || '')}
                    onDeleted={() => {
                        setPage(0);
                        backToList();
                    }}
                    onBack={backToList}
                    onDirtyChange={handleDirtyChange}
                    buildSimulation={(rule) => buildSimulation(ruleName, rule)}
                />
            </div>
        );
    }

    return (
        <div
            className='TeamPermissionPoliciesTab user-settings'
            id='permissionPoliciesSettings'
            aria-labelledby='permission_policiesButton'
            role='tabpanel'
        >
            <div className='TeamPermissionPoliciesTab__header'>
                <div>
                    <h4 className='TeamPermissionPoliciesTab__title'>
                        <FormattedMessage {...messages.title}/>
                    </h4>
                    <p className='TeamPermissionPoliciesTab__description'>
                        <FormattedMessage
                            {...messages.description}
                            values={{teamName: team.display_name}}
                        />
                    </p>
                </div>
                <Button
                    emphasis='primary'
                    onClick={() => setView({mode: 'edit'})}
                    disabled={loading || loadFailed}
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                >
                    <FormattedMessage {...messages.addPolicy}/>
                </Button>
            </div>
            {deleteError && (
                <div
                    className='TeamPermissionPoliciesTab__error'
                    role='alert'
                >
                    <i className='icon icon-alert-outline'/>
                    {deleteError}
                </div>
            )}
            <div className='PolicyTable'>
                <PermissionPolicyList
                    items={pageItems}
                    roles={TEAM_ROLES}
                    loading={loading}
                    term={term}
                    onSearch={onSearch}
                    searchErrored={loadFailed}
                    startCount={pageItems.length ? (page * PAGE_SIZE) + 1 : 0}
                    endCount={(page * PAGE_SIZE) + pageItems.length}
                    total={filtered.length}
                    nextPage={nextPage}
                    previousPage={previousPage}
                    onEdit={(name) => setView({mode: 'edit', ruleName: name})}
                    onDelete={setPendingDelete}
                />
            </div>
            {pendingDelete !== undefined && (
                <GenericModal
                    onExited={() => setPendingDelete(undefined)}
                    handleConfirm={confirmDelete}
                    handleCancel={() => setPendingDelete(undefined)}
                    modalHeaderText={<FormattedMessage {...messages.deleteTitle}/>}
                    confirmButtonText={<FormattedMessage {...messages.deleteConfirm}/>}
                    destructive={true}
                    compassDesign={true}
                >
                    <FormattedMessage {...messages.deleteMessage}/>
                </GenericModal>
            )}
        </div>
    );
}
