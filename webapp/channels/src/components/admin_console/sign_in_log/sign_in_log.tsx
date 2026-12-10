// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {SignInEvent, SignInEventFilter} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

export default function SignInLogPage() {
    const [events, setEvents] = useState<SignInEvent[]>([]);
    const [resultFilter, setResultFilter] = useState('');
    const [providerFilter, setProviderFilter] = useState('');
    const [error, setError] = useState<string | null>(null);

    const buildFilter = useCallback((): SignInEventFilter => ({
        result: resultFilter || undefined,
        provider_id: providerFilter || undefined,
    }), [resultFilter, providerFilter]);

    const load = useCallback(async () => {
        setError(null);
        try {
            const list = await Client4.getSignInLog(buildFilter());
            setEvents(list);
        } catch (err: any) {
            setError(err?.message || 'Failed to load sign-in log');
        }
    }, [buildFilter]);

    useEffect(() => {
        load();
    }, [load]);

    return (
        <div className='SignInLogPage'>
            <h1>
                <FormattedMessage
                    id='admin.sign_in_log.title'
                    defaultMessage='Sign-in Log'
                />
            </h1>

            <div className='SignInLogPage__filters'>
                <select
                    aria-label='Filter by result'
                    value={resultFilter}
                    onChange={(e) => setResultFilter(e.target.value)}
                >
                    <option value=''>{'All results'}</option>
                    <option value='success'>{'Success'}</option>
                    <option value='refused'>{'Refused'}</option>
                </select>
                <input
                    aria-label='Filter by provider'
                    type='text'
                    placeholder='Provider'
                    value={providerFilter}
                    onChange={(e) => setProviderFilter(e.target.value)}
                />
                <a
                    href={Client4.getSignInLogCsvUrl(buildFilter())}
                    download='signin_log.csv'
                >
                    <FormattedMessage
                        id='admin.sign_in_log.export_csv'
                        defaultMessage='Export CSV'
                    />
                </a>
            </div>

            {error && <div role='alert'>{error}</div>}

            <table>
                <thead>
                    <tr>
                        <th>{'User'}</th>
                        <th>{'Provider'}</th>
                        <th>{'Result'}</th>
                        <th>{'Policy'}</th>
                        <th>{'Report-only'}</th>
                    </tr>
                </thead>
                <tbody>
                    {events.map((ev) => (
                        <tr key={ev.id}>
                            <td>{ev.user_id || 'unknown account'}</td>
                            <td>{ev.provider_id || '-'}</td>
                            <td>{ev.result}</td>
                            <td>{ev.policy_id || '-'}</td>
                            <td>
                                {(ev.report_only ?? []).map((ro) => (
                                    <span
                                        key={ro.policy_id}
                                        data-testid={`report-only-${ro.policy_id}`}
                                    >
                                        {`${ro.policy_id}: ${ro.result}`}
                                    </span>
                                ))}
                            </td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    );
}
