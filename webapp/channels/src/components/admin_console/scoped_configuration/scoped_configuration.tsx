// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState, useEffect, useMemo, type JSX} from 'react';
import {FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {DotsVerticalIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import type {AccessControlPolicy} from '@mattermost/types/access_control';

import type {ActionResult} from 'mattermost-redux/types/actions';

import type {Row, Column} from 'components/admin_console/data_grid/data_grid';
import DataGrid from 'components/admin_console/data_grid/data_grid';
import * as Menu from 'components/menu';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

import {getHistory} from 'utils/browser_history';

import {
    SCOPED_CONFIGURATION_EDIT_ROUTE,
    SCOPED_CONFIGURATION_ROLES,
    getSystemSettingDefinition,
    stringifySystemSettingValue,
} from './settings';

import '../access_control/policies.scss';

const panelMessages = defineMessages({
    title: {
        id: 'admin.scoped_configuration.title',
        defaultMessage: 'Scoped Configuration',
        description: 'Panel title for the Scoped Configuration list in the System Console',
    },
    description: {
        id: 'admin.scoped_configuration.description',
        defaultMessage: 'Create policies to override system configuration settings for matching user sessions based on attributes.',
        description: 'Subtitle explaining what Scoped Configuration policies do in the System Console',
    },
    addPolicy: {
        id: 'admin.scoped_configuration.add_policy',
        defaultMessage: 'Add policy',
        description: 'Button label to create a new scoped configuration policy',
    },
    noneValue: {
        id: 'admin.scoped_configuration.summary.none',
        defaultMessage: 'None',
        description: 'Fallback label shown in the Scoped Configuration table when a policy has no role or configuration summary',
    },
    boolTrue: {
        id: 'admin.true',
        defaultMessage: 'True',
    },
    boolFalse: {
        id: 'admin.false',
        defaultMessage: 'False',
    },
});

type Props = {
    actions: {
        searchPolicies: (term: string, after: string, limit: number) => Promise<ActionResult>;
        deletePolicy: (id: string) => Promise<ActionResult>;
    };
};

const PAGE_SIZE = 10;

const PolicyMenuTrigger = Menu.createMenuIconButtonTrigger({size: 'small'});

export default function ScopedConfigurationList(props: Props): JSX.Element {
    const [policies, setPolicies] = useState<AccessControlPolicy[]>([]);
    const [page, setPage] = useState(0);
    const [after, setAfter] = useState('');
    const [loading, setLoading] = useState(false);
    const [search, setSearch] = useState('');
    const [searchErrored, setSearchErrored] = useState(false);
    const [cursorHistory, setCursorHistory] = useState<string[]>([]);
    const [total, setTotal] = useState(0);
    const intl = useIntl();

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

            setPolicies(newPolicies);
            setLoading(false);
            setAfter(lastPolicyId);
            setTotal(newTotal);
            if (resetPage) {
                setPage(0);
                setCursorHistory([]);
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

    const policyMenuLabel = intl.formatMessage({
        id: 'admin.scoped_configuration.menu.aria_label',
        defaultMessage: 'Policy actions menu',
        description: 'Accessible label for the per-row actions menu button on Scoped Configuration policies',
    });

    const rows: Row[] = policies.map((policy: AccessControlPolicy) => {
        const roleValue = policy.roles?.[0];
        const roleDef = roleValue ? SCOPED_CONFIGURATION_ROLES.find((r) => r.value === roleValue) : undefined;
        let roleLabel = intl.formatMessage(panelMessages.noneValue);
        if (roleDef) {
            roleLabel = intl.formatMessage(roleDef.label);
        } else if (roleValue) {
            roleLabel = roleValue;
        }

        const summaries: string[] = [];
        const seenKeys = new Set<string>();
        for (const rule of policy.rules || []) {
            const values = rule.metadata?.values;
            for (const key of rule.actions || []) {
                if (seenKeys.has(key)) {
                    continue;
                }
                seenKeys.add(key);

                const def = getSystemSettingDefinition(key);
                const label = def ? intl.formatMessage(def.label) : key;
                const strValue = stringifySystemSettingValue(values?.[key]);
                if (strValue === undefined) {
                    summaries.push(label);
                    continue;
                }

                let formattedValue = strValue;
                if (def?.valueType === 'bool') {
                    formattedValue = strValue === 'true' ? intl.formatMessage(panelMessages.boolTrue) : intl.formatMessage(panelMessages.boolFalse);
                } else if (def?.valueType === 'select') {
                    const opt = def.options?.find((o) => o.value === strValue);
                    if (opt) {
                        formattedValue = intl.formatMessage(opt.label);
                    }
                }
                summaries.push(`${label}: ${formattedValue}`);
            }
        }
        const configurationLabel = summaries.length > 0 ? summaries.join(', ') : intl.formatMessage(panelMessages.noneValue);

        return {
            cells: {
                name: (
                    <div className='policy-name'>
                        {policy.name}
                    </div>
                ),
                role: (
                    <div className='policy-resources'>
                        {roleLabel}
                    </div>
                ),
                configuration: (
                    <div className='policy-resources'>
                        {configurationLabel}
                    </div>
                ),
                actions: (
                    <div className='policy-actions'>
                        <Menu.Container
                            menuButton={{
                                id: `policy-menu-${policy.id}`,
                                as: PolicyMenuTrigger,
                                'aria-label': policyMenuLabel,
                                children: <Icon glyph={<DotsVerticalIcon/>}/>,
                            }}
                            menuButtonTooltip={{
                                text: policyMenuLabel,
                            }}
                            menu={{
                                id: `policy-menu-dropdown-${policy.id}`,
                                'aria-label': policyMenuLabel,
                            }}
                        >
                            <Menu.Item
                                id={`policy-menu-edit-${policy.id}`}
                                onClick={() => {
                                    history.push(`${SCOPED_CONFIGURATION_EDIT_ROUTE}/${policy.id}`);
                                }}
                                leadingElement={<i className='icon icon-pencil-outline'/>}
                                labels={
                                    <FormattedMessage
                                        id='admin.scoped_configuration.edit'
                                        defaultMessage='Edit'
                                        description='Menu item label to edit a scoped configuration policy'
                                    />
                                }
                            />
                            <Menu.Item
                                id={`policy-menu-delete-${policy.id}`}
                                onClick={() => handleDelete(policy.id)}
                                leadingElement={<i className='icon icon-trash-can-outline'/>}
                                labels={
                                    <FormattedMessage
                                        id='admin.scoped_configuration.delete'
                                        defaultMessage='Delete'
                                        description='Menu item label to delete a scoped configuration policy'
                                    />
                                }
                                isDestructive={true}
                            />
                        </Menu.Container>
                    </div>
                ),
            },
            onClick: () => {
                history.push(`${SCOPED_CONFIGURATION_EDIT_ROUTE}/${policy.id}`);
            },
        };
    });

    const columns: Column[] = [
        {
            name: (
                <FormattedMessage
                    id='admin.scoped_configuration.name'
                    defaultMessage='Name'
                    description='Column header for policy name in the Scoped Configuration table'
                />
            ),
            field: 'name',
            width: 4,
        },
        {
            name: (
                <FormattedMessage
                    id='admin.scoped_configuration.role'
                    defaultMessage='Role'
                    description='Column header for target system role in the Scoped Configuration table'
                />
            ),
            field: 'role',
            width: 2,
        },
        {
            name: (
                <FormattedMessage
                    id='admin.scoped_configuration.configuration_column'
                    defaultMessage='Configuration'
                    description='Column header for overridden configuration settings and values in the Scoped Configuration table'
                />
            ),
            field: 'configuration',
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

    const startCount = (page * PAGE_SIZE) + 1;
    const endCount = (startCount + policies.length) - 1;

    let placeholderEmpty: JSX.Element = (
        <FormattedMessage
            id='admin.scoped_configuration.no_policies_found'
            defaultMessage='No scoped configuration policies found'
            description='Empty state message when no scoped configuration policies match or exist'
        />
    );

    if (searchErrored) {
        placeholderEmpty = (
            <FormattedMessage
                id='admin.scoped_configuration.search_errored'
                defaultMessage='Something went wrong. Try again'
                description='Error state message when searching scoped configuration policies fails'
            />
        );
    }

    const rowsContainerStyles = {
        minHeight: `${rows.length * 40}px`,
    };

    return (
        <AdminPanel
            id='scoped_configuration'
            className='PolicyTable'
            title={panelMessages.title}
            subtitle={panelMessages.description}
            button={
                <Button
                    emphasis='primary'
                    onClick={() => {
                        history.push(SCOPED_CONFIGURATION_EDIT_ROUTE);
                    }}
                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                >
                    <span>
                        <FormattedMessage {...panelMessages.addPolicy}/>
                    </span>
                </Button>
            }
        >
            <DataGrid
                columns={columns}
                rows={rows}
                loading={loading}
                startCount={startCount}
                endCount={endCount}
                total={total}
                onSearch={onSearch}
                term={search}
                placeholderEmpty={placeholderEmpty}
                rowsContainerStyles={rowsContainerStyles}
                nextPage={nextPage}
                previousPage={previousPage}
            />
        </AdminPanel>
    );
}
