// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Select} from '@mattermost/compass-ui/components/select';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {TagType} from '@mattermost/compass-ui/components/tag';
import type {AuthenticationPolicy, SignInEvent, SignInEventFilter} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {clientLabel, errorText, mfaLabel, PROVIDER_IDS, providerLabel} from 'components/admin_console/authentication_policies/labels';

import '../authentication_policies/auth_console.scss';

const PAGE_SIZE = 100;

// The most rows the server returns at once.
const EXPORT_ROWS = 200;

const resultLabels = defineMessages({
    success: {id: 'admin.sign_in_log.result.success', defaultMessage: 'Signed in'},
    refused: {id: 'admin.sign_in_log.result.refused', defaultMessage: 'Refused'},
    error: {id: 'admin.sign_in_log.result.error', defaultMessage: 'Could not be decided'},
});

const reportOnlyLabels = defineMessages({
    success: {id: 'admin.sign_in_log.report_only.success', defaultMessage: '{policy}: would be let in'},
    refused: {id: 'admin.sign_in_log.report_only.refused', defaultMessage: '{policy}: would be refused'},
    error: {id: 'admin.sign_in_log.report_only.error', defaultMessage: '{policy}: could not be decided'},
});

const eventLabels = defineMessages({
    sign_in: {id: 'admin.sign_in_log.event.sign_in', defaultMessage: 'Sign-in'},
    session_evicted: {id: 'admin.sign_in_log.event.session_evicted', defaultMessage: 'Session ended by the session limit'},
    emergency_setup_issued: {id: 'admin.sign_in_log.event.emergency_setup_issued', defaultMessage: 'Emergency setup link created'},
    emergency_setup_redeemed: {id: 'admin.sign_in_log.event.emergency_setup_redeemed', defaultMessage: 'Emergency setup link opened'},
    emergency_setup_completed: {id: 'admin.sign_in_log.event.emergency_setup_completed', defaultMessage: 'Emergency authenticator app set up'},
});

const resultTagTypes: Record<string, TagType> = {success: 'success', refused: 'danger'};

function isKey<T extends object>(labels: T, key: string): key is Extract<keyof T, string> {
    return Object.hasOwn(labels, key);
}

export default function SignInLogPage() {
    const intl = useIntl();
    const {formatMessage} = intl;
    const [events, setEvents] = useState<SignInEvent[]>([]);
    const [page, setPage] = useState(0);
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [userNames, setUserNames] = useState<Record<string, string>>({});
    const [policyNames, setPolicyNames] = useState<Record<string, string>>({});
    const [resultFilter, setResultFilter] = useState('all');
    const [eventFilter, setEventFilter] = useState('all');
    const [providerFilter, setProviderFilter] = useState('all');
    const [policyFilter, setPolicyFilter] = useState('all');
    const [error, setError] = useState<string | null>(null);

    const buildFilter = useCallback((): SignInEventFilter => ({
        result: resultFilter === 'all' ? undefined : resultFilter,
        event_type: eventFilter === 'all' ? undefined : eventFilter,
        provider_id: providerFilter === 'all' ? undefined : providerFilter,
        policy_id: policyFilter === 'all' ? undefined : policyFilter,
    }), [resultFilter, eventFilter, providerFilter, policyFilter]);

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

    useEffect(() => {
        let current = true;
        const load = async () => {
            setError(null);
            try {
                const list = await Client4.getSignInLog({...buildFilter(), page, per_page: PAGE_SIZE});
                if (!current) {
                    return;
                }
                setEvents(list);
                const userIds = Array.from(new Set(list.map((ev) => ev.user_id).filter(Boolean)));
                if (userIds.length > 0) {
                    const profiles = await Client4.getProfilesByIds(userIds).catch(() => []);
                    setUserNames((prev) => ({...prev, ...Object.fromEntries(profiles.map((u) => [u.id, u.username]))}));
                }
            } catch (err: unknown) {
                if (current) {
                    setError(errorText(err, formatMessage({id: 'admin.sign_in_log.load_failed', defaultMessage: 'The sign-in log could not be loaded.'})));
                }
            }
        };
        load();
        return () => {
            current = false;
        };
    }, [buildFilter, page, formatMessage]);

    const filterWith = (set: (value: string) => void) => (value: string) => {
        set(value);
        setPage(0);
    };

    const formatTime = (time: number) => intl.formatDate(time, {dateStyle: 'medium', timeStyle: 'short'});

    const formatResult = (ev: SignInEvent) => {
        if (ev.event_type !== 'sign_in' && isKey(eventLabels, ev.event_type)) {
            return formatMessage(eventLabels[ev.event_type]);
        }
        return isKey(resultLabels, ev.result) ? formatMessage(resultLabels[ev.result]) : ev.result;
    };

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
        {value: 'error', label: formatMessage(resultLabels.error)},
    ];

    const eventOptions = [
        {value: 'all', label: formatMessage({id: 'admin.sign_in_log.filter.all_events', defaultMessage: 'All events'})},
        ...Object.entries(eventLabels).map(([value, message]) => ({value, label: formatMessage(message)})),
    ];

    const providerOptions = [
        {value: 'all', label: formatMessage({id: 'admin.sign_in_log.filter.all_providers', defaultMessage: 'All providers'})},
        ...PROVIDER_IDS.map((id) => ({value: id, label: providerLabel(intl, id)})),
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
                            onChange={filterWith(setResultFilter)}
                        />
                        <Select
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.event_label', defaultMessage: 'Filter by event'})}
                            size='small'
                            value={eventFilter}
                            options={eventOptions}
                            onChange={filterWith(setEventFilter)}
                        />
                        <Select
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.provider_label', defaultMessage: 'Filter by provider'})}
                            size='small'
                            value={providerFilter}
                            options={providerOptions}
                            onChange={filterWith(setProviderFilter)}
                        />
                        <Select
                            aria-label={formatMessage({id: 'admin.sign_in_log.filter.policy_label', defaultMessage: 'Filter by policy'})}
                            size='small'
                            value={policyFilter}
                            options={policyOptions}
                            onChange={filterWith(setPolicyFilter)}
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
                                    <td>
                                        {formatTime(ev.create_at)}
                                        {ev.count > 1 && (
                                            <div className='AuthConsoleGrid__muted'>
                                                <FormattedMessage
                                                    id='admin.sign_in_log.repeated'
                                                    defaultMessage='{count, number} times, last {time}'
                                                    values={{count: ev.count, time: formatTime(ev.last_at)}}
                                                />
                                            </div>
                                        )}
                                    </td>
                                    <td className='AuthConsoleGrid__strong'>{formatUser(ev.user_id)}</td>
                                    <td>{ev.provider_id ? providerLabel(intl, ev.provider_id) : '-'}</td>
                                    <td>{mfaLabel(intl, ev.mfa_method || 'none')}</td>
                                    <td>{ev.client_type ? clientLabel(intl, ev.client_type) : '-'}</td>
                                    <td>{ev.ip_address || '-'}</td>
                                    <td>{formatPolicy(ev.policy_id)}</td>
                                    <td>
                                        <div className='AuthConsoleGrid__resultTags'>
                                            <Tag
                                                label={formatResult(ev)}
                                                type={resultTagTypes[ev.result] ?? 'info'}
                                                size='small'
                                            />
                                            {(ev.report_only ?? []).map((ro) => (
                                                <Tag
                                                    key={ro.policy_id}
                                                    data-testid={`report-only-${ro.policy_id}`}
                                                    label={formatMessage(isKey(reportOnlyLabels, ro.result) ? reportOnlyLabels[ro.result] : reportOnlyLabels.error, {policy: formatPolicy(ro.policy_id)})}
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
                    <div className='AuthConsoleRuleFooter'>
                        <p className='AuthConsoleSetting__help'>
                            <FormattedMessage
                                id='admin.sign_in_log.export_note'
                                defaultMessage='The export has the {count, number} most recent rows that match the filters.'
                                values={{count: EXPORT_ROWS}}
                            />
                        </p>
                        <span className='AuthConsoleActions'>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                disabled={page === 0}
                                onClick={() => setPage(page - 1)}
                            >
                                <FormattedMessage
                                    id='admin.sign_in_log.previous'
                                    defaultMessage='Previous'
                                />
                            </Button>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                disabled={events.length < PAGE_SIZE}
                                onClick={() => setPage(page + 1)}
                            >
                                <FormattedMessage
                                    id='admin.sign_in_log.next'
                                    defaultMessage='Next'
                                />
                            </Button>
                        </span>
                    </div>
                </AdminPanel>
            </div>
        </div>
    );
}
