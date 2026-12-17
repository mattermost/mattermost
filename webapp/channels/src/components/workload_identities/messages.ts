// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {defineMessages} from 'react-intl';

export const WI_MESSAGES = defineMessages({
    'wi.nav.identities': {
        id: 'wi.nav.identities',
        defaultMessage: 'Workload Identities',
        description: 'Page title and navigation label for Workload Identities under Integrations.',
    },
    'wi.nav.issuers': {
        id: 'wi.nav.issuers',
        defaultMessage: 'Trusted Issuers',
        description: 'Page title and System Console sidebar label for Trusted Issuers under Workload Identities.',
    },
    'wi.nav.policies': {
        id: 'wi.nav.policies',
        defaultMessage: 'Workload Policies',
        description: 'Page title and System Console sidebar label for Workload Policies under Workload Identities.',
    },
    'wi.nav.activity': {
        id: 'wi.nav.activity',
        defaultMessage: 'Workload Activity Log',
        description: 'Page title and System Console sidebar label for the Workload Activity Log.',
    },
    'wi.common.never': {
        id: 'wi.common.never',
        defaultMessage: 'Never',
        description: 'Shown in timestamp cells when a workload identity, method, or issuer has never been used or tested.',
    },
    'wi.common.edit': {
        id: 'wi.common.edit',
        defaultMessage: 'Edit',
        description: 'Button label to edit a workload identity issuer or policy.',
    },
    'wi.common.delete': {
        id: 'wi.common.delete',
        defaultMessage: 'Delete',
        description: 'Button label to delete a workload identity, method, issuer, or policy.',
    },
    'wi.common.remove': {
        id: 'wi.common.remove',
        defaultMessage: 'Remove',
        description: 'Button label to remove a target binding or owner from a workload identity.',
    },
    'wi.common.save': {
        id: 'wi.common.save',
        defaultMessage: 'Save',
        description: 'Primary submit button label on workload identity edit forms.',
    },
    'wi.common.create': {
        id: 'wi.common.create',
        defaultMessage: 'Create',
        description: 'Primary submit button label when creating a new workload identity.',
    },
    'wi.common.cancel': {
        id: 'wi.common.cancel',
        defaultMessage: 'Cancel',
        description: 'Secondary button label to cancel a workload identity form.',
    },
    'wi.common.back': {
        id: 'wi.common.back',
        defaultMessage: 'Back',
        description: 'Back button label on workload identity detail and editor pages.',
    },
    'wi.common.copy': {
        id: 'wi.common.copy',
        defaultMessage: 'Copy',
        description: 'Button label to copy a workload identity Caller URL or setup snippet.',
    },
    'wi.common.copied': {
        id: 'wi.common.copied',
        defaultMessage: 'Copied',
        description: 'Confirmation label shown briefly after copying a value in Workload Identities.',
    },
    'wi.common.copy_client_id': {
        id: 'wi.common.copy_client_id',
        defaultMessage: 'Copy client ID',
        description: 'Button label to copy the generated workload client ID.',
    },
    'wi.common.copy_client_secret': {
        id: 'wi.common.copy_client_secret',
        defaultMessage: 'Copy client secret',
        description: 'Button label to copy the generated workload client secret.',
    },
    'wi.common.copy_token': {
        id: 'wi.common.copy_token',
        defaultMessage: 'Copy token',
        description: 'Button label to copy a generated workload static token.',
    },
    'wi.common.actions': {
        id: 'wi.common.actions',
        defaultMessage: 'Actions',
        description: 'Visually hidden column header for row action buttons in Workload Identities tables.',
    },
    'wi.common.more_actions': {
        id: 'wi.common.more_actions',
        defaultMessage: 'More actions',
        description: 'Accessible label for the overflow actions menu on a workload identity.',
    },
    'wi.common.dismiss': {
        id: 'wi.common.dismiss',
        defaultMessage: 'Dismiss',
        description: 'Button label to dismiss a one-time secret card or notice.',
    },
    'wi.issuers.delete_in_use_tooltip': {
        id: 'wi.issuers.delete_in_use_tooltip',
        defaultMessage: 'Remove the methods using this issuer before deleting it.',
        description: 'Tooltip explaining why an in-use trusted issuer cannot be deleted.',
    },
    'wi.placeholder.labels': {
        id: 'wi.placeholder.labels',
        defaultMessage: 'prod, ci',
        description: 'Example placeholder for comma-separated workload identity labels.',
    },
    'wi.placeholder.owners': {
        id: 'wi.placeholder.owners',
        defaultMessage: 'alice, bob',
        description: 'Example placeholder for comma-separated co-owner usernames.',
    },
    'wi.placeholder.bot_username': {
        id: 'wi.placeholder.bot_username',
        defaultMessage: 'deploy-bot',
        description: 'Example placeholder for a new bot username.',
    },
    'wi.placeholder.jwt': {
        id: 'wi.placeholder.jwt',
        defaultMessage: 'eyJhbGciOi...',
        description: 'Placeholder showing the start of a base64-encoded JWT.',
    },
    'wi.placeholder.method_name': {
        id: 'wi.placeholder.method_name',
        defaultMessage: 'e.g. ci-deploy',
        description: 'Placeholder for the authentication method name input.',
    },
    'wi.unmanaged.show_system_bots': {
        id: 'wi.unmanaged.show_system_bots',
        defaultMessage: 'Show system and plugin bots',
        description: 'Checkbox label to include built-in system bots and plugin-owned bots in the unmanaged bots list.',
    },
    'wi.wizard.webhook_section_title': {
        id: 'wi.wizard.webhook_section_title',
        defaultMessage: 'Incoming webhook',
        description: 'Section title for the incoming webhook capability in the workload identity creation wizard.',
    },
    'wi.wizard.webhook_section_subtitle': {
        id: 'wi.wizard.webhook_section_subtitle',
        defaultMessage: 'Optionally create an incoming webhook bound to this workload identity.',
        description: 'Section subtitle explaining the incoming webhook capability in the workload identity creation wizard.',
    },
    'wi.wizard.field_owners_required': {
        id: 'wi.wizard.field_owners_required',
        defaultMessage: 'Additional owner usernames',
        description: 'Field label for required co-owner usernames when policy requires more than one owner.',
    },
    'wi.wizard.field_owners_required_hint': {
        id: 'wi.wizard.field_owners_required_hint',
        defaultMessage: 'Policy requires at least {total} owners. You are added automatically; enter at least {additional} co-owner username(s).',
        description: 'Helper text explaining how many co-owners are required by policy when creating a workload identity.',
    },
    'wi.common.optional': {
        id: 'wi.common.optional',
        defaultMessage: 'optional',
        description: 'Badge or hint marking an optional field in Workload Identities forms.',
    },
    'wi.common.add': {
        id: 'wi.common.add',
        defaultMessage: 'Add',
        description: 'Generic button label to add an item to a list.',
    },
    'wi.status.active': {
        id: 'wi.status.active',
        defaultMessage: 'Active',
        description: 'Status tag indicating an active workload identity, owner, or authentication method.',
    },
    'wi.status.degraded': {
        id: 'wi.status.degraded',
        defaultMessage: 'Degraded',
        description: 'Status tag indicating a workload identity has fewer active owners than its policy requires.',
    },
    'wi.status.suspended': {
        id: 'wi.status.suspended',
        defaultMessage: 'Suspended',
        description: 'Status tag indicating a workload identity or authentication method is suspended and refuses requests.',
    },
    'wi.status.disabled': {
        id: 'wi.status.disabled',
        defaultMessage: 'Disabled',
        description: 'Status tag indicating a disabled workload identity resource.',
    },
    'wi.issuers.intro': {
        id: 'wi.issuers.intro',
        defaultMessage: 'Trusted issuers are the identity providers whose tokens a workload may present. Each federated method points at one issuer.',
        description: 'Introductory description at the top of the Trusted Issuers page in System Console.',
    },
    'wi.issuers.add': {
        id: 'wi.issuers.add',
        defaultMessage: 'Add trusted issuer',
        description: 'Button label and page heading to create a new trusted OIDC issuer.',
    },
    'wi.issuers.panel_title': {
        id: 'wi.issuers.panel_title',
        defaultMessage: 'Trusted issuers',
        description: 'Panel heading for the list of configured trusted OIDC issuers.',
    },
    'wi.issuers.empty_title': {
        id: 'wi.issuers.empty_title',
        defaultMessage: 'No trusted issuers yet',
        description: 'Empty state heading when no trusted issuers have been added.',
    },
    'wi.issuers.empty_description': {
        id: 'wi.issuers.empty_description',
        defaultMessage: "Add the identity provider that issues your workloads' tokens, such as GitHub Actions or your own OIDC server.",
        description: 'Empty state description explaining what trusted issuers are.',
    },
    'wi.issuers.col_name': {
        id: 'wi.issuers.col_name',
        defaultMessage: 'Issuer',
        description: 'Column header for the trusted issuer name and URL.',
    },
    'wi.issuers.col_used_by': {
        id: 'wi.issuers.col_used_by',
        defaultMessage: 'Used by',
        description: 'Column header showing how many authentication methods reference a trusted issuer.',
    },
    'wi.issuers.col_last_test': {
        id: 'wi.issuers.col_last_test',
        defaultMessage: 'Last test',
        description: 'Column header showing when a trusted issuer key check was last run.',
    },
    'wi.issuers.used_by': {
        id: 'wi.issuers.used_by',
        defaultMessage: '{count} methods',
        description: 'Cell text showing the number of authentication methods using a trusted issuer; {count} is an integer.',
    },
    'wi.issuers.test': {
        id: 'wi.issuers.test',
        defaultMessage: 'Test',
        description: 'Action button label to test OIDC discovery or JWKS loading for a trusted issuer.',
    },
    'wi.issuers.test_ok': {
        id: 'wi.issuers.test_ok',
        defaultMessage: 'Issuer keys loaded ({count} keys).',
        description: 'Success notice after testing a trusted issuer; {count} is the number of public keys fetched.',
    },
    'wi.issuers.test_failed': {
        id: 'wi.issuers.test_failed',
        defaultMessage: 'Issuer test failed',
        description: 'Error prefix shown when testing a trusted issuer fails.',
    },
    'wi.issuers.delete_confirm': {
        id: 'wi.issuers.delete_confirm',
        defaultMessage: 'Delete the trusted issuer {name}?',
        description: 'Confirmation prompt before deleting a trusted issuer; {name} is the issuer display name.',
    },
    'wi.issuers.edit_title': {
        id: 'wi.issuers.edit_title',
        defaultMessage: 'Edit trusted issuer',
        description: 'Page title when editing an existing trusted issuer.',
    },
    'wi.issuers.form_title': {
        id: 'wi.issuers.form_title',
        defaultMessage: 'Issuer details',
        description: 'Panel heading on the create/edit trusted issuer form.',
    },
    'wi.issuers.field_name': {
        id: 'wi.issuers.field_name',
        defaultMessage: 'Name',
        description: 'Form label for the display name of a trusted issuer.',
    },
    'wi.issuers.field_template': {
        id: 'wi.issuers.field_template',
        defaultMessage: 'Template',
        description: 'Form label for choosing the provider template (GitHub Actions, GitLab CI, etc.) of a trusted issuer.',
    },
    'wi.issuers.field_url': {
        id: 'wi.issuers.field_url',
        defaultMessage: 'Issuer URL',
        description: 'Form label for the OIDC issuer URL (iss claim).',
    },
    'wi.issuers.field_keys': {
        id: 'wi.issuers.field_keys',
        defaultMessage: 'Public keys',
        description: 'Form label for choosing how public signing keys are obtained for a trusted issuer.',
    },
    'wi.issuers.keys_discovery': {
        id: 'wi.issuers.keys_discovery',
        defaultMessage: 'Discover from the issuer (recommended)',
        description: 'Dropdown option to fetch JWKS via OIDC discovery (.well-known/openid-configuration).',
    },
    'wi.issuers.keys_jwks_url': {
        id: 'wi.issuers.keys_jwks_url',
        defaultMessage: 'JWKS URL',
        description: 'Dropdown option to fetch public signing keys from an explicit JWKS URL.',
    },
    'wi.issuers.keys_uploaded': {
        id: 'wi.issuers.keys_uploaded',
        defaultMessage: 'Uploaded JWKS',
        description: 'Dropdown option to supply a static JWKS JSON document directly.',
    },
    'wi.issuers.field_jwks_url': {
        id: 'wi.issuers.field_jwks_url',
        defaultMessage: 'JWKS URL',
        description: 'Input label for the explicit JWKS endpoint URL.',
    },
    'wi.issuers.field_uploaded': {
        id: 'wi.issuers.field_uploaded',
        defaultMessage: 'JWKS JSON',
        description: 'Textarea label for pasting a JSON Web Key Set document.',
    },
    'wi.issuers.field_algs': {
        id: 'wi.issuers.field_algs',
        defaultMessage: 'Allowed signing algorithms (comma separated)',
        description: 'Input label for comma-separated JWT signing algorithms such as RS256 and ES256.',
    },
    'wi.issuers.field_audience': {
        id: 'wi.issuers.field_audience',
        defaultMessage: 'Default audience',
        description: 'Input label for the default expected aud claim on tokens from this issuer.',
    },
    'wi.issuers.field_enabled': {
        id: 'wi.issuers.field_enabled',
        defaultMessage: 'Enabled',
        description: 'Switch label to enable or disable a trusted issuer.',
    },
    'wi.identities.add': {
        id: 'wi.identities.add',
        defaultMessage: 'Add workload identity',
        description: 'Primary button and page title to create a new workload identity.',
    },
    'wi.identities.intro': {
        id: 'wi.identities.intro',
        defaultMessage: 'A workload identity lets an automation authenticate with short-lived federated tokens from a trusted issuer instead of static secrets.',
        description: 'Introductory description at the top of the Workload Identities page under Integrations.',
    },
    'wi.identities.panel_title': {
        id: 'wi.identities.panel_title',
        defaultMessage: 'Workload identities',
        description: 'Panel heading for the list of managed workload identities.',
    },
    'wi.identities.empty_title': {
        id: 'wi.identities.empty_title',
        defaultMessage: 'No workload identities yet',
        description: 'Empty state heading when no workload identities have been created.',
    },
    'wi.identities.empty_description': {
        id: 'wi.identities.empty_description',
        defaultMessage: 'Create one for each automation, then add the federated method its workload will sign in with.',
        description: 'Empty state description encouraging admins to create a workload identity.',
    },
    'wi.identities.col_name': {
        id: 'wi.identities.col_name',
        defaultMessage: 'Identity',
        description: 'Column header for the workload identity name.',
    },
    'wi.identities.col_bot': {
        id: 'wi.identities.col_bot',
        defaultMessage: 'Bot account',
        description: 'Column header for the bot account bound to a workload identity.',
    },
    'wi.identities.col_status': {
        id: 'wi.identities.col_status',
        defaultMessage: 'Status',
        description: 'Column header for the status of a workload identity.',
    },
    'wi.identities.col_last_used': {
        id: 'wi.identities.col_last_used',
        defaultMessage: 'Last used',
        description: 'Column header for when a workload identity was last used.',
    },
    'wi.identities.tab_managed': {
        id: 'wi.identities.tab_managed',
        defaultMessage: 'Managed ({count})',
        description: 'Tab label showing managed workload identities; {count} is the number of identities.',
    },
    'wi.identities.tab_unmanaged': {
        id: 'wi.identities.tab_unmanaged',
        defaultMessage: 'Unmanaged ({count})',
        description: 'Tab label showing unmanaged bots and incoming webhooks; {count} is their total.',
    },
    'wi.identities.form_title': {
        id: 'wi.identities.form_title',
        defaultMessage: 'New workload identity',
        description: 'Panel heading on the create workload identity form.',
    },
    'wi.identities.detail_title': {
        id: 'wi.identities.detail_title',
        defaultMessage: 'Workload identity',
        description: 'Fallback page title while loading a workload identity detail view.',
    },
    'wi.identities.manage': {
        id: 'wi.identities.manage',
        defaultMessage: 'Manage',
        description: 'Button label on a workload identity row to open its detail view.',
    },
    'wi.identities.webhook_only': {
        id: 'wi.identities.webhook_only',
        defaultMessage: 'Webhook only',
        description: 'Badge or cell text indicating a workload identity has no bot account and only serves webhooks.',
    },
    'wi.identities.adopted_webhook_name': {
        id: 'wi.identities.adopted_webhook_name',
        defaultMessage: 'Adopted webhook',
        description: 'Fallback name when adopting an unnamed incoming webhook into a new workload identity.',
    },
    'wi.identities.delete_confirm': {
        id: 'wi.identities.delete_confirm',
        defaultMessage: 'Delete workload identity {name}?',
        description: 'Confirmation dialog text before deleting a workload identity; {name} is its name.',
    },
    'wi.identities.resumed': {
        id: 'wi.identities.resumed',
        defaultMessage: 'Identity resumed.',
        description: 'Notice shown after resuming a suspended workload identity.',
    },
    'wi.identities.suspended': {
        id: 'wi.identities.suspended',
        defaultMessage: 'Identity suspended. Active tokens and webhook JWTs have been revoked.',
        description: 'Notice shown after suspending a workload identity.',
    },
    'wi.identities.tokens_ended': {
        id: 'wi.identities.tokens_ended',
        defaultMessage: 'All tokens ended.',
        description: 'Notice shown after revoking all tokens for a workload identity.',
    },
    'wi.identities.bot_enforced': {
        id: 'wi.identities.bot_enforced',
        defaultMessage: 'Workload identity only',
        description: 'Tag indicating the bot account refuses non-workload credentials.',
    },
    'wi.identities.bot_legacy_allowed': {
        id: 'wi.identities.bot_legacy_allowed',
        defaultMessage: 'Legacy bot tokens allowed',
        description: 'Warning tag indicating an adopted bot still permits legacy static access tokens.',
    },
    'wi.identities.governed_by': {
        id: 'wi.identities.governed_by',
        defaultMessage: 'Governed by {name}',
        description: 'Subtitle showing which workload policy governs an identity; {name} is the policy name.',
    },
    'wi.identities.bot_enforcement_notice': {
        id: 'wi.identities.bot_enforcement_notice',
        defaultMessage: 'This bot still accepts non-workload credentials',
        description: 'Warning banner title on an adopted bot whose workload-identity-only enforcement is off.',
    },
    'wi.identities.bot_enforcement_hint': {
        id: 'wi.identities.bot_enforcement_hint',
        defaultMessage: 'Enable enforcement to revoke existing static tokens and require all credentials to come from this workload identity.',
        description: 'Warning banner body explaining what enabling bot workload-identity enforcement does.',
    },
    'wi.identities.bot_enforcement_enabled': {
        id: 'wi.identities.bot_enforcement_enabled',
        defaultMessage: 'Bot now requires workload identity credentials only.',
        description: 'Confirmation notice after enabling workload-identity-only enforcement on a bot.',
    },
    'wi.identities.enable_bot_enforcement': {
        id: 'wi.identities.enable_bot_enforcement',
        defaultMessage: 'Require workload identity only',
        description: 'Button label to turn on workload-identity-only enforcement for an adopted bot.',
    },
    'wi.identities.field_name': {
        id: 'wi.identities.field_name',
        defaultMessage: 'Name',
        description: 'Form label for the workload identity name.',
    },
    'wi.identities.field_description': {
        id: 'wi.identities.field_description',
        defaultMessage: 'Description',
        description: 'Form label for the workload identity description.',
    },
    'wi.identities.field_labels': {
        id: 'wi.identities.field_labels',
        defaultMessage: 'Labels (comma separated)',
        description: 'Form label for comma-separated policy-matching labels on a workload identity.',
    },
    'wi.identities.field_bot_mode': {
        id: 'wi.identities.field_bot_mode',
        defaultMessage: 'Bot account',
        description: 'Segmented control label choosing how a bot account is attached when creating an identity.',
    },
    'wi.identities.field_bot_mode_hint': {
        id: 'wi.identities.field_bot_mode_hint',
        defaultMessage: 'Create a new bot without a static token, adopt an existing unmanaged bot, or skip attaching a bot.',
        description: 'Helper text explaining the three bot attachment options when creating a workload identity.',
    },
    'wi.identities.bot_mode_new': {
        id: 'wi.identities.bot_mode_new',
        defaultMessage: 'Create a new bot',
        description: 'Segmented option to create a new workload-identity-only bot inline.',
    },
    'wi.identities.bot_mode_existing': {
        id: 'wi.identities.bot_mode_existing',
        defaultMessage: 'Use existing',
        description: 'Segmented option to attach an existing unmanaged bot account.',
    },
    'wi.identities.bot_mode_none': {
        id: 'wi.identities.bot_mode_none',
        defaultMessage: 'No bot',
        description: 'Segmented option to create an identity with no bot account.',
    },
    'wi.identities.bot_avatar_choose': {
        id: 'wi.identities.bot_avatar_choose',
        defaultMessage: 'Choose avatar',
        description: 'Button label to select a profile image for a newly created bot.',
    },
    'wi.identities.bot_avatar_reset': {
        id: 'wi.identities.bot_avatar_reset',
        defaultMessage: 'Reset',
        description: 'Button label to clear the selected custom bot avatar.',
    },
    'wi.memberships.title': {
        id: 'wi.memberships.title',
        defaultMessage: 'Teams & channels',
        description: 'Panel title for managing which teams and channels a workload identity bot belongs to.',
    },
    'wi.memberships.subtitle': {
        id: 'wi.memberships.subtitle',
        defaultMessage: 'Add this bot to teams and channels so it can post and respond there.',
        description: 'Panel subtitle for managing bot team and channel memberships.',
    },
    'wi.memberships.team_label': {
        id: 'wi.memberships.team_label',
        defaultMessage: 'Team',
        description: 'Select label for choosing a team to add the bot to.',
    },
    'wi.memberships.channel_label': {
        id: 'wi.memberships.channel_label',
        defaultMessage: 'Channel',
        description: 'Select label for choosing a channel to add the bot to.',
    },
    'wi.memberships.add_team': {
        id: 'wi.memberships.add_team',
        defaultMessage: 'Add to team',
        description: 'Button label to add the bot to the selected team.',
    },
    'wi.memberships.add_channel': {
        id: 'wi.memberships.add_channel',
        defaultMessage: 'Add to channel',
        description: 'Button label to add the bot to the selected channel.',
    },
    'wi.memberships.no_teams': {
        id: 'wi.memberships.no_teams',
        defaultMessage: 'This bot is not a member of any team yet.',
        description: 'Empty state text when a bot has no team memberships.',
    },
    'wi.memberships.no_channels': {
        id: 'wi.memberships.no_channels',
        defaultMessage: 'Not in any channels in this team yet.',
        description: 'Empty state text when a bot has no channel memberships in the selected team.',
    },
    'wi.identities.field_bot_username': {
        id: 'wi.identities.field_bot_username',
        defaultMessage: 'Bot username',
        description: 'Input label for the username of a newly created inline bot.',
    },
    'wi.identities.field_bot_display_name': {
        id: 'wi.identities.field_bot_display_name',
        defaultMessage: 'Bot display name',
        description: 'Input label for the display name of a newly created inline bot.',
    },
    'wi.identities.new_bot_hint': {
        id: 'wi.identities.new_bot_hint',
        defaultMessage: 'Creates a new bot owned by you with no static access token. Only this workload identity can issue credentials for it.',
        description: 'Helper text under the inline bot creation fields.',
    },
    'wi.identities.field_existing_bot': {
        id: 'wi.identities.field_existing_bot',
        defaultMessage: 'Existing bot account',
        description: 'Select label for choosing an existing unmanaged bot account.',
    },
    'wi.identities.webhook_only_hint': {
        id: 'wi.identities.webhook_only_hint',
        defaultMessage: 'No bot account will be attached. You can bind incoming webhooks to this identity.',
        description: 'Helper text shown when creating a webhook-only identity.',
    },
    'wi.identities.suspend': {
        id: 'wi.identities.suspend',
        defaultMessage: 'Suspend',
        description: 'Button label to suspend a workload identity and revoke its credentials.',
    },
    'wi.identities.resume': {
        id: 'wi.identities.resume',
        defaultMessage: 'Resume',
        description: 'Button label to resume a suspended workload identity.',
    },
    'wi.identities.end_tokens': {
        id: 'wi.identities.end_tokens',
        defaultMessage: 'End all tokens',
        description: 'Button label to immediately revoke all active tokens and webhook JWTs for an identity.',
    },
    'wi.methods.add_title': {
        id: 'wi.methods.add_title',
        defaultMessage: 'Add authentication method',
        description: 'Page heading when adding an OIDC or static token authentication method to an identity.',
    },
    'wi.methods.panel_title': {
        id: 'wi.methods.panel_title',
        defaultMessage: 'Authentication methods',
        description: 'Panel heading listing authentication methods on a workload identity.',
    },
    'wi.methods.add': {
        id: 'wi.methods.add',
        defaultMessage: 'Add method',
        description: 'Button label to open the Add Authentication Method form.',
    },
    'wi.methods.empty_title': {
        id: 'wi.methods.empty_title',
        defaultMessage: 'No authentication methods yet',
        description: 'Empty state heading when an identity has no authentication methods.',
    },
    'wi.methods.empty_description': {
        id: 'wi.methods.empty_description',
        defaultMessage: 'Add a federated OIDC method or adopt a static bot token so this workload can authenticate.',
        description: 'Empty state description for the authentication methods panel.',
    },
    'wi.methods.type': {
        id: 'wi.methods.type',
        defaultMessage: 'Method type',
        description: 'Segmented control label choosing between federated OIDC and static token adoption.',
    },
    'wi.methods.type_oidc': {
        id: 'wi.methods.type_oidc',
        defaultMessage: 'Federated (OIDC)',
        description: 'Label for an OIDC federated authentication method.',
    },
    'wi.methods.type_static': {
        id: 'wi.methods.type_static',
        defaultMessage: 'Static token',
        description: 'Label for an adopted static bot access token method.',
    },
    'wi.methods.col_name': {
        id: 'wi.methods.col_name',
        defaultMessage: 'Method',
        description: 'Column header for the authentication method name.',
    },
    'wi.methods.col_type': {
        id: 'wi.methods.col_type',
        defaultMessage: 'Type',
        description: 'Column header for the authentication method type.',
    },
    'wi.methods.col_status': {
        id: 'wi.methods.col_status',
        defaultMessage: 'Status',
        description: 'Column header for the authentication method enabled status.',
    },
    'wi.methods.col_last_used': {
        id: 'wi.methods.col_last_used',
        defaultMessage: 'Last used',
        description: 'Column header for when an authentication method was last used.',
    },
    'wi.methods.pinned_claims': {
        id: 'wi.methods.pinned_claims',
        defaultMessage: 'Pinned: {claims}',
        description: 'Subtext listing claim values pinned on first use; {claims} is a comma-separated key=value list.',
    },
    'wi.methods.pins_reset': {
        id: 'wi.methods.pins_reset',
        defaultMessage: 'Pinned claims reset.',
        description: 'Notice shown after clearing pinned claims on an authentication method.',
    },
    'wi.methods.reset_pins': {
        id: 'wi.methods.reset_pins',
        defaultMessage: 'Reset pins',
        description: 'Button label to clear pinned claims on an authentication method.',
    },
    'wi.methods.no_issuers': {
        id: 'wi.methods.no_issuers',
        defaultMessage: 'Add a trusted issuer first',
        description: 'Warning shown when trying to add a federated method before any trusted issuer is configured.',
    },
    'wi.methods.field_issuer': {
        id: 'wi.methods.field_issuer',
        defaultMessage: 'Trusted issuer',
        description: 'Select label for choosing the trusted OIDC issuer for a federated method.',
    },
    'wi.methods.field_name': {
        id: 'wi.methods.field_name',
        defaultMessage: 'Method name',
        description: 'Input label for naming an authentication method.',
    },
    'wi.methods.field_audience': {
        id: 'wi.methods.field_audience',
        defaultMessage: 'Audience',
        description: 'Input label for overriding the expected JWT audience claim.',
    },
    'wi.methods.advanced_title': {
        id: 'wi.methods.advanced_title',
        defaultMessage: 'Advanced',
        description: 'Collapsible section title for advanced OIDC audience options.',
    },
    'wi.methods.audience_mode_default': {
        id: 'wi.methods.audience_mode_default',
        defaultMessage: 'Issuer default',
        description: 'Segmented option using the trusted issuer default audience.',
    },
    'wi.methods.audience_mode_custom': {
        id: 'wi.methods.audience_mode_custom',
        defaultMessage: 'Custom',
        description: 'Segmented option specifying custom allowed audiences.',
    },
    'wi.methods.audience_source_issuer': {
        id: 'wi.methods.audience_source_issuer',
        defaultMessage: 'Issuer default',
        description: 'Tag indicating the audience comes from the trusted issuer default.',
    },
    'wi.methods.audience_source_site': {
        id: 'wi.methods.audience_source_site',
        defaultMessage: 'Site URL',
        description: 'Tag indicating the audience defaults to the Mattermost site URL.',
    },
    'wi.methods.audience_match_label': {
        id: 'wi.methods.audience_match_label',
        defaultMessage: 'Audience match',
        description: 'Select label choosing exact or glob pattern matching for audiences.',
    },
    'wi.methods.audience_match_exact': {
        id: 'wi.methods.audience_match_exact',
        defaultMessage: 'Exact match',
        description: 'Option requiring token aud to exactly equal an allowed audience.',
    },
    'wi.methods.audience_match_pattern': {
        id: 'wi.methods.audience_match_pattern',
        defaultMessage: 'Glob pattern',
        description: 'Option allowing glob wildcards in allowed audiences.',
    },
    'wi.methods.audience_pattern_hint': {
        id: 'wi.methods.audience_pattern_hint',
        defaultMessage: '* matches any characters except /.',
        description: 'Helper text explaining glob pattern matching for audiences.',
    },
    'wi.methods.audience_values_label': {
        id: 'wi.methods.audience_values_label',
        defaultMessage: 'Allowed audiences',
        description: 'Input label for adding one or more allowed audience values.',
    },
    'wi.methods.test_title': {
        id: 'wi.methods.test_title',
        defaultMessage: 'Test configuration',
        description: 'Collapsible section title for testing an OIDC method configuration.',
    },
    'wi.methods.test_mode_claims': {
        id: 'wi.methods.test_mode_claims',
        defaultMessage: 'Sample claims',
        description: 'Segmented option to test audience and subject rules using sample claims.',
    },
    'wi.methods.test_mode_token': {
        id: 'wi.methods.test_mode_token',
        defaultMessage: 'Paste token',
        description: 'Segmented option to test a signed JWT against the OIDC configuration.',
    },
    'wi.methods.test_claims_hint': {
        id: 'wi.methods.test_claims_hint',
        defaultMessage: 'Check audience and subject rules without a signed JWT. Signature, issuer, and expiry require a real token.',
        description: 'Helper text explaining what sample claims mode tests.',
    },
    'wi.methods.test_sample_sub': {
        id: 'wi.methods.test_sample_sub',
        defaultMessage: 'Sample subject (sub)',
        description: 'Input label for a sample JWT subject claim.',
    },
    'wi.methods.test_sample_aud': {
        id: 'wi.methods.test_sample_aud',
        defaultMessage: 'Sample audience (aud)',
        description: 'Input label for a sample JWT audience claim.',
    },
    'wi.methods.test_sample_token': {
        id: 'wi.methods.test_sample_token',
        defaultMessage: 'Sample JWT',
        description: 'Textarea label for pasting a sample JWT.',
    },
    'wi.methods.test_summary_idle': {
        id: 'wi.methods.test_summary_idle',
        defaultMessage: 'Not tested',
        description: 'Collapsed summary when no configuration test has been run yet.',
    },
    'wi.methods.test_summary_passed': {
        id: 'wi.methods.test_summary_passed',
        defaultMessage: 'Passed',
        description: 'Collapsed summary when all configuration test checks passed.',
    },
    'wi.methods.test_summary_failed': {
        id: 'wi.methods.test_summary_failed',
        defaultMessage: '{failed} of {total} checks failed',
        description: 'Collapsed summary showing how many configuration test checks failed.',
    },
    'wi.methods.preview_rules': {
        id: 'wi.methods.preview_rules',
        defaultMessage: 'Trust rules',
        description: 'Preview label showing generated claim-matching rules for a template.',
    },
    'wi.methods.preview_snippet': {
        id: 'wi.methods.preview_snippet',
        defaultMessage: 'Caller setup',
        description: 'Preview label showing the example caller snippet for a template.',
    },
    'wi.methods.test_token': {
        id: 'wi.methods.test_token',
        defaultMessage: 'Test with a token',
        description: 'Field label for pasting a sample JWT to test against the issuer and trust rules.',
    },
    'wi.methods.test_token_hint': {
        id: 'wi.methods.test_token_hint',
        defaultMessage: 'Paste a sample JWT to test signature and claim rules without storing it.',
        description: 'Helper text for the sample JWT diagnostic field.',
    },
    'wi.methods.test_token_button': {
        id: 'wi.methods.test_token_button',
        defaultMessage: 'Test token',
        description: 'Button label to run diagnostic verification on a pasted sample JWT.',
    },
    'wi.methods.test_matched': {
        id: 'wi.methods.test_matched',
        defaultMessage: 'Token matched all rules.',
        description: 'Success notice when a sample JWT satisfies the issuer and trust rules.',
    },
    'wi.methods.test_failed': {
        id: 'wi.methods.test_failed',
        defaultMessage: 'Token did not match.',
        description: 'Failure notice when a sample JWT fails verification or claim checks.',
    },
    'wi.methods.field_static_token': {
        id: 'wi.methods.field_static_token',
        defaultMessage: 'Bot access token',
        description: 'Select label for choosing an existing bot access token to adopt by reference.',
    },
    'wi.unmanaged.bots_title': {
        id: 'wi.unmanaged.bots_title',
        defaultMessage: 'Unmanaged bots',
        description: 'Panel heading for bot accounts not yet managed by a workload identity.',
    },
    'wi.unmanaged.bots_empty': {
        id: 'wi.unmanaged.bots_empty',
        defaultMessage: 'All bots are managed by a workload identity.',
        description: 'Empty text when no unmanaged bots remain.',
    },
    'wi.unmanaged.col_bot': {
        id: 'wi.unmanaged.col_bot',
        defaultMessage: 'Bot',
        description: 'Column header for an unmanaged bot account.',
    },
    'wi.unmanaged.col_tokens': {
        id: 'wi.unmanaged.col_tokens',
        defaultMessage: 'Active tokens',
        description: 'Column header for the count of active static access tokens on an unmanaged bot.',
    },
    'wi.unmanaged.token_count': {
        id: 'wi.unmanaged.token_count',
        defaultMessage: '{count} tokens',
        description: 'Cell text showing active static token count on an unmanaged bot; {count} is an integer.',
    },
    'wi.unmanaged.adopt': {
        id: 'wi.unmanaged.adopt',
        defaultMessage: 'Adopt',
        description: 'Button label to adopt an unmanaged bot or incoming webhook into a workload identity.',
    },
    'wi.unmanaged.webhooks_title': {
        id: 'wi.unmanaged.webhooks_title',
        defaultMessage: 'Unmanaged incoming webhooks',
        description: 'Panel heading for incoming webhooks not yet bound to a workload identity.',
    },
    'wi.unmanaged.webhooks_empty': {
        id: 'wi.unmanaged.webhooks_empty',
        defaultMessage: 'All incoming webhooks are bound to a workload identity.',
        description: 'Empty text when no unmanaged incoming webhooks remain.',
    },
    'wi.unmanaged.col_webhook': {
        id: 'wi.unmanaged.col_webhook',
        defaultMessage: 'Webhook',
        description: 'Column header for an unmanaged incoming webhook display name.',
    },
    'wi.unmanaged.col_channel': {
        id: 'wi.unmanaged.col_channel',
        defaultMessage: 'Channel',
        description: 'Column header for the target channel of an unmanaged incoming webhook.',
    },
    'wi.unmanaged.unnamed_webhook': {
        id: 'wi.unmanaged.unnamed_webhook',
        defaultMessage: 'Incoming webhook',
        description: 'Fallback title for an unmanaged incoming webhook with no display name.',
    },
    'wi.targets.panel_title': {
        id: 'wi.targets.panel_title',
        defaultMessage: 'Targets',
        description: 'Panel heading for incoming webhooks and targets bound to a workload identity.',
    },
    'wi.targets.panel_subtitle': {
        id: 'wi.targets.panel_subtitle',
        defaultMessage: 'Incoming webhooks bound to this identity. Callers authenticate with a bearer token against the Caller URL.',
        description: 'Panel subtitle explaining how bound incoming webhooks work.',
    },
    'wi.targets.col_target': {
        id: 'wi.targets.col_target',
        defaultMessage: 'Target',
        description: 'Column header for a bound target name.',
    },
    'wi.targets.col_caller_url': {
        id: 'wi.targets.col_caller_url',
        defaultMessage: 'Caller URL',
        description: 'Column header for the workload-authenticated Caller URL of a bound webhook.',
    },
    'wi.targets.col_legacy': {
        id: 'wi.targets.col_legacy',
        defaultMessage: 'Legacy URL',
        description: 'Column header indicating whether a bound webhook legacy /hooks/ URL is still active.',
    },
    'wi.targets.legacy_url_active': {
        id: 'wi.targets.legacy_url_active',
        defaultMessage: 'Legacy URL still active',
        description: 'Warning tag shown on an adopted webhook whose legacy /hooks/ URL still works until rotated.',
    },
    'wi.targets.legacy_url_disabled': {
        id: 'wi.targets.legacy_url_disabled',
        defaultMessage: 'Legacy URL disabled',
        description: 'Success tag shown on a webhook that only accepts federated Caller URL authentication.',
    },
    'wi.targets.rotate': {
        id: 'wi.targets.rotate',
        defaultMessage: 'Rotate',
        description: 'Button label to rotate a bound incoming webhook and disable its legacy URL.',
    },
    'wi.targets.rotated': {
        id: 'wi.targets.rotated',
        defaultMessage: 'Webhook rotated. The legacy URL has been disabled while the Caller URL remains unchanged.',
        description: 'Confirmation notice after rotating a bound incoming webhook.',
    },
    'wi.targets.kind_webhook': {
        id: 'wi.targets.kind_webhook',
        defaultMessage: 'Incoming webhook',
        description: 'Label for webhook secret auth method type.',
    },
    'wi.targets.confirm_rotate_title': {
        id: 'wi.targets.confirm_rotate_title',
        defaultMessage: 'Disable legacy webhook URL?',
        description: 'Title of confirmation modal before rotating an adopted incoming webhook.',
    },
    'wi.targets.confirm_rotate_body': {
        id: 'wi.targets.confirm_rotate_body',
        defaultMessage: 'Rotating this webhook disables the legacy webhook URL immediately. Callers must authenticate to the Caller URL instead.',
        description: 'Body of confirmation modal before rotating an adopted incoming webhook.',
    },
    'wi.targets.confirm_remove_title': {
        id: 'wi.targets.confirm_remove_title',
        defaultMessage: 'Remove webhook target?',
        description: 'Title of confirmation modal before removing a webhook binding.',
    },
    'wi.targets.confirm_remove_delete_body': {
        id: 'wi.targets.confirm_remove_delete_body',
        defaultMessage: 'This permanently deletes the incoming webhook and removes it from this workload identity. Any callers posting to it will fail.',
        description: 'Body of confirmation modal when removing an enforced webhook binding that deletes the webhook.',
    },
    'wi.targets.confirm_remove_unlink_body': {
        id: 'wi.targets.confirm_remove_unlink_body',
        defaultMessage: 'This unlinks the incoming webhook from this workload identity. Its legacy URL will continue working until disabled.',
        description: 'Body of confirmation modal when unlinking a non-enforced webhook binding.',
    },
    'wi.targets.add_webhook': {
        id: 'wi.targets.add_webhook',
        defaultMessage: 'Bind an incoming webhook',
        description: 'Section label for creating or adopting an incoming webhook on a workload identity.',
    },
    'wi.targets.mode_create': {
        id: 'wi.targets.mode_create',
        defaultMessage: 'Create new webhook',
        description: 'Segmented option to create a new workload-identity-only incoming webhook inline.',
    },
    'wi.targets.mode_adopt': {
        id: 'wi.targets.mode_adopt',
        defaultMessage: 'Adopt existing',
        description: 'Segmented option to adopt an existing unmanaged incoming webhook.',
    },
    'wi.targets.field_channel': {
        id: 'wi.targets.field_channel',
        defaultMessage: 'Channel',
        description: 'Select label for choosing the destination channel of a new inline webhook.',
    },
    'wi.targets.field_name': {
        id: 'wi.targets.field_name',
        defaultMessage: 'Webhook name',
        description: 'Input label for the display name of a new inline webhook.',
    },
    'wi.targets.create_button': {
        id: 'wi.targets.create_button',
        defaultMessage: 'Create webhook',
        description: 'Submit button to create and bind a new inline incoming webhook.',
    },
    'wi.targets.created': {
        id: 'wi.targets.created',
        defaultMessage: 'Webhook created and bound. Use the Caller URL with a bearer token.',
        description: 'Confirmation notice after creating a new inline incoming webhook.',
    },
    'wi.targets.channel_required': {
        id: 'wi.targets.channel_required',
        defaultMessage: 'Select a channel first.',
        description: 'Validation error when submitting inline webhook creation without a channel.',
    },
    'wi.targets.field_existing_webhook': {
        id: 'wi.targets.field_existing_webhook',
        defaultMessage: 'Unmanaged incoming webhook',
        description: 'Select label for choosing an unmanaged incoming webhook to adopt.',
    },
    'wi.targets.no_unmanaged_webhooks': {
        id: 'wi.targets.no_unmanaged_webhooks',
        defaultMessage: 'No unmanaged incoming webhooks are available to adopt.',
        description: 'Empty hint when no unmanaged incoming webhooks exist to adopt.',
    },
    'wi.targets.adopt_button': {
        id: 'wi.targets.adopt_button',
        defaultMessage: 'Adopt webhook',
        description: 'Submit button to adopt an existing unmanaged incoming webhook.',
    },
    'wi.targets.adopted': {
        id: 'wi.targets.adopted',
        defaultMessage: 'Webhook adopted. Its legacy URL remains active until you rotate it.',
        description: 'Confirmation notice after adopting an unmanaged incoming webhook.',
    },
    'wi.targets.webhook_required': {
        id: 'wi.targets.webhook_required',
        defaultMessage: 'Select a webhook to adopt.',
        description: 'Validation error when submitting webhook adoption without selecting a webhook.',
    },
    'wi.owners.panel_title': {
        id: 'wi.owners.panel_title',
        defaultMessage: 'Owners',
        description: 'Panel heading for the list of human owners accountable for a workload identity.',
    },
    'wi.owners.col_owner': {
        id: 'wi.owners.col_owner',
        defaultMessage: 'Owner',
        description: 'Column header for the owner username or user ID.',
    },
    'wi.owners.col_status': {
        id: 'wi.owners.col_status',
        defaultMessage: 'Status',
        description: 'Column header for whether an owner account is active or deactivated.',
    },
    'wi.owners.add_label': {
        id: 'wi.owners.add_label',
        defaultMessage: 'Add owner (username)',
        description: 'Input label for adding an owner to a workload identity by username.',
    },
    'wi.owners.add_placeholder': {
        id: 'wi.owners.add_placeholder',
        defaultMessage: 'Username',
        description: 'Placeholder text for the add-owner username input.',
    },
    'wi.owners.add_button': {
        id: 'wi.owners.add_button',
        defaultMessage: 'Add owner',
        description: 'Button label to add an owner to a workload identity.',
    },
    'wi.activity.intro': {
        id: 'wi.activity.intro',
        defaultMessage: 'Every exchange and webhook presentation, allowed or refused, appears here. Refusals show the reason; report-only policies show what they would have refused.',
        description: 'Introductory description at the top of the Workload Activity Log page in System Console.',
    },
    'wi.activity.all': {
        id: 'wi.activity.all',
        defaultMessage: 'All',
        description: 'Dropdown option representing no filter on the Workload Activity Log.',
    },
    'wi.activity.filter_identity': {
        id: 'wi.activity.filter_identity',
        defaultMessage: 'Identity',
        description: 'Filter label to narrow the Workload Activity Log to a single identity.',
    },
    'wi.activity.filter_result': {
        id: 'wi.activity.filter_result',
        defaultMessage: 'Result',
        description: 'Filter label to narrow the Workload Activity Log to allowed or refused events.',
    },
    'wi.activity.result_allowed': {
        id: 'wi.activity.result_allowed',
        defaultMessage: 'Allowed',
        description: 'Filter option and status tag for an allowed workload request.',
    },
    'wi.activity.result_refused': {
        id: 'wi.activity.result_refused',
        defaultMessage: 'Refused',
        description: 'Filter option and status tag for a refused workload request.',
    },
    'wi.activity.report_only_filter': {
        id: 'wi.activity.report_only_filter',
        defaultMessage: 'Would-refuse only',
        description: 'Switch label to show only events where a report-only policy would have refused the request.',
    },
    'wi.activity.panel_title': {
        id: 'wi.activity.panel_title',
        defaultMessage: 'Recent activity',
        description: 'Panel heading for the Workload Activity Log table.',
    },
    'wi.activity.empty_title': {
        id: 'wi.activity.empty_title',
        defaultMessage: 'No activity yet',
        description: 'Empty state heading when no workload activity log entries match the current filters.',
    },
    'wi.activity.empty_description': {
        id: 'wi.activity.empty_description',
        defaultMessage: 'Activity appears once a workload exchanges a token or calls a target.',
        description: 'Empty state description on the Workload Activity Log.',
    },
    'wi.activity.col_time': {
        id: 'wi.activity.col_time',
        defaultMessage: 'Time',
        description: 'Column header for the timestamp of an activity log event.',
    },
    'wi.activity.col_identity': {
        id: 'wi.activity.col_identity',
        defaultMessage: 'Identity',
        description: 'Column header for the workload identity involved in an activity log event.',
    },
    'wi.activity.col_method': {
        id: 'wi.activity.col_method',
        defaultMessage: 'Method',
        description: 'Column header for the auth method used in an identity activity event.',
    },
    'wi.activity.col_target': {
        id: 'wi.activity.col_target',
        defaultMessage: 'Target',
        description: 'Column header for the target kind of an identity activity event.',
    },
    'wi.activity.col_reason': {
        id: 'wi.activity.col_reason',
        defaultMessage: 'Reason',
        description: 'Column header for the reason an identity activity event was allowed or refused.',
    },
    'wi.activity.col_request': {
        id: 'wi.activity.col_request',
        defaultMessage: 'Request',
        description: 'Column header for the truncated subject and target of an activity log event.',
    },
    'wi.activity.col_result': {
        id: 'wi.activity.col_result',
        defaultMessage: 'Result',
        description: 'Column header for whether an activity log request was allowed or refused.',
    },
    'wi.activity.col_detail': {
        id: 'wi.activity.col_detail',
        defaultMessage: 'Detail',
        description: 'Column header for the refusal or report-only reason and governing policy.',
    },
    'wi.activity.would_refuse': {
        id: 'wi.activity.would_refuse',
        defaultMessage: 'Would refuse',
        description: 'Warning tag on an activity log row indicating a report-only policy would have refused the request.',
    },
    'wi.activity.policy': {
        id: 'wi.activity.policy',
        defaultMessage: 'Policy: {name}',
        description: 'Subtext on an activity log row naming the governing policy; {name} is the policy name.',
    },
    'wi.activity.previous': {
        id: 'wi.activity.previous',
        defaultMessage: 'Previous',
        description: 'Pagination button to view the previous page of the Workload Activity Log.',
    },
    'wi.activity.next': {
        id: 'wi.activity.next',
        defaultMessage: 'Next',
        description: 'Pagination button to view the next page of the Workload Activity Log.',
    },
    'wi.policies.intro': {
        id: 'wi.policies.intro',
        defaultMessage: 'Policies are checked in order. The first one that applies to an identity decides its requests. Default is always last and cannot be deleted.',
        description: 'Introductory description at the top of the Workload Policies page in System Console.',
    },
    'wi.policies.add': {
        id: 'wi.policies.add',
        defaultMessage: 'Add policy',
        description: 'Button label and page heading to create a new workload policy.',
    },
    'wi.policies.edit_title': {
        id: 'wi.policies.edit_title',
        defaultMessage: 'Edit workload policy',
        description: 'Page heading when editing an existing workload policy.',
    },
    'wi.policies.panel_title': {
        id: 'wi.policies.panel_title',
        defaultMessage: 'Workload policies',
        description: 'Panel heading for the ordered list of workload policies.',
    },
    'wi.policies.panel_subtitle': {
        id: 'wi.policies.panel_subtitle',
        defaultMessage: 'Report-only policies refuse nothing. They record what they would have refused.',
        description: 'Panel subtitle clarifying report-only policy behavior.',
    },
    'wi.policies.empty_title': {
        id: 'wi.policies.empty_title',
        defaultMessage: 'No policies yet',
        description: 'Empty state heading when no workload policies are returned.',
    },
    'wi.policies.empty_description': {
        id: 'wi.policies.empty_description',
        defaultMessage: 'Add a policy to limit which methods, issuers and targets identities may use.',
        description: 'Empty state description on the Workload Policies page.',
    },
    'wi.policies.col_order': {
        id: 'wi.policies.col_order',
        defaultMessage: 'Order',
        description: 'Column header for policy evaluation priority order.',
    },
    'wi.policies.col_name': {
        id: 'wi.policies.col_name',
        defaultMessage: 'Policy',
        description: 'Column header for the workload policy name.',
    },
    'wi.policies.col_mode': {
        id: 'wi.policies.col_mode',
        defaultMessage: 'Mode',
        description: 'Column header for the workload policy mode (Enforce, Report only, or Off).',
    },
    'wi.policies.col_applies': {
        id: 'wi.policies.col_applies',
        defaultMessage: 'Applies to',
        description: 'Column header for which identities a workload policy matches.',
    },
    'wi.policies.col_would_refuse': {
        id: 'wi.policies.col_would_refuse',
        defaultMessage: 'Would refuse',
        description: 'Column header showing 7-day report-only refusal counts for a policy.',
    },
    'wi.policies.last': {
        id: 'wi.policies.last',
        defaultMessage: 'Last',
        description: 'Order cell label for the built-in Default policy that always runs last.',
    },
    'wi.policies.built_in': {
        id: 'wi.policies.built_in',
        defaultMessage: 'Built in',
        description: 'Subtext marking the built-in Default workload policy.',
    },
    'wi.policies.built_in_notice': {
        id: 'wi.policies.built_in_notice',
        defaultMessage: 'This built-in policy is managed by Mattermost and cannot be edited.',
        description: 'Notice shown on the built-in workload policy editor explaining it is read-only.',
    },
    'wi.policies.applies_all': {
        id: 'wi.policies.applies_all',
        defaultMessage: 'All identities',
        description: 'Summary text when a policy applies to every workload identity.',
    },
    'wi.policies.applies_labels': {
        id: 'wi.policies.applies_labels',
        defaultMessage: 'Label: {values}',
        description: 'Summary text when a policy applies by labels; {values} is a comma-separated label list.',
    },
    'wi.policies.applies_groups': {
        id: 'wi.policies.applies_groups',
        defaultMessage: 'Owner group: {values}',
        description: 'Summary text when a policy applies by owner groups; {values} is a comma-separated group list.',
    },
    'wi.policies.would_refuse_count': {
        id: 'wi.policies.would_refuse_count',
        defaultMessage: '{count} requests in 7 days',
        description: 'Cell text showing how many requests a report-only policy would have refused in the last 7 days; {count} is an integer.',
    },
    'wi.policies.delete_confirm': {
        id: 'wi.policies.delete_confirm',
        defaultMessage: 'Delete the workload policy {name}?',
        description: 'Confirmation dialog text before deleting a workload policy; {name} is the policy name.',
    },
    'wi.policies.mode_enforce': {
        id: 'wi.policies.mode_enforce',
        defaultMessage: 'Enforce',
        description: 'Policy mode option and tag meaning violations are actively refused.',
    },
    'wi.policies.mode_report_only': {
        id: 'wi.policies.mode_report_only',
        defaultMessage: 'Report only',
        description: 'Policy mode option and tag meaning violations are logged without refusing requests.',
    },
    'wi.policies.mode_off': {
        id: 'wi.policies.mode_off',
        defaultMessage: 'Off',
        description: 'Policy mode option and tag meaning the policy is skipped.',
    },
    'wi.policies.mode_hint_enforce': {
        id: 'wi.policies.mode_hint_enforce',
        defaultMessage: 'Blocks requests that break this policy.',
        description: 'Helper text explaining Enforce mode on the policy editor.',
    },
    'wi.policies.mode_hint_report_only': {
        id: 'wi.policies.mode_hint_report_only',
        defaultMessage: 'Refuses nothing. Requests it would refuse are recorded in the Activity Log.',
        description: 'Helper text explaining Report only mode on the policy editor.',
    },
    'wi.policies.mode_hint_off': {
        id: 'wi.policies.mode_hint_off',
        defaultMessage: 'Skipped. The next policy that applies decides.',
        description: 'Helper text explaining Off mode on the policy editor.',
    },
    'wi.policies.default_notice': {
        id: 'wi.policies.default_notice',
        defaultMessage: 'This is the built-in Default policy. It always applies last, so its scope and position cannot change and it cannot be deleted.',
        description: 'Info banner shown when editing the built-in Default workload policy.',
    },
    'wi.policies.details_title': {
        id: 'wi.policies.details_title',
        defaultMessage: 'Policy details',
        description: 'Panel heading for name and mode settings in the workload policy editor.',
    },
    'wi.policies.field_name': {
        id: 'wi.policies.field_name',
        defaultMessage: 'Name',
        description: 'Input label for the workload policy name.',
    },
    'wi.policies.field_mode': {
        id: 'wi.policies.field_mode',
        defaultMessage: 'Mode',
        description: 'Segmented control label for selecting Enforce, Report only, or Off mode.',
    },
    'wi.policies.applies_title': {
        id: 'wi.policies.applies_title',
        defaultMessage: 'Which identities this policy applies to',
        description: 'Panel heading for scope matching rules in the workload policy editor.',
    },
    'wi.policies.applies_subtitle': {
        id: 'wi.policies.applies_subtitle',
        defaultMessage: 'Select identities by label, or by the group their owners belong to.',
        description: 'Panel subtitle for policy scope settings.',
    },
    'wi.policies.applies_field': {
        id: 'wi.policies.applies_field',
        defaultMessage: 'Applies to',
        description: 'Select label choosing whether the policy applies to all identities, labels, or owner groups.',
    },
    'wi.policies.scope_all': {
        id: 'wi.policies.scope_all',
        defaultMessage: 'All identities',
        description: 'Scope option matching every workload identity.',
    },
    'wi.policies.scope_labels': {
        id: 'wi.policies.scope_labels',
        defaultMessage: 'Identities with a label',
        description: 'Scope option matching identities by label.',
    },
    'wi.policies.scope_groups': {
        id: 'wi.policies.scope_groups',
        defaultMessage: 'Identities whose owners are in a group',
        description: 'Scope option matching identities by owner group.',
    },
    'wi.policies.field_labels': {
        id: 'wi.policies.field_labels',
        defaultMessage: 'Labels (comma separated)',
        description: 'Input label for comma-separated labels matched by a policy.',
    },
    'wi.policies.field_groups': {
        id: 'wi.policies.field_groups',
        defaultMessage: 'Group names (comma separated)',
        description: 'Input label for comma-separated owner group names matched by a policy.',
    },
    'wi.policies.test_button': {
        id: 'wi.policies.test_button',
        defaultMessage: 'Test with identities',
        description: 'Button label to dry-run a draft policy against existing workload identities.',
    },
    'wi.policies.test_col_identity': {
        id: 'wi.policies.test_col_identity',
        defaultMessage: 'Identity',
        description: 'Column header for the identity name in policy dry-run results.',
    },
    'wi.policies.test_col_status': {
        id: 'wi.policies.test_col_status',
        defaultMessage: 'Status',
        description: 'Column header for the identity status in policy dry-run results.',
    },
    'wi.policies.test_col_policy': {
        id: 'wi.policies.test_col_policy',
        defaultMessage: 'Deciding policy',
        description: 'Column header for which policy would govern each identity in dry-run results.',
    },
    'wi.policies.test_this_policy': {
        id: 'wi.policies.test_this_policy',
        defaultMessage: 'This policy',
        description: 'Tag marking rows where the draft policy being edited is the deciding policy.',
    },
    'wi.policies.test_none': {
        id: 'wi.policies.test_none',
        defaultMessage: 'No identities to test.',
        description: 'Empty row text when running policy dry-run with no identities.',
    },
    'wi.policies.methods_title': {
        id: 'wi.policies.methods_title',
        defaultMessage: 'Allowed methods and issuers',
        description: 'Panel heading for allowed authentication methods and trusted issuers on a policy.',
    },
    'wi.policies.methods_subtitle': {
        id: 'wi.policies.methods_subtitle',
        defaultMessage: 'A request that uses any other method or issuer is refused.',
        description: 'Panel subtitle for allowed methods and issuers.',
    },
    'wi.policies.method_oidc': {
        id: 'wi.policies.method_oidc',
        defaultMessage: 'OIDC federation',
        description: 'Checkbox label allowing OIDC federated authentication in a policy.',
    },
    'wi.policies.method_static': {
        id: 'wi.policies.method_static',
        defaultMessage: 'Static token',
        description: 'Checkbox label allowing adopted static bot tokens in a policy.',
    },
    'wi.policies.field_issuers': {
        id: 'wi.policies.field_issuers',
        defaultMessage: 'Allowed issuers',
        description: 'Field label for selecting allowed trusted issuers in a policy.',
    },
    'wi.policies.issuers_hint': {
        id: 'wi.policies.issuers_hint',
        defaultMessage: 'If none is ticked, any trusted issuer is allowed.',
        description: 'Helper text explaining that an empty allowed-issuers list permits any trusted issuer.',
    },
    'wi.policies.issuers_none': {
        id: 'wi.policies.issuers_none',
        defaultMessage: 'No trusted issuers yet.',
        description: 'Empty hint when no trusted issuers exist to select in a policy.',
    },
    'wi.policies.targets_title': {
        id: 'wi.policies.targets_title',
        defaultMessage: 'Targets',
        description: 'Panel heading for allowed target kinds on a workload policy.',
    },
    'wi.policies.targets_subtitle': {
        id: 'wi.policies.targets_subtitle',
        defaultMessage: 'What identities under this policy may reach.',
        description: 'Panel subtitle for allowed targets on a workload policy.',
    },
    'wi.policies.target_incoming_webhook': {
        id: 'wi.policies.target_incoming_webhook',
        defaultMessage: 'Incoming webhooks',
        description: 'Checkbox label allowing incoming webhook targets in a policy.',
    },
    'wi.policies.target_plugin_trigger': {
        id: 'wi.policies.target_plugin_trigger',
        defaultMessage: 'Weave flows',
        description: 'Checkbox label allowing Weave flow trigger targets in a policy.',
    },
    'wi.policies.target_bot_login': {
        id: 'wi.policies.target_bot_login',
        defaultMessage: 'Bot login',
        description: 'Checkbox label allowing bot token exchange in a policy.',
    },
    'wi.policies.conditions_title': {
        id: 'wi.policies.conditions_title',
        defaultMessage: 'Extra conditions',
        description: 'Panel heading for optional network CIDR restrictions on a policy.',
    },
    'wi.policies.conditions_subtitle': {
        id: 'wi.policies.conditions_subtitle',
        defaultMessage: 'Optional. A condition can only refuse a request. It never grants access.',
        description: 'Panel subtitle explaining CIDR conditions.',
    },
    'wi.policies.field_cidrs': {
        id: 'wi.policies.field_cidrs',
        defaultMessage: 'Network address is in (comma separated ranges)',
        description: 'Input label for comma-separated CIDR ranges allowed by a policy.',
    },
    'wi.policies.conditions_hint': {
        id: 'wi.policies.conditions_hint',
        defaultMessage: 'Leave empty to allow any network address.',
        description: 'Helper text under the allowed CIDR ranges input.',
    },
    'wi.policies.static_title': {
        id: 'wi.policies.static_title',
        defaultMessage: 'Static credentials',
        description: 'Panel heading for static token age and expiry rules on a policy.',
    },
    'wi.policies.static_subtitle': {
        id: 'wi.policies.static_subtitle',
        defaultMessage: 'For static tokens and webhook URLs.',
        description: 'Panel subtitle for static credential rules.',
    },
    'wi.policies.field_max_age': {
        id: 'wi.policies.field_max_age',
        defaultMessage: 'Maximum age in days (0 for no limit)',
        description: 'Numeric input label for maximum age of adopted static tokens.',
    },
    'wi.policies.field_expiry_required': {
        id: 'wi.policies.field_expiry_required',
        defaultMessage: 'Require an expiry',
        description: 'Switch label requiring adopted static tokens to have an expiration date.',
    },
    'wi.policies.tokens_title': {
        id: 'wi.policies.tokens_title',
        defaultMessage: 'Tokens',
        description: 'Panel heading for short-lived exchanged token and webhook token rules.',
    },
    'wi.policies.tokens_subtitle': {
        id: 'wi.policies.tokens_subtitle',
        defaultMessage: 'The short-lived bot credential a workload gets from a token exchange.',
        description: 'Panel subtitle for exchanged token settings.',
    },
    'wi.policies.field_default_lifetime': {
        id: 'wi.policies.field_default_lifetime',
        defaultMessage: 'Default token lifetime',
        description: 'Select label for default TTL of exchanged bot tokens.',
    },
    'wi.policies.field_max_lifetime': {
        id: 'wi.policies.field_max_lifetime',
        defaultMessage: 'Maximum token lifetime',
        description: 'Select label for maximum allowed TTL of exchanged bot tokens.',
    },
    'wi.policies.field_concurrent': {
        id: 'wi.policies.field_concurrent',
        defaultMessage: 'Concurrent tokens per identity (0 for no limit)',
        description: 'Numeric input label for concurrent active exchanged tokens per identity.',
    },
    'wi.policies.field_exchange_required': {
        id: 'wi.policies.field_exchange_required',
        defaultMessage: 'Require an exchange for webhooks and flows',
        description: 'Switch label disallowing direct JWT presentation to webhooks in favor of token exchange.',
    },
    'wi.policies.field_single_use_webhook': {
        id: 'wi.policies.field_single_use_webhook',
        defaultMessage: 'Require single-use tokens for direct webhook calls',
        description: 'Switch label enabling single-use jti replay rejection on direct incoming webhook JWT presentations.',
    },
    'wi.policies.owners_title': {
        id: 'wi.policies.owners_title',
        defaultMessage: 'Owners',
        description: 'Panel heading for owner liveness rules on a workload policy.',
    },
    'wi.policies.owners_subtitle': {
        id: 'wi.policies.owners_subtitle',
        defaultMessage: 'When owners fall below the minimum the identity is degraded, then suspended after the grace period.',
        description: 'Panel subtitle explaining minimum owners and grace period.',
    },
    'wi.policies.field_min_owners': {
        id: 'wi.policies.field_min_owners',
        defaultMessage: 'Minimum active owners',
        description: 'Numeric input label for the minimum number of active human owners required.',
    },
    'wi.policies.field_grace': {
        id: 'wi.policies.field_grace',
        defaultMessage: 'Grace period in days',
        description: 'Numeric input label for how many days a degraded identity runs before automatic suspension.',
    },
    'wi.policies.lifetime_60': {
        id: 'wi.policies.lifetime_60',
        defaultMessage: '1 minute',
        description: 'Token lifetime option of 60 seconds.',
    },
    'wi.policies.lifetime_120': {
        id: 'wi.policies.lifetime_120',
        defaultMessage: '2 minutes',
        description: 'Token lifetime option of 120 seconds.',
    },
    'wi.policies.lifetime_300': {
        id: 'wi.policies.lifetime_300',
        defaultMessage: '5 minutes',
        description: 'Token lifetime option of 300 seconds.',
    },
    'wi.policies.lifetime_900': {
        id: 'wi.policies.lifetime_900',
        defaultMessage: '15 minutes',
        description: 'Token lifetime option of 900 seconds.',
    },
    'wi.policies.lifetime_1800': {
        id: 'wi.policies.lifetime_1800',
        defaultMessage: '30 minutes',
        description: 'Token lifetime option of 1800 seconds.',
    },
    'wi.policies.lifetime_3600': {
        id: 'wi.policies.lifetime_3600',
        defaultMessage: '1 hour',
        description: 'Token lifetime option of 3600 seconds.',
    },
    'wi.policies.method_client_credentials': {
        id: 'wi.policies.method_client_credentials',
        defaultMessage: 'Client ID and secret (short-lived token exchange)',
        description: 'Checkbox label allowing client_credentials auth methods in a workload policy.',
    },
    'wi.policies.method_webhook_secret': {
        id: 'wi.policies.method_webhook_secret',
        defaultMessage: 'Legacy secret webhook URLs',
        description: 'Checkbox label allowing legacy secret incoming webhook URLs in a workload policy.',
    },
    'wi.methods.add_client_credentials': {
        id: 'wi.methods.add_client_credentials',
        defaultMessage: 'Generate client secret',
        description: 'Button label to generate a new client_id and client_secret credential.',
    },
    'wi.methods.mint_static_key': {
        id: 'wi.methods.mint_static_key',
        defaultMessage: 'Generate static key',
        description: 'Button label to mint a new governed static bot API key under the workload identity.',
    },
    'wi.methods.rotate_secret': {
        id: 'wi.methods.rotate_secret',
        defaultMessage: 'Rotate secret',
        description: 'Action button to rotate a client_credentials secret with an overlap window.',
    },
    'wi.methods.enable': {
        id: 'wi.methods.enable',
        defaultMessage: 'Enable',
        description: 'Action button to enable a disabled auth method.',
    },
    'wi.methods.disable': {
        id: 'wi.methods.disable',
        defaultMessage: 'Disable',
        description: 'Action button to disable an auth method.',
    },
    'wi.methods.secret_once_title': {
        id: 'wi.methods.secret_once_title',
        defaultMessage: 'Copy this credential now — it will not be shown again.',
        description: 'Warning title for a one-time generated client secret or static key.',
    },
    'wi.methods.type_client_credentials': {
        id: 'wi.methods.type_client_credentials',
        defaultMessage: 'Client credentials',
        description: 'Label for a client_id + client_secret auth method.',
    },
    'wi.detail.tab_overview': {
        id: 'wi.detail.tab_overview',
        defaultMessage: 'Overview',
        description: 'Tab label for identity overview and owners.',
    },
    'wi.detail.tab_auth': {
        id: 'wi.detail.tab_auth',
        defaultMessage: 'Authentication',
        description: 'Tab label for identity authentication methods.',
    },
    'wi.detail.tab_targets': {
        id: 'wi.detail.tab_targets',
        defaultMessage: 'Bot & webhooks',
        description: 'Tab label for identity bot memberships and incoming webhooks.',
    },
    'wi.detail.tab_activity': {
        id: 'wi.detail.tab_activity',
        defaultMessage: 'Activity',
        description: 'Tab label for per-identity activity log.',
    },
    'wi.targets.telemetry': {
        id: 'wi.targets.telemetry',
        defaultMessage: 'Federated: {federated} · Legacy: {legacy}',
        description: 'Telemetry line showing last federated and legacy call times for a webhook binding.',
    },
    'wi.wizard.capabilities_title': {
        id: 'wi.wizard.capabilities_title',
        defaultMessage: 'Capabilities',
        description: 'Section title for choosing Bot Account and/or Incoming Webhook capabilities.',
    },
    'wi.wizard.capabilities_subtitle': {
        id: 'wi.wizard.capabilities_subtitle',
        defaultMessage: 'Choose what this workload identity can do in Mattermost.',
        description: 'Section subtitle for choosing workload capabilities.',
    },
    'wi.wizard.webhook_mode_enable': {
        id: 'wi.wizard.webhook_mode_enable',
        defaultMessage: 'Enable webhook',
        description: 'Segmented option to create an incoming webhook with the workload identity.',
    },
    'wi.wizard.webhook_mode_none': {
        id: 'wi.wizard.webhook_mode_none',
        defaultMessage: 'No webhook',
        description: 'Segmented option to skip creating an incoming webhook.',
    },
    'wi.wizard.cap_webhook': {
        id: 'wi.wizard.cap_webhook',
        defaultMessage: 'Create an incoming webhook',
        description: 'Checkbox label to create an incoming webhook with the workload identity.',
    },
    'wi.wizard.cap_webhook_channel': {
        id: 'wi.wizard.cap_webhook_channel',
        defaultMessage: 'Webhook channel',
        description: 'Select label for the incoming webhook target channel.',
    },
    'wi.wizard.cap_webhook_locked': {
        id: 'wi.wizard.cap_webhook_locked',
        defaultMessage: 'Lock to this channel',
        description: 'Checkbox label for channel_locked on an incoming webhook.',
    },
    'wi.wizard.cap_webhook_act_as_bot': {
        id: 'wi.wizard.cap_webhook_act_as_bot',
        defaultMessage: 'Post as this identity\'s bot account',
        description: 'Checkbox label for ActAsBot on an incoming webhook binding.',
    },
    'wi.wizard.cap_bot_post_all': {
        id: 'wi.wizard.cap_bot_post_all',
        defaultMessage: 'Allow bot to post to all channels (post:all)',
        description: 'Checkbox label granting post:all role to the created bot.',
    },
    'wi.wizard.cap_bot_post_channels': {
        id: 'wi.wizard.cap_bot_post_channels',
        defaultMessage: 'Allow bot to post to public channels (post:channels)',
        description: 'Checkbox label granting post:channels role to the created bot.',
    },
    'wi.wizard.credentials_title': {
        id: 'wi.wizard.credentials_title',
        defaultMessage: 'Authentication',
        description: 'Section title for picking the initial auth method in the creation wizard.',
    },
    'wi.wizard.cred_oidc': {
        id: 'wi.wizard.cred_oidc',
        defaultMessage: 'Federated (OIDC)',
        description: 'Option to configure an OIDC federation auth method during identity creation.',
    },
    'wi.wizard.cred_none': {
        id: 'wi.wizard.cred_none',
        defaultMessage: 'Configure later',
        description: 'Option to skip creating an initial credential during identity creation.',
    },
    'wi.wizard.cred_client_credentials': {
        id: 'wi.wizard.cred_client_credentials',
        defaultMessage: 'Client ID and secret',
        description: 'Option to generate a client_id and client_secret credential.',
    },
    'wi.wizard.cred_static_token': {
        id: 'wi.wizard.cred_static_token',
        defaultMessage: 'Static API key',
        description: 'Option to mint a governed static bot API key.',
    },
    'wi.wizard.cred_webhook_secret': {
        id: 'wi.wizard.cred_webhook_secret',
        defaultMessage: 'Legacy secret webhook URL',
        description: 'Option to allow the legacy secret /hooks/{id} URL on the created webhook.',
    },
    'wi.wizard.field_owners': {
        id: 'wi.wizard.field_owners',
        defaultMessage: 'Additional owner usernames (optional)',
        description: 'Text input label for comma-separated owner usernames.',
    },
    'wi.wizard.field_owners_hint': {
        id: 'wi.wizard.field_owners_hint',
        defaultMessage: 'You are added as an owner automatically. Enter comma-separated usernames to add co-owners.',
        description: 'Helper text for the owners field.',
    },
    'wi.identities.col_owners': {
        id: 'wi.identities.col_owners',
        defaultMessage: 'Owners',
        description: 'Table column header for identity owners.',
    },
    'wi.identities.filter_all': {
        id: 'wi.identities.filter_all',
        defaultMessage: 'All ({count})',
        description: 'Status filter option showing all identities.',
    },
    'wi.identities.filter_attention': {
        id: 'wi.identities.filter_attention',
        defaultMessage: 'Needs attention ({count})',
        description: 'Status filter option showing degraded or suspended identities.',
    },
    'wi.identities.filter_active': {
        id: 'wi.identities.filter_active',
        defaultMessage: 'Active ({count})',
        description: 'Status filter option showing active identities.',
    },
    'wi.identities.search_placeholder': {
        id: 'wi.identities.search_placeholder',
        defaultMessage: 'Search by name, bot, or owner',
        description: 'Placeholder text for searching workload identities.',
    },
    'wi.identities.warning_banner_title': {
        id: 'wi.identities.warning_banner_title',
        defaultMessage: '{count} workload {count, plural, one {identity needs} other {identities need}} attention',
        description: 'Banner title alerting admins to degraded or suspended workload identities.',
    },
    'wi.identities.warning_banner_body': {
        id: 'wi.identities.warning_banner_body',
        defaultMessage: 'One or more owners were deactivated. Review these identities and assign active owners.',
        description: 'Banner body alerting admins to degraded or suspended workload identities.',
    },
    'wi.status.deactivated': {
        id: 'wi.status.deactivated',
        defaultMessage: 'Deactivated',
        description: 'Status badge for a deactivated human owner.',
    },
    'wi.detail.status_degraded_title': {
        id: 'wi.detail.status_degraded_title',
        defaultMessage: 'Owner attention required',
        description: 'Warning banner title on identity detail when status is degraded.',
    },
    'wi.detail.status_suspended_title': {
        id: 'wi.detail.status_suspended_title',
        defaultMessage: 'Identity suspended',
        description: 'Danger banner title on identity detail when status is suspended.',
    },
    'wi.methods.expiry_label': {
        id: 'wi.methods.expiry_label',
        defaultMessage: 'Credential expiration',
        description: 'Label for selecting static/client credential expiry duration.',
    },
    'wi.methods.expiry_never': {
        id: 'wi.methods.expiry_never',
        defaultMessage: 'Never expires',
        description: 'Option for a non-expiring credential when allowed by policy.',
    },
    'wi.methods.expiry_days': {
        id: 'wi.methods.expiry_days',
        defaultMessage: '{days} days',
        description: 'Option for credential expiry in days.',
    },
    'wi.methods.form_title': {
        id: 'wi.methods.form_title',
        defaultMessage: 'Method details',
        description: 'Panel title for the form that configures a new authentication method.',
    },
    'wi.methods.no_tokens': {
        id: 'wi.methods.no_tokens',
        defaultMessage: 'No adoptable tokens found for this bot.',
        description: 'Notice shown when a static token method is selected but the bot has no tokens to adopt.',
    },
    'wi.methods.test_placeholder': {
        id: 'wi.methods.test_placeholder',
        defaultMessage: 'Paste a signed JWT',
        description: 'Placeholder for the sample JWT input in the authentication method tester.',
    },
    'wi.detail.edit_button': {
        id: 'wi.detail.edit_button',
        defaultMessage: 'Edit details',
        description: 'Button to edit identity name, description, and labels.',
    },
    'wi.detail.edit_saved': {
        id: 'wi.detail.edit_saved',
        defaultMessage: 'Identity details updated.',
        description: 'Confirmation notice after updating identity metadata.',
    },
    'wi.detail.confirm_suspend_title': {
        id: 'wi.detail.confirm_suspend_title',
        defaultMessage: 'Suspend workload identity',
        description: 'Modal title when confirming identity suspension.',
    },
    'wi.detail.confirm_suspend_body': {
        id: 'wi.detail.confirm_suspend_body',
        defaultMessage: 'Suspending this identity will immediately revoke all active tokens and stop authenticated calls. Continue?',
        description: 'Modal body when confirming identity suspension.',
    },
    'wi.detail.confirm_end_tokens_title': {
        id: 'wi.detail.confirm_end_tokens_title',
        defaultMessage: 'End all active tokens',
        description: 'Modal title when confirming revoking all tokens for an identity.',
    },
    'wi.detail.confirm_end_tokens_body': {
        id: 'wi.detail.confirm_end_tokens_body',
        defaultMessage: 'This will immediately revoke all issued bot tokens, adopted static keys, and webhook JWTs for this identity. Continue?',
        description: 'Modal body when confirming revoking all tokens.',
    },
    'wi.detail.confirm_remove_last_owner_title': {
        id: 'wi.detail.confirm_remove_last_owner_title',
        defaultMessage: 'Remove last active owner',
        description: 'Modal title when removing the last active owner of an identity.',
    },
    'wi.detail.confirm_remove_last_owner_body': {
        id: 'wi.detail.confirm_remove_last_owner_body',
        defaultMessage: 'Removing the last active owner will immediately suspend this workload identity and revoke its credentials. Continue?',
        description: 'Modal body warning that removing the last owner suspends the identity.',
    },
    'wi.policies.field_target_kinds': {
        id: 'wi.policies.field_target_kinds',
        defaultMessage: 'Target kinds (leave empty for all)',
        description: 'Label for target kind checkboxes in Policy Editor.',
    },
    'wi.policies.impact_col_projected': {
        id: 'wi.policies.impact_col_projected',
        defaultMessage: 'Projected impact',
        description: 'Column header in Policy Editor impact preview table.',
    },
    'wi.issuers.template_hint_github_actions': {
        id: 'wi.issuers.template_hint_github_actions',
        defaultMessage: 'Guides identity setup with Organization, Repository, and Environment/Branch fields, and pins repository_id and repository_owner_id on first use.',
        description: 'Helper text explaining what the GitHub Actions issuer template configures.',
    },
    'wi.issuers.template_hint_gitlab_ci': {
        id: 'wi.issuers.template_hint_gitlab_ci',
        defaultMessage: 'Guides identity setup with Project path and Branch/Tag fields, and pins project_id on first use.',
        description: 'Helper text explaining what the GitLab CI issuer template configures.',
    },
    'wi.issuers.template_hint_entra_id': {
        id: 'wi.issuers.template_hint_entra_id',
        defaultMessage: 'Guides identity setup with Application ID and pins the Entra object ID (oid) on first use.',
        description: 'Helper text explaining what the Microsoft Entra ID issuer template configures.',
    },
    'wi.issuers.template_hint_kubernetes': {
        id: 'wi.issuers.template_hint_kubernetes',
        defaultMessage: 'Guides identity setup with Namespace and Service account fields. Use Uploaded JWKS if the cluster issuer is not reachable from Mattermost.',
        description: 'Helper text explaining what the Kubernetes issuer template configures.',
    },
    'wi.issuers.template_hint_generic_oidc': {
        id: 'wi.issuers.template_hint_generic_oidc',
        defaultMessage: 'Works with any standard OpenID Connect provider. Workload methods match on the subject (sub) claim.',
        description: 'Helper text explaining what the Generic OIDC issuer template configures.',
    },
    'wi.issuers.constraints_title': {
        id: 'wi.issuers.constraints_title',
        defaultMessage: 'Issuer constraints',
        description: 'Section heading for issuer-level tenant/claim guardrails.',
    },
    'wi.issuers.constraint_github_orgs': {
        id: 'wi.issuers.constraint_github_orgs',
        defaultMessage: 'Allowed GitHub organizations (recommended)',
        description: 'Input label for restricting a GitHub Actions issuer to specific organizations.',
    },
    'wi.issuers.constraint_github_orgs_hint': {
        id: 'wi.issuers.constraint_github_orgs_hint',
        defaultMessage: 'Comma-separated organization names (e.g. mattermost, acme). Restricts tokens to repository_owner in this list.',
        description: 'Helper text for Allowed GitHub organizations.',
    },
    'wi.issuers.constraint_gitlab_groups': {
        id: 'wi.issuers.constraint_gitlab_groups',
        defaultMessage: 'Allowed GitLab groups or namespaces (recommended)',
        description: 'Input label for restricting a GitLab CI issuer to specific namespaces.',
    },
    'wi.issuers.constraint_gitlab_groups_hint': {
        id: 'wi.issuers.constraint_gitlab_groups_hint',
        defaultMessage: 'Comma-separated namespace patterns (e.g. acme, acme/*). Matches the namespace_path claim.',
        description: 'Helper text for Allowed GitLab groups.',
    },
    'wi.issuers.constraint_entra_tenant': {
        id: 'wi.issuers.constraint_entra_tenant',
        defaultMessage: 'Tenant ID',
        description: 'Input label for Microsoft Entra ID tenant identifier.',
    },
    'wi.issuers.constraint_entra_tenant_hint': {
        id: 'wi.issuers.constraint_entra_tenant_hint',
        defaultMessage: 'Populates the Entra issuer URL and requires the token tid claim to match this tenant.',
        description: 'Helper text for Microsoft Entra Tenant ID.',
    },
    'wi.issuers.constraint_k8s_namespaces': {
        id: 'wi.issuers.constraint_k8s_namespaces',
        defaultMessage: 'Allowed namespaces (optional)',
        description: 'Input label for restricting a Kubernetes issuer to specific namespaces.',
    },
    'wi.issuers.constraint_k8s_namespaces_hint': {
        id: 'wi.issuers.constraint_k8s_namespaces_hint',
        defaultMessage: 'Comma-separated namespaces or globs (e.g. prod, ci-*). Matches system:serviceaccount:<namespace>:* subjects.',
        description: 'Helper text for Allowed Kubernetes namespaces.',
    },
    'wi.issuers.constraint_generic_claim': {
        id: 'wi.issuers.constraint_generic_claim',
        defaultMessage: 'Claim name',
        description: 'Input label for a generic OIDC claim constraint key.',
    },
    'wi.issuers.constraint_generic_value': {
        id: 'wi.issuers.constraint_generic_value',
        defaultMessage: 'Allowed values (comma-separated)',
        description: 'Input label for a generic OIDC claim constraint value list.',
    },
    'wi.issuers.constraint_add': {
        id: 'wi.issuers.constraint_add',
        defaultMessage: 'Add claim constraint',
        description: 'Button label to add a required claim constraint row.',
    },
    'wi.issuers.advanced_title': {
        id: 'wi.issuers.advanced_title',
        defaultMessage: 'Advanced (keys, algorithms, audience)',
        description: 'Collapsible section title for advanced issuer key/algorithm settings.',
    },
    'wi.issuers.test_connection': {
        id: 'wi.issuers.test_connection',
        defaultMessage: 'Test connection',
        description: 'Button label to test issuer discovery and JWKS before saving.',
    },
});

export type WIMessageKey = keyof typeof WI_MESSAGES;
