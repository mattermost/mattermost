// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {SessionPolicy} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import '../authentication_policies/auth_console.scss';

type Props = {
    licensed: boolean;
    banner?: React.ReactNode;
    onEditPolicy: (policy: SessionPolicy) => void;
    onCreatePolicy: () => void;
};

function formatHours(hours?: number | null, fallback = '-'): string {
    if (hours === undefined || hours === null) {
        return fallback;
    }
    if (hours === 0) {
        return 'Not allowed';
    }
    if (hours >= 24 && hours % 24 === 0) {
        const days = hours / 24;
        return days === 1 ? '1 day' : `${days} days`;
    }
    return hours === 1 ? '1 hour' : `${hours} hours`;
}

function formatIdleTimeout(policy: SessionPolicy): string {
    if (policy.built_in === 'sso' && (policy.idle_timeout_minutes === undefined || policy.idle_timeout_minutes === null)) {
        return 'As Default';
    }
    if (policy.extend_with_activity || !policy.idle_timeout_minutes) {
        return 'Not used';
    }
    const mins = policy.idle_timeout_minutes;
    if (mins >= 1440 && mins % 1440 === 0) {
        const days = mins / 1440;
        return days === 1 ? '1 day' : `${days} days`;
    }
    if (mins >= 60 && mins % 60 === 0) {
        const hours = mins / 60;
        return hours === 1 ? '1 hour' : `${hours} hours`;
    }
    return mins === 1 ? '1 minute' : `${mins} minutes`;
}

function formatConcurrent(policy: SessionPolicy): string {
    if (policy.built_in === 'sso' && (policy.max_concurrent_sessions === undefined || policy.max_concurrent_sessions === null)) {
        return 'As Default';
    }
    return policy.max_concurrent_sessions ? String(policy.max_concurrent_sessions) : 'No limit';
}

function getWebHours(policy: SessionPolicy): number | null | undefined {
    return policy.max_length_web_hours === undefined ? policy.web_length_hours : policy.max_length_web_hours;
}

function getDesktopHours(policy: SessionPolicy): number | null | undefined {
    return policy.max_length_desktop_hours === undefined ? policy.desktop_length_hours : policy.max_length_desktop_hours;
}

function getMobileHours(policy: SessionPolicy): number | null | undefined {
    return policy.max_length_mobile_hours === undefined ? policy.mobile_length_hours : policy.max_length_mobile_hours;
}

function formatUsedBy(policy: SessionPolicy): string {
    if (policy.used_by?.length) {
        return policy.used_by.join(', ');
    }
    if (policy.built_in === 'default') {
        return 'Everything without a session policy';
    }
    if (policy.built_in === 'sso') {
        return 'SAML 2.0, OpenID Connect, GitLab, Google, Office 365, Guest magic link';
    }
    return '-';
}

export default function SessionPoliciesList({licensed, banner, onEditPolicy, onCreatePolicy}: Props) {
    const [policies, setPolicies] = useState<SessionPolicy[]>([]);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setError(null);
        try {
            const list = await Client4.getSessionPolicies();
            setPolicies(list);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to load session policies');
        }
    }, []);

    useEffect(() => {
        load();
    }, [load]);

    const handleDelete = async (id: string) => {
        try {
            await Client4.deleteSessionPolicy(id);
            await load();
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to delete session policy');
        }
    };

    return (
        <div className='AuthConsolePage SessionPoliciesList'>
            <AdminConsoleHeader
                title={
                    <FormattedMessage
                        id='admin.session_policies.title'
                        defaultMessage='Session Policies'
                    />
                }
            />

            <div className='AuthConsolePage__content'>
                {banner}

                <SectionNotice
                    role='note'
                    type='info'
                    title={
                        <FormattedMessage
                            id='admin.session_policies.moved_notice_title'
                            defaultMessage='Session Lengths moved here'
                        />
                    }
                    description={
                        <FormattedMessage
                            id='admin.session_policies.moved_notice'
                            defaultMessage='The settings from Environment > Session Lengths are now the two built-in session policies, Default and Single sign-on. They were copied here from config.json, and changing them there no longer has an effect. Nothing changed for your users.'
                        />
                    }
                />

                {error && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.session_policies.error_title'
                                defaultMessage='Error'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.session_policies.panel.title'
                            defaultMessage='Session policies'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.session_policies.panel.subtitle'
                            defaultMessage='A session policy sets how long a session lasts and what it may do. Attach one to an authentication policy; everything else gets a built-in policy. The limit on concurrent sessions in the Default policy applies to people whose session policy sets none. Adding a session policy needs Enterprise.'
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
                                id='admin.session_policies.add'
                                defaultMessage='Add session policy'
                            />
                        </Button>
                    }
                >
                    <table className='AuthConsoleGrid'>
                        <thead>
                            <tr>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.name'
                                        defaultMessage='Name'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.web'
                                        defaultMessage='Web browser'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.desktop'
                                        defaultMessage='Desktop app'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.mobile'
                                        defaultMessage='Mobile app'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.idle'
                                        defaultMessage='Idle timeout'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.concurrent'
                                        defaultMessage='Concurrent sessions'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.session_policies.col.used_by'
                                        defaultMessage='Used by'
                                    />
                                </th>
                                <td className='AuthConsoleGrid__actions'/>
                            </tr>
                        </thead>
                        <tbody>
                            {policies.map((p) => {
                                const isBuiltIn = Boolean(p.built_in);
                                return (
                                    <tr key={p.id}>
                                        <td>
                                            <span className='AuthConsoleGrid__nameCell'>
                                                <span className='AuthConsoleGrid__strong'>{p.name}</span>
                                                {isBuiltIn && (
                                                    <Tag
                                                        label={
                                                            <FormattedMessage
                                                                id='admin.session_policies.built_in'
                                                                defaultMessage='Built in'
                                                            />
                                                        }
                                                        type='default'
                                                        size='small'
                                                    />
                                                )}
                                            </span>
                                        </td>
                                        <td>{formatHours(getWebHours(p))}</td>
                                        <td>{formatHours(getDesktopHours(p), p.built_in === 'sso' ? 'Same as web' : '-')}</td>
                                        <td>{formatHours(getMobileHours(p), p.built_in === 'sso' ? 'As Default' : '-')}</td>
                                        <td>{formatIdleTimeout(p)}</td>
                                        <td>{formatConcurrent(p)}</td>
                                        <td>{formatUsedBy(p)}</td>
                                        <td className='AuthConsoleGrid__actions'>
                                            <span className='AuthConsoleActions'>
                                                <Button
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    onClick={() => onEditPolicy(p)}
                                                >
                                                    {licensed || isBuiltIn ? (
                                                        <FormattedMessage
                                                            id='admin.session_policies.edit'
                                                            defaultMessage='Edit'
                                                        />
                                                    ) : (
                                                        <FormattedMessage
                                                            id='admin.session_policies.view'
                                                            defaultMessage='View'
                                                        />
                                                    )}
                                                </Button>
                                                {!isBuiltIn && (
                                                    <Button
                                                        emphasis='tertiary'
                                                        size='x-small'
                                                        destructive={true}
                                                        onClick={() => handleDelete(p.id)}
                                                    >
                                                        <FormattedMessage
                                                            id='admin.session_policies.delete'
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
                </AdminPanel>
            </div>
        </div>
    );
}
