// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {RenderPermissionsState} from '@mattermost/types/render_permissions';
import type {DeepPartial} from '@mattermost/types/utilities';

import {fetchDelegatedAdminActions} from 'mattermost-redux/actions/render_permissions';
import {Permissions} from 'mattermost-redux/constants';

import {OnboardingTaskCategory, OnboardingTasksName, TaskNameMapToSteps} from 'components/onboarding_tasks';

import {renderWithContext, screen} from 'tests/react_testing_utils';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import ProductSwitcherSystemConsoleMenuItem from './switch_product_system_console_menuitem';

jest.mock('mattermost-redux/actions/render_permissions', () => ({
    ...jest.requireActual('mattermost-redux/actions/render_permissions'),
    fetchDelegatedAdminActions: jest.fn(() => ({type: 'MOCK_FETCH_DELEGATED_ADMIN_ACTIONS'})),
}));

function getState(
    systemPermissions: string[],
    visitConsoleStep?: number,
    renderPermissions?: RenderPermissionsState,
): DeepPartial<GlobalState> {
    return {
        entities: {
            users: {
                currentUserId: 'user_id',
                profiles: {
                    user_id: TestHelper.getUserMock({id: 'user_id', roles: 'system_user'}),
                },
            },
            roles: {
                roles: {
                    system_user: {permissions: systemPermissions},
                },
            },
            renderPermissions: renderPermissions ?? {
                byResource: {permission: {'': {}}},
                invalidatedAt: 0,
                invalidatedAtByResource: {},
            },
            preferences: {
                myPreferences: visitConsoleStep === undefined ? {} : {
                    [`${OnboardingTaskCategory}--${OnboardingTasksName.VISIT_SYSTEM_CONSOLE}`]: {
                        category: OnboardingTaskCategory,
                        name: OnboardingTasksName.VISIT_SYSTEM_CONSOLE,
                        value: String(visitConsoleStep),
                    },
                },
            },
        },
    };
}

describe('ProductSwitcherSystemConsoleMenuItem', () => {
    beforeEach(() => {
        jest.clearAllMocks();
    });

    test('should not show without any system console read permission or delegated admin action', () => {
        renderWithContext(<ProductSwitcherSystemConsoleMenuItem/>, getState([]));

        expect(screen.queryByText('System Console')).not.toBeInTheDocument();
        expect(fetchDelegatedAdminActions).not.toHaveBeenCalled();
    });

    test('should fetch delegated admin actions on mount when not yet loaded for non-admin user', () => {
        renderWithContext(
            <ProductSwitcherSystemConsoleMenuItem/>,
            getState([], undefined, {
                byResource: {},
                invalidatedAt: 0,
                invalidatedAtByResource: {},
            }),
        );

        expect(fetchDelegatedAdminActions).toHaveBeenCalledTimes(1);
    });

    test('should show when user has an allowed delegated admin action without sysconsole read permissions', () => {
        renderWithContext(
            <ProductSwitcherSystemConsoleMenuItem/>,
            getState([], undefined, {
                byResource: {
                    permission: {
                        '': {
                            run_compliance_export: {allowed: true, evaluated: true, generation: 1},
                        },
                    },
                },
                invalidatedAt: 0,
                invalidatedAtByResource: {},
            }),
        );

        expect(screen.getByText('System Console')).toBeInTheDocument();
        expect(fetchDelegatedAdminActions).not.toHaveBeenCalled();
    });

    test('should show with a system console read permission without fetching delegated admin actions', () => {
        renderWithContext(
            <ProductSwitcherSystemConsoleMenuItem/>,
            getState([Permissions.SYSCONSOLE_READ_ABOUT_EDITION_AND_LICENSE], undefined, {
                byResource: {},
                invalidatedAt: 0,
                invalidatedAtByResource: {},
            }),
        );

        expect(screen.getByText('System Console')).toBeInTheDocument();
        expect(fetchDelegatedAdminActions).not.toHaveBeenCalled();
    });

    test('should show the visit system console tour when that onboarding task has started', () => {
        const startedStep = TaskNameMapToSteps[OnboardingTasksName.VISIT_SYSTEM_CONSOLE].STARTED;

        const {container} = renderWithContext(
            <ProductSwitcherSystemConsoleMenuItem/>,
            getState([Permissions.SYSCONSOLE_READ_ABOUT_EDITION_AND_LICENSE], startedStep),
        );

        expect(container.querySelector('.trailing-elements')).toBeInTheDocument();
    });

    test('should not show the visit system console tour when that onboarding task has not started', () => {
        const finishedStep = TaskNameMapToSteps[OnboardingTasksName.VISIT_SYSTEM_CONSOLE].FINISHED;

        const {container} = renderWithContext(
            <ProductSwitcherSystemConsoleMenuItem/>,
            getState([Permissions.SYSCONSOLE_READ_ABOUT_EDITION_AND_LICENSE], finishedStep),
        );

        expect(container.querySelector('.trailing-elements')).not.toBeInTheDocument();
    });
});
