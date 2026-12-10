// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {AuthenticationPolicy} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

type Props = {
    licensed: boolean;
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

export default function AuthenticationPoliciesList({licensed, onEditPolicy, onCreatePolicy}: Props) {
    const [policies, setPolicies] = useState<AuthenticationPolicy[]>([]);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setLoading(true);
        setError(null);
        try {
            const list = await Client4.getAuthenticationPolicies();
            setPolicies(orderPoliciesForDisplay(list));
        } catch (err: any) {
            setError(err?.message || 'Failed to load authentication policies');
        } finally {
            setLoading(false);
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    const customPolicies = policies.filter((p) => !p.built_in);
    const reportOnlyPolicies = policies.filter((p) => p.mode === 'report_only');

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
        } catch (err: any) {
            setError(err?.message || 'Failed to reorder policies');
        }
    };

    const handleTurnOff = async (policy: AuthenticationPolicy) => {
        try {
            await Client4.updateAuthenticationPolicy(policy.id, {...policy, mode: 'off'});
            await load();
        } catch (err: any) {
            setError(err?.message || 'Failed to turn off policy');
        }
    };

    const handleDelete = async (policy: AuthenticationPolicy) => {
        try {
            await Client4.deleteAuthenticationPolicy(policy.id);
            await load();
        } catch (err: any) {
            setError(err?.message || 'Failed to delete policy');
        }
    };

    return (
        <div className='AuthenticationPoliciesList'>
            <div className='AuthenticationPoliciesList__header'>
                <h1>
                    <FormattedMessage
                        id='admin.auth_policies.title'
                        defaultMessage='Authentication Policies'
                    />
                </h1>
                <button
                    type='button'
                    className='btn btn-primary'
                    disabled={!licensed}
                    onClick={onCreatePolicy}
                >
                    <FormattedMessage
                        id='admin.auth_policies.add'
                        defaultMessage='Add policy'
                    />
                </button>
            </div>

            {!licensed && (
                <div
                    role='status'
                    className='alert alert-warning'
                >
                    <FormattedMessage
                        id='admin.auth_policies.license_drop_option_a'
                        defaultMessage='Your current license does not include custom authentication policies. You can view, turn off, or delete existing custom policies, but adding or editing policies requires an Enterprise license.'
                    />
                </div>
            )}

            {reportOnlyPolicies.length > 0 && (
                <div
                    role='region'
                    aria-label='Report-only summary'
                    className='alert alert-info'
                >
                    <FormattedMessage
                        id='admin.auth_policies.report_only_summary'
                        defaultMessage='{count, plural, one {# policy is} other {# policies are}} currently in report-only mode. Report-only policies record outcomes in the Sign-in Log without refusing sign-ins.'
                        values={{count: reportOnlyPolicies.length}}
                    />
                </div>
            )}

            {error && (
                <div
                    role='alert'
                    className='alert alert-danger'
                >
                    {error}
                </div>
            )}

            {loading ? (
                <div>
                    <FormattedMessage
                        id='admin.auth_policies.loading'
                        defaultMessage='Loading...'
                    />
                </div>
            ) : (
                <table className='table'>
                    <thead>
                        <tr>
                            <th>
                                <FormattedMessage
                                    id='admin.auth_policies.col.name'
                                    defaultMessage='Name'
                                />
                            </th>
                            <th>
                                <FormattedMessage
                                    id='admin.auth_policies.col.mode'
                                    defaultMessage='Mode'
                                />
                            </th>
                            <th>
                                <FormattedMessage
                                    id='admin.auth_policies.col.actions'
                                    defaultMessage='Actions'
                                />
                            </th>
                        </tr>
                    </thead>
                    <tbody>
                        {policies.map((policy) => {
                            const customIdx = customPolicies.findIndex((p) => p.id === policy.id);
                            const isBuiltIn = Boolean(policy.built_in);
                            return (
                                <tr
                                    key={policy.id}
                                    data-testid={`auth-policy-row-${policy.id}`}
                                >
                                    <td>{policy.name}</td>
                                    <td>{policy.mode}</td>
                                    <td>
                                        <button
                                            type='button'
                                            className='btn btn-link'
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
                                        </button>
                                        {!isBuiltIn && licensed && (
                                            <>
                                                <button
                                                    type='button'
                                                    aria-label={`Move ${policy.name} up`}
                                                    disabled={customIdx <= 0}
                                                    onClick={() => moveCustom(customIdx, -1)}
                                                >
                                                    {'Up'}
                                                </button>
                                                <button
                                                    type='button'
                                                    aria-label={`Move ${policy.name} down`}
                                                    disabled={customIdx < 0 || customIdx >= customPolicies.length - 1}
                                                    onClick={() => moveCustom(customIdx, 1)}
                                                >
                                                    {'Down'}
                                                </button>
                                            </>
                                        )}
                                        {!isBuiltIn && policy.mode !== 'off' && (
                                            <button
                                                type='button'
                                                onClick={() => handleTurnOff(policy)}
                                            >
                                                <FormattedMessage
                                                    id='admin.auth_policies.turn_off'
                                                    defaultMessage='Turn off'
                                                />
                                            </button>
                                        )}
                                        {!isBuiltIn && (
                                            <button
                                                type='button'
                                                onClick={() => handleDelete(policy)}
                                            >
                                                <FormattedMessage
                                                    id='admin.auth_policies.delete'
                                                    defaultMessage='Delete'
                                                />
                                            </button>
                                        )}
                                    </td>
                                </tr>
                            );
                        })}
                    </tbody>
                </table>
            )}
        </div>
    );
}
