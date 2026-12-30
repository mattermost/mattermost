// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {type JSX} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import type {IntlShape} from 'react-intl';

import {DotsVerticalIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';

import type {Row, Column} from 'components/admin_console/data_grid/data_grid';
import DataGrid from 'components/admin_console/data_grid/data_grid';
import type {RoleDefinition} from 'components/admin_console/permission_policies/roles';
import * as Menu from 'components/menu';

import 'components/admin_console/access_control/policies.scss';

// One row of the table: a stored permission policy at system scope, a team
// permission rule at team scope.
export type PermissionPolicyListItem = {
    id: string;
    name: string;
    role?: string;
    actions: string[];
};

type Props = {
    items: PermissionPolicyListItem[];
    roles: RoleDefinition[];
    loading: boolean;
    term: string;
    onSearch: (term: string) => void;
    searchErrored: boolean;
    startCount: number;
    endCount: number;
    total: number;
    nextPage: () => void;
    previousPage: () => void;
    onEdit: (id: string) => void;
    onDelete: (id: string) => void;
};

const PolicyMenuTrigger = Menu.createMenuIconButtonTrigger({size: 'small'});

const ACTION_LABELS: Record<string, string> = {
    download_file_attachment: 'Download Files',
    upload_file_attachment: 'Upload Files',
    channel_read_access: 'Channel Read Access',
    channel_write_access: 'Channel Write Access',
    channel_management_access: 'Manage Channel',
    create_burn_on_read_post: 'Create Burn on Read Message',
};

export function getActionsLabel(item: Pick<PermissionPolicyListItem, 'actions'>): string {
    const unique = [...new Set(item.actions)];
    return unique.map((a) => ACTION_LABELS[a] || a).join(', ') || 'None';
}

export function getRoleLabel(item: Pick<PermissionPolicyListItem, 'role'>, roles: RoleDefinition[], formatMessage: IntlShape['formatMessage']): string {
    if (!item.role) {
        return 'None';
    }
    const role = roles.find((r) => r.value === item.role);
    return role ? formatMessage(role.label) : item.role;
}

export default function PermissionPolicyList({
    items,
    roles,
    loading,
    term,
    onSearch,
    searchErrored,
    startCount,
    endCount,
    total,
    nextPage,
    previousPage,
    onEdit,
    onDelete,
}: Props): JSX.Element {
    const intl = useIntl();

    const getRows = (): Row[] => {
        const policyMenuLabel = intl.formatMessage({
            id: 'admin.permission_policies.menu.aria_label',
            defaultMessage: 'Policy actions menu',
        });

        return items.map((item) => {
            return {
                cells: {
                    name: (
                        <div className='policy-name'>
                            {item.name}
                        </div>
                    ),
                    role: (
                        <div className='policy-resources'>
                            {getRoleLabel(item, roles, intl.formatMessage)}
                        </div>
                    ),
                    policyActions: (
                        <div className='policy-resources'>
                            {getActionsLabel(item)}
                        </div>
                    ),
                    actions: (
                        <div className='policy-actions'>
                            <Menu.Container
                                menuButton={{
                                    id: `policy-menu-${item.id}`,
                                    as: PolicyMenuTrigger,
                                    'aria-label': policyMenuLabel,
                                    children: <Icon glyph={<DotsVerticalIcon/>}/>,
                                }}
                                menuButtonTooltip={{
                                    text: policyMenuLabel,
                                }}
                                menu={{
                                    id: `policy-menu-dropdown-${item.id}`,
                                    'aria-label': policyMenuLabel,
                                }}
                            >
                                <Menu.Item
                                    id={`policy-menu-edit-${item.id}`}
                                    onClick={() => onEdit(item.id)}
                                    leadingElement={<i className='icon icon-pencil-outline'/>}
                                    labels={
                                        <FormattedMessage
                                            id='admin.permission_policies.edit'
                                            defaultMessage='Edit'
                                        />
                                    }
                                />
                                <Menu.Item
                                    id={`policy-menu-delete-${item.id}`}
                                    onClick={() => onDelete(item.id)}
                                    leadingElement={<i className='icon icon-trash-can-outline'/>}
                                    labels={
                                        <FormattedMessage
                                            id='admin.permission_policies.delete'
                                            defaultMessage='Delete'
                                        />
                                    }
                                    isDestructive={true}
                                />
                            </Menu.Container>
                        </div>
                    ),
                },
                onClick: () => onEdit(item.id),
            };
        });
    };

    const columns: Column[] = [
        {
            name: (
                <FormattedMessage
                    id='admin.permission_policies.name'
                    defaultMessage='Name'
                />
            ),
            field: 'name',
            width: 4,
        },
        {
            name: (
                <FormattedMessage
                    id='admin.permission_policies.role'
                    defaultMessage='Role'
                />
            ),
            field: 'role',
            width: 2,
        },
        {
            name: (
                <FormattedMessage
                    id='admin.permission_policies.policy_actions'
                    defaultMessage='Permissions'
                />
            ),
            field: 'policyActions',
            width: 3,
        },
        {
            name: (
                <span/>
            ),
            field: 'actions',
            className: 'actions-column',
            width: 1,
        },
    ];

    const rows: Row[] = getRows();

    let placeholderEmpty: JSX.Element = (
        <FormattedMessage
            id='admin.permission_policies.no_policies_found'
            defaultMessage='No permission policies found'
        />
    );

    if (searchErrored) {
        placeholderEmpty = (
            <FormattedMessage
                id='admin.permission_policies.search_errored'
                defaultMessage='Something went wrong. Try again'
            />
        );
    }

    const rowsContainerStyles = {
        minHeight: `${rows.length * 40}px`,
    };

    return (
        <DataGrid
            columns={columns}
            rows={rows}
            loading={loading}
            startCount={startCount}
            endCount={endCount}
            total={total}
            onSearch={onSearch}
            term={term}
            placeholderEmpty={placeholderEmpty}
            rowsContainerStyles={rowsContainerStyles}
            nextPage={nextPage}
            previousPage={previousPage}
        />
    );
}
