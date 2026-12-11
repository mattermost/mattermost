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
    if (policy.who) {
        return policy.who;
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

function formatSessionSummary(policy: AuthenticationPolicy, sessionPolicyNames: Record<string, string>): string {
    if (policy.built_in === 'emergency_access') {
        return 'Fixed, 1 hour';
    }
    if (policy.session_policy_id) {
        return sessionPolicyNames[policy.session_policy_id] || policy.session_policy_id;
    }
    return 'Built in';
}

type ReportOnlyCounts = {
    evaluated: number;
    blocked: number;
    mfa: number;
};

const SEVEN_DAYS_MS = 7 * 24 * 60 * 60 * 1000;

export default function AuthenticationPoliciesList({licensed, banner, onEditPolicy, onCreatePolicy}: Props) {
    const {formatMessage} = useIntl();
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [sessionPolicyNames, setSessionPolicyNames] = useState<Record<string, string>>({});
    const [reportOnlyStats, setReportOnlyStats] = useState<Record<string, ReportOnlyCounts>>({});
    const [search, setSearch] = useState('');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setLoading(true);
        setError(null);
        try {
            const list = await Client4.getAuthenticationPolicies();
            const ordered = orderPoliciesForDisplay(list);
            setPolicies(ordered);

            Client4.getSessionPolicies().then((sessionList) => {
                const map: Record<string, string> = {};
                for (const sp of sessionList) {
                    map[sp.id] = sp.name;
                }
                setSessionPolicyNames(map);
            }).catch(() => {
                // Keep IDs if session policy lookup fails.
            });

            if (ordered.some((p) => p.mode === 'report_only')) {
                Client4.getSignInLog({since: Date.now() - SEVEN_DAYS_MS}).then((events) => {
                    const counts: Record<string, ReportOnlyCounts> = {};
                    for (const ev of events) {
                        for (const entry of ev.report_only ?? []) {
                            if (!counts[entry.policy_id]) {
                                counts[entry.policy_id] = {evaluated: 0, blocked: 0, mfa: 0};
                            }
                            counts[entry.policy_id].evaluated += 1;
                            if (entry.result === 'refused') {
                                counts[entry.policy_id].blocked += 1;
                            } else if (entry.result === 'require_mfa') {
                                counts[entry.policy_id].mfa += 1;
                            }
                        }
                    }
                    setReportOnlyStats(counts);
                }).catch(() => {
                    // Keep zero counts if sign-in log lookup fails.
                });
            }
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
                                            <td>{formatSessionSummary(policy, sessionPolicyNames)}</td>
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
                        subtitle={reportOnlyPolicies.length > 0 ? (
                            <FormattedMessage
                                id='admin.auth_policies.report_only_summary'
                                defaultMessage='{count, plural, one {# policy is} other {# policies are}} currently in report-only mode. What report-only policies would have done in the last 7 days. Nothing was blocked.'
                                values={{count: reportOnlyPolicies.length}}
                            />
                        ) : (
                            <FormattedMessage
                                id='admin.auth_policies.report_only_empty_subtitle'
                                defaultMessage='What report-only policies would have done in the last 7 days. Nothing was blocked.'
                            />
                        )}
                        headerActions={
                            <Button
                                asChild={true}
                                emphasis='tertiary'
                                size='small'
                            >
                                <a href='/admin_console/authentication/sign_in_log'>
                                    <FormattedMessage
                                        id='admin.auth_policies.report_only.view_log'
                                        defaultMessage='View sign-in log'
                                    />
                                </a>
                            </Button>
                        }
                    >
                        {reportOnlyPolicies.length === 0 ? (
                            <p className='AuthConsoleEmptyText'>
                                <FormattedMessage
                                    id='admin.auth_policies.report_only.empty'
                                    defaultMessage='No policies are currently in report-only mode.'
                                />
                            </p>
                        ) : (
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
                                                id='admin.auth_policies.report_only.col_evaluated'
                                                defaultMessage='Sign-ins evaluated'
                                            />
                                        </th>
                                        <th scope='col'>
                                            <FormattedMessage
                                                id='admin.auth_policies.report_only.col_blocked'
                                                defaultMessage='Would be blocked'
                                            />
                                        </th>
                                        <th scope='col'>
                                            <FormattedMessage
                                                id='admin.auth_policies.report_only.col_mfa'
                                                defaultMessage='Would be asked for MFA'
                                            />
                                        </th>
                                    </tr>
                                </thead>
                                <tbody>
                                    {reportOnlyPolicies.map((rp) => {
                                        const stats = reportOnlyStats[rp.id] ?? {evaluated: 0, blocked: 0, mfa: 0};
                                        return (
                                            <tr key={rp.id}>
                                                <td className='AuthConsoleGrid__strong'>{rp.name}</td>
                                                <td>{stats.evaluated.toLocaleString()}</td>
                                                <td>{stats.blocked.toLocaleString()}</td>
                                                <td>{stats.mfa.toLocaleString()}</td>
                                            </tr>
                                        );
                                    })}
                                </tbody>
                            </table>
                        )}
                    </AdminPanel>
                </div>
            </div>
        </div>
    );
}
