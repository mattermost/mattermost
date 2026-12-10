// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {
    AuthenticationPolicy,
    EmergencyAccessAccount,
    EmergencySetupLinkIssue,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

type Props = {
    policy: AuthenticationPolicy;
    isSystemAdmin: boolean;
    siteUrl: string;
    onSaved?: (policy: AuthenticationPolicy) => void;
};

export default function EmergencyAccessEditor({policy, isSystemAdmin, siteUrl, onSaved}: Props) {
    const [enabled, setEnabled] = useState(policy.mode === 'enforced');
    const [accounts, setAccounts] = useState<EmergencyAccessAccount[]>([]);
    const [newUserId, setNewUserId] = useState('');
    const [setupLink, setSetupLink] = useState<EmergencySetupLinkIssue | null>(null);
    const [error, setError] = useState<string | null>(null);

    const loadAccounts = useCallback(async () => {
        try {
            const list = await Client4.getEmergencyAccessAccounts();
            setAccounts(list);
        } catch (err: any) {
            setError(err?.message || 'Failed to load emergency access accounts');
        }
    }, []);

    useEffect(() => {
        loadAccounts();
    }, [loadAccounts]);

    const notReadyCount = accounts.filter((a) => !a.ready).length;
    const readOnly = !isSystemAdmin;

    const handleSave = async (e: React.FormEvent) => {
        e.preventDefault();
        if (readOnly) {
            return;
        }
        setError(null);
        const ids = accounts.map((a) => a.user_id);
        if (newUserId.trim()) {
            ids.push(newUserId.trim());
        }
        try {
            const updated = await Client4.updateEmergencyAccessPolicy({
                mode: enabled ? 'enforced' : 'off',
                named_account_ids: ids,
            });
            setNewUserId('');
            await loadAccounts();
            onSaved?.(updated);
        } catch (err: any) {
            setError(err?.message || 'Failed to save emergency access policy');
        }
    };

    const handleIssueSetupLink = async (userId: string) => {
        if (readOnly) {
            return;
        }
        setError(null);
        try {
            const issued = await Client4.issueEmergencySetupLink(userId);
            setSetupLink(issued);
        } catch (err: any) {
            setError(err?.message || 'Failed to issue setup link');
        }
    };

    return (
        <form
            className='EmergencyAccessEditor'
            onSubmit={handleSave}
        >
            <h1>
                <FormattedMessage
                    id='admin.emergency_access.title'
                    defaultMessage='Emergency access'
                />
            </h1>

            <div
                role='status'
                className='alert alert-info'
            >
                <FormattedMessage
                    id='admin.emergency_access.built_in_banner'
                    defaultMessage='Built-in break-glass policy. Always evaluated first and exempt from session policies.'
                />
            </div>

            {readOnly && (
                <div
                    role='note'
                    className='alert alert-warning'
                >
                    <FormattedMessage
                        id='admin.emergency_access.delegated_readonly'
                        defaultMessage='Only system administrators can edit Emergency access or issue one-time setup links.'
                    />
                </div>
            )}

            {notReadyCount > 0 && (
                <div
                    role='alert'
                    className='alert alert-warning'
                >
                    <FormattedMessage
                        id='admin.emergency_access.not_ready_warning'
                        defaultMessage='{count, plural, one {# emergency account is} other {# emergency accounts are}} not ready. Each emergency account must have both a password and an authenticator app set up.'
                        values={{count: notReadyCount}}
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

            <label>
                <input
                    type='checkbox'
                    checked={enabled}
                    disabled={readOnly}
                    onChange={(e) => setEnabled(e.target.checked)}
                />
                <FormattedMessage
                    id='admin.emergency_access.enable'
                    defaultMessage='Enable emergency access'
                />
            </label>

            <fieldset>
                <legend>
                    <FormattedMessage
                        id='admin.emergency_access.methods'
                        defaultMessage='Sign-in methods (fixed)'
                    />
                </legend>
                <label>
                    <input
                        type='checkbox'
                        checked={true}
                        disabled={true}
                        readOnly={true}
                    />
                    {'Username and password'}
                </label>
                <label>
                    <input
                        type='checkbox'
                        checked={true}
                        disabled={true}
                        readOnly={true}
                    />
                    {'Authenticator app (TOTP)'}
                </label>
            </fieldset>

            <div>
                <label htmlFor='emergency-direct-link'>
                    <FormattedMessage
                        id='admin.emergency_access.direct_link'
                        defaultMessage='Direct sign-in link'
                    />
                </label>
                <input
                    id='emergency-direct-link'
                    type='text'
                    readOnly={true}
                    value={`${siteUrl.replace(/\/$/, '')}/login/emergency`}
                />
            </div>

            <section aria-label='Named emergency accounts'>
                <h2>
                    <FormattedMessage
                        id='admin.emergency_access.accounts'
                        defaultMessage='Named emergency accounts'
                    />
                </h2>
                <table>
                    <thead>
                        <tr>
                            <th>{'Username'}</th>
                            <th>{'Status'}</th>
                            <th>{'Actions'}</th>
                        </tr>
                    </thead>
                    <tbody>
                        {accounts.map((acc) => (
                            <tr key={acc.user_id}>
                                <td>{acc.username}</td>
                                <td>{acc.ready ? 'Ready' : 'Not ready'}</td>
                                <td>
                                    {!acc.has_second_step && isSystemAdmin && (
                                        <button
                                            type='button'
                                            onClick={() => handleIssueSetupLink(acc.user_id)}
                                        >
                                            <FormattedMessage
                                                id='admin.emergency_access.issue_setup_link'
                                                defaultMessage='Create one-time setup link'
                                            />
                                        </button>
                                    )}
                                </td>
                            </tr>
                        ))}
                    </tbody>
                </table>
                {isSystemAdmin && (
                    <div>
                        <input
                            aria-label='Add emergency account user ID'
                            type='text'
                            value={newUserId}
                            onChange={(e) => setNewUserId(e.target.value)}
                        />
                    </div>
                )}
            </section>

            {setupLink && (
                <div
                    role='dialog'
                    aria-label='One-time setup link'
                >
                    <p>
                        <FormattedMessage
                            id='admin.emergency_access.setup_link_note'
                            defaultMessage='This one-time link sets up the authenticator app only. It never sets or shows a password and never signs anyone in.'
                        />
                    </p>
                    <code data-testid='emergency-setup-link-url'>{setupLink.url}</code>
                </div>
            )}

            <button
                type='submit'
                disabled={readOnly}
            >
                <FormattedMessage
                    id='admin.emergency_access.save'
                    defaultMessage='Save'
                />
            </button>
        </form>
    );
}
