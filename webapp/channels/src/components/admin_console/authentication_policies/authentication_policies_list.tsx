// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {ChevronDownIcon, ChevronUpIcon, PlusIcon} from '@mattermost/compass-icons/components';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {SearchInput} from '@mattermost/compass-ui/components/search-input';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagType} from '@mattermost/compass-ui/components/tag';
import type {AuthenticationPolicy, AuthenticationPolicyMode} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import './auth_console.scss';

type Props = {
    licensed: boolean;
    banner?: React.ReactNode;
    onEditPolicy: (policy: AuthenticationPolicy) => void;
    onCreatePolicy: () => void;
};

export function orderPoliciesForDisplay(policies: AuthenticationPolicy[]): AuthenticationPolicy[] {
    const emergency = policies.filter((p) => p.built_in === 'emergency_access');
    const custom = policies.
        filter((p) => !p.built_in).
        sort((a, b) => a.position - b.position);
    const defaults = policies.filter((p) => p.built_in === 'default');
    return [...emergency, ...custom, ...defaults];
}

function modeTagProps(mode: AuthenticationPolicyMode): {label: string; type: TagType} {
    if (mode === 'enforced') {
        return {label: 'Enforced', type: 'success'};
    }
    if (mode === 'report_only') {
        return {label: 'Report only', type: 'info'};
    }
    return {label: 'Off', type: 'default'};
}

function formatAppliesTo(policy: AuthenticationPolicy): string {
    if (policy.built_in === 'emergency_access') {
        const count = policy.named_account_ids?.length ?? 0;
        return count > 0 ? `Named accounts (${count})` : 'Named accounts';
    }
    if (policy.built_in === 'default') {
        return 'Everyone else';
    }
    if (policy.roles?.length) {
        return `Role is ${policy.roles.join(', ')}`;
    }
    if (policy.attribute_expression) {
        return policy.attribute_expression;
    }
    return '-';
}

function formatMfaSummary(policy: AuthenticationPolicy): string {
    if (policy.built_in === 'emergency_access') {
        return 'Authenticator app';
    }
    if (policy.built_in === 'default') {
        return 'Set on the MFA page';
    }
    if (!policy.mfa_required) {
        return 'Optional';
    }
    if (policy.mfa_methods?.length === 1 && policy.mfa_methods[0] === 'totp') {
        return 'Authenticator app';
    }
    return 'Required';
}

function formatSessionSummary(policy: AuthenticationPolicy): string {
    if (policy.built_in === 'emergency_access') {
        return 'Fixed, 1 hour';
    }
    if (policy.session_policy_id) {
        return policy.session_policy_id;
    }
    return 'Built in';
}

export default function AuthenticationPoliciesList({licensed, banner, onEditPolicy, onCreatePolicy}: Props) {
    const {formatMessage} = useIntl();
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [search, setSearch] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setLoading(true);
        setError(null);
        try {
            const list = await Client4.getAuthenticationPolicies();
            setPolicies(orderPoliciesForDisplay(list));
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to load authentication policies');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    const customPolicies = policies.filter((p) => !p.built_in);
    const reportOnlyPolicies = policies.filter((p) => p.mode === 'report_only');
    const query = search.trim().toLowerCase();
    const visiblePolicies = query ? policies.filter((p) => p.name.toLowerCase().includes(query)) : policies;

    const moveCustom = async (index: number, delta: number) => {
        const nextIndex = index + delta;
        if (nextIndex < 0 || nextIndex >= customPolicies.length) {
            return;
        }
        const reordered = [...customPolicies];
        const [moved] = reordered.splice(index, 1);
        reordered.splice(nextIndex, 0, moved);
        try {
            const updated = await Client4.reorderAuthenticationPolicies(reordered.map((p) => p.id));
            setPolicies(orderPoliciesForDisplay(updated));
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to reorder policies');
        }
    };

    const handleTurnOff = async (policy: AuthenticationPolicy) => {
        try {
            await Client4.updateAuthenticationPolicy(policy.id, {...policy, mode: 'off'});
            await load();
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to turn off policy');
        }
    };

    const handleDelete = async (policy: AuthenticationPolicy) => {
        try {
            await Client4.deleteAuthenticationPolicy(policy.id);
            await load();
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to delete policy');
        }
    };

    return (
        <div className='AuthConsolePage AuthenticationPoliciesList'>
            <AdminConsoleHeader
                title={
                    <FormattedMessage
                        id='admin.auth_policies.title'
                        defaultMessage='Authentication Policies'
                    />
                }
                enterpriseBadge={true}
                enterpriseBadgeLabel={
                    <FormattedMessage
                        id='admin.auth_policies.enterprise_badge'
                        defaultMessage='Enterprise'
                    />
                }
            />

            <div className='AuthConsolePage__content'>
                {banner}

                {!licensed && (
                    <SectionNotice
                        role='status'
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.license_drop_title'
                                defaultMessage='Enterprise license required for custom policies'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.auth_policies.license_drop_option_a'
                                defaultMessage='Your current license does not include custom authentication policies. You can view, turn off, or delete existing custom policies, but adding or editing policies requires an Enterprise license.'
                            />
                        }
                    />
                )}

                {error && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.error_title'
                                defaultMessage='Error'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.panel.title'
                            defaultMessage='Policies'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.auth_policies.panel.subtitle'
                            defaultMessage='Checked from the top. The first policy that applies to a person decides how they sign in and which session policy applies. Emergency access is always first and applies only to the accounts named in it. Default is always last and allows every enabled provider.'
                        />
                    }
                    headerActions={
                        <Button
                            emphasis='primary'
                            size='small'
                            leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                            disabled={!licensed}
                            onClick={onCreatePolicy}
                        >
                            <FormattedMessage
                                id='admin.auth_policies.add'
                                defaultMessage='Add policy'
                            />
                        </Button>
                    }
                >
                    <div className='AuthConsoleToolbar--search'>
                        <SearchInput
                            aria-label={formatMessage({id: 'admin.auth_policies.search', defaultMessage: 'Search policies'})}
                            placeholder={formatMessage({id: 'admin.auth_policies.search', defaultMessage: 'Search policies'})}
                            size='small'
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            onClear={() => setSearch('')}
                        />
                    </div>

                    {loading ? (
                        <div className='AuthConsoleGrid__muted'>
                            <FormattedMessage
                                id='admin.auth_policies.loading'
                                defaultMessage='Loading...'
                            />
                        </div>
                    ) : (
                        <table className='AuthConsoleGrid'>
                            <thead>
                                <tr>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.order'
                                            defaultMessage='Order'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.name'
                                            defaultMessage='Name'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.applies_to'
                                            defaultMessage='Applies to'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.mfa'
                                            defaultMessage='MFA'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.session_policy'
                                            defaultMessage='Session policy'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.col.mode'
                                            defaultMessage='Mode'
                                        />
                                    </th>
                                    <td className='AuthConsoleGrid__actions'/>
                                </tr>
                            </thead>
                            <tbody>
                                {visiblePolicies.map((policy, idx) => {
                                    const customIdx = customPolicies.findIndex((p) => p.id === policy.id);
                                    const isBuiltIn = Boolean(policy.built_in);
                                    const modeTag = modeTagProps(policy.mode);
                                    return (
                                        <tr
                                            key={policy.id}
                                            data-testid={`auth-policy-row-${policy.id}`}
                                        >
                                            <td>{idx + 1}</td>
                                            <td>
                                                <span className='AuthConsoleGrid__nameCell'>
                                                    <span className='AuthConsoleGrid__strong'>{policy.name}</span>
                                                    {isBuiltIn && (
                                                        <Tag
                                                            label={
                                                                <FormattedMessage
                                                                    id='admin.auth_policies.built_in'
                                                                    defaultMessage='Built in'
                                                                />
                                                            }
                                                            type='default'
                                                            size='small'
                                                        />
                                                    )}
                                                </span>
                                            </td>
                                            <td>{formatAppliesTo(policy)}</td>
                                            <td>{formatMfaSummary(policy)}</td>
                                            <td>{formatSessionSummary(policy)}</td>
                                            <td>
                                                <Tag
                                                    label={modeTag.label}
                                                    type={modeTag.type}
                                                    size='small'
                                                />
                                            </td>
                                            <td className='AuthConsoleGrid__actions'>
                                                <span className='AuthConsoleActions'>
                                                    <Button
                                                        emphasis='tertiary'
                                                        size='x-small'
                                                        onClick={() => onEditPolicy(policy)}
                                                    >
                                                        {licensed || isBuiltIn ? (
                                                            <FormattedMessage
                                                                id='admin.auth_policies.edit'
                                                                defaultMessage='Edit'
                                                            />
                                                        ) : (
                                                            <FormattedMessage
                                                                id='admin.auth_policies.view'
                                                                defaultMessage='View'
                                                            />
                                                        )}
                                                    </Button>
                                                    {!isBuiltIn && licensed && (
                                                        <>
                                                            <IconButton
                                                                icon={<Icon glyph={<ChevronUpIcon/>}/>}
                                                                size='small'
                                                                aria-label={formatMessage(
                                                                    {id: 'admin.auth_policies.move_up', defaultMessage: 'Move {name} up'},
                                                                    {name: policy.name},
                                                                )}
                                                                disabled={customIdx <= 0}
                                                                onClick={() => moveCustom(customIdx, -1)}
                                                            />
                                                            <IconButton
                                                                icon={<Icon glyph={<ChevronDownIcon/>}/>}
                                                                size='small'
                                                                aria-label={formatMessage(
                                                                    {id: 'admin.auth_policies.move_down', defaultMessage: 'Move {name} down'},
                                                                    {name: policy.name},
                                                                )}
                                                                disabled={customIdx < 0 || customIdx >= customPolicies.length - 1}
                                                                onClick={() => moveCustom(customIdx, 1)}
                                                            />
                                                        </>
                                                    )}
                                                    {!isBuiltIn && policy.mode !== 'off' && (
                                                        <Button
                                                            emphasis='tertiary'
                                                            size='x-small'
                                                            onClick={() => handleTurnOff(policy)}
                                                        >
                                                            <FormattedMessage
                                                                id='admin.auth_policies.turn_off'
                                                                defaultMessage='Turn off'
                                                            />
                                                        </Button>
                                                    )}
                                                    {!isBuiltIn && (
                                                        <Button
                                                            emphasis='tertiary'
                                                            size='x-small'
                                                            destructive={true}
                                                            onClick={() => handleDelete(policy)}
                                                        >
                                                            <FormattedMessage
                                                                id='admin.auth_policies.delete'
                                                                defaultMessage='Delete'
                                                            />
                                                        </Button>
                                                    )}
                                                </span>
                                            </td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    )}
                </AdminPanel>

                {reportOnlyPolicies.length > 0 && (
                    <div
                        role='region'
                        aria-label='Report-only summary'
                    >
                        <AdminPanel
                            title={
                                <FormattedMessage
                                    id='admin.auth_policies.report_only.title'
                                    defaultMessage='Report-only results'
                                />
                            }
                            subtitle={
                                <FormattedMessage
                                    id='admin.auth_policies.report_only_summary'
                                    defaultMessage='{count, plural, one {# policy is} other {# policies are}} currently in report-only mode. Report-only policies record outcomes in the Sign-in Log without refusing sign-ins.'
                                    values={{count: reportOnlyPolicies.length}}
                                />
                            }
                        >
                            <table className='AuthConsoleGrid'>
                                <thead>
                                    <tr>
                                        <th scope='col'>
                                            <FormattedMessage
                                                id='admin.auth_policies.report_only.col_policy'
                                                defaultMessage='Policy'
                                            />
                                        </th>
                                        <th scope='col'>
                                            <FormattedMessage
                                                id='admin.auth_policies.col.applies_to'
                                                defaultMessage='Applies to'
                                            />
                                        </th>
                                        <th scope='col'>
                                            <FormattedMessage
                                                id='admin.auth_policies.col.mode'
                                                defaultMessage='Mode'
                                            />
                                        </th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {reportOnlyPolicies.map((rp) => (
                                        <tr key={rp.id}>
                                            <td className='AuthConsoleGrid__strong'>{rp.name}</td>
                                            <td>{formatAppliesTo(rp)}</td>
                                            <td>
                                                <Tag
                                                    label='Report only'
                                                    type='info'
                                                    size='small'
                                                />
                                            </td>
                                        </tr>
                                    ))}
                                </tbody>
                            </table>
                        </AdminPanel>
                    </div>
                )}
            </div>
        </div>
    );
}
