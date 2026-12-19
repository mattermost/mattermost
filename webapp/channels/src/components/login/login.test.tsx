// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import nock from 'nock';
import React from 'react';

import {isDesktopApp} from '@mattermost/shared/utils/user_agent';
import type {UserProfile} from '@mattermost/types/users';

import * as userActions from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {RequestStatus} from 'mattermost-redux/constants';

import * as loginActions from 'actions/views/login';
import LocalStorageStore from 'stores/local_storage_store';

import Login from 'components/login/login';

import mergeObjects from 'packages/mattermost-redux/test/merge_objects';
import TestHelper from 'packages/mattermost-redux/test/test_helper';
import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import Constants, {WindowSizes} from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {isEmbedded} from 'utils/embed';
import {showNotification} from 'utils/notifications';

import type {GlobalState} from 'types/store';

jest.unmock('react-intl');
jest.unmock('react-router-dom');

jest.mock('utils/notifications', () => ({
    showNotification: jest.fn(),
}));

jest.mock('utils/desktop_api', () => ({
    dispatchNotification: jest.fn(),
    setSessionExpired: jest.fn(),
}));

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    isDesktopApp: jest.fn(),
}));

jest.mock('utils/embed', () => ({
    isEmbedded: jest.fn(() => false),
}));

describe('components/login/Login', () => {
    const baseState = {
        entities: {
            general: {
                config: {
                    EnableLdap: 'false',
                    EnableSaml: 'false',
                    EnableSignInWithEmail: 'false',
                    EnableSignInWithUsername: 'false',
                    EnableSignUpWithEmail: 'false',
                    EnableSignUpWithGitLab: 'false',
                    EnableSignUpWithOffice365: 'false',
                    EnableSignUpWithGoogle: 'false',
                    EnableSignUpWithOpenId: 'false',
                    EnableOpenServer: 'false',
                    LdapLoginFieldName: '',
                    GitLabButtonText: '',
                    GitLabButtonColor: '',
                    OpenIdButtonText: '',
                    OpenIdButtonColor: '',
                    SamlLoginButtonText: '',
                    EnableCustomBrand: 'false',
                    CustomBrandText: '',
                    CustomDescriptionText: '',
                    SiteName: 'Mattermost',
                    ExperimentalPrimaryTeam: '',
                    PasswordEnableForgotLink: 'true',
                },
                license: {
                    IsLicensed: 'false',
                },
            },
            users: {
                currentUserId: '',
                profiles: {
                    user1: {
                        id: 'user1',
                        roles: '',
                    },
                },
            },
            teams: {
                currentTeamId: 'team1',
                teams: {
                    team1: {
                        id: 'team1',
                        name: 'team-1',
                        displayName: 'Team 1',
                    },
                },
                myMembers: {
                    team1: {roles: 'team_role'},
                },
            },
        },
        requests: {
            users: {
                logout: {
                    status: RequestStatus.NOT_STARTED,
                },
            },
        },
        storage: {
            initialized: true,
        },
        views: {
            browser: {
                windowSize: WindowSizes.DESKTOP_VIEW,
            },
        },
    } as unknown as GlobalState;

    beforeEach(() => {
        LocalStorageStore.setWasLoggedIn(false);
    });

    afterEach(() => {
        // Spied login actions would otherwise leak into the tests that call the real thunks over HTTP
        jest.restoreAllMocks();
        nock.cleanAll();
    });

    it('should render', () => {
        renderWithContext(
            <Login/>,
            baseState,
        );

        expect(screen.queryByText('This server doesn’t have any sign-in methods enabled')).toBeVisible();
        expect(screen.queryByText('Log in to your account')).not.toBeInTheDocument();
    });

    it('should render with base login', () => {
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(screen.queryByText('This server doesn’t have any sign-in methods enabled')).not.toBeInTheDocument();
        expect(screen.queryByText('Log in to your account')).toBeVisible();
    });

    it('should handle session expired', async () => {
        LocalStorageStore.setWasLoggedIn(true);
        (showNotification as jest.Mock).mockReturnValue(() => Promise.resolve({status: 'success', callback: () => {}}));

        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(await screen.findByText('Your session has expired. Please log in again.')).toBeVisible();
        expect(showNotification).toHaveBeenCalled();

        await userEvent.click(screen.getByLabelText('Close'));

        expect(screen.queryByText('Your session has expired. Please log in again.')).not.toBeInTheDocument();
    });

    it('should call the correct function to show the session expired notification on Desktop App', () => {
        (isDesktopApp as jest.Mock).mockReturnValue(true);
        LocalStorageStore.setWasLoggedIn(true);
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(showNotification).not.toHaveBeenCalled();
        expect(DesktopApp.dispatchNotification).toHaveBeenCalled();
        expect(DesktopApp.setSessionExpired).toHaveBeenCalledWith(true);
    });

    it('should handle initializing when logout status success', () => {
        const state = mergeObjects(baseState, {
            requests: {
                users: {
                    logout: {
                        status: RequestStatus.SUCCESS,
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(screen.getByText('Loading')).toBeVisible();
    });

    it('should handle initializing when storage not initalized', () => {
        const state = mergeObjects(baseState, {
            storage: {
                initialized: false,
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(screen.getByText('Loading')).toBeVisible();
    });

    it('should handle suppress session expired notification on sign in change', async () => {
        LocalStorageStore.setWasLoggedIn(true);

        const history = createMemoryHistory({
            initialEntries: [
                {search: '?extra=' + Constants.SIGNIN_CHANGE},
            ],
        });

        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
            {
                history,
            },
        );

        expect(LocalStorageStore.getWasLoggedIn()).toEqual(false);

        expect(await screen.findByText('Sign-in method changed successfully')).toBeVisible();

        await userEvent.click(screen.getByLabelText('Close'));

        expect(screen.queryByText('Sign-in method changed successfully')).not.toBeInTheDocument();
    });

    it('should handle discard session expiry notification on sign in attempt', async () => {
        LocalStorageStore.setWasLoggedIn(true);

        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(await screen.findByText('Your session has expired. Please log in again.')).toBeVisible();

        const emailInput = screen.getByLabelText('Email');
        await userEvent.type(emailInput, 'user1');

        const passwordInput = screen.getByLabelText('Password');
        await userEvent.type(passwordInput, 'passw');

        await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

        expect(screen.queryByText('Your session has expired. Please log in again.')).not.toBeInTheDocument();
    });

    it('should handle gitlab text and color props', () => {
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                        EnableSignUpWithGitLab: 'true',
                        GitLabButtonText: 'GitLab 2',
                        GitLabButtonColor: '#00ff00',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        const button = screen.getByRole('link', {name: 'Gitlab Icon GitLab 2'});

        expect(button.style.color).toBe('rgb(0, 255, 0)');
        expect(button.style.borderColor).toBe('rgb(0, 255, 0)');
    });

    it('should focus username field when there is an error', async () => {
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
            {
                intlMessages: {
                    'login.noEmail': 'Please enter your email',
                },
            },
        );

        // Try to submit without entering username
        await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

        // Verify username field is focused
        const usernameInput = screen.getByLabelText('Email');
        expect(usernameInput).toHaveFocus();
    });

    it('should handle openid text and color props', () => {
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                        EnableSignUpWithOpenId: 'true',
                        OpenIdButtonText: 'OpenID 2',
                        OpenIdButtonColor: '#00ff00',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        const button = screen.getByRole('link', {name: 'OpenID Icon OpenID 2'});

        expect(button.style.color).toBe('rgb(0, 255, 0)');
        expect(button.style.borderColor).toBe('rgb(0, 255, 0)');
    });

    it('should redirect on login', async () => {
        LocalStorageStore.setWasLoggedIn(true);

        const redirectPath = '/boards/team/teamID/boardID';

        const history = createMemoryHistory({
            initialEntries: [
                {search: '?redirect_to=' + redirectPath},
            ],
        });
        history.push = jest.fn().mockImplementation(history.push);

        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                    },
                },
                users: {
                    currentUserId: 'user1',
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
            {
                history,
            },
        );

        expect(history.push).toHaveBeenCalledWith(redirectPath);
    });

    it('should not show dont have an account when open server is disabled', () => {
        const state = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableOpenServer: 'false',
                    },
                },
            },
        });

        renderWithContext(
            <Login/>,
            state,
        );

        expect(screen.queryByText('Don\'t have an account')).not.toBeInTheDocument();
    });

    describe('EnableGuestMagicLink', () => {
        // The server only answers the login type pre-check while guest accounts are licensed and enabled
        const magicLinkState = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                        EnableGuestAccounts: 'true',
                        EnableGuestMagicLink: 'true',
                    },
                    license: {
                        IsLicensed: 'true',
                        GuestAccounts: 'true',
                    },
                },
            },
        });

        it('should show password field when EnableGuestMagicLink is false', async () => {
            const state = mergeObjects(magicLinkState, {
                entities: {
                    general: {
                        config: {
                            EnableGuestMagicLink: 'false',
                        },
                    },
                },
            });

            renderWithContext(
                <Login/>,
                state,
            );

            // Password field should be visible
            expect(screen.getByLabelText('Password')).toBeVisible();
        });

        it('should hide password field initially when EnableGuestMagicLink is true', async () => {
            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            // Password field should not be visible initially
            expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
        });

        it('should show GuestMagicLinkCard when user login type is guest_magic_link', async () => {
            // Mock the getUserLoginType to return 'magic_link'
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: Constants.MAGIC_LINK_SERVICE,
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            // Should show the guest magic link success message
            expect(await screen.findByText('Magic link sent to your email')).toBeVisible();
            expect(screen.getByText('Check your email for a magic link to log in without a password.')).toBeVisible();
            expect(screen.getByText('The link expires in five minutes.')).toBeVisible();
        });

        it('should show password field when user login type requires password', async () => {
            // Mock the getUserLoginType to return empty string (requires password)
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: '',
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            // Password field should not be visible initially
            expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            // Password field should now be visible
            expect(await screen.findByLabelText('Password')).toBeVisible();
            expect(mockGetUserLoginType).toHaveBeenCalledWith('user@example.com');
        });

        it('should show the server error when the login type request fails', async () => {
            TestHelper.initBasic(Client4);
            nock(Client4.getBaseRoute()).
                post('/users/login/type').
                reply(404, {
                    id: 'api.user.login.guest_magic_link.disabled.error',
                    message: 'Login with magic link is disabled.',
                    status_code: 404,
                });

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            expect(await screen.findByText('Login with magic link is disabled.')).toBeVisible();
        });

        it('should show an invalid response error when the login type request returns an empty body', async () => {
            TestHelper.initBasic(Client4);
            nock(Client4.getBaseRoute()).
                post('/users/login/type').
                reply(404, '', {'Content-Type': 'application/json'});

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            expect(await screen.findByText('Received invalid response from the server.')).toBeVisible();
            expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
        });

        it('should focus password field after it appears when password is required', async () => {
            // Mock the getUserLoginType to return empty string (requires password)
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: '',
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            // Password field should appear and be focused
            const passwordField = await screen.findByLabelText('Password');
            expect(passwordField).toBeVisible();

            await waitFor(() => expect(passwordField).toHaveFocus());
        });

        it('should submit with password when password field is shown', async () => {
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: '',
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            const mockLogin = jest.fn().mockReturnValue(async () => ({
                data: true,
            }));
            jest.spyOn(loginActions, 'login').mockImplementation(mockLogin);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            // First submit - triggers getUserLoginType
            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));
            expect(mockGetUserLoginType).toHaveBeenCalledWith('user@example.com');

            // Password field should appear
            const passwordField = await screen.findByLabelText('Password');
            await userEvent.type(passwordField, 'password123');

            // Second submit - triggers actual login
            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            expect(mockLogin).toHaveBeenCalledWith('user@example.com', 'password123', undefined);
        });

        it('should not show forgot password link when EnableGuestMagicLink is true and password not required', async () => {
            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            // Forgot password link should not be visible when password field is hidden
            expect(screen.queryByText('Forgot your password?')).not.toBeInTheDocument();
        });

        it('should show forgot password link when password field is displayed', async () => {
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: '',
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            // After password field appears, forgot password link should be visible
            await screen.findByLabelText('Password');
            expect(screen.getByText('Forgot your password?')).toBeVisible();
        });

        it('should hide password field when user starts typing in login ID after password field appeared', async () => {
            // Mock the getUserLoginType to return empty string (requires password)
            const mockGetUserLoginType = jest.fn().mockReturnValue(async () => ({
                data: {
                    auth_service: '',
                    is_deactivated: false,
                },
            }));
            jest.spyOn(loginActions, 'getUserLoginType').mockImplementation(mockGetUserLoginType);

            renderWithContext(
                <Login/>,
                magicLinkState,
            );

            const emailInput = screen.getByLabelText('Email');
            await userEvent.type(emailInput, 'user@example.com');

            // Click login - password field should appear
            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));
            expect(await screen.findByLabelText('Password')).toBeVisible();

            // User starts typing in the login ID field again
            await userEvent.clear(emailInput);
            await userEvent.type(emailInput, 'different@example.com');

            // Password field should be hidden
            expect(screen.queryByLabelText('Password')).not.toBeInTheDocument();
        });

        // The pre-check response is nocked but left unconsumed on purpose: an untouched
        // interceptor is what proves the request was never made
        const expectPasswordLoginWithoutPreCheck = async (state: GlobalState) => {
            TestHelper.initBasic(Client4);
            const preCheck = nock(Client4.getBaseRoute()).
                post('/users/login/type').
                reply(404, '', {'Content-Type': 'application/json'});

            const mockLogin = jest.fn().mockReturnValue(async () => ({
                data: true,
            }));
            jest.spyOn(loginActions, 'login').mockImplementation(mockLogin);

            renderWithContext(
                <Login/>,
                state,
            );

            await userEvent.type(screen.getByLabelText('Email'), 'user@example.com');
            await userEvent.type(screen.getByLabelText('Password'), 'password123');
            await userEvent.click(screen.getByRole('button', {name: 'Log in'}));

            expect(mockLogin).toHaveBeenCalledWith('user@example.com', 'password123', undefined);
            expect(screen.queryByText('Received invalid response from the server.')).not.toBeInTheDocument();
            expect(preCheck.isDone()).toBe(false);
        };

        it('should log in with a password when guest accounts are disabled but EnableGuestMagicLink is true', async () => {
            await expectPasswordLoginWithoutPreCheck(mergeObjects(magicLinkState, {
                entities: {
                    general: {
                        config: {
                            EnableGuestAccounts: 'false',
                        },
                    },
                },
            }));
        });

        it('should log in with a password when the license does not include guest accounts', async () => {
            await expectPasswordLoginWithoutPreCheck(mergeObjects(magicLinkState, {
                entities: {
                    general: {
                        license: {
                            GuestAccounts: 'false',
                        },
                    },
                },
            }));
        });
    });

    describe('passkey sign-in', () => {
        const passkeyState = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        EnableSignInWithEmail: 'true',
                        PasskeyLoginEnabled: 'true',
                    },
                },
            },
        });
        const onlyPasskeyState = mergeObjects(baseState, {
            entities: {
                general: {
                    config: {
                        PasskeyLoginEnabled: 'true',
                    },
                },
            },
        });
        const redirectPath = '/boards/team/teamID/boardID';
        const beginResult = {
            ceremony_id: 'ceremony1',
            options: {publicKey: {challenge: 'AQID', rpId: 'mm.example.com', userVerification: 'required' as const}},
        };
        const rawCredential = {
            id: 'credential1',
            rawId: new Uint8Array([1, 2, 3]).buffer,
            type: 'public-key',
            authenticatorAttachment: 'platform',
            getClientExtensionResults: () => ({}),
            response: {
                clientDataJSON: new Uint8Array([4]).buffer,
                authenticatorData: new Uint8Array([5]).buffer,
                signature: new Uint8Array([6]).buffer,
                userHandle: new Uint8Array([7]).buffer,
            },
        };
        const abortError = (name: string) => Object.assign(new Error(name), {name});

        let get: jest.Mock;
        let signalUnknownCredential: jest.Mock;
        let beginLogin: jest.SpyInstance;
        let finishLogin: jest.SpyInstance;

        const renderLogin = (state: GlobalState) => {
            const history = createMemoryHistory({initialEntries: [{pathname: '/login', search: '?redirect_to=' + redirectPath}]});
            renderWithContext(<Login/>, state, {history});
            return history;
        };

        beforeEach(() => {
            (isDesktopApp as jest.Mock).mockReturnValue(false);
            (isEmbedded as jest.Mock).mockReturnValue(false);
            beginLogin = jest.spyOn(Client4, 'beginPasskeyLogin').mockResolvedValue(beginResult);
            finishLogin = jest.spyOn(Client4, 'finishPasskeyLogin').mockResolvedValue({id: 'user1', roles: ''} as UserProfile);
            jest.spyOn(userActions, 'loadMe').mockReturnValue(async () => ({data: true}));
            get = jest.fn().mockResolvedValue(rawCredential);
            Object.defineProperty(navigator, 'credentials', {value: {get}, configurable: true});

            // jsdom has no WebAuthn; the option is hidden without it.
            signalUnknownCredential = jest.fn().mockResolvedValue(undefined);
            Object.defineProperty(window, 'PublicKeyCredential', {value: Object.assign(function PublicKeyCredential() {}, {signalUnknownCredential}), configurable: true});
        });

        afterEach(() => {
            Reflect.deleteProperty(window, 'PublicKeyCredential');
            Reflect.deleteProperty(navigator, 'credentials');
        });

        it('shows a passkey option under the form when passkey sign-in is enabled', () => {
            renderLogin(passkeyState);

            expect(screen.getByRole('link', {name: 'Passkey'})).toBeVisible();
            expect(screen.getByText('or log in with')).toBeVisible();
        });

        it('shows no passkey option, and no divider, when passkey sign-in is disabled', () => {
            renderLogin(mergeObjects(passkeyState, {entities: {general: {config: {PasskeyLoginEnabled: 'false'}}}}));

            expect(screen.queryByRole('link', {name: 'Passkey'})).not.toBeInTheDocument();
            expect(screen.queryByText('or log in with')).not.toBeInTheDocument();
            expect(screen.getByText('Log in', {selector: 'p'})).toBeVisible();
        });

        it('shows no passkey option in the desktop app', () => {
            (isDesktopApp as jest.Mock).mockReturnValue(true);
            renderLogin(passkeyState);

            expect(screen.getByRole('button', {name: 'Log in'})).toBeVisible();
            expect(screen.queryByRole('link', {name: 'Passkey'})).not.toBeInTheDocument();
        });

        it('shows no passkey option when embedded', () => {
            (isEmbedded as jest.Mock).mockReturnValue(true);
            renderLogin(passkeyState);

            expect(screen.getByRole('button', {name: 'Log in'})).toBeVisible();
            expect(screen.queryByRole('link', {name: 'Passkey'})).not.toBeInTheDocument();
        });

        it('shows no passkey option when the browser has no WebAuthn', () => {
            Reflect.deleteProperty(window, 'PublicKeyCredential');
            renderLogin(passkeyState);

            expect(screen.getByRole('button', {name: 'Log in'})).toBeVisible();
            expect(screen.queryByRole('link', {name: 'Passkey'})).not.toBeInTheDocument();
        });

        it('offers the passkey option instead of the no-methods page when it is the only method', () => {
            renderLogin(onlyPasskeyState);

            expect(screen.getByText('Log in with one of the following:')).toBeVisible();
            expect(screen.getByRole('link', {name: 'Passkey'})).toBeVisible();
            expect(screen.queryByText('This server doesn’t have any sign-in methods enabled')).not.toBeInTheDocument();
        });

        it('shows the no-methods page when passkeys are the only method but the browser cannot use them', () => {
            Reflect.deleteProperty(window, 'PublicKeyCredential');
            renderLogin(onlyPasskeyState);

            expect(screen.getByText('This server doesn’t have any sign-in methods enabled')).toBeVisible();
        });

        it('signs in with the chosen passkey and redirects as after a password login', async () => {
            const history = renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
            expect(get.mock.calls[0][0].publicKey.challenge).toBeInstanceOf(ArrayBuffer);
            expect(finishLogin.mock.calls[0][0]).toBe('ceremony1');
            expect(finishLogin.mock.calls[0][1]).toMatchObject({id: 'credential1', response: {userHandle: 'Bw'}});
        });

        it('records the user as enrolled in this browser after a successful passkey sign-in', async () => {
            localStorage.clear();
            const history = renderLogin(passkeyState);
            expect(LocalStorageStore.isPasskeyPromptDue('user1', 'login')).toBe(true);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
            expect(LocalStorageStore.isPasskeyPromptDue('user1', 'login')).toBe(false);
            expect(LocalStorageStore.isPasskeyPromptDue('user2', 'login')).toBe(true);
        });

        it('does not record the user as enrolled when the server refuses the passkey sign-in', async () => {
            localStorage.clear();
            finishLogin.mockRejectedValue({server_error_id: 'api.user.login.not_verified.app_error', message: 'Email not verified'});
            renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText('Email not verified')).toBeVisible();
            expect(LocalStorageStore.isPasskeyPromptDue('user1', 'login')).toBe(true);
        });

        const noPasskeyUsed = 'No passkey was used. Use a device that has a passkey for this server, or log in another way.';

        it('says no passkey was used, and stays usable, when the browser prompt is cancelled or finds no passkey', async () => {
            get.mockRejectedValueOnce(abortError('NotAllowedError'));
            const history = renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText(noPasskeyUsed)).toBeVisible();
            expect(screen.getByLabelText('Email')).toBeEnabled();
            expect(finishLogin).not.toHaveBeenCalled();
            expect(history.location.pathname).toBe('/login');

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));
            await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
        });

        it('says no passkey was used when the browser returns no credential', async () => {
            get.mockResolvedValueOnce(null);
            renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText(noPasskeyUsed)).toBeVisible();
            expect(finishLogin).not.toHaveBeenCalled();
        });

        it.each([
            ['the browser prompt is cancelled', () => get.mockRejectedValueOnce(abortError('NotAllowedError')), noPasskeyUsed],
            ['the server refuses the passkey', () => finishLogin.mockRejectedValueOnce({server_error_id: 'api.user.login.inactive.app_error', message: 'Login failed because your account has been deactivated.'}), 'Login failed because your account has been deactivated.'],
        ])('keeps the typed login ID when %s', async (_name, fail, message) => {
            fail();
            renderLogin(passkeyState);
            await userEvent.type(screen.getByLabelText('Email'), 'someone@example.com');

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText(message)).toBeVisible();
            expect(screen.getByLabelText('Email')).toHaveValue('someone@example.com');
        });

        it('stays silent and usable when the browser prompt is aborted', async () => {
            get.mockRejectedValueOnce(abortError('AbortError'));
            const history = renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            await waitFor(() => expect(screen.getByLabelText('Email')).toBeEnabled());
            expect(screen.queryByRole('button', {name: 'Close'})).not.toBeInTheDocument();
            expect(history.location.pathname).toBe('/login');

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));
            await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
        });

        it('marks the passkey option aria-disabled only while the ceremony is in flight', async () => {
            let cancel: (reason: Error) => void = () => {};
            get.mockReturnValueOnce(new Promise((_, reject) => {
                cancel = reject;
            }));
            renderLogin(passkeyState);
            expect(screen.getByRole('link', {name: 'Passkey'})).not.toHaveAttribute('aria-disabled', 'true');

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            await waitFor(() => expect(screen.getByRole('link', {name: 'Passkey'})).toHaveAttribute('aria-disabled', 'true'));

            cancel(abortError('NotAllowedError'));

            await waitFor(() => expect(screen.getByRole('link', {name: 'Passkey'})).not.toHaveAttribute('aria-disabled', 'true'));
        });

        it('says so, and leaves the passkey alone in the browser, when the server does not know it', async () => {
            finishLogin.mockRejectedValue({server_error_id: 'app.passkey.unknown_credential.app_error', message: 'unknown'});
            renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText('This passkey isn’t registered on this server. Choose another passkey or log in another way.')).toBeVisible();
            expect(signalUnknownCredential).not.toHaveBeenCalled();
            expect(screen.getByLabelText('Email')).toBeEnabled();
        });

        it('shows the server message when the server refuses the sign-in', async () => {
            finishLogin.mockRejectedValue({server_error_id: 'api.user.login.not_verified.app_error', message: 'Email not verified'});
            const history = renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText('Email not verified')).toBeVisible();
            expect(signalUnknownCredential).not.toHaveBeenCalled();
            expect(history.location.pathname).toBe('/login');
            expect(screen.getByLabelText('Email')).toBeEnabled();
        });

        it('shows the server message when the sign-in cannot begin', async () => {
            beginLogin.mockRejectedValue({server_error_id: 'api.passkey.login_disabled.app_error', message: 'Passkey sign-in is turned off'});
            renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText('Passkey sign-in is turned off')).toBeVisible();
            expect(get).not.toHaveBeenCalled();
            expect(screen.getByLabelText('Email')).toBeEnabled();
        });

        it('shows a fallback message when the error has no text', async () => {
            beginLogin.mockRejectedValue({message: ''});
            renderLogin(passkeyState);

            await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

            expect(await screen.findByText('Couldn’t log in with your passkey. Try again.')).toBeVisible();
            expect(screen.getByLabelText('Email')).toBeEnabled();
        });

        describe('autofill', () => {
            type PendingGet = {signal: AbortSignal; resolve: (credential: unknown) => void};

            const timedOut = 'Your passkey sign-in timed out. Choose your passkey again.';
            let pending: PendingGet[];
            let modalSawAbortedAutofill: boolean | undefined;

            const renderAutofill = (state: GlobalState) => {
                const history = createMemoryHistory({initialEntries: [{pathname: '/login', search: '?redirect_to=' + redirectPath}]});
                const {unmount} = renderWithContext(<Login/>, state, {history});
                return {history, unmount};
            };

            beforeEach(() => {
                pending = [];
                modalSawAbortedAutofill = undefined;
                (window.PublicKeyCredential as unknown as Record<string, unknown>).isConditionalMediationAvailable = jest.fn().mockResolvedValue(true);

                // The conditional request stays pending until the test resolves it or its signal aborts.
                get.mockImplementation((options: CredentialRequestOptions) => {
                    if (options.mediation === 'conditional') {
                        return new Promise((resolve, reject) => {
                            const signal = options.signal as AbortSignal;
                            pending.push({signal, resolve});
                            signal.addEventListener('abort', () => reject(abortError('AbortError')));
                        });
                    }
                    modalSawAbortedAutofill = pending.length > 0 && pending.every((p) => p.signal.aborted);
                    return Promise.resolve(rawCredential);
                });
            });

            it('offers passkeys in the login field and signs in when one is picked', async () => {
                const {history} = renderAutofill(passkeyState);

                expect(screen.getByLabelText('Email')).toHaveAttribute('autocomplete', 'username webauthn');
                await waitFor(() => expect(pending).toHaveLength(1));
                expect(get.mock.calls[0][0].mediation).toBe('conditional');
                expect(get.mock.calls[0][0].signal).toBeInstanceOf(AbortSignal);
                expect(get.mock.calls[0][0].publicKey.challenge).toBeInstanceOf(ArrayBuffer);

                pending[0].resolve(rawCredential);

                await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
                expect(finishLogin.mock.calls[0][0]).toBe('ceremony1');
                expect(finishLogin.mock.calls[0][1]).toMatchObject({id: 'credential1', response: {userHandle: 'Bw'}});
            });

            it.each([
                ['missing', undefined],
                ['false', jest.fn().mockResolvedValue(false)],
            ])('does not arm autofill when isConditionalMediationAvailable is %s, and the option still signs in', async (_, available) => {
                (window.PublicKeyCredential as unknown as Record<string, unknown>).isConditionalMediationAvailable = available;
                const {history} = renderAutofill(passkeyState);

                await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

                await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
                expect(pending).toHaveLength(0);
                expect(beginLogin).toHaveBeenCalledTimes(1);
            });

            it('neither arms autofill nor tags the field when passkey sign-in is disabled', async () => {
                renderAutofill(mergeObjects(passkeyState, {entities: {general: {config: {PasskeyLoginEnabled: 'false'}}}}));

                await waitFor(() => expect(screen.getByLabelText('Email')).toBeVisible());
                expect(screen.getByLabelText('Email')).not.toHaveAttribute('autocomplete', expect.stringContaining('webauthn'));
                expect(beginLogin).not.toHaveBeenCalled();
            });

            it('aborts the pending autofill request before the option opens its own prompt, without a banner', async () => {
                const {history} = renderAutofill(passkeyState);
                await waitFor(() => expect(pending).toHaveLength(1));

                await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

                await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
                expect(modalSawAbortedAutofill).toBe(true);
                expect(screen.queryByRole('button', {name: 'Close'})).not.toBeInTheDocument();
            });

            it('arms autofill again when the option\'s prompt is cancelled', async () => {
                renderAutofill(passkeyState);
                await waitFor(() => expect(pending).toHaveLength(1));
                get.mockImplementationOnce(() => {
                    modalSawAbortedAutofill = pending[0].signal.aborted;
                    return Promise.reject(abortError('NotAllowedError'));
                });

                await userEvent.click(screen.getByRole('link', {name: 'Passkey'}));

                await waitFor(() => expect(pending).toHaveLength(2));
                expect(modalSawAbortedAutofill).toBe(true);
                expect(pending[1].signal.aborted).toBe(false);
                expect(screen.getByText(noPasskeyUsed)).toBeVisible();
            });

            it('says the sign-in timed out and arms autofill again when the ceremony expired', async () => {
                finishLogin.mockRejectedValueOnce({server_error_id: 'app.passkey.ceremony_invalid.app_error', message: 'invalid ceremony'});
                const {history} = renderAutofill(passkeyState);
                await waitFor(() => expect(pending).toHaveLength(1));

                pending[0].resolve(rawCredential);

                expect(await screen.findByText(timedOut)).toBeVisible();
                await waitFor(() => expect(pending).toHaveLength(2));
                expect(beginLogin).toHaveBeenCalledTimes(2);
                expect(screen.getByLabelText('Email')).toBeEnabled();

                pending[1].resolve(rawCredential);

                await waitFor(() => expect(history.location.pathname).toBe(redirectPath));
            });

            it('aborts the pending autofill request when the page is left', async () => {
                const {unmount} = renderAutofill(passkeyState);
                await waitFor(() => expect(pending).toHaveLength(1));

                unmount();

                expect(pending[0].signal.aborted).toBe(true);
            });

            it('shows nothing when an autofill request ends without a passkey', async () => {
                get.mockImplementationOnce(() => Promise.reject(abortError('NotAllowedError')));
                renderAutofill(passkeyState);

                await waitFor(() => expect(get).toHaveBeenCalledTimes(1));
                expect(get.mock.calls[0][0].mediation).toBe('conditional');
                await waitFor(() => expect(screen.getByLabelText('Email')).toBeEnabled());
                expect(screen.queryByText(noPasskeyUsed)).not.toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Close'})).not.toBeInTheDocument();
            });

            it('shows nothing when autofill cannot begin', async () => {
                let refuse: (reason: unknown) => void = () => {};
                beginLogin.mockReturnValueOnce(new Promise((_, reject) => {
                    refuse = reject;
                }));
                renderAutofill(passkeyState);
                await waitFor(() => expect(beginLogin).toHaveBeenCalledTimes(1));

                await act(async () => {
                    refuse({server_error_id: 'api.passkey.login_disabled.app_error', message: 'Passkey sign-in is turned off'});
                });

                expect(screen.queryByText('Passkey sign-in is turned off')).not.toBeInTheDocument();
                expect(screen.queryByRole('button', {name: 'Close'})).not.toBeInTheDocument();
                expect(get).not.toHaveBeenCalled();
            });
        });
    });
});
