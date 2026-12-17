// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {fireEvent, screen, waitFor} from '@testing-library/react';
import React from 'react';
import {MemoryRouter} from 'react-router-dom';

import type {Bot as BotType} from '@mattermost/types/bots';
import type {Channel} from '@mattermost/types/channels';
import type {IncomingWebhook} from '@mattermost/types/integrations';
import type {Team} from '@mattermost/types/teams';
import type {UserProfile} from '@mattermost/types/users';

import {RESOURCE_KEYS} from 'mattermost-redux/constants/permissions_sysconsole';

import AdminDefinition from 'components/admin_console/admin_definition';
import Bot from 'components/integrations/bots/bot';
import InstalledIncomingWebhook from 'components/integrations/installed_incoming_webhook';
import Integrations from 'components/integrations/integrations';

import {renderWithContext} from 'tests/react_testing_utils';

import {ActivityPage} from './activity_page';
import * as api from './api';
import {IdentitiesPage} from './identities_page';
import {IdentityDetail} from './identity_detail';
import {IssuersPage} from './issuers_page';
import {PoliciesPage} from './policies_page';

jest.mock('@atlaskit/pragmatic-drag-and-drop/utils/preserve-offset-on-source', () => ({
    preserveOffsetOnSource: jest.fn(),
}), {virtual: true});

jest.mock('./api', () => {
    const actual = jest.requireActual('./api');
    return {
        ...actual,
        get: jest.fn(),
        post: jest.fn(),
        put: jest.fn(),
        del: jest.fn(),
        listTeamChannels: jest.fn(),
    };
});

const mockGet = api.get as jest.Mock;
const mockPost = api.post as jest.Mock;
const mockListTeamChannels = api.listTeamChannels as jest.Mock;

const testTeam = {
    id: 'team1',
    name: 'myteam',
    display_name: 'My Team',
} as Team;

const testChannel = {
    id: 'chan1',
    name: 'town-square',
    display_name: 'Town Square',
} as Channel;

describe('Workload Identities UI', () => {
    beforeEach(() => {
        jest.clearAllMocks();
        mockListTeamChannels.mockResolvedValue([
            {id: 'chan1', name: 'town-square', display_name: 'Town Square', type: 'O'},
        ]);
    });

    test('IdentitiesPage lists managed identities and creates an identity with an inline bot by default', async () => {
        mockGet.mockImplementation((path: string) => {
            if (path === '/identities') {
                return Promise.resolve([
                    {
                        id: 'id1',
                        name: 'Deploy Bot',
                        description: 'CI deployments',
                        bot_user_id: 'bot1',
                        bot_username: 'deploy-bot',
                        status: 'active',
                        last_authenticated: 0,
                        owners: [],
                        methods: [],
                        bindings: [],
                    },
                ]);
            }
            if (path === '/unmanaged') {
                return Promise.resolve({
                    bots: [{user_id: 'bot2', username: 'legacy-bot', display_name: 'Legacy Bot', description: '', adoptable: true}],
                    webhooks: [{ref: 'opaque-ref-1', channel_id: 'chan1', team_id: 'team1', display_name: 'Deploy Hook'}],
                });
            }
            if (path === '/identities/id2') {
                return Promise.resolve({
                    id: 'id2',
                    name: 'Release Bot',
                    bot_user_id: 'bot3',
                    bot_username: 'release-bot',
                    use_workload_identity: true,
                    status: 'active',
                    owners: [],
                    methods: [],
                    bindings: [],
                });
            }
            if (path === '/identities/id2/policy') {
                return Promise.resolve({id: 'pol-default', name: 'Default'});
            }
            return Promise.resolve([]);
        });
        mockPost.mockResolvedValue({id: 'id2', name: 'Release Bot', bot_user_id: 'bot3', status: 'active'});

        renderWithContext(
            <MemoryRouter>
                <IdentitiesPage teamId='team1'/>
            </MemoryRouter>,
        );

        expect(await screen.findByText('Deploy Bot')).toBeInTheDocument();
        expect(screen.getByText('@deploy-bot')).toBeInTheDocument();

        fireEvent.click(screen.getByTestId('wi-add-identity'));

        fireEvent.change(screen.getByTestId('wi-identity-name'), {target: {value: 'Release Bot'}});
        fireEvent.change(screen.getByTestId('wi-bot-username'), {target: {value: 'release-bot'}});
        fireEvent.click(screen.getByTestId('wi-identity-save'));

        await waitFor(() => {
            expect(mockPost).toHaveBeenCalledWith('/identities', expect.objectContaining({
                name: 'Release Bot',
                create_bot: expect.objectContaining({username: 'release-bot', display_name: 'Release Bot'}),
            }));
        });
    });

    test('IdentityDetail shows Caller URL, Legacy URL still active badge, and rotates webhook without exposing raw hook ID', async () => {
        mockGet.mockImplementation((path: string) => {
            if (path === '/identities/id1') {
                return Promise.resolve({
                    id: 'id1',
                    name: 'Webhook Identity',
                    bot_user_id: '',
                    status: 'active',
                    owners: [{user_id: 'u1', username: 'alice', display_name: 'Alice', active: true}],
                    methods: [{id: 'm1', name: 'GitHub Main', type: 'oidc_federation', template: 'github_actions', enabled: true, last_used_at: 0}],
                    bindings: [
                        {
                            id: 'bind1',
                            kind: 'incoming_webhook',
                            target_ref: 'wh_****abcd',
                            display_name: 'Deploy Hook',
                            enabled: true,
                            legacy_url_active: true,
                        },
                    ],
                });
            }
            if (path === '/identities/id1/policy') {
                return Promise.resolve({id: 'pol1', name: 'Default'});
            }
            if (path === '/unmanaged') {
                return Promise.resolve({bots: [], webhooks: []});
            }
            return Promise.resolve([]);
        });
        mockPost.mockResolvedValue({});

        renderWithContext(
            <IdentityDetail
                identityId='id1'
                teamId='team1'
                onBack={jest.fn()}
                onDeleted={jest.fn()}
            />,
        );

        expect(await screen.findByText('Webhook Identity')).toBeInTheDocument();
        fireEvent.click(screen.getByRole('tab', {name: 'Bot & webhooks'}));
        expect(screen.getByText('Legacy URL still active')).toBeInTheDocument();
        expect(screen.getByTestId('wi-caller-url-bind1')).toHaveTextContent('/api/v4/workload_identities/hooks/bind1');
        expect(document.body.textContent).not.toContain('/hooks/secret');

        fireEvent.click(screen.getByTestId('wi-rotate-binding-bind1'));

        // Rotate must require confirmation before disabling the legacy webhook URL.
        expect(mockPost).not.toHaveBeenCalledWith('/identities/id1/bindings/bind1/rotate');
        fireEvent.click(document.getElementById('confirmModalButton')!);
        await waitFor(() => {
            expect(mockPost).toHaveBeenCalledWith('/identities/id1/bindings/bind1/rotate');
        });
    });

    test('IssuersPage lists trusted issuers and saves a new issuer', async () => {
        mockGet.mockImplementation((path: string) => {
            if (path === '/issuers') {
                return Promise.resolve([
                    {
                        id: 'iss1',
                        name: 'GitHub Actions',
                        template: 'github_actions',
                        issuer_url: 'https://token.actions.githubusercontent.com',
                        key_source_type: 'discovery',
                        enabled: true,
                        used_by: 2,
                    },
                ]);
            }
            if (path === '/templates') {
                return Promise.resolve([
                    {id: 'github_actions', name: 'GitHub Actions', fields: []},
                    {id: 'generic_oidc', name: 'Generic OIDC', fields: []},
                ]);
            }
            return Promise.resolve([]);
        });
        mockPost.mockResolvedValue({id: 'iss2'});

        renderWithContext(<IssuersPage/>);

        expect(await screen.findByText('GitHub Actions')).toBeInTheDocument();
        fireEvent.click(screen.getByTestId('wi-add-issuer'));
        fireEvent.click(screen.getByTestId('wi-template-github_actions'));
        fireEvent.change(screen.getByTestId('wi-issuer-name'), {target: {value: 'GH Prod'}});
        fireEvent.click(screen.getByTestId('wi-issuer-save'));

        await waitFor(() => {
            expect(mockPost).toHaveBeenCalledWith('/issuers', expect.objectContaining({
                name: 'GH Prod',
                template: 'github_actions',
                issuer_url: 'https://token.actions.githubusercontent.com',
            }));
        });
    });

    test('PoliciesPage lists policies with report-only counts and opens editor', async () => {
        mockGet.mockImplementation((path: string) => {
            if (path === '/policies') {
                return Promise.resolve([
                    {
                        id: 'pol-default',
                        name: 'Default',
                        position: 999,
                        mode: 'report_only',
                        built_in: true,
                        applies_to: {all: true, labels: [], owner_groups: []},
                        allowed_method_types: ['oidc_federation'],
                        allowed_issuer_ids: [],
                        allowed_cidrs: [],
                        static_rules: {max_age_days: 0, expiry_required: false},
                        token_rules: {default_lifetime_secs: 900, max_lifetime_secs: 3600, max_concurrent_tokens: 0, exchange_required: false, require_single_use_webhook_tokens: false},
                        owner_rules: {min_owners: 1, grace_period_days: 14},
                        allowed_target_kinds: ['bot_login', 'incoming_webhook'],
                        report_only_refusals: 4,
                    },
                ]);
            }
            if (path === '/issuers') {
                return Promise.resolve([]);
            }
            return Promise.resolve([]);
        });

        renderWithContext(<PoliciesPage/>);
        expect(await screen.findByText('Default')).toBeInTheDocument();
        expect(screen.getByText('4 requests in 7 days')).toBeInTheDocument();
    });

    test('ActivityPage displays activity events with Would refuse badge for report-only', async () => {
        mockGet.mockImplementation((path: string) => {
            if (path.startsWith('/activity')) {
                return Promise.resolve([
                    {
                        id: 'ev1',
                        timestamp: 1700000000000,
                        identity_name: 'Deploy Bot',
                        issuer_name: 'GitHub',
                        method_name: 'Main',
                        subject_truncated: 'repo:org/app:ref:…',
                        result: 'allowed',
                        report_only_result: 'refused',
                        report_only_reason: 'issuer not allowed',
                        policy_name: 'Prod Policy',
                        count: 1,
                    },
                ]);
            }
            return Promise.resolve([]);
        });

        renderWithContext(<ActivityPage/>);
        expect(await screen.findByText('Deploy Bot')).toBeInTheDocument();
        expect(screen.getByText('Would refuse')).toBeInTheDocument();
        expect(screen.getByText('issuer not allowed')).toBeInTheDocument();
    });

    test('InstalledIncomingWebhook hides legacy /hooks/{id} URL, keeps Edit, and deep-links when use_workload_identity is true', () => {
        const managedHook = {
            id: 'secretwebhookid12345678901',
            display_name: 'Managed Hook',
            description: '',
            channel_id: 'chan1',
            create_at: 1700000000000,
            last_used: 0,
            use_workload_identity: true,
            workload_identity: {
                identity_id: 'wi-hook-1',
                identity_name: 'Deploy Pipeline',
                status: 'active',
                binding_id: 'pub-ref-1',
                enforced: true,
            },
        } as unknown as IncomingWebhook;

        const {rerender} = renderWithContext(
            <MemoryRouter>
                <InstalledIncomingWebhook
                    incomingWebhook={managedHook}
                    onDelete={jest.fn()}
                    creator={{username: 'admin'}}
                    canChange={true}
                    team={testTeam}
                    channel={testChannel}
                />
            </MemoryRouter>,
        );

        expect(screen.getByTestId('webhook-managed-by-workload-identity')).toBeInTheDocument();
        expect(screen.getByText(/Managed by Workload Identity/).closest('a')?.getAttribute('href')).toBe('/myteam/integrations/workload_identities/wi-hook-1');
        expect(screen.getByText('Edit')).toBeInTheDocument();
        expect(screen.queryByText('Delete')).not.toBeInTheDocument();
        expect(document.body.textContent).toContain('/api/v4/workload_identities/hooks/pub-ref-1');
        expect(document.body.textContent).not.toContain('secretwebhookid12345678901');

        rerender(
            <MemoryRouter>
                <InstalledIncomingWebhook
                    incomingWebhook={{...managedHook, use_workload_identity: false, workload_identity: undefined} as IncomingWebhook}
                    onDelete={jest.fn()}
                    creator={{username: 'admin'}}
                    canChange={true}
                    team={testTeam}
                    channel={testChannel}
                />
            </MemoryRouter>,
        );

        expect(screen.queryByTestId('webhook-managed-by-workload-identity')).not.toBeInTheDocument();
        expect(document.body.textContent).toContain('/hooks/secretwebhookid12345678901');
    });

    test('Bot hides Create New Token and deep-links to Workload Identity when use_workload_identity is true', () => {
        const managedBot = {
            user_id: 'bot1',
            username: 'ci-bot',
            display_name: 'CI Bot',
            description: 'Managed bot',
            owner_id: 'u1',
            delete_at: 0,
            use_workload_identity: true,
            workload_identity: {
                identity_id: 'wi-bot-1',
                identity_name: 'CI Runner',
                status: 'active',
                enforced: true,
            },
        } as unknown as BotType;
        const user = {id: 'bot1', username: 'ci-bot', last_picture_update: 0} as UserProfile;
        const owner = {id: 'u1', username: 'alice'} as UserProfile;
        const actions = {
            disableBot: jest.fn(),
            enableBot: jest.fn(),
            createUserAccessToken: jest.fn(),
            revokeUserAccessToken: jest.fn(),
            enableUserAccessToken: jest.fn(),
            disableUserAccessToken: jest.fn(),
            rotateUserAccessToken: jest.fn(),
        };

        renderWithContext(
            <MemoryRouter>
                <Bot
                    bot={managedBot}
                    owner={owner}
                    user={user}
                    accessTokens={{}}
                    fromApp={false}
                    maxLifetimeDays={0}
                    actions={actions}
                    team={testTeam}
                />
            </MemoryRouter>,
        );

        const managedLink = screen.getByTestId('bot-managed-by-workload-identity');
        expect(managedLink).toBeInTheDocument();
        expect(managedLink.getAttribute('href')).toBe('/myteam/integrations/workload_identities/wi-bot-1');
        expect(screen.queryByText('Create New Token')).not.toBeInTheDocument();
    });

    test('AdminDefinition nests workload identity subsections under Integrations and respects feature flag + permissions', () => {
        const subsections = (AdminDefinition as any).integrations.subsections;
        expect(subsections.workload_identities).toBeDefined();
        expect(subsections.workload_issuers).toBeDefined();
        expect(subsections.workload_policies).toBeDefined();
        expect(subsections.workload_activity).toBeDefined();

        const withAccess = {
            read: {
                [RESOURCE_KEYS.INTEGRATIONS.WORKLOAD_IDENTITIES]: true,
                [RESOURCE_KEYS.INTEGRATIONS.WORKLOAD_ISSUERS]: true,
                [RESOURCE_KEYS.INTEGRATIONS.WORKLOAD_POLICIES]: true,
                [RESOURCE_KEYS.INTEGRATIONS.WORKLOAD_ACTIVITY]: true,
            },
            write: {},
        };
        const noAccess = {read: {}, write: {}};

        expect(subsections.workload_identities.isHidden({FeatureFlags: {WorkloadIdentities: false}}, {}, undefined, true, withAccess)).toBe(true);
        expect(subsections.workload_identities.isHidden({FeatureFlags: {WorkloadIdentities: true}}, {}, undefined, true, noAccess)).toBe(true);
        expect(subsections.workload_identities.isHidden({FeatureFlags: {WorkloadIdentities: true}}, {}, undefined, true, withAccess)).toBe(false);
    });

    test('Integrations hides Workload Identities option when feature flag is off', () => {
        const baseState = {
            entities: {
                users: {currentUserId: 'u1', profiles: {u1: {id: 'u1', roles: 'system_admin system_user'}}},
                roles: {
                    roles: {
                        system_admin: {permissions: ['manage_workload_identities', 'manage_bots']},
                        system_user: {permissions: []},
                    },
                },
                teams: {myMembers: {team1: {team_id: 'team1', roles: 'team_admin'}}},
            },
        };

        const {rerender} = renderWithContext(
            <MemoryRouter>
                <Integrations
                    siteName='Mattermost'
                    enableIncomingWebhooks={true}
                    enableOutgoingWebhooks={false}
                    enableCommands={false}
                    enableOAuthServiceProvider={false}
                    enableOutgoingOAuthConnections={false}
                    enableWorkloadIdentities={false}
                    team={testTeam}
                />
            </MemoryRouter>,
            baseState,
        );

        expect(screen.queryByText('Workload Identities')).not.toBeInTheDocument();

        rerender(
            <MemoryRouter>
                <Integrations
                    siteName='Mattermost'
                    enableIncomingWebhooks={true}
                    enableOutgoingWebhooks={false}
                    enableCommands={false}
                    enableOAuthServiceProvider={false}
                    enableOutgoingOAuthConnections={false}
                    enableWorkloadIdentities={true}
                    team={testTeam}
                />
            </MemoryRouter>,
        );

        expect(screen.getByText('Workload Identities')).toBeInTheDocument();
    });

    test('workloadApiBase respects Client4 subpath configuration', () => {
        const {Client4} = require('mattermost-redux/client');
        const {workloadApiBase} = require('./api');
        const prev = Client4.getUrl();
        try {
            Client4.setUrl('https://mm.example.com/subpath');
            expect(workloadApiBase()).toBe('https://mm.example.com/subpath/api/v4/workload_identities');
        } finally {
            Client4.setUrl(prev);
        }
    });
});
