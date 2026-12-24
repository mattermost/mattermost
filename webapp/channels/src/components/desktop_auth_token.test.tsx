// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen} from 'tests/react_testing_utils';

import DesktopAuthToken from './desktop_auth_token';

describe('components/DesktopAuthToken', () => {
    let openSpy: jest.SpyInstance;

    beforeEach(() => {
        sessionStorage.clear();
        openSpy = jest.spyOn(window, 'open').mockImplementation(() => null);
    });

    afterEach(() => {
        openSpy.mockRestore();
    });

    test('opens the browser login with a 64-character hex token that it stores for the return trip', async () => {
        renderWithContext(
            <DesktopAuthToken
                href='http://localhost:8065/login/desktop?redirect_to=%2Fteam'
                onLogin={jest.fn()}
            />,
        );

        expect(await screen.findByText('Redirecting to browser...')).toBeInTheDocument();
        expect(openSpy).toHaveBeenCalledTimes(1);

        const openedURL = new URL(openSpy.mock.calls[0][0]);
        const desktopToken = openedURL.searchParams.get('desktop_token');
        expect(openedURL.origin + openedURL.pathname).toBe('http://localhost:8065/login/desktop');
        expect(openedURL.searchParams.get('redirect_to')).toBe('/team');
        expect(desktopToken).toMatch(/^[0-9a-f]{64}$/);
        expect(sessionStorage.getItem('desktop_auth_client_token')).toBe(desktopToken);
    });
});
