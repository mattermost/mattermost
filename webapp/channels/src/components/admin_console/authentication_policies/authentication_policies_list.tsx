// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import type {IntlShape} from 'react-intl';
import {Link} from 'react-router-dom';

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
import type {AuthenticationPolicy, AuthenticationPolicyMode, SignInEvent} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import ConfirmModal from 'components/confirm_modal';

import './auth_console.scss';

import {errorText, mfaLabel} from './labels';
import {parseRoleRules} from './policy_expressions';

type Props = {
    licensed: boolean;
    disabled?: boolean;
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

const modeLabels = defineMessages({
    enforced: {id: 'admin.auth_policies.mode.enforced', defaultMessage: 'Enforced'},
    report_only: {id: 'admin.auth_policies.mode.report_only', defaultMessage: 'Report only'},
    off: {id: 'admin.auth_policies.mode.off', defaultMessage: 'Off'},
});

const modeTagTypes: Record<AuthenticationPolicyMode, TagType> = {
    enforced: 'success',
    report_only: 'info',
    off: 'default',
};

const summaries = defineMessages({
    namedAccounts: {id: 'admin.auth_policies.applies_to.named', defaultMessage: '{count, plural, one {# named account} other {# named accounts}}'},
    everyoneElse: {id: 'admin.auth_policies.applies_to.everyone_else', defaultMessage: 'Everyone else'},
    roleIs: {id: 'admin.auth_policies.applies_to.role_is', defaultMessage: 'Role is {role}'},
    roleIsNot: {id: 'admin.auth_policies.applies_to.role_is_not', defaultMessage: 'Role is not {role}'},
    mfaPage: {id: 'admin.auth_policies.mfa.mfa_page', defaultMessage: 'Set on the MFA page'},
    mfaNotRequired: {id: 'admin.auth_policies.mfa.not_required', defaultMessage: 'Not required'},
    emergencySession: {id: 'admin.auth_policies.session.emergency', defaultMessage: 'Fixed, 1 hour'},
    builtInSession: {id: 'admin.auth_policies.session.built_in', defaultMessage: 'Built in'},
});

function appliesTo(intl: IntlShape, policy: AuthenticationPolicy): string {
    if (policy.built_in === 'emergency_access') {
        return intl.formatMessage(summaries.namedAccounts, {count: policy.named_account_ids?.length ?? 0});
    }
    if (policy.built_in === 'default') {
        return intl.formatMessage(summaries.everyoneElse);
    }
    const roles = parseRoleRules(policy.who);
    if (!roles) {
        return policy.who;
    }
    return intl.formatList(roles.map((rule) => intl.formatMessage(rule.operator === 'is' ? summaries.roleIs : summaries.roleIsNot, {role: rule.value})));
}

function mfaSummary(intl: IntlShape, policy: AuthenticationPolicy): string {
    if (policy.built_in === 'default') {
        return intl.formatMessage(summaries.mfaPage);
    }
    if (policy.built_in === 'emergency_access') {
        return mfaLabel(intl, 'totp');
    }
    if (!policy.mfa_required) {
        return intl.formatMessage(summaries.mfaNotRequired);
    }
    return intl.formatList((policy.mfa_methods ?? []).map((method) => mfaLabel(intl, method)), {type: 'disjunction'});
}

function sessionSummary(intl: IntlShape, policy: AuthenticationPolicy, sessionPolicyNames: Record<string, string>): string {
    if (policy.built_in === 'emergency_access') {
        return intl.formatMessage(summaries.emergencySession);
    }
    if (policy.session_policy_id) {
        return sessionPolicyNames[policy.session_policy_id] || policy.session_policy_id;
    }
    return intl.formatMessage(summaries.builtInSession);
}

type ReportOnlyCounts = {
    evaluated: number;
    blocked: number;
    mfa: number;
};

const SEVEN_DAYS_MS = 7 * 24 * 60 * 60 * 1000;
const LOG_PAGE_SIZE = 200;
const MAX_LOG_PAGES = 25;

// Reads the log page by page up to a limit, and says whether it got to the end.
async function countReportOnlyResults(): Promise<{counts: Record<string, ReportOnlyCounts>; complete: boolean}> {
    const counts: Record<string, ReportOnlyCounts> = {};
    const add = (event: SignInEvent) => {
        for (const entry of event.report_only ?? []) {
            counts[entry.policy_id] ??= {evaluated: 0, blocked: 0, mfa: 0};
            counts[entry.policy_id].evaluated += event.count;
            if (entry.result === 'refused') {
                counts[entry.policy_id].blocked += event.count;
            } else if (entry.result === 'success' && (entry.reason === 'second_step' || entry.reason === 'setup')) {
                counts[entry.policy_id].mfa += event.count;
            }
        }
    };
    const until = Date.now();
    for (let page = 0; page < MAX_LOG_PAGES; page++) {
        // eslint-disable-next-line no-await-in-loop
        const events = await Client4.getSignInLog({since: until - SEVEN_DAYS_MS, until, page, per_page: LOG_PAGE_SIZE});
        events.forEach(add);
        if (events.length < LOG_PAGE_SIZE) {
            return {counts, complete: true};
        }
    }
    return {counts, complete: false};
}

export default function AuthenticationPoliciesList({licensed, disabled = false, banner, onEditPolicy, onCreatePolicy}: Props) {
    const intl = useIntl();
    const {formatMessage} = intl;
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [sessionPolicyNames, setSessionPolicyNames] = useState<Record<string, string>>({});
    const [reportOnlyStats, setReportOnlyStats] = useState<Awaited<ReturnType<typeof countReportOnlyResults>> | null>(null);
    const [deleting, setDeleting] = useState<AuthenticationPolicy | null>(null);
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
                countReportOnlyResults().then(setReportOnlyStats).catch(() => {
                    // The counts stay unknown if the log cannot be read.
                });
            }
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.load_failed', defaultMessage: 'The policies could not be loaded.'})));
        } finally {
            setLoading(false);
        }
    }, [formatMessage]);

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
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.reorder_failed', defaultMessage: 'The policies could not be reordered.'})));
        }
    };

    const handleTurnOff = async (policy: AuthenticationPolicy) => {
        try {
            await Client4.updateAuthenticationPolicy(policy.id, {...policy, mode: 'off'});
            await load();
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.turn_off_failed', defaultMessage: 'The policy could not be turned off.'})));
        }
    };

    const handleDelete = async (policy: AuthenticationPolicy) => {
        setDeleting(null);
        try {
            await Client4.deleteAuthenticationPolicy(policy.id);
            await load();
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.delete_failed', defaultMessage: 'The policy could not be deleted.'})));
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
                            disabled={disabled || !licensed}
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
                                {visiblePolicies.map((policy) => {
                                    const customIdx = customPolicies.findIndex((p) => p.id === policy.id);
                                    const isBuiltIn = Boolean(policy.built_in);
                                    return (
                                        <tr
                                            key={policy.id}
                                            data-testid={`auth-policy-row-${policy.id}`}
                                        >
                                            <td>{policies.indexOf(policy) + 1}</td>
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
                                            <td>{appliesTo(intl, policy)}</td>
                                            <td>{mfaSummary(intl, policy)}</td>
                                            <td>{sessionSummary(intl, policy, sessionPolicyNames)}</td>
                                            <td>
                                                <Tag
                                                    label={formatMessage(modeLabels[policy.mode])}
                                                    type={modeTagTypes[policy.mode]}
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
                                                        {!disabled && (policy.built_in === 'emergency_access' || (licensed && !isBuiltIn)) ? (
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
                                                    {!isBuiltIn && licensed && !disabled && (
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
                                                    {!isBuiltIn && !disabled && policy.mode !== 'off' && (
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
                                                    {!isBuiltIn && !disabled && (
                                                        <Button
                                                            emphasis='tertiary'
                                                            size='x-small'
                                                            destructive={true}
                                                            onClick={() => setDeleting(policy)}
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
                            <Link to='/admin_console/authentication/sign_in_log'>
                                <FormattedMessage
                                    id='admin.auth_policies.report_only.view_log'
                                    defaultMessage='View sign-in log'
                                />
                            </Link>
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
                                    const stats = reportOnlyStats && (reportOnlyStats.counts[rp.id] ?? {evaluated: 0, blocked: 0, mfa: 0});
                                    return (
                                        <tr key={rp.id}>
                                            <td className='AuthConsoleGrid__strong'>{rp.name}</td>
                                            <td>{stats ? intl.formatNumber(stats.evaluated) : '-'}</td>
                                            <td>{stats ? intl.formatNumber(stats.blocked) : '-'}</td>
                                            <td>{stats ? intl.formatNumber(stats.mfa) : '-'}</td>
                                        </tr>
                                    );
                                })}
                            </tbody>
                        </table>
                    )}
                    {reportOnlyPolicies.length > 0 && reportOnlyStats && !reportOnlyStats.complete && (
                        <p className='AuthConsoleSetting__help'>
                            <FormattedMessage
                                id='admin.auth_policies.report_only.incomplete'
                                defaultMessage='Counted from the {count, number} most recent sign-in log rows. There are more.'
                                values={{count: MAX_LOG_PAGES * LOG_PAGE_SIZE}}
                            />
                        </p>
                    )}
                </AdminPanel>
            </div>
            <ConfirmModal
                show={Boolean(deleting)}
                destructive={true}
                title={
                    <FormattedMessage
                        id='admin.auth_policies.delete_confirm.title'
                        defaultMessage='Delete {name}?'
                        values={{name: deleting?.name}}
                    />
                }
                message={
                    <FormattedMessage
                        id='admin.auth_policies.delete_confirm.message'
                        defaultMessage='The people it applies to get the next policy that applies to them. This cannot be undone.'
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='admin.auth_policies.delete_confirm.confirm'
                        defaultMessage='Delete policy'
                    />
                }
                onConfirm={() => deleting && handleDelete(deleting)}
                onCancel={() => setDeleting(null)}
            />
        </div>
    );
}
