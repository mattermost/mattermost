// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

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
import {TextArea} from '@mattermost/compass-ui/components/text-area';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    AuthenticationPolicy,
    AuthenticationPolicyIfNoMethod,
    AuthenticationPolicyMode,
    AuthenticationPolicyOutcomeType,
    SessionPolicy,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import './auth_console.scss';

import {
    clientLabel,
    concurrentLabel,
    errorText,
    mfaLabel,
    onOffLabel,
    optionalLimitLabel,
    PROVIDER_IDS,
    providerLabel,
    sessionLengthLabel,
    settingLabel,
} from './labels';
import {CLIENT_TYPES, compileConditions, compileRoleRules, newRowId, parseConditions, parseRoleRules} from './policy_expressions';
import type {ConditionRow, RoleRule} from './policy_expressions';
import PolicySimulation from './policy_simulation';

type Props = {
    policy?: AuthenticationPolicy;
    sessionPolicies: SessionPolicy[];
    licensed: boolean;
    enterpriseAdvanced: boolean;
    disabled?: boolean;
    banner?: React.ReactNode;
    onSaved: (policy: AuthenticationPolicy) => void;
    onCancel: () => void;
};

const newRoleRule = (): RoleRule => ({id: newRowId(), operator: 'is', value: ''});

function changeConditionField(row: ConditionRow, field: ConditionRow['field']): ConditionRow {
    if (field === 'expression') {
        return {id: row.id, outcome: row.outcome, field, value: ''};
    }
    return {id: row.id, outcome: row.outcome, field, operator: 'not_in', value: field === 'client' ? CLIENT_TYPES[0] : ''};
}

export default function AuthenticationPolicyEditor({
    policy,
    sessionPolicies,
    licensed,
    enterpriseAdvanced,
    disabled = false,
    banner,
    onSaved,
    onCancel,
}: Props) {
    const intl = useIntl();
    const {formatMessage} = intl;
    const isNew = !policy;
    const isDefaultBuiltIn = policy?.built_in === 'default';
    const readOnly = disabled || !licensed || isDefaultBuiltIn;

    const [name, setName] = useState(policy?.name ?? '');
    const [mode, setMode] = useState<AuthenticationPolicyMode>(policy?.mode ?? 'report_only');
    const [roleRules, setRoleRules] = useState<RoleRule[]>(() => (policy?.who && parseRoleRules(policy.who)) || [newRoleRule()]);
    const [expression, setExpression] = useState(policy?.who ?? '');
    const [advancedWho, setAdvancedWho] = useState(() => Boolean(policy?.who) && !parseRoleRules(policy!.who));
    const [conditions, setConditions] = useState<ConditionRow[]>(() => parseConditions(policy?.extra_conditions));
    const [allowedProviders, setAllowedProviders] = useState<string[]>(policy?.allowed_provider_ids ?? ['email']);
    const [showProviderPicker, setShowProviderPicker] = useState(false);
    const [mfaRequired, setMfaRequired] = useState(policy?.mfa_required ?? false);
    const [mfaMethods, setMfaMethods] = useState<string[]>(policy?.mfa_methods ?? ['totp']);
    const [ifNoMethod, setIfNoMethod] = useState<AuthenticationPolicyIfNoMethod>(policy?.if_no_method || 'set_up');
    const [sessionPolicyId, setSessionPolicyId] = useState(policy?.session_policy_id ?? '');
    const [error, setError] = useState<string | null>(null);

    const [showSimulation, setShowSimulation] = useState(false);

    const conditionsReadOnly = readOnly || !enterpriseAdvanced;
    const providerMfaStored = policy?.mfa_methods?.includes('provider') ?? false;
    const rolesOfExpression = expression.trim() ? parseRoleRules(expression.trim()) : [newRoleRule()];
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

    const updateCondition = (row: ConditionRow) => {
        setConditions((prev) => prev.map((r) => (r.id === row.id ? row : r)));
    };

    const who = advancedWho ? expression.trim() : compileRoleRules(roleRules);
    const hasEmptyValue = (advancedWho ? !who : roleRules.some((rule) => !rule.value.trim())) || conditions.some((row) => !row.value.trim());

    const payload: Partial<AuthenticationPolicy> = {
        id: policy?.id,
        name: name.trim(),
        mode,
        who,
        extra_conditions: compileConditions(conditions),
        allowed_provider_ids: allowedProviders,
        mfa_required: mfaRequired,
        mfa_methods: mfaRequired ? mfaMethods : [],
        if_no_method: mfaRequired ? ifNoMethod : '',
        session_policy_id: sessionPolicyId,
    };

    const handleSave = async () => {
        setError(null);
        if (hasEmptyValue) {
            setError(formatMessage({id: 'admin.auth_policies.editor.empty_value', defaultMessage: 'Enter a value for every role and condition, or remove the empty ones.'}));
            return;
        }
        try {
            const saved = isNew ? await Client4.createAuthenticationPolicy(payload) : await Client4.updateAuthenticationPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.auth_policies.editor.save_failed', defaultMessage: 'The policy could not be saved.'})));
        }
    };

    const tokenSetting = {allowed: 'allowed', not_allowed: 'notAllowed', '': 'asDefault'} as const;
    const sessionOptions = [
        {value: '__default__', label: formatMessage({id: 'admin.auth_policies.editor.session_default', defaultMessage: 'Built in (Default)'})},
        ...sessionPolicies.map((sp) => ({value: sp.id, label: sp.name})),
    ];

    const ifNoMethodOptions = [
        {value: 'set_up', label: formatMessage({id: 'admin.auth_policies.editor.if_no_method.set_up', defaultMessage: 'Ask them to set up an authenticator app at sign-in'})},
        {value: 'refuse', label: formatMessage({id: 'admin.auth_policies.editor.if_no_method.refuse', defaultMessage: 'Refuse the sign-in'})},
    ];

    const whoOperatorOptions = [
        {value: 'is', label: formatMessage({id: 'admin.auth_policies.editor.who_op.is', defaultMessage: 'is'})},
        {value: 'is_not', label: formatMessage({id: 'admin.auth_policies.editor.who_op.is_not', defaultMessage: 'is not'})},
    ];

    const extraFieldOptions = [
        {value: 'ip', label: formatMessage({id: 'admin.auth_policies.editor.extra_field.ip', defaultMessage: 'IP address'})},
        {value: 'client', label: formatMessage({id: 'admin.auth_policies.editor.extra_field.client', defaultMessage: 'Client type'})},
        {value: 'expression', label: formatMessage({id: 'admin.auth_policies.editor.extra_field.expression', defaultMessage: 'Expression'})},
    ];

    const extraOperatorOptions = [
        {value: 'in', label: formatMessage({id: 'admin.auth_policies.editor.extra_op.in', defaultMessage: 'is in'})},
        {value: 'not_in', label: formatMessage({id: 'admin.auth_policies.editor.extra_op.not_in', defaultMessage: 'is not in'})},
    ];

    const extraOutcomeOptions = [
        {value: 'refuse', label: formatMessage({id: 'admin.auth_policies.editor.extra_outcome.refuse', defaultMessage: 'Refuse the sign-in'})},
        {value: 'require_mfa', label: formatMessage({id: 'admin.auth_policies.editor.extra_outcome.require_mfa', defaultMessage: 'Require MFA'})},
    ];

    const unselectedProviders = PROVIDER_IDS.filter((id) => !allowedProviders.includes(id));

    const readOnlyReason = () => {
        if (isDefaultBuiltIn) {
            return (
                <FormattedMessage
                    id='admin.auth_policies.editor.default_readonly'
                    defaultMessage='The Default policy cannot be changed here. Its multi-factor authentication is set on the <link>MFA page</link>.'
                    values={{link: (chunks: React.ReactNode) => <Link to='/admin_console/authentication/mfa'>{chunks}</Link>}}
                />
            );
        }
        if (disabled) {
            return (
                <FormattedMessage
                    id='admin.auth_policies.editor.permission_readonly'
                    defaultMessage='You do not have permission to change this policy.'
                />
            );
        }
        return (
            <FormattedMessage
                id='admin.auth_policies.editor.readonly'
                defaultMessage='This policy is read-only without an Enterprise license.'
            />
        );
    };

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
                        description={readOnlyReason()}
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
                                disabled={readOnly}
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
                            defaultMessage='The policy applies to people who meet every condition here.'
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
                                    htmlFor='auth-policy-expr'
                                >
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.who_expression'
                                        defaultMessage='Expression'
                                    />
                                </label>
                                <div className='AuthConsoleSetting__control'>
                                    <TextArea
                                        id='auth-policy-expr'
                                        rows={3}
                                        value={expression}
                                        placeholder={'user.attributes.Department == "Engineering"'}
                                        disabled={readOnly || !enterpriseAdvanced}
                                        onChange={(e) => setExpression(e.target.value)}
                                    />
                                    <p className='AuthConsoleSetting__help'>
                                        {enterpriseAdvanced ? (
                                            <FormattedMessage
                                                id='admin.auth_policies.editor.who_expression_help'
                                                defaultMessage='Conditions on user attributes and roles, checked when the policy is saved.'
                                            />
                                        ) : (
                                            <FormattedMessage
                                                id='admin.auth_policies.editor.who_expression_license'
                                                defaultMessage='Changing an expression needs Enterprise Advanced.'
                                            />
                                        )}
                                    </p>
                                </div>
                            </div>

                            <div className='AuthConsoleRuleFooter'>
                                <span/>
                                <Button
                                    emphasis='link'
                                    size='small'
                                    disabled={readOnly || !rolesOfExpression}
                                    onClick={() => {
                                        setRoleRules(rolesOfExpression!);
                                        setAdvancedWho(false);
                                    }}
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
                                {roleRules.map((rule) => (
                                    <div
                                        key={rule.id}
                                        className='AuthConsoleRuleRow'
                                    >
                                        <span>
                                            <FormattedMessage
                                                id='admin.auth_policies.editor.who_field.role'
                                                defaultMessage='Role'
                                            />
                                        </span>
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.who_op_label', defaultMessage: 'Operator'})}
                                            size='small'
                                            value={rule.operator}
                                            options={whoOperatorOptions}
                                            disabled={readOnly}
                                            onChange={(val) => setRoleRules((prev) => prev.map((r) => (r.id === rule.id ? {...r, operator: val as 'is' | 'is_not'} : r)))}
                                        />
                                        <TextInput
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.who_role_label', defaultMessage: 'Role name'})}
                                            size='small'
                                            placeholder='system_admin'
                                            value={rule.value}
                                            disabled={readOnly}
                                            onChange={(e) => setRoleRules((prev) => prev.map((r) => (r.id === rule.id ? {...r, value: e.target.value} : r)))}
                                        />
                                        <IconButton
                                            icon={<Icon glyph={<TrashCanOutlineIcon/>}/>}
                                            size='small'
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.remove_role', defaultMessage: 'Remove role'})}
                                            disabled={readOnly || roleRules.length <= 1}
                                            onClick={() => setRoleRules((prev) => prev.filter((r) => r.id !== rule.id))}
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
                                    onClick={() => setRoleRules((prev) => [...prev, newRoleRule()])}
                                >
                                    <FormattedMessage
                                        id='admin.auth_policies.editor.add_role'
                                        defaultMessage='Add role'
                                    />
                                </Button>
                                {enterpriseAdvanced && (
                                    <Button
                                        emphasis='link'
                                        size='small'
                                        disabled={readOnly}
                                        onClick={() => {
                                            setExpression(roleRules.some((rule) => rule.value.trim()) ? who : '');
                                            setAdvancedWho(true);
                                        }}
                                    >
                                        <FormattedMessage
                                            id='admin.auth_policies.editor.switch_advanced'
                                            defaultMessage='Switch to advanced mode'
                                        />
                                    </Button>
                                )}
                            </div>
                        </>
                    ))}

                    {showSimulation && (
                        <PolicySimulation
                            draft={readOnly ? undefined : payload}
                            draftName={name}
                        />
                    )}
                </AdminPanel>

                {!isDefaultBuiltIn && (enterpriseAdvanced || conditions.length > 0) && (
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
                        {conditions.length > 0 && (
                            <div className='AuthConsoleRuleList'>
                                {conditions.map((row) => (
                                    <div
                                        key={row.id}
                                        className='AuthConsoleRuleRow AuthConsoleRuleRow--extra'
                                    >
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_field_label', defaultMessage: 'Condition field'})}
                                            size='small'
                                            value={row.field}
                                            options={extraFieldOptions}
                                            disabled={conditionsReadOnly}
                                            onChange={(val) => updateCondition(changeConditionField(row, val as ConditionRow['field']))}
                                        />
                                        {row.field === 'expression' ? <span/> : (
                                            <Select
                                                aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_op_label', defaultMessage: 'Condition operator'})}
                                                size='small'
                                                value={row.operator}
                                                options={extraOperatorOptions}
                                                disabled={conditionsReadOnly}
                                                onChange={(val) => updateCondition({...row, operator: val as 'in' | 'not_in'})}
                                            />
                                        )}
                                        {row.field === 'client' ? (
                                            <Select
                                                aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_value_label', defaultMessage: 'Condition value'})}
                                                size='small'
                                                value={row.value}
                                                options={CLIENT_TYPES.map((client) => ({value: client, label: clientLabel(intl, client)}))}
                                                disabled={conditionsReadOnly}
                                                onChange={(value) => updateCondition({...row, value})}
                                            />
                                        ) : (
                                            <TextInput
                                                aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_value_label', defaultMessage: 'Condition value'})}
                                                size='small'
                                                placeholder={row.field === 'ip' ? '10.0.0.0/8' : 'signin.browser == "Firefox"'}
                                                value={row.value}
                                                disabled={conditionsReadOnly}
                                                onChange={(e) => updateCondition({...row, value: e.target.value})}
                                            />
                                        )}
                                        <Select
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.extra_outcome_label', defaultMessage: 'Condition action'})}
                                            size='small'
                                            value={row.outcome}
                                            options={extraOutcomeOptions}
                                            disabled={conditionsReadOnly}
                                            onChange={(val) => updateCondition({...row, outcome: val as AuthenticationPolicyOutcomeType})}
                                        />
                                        <IconButton
                                            icon={<Icon glyph={<TrashCanOutlineIcon/>}/>}
                                            size='small'
                                            aria-label={formatMessage({id: 'admin.auth_policies.editor.remove_condition', defaultMessage: 'Remove condition'})}
                                            disabled={conditionsReadOnly}
                                            onClick={() => setConditions((prev) => prev.filter((r) => r.id !== row.id))}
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
                                disabled={conditionsReadOnly}
                                onClick={() => setConditions((prev) => [...prev, {id: newRowId(), field: 'ip', operator: 'not_in', value: '', outcome: 'refuse'}])}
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
                                            const label = providerLabel(intl, pid);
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
                                            {unselectedProviders.map((id) => (
                                                <Button
                                                    key={id}
                                                    emphasis='tertiary'
                                                    size='x-small'
                                                    onClick={() => addProvider(id)}
                                                >
                                                    {providerLabel(intl, id)}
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
                                            {mfaLabel(intl, 'totp')}
                                        </Checkbox>
                                        <Checkbox
                                            checked={mfaMethods.includes('passkey')}
                                            disabled={readOnly}
                                            onChange={() => toggleMfaMethod('passkey')}
                                        >
                                            {mfaLabel(intl, 'passkey')}
                                        </Checkbox>
                                        {providerMfaStored && (
                                            <Checkbox
                                                checked={mfaMethods.includes('provider')}
                                                disabled={readOnly}
                                                onChange={() => toggleMfaMethod('provider')}
                                            >
                                                {mfaLabel(intl, 'provider')}
                                            </Checkbox>
                                        )}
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
                                        value={ifNoMethod}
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
                            <Link to='/admin_console/authentication/session_policies'>
                                <FormattedMessage
                                    id='admin.auth_policies.editor.edit_session_policy'
                                    defaultMessage='Edit session policy'
                                />
                            </Link>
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
                                    <th scope='col'>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.setting'
                                            defaultMessage='Setting'
                                        />
                                    </th>
                                    <th scope='col'>{selectedSessionPolicy.name}</th>
                                </tr>
                            </thead>
                            <tbody>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.web'
                                            defaultMessage='Session length, web browser'
                                        />
                                    </td>
                                    <td>{sessionLengthLabel(intl, selectedSessionPolicy.max_length_web_hours)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.desktop'
                                            defaultMessage='Session length, desktop app'
                                        />
                                    </td>
                                    <td>{sessionLengthLabel(intl, selectedSessionPolicy.built_in === 'sso' ? selectedSessionPolicy.max_length_web_hours : selectedSessionPolicy.max_length_desktop_hours)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.mobile'
                                            defaultMessage='Session length, mobile app'
                                        />
                                    </td>
                                    <td>{sessionLengthLabel(intl, selectedSessionPolicy.max_length_mobile_hours)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.extend'
                                            defaultMessage='Extend session with activity'
                                        />
                                    </td>
                                    <td>{onOffLabel(intl, selectedSessionPolicy.extend_with_activity)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.max_age'
                                            defaultMessage='Maximum session age'
                                        />
                                    </td>
                                    <td>{optionalLimitLabel(intl, selectedSessionPolicy.max_age_hours === null ? null : selectedSessionPolicy.max_age_hours * 60)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.idle'
                                            defaultMessage='Idle timeout'
                                        />
                                    </td>
                                    <td>{optionalLimitLabel(intl, selectedSessionPolicy.idle_timeout_minutes)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.concurrent'
                                            defaultMessage='Maximum concurrent sessions'
                                        />
                                    </td>
                                    <td>{concurrentLabel(intl, selectedSessionPolicy.max_concurrent_sessions)}</td>
                                </tr>
                                <tr>
                                    <td>
                                        <FormattedMessage
                                            id='admin.auth_policies.session_summary.tokens'
                                            defaultMessage='Personal access tokens'
                                        />
                                    </td>
                                    <td>{settingLabel(intl, tokenSetting[selectedSessionPolicy.access_tokens])}</td>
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
