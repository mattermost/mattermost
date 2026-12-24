// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {Redirect} from 'react-router-dom';

import type {UserProfile} from '@mattermost/types/users';

import * as GlobalActions from 'actions/global_actions';
import * as WebSocketActions from 'actions/websocket_actions';
import BrowserStore from 'stores/browser_store';
import LocalStorageStore from 'stores/local_storage_store';

import ConnectedLoggedIn from 'components/logged_in';
import LoggedIn from 'components/logged_in/logged_in';
import type {Props} from 'components/logged_in/logged_in';

import {fireEvent, renderWithContext, screen} from 'tests/react_testing_utils';
import {isPasskeyEnrollmentDue, setPasskeyEnrollmentHandled} from 'utils/passkeys';

jest.mock('react-router-dom', () => {
    const actual = jest.requireActual('react-router-dom');
    return {
        ...actual,
        Redirect: jest.fn(() => null),
    };
});

jest.mock('actions/websocket_actions', () => ({
    initialize: jest.fn(),
    close: jest.fn(),
}));

BrowserStore.signalLogin = jest.fn();

describe('components/logged_in/LoggedIn', () => {
    const originalFetch = global.fetch;
    beforeAll(() => {
        global.fetch = jest.fn();
    });
    afterAll(() => {
        global.fetch = originalFetch;
    });
    afterEach(() => {
        (Redirect as unknown as jest.Mock).mockClear();
    });

    const children = <span>{'Test'}</span>;
    const baseProps: Props = {
        currentUser: {} as UserProfile,
        mfaRequired: false,
        customProfileAttributesEnabled: false,
        actions: {
            autoUpdateTimezone: jest.fn(),
            getChannelURLAction: jest.fn(),
            updateApproximateViewTime: jest.fn(),
            flushPendingChannelViewOnServer: jest.fn(),
            getCustomProfileAttributeFields: jest.fn(),
        },
        isCurrentChannelManuallyUnread: false,
        showTermsOfService: false,
        passkeyEnrollmentPromptEnabled: false,
        location: {
            pathname: '/',
            search: '',
        },
    };

    it('should render loading state without user', () => {
        const props = {
            ...baseProps,
            currentUser: undefined,
        };

        const {container} = renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(container.querySelector('.loading-screen')).toBeInTheDocument();
    });

    it('should redirect to mfa when required and not on /mfa/setup', () => {
        const props = {
            ...baseProps,
            mfaRequired: true,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(Redirect).toHaveBeenCalledWith(
            expect.objectContaining({to: '/mfa/setup'}),
            undefined,
        );
    });

    it('should render children when mfa required and already on /mfa/setup', () => {
        const props = {
            ...baseProps,
            mfaRequired: true,
            location: {
                pathname: '/mfa/setup',
                search: '',
            },
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(screen.getByText('Test')).toBeInTheDocument();
    });

    it('should render children when mfa is not required and on /mfa/confirm', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            location: {
                pathname: '/mfa/confirm',
                search: '',
            },
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(screen.getByText('Test')).toBeInTheDocument();
    });

    it('should redirect to terms of service when mfa not required and terms of service required but not on /terms_of_service', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: true,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(Redirect).toHaveBeenCalledWith(
            expect.objectContaining({to: '/terms_of_service?redirect_to=%2F'}),
            undefined,
        );
    });

    it('should render children when mfa is not required and terms of service required and on /terms_of_service', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: true,
            location: {
                pathname: '/terms_of_service',
                search: '',
            },
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(screen.getByText('Test')).toBeInTheDocument();
    });

    it('should render children when neither mfa nor terms of service required', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: false,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(screen.getByText('Test')).toBeInTheDocument();
    });

    it('should signal to other tabs when login is successful', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: true,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

        expect(BrowserStore.signalLogin).toHaveBeenCalledTimes(1);
    });

    it('should set state to unfocused if it starts in the background', () => {
        document.hasFocus = jest.fn(() => false);

        const obj = Object.assign(GlobalActions);
        obj.emitBrowserFocus = jest.fn();

        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: true,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);
        expect(obj.emitBrowserFocus).toHaveBeenCalledTimes(1);
    });

    it('should not make viewChannel call on unload', () => {
        const props = {
            ...baseProps,
            mfaRequired: false,
            showTermsOfService: false,
        };

        renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);
        expect(screen.getByText('Test')).toBeInTheDocument();

        fireEvent(window, new Event('beforeunload'));
        expect(fetch).not.toHaveBeenCalledWith('/api/v4/channels/members/me/view');
    });

    it('should flush the pending channel view on unload with a request that outlives the page', () => {
        renderWithContext(<LoggedIn {...baseProps}>{children}</LoggedIn>);

        fireEvent(window, new Event('beforeunload'));
        expect(baseProps.actions.flushPendingChannelViewOnServer).toHaveBeenCalledWith(true);
    });

    it('should close the websocket on unload only while mounted', () => {
        const {unmount} = renderWithContext(<LoggedIn {...baseProps}>{children}</LoggedIn>);
        unmount();
        jest.mocked(WebSocketActions.close).mockClear();

        fireEvent(window, new Event('beforeunload'));
        expect(WebSocketActions.close).not.toHaveBeenCalled();

        renderWithContext(<LoggedIn {...baseProps}>{children}</LoggedIn>);
        fireEvent(window, new Event('beforeunload'));
        expect(WebSocketActions.close).toHaveBeenCalledTimes(1);
    });

    describe('custom profile attributes', () => {
        it('should call getCustomProfileAttributeFields when feature is enabled on mount', () => {
            const props = {
                ...baseProps,
                customProfileAttributesEnabled: true,
            };

            renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

            expect(props.actions.getCustomProfileAttributeFields).toHaveBeenCalledTimes(1);
        });

        it('should not call getCustomProfileAttributeFields when feature is disabled', () => {
            const props = {
                ...baseProps,
                customProfileAttributesEnabled: false,
            };

            renderWithContext(<LoggedIn {...props}>{children}</LoggedIn>);

            expect(props.actions.getCustomProfileAttributeFields).not.toHaveBeenCalled();
        });
    });

    describe('passkey enrollment page', () => {
        const due = {
            ...baseProps,
            currentUser: {id: 'user1'} as UserProfile,
            passkeyEnrollmentPromptEnabled: true,
            location: {pathname: '/team/pl/abc', search: '?action=open_security_settings'},
        };

        beforeEach(() => {
            localStorage.clear();
            document.cookie = 'MMCSRF=tok1';
            setPasskeyEnrollmentHandled('');
            Object.defineProperty(window, 'PublicKeyCredential', {value: function PublicKeyCredential() {}, configurable: true});
        });

        afterEach(() => {
            Reflect.deleteProperty(window, 'PublicKeyCredential');
            document.cookie = 'MMCSRF=; expires=Thu, 01 Jan 1970 00:00:00 GMT';
        });

        it('sends a login that is due to the page, keeping the path and query to return to', () => {
            renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>);

            expect(Redirect).toHaveBeenCalledWith(
                expect.objectContaining({to: '/login/passkey/enroll?redirect_to=%2Fteam%2Fpl%2Fabc%3Faction%3Dopen_security_settings'}),
                undefined,
            );
            expect(screen.queryByText('Test')).not.toBeInTheDocument();
        });

        it.each([
            ['MFA setup is required', {mfaRequired: true}, '/mfa/setup'],
            ['the terms of service are required', {showTermsOfService: true}, '/terms_of_service?redirect_to=%2Fteam%2Fpl%2Fabc'],
        ])('sends the user to their own page first when %s', (_name, extra, to) => {
            renderWithContext(<LoggedIn {...{...due, ...extra}}>{children}</LoggedIn>);

            expect(Redirect).toHaveBeenCalledTimes(1);
            expect(Redirect).toHaveBeenCalledWith(expect.objectContaining({to}), undefined);
        });

        it.each(['/mfa/setup', '/mfa/confirm', '/terms_of_service', '/_popout/thread/team/post1'])('leaves %s alone', (pathname) => {
            renderWithContext(<LoggedIn {...{...due, location: {pathname, search: ''}}}>{children}</LoggedIn>);

            expect(Redirect).not.toHaveBeenCalled();
            expect(screen.getByText('Test')).toBeInTheDocument();
        });

        it('does not redirect when the enrollment prompt is off', () => {
            renderWithContext(<LoggedIn {...{...due, passkeyEnrollmentPromptEnabled: false}}>{children}</LoggedIn>);

            expect(Redirect).not.toHaveBeenCalled();
        });

        it.each([
            ['sends', 'after_login', 1],
            ['does not send', 'never', 0],
        ] as const)('%s a password login to the page when enrollment is on and the prompt setting is %s', (_name, prompt, redirects) => {
            renderWithContext(
                <ConnectedLoggedIn
                    match={{url: '/team/pl/abc'}}
                    location={due.location}
                >
                    {children}
                </ConnectedLoggedIn>,
                {
                    entities: {
                        general: {config: {PasskeyEnrollmentEnabled: 'true', PasskeyEnrollmentPrompt: prompt}},
                        users: {currentUserId: 'user1', profiles: {user1: {id: 'user1', roles: 'system_user'}}},
                    },
                },
                {useMockedStore: true},
            );

            expect(Redirect).toHaveBeenCalledTimes(redirects);
        });

        it('does not redirect once this login was skipped', () => {
            LocalStorageStore.setPasskeyPromptSkipped('tok1');
            renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>);

            expect(Redirect).not.toHaveBeenCalled();
            expect(screen.getByText('Test')).toBeInTheDocument();
        });

        it('does not redirect a login already under way when enrollment is turned on', () => {
            const {rerender} = renderWithContext(<LoggedIn {...{...due, passkeyEnrollmentPromptEnabled: false}}>{children}</LoggedIn>);
            rerender(<LoggedIn {...due}>{children}</LoggedIn>);

            expect(Redirect).not.toHaveBeenCalled();
            expect(screen.getByText('Test')).toBeInTheDocument();
        });

        it('does not send a login back once the page let it go, even when localStorage could not record that', () => {
            const setItem = jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
                throw new Error('QuotaExceededError');
            });
            setPasskeyEnrollmentHandled('tok1');
            expect(isPasskeyEnrollmentDue('user1')).toBe(true);

            renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>);

            expect(Redirect).not.toHaveBeenCalled();
            expect(screen.getByText('Test')).toBeInTheDocument();
            setItem.mockRestore();
        });

        it('redirects once per login: a later render of the same login stays, a new login is sent again', () => {
            const {unmount} = renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>);
            unmount();
            renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>).unmount();
            expect(Redirect).toHaveBeenCalledTimes(1);

            document.cookie = 'MMCSRF=tok2';
            renderWithContext(<LoggedIn {...due}>{children}</LoggedIn>);

            expect(Redirect).toHaveBeenCalledTimes(2);
        });
    });
});
