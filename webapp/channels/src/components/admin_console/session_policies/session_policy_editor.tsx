// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {
    SessionPolicy,
    SessionPolicyAccessTokens,
    SessionPolicyCheck,
    SessionPolicyWhenLimitReached,
} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

type Props = {
    policy?: SessionPolicy;
    licensed: boolean;
    onSaved: (policy: SessionPolicy) => void;
    onCancel: () => void;
};

export default function SessionPolicyEditor({policy, licensed, onSaved, onCancel}: Props) {
    const isNew = !policy;
    const isBuiltIn = Boolean(policy?.built_in);
    const readOnly = !licensed && !isBuiltIn;
    const envOverridden = new Set(policy?.env_overridden ?? []);

    const [name, setName] = useState(policy?.name ?? '');
    const [webHours, setWebHours] = useState(policy?.web_length_hours ?? 720);
    const [desktopHours, setDesktopHours] = useState(policy?.desktop_length_hours ?? 720);
    const [mobileHours, setMobileHours] = useState(policy?.mobile_length_hours ?? 720);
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
        web_length_hours: webHours,
        desktop_length_hours: desktopHours,
        mobile_length_hours: mobileHours,
        extend_with_activity: extendWithActivity,
        idle_timeout_minutes: idleMinutes,
        max_age_hours: maxAgeHours,
        max_concurrent_sessions: maxConcurrent,
        when_limit_reached: whenLimit,
        access_tokens: accessTokens,
    });

    const handleSave = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        const payload = buildPayload();
        try {
            if (!checkWarning) {
                const check = await Client4.checkSessionPolicy(payload);
                if (check.ends_own_session || check.blocks_admin_web || check.single_session_refuse) {
                    setCheckWarning(check);
                    return;
                }
            }
            const saved = isNew ?
                await Client4.createSessionPolicy(payload) :
                await Client4.updateSessionPolicy(policy.id, payload);
            onSaved(saved);
        } catch (err: any) {
            setError(err?.message || 'Failed to save session policy');
        }
    };

    return (
        <form
            className='SessionPolicyEditor'
            onSubmit={handleSave}
        >
            <h2>{isNew ? 'New session policy' : policy.name}</h2>

            {error && <div role='alert'>{error}</div>}

            {checkWarning && (
                <div
                    role='alert'
                    className='alert alert-warning'
                >
                    <FormattedMessage
                        id='admin.session_policies.lockout_warning'
                        defaultMessage='Saving this policy may lock out sessions or administrators. Submit again to confirm.'
                    />
                </div>
            )}

            <div>
                <label htmlFor='sp-name'>{'Name'}</label>
                <input
                    id='sp-name'
                    type='text'
                    value={name}
                    disabled={readOnly || isBuiltIn}
                    onChange={(e) => setName(e.target.value)}
                />
            </div>

            <div>
                <label htmlFor='sp-web'>{'Web session length (hours)'}</label>
                <input
                    id='sp-web'
                    type='number'
                    value={webHours}
                    disabled={readOnly || envOverridden.has('web_length_hours')}
                    onChange={(e) => setWebHours(Number(e.target.value))}
                />
            </div>

            <div>
                <label htmlFor='sp-desktop'>{'Desktop session length (hours)'}</label>
                <input
                    id='sp-desktop'
                    type='number'
                    value={desktopHours}
                    disabled={readOnly || envOverridden.has('desktop_length_hours')}
                    onChange={(e) => setDesktopHours(Number(e.target.value))}
                />
            </div>

            <div>
                <label htmlFor='sp-mobile'>{'Mobile session length (hours)'}</label>
                <input
                    id='sp-mobile'
                    type='number'
                    value={mobileHours}
                    disabled={readOnly || envOverridden.has('mobile_length_hours')}
                    onChange={(e) => setMobileHours(Number(e.target.value))}
                />
            </div>

            <label>
                <input
                    type='checkbox'
                    checked={extendWithActivity}
                    disabled={readOnly || envOverridden.has('extend_with_activity')}
                    onChange={(e) => setExtendWithActivity(e.target.checked)}
                />
                {'Extend session length with activity'}
            </label>

            <div>
                <label htmlFor='sp-idle'>{'Idle timeout (minutes)'}</label>
                <input
                    id='sp-idle'
                    type='number'
                    value={idleMinutes}
                    disabled={readOnly || envOverridden.has('idle_timeout_minutes')}
                    onChange={(e) => setIdleMinutes(Number(e.target.value))}
                />
                {extendWithActivity && (
                    <span data-testid='idle-not-used'>{'Not used while extending with activity'}</span>
                )}
            </div>

            <div>
                <label htmlFor='sp-max-age'>{'Maximum session age (hours)'}</label>
                <input
                    id='sp-max-age'
                    type='number'
                    value={maxAgeHours}
                    disabled={readOnly}
                    onChange={(e) => setMaxAgeHours(Number(e.target.value))}
                />
            </div>

            <div>
                <label htmlFor='sp-max-concurrent'>{'Maximum concurrent sessions'}</label>
                <input
                    id='sp-max-concurrent'
                    type='number'
                    value={maxConcurrent}
                    disabled={readOnly}
                    onChange={(e) => setMaxConcurrent(Number(e.target.value))}
                />
            </div>

            <div>
                <label htmlFor='sp-when-limit'>{'When limit is reached'}</label>
                <select
                    id='sp-when-limit'
                    value={whenLimit}
                    disabled={readOnly}
                    onChange={(e) => setWhenLimit(e.target.value as SessionPolicyWhenLimitReached)}
                >
                    <option value='end_lru'>{'End least recently used session'}</option>
                    <option value='refuse_new'>{'Refuse new sign-in'}</option>
                </select>
            </div>

            <div>
                <label htmlFor='sp-pats'>{'Personal access tokens'}</label>
                <select
                    id='sp-pats'
                    value={accessTokens}
                    disabled={readOnly}
                    onChange={(e) => setAccessTokens(e.target.value as SessionPolicyAccessTokens)}
                >
                    <option value='allowed'>{'Allowed'}</option>
                    <option value='not_allowed'>{'Not allowed'}</option>
                </select>
            </div>

            <div>
                <button
                    type='submit'
                    disabled={readOnly}
                >
                    {'Save'}
                </button>
                <button
                    type='button'
                    onClick={onCancel}
                >
                    {'Cancel'}
                </button>
            </div>
        </form>
    );
}
