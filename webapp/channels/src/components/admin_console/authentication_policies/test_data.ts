// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {AuthenticationPolicy, SessionPolicy, SignInEvent} from '@mattermost/types/authentication_policies';

// Objects as the server sends them.

export function testPolicy(policy: Partial<AuthenticationPolicy>): AuthenticationPolicy {
    return {
        id: 'policy',
        name: 'Policy',
        position: 1,
        mode: 'enforced',
        built_in: '',
        who: '"system_admin" in user.roles',
        named_account_ids: [],
        extra_conditions: [],
        mfa_required: false,
        mfa_methods: [],
        if_no_method: '',
        allowed_provider_ids: ['email'],
        session_policy_id: '',
        settings: {},
        create_at: 1,
        update_at: 1,
        ...policy,
    };
}

export function testSessionPolicy(policy: Partial<SessionPolicy>): SessionPolicy {
    return {
        id: 'session_policy',
        name: 'Session policy',
        built_in: '',
        max_length_web_hours: null,
        max_length_desktop_hours: null,
        max_length_mobile_hours: null,
        idle_timeout_minutes: null,
        extend_with_activity: null,
        terminate_on_password_change: null,
        max_age_hours: null,
        max_concurrent_sessions: null,
        when_limit_reached: '',
        access_tokens: '',
        create_at: 1,
        update_at: 1,
        ...policy,
    };
}

export const defaultSessionPolicy = testSessionPolicy({
    id: 'def',
    name: 'Default',
    built_in: 'default',
    max_length_web_hours: 720,
    max_length_desktop_hours: 720,
    max_length_mobile_hours: 720,
    idle_timeout_minutes: 43200,
    extend_with_activity: false,
    terminate_on_password_change: false,
});

export const ssoSessionPolicy = testSessionPolicy({
    id: 'sso',
    name: 'Single sign-on',
    built_in: 'sso',
    max_length_web_hours: 720,
});

export function testSignInEvent(event: Partial<SignInEvent>): SignInEvent {
    return {
        id: 'event',
        create_at: 1000,
        last_at: 1000,
        count: 1,
        event_type: 'sign_in',
        result: 'success',
        user_id: 'u1',
        ...event,
    };
}
