// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

export type IdentityStatus = 'active' | 'degraded' | 'suspended' | 'disabled';

export type IssuerTemplate = 'generic_oidc' | 'github_actions' | 'entra_id' | 'gitlab_ci' | 'kubernetes';

export interface ClaimCondition {
    claim: string;
    operator: 'equals' | 'in' | 'matches';
    values: string[];
}

export interface Issuer {
    id: string;
    name: string;
    template: IssuerTemplate;
    issuer_url: string;
    key_source_type: 'discovery' | 'jwks_url' | 'uploaded';
    jwks_url?: string;
    uploaded_jwks?: string;
    allowed_algs: string[];
    default_audience: string;
    constraints?: ClaimCondition[];
    enabled: boolean;
    last_tested_at: number;
    last_test_error?: string;
    used_by?: number;
}

export interface TemplateField {
    key: string;
    label: string;
    required?: boolean;
    options?: string[];
}

export interface TemplateInfo {
    id: IssuerTemplate;
    name: string;
    issuer: string;
    fields: TemplateField[];
}

export interface Owner {
    user_id: string;
    username: string;
    display_name: string;
    active: boolean;
}

export type AuthMethodType = 'oidc_federation' | 'client_credentials' | 'static_token' | 'webhook_secret';

export interface ClientCredentialsConfig {
    client_id: string;
    secret_prefix?: string;
    previous_secret_expires_at?: number;
}

export interface Method {
    id: string;
    identity_id: string;
    type: AuthMethodType;
    name: string;
    enabled: boolean;
    expires_at?: number;
    last_used_at: number;
    last_address?: string;
    last_error?: string;
    use_count: number;
    issuer_id?: string;
    issuer_name?: string;
    template?: IssuerTemplate;
    subject?: string;
    audience?: string;
    audiences?: string[];
    audience_match?: 'exact' | 'pattern';
    oidc_config?: {subject_match: string; pin_claims?: string[]; pinned_ids?: Record<string, string>};
    client_credentials_config?: ClientCredentialsConfig;
}

export interface IssuedCredential {
    method_id: string;
    type: AuthMethodType;
    client_id?: string;
    client_secret?: string;
    token?: string;
    token_id?: string;
}

export interface Binding {
    id: string;
    kind: 'incoming_webhook' | 'bot_login' | 'plugin_trigger';
    target_ref: string;
    display_name: string;
    enabled: boolean;
    legacy_url_active?: boolean;
    legacy_last_used_at?: number;
    federated_last_used_at?: number;
}

export interface Identity {
    id: string;
    name: string;
    description: string;
    status: IdentityStatus;
    status_reason: string;
    degraded_since: number;
    suspended_by_admin: boolean;
    bot_user_id: string;
    bot_username?: string;
    use_workload_identity?: boolean;
    labels: string[];
    expires_at: number;
    created_at: number;
    last_authenticated: number;
    owners: Owner[];
    methods: Method[];
    bindings: Binding[];
    issued_credential?: IssuedCredential;
}

export interface Rule {
    key?: string;
    check: string;
    op?: 'is' | 'is_one_of' | 'matches' | 'matches_one_of' | 'pinned';
    values?: string[];
    must: string;
}

export interface PreviewAudience {
    values: string[];
    match: 'exact' | 'pattern';
    source: 'custom' | 'issuer_default' | 'site_url';
}

export interface Preview {
    config: Record<string, unknown>;
    rules: Rule[];
    audience?: PreviewAudience;
    snippet: string;
}

export interface Check {
    key?: string;
    name: string;
    result: 'pass' | 'fail' | 'skip';
    detail: string;
    expected?: string[];
    actual?: string[];
}

export interface MethodTestResult {
    mode?: 'token' | 'claims';
    checks: Check[];
    passed: boolean;
}

export interface ActivityEvent {
    id: string;
    timestamp: number;
    identity_id?: string;
    identity_name?: string;
    method_name?: string;
    issuer_name?: string;
    subject_truncated?: string;
    target_kind?: string;
    target_ref?: string;
    result: 'allowed' | 'refused';
    reason?: string;
    policy_name?: string;
    address?: string;
    count: number;
    report_only_result?: string;
    report_only_reason?: string;
}

export type PolicyMode = 'enforce' | 'report_only' | 'off';

export type PolicyMethodType = AuthMethodType;

export type PolicyTargetKind = 'incoming_webhook' | 'bot_login' | 'plugin_trigger';

export interface Policy {
    id: string;
    name: string;
    description?: string;
    position: number;
    mode: PolicyMode;
    built_in: boolean;
    applies_to: {all: boolean; labels?: string[]; owner_groups?: string[]; target_kinds?: PolicyTargetKind[]};
    allowed_method_types: PolicyMethodType[];
    allowed_issuer_ids?: string[];
    allowed_cidrs?: string[];
    static_rules: {max_age_days: number; expiry_required: boolean};
    token_rules: {
        default_lifetime_secs: number;
        max_lifetime_secs: number;
        max_concurrent_tokens: number;
        exchange_required: boolean;
        require_single_use_webhook_tokens?: boolean;
    };
    owner_rules: {min_owners: number; grace_period_days: number};
    allowed_target_kinds: PolicyTargetKind[];
}

export interface PolicyView extends Policy {
    report_only_refusals: number;
}

export interface PolicyTestRow {
    identity_id: string;
    identity_name: string;
    status: IdentityStatus;
    projected_status?: IdentityStatus;
    projected_reason?: string;
    method_warnings?: string[];
    policy_id?: string;
    policy_name?: string;
    policy_mode?: PolicyMode;
    is_draft: boolean;
}

export interface BotToken {
    id: string;
    description: string;
    create_at: number;
    expires_at: number;
    last_used_at: number;
    adopted: boolean;
}

export interface UnmanagedBot {
    user_id: string;
    username: string;
    display_name: string;
    description: string;
    adoptable: boolean;
    reason?: string;
}

export interface UnmanagedWebhook {
    ref: string;
    display_name: string;
    channel_id: string;
    team_id: string;
}

export interface UnmanagedInventory {
    bots: UnmanagedBot[];
    webhooks: UnmanagedWebhook[];
    min_owners?: number;
}

export interface ChannelOption {
    id: string;
    name: string;
    display_name: string;
    type: string;
}
