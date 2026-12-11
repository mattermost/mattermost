// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagType} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {AuthenticationPolicy, SignInEvent, SignInEventFilter} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import '../authentication_policies/auth_console.scss';

const PROVIDER_LABELS: Record<string, string> = {
    email: 'Username and password',
    ldap: 'AD/LDAP',
    saml: 'SAML 2.0',
    openid: 'OpenID Connect',
    gitlab: 'GitLab',
    google: 'Google',
    office365: 'Office 365',
    magic_link: 'Guest magic link',
};

const MFA_LABELS: Record<string, string> = {
    totp: 'Authenticator app',
    provider: 'At the provider',
    none: 'None',
};

const CLIENT_LABELS: Record<string, string> = {
    web: 'Web browser',
    desktop: 'Desktop app',
    mobile: 'Mobile app',
};

function resultTagType(result: string): TagType {
    if (result === 'success') {
        return 'success';
    }
    if (result === 'refused') {
        return 'danger';
    }
    return 'info';
}

function formatResultLabel(result: string): string {
    if (result === 'success') {
        return 'Signed in';
    }
    if (result === 'refused') {
        return 'Refused';
    }
    if (result === 'setup_link_created') {
        return 'Setup link created';
    }
    return result;
}

function formatProviderLabel(providerId?: string): string {
    if (!providerId) {
        return '-';
    }
    return PROVIDER_LABELS[providerId] ?? providerId;
}

function formatMfaLabel(mfaMethod?: string): string {
    if (!mfaMethod || mfaMethod === 'none') {
        return 'None';
    }
    return MFA_LABELS[mfaMethod] ?? mfaMethod;
}

function formatClientLabel(clientType?: string): string {
    if (!clientType) {
        return '-';
    }
    return CLIENT_LABELS[clientType] ?? clientType;
}

function formatEventTime(ts: number): string {
    if (!ts) {
        return '-';
    }
    const date = new Date(ts);
    const now = new Date();
    const sameDay =
        date.getFullYear() === now.getFullYear() &&
        date.getMonth() === now.getMonth() &&
        date.getDate() === now.getDate();
    const timePart = date.toLocaleTimeString([], {hour: '2-digit', minute: '2-digit'});
    if (sameDay) {
        return `Today, ${timePart}`;
    }
    const datePart = date.toLocaleDateString([], {month: 'short', day: 'numeric'});
    return `${datePart}, ${timePart}`;
}

export default function SignInLogPage() {
    const {formatMessage} = useIntl();
    const [events, setEvents] = useState<SignInEvent[]>([]);
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [userNames, setUserNames] = useState<Record<string, string>>({});
    const [policyNames, setPolicyNames] = useState<Record<string, string>>({});
    const [resultFilter, setResultFilter] = useState('all');
    const [providerFilter, setProviderFilter] = useState('');
    const [policyFilter, setPolicyFilter] = useState('all');
    const [error, setError] = useState<string | null>(null);

    const buildFilter = useCallback((): SignInEventFilter => ({
        result: resultFilter === 'all' ? undefined : resultFilter,
        provider_id: providerFilter || undefined,
        policy_id: policyFilter === 'all' ? undefined : policyFilter,
    }), [resultFilter, providerFilter, policyFilter]);

    useEffect(() => {
        Client4.getAuthenticationPolicies().then((list) => {
            setPolicies(list);
            const map: Record<string, string> = {};
            for (const p of list) {
                map[p.id] = p.name;
            }
            setPolicyNames(map);
        }).catch(() => {
            // Keep rendering sign-in log with fallback labels if policy lookup fails.
        });
    }, []);

    const load = useCallback(async () => {
        setError(null);
        try {
            const list = await Client4.getSignInLog(buildFilter());
            setEvents(list);
            const userIds = Array.from(new Set(list.map((ev) => ev.user_id).filter((id): id is string => Boolean(id))));
            if (userIds.length > 0) {
                try {
                    const profiles = await Client4.getProfilesByIds(userIds);
                    setUserNames((prev) => {
                        const next = {...prev};
                        for (const u of profiles) {
                            next[u.id] = u.username;
                        }
                        return next;
                    });
                } catch {
                    // Keep rendering sign-in log with fallback labels if profile lookup fails.
                }
            }
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to load sign-in log');
        }
    }, [buildFilter]);

    useEffect(() => {
        load();
    }, [load]);

    const formatUser = (userId?: string): string => {
        if (!userId) {
            return formatMessage({id: 'admin.sign_in_log.unknown_account', defaultMessage: 'Unknown account'});
        }
        const username = userNames[userId];
        if (!username) {
            return formatMessage({id: 'admin.sign_in_log.deleted_user', defaultMessage: 'Deleted user'});
        }
        return `@${username}`;
    };

    const formatPolicy = (policyId?: string): string => {
        if (!policyId) {
            return '-';
        }
        return policyNames[policyId] || formatMessage({id: 'admin.sign_in_log.deleted_policy', defaultMessage: 'Deleted policy'});
    };

    const resultOptions = [
        {value: 'all', label: formatMessage({id: 'admin.sign_in_log.filter.all', defaultMessage: 'All results'})},
        {value: 'success', label: formatMessage({id: 'admin.sign_in_log.filter.success', defaultMessage: 'Signed in'})},
        {value: 'refused', label: formatMessage({id: 'admin.sign_in_log.filter.refused', defaultMessage: 'Refused'})},
    ];

    const policyOptions = [
        {value: 'all', label: formatMessage({id: 'admin.sign_in_log.filter.all_policies', defaultMessage: 'All policies'})},
        ...policies.map((p) => ({value: p.id, label: p.name})),
    ];

    return (
        <div className='AuthConsolePage SignInLogPage'>
            <AdminConsoleHeader
                title={
                    <FormattedMessage
                        id='admin.sign_in_log.title'
                        defaultMessage='Sign-in Log'
                    />
                }
            />

            <div className='AuthConsolePage__content'>
                {error && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.sign_in_log.error_title'
                                defaultMessage='Could not load sign-in log'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.sign_in_log.panel.title'
                            defaultMessage='Sign-ins'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.sign_in_log.panel.subtitle'
                            defaultMessage='Every sign-in and refusal, with the provider, the MFA method, the policy that decided and the reason. What a report-only policy would have done is shown beside the real result. Emergency setup links are listed when they are created and when they are used.'
                        />
                    }
                    headerActions={
                        <Button
                            asChild={true}
                            emphasis='tertiary'
                            size='small'
                        >
                            <a
                                href={Client4.getSignInLogCsvUrl(buildFilter())}
                                download='signin_log.csv'
                            >
                                <FormattedMessage
                                    id='admin.sign_in_log.export_csv'
                                    defaultMessage='Export CSV'
                                />
                            </a>
                        </Button>
                    }
                >
                    <div className='AuthConsoleToolbar--filters SignInLogPage__filters'>
                        <Select
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.result_label', defaultMessage: 'Filter by result'})}
                            size='small'
                            value={resultFilter}
                            options={resultOptions}
                            onChange={(val) => setResultFilter(val)}
                        />
                        <TextInput
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.provider_label', defaultMessage: 'Filter by provider'})}
                            size='small'
                            placeholder={formatMessage({id: 'admin.sign_in_log.filter.provider_placeholder', defaultMessage: 'Provider'})}
                            value={providerFilter}
                            onChange={(e) => setProviderFilter(e.target.value)}
                        />
                        <Select
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.policy_label', defaultMessage: 'Filter by policy'})}
                            size='small'
                            value={policyFilter}
                            options={policyOptions}
                            onChange={(val) => setPolicyFilter(val)}
                        />
                    </div>

                    <table className='AuthConsoleGrid'>
                        <thead>
                            <tr>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.time'
                                        defaultMessage='Time'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.who'
                                        defaultMessage='Who'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.provider'
                                        defaultMessage='Signed in with'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.mfa'
                                        defaultMessage='MFA'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.client'
                                        defaultMessage='Client'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.address'
                                        defaultMessage='Address'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.policy'
                                        defaultMessage='Policy'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.sign_in_log.col.result'
                                        defaultMessage='Result'
                                    />
                                </th>
                            </tr>
                        </thead>
                        <tbody>
                            {events.map((ev) => (
                                <tr key={ev.id}>
                                    <td>{formatEventTime(ev.create_at)}</td>
                                    <td className='AuthConsoleGrid__strong'>{formatUser(ev.user_id)}</td>
                                    <td>{formatProviderLabel(ev.provider_id)}</td>
                                    <td>{formatMfaLabel(ev.mfa_method)}</td>
                                    <td>{formatClientLabel(ev.client_type)}</td>
                                    <td>{ev.ip_address || '-'}</td>
                                    <td>{formatPolicy(ev.policy_id)}</td>
                                    <td>
                                        <div className='AuthConsoleGrid__resultTags'>
                                            <Tag
                                                label={formatResultLabel(ev.result)}
                                                type={resultTagType(ev.result)}
                                                size='small'
                                            />
                                            {(ev.report_only ?? []).map((ro) => (
                                                <Tag
                                                    key={ro.policy_id}
                                                    data-testid={`report-only-${ro.policy_id}`}
                                                    label={`${formatPolicy(ro.policy_id)}: ${formatResultLabel(ro.result)}`}
                                                    type='info'
                                                    size='small'
                                                />
                                            ))}
                                        </div>
                                        {ev.reason && (
                                            <div className='AuthConsoleGrid__muted'>{ev.reason}</div>
                                        )}
                                    </td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </AdminPanel>
            </div>
        </div>
    );
}
