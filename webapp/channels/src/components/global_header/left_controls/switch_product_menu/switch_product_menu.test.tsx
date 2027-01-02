// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import nock from 'nock';
import React from 'react';
import type {AnyAction} from 'redux';

import type {DeepPartial} from '@mattermost/types/utilities';

import {Client4} from 'mattermost-redux/client';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {ActionTypes, ModalIdentifiers} from 'utils/constants';
import {TestHelper} from 'utils/test_helper';

import type {GlobalState} from 'types/store';

import {SwitchProductMenu} from './switch_product_menu';

Client4.setUrl('http://localhost:8065');

describe('SwitchProductMenu', () => {
    const initialState: DeepPartial<GlobalState> = {
        entities: {
            general: {
                config: {},
                license: TestHelper.getLicenseMock({
                    IsLicensed: 'true',
                    SkuShortName: 'professional',
                }),
            },
            users: {
                currentUserId: 'user_id',
                profiles: {
                    user_id: TestHelper.getUserMock({id: 'user_id'}),
                },
            },
            teams: {
                currentTeamId: 'team_id',
                teams: {
                    team_id: TestHelper.getTeamMock({id: 'team_id'}),
                },
            },
        },
    };

    test('should label the menu button as opening the product menu', () => {
        renderWithContext(<SwitchProductMenu productId={null}/>, initialState);

        expect(screen.getByRole('button', {name: 'Open product menu'})).toBeInTheDocument();
    });

    test('should render the product name inside the menu button so clicking it opens the menu', () => {
        renderWithContext(<SwitchProductMenu productId={null}/>, initialState);

        const menuButton = screen.getByRole('button', {name: 'Open product menu'});

        expect(menuButton).toHaveTextContent('Channels');
    });

    test('should open the menu when the product name is clicked', async () => {
        renderWithContext(<SwitchProductMenu productId={null}/>, initialState);

        expect(screen.queryByRole('menu', {name: 'Product menu'})).not.toBeInTheDocument();

        await userEvent.click(screen.getByText('Channels'));

        expect(screen.getByRole('menu', {name: 'Product menu'})).toBeInTheDocument();
    });

    test('should run a menu item action when it is selected from the open menu', async () => {
        const {store} = renderWithContext(
            <SwitchProductMenu productId={null}/>,
            initialState,
            {useMockedStore: true},
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open product menu'}));

        await userEvent.click(screen.getByText('About Mattermost'));

        // The menu defers item actions until its close animation finishes.
        await waitFor(() => {
            const openedAboutModal = (store as any).getActions().some((action: AnyAction) => {
                return action.type === ActionTypes.MODAL_OPEN && action.modalId === ModalIdentifiers.ABOUT;
            });

            expect(openedAboutModal).toBe(true);
        });
    });

    test('should leave Channels to the product rail while it shows', async () => {
        renderWithContext(
            <SwitchProductMenu productId={null}/>,
            {...initialState, entities: {...initialState.entities, general: {...initialState.entities!.general, config: {FeatureFlagProductRail: 'true'}}}},
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open product menu'}));

        expect(screen.queryByRole('menuitem', {name: 'Channels'})).not.toBeInTheDocument();
    });

    test('should keep Channels when the product rail has no team to show', async () => {
        renderWithContext(
            <SwitchProductMenu productId={null}/>,
            {
                ...initialState,
                entities: {
                    ...initialState.entities,
                    general: {...initialState.entities!.general, config: {FeatureFlagProductRail: 'true'}},
                    teams: {currentTeamId: '', teams: {}},
                },
            },
        );

        await userEvent.click(screen.getByRole('button', {name: 'Open product menu'}));

        expect(screen.getByRole('menuitem', {name: 'Channels'})).toBeInTheDocument();
    });

    describe('previous trial license', () => {
        const prevTrialLicense = {IsLicensed: 'true'};

        const stateForRoles = (roles: string): DeepPartial<GlobalState> => ({
            ...initialState,
            entities: {
                ...initialState.entities,
                users: {
                    currentUserId: 'user_id',
                    profiles: {
                        user_id: TestHelper.getUserMock({id: 'user_id', roles}),
                    },
                },
            },
        });

        afterEach(() => {
            nock.cleanAll();
        });

        test('should not request it for a regular user', async () => {
            const scope = nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);

            renderWithContext(<SwitchProductMenu productId={null}/>, stateForRoles('system_user'));

            expect(await screen.findByRole('button', {name: 'Open product menu'})).toBeInTheDocument();
            expect(scope.isDone()).toBe(false);
        });

        test('should load it for a system admin', async () => {
            const scope = nock(Client4.getBaseRoute()).get('/trial-license/prev').reply(200, prevTrialLicense);

            const {store} = renderWithContext(<SwitchProductMenu productId={null}/>, stateForRoles('system_user system_admin'));

            await waitFor(() => {
                expect(store.getState().entities.admin.prevTrialLicense).toEqual(prevTrialLicense);
            });
            expect(scope.isDone()).toBe(true);
        });
    });
});
