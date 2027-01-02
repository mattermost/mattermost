// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';
import {Redirect} from 'react-router-dom';

import type {UserProfile} from '@mattermost/types/users';

import BrowserStore from 'stores/browser_store';

import LoggedIn from 'components/logged_in/logged_in';

import {renderWithContext} from 'tests/react_testing_utils';

import QueryParamActionController from './query_param_action_controller';

jest.mock('components/user_settings/modal', () => () => null);
jest.mock('actions/websocket_actions', () => ({
    initialize: jest.fn(),
    close: jest.fn(),
}));

// The global setup stubs useHistory with a fake that never changes the URL; this test needs the router's own.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

describe('open_security_settings with a redirect in the same render', () => {
    test('leaves the new URL alone, so the action can ride along in it', async () => {
        const history = createMemoryHistory({initialEntries: ['/team/town-square?action=open_security_settings']});
        const {store} = renderWithContext(
            <>
                <QueryParamActionController/>
                <Redirect to='/elsewhere?redirect_to=%2Fteam%2Ftown-square%3Faction%3Dopen_security_settings'/>
            </>,
            {},
            {history},
        );

        await new Promise((r) => setTimeout(r, 50));

        expect(history.location.pathname + history.location.search).toBe('/elsewhere?redirect_to=%2Fteam%2Ftown-square%3Faction%3Dopen_security_settings');
        expect(store.getState().views.modals.modalState.user_settings).toBeUndefined();
    });
});

describe('open_security_settings with the passkey enrollment page due', () => {
    const originalFetch = global.fetch;

    beforeEach(() => {
        global.fetch = jest.fn();
        BrowserStore.signalLogin = jest.fn();
        localStorage.clear();
        document.cookie = 'MMCSRF=tok1';
        Object.defineProperty(window, 'PublicKeyCredential', {value: function PublicKeyCredential() {}, configurable: true});
    });

    afterEach(() => {
        global.fetch = originalFetch;
        Reflect.deleteProperty(window, 'PublicKeyCredential');
        document.cookie = 'MMCSRF=; expires=Thu, 01 Jan 1970 00:00:00 GMT';
    });

    test('carries the action through the enrollment page and opens Profile at the destination', async () => {
        const history = createMemoryHistory({initialEntries: ['/team/town-square?action=open_security_settings']});
        const {store} = renderWithContext(
            <>
                <QueryParamActionController/>
                <LoggedIn
                    currentUser={{id: 'user1'} as UserProfile}
                    mfaRequired={false}
                    showTermsOfService={false}
                    passkeyEnrollmentPromptEnabled={true}
                    customProfileAttributesEnabled={false}
                    isCurrentChannelManuallyUnread={false}
                    location={history.location}
                    actions={{
                        autoUpdateTimezone: jest.fn(),
                        getChannelURLAction: jest.fn(),
                        updateApproximateViewTime: jest.fn(),
                        flushPendingChannelViewOnServer: jest.fn(),
                        getCustomProfileAttributeFields: jest.fn(),
                    }}
                >
                    <span>{'channel view'}</span>
                </LoggedIn>
            </>,
            {},
            {history},
        );

        await new Promise((r) => setTimeout(r, 50));
        const dest = '/team/town-square?action=open_security_settings';
        expect(history.location.pathname + history.location.search).toBe(`/login/passkey/enroll?redirect_to=${encodeURIComponent(dest)}`);
        expect(store.getState().views.modals.modalState.user_settings).toBeUndefined();

        // What the page does when the user continues.
        history.replace(dest);
        await new Promise((r) => setTimeout(r, 50));
        expect(store.getState().views.modals.modalState.user_settings.open).toBe(true);
        expect(history.location.search).toBe('');
    });
});
