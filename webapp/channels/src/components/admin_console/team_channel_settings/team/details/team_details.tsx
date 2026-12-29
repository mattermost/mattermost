// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import cloneDeep from 'lodash/cloneDeep';
import React, {type JSX} from 'react';
import {FormattedMessage} from 'react-intl';

import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';
import {getMembershipRule, buildRulesWithMembership, combineMembershipExpressions, getAutoAddFromRules, autoAddModeForToggle, hasPermissionRules} from '@mattermost/types/access_control';
import {SyncableType} from '@mattermost/types/groups';
import type {Group, SyncablePatch} from '@mattermost/types/groups';
import type {UserPropertyField} from '@mattermost/types/properties_user';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {Client4} from 'mattermost-redux/client';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {MASKED_VALUE_TOKEN_LITERAL} from 'components/admin_console/access_control/editors/shared';
import BlockableLink from 'components/admin_console/blockable_link';
import ConfirmModal from 'components/confirm_modal';
import FormError from 'components/form_error';
import AdminHeader from 'components/widgets/admin_console/admin_header';

import {getHistory} from 'utils/browser_history';
import Constants from 'utils/constants';

import {TeamAccessControl} from './team_access_control_policy';
import {TeamGroups} from './team_groups';
import TeamLevelAccessRules from './team_level_access_rules';
import TeamMembers from './team_members/index';
import TeamMembershipSyncFooter from './team_membership_sync_footer';
import {TeamModes} from './team_modes';
import TeamPermissionPolicies from './team_permission_policies';
import {TeamProfile} from './team_profile';
import {teamRuleGuardErrorId} from './team_rule_guards';

import SaveChangesPanel from '../../../save_changes_panel';
import {NeedDomainsError, NeedGroupsError, UsersWillBeRemovedError} from '../../errors';
import RemoveConfirmModal from '../../remove_confirm_modal';

export type Props = {
    teamID: string;
    team?: Team;
    totalGroups: number;
    groups: Group[];
    allGroups: Record<string, Group>;
    isDisabled?: boolean;
    isLicensedForLDAPGroups?: boolean;
    abacSupported?: boolean;
    actions: {
        setNavigationBlocked: (blocked: boolean) => void;
        getTeam: (teamId: string) => Promise<ActionResult>;
        linkGroupSyncable: (groupId: string, syncableId: string, syncableType: SyncableType, patch: SyncablePatch) => Promise<ActionResult>;
        unlinkGroupSyncable: (groupId: string, syncableId: string, syncableType: SyncableType) => Promise<ActionResult>;
        membersMinusGroupMembers: (teamId: string, groupIds: string[], page?: number, perPage?: number) => Promise<ActionResult>;
        getGroups: (teamId: string, q?: string, page?: number, perPage?: number, filterAllowReference?: boolean) => Promise<ActionResult>;
        patchTeam: (team: Team) => Promise<ActionResult>;
        patchGroupSyncable: (groupId: string, syncableId: string, syncableType: SyncableType, patch: Partial<SyncablePatch>) => Promise<ActionResult>;
        addUserToTeam: (teamId: string, userId: string) => Promise<ActionResult>;
        removeUserFromTeam: (teamId: string, userId: string) => Promise<ActionResult>;
        updateTeamMemberSchemeRoles: (teamId: string, userId: string, isSchemeUser: boolean, isSchemeAdmin: boolean) => Promise<ActionResult>;
        deleteTeam: (teamId: string) => Promise<ActionResult>;
        unarchiveTeam: (teamId: string) => Promise<ActionResult>;
        getTeamAccessControlPolicy: (teamId: string) => Promise<ActionResult>;
        getAccessControlPolicy: (id: string) => Promise<ActionResult>;
        assignTeamToAccessControlPolicy: (policyId: string, teamId: string) => Promise<ActionResult>;
        unassignTeamsFromAccessControlPolicy: (policyId: string, teamIds: string[]) => Promise<ActionResult>;
        searchPolicies: (term: string, type: string, after: string, limit: number) => Promise<ActionResult>;
        createAccessControlTeamSyncJob: (data: {policy_id?: string}) => Promise<ActionResult>;
        getTeamStats: (teamId: string) => Promise<ActionResult>;
        getTeamMembers: (teamId: string, page?: number, perPage?: number) => Promise<ActionResult>;
        saveTeamAccessPolicy: (policy: AccessControlPolicy) => Promise<ActionResult>;
        deleteAccessControlPolicy: (policyId: string) => Promise<ActionResult>;
        getAccessControlFields: (after: string, limit: number) => Promise<ActionResult>;
        searchUsersForExpression: (expression: string, term: string, after: string, limit: number, channelId?: string, teamId?: string) => Promise<ActionResult>;
    };
};

type State = {
    name: string;
    description: string;
    nameError?: React.ReactNode;
    groups: Group[];
    syncChecked: boolean;
    allAllowedChecked: boolean;
    allowedDomainsChecked: boolean;
    allowedDomains: string;
    saving: boolean;
    showRemoveConfirmation: boolean;
    usersToRemoveCount: number;
    usersToRemove: {[id: string]: UserProfile};
    usersToAdd: {[id: string]: UserProfile};
    rolesToUpdate: {
        [userId: string]: {
            schemeUser: boolean;
            schemeAdmin: boolean;
        };
    };
    totalGroups: number;
    saveNeeded: boolean;
    serverError: JSX.Element | undefined;
    previousServerError: JSX.Element | undefined;
    isLocalArchived: boolean;
    showArchiveConfirmModal: boolean;
    policyEnforced: boolean;
    accessControlPolicies: AccessControlPolicy[];
    accessControlPoliciesToRemove: string[];

    // Ids of the policies already assigned on the server when the page loaded.
    originalPolicyIds: string[];

    showAbacSaveConfirm: boolean;
    abacAffectedCount: number | null;
    abacQualifyingCount: number | null;
    abacAddCount: number | null;

    teamRulesExpression: string;
    teamRulesOriginalExpression: string;
    teamRulesExistingRules: AccessControlPolicyRule[];
    teamRulesAutoSync: boolean;
    teamRulesOriginalAutoSync: boolean;
    teamRulesHaveChanges: boolean;
    teamRulesValid: boolean;
    userAttributes: UserPropertyField[];
    attributesLoaded: boolean;
};

export default class TeamDetails extends React.PureComponent<Props, State> {
    static defaultProps = {
        team: {display_name: '', id: ''} as Team,
    };

    constructor(props: Props) {
        super(props);
        const team = props.team;
        this.state = {
            name: team?.display_name || '',
            description: team?.description || '',
            nameError: undefined,
            groups: props.groups,
            syncChecked: Boolean(team?.group_constrained),
            allAllowedChecked: Boolean(team?.allow_open_invite),
            allowedDomainsChecked: Boolean(team?.allowed_domains),
            allowedDomains: team?.allowed_domains || '',
            saving: false,
            showRemoveConfirmation: false,
            usersToRemoveCount: 0,
            usersToRemove: {},
            usersToAdd: {},
            rolesToUpdate: {},
            totalGroups: props.totalGroups,
            saveNeeded: false,
            serverError: undefined,
            previousServerError: undefined,
            isLocalArchived: team ? team.delete_at > 0 : true,
            showArchiveConfirmModal: false,
            policyEnforced: Boolean(team?.policy_enforced),
            accessControlPolicies: [],
            accessControlPoliciesToRemove: [],
            originalPolicyIds: [],
            showAbacSaveConfirm: false,
            abacAffectedCount: null,
            abacQualifyingCount: null,
            abacAddCount: null,

            teamRulesExpression: '',
            teamRulesOriginalExpression: '',
            teamRulesExistingRules: [],
            teamRulesAutoSync: false,
            teamRulesOriginalAutoSync: false,
            teamRulesHaveChanges: false,
            teamRulesValid: true,
            userAttributes: [],
            attributesLoaded: false,
        };
    }

    componentDidUpdate(prevProps: Props) {
        const {totalGroups, team} = this.props;
        const teamChanged = prevProps.team?.id !== team?.id;
        const policyEnforcedChanged = team?.policy_enforced !== prevProps.team?.policy_enforced;
        if (teamChanged) {
            this.setState({
                totalGroups,
                name: team?.display_name || '',
                description: team?.description || '',
                nameError: undefined,
                syncChecked: Boolean(team?.group_constrained),
                allAllowedChecked: Boolean(team?.allow_open_invite),
                allowedDomainsChecked: Boolean(team?.allowed_domains),
                allowedDomains: team?.allowed_domains || '',
                isLocalArchived: team ? team.delete_at > 0 : true,
                policyEnforced: Boolean(team?.policy_enforced),
            });
            if (this.props.abacSupported && team?.id) {
                this.loadUserAttributes();
                this.fetchAccessControlPolicies(team.id);
            }
        } else if (policyEnforcedChanged) {
            // Prop-driven policy_enforced change while the team is unchanged.
            this.setState({policyEnforced: Boolean(team?.policy_enforced)});
        } else if (totalGroups !== prevProps.totalGroups) {
            // getGroups resolving after mount must update the count without
            // recomputing form fields and clobbering unsaved edits.
            this.setState({totalGroups});
        }
    }

    componentDidMount() {
        const {teamID, actions} = this.props;
        actions.getTeam(teamID).
            then(() => actions.getGroups(teamID)).
            then(() => this.setState({groups: this.props.groups}));
        if (this.props.abacSupported) {
            this.loadUserAttributes();
            this.fetchAccessControlPolicies(teamID);
        }
    }

    private loadUserAttributes = async () => {
        if (this.state.attributesLoaded) {
            return;
        }
        try {
            const result = await this.props.actions.getAccessControlFields('', 100);
            if (result.error) {
                this.setState({userAttributes: [], attributesLoaded: true});
                return;
            }
            let attributes: UserPropertyField[] = [];
            if (result.data && Array.isArray(result.data)) {
                attributes = result.data;
            } else if (result.data && result.data.fields && Array.isArray(result.data.fields)) {
                attributes = result.data.fields;
            } else if (result.data && result.data.attributes && Array.isArray(result.data.attributes)) {
                attributes = result.data.attributes;
            } else if (Array.isArray(result)) {
                attributes = result as UserPropertyField[];
            }
            this.setState({userAttributes: attributes, attributesLoaded: true});
        } catch {
            this.setState({userAttributes: [], attributesLoaded: true});
        }
    };

    private fetchAccessControlPolicies = (teamId: string) => {
        if (!teamId) {
            return;
        }

        this.props.actions.getTeamAccessControlPolicy(teamId).then((result) => {
            if (!result.data) {
                return;
            }

            const {policy, enforced} = result.data as {policy: AccessControlPolicy | null; enforced: boolean};
            if (!policy) {
                this.setState({accessControlPolicies: [], policyEnforced: enforced, originalPolicyIds: []});
                return;
            }

            // Extract team-level rules and auto-sync from the child policy regardless of imports.
            const membershipRule = getMembershipRule(policy.rules);
            const rulesExpression = membershipRule?.expression || '';
            const autoSync = getAutoAddFromRules(policy.rules);

            this.setState({
                teamRulesExpression: rulesExpression,
                teamRulesOriginalExpression: rulesExpression,
                teamRulesExistingRules: policy.rules || [],
                teamRulesAutoSync: autoSync,
                teamRulesOriginalAutoSync: autoSync,
                teamRulesHaveChanges: false,
            });

            const parentIds = policy.imports || [];
            if (parentIds.length === 0) {
                this.setState({accessControlPolicies: [], policyEnforced: enforced, originalPolicyIds: []});
                return;
            }

            Promise.all(parentIds.map((policyId) =>
                this.props.actions.getAccessControlPolicy(policyId).then((policyResult) => {
                    if (policyResult.error) {
                        throw new Error(policyResult.error.message || 'Failed to fetch policy');
                    }
                    return policyResult.data as AccessControlPolicy;
                }),
            )).then((policies) => {
                this.setState({
                    accessControlPolicies: policies,
                    policyEnforced: enforced,
                    originalPolicyIds: policies.map((p) => p.id),
                });
            });
        });
    };

    private fetchLatestTeamRules = async (teamId: string): Promise<{rules: AccessControlPolicyRule[]} | {error: {message?: string}}> => {
        const result = await this.props.actions.getTeamAccessControlPolicy(teamId);
        if (result.error || !result.data) {
            return {error: {message: result.error?.message || 'Failed to load the team access policy'}};
        }
        const {policy} = result.data as {policy: AccessControlPolicy | null};
        return {rules: policy?.rules || []};
    };

    private handleTeamRulesChange = (_hasChanges: boolean, expression: string, autoSync: boolean) => {
        // Ignore the child's own hasChanges: it freezes its "original" at first mount,
        // before the policy loads, so removing the only rule reads as "no change". Compare
        // against our own loaded/last-saved originals instead.
        const hasRealTeamRulesChanges =
            expression !== this.state.teamRulesOriginalExpression ||
            autoSync !== this.state.teamRulesOriginalAutoSync;

        this.setState({
            teamRulesExpression: expression,
            teamRulesAutoSync: autoSync,
            teamRulesHaveChanges: hasRealTeamRulesChanges,
            policyEnforced: true,
        });

        if (hasRealTeamRulesChanges) {
            this.setState({saveNeeded: true});
            this.props.actions.setNavigationBlocked(true);
        }
    };

    private handleTeamRulesValidityChange = (teamRulesValid: boolean) => {
        if (teamRulesValid !== this.state.teamRulesValid) {
            this.setState({teamRulesValid});
        }
    };

    private teamRulesHaveMaskedValues = () => Boolean(getMembershipRule(this.state.teamRulesExistingRules)?.expression?.includes(MASKED_VALUE_TOKEN_LITERAL));

    setPolicyEnforced = (policyEnforced: boolean) => {
        this.setState({policyEnforced, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    onPolicySelected = (policy: AccessControlPolicy) => {
        const {accessControlPolicies} = this.state;
        if (accessControlPolicies.find((p) => p.id === policy.id)) {
            return;
        }

        // Linking a parent does not seed auto-add: it is the team child's own flag,
        // set explicitly in the rules section, never inherited from the parent.
        this.setState({
            accessControlPolicies: [...accessControlPolicies, policy],
            policyEnforced: true,
            saveNeeded: true,
        });
        this.props.actions.setNavigationBlocked(true);
    };

    onPolicyRemove = (policyId: string) => {
        const {accessControlPolicies, accessControlPoliciesToRemove} = this.state;
        const remaining = accessControlPolicies.filter((policy) => policy.id !== policyId);
        this.setState({
            accessControlPoliciesToRemove: [...accessControlPoliciesToRemove, policyId],
            accessControlPolicies: remaining,
            saveNeeded: true,

            // Removing the last policy with no custom rules leaves nothing to enforce;
            // drop enforcement so the save cleanly disables ABAC instead of failing the
            // "must select a policy or define rules" guard (which forced a manual toggle-off).
            policyEnforced: this.abacRemainsEnforced(remaining),
        });
        this.props.actions.setNavigationBlocked(true);
    };

    onPolicyRemoveAll = () => {
        const {accessControlPolicies, accessControlPoliciesToRemove} = this.state;
        this.setState({
            accessControlPoliciesToRemove: [...accessControlPoliciesToRemove, ...accessControlPolicies.map((p) => p.id)],
            accessControlPolicies: [],
            saveNeeded: true,
            policyEnforced: this.abacRemainsEnforced([]),
        });
        this.props.actions.setNavigationBlocked(true);
    };

    // Enforcement holds as long as something still governs membership: a linked
    // parent policy or the team's own custom rules.
    private abacRemainsEnforced = (remainingPolicies: AccessControlPolicy[]): boolean => {
        const hasTeamRules = Boolean(this.state.teamRulesExpression && this.state.teamRulesExpression.trim());
        return remainingPolicies.length > 0 || hasTeamRules;
    };

    // True once a policy is saved server-side: only load/save set the originals, so
    // staged (unsaved) links and rules read as not-yet-persisted.
    private hasPersistedAbacPolicy = (): boolean => {
        return this.state.originalPolicyIds.length > 0 || Boolean(this.state.teamRulesOriginalExpression.trim());
    };

    handleNameChange = (name: string) => {
        this.setState({name, nameError: undefined, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    handleDescriptionChange = (description: string) => {
        this.setState({description, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    setNewGroupRole = (gid: string) => {
        const groups = cloneDeep(this.state.groups).map((g) => {
            if (g.id === gid) {
                g.scheme_admin = !g.scheme_admin;
            }
            return g;
        });
        this.processGroupsChange(groups);
    };

    getTeamNameError = (): React.ReactNode => {
        if (this.state.name.trim().length < Constants.MIN_TEAMNAME_LENGTH) {
            return (
                <FormattedMessage
                    id='admin.team_settings.team_detail.teamNameRestrictions'
                    defaultMessage='Team name must be {min} or more characters up to a maximum of {max}.'
                    values={{min: Constants.MIN_TEAMNAME_LENGTH, max: Constants.MAX_TEAMNAME_LENGTH}}
                />
            );
        }
        return undefined;
    };

    handleSubmit = async () => {
        const {team, groups: origGroups, teamID, actions} = this.props;
        if (!team) {
            return;
        }

        this.setState({showRemoveConfirmation: false, showArchiveConfirmModal: false, saving: true});
        const {name, description, groups, allAllowedChecked, allowedDomainsChecked, allowedDomains, syncChecked, usersToAdd, usersToRemove, rolesToUpdate} = this.state;

        let serverError: JSX.Element | undefined;

        const nameError = this.getTeamNameError();
        if (nameError) {
            this.setState({nameError, saving: false, saveNeeded: true});
            actions.setNavigationBlocked(true);
            return;
        }

        if (this.teamToBeArchived()) {
            let saveNeeded = false;
            const patchTeamResult = await actions.patchTeam({
                ...team,
                display_name: name.trim(),
                description,
            });
            if (patchTeamResult.error) {
                serverError = <FormError error={patchTeamResult.error?.message}/>;
                saveNeeded = true;
                this.setState({serverError, saving: false, saveNeeded, usersToRemoveCount: 0, rolesToUpdate: {}, usersToAdd: {}, usersToRemove: {}});
                actions.setNavigationBlocked(saveNeeded);
                return;
            }

            const result = await actions.deleteTeam(team.id);
            if ('error' in result) {
                serverError = <FormError error={result.error.message}/>;
                saveNeeded = true;
            }
            this.setState({serverError, saving: false, saveNeeded, usersToRemoveCount: 0, rolesToUpdate: {}, usersToAdd: {}, usersToRemove: {}});
            actions.setNavigationBlocked(saveNeeded);
            if (!saveNeeded) {
                getHistory().push('/admin_console/user_management/teams');
            }
            return;
        } else if (this.teamToBeRestored() && !this.state.serverError) {
            const result = await actions.unarchiveTeam(team.id);
            if ('error' in result) {
                serverError = <FormError error={result.error.message}/>;
            }
            this.setState({serverError, previousServerError: undefined});
        }

        let saveNeeded = false;
        if (allowedDomainsChecked && allowedDomains.trim().length === 0) {
            saveNeeded = true;
            serverError = <NeedDomainsError/>;
        } else if (this.state.groups.length === 0 && syncChecked) {
            serverError = <NeedGroupsError/>;
            saveNeeded = true;
        } else {
            const patchTeamSyncable = groups.
                filter((g) => {
                    return origGroups.some((group) => group.id === g.id && group.scheme_admin !== g.scheme_admin);
                }).
                map((g) => actions.patchGroupSyncable(g.id, teamID, SyncableType.Team, {scheme_admin: g.scheme_admin}));

            const link = groups.
                filter((g) => {
                    return !origGroups.some((group) => group.id === g.id);
                }).
                map((g) => actions.linkGroupSyncable(g.id, teamID, SyncableType.Team, {auto_add: true, scheme_admin: g.scheme_admin}));

            const groupResult = await Promise.all([...patchTeamSyncable, ...link]);
            const groupResultWithError = groupResult.find((r) => r.error);

            if (groupResultWithError) {
                serverError = <FormError error={groupResultWithError.error?.message}/>;
            }

            const patchTeamResult = await actions.patchTeam({
                ...team,
                display_name: name.trim(),
                description,
                group_constrained: syncChecked,
                allowed_domains: allowedDomainsChecked ? allowedDomains : '',
                allow_open_invite: allAllowedChecked,
            });

            if (patchTeamResult.error) {
                serverError = <FormError error={patchTeamResult.error?.message}/>;
            }

            const unlink = origGroups.
                filter((g) => {
                    return !groups.some((group) => group.id === g.id);
                }).
                map((g) => actions.unlinkGroupSyncable(g.id, teamID, SyncableType.Team));

            let unlinkResultWithError: ActionResult | undefined;
            if (unlink.length > 0) {
                const unlinkResult = await Promise.all(unlink);
                unlinkResultWithError = unlinkResult.find((r) => r.error);
                if (unlinkResultWithError) {
                    serverError = <FormError error={unlinkResultWithError.error?.message}/>;
                }
            }

            if (!patchTeamResult.error && !groupResultWithError && !unlinkResultWithError) {
                await actions.getGroups(teamID);
            }
        }

        const usersToAddList = Object.values(usersToAdd);
        const usersToRemoveList = Object.values(usersToRemove);
        const userRolesToUpdate = Object.keys(rolesToUpdate);
        const usersToUpdate = usersToAddList.length > 0 || usersToRemoveList.length > 0 || userRolesToUpdate.length > 0;
        if (usersToUpdate && !syncChecked) {
            const addUserActions: Array<Promise<ActionResult>> = [];
            const removeUserActions: Array<Promise<ActionResult>> = [];
            const {addUserToTeam, removeUserFromTeam, updateTeamMemberSchemeRoles} = this.props.actions;
            usersToAddList.forEach((user) => {
                addUserActions.push(addUserToTeam(teamID, user.id));
            });
            usersToRemoveList.forEach((user) => {
                removeUserActions.push(removeUserFromTeam(teamID, user.id));
            });

            if (addUserActions.length > 0) {
                const result = await Promise.all(addUserActions);
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                }
            }

            if (removeUserActions.length > 0) {
                const result = await Promise.all(removeUserActions);
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                }
            }

            const rolesToPromote: Array<Promise<ActionResult>> = [];
            const rolesToDemote: Array<Promise<ActionResult>> = [];
            userRolesToUpdate.forEach((userId) => {
                const {schemeUser, schemeAdmin} = rolesToUpdate[userId];
                if (schemeAdmin) {
                    rolesToPromote.push(updateTeamMemberSchemeRoles(teamID, userId, schemeUser, schemeAdmin));
                } else {
                    rolesToDemote.push(updateTeamMemberSchemeRoles(teamID, userId, schemeUser, schemeAdmin));
                }
            });

            if (rolesToPromote.length > 0) {
                const result = await Promise.all(rolesToPromote);
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                }
            }

            if (rolesToDemote.length > 0) {
                const result = await Promise.all(rolesToDemote);
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                }
            }
        }

        if (this.props.abacSupported) {
            const {policyEnforced, accessControlPolicies, accessControlPoliciesToRemove, teamRulesExpression, teamRulesAutoSync, teamRulesHaveChanges} = this.state;

            const hasTeamRules = teamRulesExpression && teamRulesExpression.trim().length > 0;
            const hasParentPolicies = accessControlPolicies.length > 0;

            // Nothing left to govern: delete the team's own policy to clear enforcement
            // ("not found" is benign). Gate on hasPersistedAbacPolicy(), not policyEnforced:
            // the latter flips with the order the rule and policy were removed in, so trusting
            // it would skip teardown and orphan the child policy (and its custom rule).
            const isEmptyAbacState = (policyEnforced || this.hasPersistedAbacPolicy()) && !hasTeamRules && !hasParentPolicies;
            if (isEmptyAbacState) {
                // The row also holds the team's permission rules, which Team Settings may
                // have changed since this page loaded: read it again, and keep the row
                // (without the membership rule and imports) while it has any.
                const latest = await this.fetchLatestTeamRules(teamID);
                let keptRules: AccessControlPolicyRule[] = [];
                if ('error' in latest) {
                    serverError = <FormError error={latest.error.message}/>;
                    saveNeeded = true;
                } else if (hasPermissionRules(latest.rules)) {
                    keptRules = buildRulesWithMembership(latest.rules, '', autoAddModeForToggle(false));
                    const policyResult = await actions.saveTeamAccessPolicy({
                        id: teamID,
                        name: team.display_name || teamID,
                        type: 'team',
                        revision: 1,
                        created_at: Date.now(),
                        imports: [],
                        rules: keptRules,
                    });
                    if ('error' in policyResult) {
                        serverError = <FormError error={this.teamPolicySaveErrorMessage(policyResult.error)}/>;
                        saveNeeded = true;
                    }
                } else {
                    try {
                        // deleteAccessControlPolicy resolves with {error} on failure rather
                        // than throwing, so inspect the result; the catch only covers an
                        // unexpected throw. A "not found" policy is benign (already gone).
                        const result = await actions.deleteAccessControlPolicy(teamID);
                        const message = (result?.error as {message?: string} | undefined)?.message ?? '';
                        if (message && !message.includes('not found')) {
                            serverError = <FormError error={message}/>;
                            saveNeeded = true;
                        }
                    } catch (deleteError) {
                        const message = deleteError instanceof Error ? deleteError.message : String(deleteError);
                        if (message && !message.includes('not found')) {
                            serverError = <FormError error={message || 'Failed to delete team access policy'}/>;
                            saveNeeded = true;
                        }
                    }
                }
                if (!saveNeeded) {
                    this.setState({
                        policyEnforced: false,
                        teamRulesOriginalExpression: '',
                        teamRulesOriginalAutoSync: false,
                        teamRulesAutoSync: false,
                        teamRulesHaveChanges: false,
                        teamRulesExistingRules: keptRules,

                        // Policy deleted — clear the loaded ids with the other originals
                        // so hasPersistedAbacPolicy() stays honest.
                        originalPolicyIds: [],
                    });
                }
            }

            const policiesToAssign = accessControlPolicies.filter((policy) => !this.state.originalPolicyIds.includes(policy.id));
            if (policiesToAssign.length > 0) {
                const result = await Promise.all(
                    policiesToAssign.map((policy) =>
                        actions.assignTeamToAccessControlPolicy(policy.id, teamID),
                    ),
                );
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                    saveNeeded = true;
                }
            }

            if (accessControlPoliciesToRemove.length > 0) {
                const result = await Promise.all(
                    accessControlPoliciesToRemove.map((policyId) =>
                        actions.unassignTeamsFromAccessControlPolicy(policyId, [teamID]),
                    ),
                );
                const resultWithError = result.find((r) => r.error);
                if (resultWithError) {
                    serverError = <FormError error={resultWithError.error?.message}/>;
                    saveNeeded = true;
                }
            }

            // Auto-add lives on the policy's membership rule, so a toggle-only change
            // is saved through the same policy write as a rule edit.
            const autoSyncChanged = teamRulesAutoSync !== this.state.teamRulesOriginalAutoSync;

            if (!saveNeeded && !isEmptyAbacState && policyEnforced && (teamRulesHaveChanges || hasParentPolicies || autoSyncChanged)) {
                try {
                    // Read the row again so permission rules added in Team Settings since
                    // this page loaded are kept by the full-row write below.
                    const latest = await this.fetchLatestTeamRules(teamID);
                    if ('error' in latest) {
                        throw new Error(latest.error.message);
                    }
                    const rules = buildRulesWithMembership(latest.rules, teamRulesExpression, autoAddModeForToggle(teamRulesAutoSync));
                    const teamPolicy: AccessControlPolicy = {
                        id: teamID,
                        name: team.display_name || teamID,
                        type: 'team',
                        revision: 1,
                        created_at: Date.now(),
                        imports: accessControlPolicies.map((p) => p.id),
                        rules,
                    };

                    const policyResult = await actions.saveTeamAccessPolicy(teamPolicy);
                    if ('error' in policyResult) {
                        serverError = <FormError error={this.teamPolicySaveErrorMessage(policyResult.error)}/>;
                        saveNeeded = true;
                    } else {
                        // Reconcile now instead of waiting for the scheduler. A private
                        // team runs the removal pass regardless of auto-add, so any
                        // enforced save (custom rules or a parent policy) must fire a job
                        // even with auto-add off or non-qualifying members linger; public
                        // teams no-op.
                        if (hasTeamRules || hasParentPolicies || teamRulesAutoSync) {
                            await actions.createAccessControlTeamSyncJob({policy_id: teamID});
                        }

                        this.setState({
                            teamRulesOriginalExpression: teamRulesExpression,
                            teamRulesOriginalAutoSync: teamRulesAutoSync,
                            teamRulesHaveChanges: false,
                            teamRulesExistingRules: rules,
                            originalPolicyIds: accessControlPolicies.map((p) => p.id),
                        });
                    }
                } catch (error) {
                    const message = error instanceof Error ? error.message : String(error);
                    serverError = <FormError error={message || 'Failed to save team access rules'}/>;
                    saveNeeded = true;
                }
            }
        }

        this.setState({
            usersToRemoveCount: 0,
            rolesToUpdate: {},
            usersToAdd: {},
            usersToRemove: {},
            accessControlPoliciesToRemove: serverError ? this.state.accessControlPoliciesToRemove : [],
            serverError,
            saving: false,
            saveNeeded,
            showAbacSaveConfirm: false,
            abacAffectedCount: null,
            abacQualifyingCount: null,
            abacAddCount: null,
        }, () => {
            actions.setNavigationBlocked(saveNeeded);
            if (!saveNeeded && !serverError) {
                getHistory().push('/admin_console/user_management/teams');
            }
        });
    };

    setToggles = (syncChecked: boolean, allAllowedChecked: boolean, allowedDomainsChecked: boolean, allowedDomains: string) => {
        this.setState({
            saveNeeded: true,
            syncChecked,
            allAllowedChecked: !syncChecked && allAllowedChecked,
            allowedDomainsChecked: !syncChecked && allowedDomainsChecked,
            allowedDomains,
        }, () => this.processGroupsChange(this.state.groups));
        this.props.actions.setNavigationBlocked(true);
    };

    async processGroupsChange(groups: Group[]) {
        const {teamID, actions} = this.props;
        actions.setNavigationBlocked(true);

        let serverError: JSX.Element | undefined;
        let usersToRemoveCount = 0;
        if (this.state.syncChecked) {
            try {
                if (groups.length === 0) {
                    serverError = <NeedGroupsError warning={true}/>;
                } else {
                    const result = await actions.membersMinusGroupMembers(teamID, groups.map((g) => g.id));
                    usersToRemoveCount = result.data ? result.data.total_count : 0;
                    if (usersToRemoveCount > 0) {
                        serverError = (
                            <UsersWillBeRemovedError
                                total={usersToRemoveCount}
                                users={result.data.users}
                                scope={'team'}
                                scopeId={this.props.teamID}
                            />
                        );
                    }
                }
            } catch (ex) {
                serverError = ex;
            }
        }
        this.setState({groups, usersToRemoveCount, saveNeeded: true, serverError});
    }

    addUsersToAdd = (users: UserProfile[]) => {
        let {usersToRemoveCount} = this.state;
        const {usersToAdd, usersToRemove} = this.state;
        const usersToAddCopy = cloneDeep(usersToAdd);
        users.forEach((user) => {
            if (usersToRemove[user.id]?.id === user.id) {
                delete usersToRemove[user.id];
                usersToRemoveCount -= 1;
            } else {
                usersToAddCopy[user.id] = user;
            }
        });
        this.setState({usersToAdd: {...usersToAddCopy}, usersToRemove: {...usersToRemove}, usersToRemoveCount, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    addUserToRemove = (user: UserProfile) => {
        let {usersToRemoveCount} = this.state;
        const {usersToAdd, usersToRemove, rolesToUpdate} = this.state;
        if (usersToAdd[user.id]?.id === user.id) {
            delete usersToAdd[user.id];
        } else if (usersToRemove[user.id]?.id !== user.id) {
            usersToRemoveCount += 1;
            usersToRemove[user.id] = user;
        }
        delete rolesToUpdate[user.id];
        this.setState({usersToRemove: {...usersToRemove}, usersToAdd: {...usersToAdd}, rolesToUpdate: {...rolesToUpdate}, usersToRemoveCount, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    addRolesToUpdate = (userId: string, schemeUser: boolean, schemeAdmin: boolean) => {
        const {rolesToUpdate} = this.state;
        rolesToUpdate[userId] = {schemeUser, schemeAdmin};
        this.setState({rolesToUpdate: {...rolesToUpdate}, saveNeeded: true});
        this.props.actions.setNavigationBlocked(true);
    };

    handleGroupRemoved = (gid: string) => {
        const groups = this.state.groups.filter((g) => g.id !== gid);
        this.setState({totalGroups: this.state.totalGroups - 1});
        this.processGroupsChange(groups);
    };

    handleGroupChange = (groupIDs: string[]) => {
        const groups = [...this.state.groups, ...groupIDs.map((gid) => this.props.allGroups[gid])];
        this.setState({totalGroups: this.state.totalGroups + groupIDs.length});
        this.processGroupsChange(groups);
    };

    hideRemoveUsersModal = () => this.setState({showRemoveConfirmation: false});

    hideArchiveConfirmModal = () => this.setState({showArchiveConfirmModal: false});

    private combineTeamAndPolicyExpressions = (teamExpression: string): string => {
        const parentExpressions = this.state.accessControlPolicies.
            map((policy) => getMembershipRule(policy.rules)?.expression);

        return combineMembershipExpressions([teamExpression, ...parentExpressions]);
    };

    private teamPolicySaveErrorMessage = (error: {server_error_id?: string; message?: string}): React.ReactNode => {
        switch (error.server_error_id) {
        case 'app.pap.save_policy.self_exclusion':
            return (
                <FormattedMessage
                    id='admin.access_control.edit_policy.self_exclusion'
                    defaultMessage='You do not satisfy one or more conditions in this policy. Contact a System Admin for assistance.'
                />
            );
        case 'app.pap.save_policy.invalid_value':
            return (
                <FormattedMessage
                    id='admin.access_control.edit_policy.invalid_value'
                    defaultMessage='Invalid value.'
                />
            );
        case 'app.pap.save_policy.forbidden':
            return (
                <FormattedMessage
                    id='admin.access_control.edit_policy.forbidden'
                    defaultMessage='You do not have permission to make this change to the policy. Contact a System Admin for assistance.'
                />
            );
        case 'app.pap.save_policy.team_resource_attributes':
        case 'app.pap.save_policy.resource_attributes_disabled': // checked before the team rule when the resource-attributes flag is off
            // The server raises these for the team's own rule and for an imported parent.
            if (teamRuleGuardErrorId(this.state.teamRulesExpression) === 'resource_attributes') {
                return (
                    <FormattedMessage
                        id='admin.team_settings.team_detail.rules.error.resource_attributes'
                        defaultMessage={'Team membership rules can\'t reference resource attributes.'}
                    />
                );
            }
            return (
                <FormattedMessage
                    id='admin.team_settings.team_detail.rules.error.parent_resource_attributes'
                    defaultMessage={'A linked membership policy references resource attributes, which team membership rules can\'t use.'}
                />
            );
        case 'model.access_policy.is_valid.session_attribute_on_membership.app_error':
            return (
                <FormattedMessage
                    id='admin.team_settings.team_detail.rules.error.session_attributes'
                    defaultMessage={'Team membership rules can\'t reference session attributes.'}
                />
            );
        default:
            return error.message;
        }
    };

    private validateTeamRulesExpression = async (rawExpression: string): Promise<JSX.Element | undefined> => {
        const invalid = (
            <FormError
                error={
                    <FormattedMessage
                        id='admin.team_settings.team_detail.rules.error.invalid_expression'
                        defaultMessage='Fix the errors in the team-specific membership rules before saving.'
                    />
                }
            />
        );

        // Already accepted by the server; don't let it block unrelated saves.
        const expression = rawExpression.trim();
        if (!expression || expression === this.state.teamRulesOriginalExpression.trim()) {
            return undefined;
        }
        if (!this.state.teamRulesValid) {
            return invalid;
        }

        // /cel/check accepts resource attributes, but the team policy save rejects them.
        if (teamRuleGuardErrorId(expression)) {
            return invalid;
        }
        try {
            const errors = await Client4.checkAccessControlExpression(expression, undefined, this.props.teamID, true);
            return errors.length ? invalid : undefined;
        } catch {
            return invalid;
        }
    };

    onSave = async () => {
        const nameError = this.getTeamNameError();
        if (nameError) {
            this.setState({nameError, saveNeeded: true});
            this.props.actions.setNavigationBlocked(true);
            return;
        }

        if (this.teamToBeArchived()) {
            this.setState({showArchiveConfirmModal: true});
            return;
        }

        // SaveButton keeps accepting clicks while it shows the saving spinner.
        if (this.state.saving) {
            return;
        }

        // Must run before anything is written: handleSubmit links parent policies before
        // saving the team policy, so a rejection there would half-apply the save. The
        // editor's own check is debounced and can lag the latest edit.
        if (this.props.abacSupported && this.state.policyEnforced) {
            this.setState({saving: true});
            const checkedExpression = this.state.teamRulesExpression;
            const invalidRulesError = await this.validateTeamRulesExpression(checkedExpression);
            if (invalidRulesError) {
                this.setState({serverError: invalidRulesError, saveNeeded: true, saving: false});
                this.props.actions.setNavigationBlocked(true);
                return;
            }

            // Edited while the check was in flight: validate what will actually be saved.
            if (this.state.teamRulesExpression !== checkedExpression) {
                this.setState({saving: false}, this.onSave);
                return;
            }
            this.setState({saving: false, serverError: undefined});
        }

        if (this.state.usersToRemoveCount > 0) {
            this.setState({showRemoveConfirmation: true});
            return;
        }

        // Disabling ABAC (no rule, no policy) drops enforcement rather than applying
        // criteria, so it skips the affected-count confirm.
        const isEmptyAbacState = !this.state.teamRulesExpression.trim() && this.state.accessControlPolicies.length === 0;

        // Confirm on changes that move membership at the next sync: a newly linked policy
        // or edited expression (can remove members), or newly enabling auto-add (backfills
        // matching non-members — count previewed per UX spec §4.4). Compare against loaded
        // originals, not teamRulesHaveChanges. Disabling auto-add is additive-only — no confirm.
        const ruleExpressionEdited = this.state.teamRulesExpression !== this.state.teamRulesOriginalExpression;
        const autoAddNewlyEnabled = this.state.teamRulesAutoSync && !this.state.teamRulesOriginalAutoSync;
        const hasAbacChanges = this.props.abacSupported && this.state.policyEnforced && !isEmptyAbacState && (
            this.state.accessControlPolicies.some((p) => !this.state.originalPolicyIds.includes(p.id)) ||
            ruleExpressionEdited ||
            autoAddNewlyEnabled
        );

        if (hasAbacChanges) {
            // Computing the preview pages through team members and can take a moment on
            // large teams; show the Save button as busy so it doesn't look frozen.
            this.setState({saving: true});

            let affectedCount: number | null = null;
            let qualifyingCount: number | null = null;
            let addCount: number | null = null;
            try {
                const effectiveExpression = this.combineTeamAndPolicyExpressions(this.state.teamRulesExpression ?? '');
                if (effectiveExpression.trim()) {
                    // The expression endpoint neither resolves policy imports nor scopes
                    // to a team, so match against all users and intersect with the team's
                    // current members. Counting matches within the team directly (a
                    // team-scoped .total) undercounts qualifying members to zero.
                    const matchResult = await this.props.actions.searchUsersForExpression(effectiveExpression, '', '', 1000);

                    // These actions resolve to {error} instead of throwing; a failed query
                    // would otherwise read as "zero matches" and show a false empty-team
                    // warning. Bail to the generic prompt (unknown counts) instead.
                    if (matchResult?.error || !matchResult?.data) {
                        throw new Error('failed to evaluate matching users');
                    }
                    const matchingUserIds = new Set(
                        ((matchResult.data as {users?: Array<{id: string}>}).users ?? []).map((u) => u.id),
                    );

                    // Page through every member — a single 200-row page would undercount
                    // both totals on teams larger than that.
                    const perPage = 200;
                    const currentMemberIds: string[] = [];
                    for (let page = 0; ; page++) {
                        // eslint-disable-next-line no-await-in-loop
                        const membersResult = await this.props.actions.getTeamMembers(this.props.teamID, page, perPage);
                        if (membersResult?.error) {
                            throw new Error('failed to load team members');
                        }
                        const batch = (membersResult?.data as Array<{user_id: string}> | null) ?? [];
                        for (const member of batch) {
                            currentMemberIds.push(member.user_id);
                        }
                        if (batch.length < perPage) {
                            break;
                        }
                    }
                    const currentMemberSet = new Set(currentMemberIds);
                    qualifyingCount = currentMemberIds.filter((id) => matchingUserIds.has(id)).length;
                    affectedCount = currentMemberIds.length - qualifyingCount;

                    // Matching non-members the auto-add pass will pull in — so the modal
                    // previews additions, not just removals.
                    addCount = [...matchingUserIds].filter((id) => !currentMemberSet.has(id)).length;
                } else {
                    const statsResult = await this.props.actions.getTeamStats(this.props.teamID);
                    affectedCount = (statsResult?.data as {total_member_count?: number} | null)?.total_member_count ?? null;
                }
            } catch {
                affectedCount = null;
                qualifyingCount = null;
                addCount = null;
            }

            // Hand off to the confirmation modal; clear the busy state so the panel isn't
            // spinning behind it (the modal's Apply button drives the actual save).
            this.setState({saving: false, showAbacSaveConfirm: true, abacAffectedCount: affectedCount, abacQualifyingCount: qualifyingCount, abacAddCount: addCount});
            return;
        }

        this.handleSubmit();
    };

    teamToBeArchived = () => {
        const {isLocalArchived} = this.state;
        const isServerArchived = this.props.team?.delete_at !== 0;
        return isLocalArchived && !isServerArchived;
    };

    teamToBeRestored = () => {
        const {isLocalArchived} = this.state;
        const isServerArchived = this.props.team?.delete_at !== 0;
        return !isLocalArchived && isServerArchived;
    };

    onToggleArchive = () => {
        const {isLocalArchived, serverError, previousServerError} = this.state;
        const {isDisabled} = this.props;
        if (isDisabled) {
            return;
        }

        const newState: Partial<State> = {
            saveNeeded: true,
            isLocalArchived: !isLocalArchived,
            previousServerError: undefined,
            serverError: undefined,
        };

        if (newState.isLocalArchived) {
            newState.previousServerError = serverError;
            newState.serverError = undefined;
        } else {
            newState.serverError = previousServerError;
            newState.previousServerError = undefined;
        }
        this.props.actions.setNavigationBlocked(true);
        this.setState(newState as State);
    };

    render = () => {
        const {team, isLicensedForLDAPGroups} = this.props;

        if (!team) {
            return null;
        }

        const {totalGroups, saving, saveNeeded, serverError, groups, allAllowedChecked, allowedDomainsChecked, allowedDomains, syncChecked, showRemoveConfirmation, usersToRemoveCount, isLocalArchived, showArchiveConfirmModal, showAbacSaveConfirm, abacAffectedCount, abacQualifyingCount, abacAddCount, teamRulesAutoSync} = this.state;

        // Preview lines for the apply-policy confirmation. Use the edited privacy state
        // (allAllowedChecked), not the saved prop, since the admin may flip public/private
        // in the same save. Empty only when nothing is kept and nothing is added.
        const willBePrivate = !allAllowedChecked;
        const willAutoAdd = teamRulesAutoSync && abacAddCount !== null && abacAddCount > 0;
        const willEndEmpty = willBePrivate && abacQualifyingCount === 0 && !willAutoAdd;
        const missingGroup = (og: {id: string}) => !groups.find((g) => g.id === og.id);
        const removedGroups = this.props.groups.filter(missingGroup);
        const nonArchivedContent = (
            <>
                <RemoveConfirmModal
                    amount={usersToRemoveCount}
                    inChannel={false}
                    show={showRemoveConfirmation}
                    onCancel={this.hideRemoveUsersModal}
                    onConfirm={this.handleSubmit}
                />

                <TeamModes
                    allAllowedChecked={allAllowedChecked}
                    allowedDomainsChecked={allowedDomainsChecked}
                    allowedDomains={allowedDomains}
                    syncChecked={syncChecked}
                    onToggle={this.setToggles}
                    isDisabled={this.props.isDisabled}
                    isLicensedForLDAPGroups={isLicensedForLDAPGroups}
                    abacSupported={this.props.abacSupported}
                    policyEnforced={this.state.policyEnforced}
                    policyEnforcedToggleAvailable={this.state.accessControlPolicies.length === 0}
                    onPolicyEnforcedToggle={this.setPolicyEnforced}
                />

                {this.props.abacSupported && this.state.policyEnforced && (
                    <>
                        <TeamAccessControl
                            parentPolicies={this.state.accessControlPolicies}
                            actions={{
                                onPolicySelected: this.onPolicySelected,
                                onPolicyRemove: this.onPolicyRemove,
                                searchPolicies: this.props.actions.searchPolicies,
                            }}
                        />

                        <TeamLevelAccessRules
                            team={team}
                            userAttributes={this.state.userAttributes}
                            onRulesChange={this.handleTeamRulesChange}
                            initialExpression={this.state.teamRulesExpression}
                            initialAutoSync={this.state.teamRulesAutoSync}
                            isDisabled={this.props.isDisabled}
                            hasParentPolicies={this.state.accessControlPolicies.length > 0}
                            hasMaskedRows={this.teamRulesHaveMaskedValues()}
                            onValidityChange={this.handleTeamRulesValidityChange}
                            attributesLoaded={this.state.attributesLoaded}
                            syncFooter={
                                <TeamMembershipSyncFooter
                                    teamId={this.props.teamID}
                                    hasAbacPolicy={this.hasPersistedAbacPolicy()}
                                />
                            }
                        />
                    </>
                )}

                {this.props.abacSupported && (
                    <TeamPermissionPolicies
                        team={team}
                        rules={this.state.teamRulesExistingRules}
                    />
                )}

                {isLicensedForLDAPGroups && !this.state.policyEnforced &&
                    <TeamGroups
                        syncChecked={syncChecked}
                        team={team}
                        groups={groups}
                        removedGroups={removedGroups}
                        totalGroups={totalGroups}
                        onAddCallback={this.handleGroupChange}
                        onGroupRemoved={this.handleGroupRemoved}
                        setNewGroupRole={this.setNewGroupRole}
                        isDisabled={this.props.isDisabled}
                    />
                }

                {!syncChecked &&
                    <TeamMembers
                        onRemoveCallback={this.addUserToRemove}
                        onAddCallback={this.addUsersToAdd}
                        usersToRemove={this.state.usersToRemove}
                        usersToAdd={this.state.usersToAdd}
                        updateRole={this.addRolesToUpdate}
                        teamId={this.props.teamID}
                        isDisabled={this.props.isDisabled}
                    />
                }
            </>
        );

        return (
            <div className='wrapper--fixed'>
                <AdminHeader withBackButton={true}>
                    <div>
                        <BlockableLink
                            to='/admin_console/user_management/teams'
                            className='fa fa-angle-left back'
                        />
                        <FormattedMessage
                            id='admin.team_settings.team_detail.group_configuration'
                            defaultMessage='Team Configuration'
                        />
                    </div>
                </AdminHeader>

                <div className='admin-console__wrapper'>
                    <div className='admin-console__content'>
                        <TeamProfile
                            team={team}
                            name={this.state.name}
                            description={this.state.description}
                            nameError={this.state.nameError}
                            onNameChange={this.handleNameChange}
                            onDescriptionChange={this.handleDescriptionChange}
                            onToggleArchive={this.onToggleArchive}
                            isArchived={isLocalArchived}
                            isDisabled={this.props.isDisabled}
                        />
                        <ConfirmModal
                            show={showArchiveConfirmModal}
                            title={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.archive_confirm.title'
                                    defaultMessage='Save and Archive Team'
                                />
                            }
                            message={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.archive_confirm.message'
                                    defaultMessage={'Archiving will remove the team from the user interface but its contents remain in the database and may still be accessible with the API. Are you sure you wish to save and archive this team?'}
                                />
                            }
                            confirmButtonText={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.archive_confirm.button'
                                    defaultMessage='Archive'
                                />
                            }
                            onConfirm={this.handleSubmit}
                            onCancel={this.hideArchiveConfirmModal}
                        />
                        <ConfirmModal
                            show={showAbacSaveConfirm}
                            title={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.save_confirm.title'
                                    defaultMessage='Apply membership policy'
                                />
                            }
                            message={
                                <div>
                                    {willEndEmpty && (
                                        <p className='text-warning'>
                                            <FormattedMessage
                                                id='admin.team_settings.team_detail.save_confirm.empty_team_warning'
                                                defaultMessage='Warning: No current members meet the criteria. Saving may result in an empty private team.'
                                            />
                                        </p>
                                    )}
                                    {willAutoAdd && (
                                        <p>
                                            <FormattedMessage
                                                id='admin.team_settings.team_detail.save_confirm.add_body'
                                                defaultMessage='{count} qualifying {count, plural, one {user} other {users}} will be added at the next sync.'
                                                values={{count: abacAddCount}}
                                            />
                                        </p>
                                    )}
                                    {willBePrivate && abacAffectedCount !== null && abacAffectedCount > 0 && (
                                        <p>
                                            <FormattedMessage
                                                id='admin.team_settings.team_detail.save_confirm.body'
                                                defaultMessage='{count} {count, plural, one {member does} other {members do}} not currently meet the criteria and will be removed at the next sync.'
                                                values={{count: abacAffectedCount}}
                                            />
                                        </p>
                                    )}
                                    <p>
                                        <FormattedMessage
                                            id='admin.team_settings.team_detail.save_confirm.question'
                                            defaultMessage='Are you sure you want to apply the membership policy?'
                                        />
                                    </p>
                                </div>
                            }
                            confirmButtonText={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.save_confirm.confirm'
                                    defaultMessage='Apply'
                                />
                            }
                            cancelButtonText={
                                <FormattedMessage
                                    id='admin.team_settings.team_detail.save_confirm.cancel'
                                    defaultMessage='Cancel'
                                />
                            }
                            onConfirm={this.handleSubmit}
                            onCancel={() => this.setState({showAbacSaveConfirm: false, abacAffectedCount: null, abacQualifyingCount: null, abacAddCount: null, saving: false})}
                        />
                        {!isLocalArchived && nonArchivedContent}
                    </div>
                </div>

                <SaveChangesPanel
                    saving={saving}
                    cancelLink='/admin_console/user_management/teams'
                    saveNeeded={saveNeeded}
                    onClick={this.onSave}
                    serverError={serverError}
                    isDisabled={this.props.isDisabled}
                />
            </div>
        );
    };
}
