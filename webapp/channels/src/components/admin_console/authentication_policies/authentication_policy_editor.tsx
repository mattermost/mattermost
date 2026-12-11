// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {CloseIcon, PlusIcon, TrashCanOutlineIcon} from '@mattermost/compass-icons/components';
import {AdminConsoleFooter} from '@mattermost/compass-ui/components/admin-console-footer';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {Button} from '@mattermost/compass-ui/components/button';
import {Checkbox} from '@mattermost/compass-ui/components/checkbox';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {SegmentedControl} from '@mattermost/compass-ui/components/segmented-control';
import {Select} from '@mattermost/compass-ui/components/select';
import {Switch} from '@mattermost/compass-ui/components/switch';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    AuthenticationPolicy,
    AuthenticationPolicyCondition,
    AuthenticationPolicyIfNoMethod,
    AuthenticationPolicyMode,
    AuthenticationPolicyOutcomeType,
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
    {id: 'magic_link', label: 'Guest magic link'},
];

type WhoRule = {
    id: string;
    field: 'role' | 'attribute';
    operator: 'is' | 'is_not';
    value: string;
};

type ExtraConditionRow = {
    id: string;
    field: 'ip' | 'client';
    operator: 'in' | 'not_in';
    value: string;
    outcome: AuthenticationPolicyOutcomeType;
};

type Props = {
    policy?: AuthenticationPolicy;
    sessionPolicies: SessionPolicy[];
    licensed: boolean;
    enterpriseAdvanced: boolean;
    banner?: React.ReactNode;
    onSaved: (policy: AuthenticationPolicy) => void;
    onCancel: () => void;
};

function getSessionHours(sp: SessionPolicy, key: 'web' | 'desktop' | 'mobile'): number | undefined {
    if (key === 'web') {
        const v = sp.max_length_web_hours ?? sp.web_length_hours;
        return v === null ? undefined : v;
    }
    if (key === 'desktop') {
        const v = sp.max_length_desktop_hours ?? sp.desktop_length_hours;
        return v === null ? undefined : v;
    }
    const v = sp.max_length_mobile_hours ?? sp.mobile_length_hours;
    return v === null ? undefined : v;
}

function formatDurationHours(hours?: number | null): string {
    if (hours === undefined || hours === null) {
        return '-';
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

function compileWhoExpression(rules: WhoRule[]): string {
    const parts: string[] = [];
    for (const r of rules) {
        const val = r.value.trim();
        if (!val) {
            continue;
        }
        if (r.field === 'role') {
            const expr = `user.roles.contains("${val}")`;
            parts.push(r.operator === 'is_not' ? `!${expr}` : expr);
        } else {
            parts.push(r.operator === 'is_not' ? `!(${val})` : val);
        }
    }
    return parts.join(' && ');
}

function compileExtraConditions(rows: ExtraConditionRow[]): AuthenticationPolicyCondition[] {
    const result: AuthenticationPolicyCondition[] = [];
    for (const row of rows) {
        const val = row.value.trim();
        if (!val) {
            continue;
        }
        let expression = '';
        if (row.field === 'ip') {
            expression = row.operator === 'not_in' ? `!inCIDR(request.ip, "${val}")` : `inCIDR(request.ip, "${val}")`;
        } else {
            expression = row.operator === 'not_in' ? `request.client_type != "${val}"` : `request.client_type == "${val}"`;
        }
        result.push({expression, outcome: row.outcome});
    }
    return result;
}

function initialExtraRows(policy?: AuthenticationPolicy): ExtraConditionRow[] {
    return (policy?.extra_conditions ?? []).map((cond, idx) => {
        const expr = cond.expression ?? '';
        const isNot = expr.startsWith('!') || expr.includes('!=');
        const isClient = expr.includes('client_type');
        const quoted = expr.match(/"([^"]+)"/)?.[1] ?? expr;
        return {
            id: `cond-${idx}`,
            field: isClient ? 'client' : 'ip',
            operator: isNot ? 'not_in' : 'in',
            value: quoted,
            outcome: cond.outcome,
        };
    });
}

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
    const [advancedWho, setAdvancedWho] = useState(Boolean(policy?.who || policy?.attribute_expression));
    const [whoRules, setWhoRules] = useState<WhoRule[]>(() => {
        if (policy?.roles?.length) {
            return policy.roles.map((r, i) => ({id: `role-${i}`, field: 'role', operator: 'is', value: r}));
        }
        return [{id: 'rule-0', field: 'role', operator: 'is', value: ''}];
    });
    const [roles, setRoles] = useState((policy?.roles ?? []).join(', '));
    const [attributeExpression, setAttributeExpression] = useState(policy?.who ?? policy?.attribute_expression ?? '');
    const [extraRows, setExtraRows] = useState<ExtraConditionRow[]>(() => initialExtraRows(policy));
    const [allowedProviders, setAllowedProviders] = useState<string[]>(policy?.allowed_provider_ids ?? ['email']);
    const [showProviderPicker, setShowProviderPicker] = useState(false);
    const [mfaRequired, setMfaRequired] = useState(policy?.mfa_required ?? false);
    const [mfaMethods, setMfaMethods] = useState<string[]>(policy?.mfa_methods ?? ['totp']);
    const [ifNoMethod, setIfNoMethod] = useState<AuthenticationPolicyIfNoMethod>(policy?.if_no_method ?? 'set_up');
    const [sessionPolicyId, setSessionPolicyId] = useState(policy?.session_policy_id ?? '');
    const [error, setError] = useState<string | null>(null);

    const [showSimulation, setShowSimulation] = useState(false);
    const [simUserIds, setSimUserIds] = useState('');
    const [simResult, setSimResult] = useState<AuthenticationPolicySimulation | null>(null);

    const selectedSessionPolicy = sessionPolicies.find((sp) => sp.id === sessionPolicyId);

    const addProvider = (id: string) => {
        setAllowedProviders((prev) => (prev.includes(id) ? prev : [...prev, id]));
        setShowProviderPicker(false);
    };

    const removeProvider = (id: string) => {
        setAllowedProviders((prev) => prev.filter((p) => p !== id));
    };

    const toggleMfaMethod = (id: string) => {
        setMfaMethods((prev) => (prev.includes(id) ? prev.filter((m) => m !== id) : [...prev, id]));
    };

    const handleSave = async () => {
        setError(null);
        const compiledWho = advancedWho ? attributeExpression.trim() : compileWhoExpression(whoRules);
        const roleList = advancedWho ? roles.split(',').map((s) => s.trim()).filter(Boolean) : whoRules.filter((r) => r.field === 'role' && r.value.trim()).map((r) => r.value.trim());

        const payload: Partial<AuthenticationPolicy> = {
            id: policy?.id,
            name: name.trim(),
            mode,
            who: compiledWho || undefined,
            roles: roleList.length > 0 ? roleList : undefined,
            attribute_expression: enterpriseAdvanced && compiledWho ? compiledWho : undefined,
            extra_conditions: enterpriseAdvanced ? compileExtraConditions(extraRows) : undefined,
            allowed_provider_ids: allowedProviders,
            mfa_required: mfaRequired,
            mfa_methods: mfaRequired ? mfaMethods : [],
            if_no_method: mfaRequired ? ifNoMethod : undefined,
            session_policy_id: sessionPolicyId || undefined,
        };
        try {
            const saved = isNew ? await Client4.createAuthenticationPolicy(payload) : await Client4.updateAuthenticationPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to save authentication policy');
        }
    };

    const handleSimulate = async () => {
        const ids = simUserIds.split(',').map((s) => s.trim()).filter(Boolean);
        if (ids.length === 0) {
            return;
        }
        try {
            const res = await Client4.simulateAuthenticationPolicies({user_ids: ids});
            setSimResult(res);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Simulation failed');
        }
    };

    const sessionOptions = [
        {value: '__default__', label: formatMessage({id: 'admin.auth_policies.editor.session_default', defaultMessage: 'Built in (Default)'})},
        ...sessionPolicies.map((sp) => ({value: sp.id, label: sp.name})),
    ];

    const ifNoMethodOptions = [
        {value: 'set_up', label: formatMessage({id: 'admin.auth_policies.editor.if_no_method.set_up', defaultMessage: 'Ask them to set up an authenticator app at sign-in'})},
        {value: 'refuse', label: formatMessage({id: 'admin.auth_policies.editor.if_no_method.refuse', defaultMessage: 'Refuse the sign-in'})},
    ];

    const whoFieldOptions = [
        {value: 'role', label: formatMessage({id: 'admin.auth_policies.editor.who_field.role', defaultMessage: 'Role'})},
        ...(enterpriseAdvanced ? [{value: 'attribute', label: formatMessage({id: 'admin.auth_policies.editor.who_field.attribute', defaultMessage: 'User attribute'})}] : []),
    ];

    const whoOperatorOptions = [
        {value: 'is', label: formatMessage({id: 'admin.auth_policies.editor.who_op.is', defaultMessage: 'is'})},
        {value: 'is_not', label: formatMessage({id: 'admin.auth_policies.editor.who_op.is_not', defaultMessage: 'is not'})},
    ];

    const extraFieldOptions = [
        {value: 'ip', label: formatMessage({id: 'admin.auth_policies.editor.extra_field.ip', defaultMessage: 'IP address'})},
        {value: 'client', label: formatMessage({id: 'admin.auth_policies.editor.extra_field.client', defaultMessage: 'Client type'})},
    ];

    const extraOperatorOptions = [
        {value: 'in', label: formatMessage({id: 'admin.auth_policies.editor.extra_op.in', defaultMessage: 'is in'})},
        {value: 'not_in', label: formatMessage({id: 'admin.auth_policies.editor.extra_op.not_in', defaultMessage: 'is not in'})},
    ];

    const extraOutcomeOptions = [
        {value: 'refuse', label: formatMessage({id: 'admin.auth_policies.editor.extra_outcome.refuse', defaultMessage: 'Refuse the sign-in'})},
        {value: 'require_mfa', label: formatMessage({id: 'admin.auth_policies.editor.extra_outcome.require_mfa', defaultMessage: 'Require MFA'})},
    ];

    const unselectedProviders = AVAILABLE_PROVIDERS.filter((p) => !allowedProviders.includes(p.id));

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
                        type='info'
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.editor.readonly_title'
                                defaultMessage='Read-only view'
                            />
                        }
                        description={
                            <FormattedMessage
                                id='admin.auth_policies.editor.readonly'
                                defaultMessage='This policy is read-only without an Enterprise license.'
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
                                defaultMessage='Could not save policy'
                            />
                        }
                        description={error}
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.details_title'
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
                    subtitle={isDefaultBuiltIn ? undefined : (
                        <FormattedMessage
                            id='admin.auth_policies.editor.who_subtitle'
                            defaultMessage='Select attributes and values that people must have for this policy.'
                        />
                    )}
                    headerActions={
                        <Button
                            emphasis='tertiary'
                            size='small'
                            onClick={() => setShowSimulation((prev) => !prev)}
                        >
                            <FormattedMessage
                                id='admin.auth_policies.editor.test_users'
                                defaultMessage='Test with users'
                            />
                        </Button>
                    }
                >
                    {isDefaultBuiltIn && (
                        <div className='AuthConsoleSetting'>
                            <div className='AuthConsoleSetting__label'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.applies_to_label'
                                    defaultMessage='Applies to'
                                />
                            </div>
                            <div className='AuthConsoleSetting__control'>
                                <div data-testid='default-who-everyone-else'>
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.everyone_else'
                                        defaultMessage='Everyone else'
                                    />
                                </div>
                                <p className='AuthConsoleSetting__help'>
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.everyone_else_help'
                                        defaultMessage='Default is always last and applies to anyone not matched by a policy above.'
                                    />
                                </p>
                            </div>
                        </div>
                    )}

                    {!isDefaultBuiltIn && (advancedWho ? (
                        <>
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
                                        disabled={readOnly}
                                        onChange={(e) => setRoles(e.target.value)}
                                    />
                                </div>
                            </div>

                            {enterpriseAdvanced && (
                                <div className='AuthConsoleSetting'>
                                    <label
                                        className='AuthConsoleSetting__label'
                                        htmlFor='auth-policy-expr'
                                    >
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.attr_expr'
                                            defaultMessage='Attribute expression'
                                        />
                                    </label>
                                    <div className='AuthConsoleSetting__control'>
                                        <TextInput
                                            id='auth-policy-expr'
                                            size='small'
                                            value={attributeExpression}
                                            disabled={readOnly}
                                            onChange={(e) => setAttributeExpression(e.target.value)}
                                        />
                                    </div>
                                </div>
                            )}

                            <div className='AuthConsoleRuleFooter'>
                                <span/>
                                <Button
                                    emphasis='link'
                                    size='small'
                                    onClick={() => setAdvancedWho(false)}
                                >
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.switch_simple'
                                        defaultMessage='Switch to simple mode'
                                    />
                                </Button>
                            </div>
                        </>
                    ) : (
                        <>
                            <div className='AuthConsoleRuleList'>
                                {whoRules.map((rule) => (
                                    <div
                                        key={rule.id}
                                        className='AuthConsoleRuleRow'
                                    >
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.who_field_label', defaultMessage: 'Attribute field'})}
                                            size='small'
                                            value={rule.field}
                                            options={whoFieldOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setWhoRules((prev) => prev.map((r) => (r.id === rule.id ? {...r, field: val as 'role' | 'attribute'} : r)))}
                                        />
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.who_op_label', defaultMessage: 'Operator'})}
                                            size='small'
                                            value={rule.operator}
                                            options={whoOperatorOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setWhoRules((prev) => prev.map((r) => (r.id === rule.id ? {...r, operator: val as 'is' | 'is_not'} : r)))}
                                        />
                                        <TextInput
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.who_value_label', defaultMessage: 'Attribute value'})}
                                            size='small'
                                            placeholder={rule.field === 'role' ? 'system_admin' : 'user.attributes.Dept == "Eng"'}
                                            value={rule.value}
                                            disabled={readOnly}
                                            onChange={(e) => setWhoRules((prev) => prev.map((r) => (r.id === rule.id ? {...r, value: e.target.value} : r)))}
                                        />
                                        <IconButton
                                            icon={<Icon glyph={<TrashCanOutlineIcon/>}/>}
                                            size='small'
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.remove_rule', defaultMessage: 'Remove attribute'})}
                                            disabled={readOnly || whoRules.length <= 1}
                                            onClick={() => setWhoRules((prev) => prev.filter((r) => r.id !== rule.id))}
                                        />
                                    </div>
                                ))}
                            </div>
                            <div className='AuthConsoleRuleFooter'>
                                <Button
                                    emphasis='tertiary'
                                    size='small'
                                    leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                    disabled={readOnly}
                                    onClick={() => setWhoRules((prev) => [...prev, {id: `rule-${Date.now()}`, field: 'role', operator: 'is', value: ''}])}
                                >
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.add_attribute'
                                        defaultMessage='Add attribute'
                                    />
                                </Button>
                                <Button
                                    emphasis='link'
                                    size='small'
                                    onClick={() => setAdvancedWho(true)}
                                >
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.switch_advanced'
                                        defaultMessage='Switch to advanced mode'
                                    />
                                </Button>
                            </div>
                        </>
                    ))}

                    {showSimulation && (
                        <div className='AuthConsoleSetting--compact'>
                            <div className='AuthConsoleSimBar'>
                                <TextInput
                                    aria-label={formatMessage({id: 'admin.auth_policies.editor.sim_users', defaultMessage: 'User IDs to test'})}
                                    placeholder={formatMessage({id: 'admin.auth_policies.editor.sim_placeholder', defaultMessage: 'user-id-1, user-id-2'})}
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
                                        id='admin.auth_policies.editor.run_sim'
                                        defaultMessage='Test'
                                    />
                                </Button>
                            </div>

                            {simResult && (
                                <ul
                                    data-testid='simulation-results'
                                    className='AuthConsoleCheckList'
                                >
                                    {simResult.users.map((u) => (
                                        <li key={u.user_id}>
                                            {`${u.user_id}: ${u.verdict?.policy_id ?? 'none'}`}
                                        </li>
                                    ))}
                                </ul>
                            )}
                        </div>
                    )}
                </AdminPanel>

                {enterpriseAdvanced && !isBuiltIn && (
                    <AdminPanel
                        title={
                            <FormattedMessage
                                id='admin.auth_policies.editor.extra_title'
                                defaultMessage='Extra conditions'
                            />
                        }
                        subtitle={
                            <FormattedMessage
                                id='admin.auth_policies.editor.extra_subtitle'
                                defaultMessage='Optional. A condition can require MFA or refuse the sign-in. It never moves a person to another policy.'
                            />
                        }
                    >
                        {extraRows.length > 0 && (
                            <div className='AuthConsoleRuleList'>
                                {extraRows.map((row) => (
                                    <div
                                        key={row.id}
                                        className='AuthConsoleRuleRow AuthConsoleRuleRow--extra'
                                    >
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_field_label', defaultMessage: 'Condition field'})}
                                            size='small'
                                            value={row.field}
                                            options={extraFieldOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setExtraRows((prev) => prev.map((r) => (r.id === row.id ? {...r, field: val as 'ip' | 'client'} : r)))}
                                        />
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_op_label', defaultMessage: 'Condition operator'})}
                                            size='small'
                                            value={row.operator}
                                            options={extraOperatorOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setExtraRows((prev) => prev.map((r) => (r.id === row.id ? {...r, operator: val as 'in' | 'not_in'} : r)))}
                                        />
                                        <TextInput
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_value_label', defaultMessage: 'Condition value'})}
                                            size='small'
                                            placeholder={row.field === 'ip' ? '10.0.0.0/8' : 'mobile'}
                                            value={row.value}
                                            disabled={readOnly}
                                            onChange={(e) => setExtraRows((prev) => prev.map((r) => (r.id === row.id ? {...r, value: e.target.value} : r)))}
                                        />
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_outcome_label', defaultMessage: 'Condition action'})}
                                            size='small'
                                            value={row.outcome}
                                            options={extraOutcomeOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setExtraRows((prev) => prev.map((r) => (r.id === row.id ? {...r, outcome: val as AuthenticationPolicyOutcomeType} : r)))}
                                        />
                                        <IconButton
                                            icon={<Icon glyph={<TrashCanOutlineIcon/>}/>}
                                            size='small'
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.remove_condition', defaultMessage: 'Remove condition'})}
                                            disabled={readOnly}
                                            onClick={() => setExtraRows((prev) => prev.filter((r) => r.id !== row.id))}
                                        />
                                    </div>
                                ))}
                            </div>
                        )}
                        <div className='AuthConsoleRuleFooter'>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                disabled={readOnly}
                                onClick={() => setExtraRows((prev) => [...prev, {id: `cond-${Date.now()}`, field: 'ip', operator: 'not_in', value: '', outcome: 'refuse'}])}
                            >
                                <FormattedMessage
                                    id='admin.auth_policies.editor.add_condition'
                                    defaultMessage='Add condition'
                                />
                            </Button>
                        </div>
                    </AdminPanel>
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.auth_policies.editor.providers'
                            defaultMessage='Sign-in providers'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.auth_policies.editor.providers_label'
                                defaultMessage='Allowed sign-in providers'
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
                                    <div className='AuthConsoleProviderChips'>
                                        {allowedProviders.map((pid) => {
                                            const meta = AVAILABLE_PROVIDERS.find((p) => p.id === pid);
                                            const label = meta?.label ?? pid;
                                            return (
                                                <span
                                                    key={pid}
                                                    className='AuthConsoleProviderChip'
                                                >
                                                    <span>{label}</span>
                                                    {!readOnly && (
                                                        <IconButton
                                                            icon={<Icon glyph={<CloseIcon/>}/>}
                                                            size='x-small'
                                                            aria-label={formatMessage(
                                                                {id: 'admin.auth_policies.editor.remove_provider', defaultMessage: 'Remove {provider}'},
                                                                {provider: label},
                                                            )}
                                                            onClick={() => removeProvider(pid)}
                                                        />
                                                    )}
                                                </span>
                                            );
                                        })}
                                        {!readOnly && unselectedProviders.length > 0 && (
                                            <Button
                                                emphasis='tertiary'
                                                size='x-small'
                                                leadingIcon={<Icon glyph={<PlusIcon/>}/>}
                                                onClick={() => setShowProviderPicker((prev) => !prev)}
                                            >
                                                <FormattedMessage
                                                    id='admin.auth_policies.editor.add_provider'
                                                    defaultMessage='Add provider'
                                                />
                                            </Button>
                                        )}
                                    </div>
                                    {showProviderPicker && unselectedProviders.length > 0 && (
                                        <div
                                            className='AuthConsoleProviderPicker'
                                            role='group'
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.choose_provider', defaultMessage: 'Choose sign-in provider'})}
                                        >
                                            {unselectedProviders.map((p) => (
                                                <Button
                                                    key={p.id}
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    onClick={() => addProvider(p.id)}
                                                >
                                                    {p.label}
                                                </Button>
                                            ))}
                                        </div>
                                    )}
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
                        <>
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
                                            {'Authenticator app'}
                                        </Checkbox>
                                        <Checkbox
                                            checked={mfaMethods.includes('provider')}
                                            disabled={readOnly}
                                            onChange={() => toggleMfaMethod('provider')}
                                        >
                                            {'MFA at the sign-in provider'}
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

                            <div className='AuthConsoleSetting'>
                                <div className='AuthConsoleSetting__label'>
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.if_no_method'
                                        defaultMessage='If a person has no method'
                                    />
                                </div>
                                <div className='AuthConsoleSetting__control'>
                                    <Select
                                        aria-label={formatMessage({id: 'admin.auth_policies.editor.if_no_method', defaultMessage: 'If a person has no method'})}
                                        size='small'
                                        value={ifNoMethod === 'prompt_setup' ? 'set_up' : ifNoMethod}
                                        options={ifNoMethodOptions}
                                        disabled={readOnly}
                                        onChange={(val) => setIfNoMethod(val as AuthenticationPolicyIfNoMethod)}
                                    />
                                </div>
                            </div>
                        </>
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
                    headerActions={
                        <Button
                            asChild={true}
                            emphasis='tertiary'
                            size='small'
                        >
                            <a href='/admin_console/authentication/session_policies'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.edit_session_policy'
                                    defaultMessage='Edit session policy'
                                />
                            </a>
                        </Button>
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
                                aria-label={formatMessage({id: 'admin.auth_policies.editor.session_policy', defaultMessage: 'Session policy'})}
                                size='small'
                                value={sessionPolicyId || '__default__'}
                                options={sessionOptions}
                                disabled={readOnly}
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
                                    <th scope='col'>{'Setting'}</th>
                                    <th scope='col'>{selectedSessionPolicy.name}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr>
                                    <td>{'Session length, web browser'}</td>
                                    <td>{formatDurationHours(getSessionHours(selectedSessionPolicy, 'web'))}</td>
                                </tr>
                                <tr>
                                    <td>{'Session length, desktop app'}</td>
                                    <td>{formatDurationHours(getSessionHours(selectedSessionPolicy, 'desktop'))}</td>
                                </tr>
                                <tr>
                                    <td>{'Session length, mobile app'}</td>
                                    <td>{formatDurationHours(getSessionHours(selectedSessionPolicy, 'mobile'))}</td>
                                </tr>
                                <tr>
                                    <td>{'Extend session with activity'}</td>
                                    <td>{selectedSessionPolicy.extend_with_activity ? 'On' : 'Off'}</td>
                                </tr>
                                <tr>
                                    <td>{'Maximum session age'}</td>
                                    <td>{selectedSessionPolicy.max_age_hours ? formatDurationHours(selectedSessionPolicy.max_age_hours) : 'Not used'}</td>
                                </tr>
                                <tr>
                                    <td>{'Idle timeout'}</td>
                                    <td>{selectedSessionPolicy.idle_timeout_minutes ? `${selectedSessionPolicy.idle_timeout_minutes} minutes` : 'Not used'}</td>
                                </tr>
                                <tr>
                                    <td>{'Maximum concurrent sessions'}</td>
                                    <td>{selectedSessionPolicy.max_concurrent_sessions ? String(selectedSessionPolicy.max_concurrent_sessions) : 'No limit'}</td>
                                </tr>
                                <tr>
                                    <td>{'Personal access tokens'}</td>
                                    <td>{selectedSessionPolicy.access_tokens === 'not_allowed' ? 'Not allowed' : 'Allowed'}</td>
                                </tr>
                            </tbody>
                        </table>
                    )}
                </AdminPanel>
            </div>

            <AdminConsoleFooter
                saveLabel={formatMessage({id: 'admin.auth_policies.editor.save', defaultMessage: 'Save'})}
                cancelLabel={formatMessage({id: 'admin.auth_policies.editor.cancel', defaultMessage: 'Cancel'})}
                saveDisabled={readOnly}
                onSave={handleSave}
                onCancel={onCancel}
            />
        </div>
    );
}
