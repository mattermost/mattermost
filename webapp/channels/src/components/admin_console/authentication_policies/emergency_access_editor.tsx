// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {PlusIcon} from '@mattermost/compass-icons/components';
import {AdminConsoleFooter} from '@mattermost/compass-ui/components/admin-console-footer';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Switch} from '@mattermost/compass-ui/components/switch';
import {Tag} from '@mattermost/compass-ui/components/tag';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    AuthenticationPolicy,
    EmergencyAccessAccount,
    EmergencySetupLinkIssue,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import './auth_console.scss';

import {errorText, mfaLabel, providerLabel} from './labels';

type Props = {
    policy: AuthenticationPolicy;
    isSystemAdmin: boolean;
    siteUrl: string;
    banner?: React.ReactNode;
    onBack?: () => void;
    onSaved?: (policy: AuthenticationPolicy) => void;
};

const safeguardLabels = defineMessages({
    every_use: {id: 'admin.emergency_access.safeguard.every_use', defaultMessage: 'Every use'},
    session: {id: 'admin.emergency_access.safeguard.session', defaultMessage: 'Session'},
    concurrent: {id: 'admin.emergency_access.safeguard.concurrent', defaultMessage: 'Concurrent sessions'},
    policies: {id: 'admin.emergency_access.safeguard.policies', defaultMessage: 'Other policies'},
    attempts: {id: 'admin.emergency_access.safeguard.attempts', defaultMessage: 'Failed attempts'},
    links: {id: 'admin.emergency_access.safeguard.links', defaultMessage: 'Setup links'},
});

const safeguardDetails = defineMessages({
    every_use: {id: 'admin.emergency_access.safeguard.every_use_detail', defaultMessage: 'Recorded in the sign-in log and the audit log, and reported to all system admins'},
    session: {id: 'admin.emergency_access.safeguard.session_detail', defaultMessage: 'Ends after 1 hour. No session policy applies to it'},
    concurrent: {id: 'admin.emergency_access.safeguard.concurrent_detail', defaultMessage: 'Not counted towards a limit, and not refused by one'},
    policies: {id: 'admin.emergency_access.safeguard.policies_detail', defaultMessage: 'None applies to these accounts when they sign in here, and email domains are not checked'},
    attempts: {id: 'admin.emergency_access.safeguard.attempts_detail', defaultMessage: 'Limited by network address, so nobody can lock these accounts out'},
    links: {id: 'admin.emergency_access.safeguard.links_detail', defaultMessage: 'Work once and end after a short time. Creating one and using one are recorded in the sign-in log'},
});

const SAFEGUARDS = Object.keys(safeguardLabels) as Array<keyof typeof safeguardLabels>;

export default function EmergencyAccessEditor({policy, isSystemAdmin, siteUrl, banner, onBack, onSaved}: Props) {
    const intl = useIntl();
    const {formatMessage} = intl;
    const [enabled, setEnabled] = useState(policy.mode === 'enforced');
    const [accounts, setAccounts] = useState<EmergencyAccessAccount[]>([]);
    const [accountsLoaded, setAccountsLoaded] = useState(false);
    const [newUsername, setNewUsername] = useState('');
    const addInputRef = useRef<HTMLInputElement | null>(null);
    const [setupLink, setSetupLink] = useState<EmergencySetupLinkIssue | null>(null);
    const [error, setError] = useState<string | null>(null);

    const loadAccounts = useCallback(async () => {
        try {
            const list = await Client4.getEmergencyAccessAccounts();
            setAccounts(list);
            setAccountsLoaded(true);
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.emergency_access.accounts_load_failed', defaultMessage: 'The accounts could not be loaded.'})));
        }
    }, [formatMessage]);

    useEffect(() => {
        loadAccounts();
    }, [loadAccounts]);

    const notReadyCount = accounts.filter((a) => !a.ready).length;
    const readOnly = !isSystemAdmin;

    const handleSave = async () => {
        if (readOnly) {
            return;
        }
        setError(null);
        const ids = accounts.map((a) => a.user_id);
        const username = newUsername.trim().replace(/^@/, '').toLowerCase();
        try {
            if (username) {
                const [user] = await Client4.getProfilesByUsernames([username]);
                if (!user) {
                    setError(formatMessage({id: 'admin.emergency_access.user_not_found', defaultMessage: 'There is no account with the username {username}.'}, {username}));
                    return;
                }
                if (!ids.includes(user.id)) {
                    ids.push(user.id);
                }
            }
            const updated = await Client4.updateEmergencyAccessPolicy({
                mode: enabled ? 'enforced' : 'off',
                named_account_ids: ids,
                allowed_provider_ids: policy.allowed_provider_ids ?? [],
            });
            setNewUsername('');
            await loadAccounts();
            onSaved?.(updated);
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.emergency_access.save_failed', defaultMessage: 'Emergency access could not be saved.'})));
        }
    };

    const accountStatus = (account: EmergencyAccessAccount) => {
        if (account.ready) {
            return formatMessage({id: 'admin.emergency_access.ready', defaultMessage: 'Ready'});
        }
        if (!account.active) {
            return formatMessage({id: 'admin.emergency_access.deactivated', defaultMessage: 'Deactivated'});
        }
        return formatMessage({id: 'admin.emergency_access.not_ready', defaultMessage: 'Not ready'});
    };

    const handleIssueSetupLink = async (userId: string) => {
        if (readOnly) {
            return;
        }
        setError(null);
        try {
            const issued = await Client4.issueEmergencySetupLink(userId);
            setSetupLink(issued);
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.emergency_access.setup_link_failed', defaultMessage: 'The setup link could not be created.'})));
        }
    };

    return (
        <div className='AuthConsolePage EmergencyAccessEditor'>
            <AdminConsoleHeader
                title={
                    <FormattedMessage
                        id='admin.emergency_access.title'
                        defaultMessage='Emergency access'
                    />
                }
                showBack={Boolean(onBack)}
                ariaLabelBack={formatMessage({id: 'admin.emergency_access.back_to_policies', defaultMessage: 'Back to Authentication Policies'})}
                onBackClick={onBack}
            />

            <div className='AuthConsolePage__content'>
                {banner}

                {notReadyCount > 0 && (
                    <SectionNotice
                        role='alert'
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.emergency_access.not_ready_title'
                                defaultMessage='{count, plural, one {# emergency account is} other {# emergency accounts are}} not ready'
                                values={{count: notReadyCount}}
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.emergency_access.not_ready_warning'
                                defaultMessage='{count, plural, one {# emergency account is} other {# emergency accounts are}} not ready. Each emergency account must be active and have both a password and an authenticator app set up.'
                                values={{count: notReadyCount}}
                            />
                        }
                    />
                )}

                {readOnly && (
                    <SectionNotice
                        role='note'
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.emergency_access.delegated_readonly_title'
                                defaultMessage='Read-only access'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.emergency_access.delegated_readonly'
                                defaultMessage='Only system administrators can edit Emergency access or issue one-time setup links.'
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
                                id='admin.emergency_access.error_title'
                                defaultMessage='Error'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.emergency_access.details_title'
                            defaultMessage='Policy details'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.emergency_access.built_in_banner'
                            defaultMessage='Built in. This policy is always first in the list and cannot be moved or deleted. Only system admins can change it.'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.emergency_access.name_label'
                                defaultMessage='Name'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <FormattedMessage
                                id='admin.emergency_access.title'
                                defaultMessage='Emergency access'
                            />
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.emergency_access.enable'
                                defaultMessage='Enable emergency access'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Switch
                                aria-label={formatMessage({id: 'admin.emergency_access.enable', defaultMessage: 'Enable emergency access'})}
                                size='small'
                                checked={enabled}
                                disabled={readOnly}
                                onChange={(e) => setEnabled(e.target.checked)}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.emergency_access.enable_help'
                                    defaultMessage='Lets the accounts named here sign in when a provider is down or another policy locks admins out.'
                                />
                            </p>
                        </div>
                    </div>
                </AdminPanel>

                <section aria-label={formatMessage({id: 'admin.emergency_access.accounts_region', defaultMessage: 'Named emergency accounts'})}>
                    <AdminPanel
                        title={
                            <FormattedMessage
                                id='admin.emergency_access.accounts'
                                defaultMessage='Who this policy applies to'
                            />
                        }
                        subtitle={
                            <FormattedMessage
                                id='admin.emergency_access.accounts_subtitle'
                                defaultMessage='Accounts named one by one. No role, group or attribute grants emergency access, not even System Admin. Use accounts kept only for this, each with a password of its own.'
                            />
                        }
                        headerActions={isSystemAdmin ? (
                            <Button
                                emphasis='tertiary'
                                size='small'
                                leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                onClick={() => addInputRef.current?.focus()}
                            >
                                <FormattedMessage
                                    id='admin.emergency_access.add_account'
                                    defaultMessage='Add account'
                                />
                            </Button>
                        ) : undefined}
                    >
                        <table className='AuthConsoleGrid'>
                            <thead>
                                <tr>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.emergency_access.col.account'
                                            defaultMessage='Account'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.emergency_access.col.password'
                                            defaultMessage='Password'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.emergency_access.col.second_step'
                                            defaultMessage='Second step set up'
                                        />
                                    </th>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.emergency_access.col.status'
                                            defaultMessage='Status'
                                        />
                                    </th>
                                    <td className='AuthConsoleGrid__actions'/>
                                </tr>
                            </thead>
                            <tbody>
                                {accounts.map((acc) => (
                                    <tr key={acc.user_id}>
                                        <td className='AuthConsoleGrid__strong'>{`@${acc.username}`}</td>
                                        <td>{acc.has_password ? formatMessage({id: 'admin.emergency_access.password_set', defaultMessage: 'Set'}) : formatMessage({id: 'admin.emergency_access.password_not_set', defaultMessage: 'Not set'})}</td>
                                        <td>{acc.authenticator_app ? mfaLabel(intl, 'totp') : formatMessage({id: 'admin.emergency_access.second_step_none', defaultMessage: 'None set up'})}</td>
                                        <td>
                                            <Tag
                                                label={accountStatus(acc)}
                                                type={acc.ready ? 'success' : 'warning'}
                                                size='small'
                                            />
                                        </td>
                                        <td className='AuthConsoleGrid__actions'>
                                            {!acc.authenticator_app && isSystemAdmin && (
                                                <Button
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    onClick={() => handleIssueSetupLink(acc.user_id)}
                                                >
                                                    <FormattedMessage
                                                        id='admin.emergency_access.issue_setup_link'
                                                        defaultMessage='Create one-time setup link'
                                                    />
                                                </Button>
                                            )}
                                            {isSystemAdmin && (
                                                <Button
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    destructive={true}
                                                    aria-label={formatMessage({id: 'admin.emergency_access.remove_account_label', defaultMessage: 'Remove {username}'}, {username: acc.username})}
                                                    onClick={() => setAccounts((prev) => prev.filter((a) => a.user_id !== acc.user_id))}
                                                >
                                                    <FormattedMessage
                                                        id='admin.emergency_access.remove_account'
                                                        defaultMessage='Remove'
                                                    />
                                                </Button>
                                            )}
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>

                        {isSystemAdmin && (
                            <div className='AuthConsoleAddRow'>
                                <TextInput
                                    ref={addInputRef}
                                    aria-label={formatMessage({id: 'admin.emergency_access.add_username', defaultMessage: 'Username of the account to add'})}
                                    placeholder={formatMessage({id: 'admin.emergency_access.add_username_placeholder', defaultMessage: 'Username'})}
                                    size='small'
                                    value={newUsername}
                                    onChange={(e) => setNewUsername(e.target.value)}
                                />
                            </div>
                        )}

                        <div role='status'>
                            {setupLink && (
                                <SectionNotice
                                    type='info'
                                    title={
                                        <FormattedMessage
                                            id='admin.emergency_access.setup_link_title'
                                            defaultMessage='One-time setup link created'
                                        />
                                    }
                                    description={
                                        <>
                                            <FormattedMessage
                                                id='admin.emergency_access.setup_link_note'
                                                defaultMessage='This one-time link sets up the authenticator app only. It never sets or shows a password and never signs anyone in.'
                                            />
                                            <code
                                                className='AuthConsoleCode'
                                                data-testid='emergency-setup-link-url'
                                            >
                                                {setupLink.link}
                                            </code>
                                        </>
                                    }
                                />
                            )}
                        </div>
                    </AdminPanel>
                </section>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.emergency_access.methods'
                            defaultMessage='Allowed sign-in methods'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.emergency_access.methods_subtitle'
                            defaultMessage='How these accounts sign in. A second step is always required.'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.emergency_access.providers_label'
                                defaultMessage='Sign-in providers'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Checkbox
                                checked={true}
                                disabled={true}
                                readOnly={true}
                            >
                                {providerLabel(intl, 'email')}
                            </Checkbox>
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.emergency_access.providers_help'
                                    defaultMessage='Always allowed, so an identity provider outage never removes this path. It works for these accounts even when signing in with a username and password is turned off.'
                                />
                            </p>
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.emergency_access.second_step_label'
                                defaultMessage='Second steps that count'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Checkbox
                                checked={true}
                                disabled={true}
                                readOnly={true}
                            >
                                {mfaLabel(intl, 'totp')}
                            </Checkbox>
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.emergency_access.second_step_help'
                                    defaultMessage='Each account signs in with its password and a code from its authenticator app.'
                                />
                            </p>
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='emergency-direct-link'
                        >
                            <FormattedMessage
                                id='admin.emergency_access.direct_link'
                                defaultMessage='Direct sign-in link'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='emergency-direct-link'
                                size='small'
                                readOnly={true}
                                value={`${siteUrl.replace(/\/$/, '')}/login/emergency`}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.emergency_access.direct_link_help'
                                    defaultMessage='Not shown on the sign-in page.'
                                />
                            </p>
                        </div>
                    </div>
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.emergency_access.safeguards_title'
                            defaultMessage='What always applies'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.emergency_access.safeguards_subtitle'
                            defaultMessage='Fixed for this policy. These are not settings.'
                        />
                    }
                >
                    <table className='AuthConsoleGrid AuthConsoleSafeTable'>
                        <thead>
                            <tr>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.emergency_access.safeguard.subject'
                                        defaultMessage='Subject'
                                    />
                                </th>
                                <th scope='col'>
                                    <FormattedMessage
                                        id='admin.emergency_access.safeguard.what_happens'
                                        defaultMessage='What happens'
                                    />
                                </th>
                            </tr>
                        </thead>
                        <tbody>
                            {SAFEGUARDS.map((key) => (
                                <tr key={key}>
                                    <td className='AuthConsoleGrid__strong'>{formatMessage(safeguardLabels[key])}</td>
                                    <td>{formatMessage(safeguardDetails[key])}</td>
                                </tr>
                            ))}
                        </tbody>
                    </table>
                </AdminPanel>
            </div>

            <AdminConsoleFooter
                saveLabel={
                    <FormattedMessage
                        id='admin.emergency_access.save'
                        defaultMessage='Save'
                    />
                }
                cancelLabel={
                    <FormattedMessage
                        id='admin.emergency_access.cancel'
                        defaultMessage='Cancel'
                    />
                }
                saveDisabled={readOnly || !accountsLoaded}
                onSave={handleSave}
                onCancel={onBack}
            />
        </div>
    );
}
