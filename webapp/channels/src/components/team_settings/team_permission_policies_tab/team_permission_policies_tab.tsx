// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useState} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';
import {useDispatch} from 'react-redux';

import type {AccessControlPolicy} from '@mattermost/types/access_control';
import {getPermissionRules} from '@mattermost/types/access_control';
import type {Team} from '@mattermost/types/teams';

import {getTeamAccessControlPolicy} from 'mattermost-redux/actions/access_control';

import {TEAM_ROLES} from 'components/admin_console/permission_policies/roles';
import PermissionPolicyList, {type PermissionPolicyListItem} from 'components/permission_policy_list/permission_policy_list';

import './team_permission_policies_tab.scss';

export const PAGE_SIZE = 10;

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
});

type TeamPolicyResponse = {policy: AccessControlPolicy | null};

type Props = {
    team: Team;
};

// Lists the team's permission rules: the named v0.4 rules on the team's own
// policy row. The membership rule on the same row belongs to the Team
// Membership tab and never shows here.
export default function TeamPermissionPoliciesTab({team}: Props) {
    const dispatch = useDispatch();

    const [policy, setPolicy] = useState<AccessControlPolicy | null>(null);
    const [loading, setLoading] = useState(true);
    const [loadFailed, setLoadFailed] = useState(false);
    const [term, setTerm] = useState('');
    const [page, setPage] = useState(0);

    useEffect(() => {
        let cancelled = false;
        setLoading(true);
        setLoadFailed(false);
        dispatch(getTeamAccessControlPolicy(team.id)).then((result: {data?: TeamPolicyResponse; error?: unknown}) => {
            if (cancelled) {
                return;
            }
            if (result.error) {
                setLoadFailed(true);
            } else {
                setPolicy(result.data?.policy ?? null);
            }
            setLoading(false);
        });
        return () => {
            cancelled = true;
        };
    }, [team.id, dispatch]);

    const filtered: PermissionPolicyListItem[] = useMemo(() => {
        const q = term.trim().toLowerCase();
        return getPermissionRules(policy?.rules).
            filter((rule) => !q || (rule.name || '').toLowerCase().includes(q)).
            map((rule) => ({
                id: rule.name || '',
                name: rule.name || '',
                role: rule.role,
                actions: rule.actions || [],
            }));
    }, [policy, term]);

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

    const noop = useCallback(() => {}, []);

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
            </div>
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
                    onEdit={noop}
                    onDelete={noop}
                />
            </div>
        </div>
    );
}
