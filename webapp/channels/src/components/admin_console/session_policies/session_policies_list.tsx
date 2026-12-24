// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Tag} from '@mattermost/compass-ui/components/tag';
import type {AuthenticationPolicy, SessionPolicy} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {
    concurrentLabel,
    errorText,
    optionalLimitLabel,
    PROVIDER_IDS,
    providerLabel,
    sessionLengthLabel,
    settingLabel,
} from 'components/admin_console/authentication_policies/labels';
import ConfirmModal from 'components/confirm_modal';

import '../authentication_policies/auth_console.scss';

type Props = {
    licensed: boolean;
    disabled?: boolean;
    banner?: React.ReactNode;
    onEditPolicy: (policy: SessionPolicy) => void;
    onCreatePolicy: () => void;
};

export default function SessionPoliciesList({licensed, disabled = false, banner, onEditPolicy, onCreatePolicy}: Props) {
    const intl = useIntl();
    const {formatMessage} = intl;
    const [deleting, setDeleting] = useState<SessionPolicy | null>(null);
    const [authPolicies, setAuthPolicies] = useState<AuthenticationPolicy[]>([]);
    const [policies, setPolicies] = useState<SessionPolicy[]>([]);
    const [error, setError] = useState<string | null>(null);

    const load = useCallback(async () => {
        setError(null);
        try {
            const list = await Client4.getSessionPolicies();
            setPolicies(list);
            Client4.getAuthenticationPolicies().then(setAuthPolicies).catch(() => {
                // Reading authentication policies is a permission of its own.
            });
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.session_policies.load_failed', defaultMessage: 'The session policies could not be loaded.'})));
        }
    }, [formatMessage]);

    useEffect(() => {
        load();
    }, [load]);

    const handleDelete = async (id: string) => {
        setDeleting(null);
        try {
            await Client4.deleteSessionPolicy(id);
            await load();
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.session_policies.delete_failed', defaultMessage: 'The session policy could not be deleted.'})));
        }
    };

    const idleLabel = (policy: SessionPolicy) => {
        if (policy.extend_with_activity) {
            return settingLabel(intl, 'notUsed');
        }
        return optionalLimitLabel(intl, policy.idle_timeout_minutes);
    };

    const usedBy = (policy: SessionPolicy) => {
        if (policy.built_in === 'default') {
            return formatMessage({id: 'admin.session_policies.used_by.default', defaultMessage: 'Everything without a session policy'});
        }
        if (policy.built_in === 'sso') {
            return intl.formatList(PROVIDER_IDS.filter((id) => !['email', 'ldap', 'passkey'].includes(id)).map((id) => providerLabel(intl, id)));
        }
        const names = authPolicies.filter((p) => p.session_policy_id === policy.id).map((p) => p.name);
        return names.length ? intl.formatList(names) : '-';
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
                            disabled={disabled || !licensed}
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
                                        <td>{sessionLengthLabel(intl, p.max_length_web_hours)}</td>
                                        <td>{sessionLengthLabel(intl, p.built_in === 'sso' ? p.max_length_web_hours : p.max_length_desktop_hours)}</td>
                                        <td>{sessionLengthLabel(intl, p.max_length_mobile_hours)}</td>
                                        <td>{idleLabel(p)}</td>
                                        <td>{concurrentLabel(intl, p.built_in === 'default' ? p.max_concurrent_sessions ?? 0 : p.max_concurrent_sessions)}</td>
                                        <td>{usedBy(p)}</td>
                                        <td className='AuthConsoleGrid__actions'>
                                            <span className='AuthConsoleActions'>
                                                <Button
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    onClick={() => onEditPolicy(p)}
                                                >
                                                    {!disabled && (licensed || isBuiltIn) ? (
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
                                                {!isBuiltIn && !disabled && (
                                                    <Button
                                                        emphasis='tertiary'
                                                        size='x-small'
                                                        destructive={true}
                                                        onClick={() => setDeleting(p)}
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
            <ConfirmModal
                show={Boolean(deleting)}
                destructive={true}
                title={
                    <FormattedMessage
                        id='admin.session_policies.delete_confirm.title'
                        defaultMessage='Delete {name}?'
                        values={{name: deleting?.name}}
                    />
                }
                message={
                    <FormattedMessage
                        id='admin.session_policies.delete_confirm.message'
                        defaultMessage='A session policy that an authentication policy uses cannot be deleted. This cannot be undone.'
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='admin.session_policies.delete_confirm.confirm'
                        defaultMessage='Delete session policy'
                    />
                }
                onConfirm={() => deleting && handleDelete(deleting.id)}
                onCancel={() => setDeleting(null)}
            />
        </div>
    );
}
