// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {SessionPolicy} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

type Props = {
    licensed: boolean;
    onEditPolicy: (policy: SessionPolicy) => void;
    onCreatePolicy: () => void;
};

export default function SessionPoliciesList({licensed, onEditPolicy, onCreatePolicy}: Props) {
    const [policies, setPolicies] = useState<SessionPolicy[]>([]);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setError(null);
        try {
            const list = await Client4.getSessionPolicies();
            setPolicies(list);
        } catch (err: any) {
            setError(err?.message || 'Failed to load session policies');
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    const handleDelete = async (id: string) => {
        try {
            await Client4.deleteSessionPolicy(id);
            await load();
        } catch (err: any) {
            setError(err?.message || 'Failed to delete session policy');
        }
    };

    return (
        <div className='SessionPoliciesList'>
            <h1>
                <FormattedMessage
                    id='admin.session_policies.title'
                    defaultMessage='Session Policies'
                />
            </h1>

            <div
                role='note'
                className='alert alert-info'
            >
                <FormattedMessage
                    id='admin.session_policies.moved_notice'
                    defaultMessage='Session Lengths settings have moved here from Environment > Session Lengths.'
                />
            </div>

            <button
                type='button'
                disabled={!licensed}
                onClick={onCreatePolicy}
            >
                <FormattedMessage
                    id='admin.session_policies.add'
                    defaultMessage='Add session policy'
                />
            </button>

            {error && (
                <div
                    role='alert'
                    className='alert alert-danger'
                >
                    {error}
                </div>
            )}

            <table>
                <thead>
                    <tr>
                        <th>{'Name'}</th>
                        <th>{'Web (hours)'}</th>
                        <th>{'Idle timeout (min)'}</th>
                        <th>{'Actions'}</th>
                    </tr>
                </thead>
                <tbody>
                    {policies.map((p) => {
                        const isBuiltIn = Boolean(p.built_in);
                        return (
                            <tr key={p.id}>
                                <td>{p.name}</td>
                                <td>{p.web_length_hours ?? '-'}</td>
                                <td>{p.idle_timeout_minutes ?? 0}</td>
                                <td>
                                    <button
                                        type='button'
                                        onClick={() => onEditPolicy(p)}
                                    >
                                        {licensed || isBuiltIn ? 'Edit' : 'View'}
                                    </button>
                                    {!isBuiltIn && (
                                        <button
                                            type='button'
                                            onClick={() => handleDelete(p.id)}
                                        >
                                            {'Delete'}
                                        </button>
                                    )}
                                </td>
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}
