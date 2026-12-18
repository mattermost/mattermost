// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {History} from 'history';

jest.unmock('utils/browser_history');

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    ...jest.requireActual('@mattermost/shared/utils/user_agent'),
    isDesktopApp: jest.fn(),
    getDesktopVersion: jest.fn(),
}));

function loadHistory(desktopVersion?: string): History {
    let history!: History;
    jest.isolateModules(() => {
        const userAgent = require('@mattermost/shared/utils/user_agent');
        userAgent.isDesktopApp.mockReturnValue(Boolean(desktopVersion));
        userAgent.getDesktopVersion.mockReturnValue(desktopVersion ?? '');

        history = require('utils/browser_history').getHistory();
    });
    return history;
}

// Like the Desktop App, sends each pushed path back to the view's onBrowserHistoryPush listeners.
function mockDesktopAPI() {
    const listeners = new Set<(pathName: string) => void>();
    const sendBrowserHistoryPush = jest.fn((path: string) => listeners.forEach((listener) => listener(path)));
    window.desktopAPI = {
        sendBrowserHistoryPush,
        onBrowserHistoryPush: (listener) => {
            listeners.add(listener);
            return () => listeners.delete(listener);
        },
    };
    return sendBrowserHistoryPush;
}

describe('getHistory().push', () => {
    beforeEach(() => {
        window.history.replaceState({}, '', '/');
    });

    afterEach(() => {
        delete window.desktopAPI;
    });

    describe('in the Desktop App', () => {
        test('should keep the search and hash of a location object', () => {
            const sendBrowserHistoryPush = mockDesktopAPI();
            const history = loadHistory('6.1.0');

            history.push({pathname: '/admin_console/reporting/server_logs', search: '?field.plugin_id=com.mattermost.calls', hash: '#latest'});

            expect(sendBrowserHistoryPush).toHaveBeenCalledWith('/admin_console/reporting/server_logs?field.plugin_id=com.mattermost.calls#latest');
            expect(window.location.pathname).toBe('/admin_console/reporting/server_logs');
            expect(window.location.search).toBe('?field.plugin_id=com.mattermost.calls');
            expect(window.location.hash).toBe('#latest');
        });

        test('should add the question mark to a search without one', () => {
            const sendBrowserHistoryPush = mockDesktopAPI();
            const history = loadHistory('6.1.0');

            history.push({pathname: '/team/channels/town-square', search: 'redirect_to=%2Fsettings'});

            expect(sendBrowserHistoryPush).toHaveBeenCalledWith('/team/channels/town-square?redirect_to=%2Fsettings');
            expect(window.location.search).toBe('?redirect_to=%2Fsettings');
        });

        test('should send a string path unchanged', () => {
            const sendBrowserHistoryPush = mockDesktopAPI();
            const history = loadHistory('6.1.0');

            history.push('/team/channels/town-square?foo=bar');

            expect(sendBrowserHistoryPush).toHaveBeenCalledWith('/team/channels/town-square?foo=bar');
            expect(window.location.search).toBe('?foo=bar');
        });
    });

    describe('in a browser', () => {
        test('should navigate to a location object with its search and hash', () => {
            const history = loadHistory();

            history.push({pathname: '/admin_console/reporting/server_logs', search: '?field.plugin_id=com.mattermost.calls', hash: '#latest'});

            expect(window.location.pathname).toBe('/admin_console/reporting/server_logs');
            expect(window.location.search).toBe('?field.plugin_id=com.mattermost.calls');
            expect(window.location.hash).toBe('#latest');
        });
    });
});
