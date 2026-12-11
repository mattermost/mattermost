// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type AuthenticationPolicyMode = 'enforced' | 'report_only' | 'off';
export type AuthenticationPolicyBuiltIn = '' | 'default' | 'emergency_access';
export type AuthenticationPolicyOutcomeType = 'require_mfa' | 'refuse';
export type AuthenticationPolicyIfNoMethod = 'set_up' | 'prompt_setup' | 'refuse';

export type AuthenticationPolicyCondition = {
    id?: string;
    expression?: string;
    ip_ranges?: string[];
    client_types?: string[];
    outcome: AuthenticationPolicyOutcomeType;
};

export type AuthenticationPolicy = {
    id: string;
    name: string;
    built_in?: AuthenticationPolicyBuiltIn;
    mode: AuthenticationPolicyMode;
    position: number;
    who?: string;
    roles?: string[];
    attribute_expression?: string;
    named_account_ids?: string[];
    allowed_provider_ids?: string[];
    mfa_required: boolean;
    mfa_methods?: string[];
    if_no_method?: AuthenticationPolicyIfNoMethod;
    extra_conditions?: AuthenticationPolicyCondition[];
    session_policy_id?: string;
    create_at?: number;
    update_at?: number;
};

export type AuthenticationPolicyOutcome = {
    policy_id: string;
    refusal?: string;
    mfa_required?: boolean;
    mfa_methods?: string[];
    if_no_method?: AuthenticationPolicyIfNoMethod;
    session_policy_id?: string;
    error?: string;
};

export type AuthenticationPolicyVerdict = AuthenticationPolicyOutcome & {
    report_only?: AuthenticationPolicyOutcome[];
};

export type AuthenticationPolicySimulationRequest = {
    user_ids: string[];
    provider_id?: string;
    client_type?: string;
    ip_address?: string;
};

export type AuthenticationPolicySimulationUserResult = {
    user_id: string;
    verdict?: AuthenticationPolicyVerdict;
};

export type AuthenticationPolicySimulation = {
    users: AuthenticationPolicySimulationUserResult[];
};

export type EmergencyAccessAccount = {
    user_id: string;
    username: string;
    email: string;
    has_password: boolean;
    has_second_step: boolean;
    ready: boolean;
};

export type EmergencyAccessPolicyPatch = {
    mode?: AuthenticationPolicyMode;
    named_account_ids?: string[];
};

export type EmergencySetupLinkIssue = {
    url: string;
    expires_at: number;
};

export type SessionPolicyBuiltIn = '' | 'default' | 'sso';
export type SessionPolicyWhenLimitReached = '' | 'end_lru' | 'refuse_new';
export type SessionPolicyAccessTokens = '' | 'allowed' | 'not_allowed';

export type SessionPolicy = {
    id: string;
    name: string;
    built_in?: SessionPolicyBuiltIn;
    max_length_web_hours?: number | null;
    max_length_desktop_hours?: number | null;
    max_length_mobile_hours?: number | null;
    web_length_hours?: number;
    desktop_length_hours?: number;
    mobile_length_hours?: number;
    extend_with_activity?: boolean;
    idle_timeout_minutes?: number | null;
    max_age_hours?: number | null;
    max_concurrent_sessions?: number | null;
    when_limit_reached?: SessionPolicyWhenLimitReached;
    access_tokens?: SessionPolicyAccessTokens;
    terminate_on_password_change?: boolean;
    environment_overrides?: string[];
    env_overridden?: string[];
    used_by?: string[];
    create_at?: number;
    update_at?: number;
};

export type SessionPolicyCheck = {
    warnings?: string[];
    ends_own_session?: boolean;
    blocks_admin_web?: boolean;
    single_session_refuse?: boolean;
};

export type SignInReportOnlyEntry = {
    policy_id: string;
    result: string;
    reason?: string;
};

export type SignInEvent = {
    id: string;
    create_at: number;
    last_at: number;
    count: number;
    event_type: string;
    result: string;
    reason?: string;
    user_id: string;
    session_id?: string;
    provider_id?: string;
    mfa_method?: string;
    credential_type?: string;
    id_token_check?: string;
    client_type?: string;
    user_agent?: string;
    ip_address?: string;
    policy_id?: string;
    report_only?: SignInReportOnlyEntry[];
};

export type SignInEventFilter = {
    user_id?: string;
    event_type?: string;
    result?: string;
    policy_id?: string;
    provider_id?: string;
    id_token_check?: string;
    since?: number;
    until?: number;
    page?: number;
    per_page?: number;
};

export type CopiedSettingsStatus = {
    copied_keys: string[];
    drifted_keys: string[];
    copied_at: number;
};

export type IdTokenCheckStats = {
    failed: number;
    last_failed_at?: number;
    last_failed_reason?: string;
    unverifiable: number;
    last_unverifiable_at?: number;
    last_unverifiable_reason?: string;
};

export type PendingSignInStatus = {
    purpose: 'second_step' | 'setup';
    provider_id?: string;
    methods?: string[];
    desktop_token?: boolean;
};
