// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';
import {Route} from 'react-router-dom';

import type {AdminConfig} from '@mattermost/types/config';
import type {Role} from '@mattermost/types/roles';
import type {DeepPartial} from '@mattermost/types/utilities';

import {getConfig, getEnvironmentConfig} from 'mattermost-redux/actions/admin';
import {fetchDelegatedAdminActions} from 'mattermost-redux/actions/render_permissions';
import {loadRolesIfNeeded} from 'mattermost-redux/actions/roles';

import {it as adminPredicates} from 'components/admin_console/admin_definition_helpers';

import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import AdminConsole from './index';

jest.mock('mattermost-redux/actions/admin', () => ({
    ...jest.requireActual('mattermost-redux/actions/admin'),
    getConfig: jest.fn(() => async () => ({data: {}})),
    getEnvironmentConfig: jest.fn(() => ({type: 'MOCK_GET_ENV_CONFIG'})),
    patchConfig: jest.fn(() => async () => ({data: {}})),
}));

jest.mock('mattermost-redux/actions/render_permissions', () => ({
    ...jest.requireActual('mattermost-redux/actions/render_permissions'),
    fetchDelegatedAdminActions: jest.fn(() => async () => ({data: {}})),
}));

jest.mock('mattermost-redux/actions/roles', () => ({
    ...jest.requireActual('mattermost-redux/actions/roles'),
    loadRolesIfNeeded: jest.fn(() => ({type: 'MOCK_LOAD_ROLES'})),
    editRole: jest.fn(() => ({type: 'MOCK_EDIT_ROLE'})),
}));

jest.mock('components/common/hooks/useAdminConfigSync', () => ({
    __esModule: true,
    default: jest.fn(),
}));

jest.mock('components/global_classification_banner', () => ({
    __esModule: true,
    default: () => null,
}));

jest.mock('components/announcement_bar', () => ({
    __esModule: true,
    default: () => null,
}));

jest.mock('components/system_notice', () => ({
    __esModule: true,
    default: () => null,
}));

jest.mock('components/backstage/components/backstage_navbar', () => ({
    __esModule: true,
    default: () => <div data-testid='backstage-navbar'/>,
}));

jest.mock('./admin_sidebar', () => ({
    __esModule: true,
    default: () => <div data-testid='admin-sidebar'/>,
}));

jest.mock('components/admin_console/schema_admin_settings', () => ({
    __esModule: true,
    default: (props: {schema?: {id?: string}; isDisabled?: boolean}) => (
        <div
            data-testid='schema-admin-settings'
            data-schema-id={props.schema?.id}
            data-disabled={String(Boolean(props.isDisabled))}
        />
    ),
}));

jest.mock('components/discard_changes_modal', () => ({
    __esModule: true,
    default: () => null,
}));

jest.mock('components/modal_controller', () => ({
    __esModule: true,
    default: () => null,
}));

const REQUIRED_ROLE_NAMES = [
    'channel_admin',
    'channel_user',
    'team_admin',
    'team_user',
    'system_admin',
    'system_user',
    'system_user_manager',
    'system_read_only_admin',
    'system_custom_group_admin',
    'system_manager',
    'system_shared_channel_manager',
];

function buildRoles(): Record<string, Role> {
    const roles: Record<string, Role> = {};
    for (const name of REQUIRED_ROLE_NAMES) {
        roles[name] = {
            id: name,
            name,
            display_name: name,
            description: '',
            permissions: [],
            scheme_managed: true,
            built_in: true,
            create_at: 0,
            update_at: 0,
            delete_at: 0,
        };
    }
    return roles;
}

function makeBaseState(overrides: DeepPartial<GlobalState> = {}): DeepPartial<GlobalState> {
    return {
        entities: {
            users: {
                currentUserId: 'user1',
                profiles: {
                    user1: TestHelper.getUserMock({id: 'user1', roles: 'system_user'}),
                },
            },
            roles: {
                roles: buildRoles(),
            },
            teams: {
                currentTeamId: 'team1',
                teams: {
                    team1: TestHelper.getTeamMock({id: 'team1', name: 'ad-1'}),
                },
            },
            general: {
                config: {BuildEnterpriseReady: 'true'},
                license: {IsLicensed: 'true'},
            },
            admin: {
                config: {},
                environmentConfig: {},
            },
            cloud: {},
            renderPermissions: {
                byResource: {},
                invalidatedAt: 0,
                invalidatedAtByResource: {},
            },
            ...overrides.entities,
        },
        views: {
            admin: {
                navigationBlock: {blocked: false, onNavigationConfirmed: () => {}, showNavigationPrompt: false},
            },
            ...overrides.views,
        },
        plugins: {
            adminConsoleReducers: {
                testOnlySection: () => ({
                    compliance: {
                        isHidden: adminPredicates.not(adminPredicates.hasAdminAction('run_compliance_export')),
                        subsections: {
                            export: {
                                url: 'compliance/export',
                                isHidden: adminPredicates.not(adminPredicates.hasAdminAction('run_compliance_export')),
                                isDisabled: true,
                                schema: {id: 'ComplianceExportSchema'},
                            },
                        },
                    },
                }),
            },
            adminConsoleCustomComponents: {},
            adminConsoleCustomSections: {},
            ...overrides.plugins,
        },
    };
}

describe('components/admin_console/AdminConsole', () => {
    beforeEach(() => {
        jest.clearAllMocks();
        jest.mocked(getConfig).mockImplementation(() => async () => ({data: {} as AdminConfig}));
        jest.mocked(getEnvironmentConfig).mockReturnValue({type: 'MOCK_GET_ENV_CONFIG'} as never);
        jest.mocked(loadRolesIfNeeded).mockReturnValue({type: 'MOCK_LOAD_ROLES'} as never);
    });

    test('waits for delegated admin action fetch before redirecting an unauthorized non-admin user', async () => {
        let resolveFetch!: (value: {data?: unknown; error?: unknown}) => void;
        jest.mocked(fetchDelegatedAdminActions).mockImplementation(() => () => new Promise((resolve) => {
            resolveFetch = resolve;
        }) as never);

        const history = createMemoryHistory({initialEntries: ['/admin_console']});
        renderWithContext(
            <Route
                path='/admin_console'
                component={AdminConsole}
            />,
            makeBaseState(),
            {history},
        );

        expect(fetchDelegatedAdminActions).toHaveBeenCalledTimes(1);
        expect(history.location.pathname).toBe('/admin_console');
        expect(screen.queryByTestId('admin-sidebar')).not.toBeInTheDocument();

        resolveFetch({error: {message: 'denied'}});

        await waitFor(() => {
            expect(history.location.pathname).toBe('/');
        });
    });

    test('redirects non-admin user immediately when delegated admin actions are loaded with none allowed', async () => {
        const history = createMemoryHistory({initialEntries: ['/admin_console']});
        renderWithContext(
            <Route
                path='/admin_console'
                component={AdminConsole}
            />,
            makeBaseState({
                entities: {
                    renderPermissions: {
                        byResource: {
                            permission: {
                                '': {
                                    run_compliance_export: {allowed: false, evaluated: true, generation: 1},
                                },
                            },
                        },
                        invalidatedAt: 0,
                        invalidatedAtByResource: {},
                    },
                },
            }),
            {history},
        );

        await waitFor(() => {
            expect(history.location.pathname).toBe('/');
        });
        expect(fetchDelegatedAdminActions).not.toHaveBeenCalled();
    });

    test('renders System Console shell and falls back to read-only subsection when non-admin delegate has empty config', async () => {
        jest.mocked(getConfig).mockImplementation(() => async () => ({error: {status_code: 403, message: 'forbidden'}} as never));

        const history = createMemoryHistory({initialEntries: ['/admin_console']});
        renderWithContext(
            <Route
                path='/admin_console'
                component={AdminConsole}
            />,
            makeBaseState({
                entities: {
                    renderPermissions: {
                        byResource: {
                            permission: {
                                '': {
                                    run_compliance_export: {allowed: true, evaluated: true, generation: 1},
                                },
                            },
                        },
                        invalidatedAt: 0,
                        invalidatedAtByResource: {},
                    },
                },
            }),
            {history},
        );

        await waitFor(() => {
            expect(screen.getByTestId('admin-sidebar')).toBeInTheDocument();
        });

        await waitFor(() => {
            expect(history.location.pathname).toBe('/admin_console/compliance/export');
        });

        const schemaSettings = screen.getByTestId('schema-admin-settings');
        expect(schemaSettings).toHaveAttribute('data-schema-id', 'ComplianceExportSchema');
        expect(schemaSettings).toHaveAttribute('data-disabled', 'true');
    });
});
