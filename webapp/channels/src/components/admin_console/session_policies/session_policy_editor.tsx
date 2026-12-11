// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {AdminConsoleFooter} from '@mattermost/compass-ui/components/admin-console-footer';
import {AdminConsoleHeader} from '@mattermost/compass-ui/components/admin-console-header';
import {AdminPanel} from '@mattermost/compass-ui/components/admin-panel';
import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import {Select} from '@mattermost/compass-ui/components/select';
import {Switch} from '@mattermost/compass-ui/components/switch';
import {TextInput} from '@mattermost/compass-ui/components/text-input';
import type {
    SessionPolicy,
    SessionPolicyAccessTokens,
    SessionPolicyCheck,
    SessionPolicyWhenLimitReached,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import '../authentication_policies/auth_console.scss';

type Props = {
    policy?: SessionPolicy;
    licensed: boolean;
    banner?: React.ReactNode;
    onSaved: (policy: SessionPolicy) => void;
    onCancel: () => void;
};

export default function SessionPolicyEditor({policy, licensed, banner, onSaved, onCancel}: Props) {
    const {formatMessage} = useIntl();
    const isNew = !policy;
    const isBuiltIn = Boolean(policy?.built_in);
    const readOnly = !licensed && !isBuiltIn;
    const envOverridden = new Set([...(policy?.environment_overrides ?? []), ...(policy?.env_overridden ?? [])]);

    const initialWeb = policy?.max_length_web_hours ?? policy?.web_length_hours ?? 720;
    const initialDesktop = policy?.max_length_desktop_hours ?? policy?.desktop_length_hours ?? 720;
    const initialMobile = policy?.max_length_mobile_hours ?? policy?.mobile_length_hours ?? 720;

    const [name, setName] = useState(policy?.name ?? '');
    const [webHours, setWebHours] = useState(initialWeb);
    const [desktopHours, setDesktopHours] = useState(initialDesktop);
    const [mobileHours, setMobileHours] = useState(initialMobile);
    const [extendWithActivity, setExtendWithActivity] = useState(policy?.extend_with_activity ?? true);
    const [idleMinutes, setIdleMinutes] = useState(policy?.idle_timeout_minutes ?? 0);
    const [maxAgeHours, setMaxAgeHours] = useState(policy?.max_age_hours ?? 0);
    const [maxConcurrent, setMaxConcurrent] = useState(policy?.max_concurrent_sessions ?? 0);
    const [whenLimit, setWhenLimit] = useState<SessionPolicyWhenLimitReached>(policy?.when_limit_reached ?? 'end_lru');
    const [accessTokens, setAccessTokens] = useState<SessionPolicyAccessTokens>(policy?.access_tokens ?? 'allowed');
    const [checkWarning, setCheckWarning] = useState<SessionPolicyCheck | null>(null);
    const [error, setError] = useState<string | null>(null);

    const buildPayload = (): Partial<SessionPolicy> => ({
        id: policy?.id,
        name,
        max_length_web_hours: webHours,
        max_length_desktop_hours: desktopHours,
        max_length_mobile_hours: mobileHours,
        extend_with_activity: extendWithActivity,
        idle_timeout_minutes: idleMinutes,
        max_age_hours: maxAgeHours,
        max_concurrent_sessions: maxConcurrent,
        when_limit_reached: whenLimit,
        access_tokens: accessTokens,
    });

    const handleSave = async () => {
        setError(null);
        const payload = buildPayload();
        try {
            if (!checkWarning) {
                const check = await Client4.checkSessionPolicy(payload);
                const hasWarnings =
                    (check.warnings?.length ?? 0) > 0 ||
                    check.ends_own_session ||
                    check.blocks_admin_web ||
                    check.single_session_refuse;
                if (hasWarnings) {
                    setCheckWarning(check);
                    return;
                }
            }
            const saved = isNew ? await Client4.createSessionPolicy(payload) : await Client4.updateSessionPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: unknown) {
            setError(err instanceof Error ? err.message : 'Failed to save session policy');
        }
    };

    const whenLimitOptions = [
        {value: 'end_lru', label: formatMessage({id: 'admin.session_policies.when_limit.end_lru', defaultMessage: 'End the least recently used session'})},
        {value: 'refuse_new', label: formatMessage({id: 'admin.session_policies.when_limit.refuse_new', defaultMessage: 'Refuse the new sign-in'})},
    ];

    const accessTokenOptions = [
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

                {checkWarning && (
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
                            <FormattedMessage
                                id='admin.session_policies.lockout_warning'
                                defaultMessage='Saving this policy may lock out sessions or administrators. Submit again to confirm.'
                            />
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
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-web'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.web'
                                defaultMessage='Web session length (hours)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-web'
                                type='number'
                                size='small'
                                value={String(webHours)}
                                disabled={readOnly || envOverridden.has('max_length_web_hours') || envOverridden.has('web_length_hours')}
                                onChange={(e) => setWebHours(Number(e.target.value))}
                            />
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-desktop'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.desktop'
                                defaultMessage='Desktop session length (hours)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-desktop'
                                type='number'
                                size='small'
                                value={String(desktopHours)}
                                disabled={readOnly || envOverridden.has('max_length_desktop_hours') || envOverridden.has('desktop_length_hours')}
                                onChange={(e) => setDesktopHours(Number(e.target.value))}
                            />
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-mobile'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.mobile'
                                defaultMessage='Mobile session length (hours)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-mobile'
                                type='number'
                                size='small'
                                value={String(mobileHours)}
                                disabled={readOnly || envOverridden.has('max_length_mobile_hours') || envOverridden.has('mobile_length_hours')}
                                onChange={(e) => setMobileHours(Number(e.target.value))}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.session_policies.editor.mobile_help'
                                    defaultMessage='Set to 0 to stop people under this policy signing in on the mobile app.'
                                />
                            </p>
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <div className='AuthConsoleSetting__label'>
                            <FormattedMessage
                                id='admin.session_policies.editor.extend'
                                defaultMessage='Extend session length with activity'
                            />
                        </div>
                        <div className='AuthConsoleSetting__control'>
                            <Switch
                                aria-label={formatMessage({id: 'admin.session_policies.editor.extend', defaultMessage: 'Extend session length with activity'})}
                                size='small'
                                checked={extendWithActivity}
                                disabled={readOnly || envOverridden.has('extend_with_activity')}
                                onChange={(e) => setExtendWithActivity(e.target.checked)}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.session_policies.editor.extend_help'
                                    defaultMessage='Each use restarts the session length, so a person who keeps working stays signed in.'
                                />
                            </p>
                        </div>
                    </div>

                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-max-age'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.max_age'
                                defaultMessage='Maximum session age (hours)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-max-age'
                                type='number'
                                size='small'
                                value={String(maxAgeHours)}
                                disabled={readOnly}
                                onChange={(e) => setMaxAgeHours(Number(e.target.value))}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.session_policies.editor.max_age_help'
                                    defaultMessage='An extended session still ends this long after the person signed in.'
                                />
                            </p>
                        </div>
                    </div>
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.session_policies.editor.activity'
                            defaultMessage='Activity'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-idle'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.idle'
                                defaultMessage='Idle timeout (minutes)'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-idle'
                                type='number'
                                size='small'
                                value={String(idleMinutes)}
                                disabled={readOnly || envOverridden.has('idle_timeout_minutes')}
                                onChange={(e) => setIdleMinutes(Number(e.target.value))}
                            />
                            {extendWithActivity && (
                                <p
                                    className='AuthConsoleSetting__help'
                                    data-testid='idle-not-used'
                                >
                                    <FormattedMessage
                                        id='admin.session_policies.editor.idle_not_used'
                                        defaultMessage='Web browser and desktop app sessions end after this long without activity. Not used while sessions are extended with activity, which is on above.'
                                    />
                                </p>
                            )}
                        </div>
                    </div>
                </AdminPanel>

                <AdminPanel
                    title={
                        <FormattedMessage
                            id='admin.session_policies.editor.concurrent'
                            defaultMessage='Concurrent sessions'
                        />
                    }
                >
                    <div className='AuthConsoleSetting'>
                        <label
                            className='AuthConsoleSetting__label'
                            htmlFor='sp-max-concurrent'
                        >
                            <FormattedMessage
                                id='admin.session_policies.editor.max_concurrent'
                                defaultMessage='Maximum concurrent sessions'
                            />
                        </label>
                        <div className='AuthConsoleSetting__control'>
                            <TextInput
                                id='sp-max-concurrent'
                                type='number'
                                size='small'
                                value={String(maxConcurrent)}
                                disabled={readOnly}
                                onChange={(e) => setMaxConcurrent(Number(e.target.value))}
                            />
                            <p className='AuthConsoleSetting__help'>
                                <FormattedMessage
                                    id='admin.session_policies.editor.max_concurrent_help'
                                    defaultMessage='How many sessions a person can have at once on web, desktop and mobile.'
                                />
                            </p>
                        </div>
                    </div>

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
                                value={whenLimit || 'end_lru'}
                                disabled={readOnly}
                                options={whenLimitOptions}
                                onChange={(val) => setWhenLimit(val as SessionPolicyWhenLimitReached)}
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
                                value={accessTokens || 'allowed'}
                                disabled={readOnly}
                                options={accessTokenOptions}
                                onChange={(val) => setAccessTokens(val as SessionPolicyAccessTokens)}
                            />
                        </div>
                    </div>
                </AdminPanel>

                {policy?.used_by && policy.used_by.length > 0 && (
                    <AdminPanel
                        title={
                            <FormattedMessage
                                id='admin.session_policies.editor.used_by'
                                defaultMessage='Used by'
                            />
                        }
                        subtitle={
                            <FormattedMessage
                                id='admin.session_policies.editor.used_by_subtitle'
                                defaultMessage='Authentication policies that attach this session policy. Remove it from them before deleting it.'
                            />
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
                                            id='admin.session_policies.used_by.type'
                                            defaultMessage='Type'
                                        />
                                    </th>
                                </tr>
                            </thead>
                            <tbody>
                                {policy.used_by.map((nameItem) => (
                                    <tr key={nameItem}>
                                        <td className='AuthConsoleGrid__strong'>{nameItem}</td>
                                        <td>
                                            <FormattedMessage
                                                id='admin.session_policies.used_by.auth_policy'
                                                defaultMessage='Authentication policy'
                                            />
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>
                    </AdminPanel>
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
