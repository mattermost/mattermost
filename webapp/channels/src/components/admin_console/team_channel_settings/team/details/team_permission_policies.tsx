// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import type {AccessControlPolicy, AccessControlPolicyRule} from '@mattermost/types/access_control';
import {combineMembershipExpressions, getMembershipRule, getPermissionRules} from '@mattermost/types/access_control';
import type {Team} from '@mattermost/types/teams';

import {getTeamAccessControlPolicy, validateExpressionAgainstRequester} from 'mattermost-redux/actions/access_control';
import {isTeamPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getMyTeamMember} from 'mattermost-redux/selectors/entities/teams';
import type {ActionResult} from 'mattermost-redux/types/actions';

import {openModal} from 'actions/views/modals';
import {isTeamMembershipAccessControlEnabled} from 'selectors/general';

import {TEAM_ROLES} from 'components/admin_console/permission_policies/roles';
import {getActionsLabel, getRoleLabel} from 'components/permission_policy_list/permission_policy_list';
import TeamSettingsModal from 'components/team_settings_modal';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {getHistory} from 'utils/browser_history';
import {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

import './team_access_control_policy.scss';

const messages = defineMessages({
    title: {
        id: 'admin.team_settings.team_detail.permission_policies.title',
        defaultMessage: 'Permission Policies',
        description: 'Title of the read-only Permission Policies section on the System Console team page (User Management > Teams > a team).',
    },
    subtitle: {
        id: 'admin.team_settings.team_detail.permission_policies.subtitle',
        defaultMessage: 'These policies can restrict permissions for people in {teamName}. Manage them in Team Settings.',
        description: 'Subtitle of the Permission Policies section on the System Console team page. {teamName} is the team\'s display name. Team Settings is the in-product team settings dialog.',
    },
    openTeamSettings: {
        id: 'admin.team_settings.team_detail.permission_policies.open_team_settings',
        defaultMessage: 'Open Team Settings',
        description: 'Button in the Permission Policies section of the System Console team page. Goes to the team, adding a system admin who is not a member, and opens Team Settings on its Permission Policies tab.',
    },
    editPolicy: {
        id: 'admin.team_settings.team_detail.permission_policies.edit_policy',
        defaultMessage: 'Edit {policyName}',
        description: 'Accessible label of the pencil button on a policy row in the Permission Policies section of the System Console team page. Goes to the team and opens that policy in Team Settings. {policyName} is the policy\'s name.',
    },
    empty: {
        id: 'admin.team_settings.team_detail.permission_policies.empty',
        defaultMessage: 'No permission policies found',
        description: 'Shown in the Permission Policies section of the System Console team page when the team has no permission policies.',
    },
});

type TeamPolicyResponse = {policy: AccessControlPolicy | null; parent_policies?: AccessControlPolicy[]};

// Whether opening the team would let the admin in. A member already is in, and a
// public team admits anyone; a private team admits only who meets its membership
// policy, its own rule ANDed with the policies it imports, so the admin is checked
// against that. Until the answer is known, or if it can't be had, it is no.
function useCanOpenTeam(team: Team, rules: AccessControlPolicyRule[], shown: boolean): boolean {
    const dispatch = useDispatch();
    const isMember = useSelector((state: GlobalState) => Boolean(getMyTeamMember(state, team.id)?.team_id));
    const admitsAnyone = isMember || team.allow_open_invite;
    const [meetsPolicy, setMeetsPolicy] = useState(false);

    useEffect(() => {
        if (!shown || !team.id || admitsAnyone) {
            return undefined;
        }
        let current = true;
        setMeetsPolicy(false);
        (async () => {
            const result = await dispatch(getTeamAccessControlPolicy(team.id)) as ActionResult<TeamPolicyResponse>;
            if (result.error) {
                return;
            }
            const policy = result.data?.policy;
            const parents = result.data?.parent_policies ?? [];
            if ((policy?.imports?.length ?? 0) !== parents.length) {
                return;
            }
            const expression = combineMembershipExpressions([
                getMembershipRule(policy?.rules)?.expression,
                ...parents.map((parent) => getMembershipRule(parent.rules)?.expression),
            ]);
            if (!expression) {
                if (current) {
                    setMeetsPolicy(true);
                }
                return;
            }
            const check = await dispatch(validateExpressionAgainstRequester(expression, undefined, team.id));
            if (current && check.data?.requester_matches) {
                setMeetsPolicy(true);
            }
        })();
        return () => {
            current = false;
        };

    // The rules prop changes when the page saves the membership rule.
    }, [dispatch, team.id, admitsAnyone, rules, shown]);

    return admitsAnyone || meetsPolicy;
}

type Props = {
    team: Team;

    // The team's stored policy rules, as the page loaded them.
    rules: AccessControlPolicyRule[];
};

export default function TeamPermissionPolicies({team, rules}: Props) {
    const intl = useIntl();
    const dispatch = useDispatch();
    const enabled = useSelector(isTeamPermissionPoliciesEnabled);

    // Team Settings shows the Permission Policies tab only while this is on.
    const membershipEnabled = useSelector(isTeamMembershipAccessControlEnabled);

    // Opening the team adds a system admin who isn't a member, as it does anywhere in
    // the product; one the team wouldn't admit gets an error page, so they see nothing.
    const canOpenTeam = useCanOpenTeam(team, rules, enabled && membershipEnabled);

    const openTeamSettings = useCallback((policyName?: string) => {
        getHistory().push(`/${team.name}`);
        dispatch(openModal({
            modalId: ModalIdentifiers.TEAM_SETTINGS,
            dialogType: TeamSettingsModal,
            dialogProps: {
                isOpen: true,
                initialTab: 'permission_policies',
                initialPermissionPolicy: policyName,
                forTeamId: team.id,
            },
        }));
    }, [dispatch, team.id, team.name]);

    // The page's placeholder team (no id) stands in until the team loads.
    if (!enabled || !membershipEnabled || !team.id || !canOpenTeam) {
        return null;
    }

    const permissionRules = getPermissionRules(rules);

    return (
        <AdminPanel
            id='team_permission_policies'
            title={messages.title}
            subtitle={messages.subtitle}
            subtitleValues={{teamName: team.display_name}}
            button={
                <Button
                    emphasis='primary'
                    onClick={() => openTeamSettings()}
                >
                    <FormattedMessage {...messages.openTeamSettings}/>
                </Button>
            }
        >
            <div className='team-policy-list'>
                <div className='team-policy-list__header'>
                    <span className='team-policy-list__col-name'>
                        <FormattedMessage
                            id='admin.permission_policies.name'
                            defaultMessage='Name'
                        />
                    </span>
                    <span className='team-policy-list__col-name'>
                        <FormattedMessage
                            id='admin.permission_policies.role'
                            defaultMessage='Role'
                        />
                    </span>
                    <span className='team-policy-list__col-name'>
                        <FormattedMessage
                            id='admin.permission_policies.policy_actions'
                            defaultMessage='Permissions'
                        />
                    </span>
                    <span className='team-policy-list__col-actions team-policy-list__col-edit'/>
                </div>
                {permissionRules.length === 0 ? (
                    <div className='team-policy-list__row'>
                        <FormattedMessage {...messages.empty}/>
                    </div>
                ) : permissionRules.map((rule) => (
                    <div
                        key={rule.name}
                        className='team-policy-list__row'
                    >
                        <span className='team-policy-list__col-name team-policy-list__policy-name'>
                            {rule.name}
                        </span>
                        <span className='team-policy-list__col-name'>
                            {getRoleLabel(rule, TEAM_ROLES, intl.formatMessage)}
                        </span>
                        <span className='team-policy-list__col-name'>
                            {getActionsLabel({actions: rule.actions || []})}
                        </span>
                        <span className='team-policy-list__col-actions team-policy-list__col-edit'>
                            <button
                                type='button'
                                className='team-policy-list__action-btn'
                                aria-label={intl.formatMessage(messages.editPolicy, {policyName: rule.name})}
                                onClick={() => openTeamSettings(rule.name)}
                            >
                                <i className='icon icon-pencil-outline'/>
                            </button>
                        </span>
                    </div>
                ))}
            </div>
        </AdminPanel>
    );
}
