// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useMemo, type JSX} from 'react';
import {FormattedMessage, defineMessages} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import type {AccessControlPolicy} from '@mattermost/types/access_control';

import type {ActionResult} from 'mattermost-redux/types/actions';

import PermissionPolicyTable, {type PermissionPolicyListItem} from 'components/permission_policy_list/permission_policy_list';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {getHistory} from 'utils/browser_history';

import {AVAILABLE_ROLES} from './roles';

import '../access_control/policies.scss';

const panelMessages = defineMessages({
    title: {
        id: 'admin.permission_policies.title',
        defaultMessage: 'Permission Policies',
    },
    description: {
        id: 'admin.permission_policies.description',
        defaultMessage: 'Create policies to control what users can do, based on their attributes.',
    },
    addPolicy: {
        id: 'admin.permission_policies.add_policy',
        defaultMessage: 'Add policy',
    },
});

type Props = {
    actions: {
        searchPolicies: (term: string, after: string, limit: number) => Promise<ActionResult>;
        deletePolicy: (id: string) => Promise<ActionResult>;
    };
};

const PAGE_SIZE = 10;

function toListItem(policy: AccessControlPolicy): PermissionPolicyListItem {
    return {
        id: policy.id,
        name: policy.name,
        role: policy.roles?.[0],
        actions: policy.rules?.flatMap((r) => r.actions || []) || [],
    };
}

export default function PermissionPolicyList(props: Props): JSX.Element {
    const [policies, setPolicies] = useState<AccessControlPolicy[]>([]);
    const [page, setPage] = useState(0);
    const [after, setAfter] = useState('');
    const [loading, setLoading] = useState(false);
    const [search, setSearch] = useState('');
    const [searchErrored, setSearchErrored] = useState(false);
    const [cursorHistory, setCursorHistory] = useState<string[]>([]);
    const [total, setTotal] = useState(0);

    const history = useMemo(() => getHistory(), []);

    useEffect(() => {
        fetchPolicies();
    }, []);

    const fetchPolicies = async (term = '', afterParam = '', resetPage = false) => {
        setLoading(true);

        try {
            const action = await props.actions.searchPolicies(term, afterParam, PAGE_SIZE + 1);
            if (!action?.data) {
                setLoading(false);
                setSearchErrored(true);
                return;
            }
            const data = action.data.policies || [];
            const newTotal = action.data.total || 0;

            const hasNextPage = data.length > PAGE_SIZE;
            const newPolicies = hasNextPage ? data.slice(0, PAGE_SIZE) : data;
            const lastPolicyId = newPolicies.length > 0 ? newPolicies[newPolicies.length - 1].id : '';

            if (resetPage) {
                setPolicies(newPolicies);
                setLoading(false);
                setAfter(lastPolicyId);
                setTotal(newTotal);
                setPage(0);
                setCursorHistory([]);
            } else {
                setPolicies(newPolicies);
                setLoading(false);
                setAfter(lastPolicyId);
                setTotal(newTotal);
            }
        } catch {
            setLoading(false);
            setSearchErrored(true);
        }
    };

    const onSearch = async (term: string) => {
        if (term.length === 0) {
            setPage(0);
            setAfter('');
            setCursorHistory([]);
            setLoading(false);
            setSearchErrored(false);
            setSearch('');
            fetchPolicies();
            return;
        }

        setLoading(true);
        setSearch(term);
        await fetchPolicies(term, '', true);
    };

    const nextPage = async () => {
        const newCursorHistory = [...cursorHistory, after];

        setLoading(true);
        setPage(page + 1);
        setCursorHistory(newCursorHistory);

        await fetchPolicies(search, after);
    };

    const previousPage = async () => {
        if (cursorHistory.length === 0) {
            return;
        }

        const newCursorHistory = [...cursorHistory];
        newCursorHistory.pop();

        const previousCursor = newCursorHistory.length > 0 ? newCursorHistory[newCursorHistory.length - 1] : '';

        setLoading(true);
        setPage(page - 1);
        setCursorHistory(newCursorHistory);

        await fetchPolicies(search, previousCursor);
    };

    const handleDelete = async (policyId: string) => {
        await props.actions.deletePolicy(policyId);
        setPage(0);
        setCursorHistory([]);
        fetchPolicies(search, '', true);
    };

    const editPolicy = (policyId: string) => {
        history.push(`/admin_console/system_attributes/permission_policies/edit_policy/${policyId}`);
    };

    const getPaginationProps = () => {
        const startCount = (page * PAGE_SIZE) + 1;
        const endCount = (startCount + policies.length) - 1;

        return {
            startCount,
            endCount,
            total,
        };
    };

    const {startCount, endCount} = getPaginationProps();

    return (
        <AdminPanel
            id='permission_policies'
            className='PolicyTable'
            title={panelMessages.title}
            subtitle={panelMessages.description}
            button={
                <Button
                    emphasis='primary'
                    onClick={() => {
                        history.push('/admin_console/system_attributes/permission_policies/edit_policy');
                    }}
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                >
                    <span>
                        <FormattedMessage {...panelMessages.addPolicy}/>
                    </span>
                </Button>
            }
        >
            <PermissionPolicyTable
                items={policies.map(toListItem)}
                roles={AVAILABLE_ROLES}
                loading={loading}
                term={search}
                onSearch={onSearch}
                searchErrored={searchErrored}
                startCount={startCount}
                endCount={endCount}
                total={total}
                nextPage={nextPage}
                previousPage={previousPage}
                onEdit={editPolicy}
                onDelete={handleDelete}
            />
        </AdminPanel>
    );
}
