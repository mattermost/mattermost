// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type AuthenticationPolicyMode = 'enforced' | 'report_only' | 'off';
export type AuthenticationPolicyBuiltIn = '' | 'default' | 'emergency_access';
export type AuthenticationPolicyOutcomeType = 'require_mfa' | 'refuse';
export type AuthenticationPolicyIfNoMethod = 'set_up' | 'refuse';

export type AuthenticationPolicyCondition = {
    expression: string;
    outcome: AuthenticationPolicyOutcomeType;
};

export type AuthenticationPolicySettings = {
    enable_multifactor_authentication?: boolean;
    enforce_multifactor_authentication?: boolean;
    guest_enforce_multifactor_authentication?: boolean;
    ask_mfa_after_single_sign_on?: boolean;
};

export type AuthenticationPolicy = {
    id: string;
    name: string;
    position: number;
    mode: AuthenticationPolicyMode;
    built_in: AuthenticationPolicyBuiltIn;
    who: string;
    named_account_ids: string[] | null;
    extra_conditions: AuthenticationPolicyCondition[] | null;
    mfa_required: boolean;
    mfa_methods: string[] | null;
    if_no_method: AuthenticationPolicyIfNoMethod | '';
    allowed_provider_ids: string[] | null;
    session_policy_id: string;
    settings: AuthenticationPolicySettings;
    create_at: number;
    update_at: number;
};

export type AuthenticationPolicyRefusal = '' | 'provider_not_allowed' | 'condition_refused' | 'mfa_method_missing';

export type AuthenticationPolicyOutcome = {
    policy_id: string;
    policy_name: string;
    built_in: AuthenticationPolicyBuiltIn;
    refusal: AuthenticationPolicyRefusal;
    mfa_required: boolean;
    mfa_methods: string[] | null;
    if_no_method: AuthenticationPolicyIfNoMethod | '';
    session_policy_id: string;
    error?: string;
};

export type AuthenticationPolicyVerdict = AuthenticationPolicyOutcome & {
    report_only: AuthenticationPolicyOutcome[];
};

export type AuthenticationPolicySignIn = {
    provider_id: string;
    ip_address: string;
    client: string;
    browser: string;
};

export type AuthenticationPolicySimulationRequest = {
    policy?: Partial<AuthenticationPolicy>;
    user_ids: string[];
    sign_in?: AuthenticationPolicySignIn;
};

export type AuthenticationPolicySimulationUserResult = {
    user_id: string;
    verdict?: AuthenticationPolicyVerdict;
    refusal: AuthenticationPolicyRefusal;
    set_up: boolean;
    error?: string;
};

export type AuthenticationPolicySimulationCounts = {
    policy_id: string;
    matches: number;
    decides: number;
    report_only: number;
    provider_refusals: number;
    condition_refusals: number;
    mfa_missing_refusals: number;
    mfa_set_ups: number;
    taken_by: Record<string, number> | null;
};

export type AuthenticationPolicySimulationWarningKind = 'never_applies' | 'hidden' | 'hides_stricter' | 'admins_locked_out' | 'no_emergency_account_ready';

export type AuthenticationPolicySimulationWarning = {
    kind: AuthenticationPolicySimulationWarningKind;
    policy_id?: string;
    other_policy_id?: string;
    count: number;
};

export type AuthenticationPolicySimulation = {
    users: AuthenticationPolicySimulationUserResult[];
    policies: AuthenticationPolicySimulationCounts[];
    warnings: AuthenticationPolicySimulationWarning[];
    conditions_checked: boolean;
    system_admins: number;
    system_admins_refused: number;
    emergency_accounts_ready: number;
    truncated: boolean;
};

export type EmergencyAccessAccount = {
    user_id: string;
    username: string;
    active: boolean;
    has_password: boolean;
    authenticator_app: boolean;
    ready: boolean;
};

export type EmergencyAccessPolicyPatch = {
    mode: AuthenticationPolicyMode;
    named_account_ids: string[];
    allowed_provider_ids: string[];
};

export type EmergencySetupLinkIssue = {
    link: string;
    expires_at: number;
};

export type EmergencySetupStart = {
    secret: string;
    qr_code: string;
    confirm_token: string;
    confirm_expires_at: number;
};

export type SessionPolicyBuiltIn = '' | 'default' | 'sso';
export type SessionPolicyWhenLimitReached = '' | 'end_lru' | 'refuse_new';
export type SessionPolicyAccessTokens = '' | 'allowed' | 'not_allowed';

// A limit that is null is the Default policy's.
export type SessionPolicy = {
    id: string;
    name: string;
    built_in: SessionPolicyBuiltIn;
    max_length_web_hours: number | null;
    max_length_desktop_hours: number | null;
    max_length_mobile_hours: number | null;
    idle_timeout_minutes: number | null;
    extend_with_activity: boolean | null;
    terminate_on_password_change: boolean | null;
    max_age_hours: number | null;
    max_concurrent_sessions: number | null;
    when_limit_reached: SessionPolicyWhenLimitReached;
    access_tokens: SessionPolicyAccessTokens;
    create_at: number;
    update_at: number;
    environment_overrides?: string[];
};

export type SessionPolicyWarning = 'ends_own_session' | 'admins_web_not_allowed' | 'refuse_at_one_session';

export type SessionPolicyCheck = {
    warnings: SessionPolicyWarning[] | null;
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
    desktop: boolean;
    expires_at: number;
};

export type PendingSignInResult = {
    redirect_url: string;
};
