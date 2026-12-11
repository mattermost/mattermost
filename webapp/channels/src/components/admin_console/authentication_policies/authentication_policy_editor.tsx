// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleFooter} from '@mattermost/compass-ui/components/admin-console-footer';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {SegmentedControl} from '@mattermost/compass-ui/components/segmented-control';
import {Select} from '@mattermost/compass-ui/components/select';
import {Switch} from '@mattermost/compass-ui/components/switch';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    AuthenticationPolicy,
    AuthenticationPolicyMode,
    AuthenticationPolicySimulation,
    SessionPolicy,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import './auth_console.scss';

const AVAILABLE_PROVIDERS = [
    {id: 'email', label: 'Username and password'},
    {id: 'ldap', label: 'AD/LDAP'},
    {id: 'saml', label: 'SAML 2.0'},
    {id: 'openid', label: 'OpenID Connect'},
    {id: 'gitlab', label: 'GitLab'},
    {id: 'google', label: 'Google'},
    {id: 'office365', label: 'Office 365'},
];

type Props = {
    policy?: AuthenticationPolicy;
    sessionPolicies: SessionPolicy[];
    licensed: boolean;
    enterpriseAdvanced: boolean;
    banner?: React.ReactNode;
    onSaved: (policy: AuthenticationPolicy) => void;
    onCancel: () => void;
};

export default function AuthenticationPolicyEditor({
    policy,
    sessionPolicies,
    licensed,
    enterpriseAdvanced,
    banner,
    onSaved,
    onCancel,
}: Props) {
    const {formatMessage} = useIntl();
    const isNew = !policy;
    const isBuiltIn = Boolean(policy?.built_in);
    const isDefaultBuiltIn = policy?.built_in === 'default';
    const readOnly = !licensed && !isBuiltIn;

    const [name, setName] = useState(policy?.name ?? '');
    const [mode, setMode] = useState<AuthenticationPolicyMode>(policy?.mode ?? 'report_only');
    const [roles, setRoles] = useState((policy?.roles ?? []).join(', '));
    const [attributeExpression, setAttributeExpression] = useState(policy?.attribute_expression ?? '');
    const [allowedProviders, setAllowedProviders] = useState<string[]>(policy?.allowed_provider_ids ?? ['email']);
    const [mfaRequired, setMfaRequired] = useState(policy?.mfa_required ?? false);
    const [mfaMethods, setMfaMethods] = useState<string[]>(policy?.mfa_methods ?? ['totp']);
    const [sessionPolicyId, setSessionPolicyId] = useState(policy?.session_policy_id ?? '');
    const [error, setError] = useState<string | null>(null);

    const [simUserIds, setSimUserIds] = useState('');
    const [simResult, setSimResult] = useState<AuthenticationPolicySimulation | null>(null);

    const selectedSessionPolicy = sessionPolicies.find((sp) => sp.id === sessionPolicyId);

    const toggleProvider = (id: string) => {
        setAllowedProviders((prev) => (prev.includes(id) ? prev.filter((p) => p !== id) : [...prev, id]));
    };

    const toggleMfaMethod = (id: string) => {
        setMfaMethods((prev) => (prev.includes(id) ? prev.filter((m) => m !== id) : [...prev, id]));
    };

    const handleSave = async () => {
        setError(null);
        const payload: Partial<AuthenticationPolicy> = {
            name,
            mode,
            roles: roles.split(',').map((r) => r.trim()).filter(Boolean),
            attribute_expression: enterpriseAdvanced ? attributeExpression : '',
            allowed_provider_ids: allowedProviders,
            mfa_required: mfaRequired,
            mfa_methods: mfaRequired ? mfaMethods : [],
            session_policy_id: sessionPolicyId || undefined,
        };
        try {
            const saved = isNew ?
                await Client4.createAuthenticationPolicy(payload) :
                await Client4.updateAuthenticationPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to save authentication policy');
        }
    };

    const handleSimulate = async () => {
        const userIds = simUserIds.split(',').map((u) => u.trim()).filter(Boolean);
        if (userIds.length === 0) {
            return;
        }
        try {
            const res = await Client4.simulateAuthenticationPolicies({user_ids: userIds});
            setSimResult(res);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Simulation failed');
        }
    };

    const sessionOptions = [
        {value: '__default__', label: formatMessage({id: 'admin.auth_policies.editor.session_default', defaultMessage: 'Built in (Default)'})},
        ...sessionPolicies.map((sp) => ({value: sp.id, label: sp.name})),
    ];

    return (
        <div className='AuthConsolePage AuthenticationPolicyEditor'>
            <AdminConsoleHeader
                title={isNew ? (
                    <FormattedMessage
                        id='admin.auth_policies.editor.new'
                        defaultMessage='New authentication policy'
                    />
                ) : policy.name}
                showBack={true}
                ariaLabelBack={formatMessage({id: 'admin.auth_policies.back', defaultMessage: 'Back to authentication policies'})}
                onBackClick={onCancel}
            />

            <div className='AuthConsolePage__content'>
                {banner}

                {readOnly && (
                    <SectionNotice
                        role='status'
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.editor.option_a_title'
                                defaultMessage='Read-only mode'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.auth_policies.editor.option_a_readonly'
                                defaultMessage='Editing is disabled without an Enterprise license. You may still turn off or delete this policy from the list.'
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
                                id='admin.auth_policies.editor.error_title'
                                defaultMessage='Error'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.details'
                            defaultMessage='Policy details'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='auth-policy-name'
                        >
                            <FormattedMessage
                                id='admin.auth_policies.editor.name'
                                defaultMessage='Policy name'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='auth-policy-name'
                                size='small'
                                value={name}
                                disabled={readOnly || isBuiltIn}
                                onChange={(e) => setName(e.target.value)}
                            />
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.auth_policies.editor.mode'
                                defaultMessage='Mode'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <SegmentedControl
                                role='radiogroup'
                                aria-label={formatMessage({id: 'admin.auth_policies.editor.mode', defaultMessage: 'Mode'})}
                                size='small'
                                value={mode}
                                onChange={(key) => setMode(key as AuthenticationPolicyMode)}
                                options={[
                                    {key: 'enforced', label: formatMessage({id: 'admin.auth_policies.editor.mode.enforce', defaultMessage: 'Enforce'}), disabled: readOnly},
                                    {key: 'report_only', label: formatMessage({id: 'admin.auth_policies.editor.mode.report_only', defaultMessage: 'Report only'}), disabled: readOnly},
                                    {key: 'off', label: formatMessage({id: 'admin.auth_policies.editor.mode.off', defaultMessage: 'Off'}), disabled: readOnly},
                                ]}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.mode_help'
                                    defaultMessage='Report only records what the policy would do without changing how anyone signs in.'
                                />
                            </p>
                        </div>
                    </div>
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.who_title'
                            defaultMessage='Who this policy applies to'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.auth_policies.editor.who_subtitle'
                            defaultMessage='Select roles and attributes that people must have for this policy.'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='auth-policy-roles'
                        >
                            <FormattedMessage
                                id='admin.auth_policies.editor.roles'
                                defaultMessage='Roles (comma-separated)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='auth-policy-roles'
                                size='small'
                                value={roles}
                                disabled={readOnly || isBuiltIn}
                                onChange={(e) => setRoles(e.target.value)}
                            />
                        </div>
                    </div>

                    {enterpriseAdvanced && (
                        <div className='AuthConsoleSetting'>
                            <label
                                className='AuthConsoleSetting__label'
                                htmlFor='auth-policy-attr-expr'
                            >
                                <FormattedMessage
                                    id='admin.auth_policies.editor.attr_expr'
                                    defaultMessage='Attribute expression'
                                />
                            </label>
                            <div className='AuthConsoleSetting__control'>
                                <TextInput
                                    id='auth-policy-attr-expr'
                                    size='small'
                                    value={attributeExpression}
                                    disabled={readOnly || isBuiltIn}
                                    onChange={(e) => setAttributeExpression(e.target.value)}
                                />
                            </div>
                        </div>
                    )}
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.providers'
                            defaultMessage='Allowed sign-in providers'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.auth_policies.editor.providers_label'
                                defaultMessage='Sign-in providers'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            {isDefaultBuiltIn && allowedProviders.length === 0 ? (
                                <>
                                    <div data-testid='default-all-providers'>
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.all_enabled_providers'
                                            defaultMessage='All enabled providers'
                                        />
                                    </div>
                                    <p className='AuthConsoleSetting__help'>
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.all_enabled_providers_help'
                                            defaultMessage='The built-in Default policy allows every sign-in provider enabled on this server.'
                                        />
                                    </p>
                                </>
                            ) : (
                                <>
                                    <div className='AuthConsoleCheckList'>
                                        {AVAILABLE_PROVIDERS.map((p) => (
                                            <Checkbox
                                                key={p.id}
                                                checked={allowedProviders.includes(p.id)}
                                                disabled={readOnly}
                                                onChange={() => toggleProvider(p.id)}
                                            >
                                                {p.label}
                                            </Checkbox>
                                        ))}
                                    </div>
                                    <p className='AuthConsoleSetting__help'>
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.providers_help'
                                            defaultMessage='Signing in with any other provider is refused, with a message naming these. A provider turned on later is not added to this list.'
                                        />
                                    </p>
                                </>
                            )}
                        </div>
                    </div>

                    {allowedProviders.length === 1 && (
                        <SectionNotice
                            role='note'
                            type='warning'
                            title={
                                <FormattedMessage
                                    id='admin.auth_policies.editor.single_provider_title'
                                    defaultMessage='Single sign-in provider selected'
                                />
                            }
                            description={
                                <FormattedMessage
                                    id='admin.auth_policies.editor.single_provider_warning'
                                    defaultMessage='Only one sign-in method is allowed. Users without this method will be refused.'
                                />
                            }
                        />
                    )}
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.mfa'
                            defaultMessage='Multi-factor authentication'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.auth_policies.editor.mfa_subtitle'
                            defaultMessage='Whether people need a second step at sign-in, and which methods count.'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.auth_policies.editor.mfa_required'
                                defaultMessage='Require MFA'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Switch
                                aria-label={formatMessage({id: 'admin.auth_policies.editor.mfa_required', defaultMessage: 'Require MFA'})}
                                size='small'
                                checked={mfaRequired}
                                disabled={readOnly}
                                onChange={(e) => setMfaRequired(e.target.checked)}
                            />
                        </div>
                    </div>

                    {mfaRequired && (
                        <div className='AuthConsoleSetting'>
                            <div className='AuthConsoleSetting__label'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.mfa_methods'
                                    defaultMessage='Methods that count'
                                />
                            </div>
                            <div className='AuthConsoleSetting__control'>
                                <div className='AuthConsoleCheckList'>
                                    <Checkbox
                                        checked={mfaMethods.includes('totp')}
                                        disabled={readOnly}
                                        onChange={() => toggleMfaMethod('totp')}
                                    >
                                        {'Authenticator app (TOTP)'}
                                    </Checkbox>
                                    <Checkbox
                                        checked={mfaMethods.includes('provider')}
                                        disabled={readOnly}
                                        onChange={() => toggleMfaMethod('provider')}
                                    >
                                        {'Provider MFA'}
                                    </Checkbox>
                                </div>
                                <p className='AuthConsoleSetting__help'>
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.mfa_methods_help'
                                        defaultMessage='People are asked for one of the selected methods that they have set up.'
                                    />
                                </p>
                            </div>
                        </div>
                    )}
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.session_policy'
                            defaultMessage='Session policy'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.auth_policies.editor.session_policy_subtitle'
                            defaultMessage='How long these sessions last and what they may do. One session policy per authentication policy.'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.auth_policies.editor.session_policy'
                                defaultMessage='Session policy'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Select
                                id='auth-policy-session-policy'
                                aria-label={formatMessage({id: 'admin.auth_policies.editor.session_policy', defaultMessage: 'Session policy'})}
                                size='small'
                                value={sessionPolicyId || '__default__'}
                                disabled={readOnly}
                                options={sessionOptions}
                                onChange={(val) => setSessionPolicyId(val === '__default__' ? '' : val)}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.session_policy_help'
                                    defaultMessage='Choose Built in to use the Default session policy, or Single sign-on for people who signed in through single sign-on.'
                                />
                            </p>
                        </div>
                    </div>

                    {selectedSessionPolicy && (
                        <table
                            className='AuthConsoleGrid'
                            data-testid='session-policy-summary'
                        >
                            <thead>
                                <tr>
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.session_setting'
                                            defaultMessage='Setting'
                                        />
                                    </th>
                                    <th scope='col'>{selectedSessionPolicy.name}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr>
                                    <td>{'Session length, web browser'}</td>
                                    <td>{`Web: ${selectedSessionPolicy.web_length_hours ?? 'default'}h`}</td>
                                </tr>
                                <tr>
                                    <td>{'Session length, mobile app'}</td>
                                    <td>{`Mobile: ${selectedSessionPolicy.mobile_length_hours ?? 'default'}h`}</td>
                                </tr>
                                <tr>
                                    <td>{'Idle timeout'}</td>
                                    <td>{selectedSessionPolicy.idle_timeout_minutes ? `${selectedSessionPolicy.idle_timeout_minutes} minutes` : 'Not used'}</td>
                                </tr>
                                <tr>
                                    <td>{'Maximum concurrent sessions'}</td>
                                    <td>{selectedSessionPolicy.max_concurrent_sessions ? String(selectedSessionPolicy.max_concurrent_sessions) : 'No limit'}</td>
                                </tr>
                            </tbody>
                        </table>
                    )}
                </AdminPanel>

                <section aria-label='Test with users'>
                    <AdminPanel
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.editor.test_with_users'
                                defaultMessage='Test with users'
                            />
                        }
                        subtitle={
                            <FormattedMessage
                                id='admin.auth_policies.editor.test_with_users_subtitle'
                                defaultMessage='Enter user IDs (comma-separated) to preview which policy decides for them.'
                            />
                        }
                    >
                        <div className='AuthConsoleSimBar'>
                            <TextInput
                                aria-label={formatMessage({id: 'admin.auth_policies.editor.user_ids_label', defaultMessage: 'User IDs to test'})}
                                size='small'
                                value={simUserIds}
                                onChange={(e) => setSimUserIds(e.target.value)}
                            />
                            <Button
                                emphasis='tertiary'
                                size='small'
                                onClick={handleSimulate}
                            >
                                <FormattedMessage
                                    id='admin.auth_policies.editor.run_test'
                                    defaultMessage='Test'
                                />
                            </Button>
                        </div>

                        {simResult && (
                            <ul data-testid='simulation-results'>
                                {simResult.users.map((u) => (
                                    <li key={u.user_id}>
                                        {`${u.user_id}: ${u.verdict?.refusal || u.verdict?.policy_id || 'no verdict'}`}
                                    </li>
                                ))}
                            </ul>
                        )}
                    </AdminPanel>
                </section>
            </div>

            <AdminConsoleFooter
                saveLabel={
                    <FormattedMessage
                        id='admin.auth_policies.editor.save'
                        defaultMessage='Save'
                    />
                }
                cancelLabel={
                    <FormattedMessage
                        id='admin.auth_policies.editor.cancel'
                        defaultMessage='Cancel'
                    />
                }
                saveDisabled={readOnly}
                onSave={handleSave}
                onCancel={onCancel}
            />
        </div>
    );
}
