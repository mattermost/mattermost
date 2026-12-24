// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleFooter} from '@mattermost/compass-ui/components/admin-console-footer';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Select} from '@mattermost/compass-ui/components/select';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    SessionPolicy,
    SessionPolicyAccessTokens,
    SessionPolicyWarning,
    SessionPolicyWhenLimitReached,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {errorText, settingLabel} from 'components/admin_console/authentication_policies/labels';

import '../authentication_policies/auth_console.scss';

type Props = {
    policy?: SessionPolicy;
    licensed: boolean;
    disabled?: boolean;
    banner?: React.ReactNode;
    onSaved: (policy: SessionPolicy) => void;
    onCancel: () => void;
};

const warningMessages = defineMessages({
    ends_own_session: {id: 'admin.session_policies.warning.ends_own_session', defaultMessage: 'This ends the session you are using now.'},
    admins_web_not_allowed: {id: 'admin.session_policies.warning.admins_web_not_allowed', defaultMessage: 'System admins under this policy could not sign in with a web browser.'},
    refuse_at_one_session: {id: 'admin.session_policies.warning.refuse_at_one_session', defaultMessage: 'With one session allowed and new sign-ins refused, a person who loses their device cannot sign in until that session ends.'},
});

const NUMBER_FIELDS = [
    'max_length_web_hours',
    'max_length_desktop_hours',
    'max_length_mobile_hours',
    'max_age_hours',
    'idle_timeout_minutes',
    'max_concurrent_sessions',
] as const;
type NumberField = typeof NUMBER_FIELDS[number];

const AS_DEFAULT = 'as_default';

const fromBool = (value?: boolean | null) => (typeof value === 'boolean' ? String(value) : AS_DEFAULT);
const toBool = (value: string) => (value === AS_DEFAULT ? null : value === 'true');

export default function SessionPolicyEditor({policy, licensed, disabled = false, banner, onSaved, onCancel}: Props) {
    const intl = useIntl();
    const {formatMessage} = intl;
    const isNew = !policy;
    const isBuiltIn = Boolean(policy?.built_in);
    const isDefault = policy?.built_in === 'default';
    const isSSO = policy?.built_in === 'sso';
    const readOnly = disabled || (!licensed && !isBuiltIn);
    const envOverridden = new Set(policy?.environment_overrides);

    const [name, setName] = useState(policy?.name ?? '');
    const [numbers, setNumbers] = useState(() => Object.fromEntries(
        NUMBER_FIELDS.map((field) => [field, policy?.[field]?.toString() ?? '']),
    ) as Record<NumberField, string>);
    const [extend, setExtend] = useState(fromBool(policy?.extend_with_activity));
    const [endOnPasswordChange, setEndOnPasswordChange] = useState(fromBool(policy?.terminate_on_password_change));
    const [whenLimit, setWhenLimit] = useState<SessionPolicyWhenLimitReached>(policy?.when_limit_reached ?? '');
    const [accessTokens, setAccessTokens] = useState<SessionPolicyAccessTokens>(policy?.access_tokens ?? '');

    // The warnings and the exact change they were shown for: another change is
    // checked again.
    const [checked, setChecked] = useState<{change: string; warnings: SessionPolicyWarning[]} | null>(null);
    const [error, setError] = useState<string | null>(null);

    const limit = (field: NumberField) => (numbers[field].trim() === '' ? null : Number(numbers[field]));

    const buildPayload = (): Partial<SessionPolicy> => {
        const base = {id: policy?.id, name: name.trim(), built_in: policy?.built_in ?? '', max_length_web_hours: limit('max_length_web_hours')};
        if (isSSO) {
            return base;
        }
        return {
            ...base,
            max_length_desktop_hours: limit('max_length_desktop_hours'),
            max_length_mobile_hours: limit('max_length_mobile_hours'),
            extend_with_activity: toBool(extend),
            terminate_on_password_change: isDefault ? toBool(endOnPasswordChange) : null,
            idle_timeout_minutes: limit('idle_timeout_minutes'),
            max_age_hours: limit('max_age_hours'),
            max_concurrent_sessions: limit('max_concurrent_sessions'),
            when_limit_reached: whenLimit,
            access_tokens: accessTokens,
        };
    };
    const change = JSON.stringify(buildPayload());
    const warnings = checked?.change === change ? checked.warnings : [];

    const handleSave = async () => {
        setError(null);
        if (NUMBER_FIELDS.some((field) => !(/^\d*$/).test(numbers[field].trim()))) {
            setError(formatMessage({id: 'admin.session_policies.editor.whole_numbers', defaultMessage: 'Enter whole numbers of 0 or more.'}));
            return;
        }
        const payload = buildPayload();
        try {
            if (checked?.change !== change) {
                const check = await Client4.checkSessionPolicy(payload);
                if (check.warnings?.length) {
                    setChecked({change, warnings: check.warnings});
                    return;
                }
            }
            const saved = isNew ? await Client4.createSessionPolicy(payload) : await Client4.updateSessionPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: unknown) {
            setError(errorText(err, formatMessage({id: 'admin.session_policies.editor.save_failed', defaultMessage: 'The session policy could not be saved.'})));
        }
    };

    const asDefaultOption = {value: AS_DEFAULT, label: settingLabel(intl, 'asDefault')};
    const onOffOptions = [
        ...(isDefault ? [] : [asDefaultOption]),
        {value: 'true', label: settingLabel(intl, 'on')},
        {value: 'false', label: settingLabel(intl, 'off')},
    ];

    const webLengthLabel = isSSO ? (
        <FormattedMessage
            id='admin.session_policies.editor.sso_length'
            defaultMessage='Web browser and desktop app session length (hours)'
        />
    ) : (
        <FormattedMessage
            id='admin.session_policies.editor.web'
            defaultMessage='Web session length (hours)'
        />
    );

    const numberSetting = (field: NumberField, label: React.ReactNode, help?: React.ReactNode, placeholder = isDefault ? undefined : settingLabel(intl, 'asDefault')) => (
        <div className='AuthConsoleSetting'>
            <label
                className='AuthConsoleSetting__label'
                htmlFor={`sp-${field}`}
            >
                {label}
            </label>
            <div className='AuthConsoleSetting__control'>
                <TextInput
                    id={`sp-${field}`}
                    inputMode='numeric'
                    size='small'
                    placeholder={placeholder}
                    value={numbers[field]}
                    disabled={readOnly || envOverridden.has(field)}
                    onChange={(e) => setNumbers((prev) => ({...prev, [field]: e.target.value}))}
                />
                {help}
            </div>
        </div>
    );

    const whenLimitOptions = [
        ...(isDefault ? [] : [asDefaultOption]),
        {value: 'end_lru', label: formatMessage({id: 'admin.session_policies.when_limit.end_lru', defaultMessage: 'End the least recently used session'})},
        {value: 'refuse_new', label: formatMessage({id: 'admin.session_policies.when_limit.refuse_new', defaultMessage: 'Refuse the new sign-in'})},
    ];

    const accessTokenOptions = [
        ...(isDefault ? [] : [asDefaultOption]),
        {value: 'allowed', label: formatMessage({id: 'admin.session_policies.pats.allowed', defaultMessage: 'Allowed'})},
        {value: 'not_allowed', label: formatMessage({id: 'admin.session_policies.pats.not_allowed', defaultMessage: 'Not allowed'})},
    ];

    return (
        <div className='AuthConsolePage SessionPolicyEditor'>
            <AdminConsoleHeader
                title={isNew ? (
                    <FormattedMessage
                        id='admin.session_policies.editor.new'
                        defaultMessage='New session policy'
                    />
                ) : policy.name}
                showBack={true}
                ariaLabelBack={formatMessage({id: 'admin.session_policies.back', defaultMessage: 'Back to session policies'})}
                onBackClick={onCancel}
            />

            <div className='AuthConsolePage__content'>
                {banner}

                {error && (
                    <SectionNotice
                        role='alert'
                        type='danger'
                        title={
                            <FormattedMessage
                                id='admin.session_policies.editor.error_title'
                                defaultMessage='Could not save session policy'
                            />
                        }
                        description={error}
                    />
                )}

                {warnings.length > 0 && (
                    <SectionNotice
                        role='alert'
                        type='warning'
                        title={
                            <FormattedMessage
                                id='admin.session_policies.lockout_warning_title'
                                defaultMessage='Confirm session policy change'
                            />
                        }
                        description={
                            <>
                                <ul>
                                    {warnings.map((warning) => (
                                        <li key={warning}>{formatMessage(warningMessages[warning])}</li>
                                    ))}
                                </ul>
                                <FormattedMessage
                                    id='admin.session_policies.lockout_warning'
                                    defaultMessage='Save again to confirm.'
                                />
                            </>
                        }
                    />
                )}

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.session_policies.editor.details'
                            defaultMessage='Policy details'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-name'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.name'
                                defaultMessage='Name'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-name'
                                size='small'
                                value={name}
                                disabled={readOnly || isBuiltIn}
                                onChange={(e) => setName(e.target.value)}
                            />
                        </div>
                    </div>
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.session_policies.editor.length_title'
                            defaultMessage='Session length'
                        />
                    }
                    subtitle={
                        <FormattedMessage
                            id='admin.session_policies.editor.length_subtitle'
                            defaultMessage='How long a session lasts. Each client has its own length.'
                        />
                    }
                >
                    {numberSetting(
                        'max_length_web_hours',
                        webLengthLabel,
                    )}
                    {!isSSO && (
                        <>
                            {numberSetting(
                                'max_length_desktop_hours',
                                <FormattedMessage
                                    id='admin.session_policies.editor.desktop'
                                    defaultMessage='Desktop session length (hours)'
                                />,
                            )}
                            {numberSetting(
                                'max_length_mobile_hours',
                                <FormattedMessage
                                    id='admin.session_policies.editor.mobile'
                                    defaultMessage='Mobile session length (hours)'
                                />,
                                isBuiltIn ? undefined : <p className='AuthConsoleSetting__help'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.length_zero_help'
                                        defaultMessage='Set a length to 0 to stop people under this policy signing in with that client.'
                                    />
                                </p>,
                            )}
                            <div className='AuthConsoleSetting'>
                                <div className='AuthConsoleSetting__label'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.extend'
                                        defaultMessage='Extend session length with activity'
                                    />
                                </div>
                                <div className='AuthConsoleSetting__control'>
                                    <Select
                                        aria-label={formatMessage({id: 'admin.session_policies.editor.extend', defaultMessage: 'Extend session length with activity'})}
                                        size='small'
                                        value={extend}
                                        disabled={readOnly || envOverridden.has('extend_with_activity')}
                                        options={onOffOptions}
                                        onChange={setExtend}
                                    />
                                    <p className='AuthConsoleSetting__help'>
                                        <FormattedMessage
                                            id='admin.session_policies.editor.extend_help'
                                            defaultMessage='Each use restarts the session length, so a person who keeps working stays signed in.'
                                        />
                                    </p>
                                </div>
                            </div>

                            {numberSetting(
                                'max_age_hours',
                                <FormattedMessage
                                    id='admin.session_policies.editor.max_age'
                                    defaultMessage='Maximum session age (hours)'
                                />,
                                <p className='AuthConsoleSetting__help'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.max_age_help'
                                        defaultMessage='An extended session still ends this long after the person signed in.'
                                    />
                                </p>,
                                settingLabel(intl, isDefault ? 'notUsed' : 'asDefault'),
                            )}
                            {isDefault && (
                                <div className='AuthConsoleSetting'>
                                    <div className='AuthConsoleSetting__label'>
                                        <FormattedMessage
                                            id='admin.session_policies.editor.password_change'
                                            defaultMessage='End sessions on password change'
                                        />
                                    </div>
                                    <div className='AuthConsoleSetting__control'>
                                        <Select
                                            aria-label={formatMessage({id: 'admin.session_policies.editor.password_change', defaultMessage: 'End sessions on password change'})}
                                            size='small'
                                            value={endOnPasswordChange}
                                            disabled={readOnly || envOverridden.has('terminate_on_password_change')}
                                            options={onOffOptions}
                                            onChange={setEndOnPasswordChange}
                                        />
                                        <p className='AuthConsoleSetting__help'>
                                            <FormattedMessage
                                                id='admin.session_policies.editor.password_change_help'
                                                defaultMessage='When a person changes their password, their other sessions end.'
                                            />
                                        </p>
                                    </div>
                                </div>
                            )}
                        </>
                    )}
                </AdminPanel>

                {!isSSO && (
                    <>
                        <AdminPanel
                            title={
                                <FormattedMessage
                                    id='admin.session_policies.editor.activity'
                                    defaultMessage='Activity'
                                />
                            }
                        >
                            {numberSetting(
                                'idle_timeout_minutes',
                                <FormattedMessage
                                    id='admin.session_policies.editor.idle'
                                    defaultMessage='Idle timeout (minutes)'
                                />,
                                extend === 'true' && (
                                    <p
                                        className='AuthConsoleSetting__help'
                                        data-testid='idle-not-used'
                                    >
                                        <FormattedMessage
                                            id='admin.session_policies.editor.idle_not_used'
                                            defaultMessage='Web browser and desktop app sessions end after this long without activity. Not used while sessions are extended with activity, which is on above.'
                                        />
                                    </p>
                                ),
                            )}
                        </AdminPanel>

                        <AdminPanel
                            title={
                                <FormattedMessage
                                    id='admin.session_policies.editor.concurrent'
                                    defaultMessage='Concurrent sessions'
                                />
                            }
                        >
                            {numberSetting(
                                'max_concurrent_sessions',
                                <FormattedMessage
                                    id='admin.session_policies.editor.max_concurrent'
                                    defaultMessage='Maximum concurrent sessions'
                                />,
                                <p className='AuthConsoleSetting__help'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.max_concurrent_help'
                                        defaultMessage='How many sessions a person can have at once on web, desktop and mobile. 0 is no limit.'
                                    />
                                </p>,
                                settingLabel(intl, isDefault ? 'noLimit' : 'asDefault'),
                            )}

                            <div className='AuthConsoleSetting'>
                                <div className='AuthConsoleSetting__label'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.when_limit'
                                        defaultMessage='When limit is reached'
                                    />
                                </div>
                                <div className='AuthConsoleSetting__control'>
                                    <Select
                                        id='sp-when-limit'
                                        aria-label={formatMessage({id: 'admin.session_policies.editor.when_limit', defaultMessage: 'When limit is reached'})}
                                        size='small'
                                        value={whenLimit || (isDefault ? 'end_lru' : AS_DEFAULT)}
                                        disabled={readOnly}
                                        options={whenLimitOptions}
                                        onChange={(val) => setWhenLimit(val === AS_DEFAULT ? '' : val as SessionPolicyWhenLimitReached)}
                                    />
                                    <p className='AuthConsoleSetting__help'>
                                        <FormattedMessage
                                            id='admin.session_policies.editor.when_limit_help'
                                            defaultMessage='Refusing the new sign-in can lock out a person who lost a device, until one of their sessions ends or an admin ends them.'
                                        />
                                    </p>
                                </div>
                            </div>
                        </AdminPanel>

                        <AdminPanel
                            title={
                                <FormattedMessage
                                    id='admin.session_policies.editor.tokens'
                                    defaultMessage='Access tokens'
                                />
                            }
                        >
                            <div className='AuthConsoleSetting'>
                                <div className='AuthConsoleSetting__label'>
                                    <FormattedMessage
                                        id='admin.session_policies.editor.pats'
                                        defaultMessage='Personal access tokens'
                                    />
                                </div>
                                <div className='AuthConsoleSetting__control'>
                                    <Select
                                        id='sp-pats'
                                        aria-label={formatMessage({id: 'admin.session_policies.editor.pats', defaultMessage: 'Personal access tokens'})}
                                        size='small'
                                        value={accessTokens || (isDefault ? 'allowed' : AS_DEFAULT)}
                                        disabled={readOnly}
                                        options={accessTokenOptions}
                                        onChange={(val) => setAccessTokens(val === AS_DEFAULT ? '' : val as SessionPolicyAccessTokens)}
                                    />
                                </div>
                            </div>
                        </AdminPanel>
                    </>
                )}
            </div>

            <AdminConsoleFooter
                saveLabel={
                    <FormattedMessage
                        id='admin.session_policies.save'
                        defaultMessage='Save'
                    />
                }
                cancelLabel={
                    <FormattedMessage
                        id='admin.session_policies.cancel'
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
