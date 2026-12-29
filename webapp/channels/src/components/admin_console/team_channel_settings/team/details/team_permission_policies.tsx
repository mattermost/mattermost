// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {Button} from '@mattermost/compass-ui/components/button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {AccessControlPolicyRule} from '@mattermost/types/access_control';
import {getPermissionRules} from '@mattermost/types/access_control';
import type {Team} from '@mattermost/types/teams';

import {isTeamPermissionPoliciesEnabled} from 'mattermost-redux/selectors/entities/general';
import {getMyTeamMember} from 'mattermost-redux/selectors/entities/teams';

import {openModal} from 'actions/views/modals';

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
        description: 'Button in the Permission Policies section of the System Console team page. Goes to the team and opens Team Settings on its Permission Policies tab.',
    },
    joinTeamTooltip: {
        id: 'admin.team_settings.team_detail.permission_policies.join_team_tooltip',
        defaultMessage: 'Join this team to manage its permission policies.',
        description: 'Tooltip on the disabled Open Team Settings button in the Permission Policies section of the System Console team page, shown to a system admin who is not a member of the team.',
    },
    empty: {
        id: 'admin.team_settings.team_detail.permission_policies.empty',
        defaultMessage: 'No permission policies found',
        description: 'Shown in the Permission Policies section of the System Console team page when the team has no permission policies.',
    },
});

type Props = {
    team: Team;

    // The team's stored policy rules, as the page loaded them.
    rules: AccessControlPolicyRule[];
};

export default function TeamPermissionPolicies({team, rules}: Props) {
    const intl = useIntl();
    const dispatch = useDispatch();
    const enabled = useSelector(isTeamPermissionPoliciesEnabled);

    // Opening the team joins a non-member, and a membership rule the admin fails sends
    // them to an error page instead, so the button needs a membership first.
    const isMember = useSelector((state: GlobalState) => Boolean(getMyTeamMember(state, team.id)?.team_id));

    const openTeamSettings = useCallback(() => {
        getHistory().push(`/${team.name}`);
        dispatch(openModal({
            modalId: ModalIdentifiers.TEAM_SETTINGS,
            dialogType: TeamSettingsModal,
            dialogProps: {isOpen: true, initialTab: 'permission_policies'},
        }));
    }, [dispatch, team.name]);

    if (!enabled) {
        return null;
    }

    const permissionRules = getPermissionRules(rules);

    const openButton = (
        <Button
            emphasis='primary'
            onClick={openTeamSettings}
            disabled={!isMember}
        >
            <FormattedMessage {...messages.openTeamSettings}/>
        </Button>
    );

    return (
        <AdminPanel
            id='team_permission_policies'
            title={messages.title}
            subtitle={messages.subtitle}
            subtitleValues={{teamName: team.display_name}}
            button={isMember ? openButton : (
                <WithTooltip title={messages.joinTeamTooltip}>
                    {openButton}
                </WithTooltip>
            )}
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
                    </div>
                ))}
            </div>
        </AdminPanel>
    );
}
