// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import * as ReactRedux from 'react-redux';
import {MemoryRouter, Route, useHistory} from 'react-router-dom';

import {openModal} from 'actions/views/modals';

import {renderWithContext} from 'tests/react_testing_utils';

import QueryParamActionController from './query_param_action_controller';

// Mock react-redux since we just care about calling logic
jest.mock('react-redux', () => ({
    ...jest.requireActual('react-redux'),
    useDispatch: jest.fn(),
}));

jest.mock('actions/views/modals', () => ({
    openModal: jest.fn(),
}));

jest.mock('react-router-dom', () => ({
    ...jest.requireActual('react-router-dom'),
    useHistory: jest.fn(),
}));

const withTeam = {entities: {teams: {currentTeamId: 'team1'}}};
const noTeam = {entities: {teams: {currentTeamId: ''}}};

describe('QueryParamActionController', () => {
    let mockDispatch: jest.Mock;

    // Define a custom type for mockHistory that includes the replace method
    interface MockHistory extends jest.Mock<History, [any]> {
        replace: jest.Mock;
    }
    let mockHistory: MockHistory;

    beforeEach(() => {
        mockDispatch = jest.fn();
        jest.spyOn(ReactRedux, 'useDispatch').mockReturnValue(mockDispatch);
        mockHistory = {
            replace: jest.fn(),
        } as MockHistory;

        // The controller compares the router's current location with the one it rendered, so keep the real one.
        (useHistory as jest.Mock).mockImplementation(() => ({
            location: jest.requireActual('react-router-dom').useHistory().location,
            replace: mockHistory.replace,
        }));
    });

    afterEach(() => {
        jest.clearAllMocks();
    });

    it('should dispatch openModal for INVITATION modal ID when passed valid open_invitation_modal action', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=open_invitation_modal']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
            withTeam,
        );

        expect(mockDispatch).toHaveBeenCalledWith(
            openModal({
                modalId: 'INVITATION',
                dialogType: expect.any(Function),
            }),
        );
    });

    it('should open the account settings modal on the Security tab for open_security_settings', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=open_security_settings']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
        );

        expect(mockDispatch).toHaveBeenCalledWith(
            openModal<any>({
                modalId: 'user_settings',
                dialogType: expect.any(Function),
                dialogProps: {isContentProductSettings: false, activeTab: 'security'},
            }),
        );
        expect(mockHistory.replace).toHaveBeenCalledWith({search: ''});
    });

    it('should ignore open_invitation_modal and keep the URL when there is no current team', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=open_invitation_modal']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
            noTeam,
        );

        expect(mockDispatch).not.toHaveBeenCalled();
        expect(mockHistory.replace).not.toHaveBeenCalled();
    });

    it('should open the Security tab for open_security_settings when there is no current team', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=open_security_settings']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
            noTeam,
        );

        expect(mockDispatch).toHaveBeenCalledWith(
            openModal<any>({
                modalId: 'user_settings',
                dialogType: expect.any(Function),
                dialogProps: {isContentProductSettings: false, activeTab: 'security'},
            }),
        );
        expect(mockHistory.replace).toHaveBeenCalledWith({search: ''});
    });

    it('should not dispatch any action when action query parameter is not present', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
        );

        expect(mockDispatch).not.toHaveBeenCalled();
    });

    it('should not dispatch any action when action query parameter is not in list', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=invalid_action']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
        );

        expect(mockDispatch).not.toHaveBeenCalled();
    });

    it('should remove the action query parameter after dispatching the action', () => {
        renderWithContext(
            <MemoryRouter initialEntries={['/?action=open_invitation_modal']}>
                <Route
                    path='/'
                    component={QueryParamActionController}
                />
            </MemoryRouter>,
            withTeam,
        );

        expect(mockDispatch).toHaveBeenCalledWith(
            openModal({
                modalId: 'INVITATION',
                dialogType: expect.any(Function),
            }),
        );

        expect(mockHistory.replace).toHaveBeenCalledWith({
            search: '',
        });
    });
});
