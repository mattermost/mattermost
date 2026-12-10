// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {
    AuthenticationPolicy,
    AuthenticationPolicyMode,
    AuthenticationPolicySimulation,
    SessionPolicy,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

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
    onSaved: (policy: AuthenticationPolicy) => void;
    onCancel: () => void;
};

export default function AuthenticationPolicyEditor({
    policy,
    sessionPolicies,
    licensed,
    enterpriseAdvanced,
    onSaved,
    onCancel,
}: Props) {
    const isNew = !policy;
    const isBuiltIn = Boolean(policy?.built_in);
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

    const handleSave = async (e: React.FormEvent) => {
        e.preventDefault();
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
        } catch (err: any) {
            setError(err?.message || 'Failed to save authentication policy');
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
        } catch (err: any) {
            setError(err?.message || 'Simulation failed');
        }
    };

    return (
        <form
            className='AuthenticationPolicyEditor'
            onSubmit={handleSave}
        >
            <h2>
                {isNew ? (
                    <FormattedMessage
                        id='admin.auth_policies.editor.new'
                        defaultMessage='New authentication policy'
                    />
                ) : (
                    policy.name
                )}
            </h2>

            {readOnly && (
                <div
                    role='status'
                    className='alert alert-warning'
                >
                    <FormattedMessage
                        id='admin.auth_policies.editor.option_a_readonly'
                        defaultMessage='Editing is disabled without an Enterprise license. You may still turn off or delete this policy from the list.'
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

            <div>
                <label htmlFor='auth-policy-name'>
                    <FormattedMessage
                        id='admin.auth_policies.editor.name'
                        defaultMessage='Policy name'
                    />
                </label>
                <input
                    id='auth-policy-name'
                    type='text'
                    value={name}
                    disabled={readOnly || isBuiltIn}
                    onChange={(e) => setName(e.target.value)}
                />
            </div>

            <div>
                <label htmlFor='auth-policy-mode'>
                    <FormattedMessage
                        id='admin.auth_policies.editor.mode'
                        defaultMessage='Mode'
                    />
                </label>
                <select
                    id='auth-policy-mode'
                    value={mode}
                    disabled={readOnly}
                    onChange={(e) => setMode(e.target.value as AuthenticationPolicyMode)}
                >
                    <option value='enforced'>{'Enforced'}</option>
                    <option value='report_only'>{'Report-only'}</option>
                    <option value='off'>{'Off'}</option>
                </select>
            </div>

            <div>
                <label htmlFor='auth-policy-roles'>
                    <FormattedMessage
                        id='admin.auth_policies.editor.roles'
                        defaultMessage='Roles (comma-separated)'
                    />
                </label>
                <input
                    id='auth-policy-roles'
                    type='text'
                    value={roles}
                    disabled={readOnly || isBuiltIn}
                    onChange={(e) => setRoles(e.target.value)}
                />
            </div>

            {enterpriseAdvanced && (
                <div>
                    <label htmlFor='auth-policy-attr-expr'>
                        <FormattedMessage
                            id='admin.auth_policies.editor.attr_expr'
                            defaultMessage='Attribute expression'
                        />
                    </label>
                    <input
                        id='auth-policy-attr-expr'
                        type='text'
                        value={attributeExpression}
                        disabled={readOnly || isBuiltIn}
                        onChange={(e) => setAttributeExpression(e.target.value)}
                    />
                </div>
            )}

            <fieldset disabled={readOnly}>
                <legend>
                    <FormattedMessage
                        id='admin.auth_policies.editor.providers'
                        defaultMessage='Allowed sign-in providers'
                    />
                </legend>
                {AVAILABLE_PROVIDERS.map((p) => (
                    <label key={p.id}>
                        <input
                            type='checkbox'
                            checked={allowedProviders.includes(p.id)}
                            onChange={() => toggleProvider(p.id)}
                        />
                        {p.label}
                    </label>
                ))}
                {allowedProviders.length === 1 && (
                    <div
                        role='note'
                        className='alert alert-warning'
                    >
                        <FormattedMessage
                            id='admin.auth_policies.editor.single_provider_warning'
                            defaultMessage='Only one sign-in method is allowed. Users without this method will be refused.'
                        />
                    </div>
                )}
            </fieldset>

            <fieldset disabled={readOnly}>
                <legend>
                    <FormattedMessage
                        id='admin.auth_policies.editor.mfa'
                        defaultMessage='Multi-factor authentication'
                    />
                </legend>
                <label>
                    <input
                        type='checkbox'
                        checked={mfaRequired}
                        onChange={(e) => setMfaRequired(e.target.checked)}
                    />
                    <FormattedMessage
                        id='admin.auth_policies.editor.mfa_required'
                        defaultMessage='Require MFA'
                    />
                </label>
                {mfaRequired && (
                    <div>
                        <label>
                            <input
                                type='checkbox'
                                checked={mfaMethods.includes('totp')}
                                onChange={() => toggleMfaMethod('totp')}
                            />
                            {'Authenticator app (TOTP)'}
                        </label>
                        <label>
                            <input
                                type='checkbox'
                                checked={mfaMethods.includes('provider')}
                                onChange={() => toggleMfaMethod('provider')}
                            />
                            {'Provider MFA'}
                        </label>
                    </div>
                )}
            </fieldset>

            <div>
                <label htmlFor='auth-policy-session-policy'>
                    <FormattedMessage
                        id='admin.auth_policies.editor.session_policy'
                        defaultMessage='Session policy'
                    />
                </label>
                <select
                    id='auth-policy-session-policy'
                    value={sessionPolicyId}
                    disabled={readOnly}
                    onChange={(e) => setSessionPolicyId(e.target.value)}
                >
                    <option value=''>{'Default'}</option>
                    {sessionPolicies.map((sp) => (
                        <option
                            key={sp.id}
                            value={sp.id}
                        >
                            {sp.name}
                        </option>
                    ))}
                </select>
                {selectedSessionPolicy && (
                    <div data-testid='session-policy-summary'>
                        {`Web: ${selectedSessionPolicy.web_length_hours ?? 'default'}h, Mobile: ${selectedSessionPolicy.mobile_length_hours ?? 'default'}h`}
                    </div>
                )}
            </div>

            <section aria-label='Test with users'>
                <h3>
                    <FormattedMessage
                        id='admin.auth_policies.editor.test_with_users'
                        defaultMessage='Test with users'
                    />
                </h3>
                <input
                    aria-label='User IDs to test'
                    type='text'
                    value={simUserIds}
                    onChange={(e) => setSimUserIds(e.target.value)}
                />
                <button
                    type='button'
                    onClick={handleSimulate}
                >
                    <FormattedMessage
                        id='admin.auth_policies.editor.run_test'
                        defaultMessage='Test'
                    />
                </button>
                {simResult && (
                    <ul data-testid='simulation-results'>
                        {simResult.users.map((u) => (
                            <li key={u.user_id}>
                                {`${u.user_id}: ${u.verdict?.refusal || u.verdict?.policy_id || 'no verdict'}`}
                            </li>
                        ))}
                    </ul>
                )}
            </section>

            <div>
                <button
                    type='submit'
                    disabled={readOnly}
                >
                    <FormattedMessage
                        id='admin.auth_policies.editor.save'
                        defaultMessage='Save'
                    />
                </button>
                <button
                    type='button'
                    onClick={onCancel}
                >
                    <FormattedMessage
                        id='admin.auth_policies.editor.cancel'
                        defaultMessage='Cancel'
                    />
                </button>
            </div>
        </form>
    );
}
