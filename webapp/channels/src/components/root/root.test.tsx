// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';
import type {RouteComponentProps} from 'react-router-dom';
import {bindActionCreators} from 'redux';

import {Client4} from 'mattermost-redux/client';

import * as GlobalActions from 'actions/global_actions';

import testConfigureStore from 'packages/mattermost-redux/test/test_store';
<<<<<<< HEAD
import {act, renderWithContext, waitFor} from 'tests/react_testing_utils';
=======
import {renderWithContext, screen, waitFor} from 'tests/react_testing_utils';
>>>>>>> 8a50244d5d (Fix the policy console and add the sign-in step pages)
import * as BrowserUtils from 'utils/browser_utils';
import {StoragePrefixes} from 'utils/constants';

import {handleLoginLogoutSignal, redirectToOnboardingOrDefaultTeam} from './actions';
import type {Props} from './root';
import Root, {doesRouteBelongToTeamControllerRoutes} from './root';

jest.mock('actions/telemetry_actions');

jest.mock('components/announcement_bar', () => () => <div/>);
jest.mock('components/team_sidebar', () => () => <div/>);
jest.mock('components/mobile_view_watcher', () => () => <div/>);
jest.mock('./performance_reporter_controller', () => () => <div/>);
jest.mock('components/user_settings/modal', () => () => null);

// The global setup stubs useHistory with a fake at another URL; QueryParamActionController acts only on the router's own.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

jest.mock('utils/utils', () => ({
    applyThemeStyles: jest.fn(),
    updateDesktopTheme: jest.fn(),
    makeIsEligibleForClick: jest.fn(),
}));

jest.mock('utils/browser_utils', () => ({
    reloadPage: jest.fn(),
    navigateTo: jest.fn(),
}));

jest.mock('actions/global_actions', () => ({
    redirectUserToDefaultTeam: jest.fn(),
}));

jest.mock('mattermost-redux/actions/general', () => ({
    ...jest.requireActual('mattermost-redux/actions/general'),
    setUrl: () => {},
}));

describe('components/Root', () => {
    const store = testConfigureStore();

    const baseProps: Props = {
        isConfigLoaded: true,
        telemetryEnabled: true,
        noAccounts: false,
        telemetryId: '1234ab',
        serviceEnvironment: undefined,
        siteURL: 'http://localhost:8065',
        iosDownloadLink: undefined,
        androidDownloadLink: undefined,
        appDownloadLink: undefined,
        showTermsOfService: false,
        plugins: [],
        products: [],
        showLaunchingWorkspace: false,
        rhsIsExpanded: false,
        rhsIsOpen: false,
        rhsState: null,
        shouldShowAppBar: false,
        isCloud: false,
        isLoggedIn: false,
        enableDesktopLandingPage: true,
        actions: {
            loadConfigAndMe: jest.fn().mockImplementation(() => {
                return Promise.resolve({
                    isLoaded: true,
                    isMeRequested: false,
                });
            }),
            loadRecentlyUsedCustomEmojis: jest.fn(),
            migrateRecentEmojis: jest.fn(),
            initializeProducts: jest.fn(),
            ...bindActionCreators({
                handleLoginLogoutSignal,
                redirectToOnboardingOrDefaultTeam,
            }, store.dispatch),
        },
        dispatch: store.dispatch,
        permalinkRedirectTeamName: 'myTeam',
        ...{
            location: {
                pathname: '/',
            },
            history: {
                push: jest.fn(),
            } as unknown as RouteComponentProps['history'],
        } as RouteComponentProps,
        isDevModeEnabled: false,
        multiAuthPolicyEnabled: false,
    };

    let originalMatchMedia: (query: string) => MediaQueryList;

    beforeAll(() => {
        originalMatchMedia = window.matchMedia;

        Object.defineProperty(window, 'matchMedia', {
            writable: true,
            value: jest.fn().mockImplementation((query) => ({
                matches: false,
                media: query,
                addEventListener: jest.fn(),
                removeEventListener: jest.fn(),
            })),
        });
    });

    afterEach(() => {
        jest.restoreAllMocks();

        // Reset the reloadPage mock after each test
        (BrowserUtils.reloadPage as jest.Mock).mockClear();
    });

    afterAll(() => {
        window.matchMedia = originalMatchMedia;
    });

    test.each([
        ['/login/second_step', 'Enter your authenticator code'],
        ['/login/emergency', 'Emergency access sign-in'],
        ['/login/emergency/setup', 'Set up emergency access'],
    ])('should show %s only with multi-provider authentication policies on', async (path, title) => {
        jest.spyOn(Client4, 'getPendingSignIn').mockResolvedValue({purpose: 'second_step', desktop: false, expires_at: 1});
        const props = {...baseProps, location: {pathname: path} as Props['location']};
        const testHistory = createMemoryHistory({initialEntries: [path]});

        const {unmount} = renderWithContext(
            <Root
                {...props}
                multiAuthPolicyEnabled={true}
            />,
            {},
            {history: testHistory},
        );
        expect(await screen.findByRole('heading', {name: title})).toBeInTheDocument();
        unmount();

        renderWithContext(<Root {...props}/>, {}, {history: testHistory});
        await waitFor(() => expect(props.actions.loadConfigAndMe).toHaveBeenCalled());
        expect(screen.queryByRole('heading', {name: title})).not.toBeInTheDocument();
    });

    test('should load config and license on mount and redirect to sign-up page', async () => {
        const props = {
            ...baseProps,
            noAccounts: true,
        };

        renderWithContext(<Root {...props}/>);

        await waitFor(() => {
            expect(props.history.push).toHaveBeenCalledWith('/signup_user_complete');
        });
    });

    test('should load user, config, and license on mount and redirect to defaultTeam on success', async () => {
        document.cookie = 'MMUSERID=userid';
        localStorage.setItem('was_logged_in', 'true');

        const props = {
            ...baseProps,
            actions: {
                ...baseProps.actions,
                loadConfigAndMe: jest.fn().mockImplementation(() => {
                    return Promise.resolve({
                        isLoaded: true,
                        isMeRequested: true,
                    });
                }),
            },
        };

        renderWithContext(<Root {...props}/>);

        await waitFor(() => {
            expect(props.actions.loadConfigAndMe).toHaveBeenCalledTimes(1);
            expect(GlobalActions.redirectUserToDefaultTeam).toHaveBeenCalledTimes(1);
        });
    });

    test('should load user, config, and license on mount and should not redirect to defaultTeam id pathname is not root', async () => {
        document.cookie = 'MMUSERID=userid';
        localStorage.setItem('was_logged_in', 'true');

        const props = {
            ...baseProps,
            location: {
                pathname: '/admin_console',
            } as RouteComponentProps['location'],
            actions: {
                ...baseProps.actions,
                loadConfigAndMe: jest.fn().mockImplementation(() => {
                    return Promise.resolve({
                        isLoaded: true,
                        isMeRequested: true,
                    });
                }),
            },
        };

        renderWithContext(<Root {...props}/>);

        await waitFor(() => {
            expect(props.actions.loadConfigAndMe).toHaveBeenCalledTimes(1);
            expect(GlobalActions.redirectUserToDefaultTeam).not.toHaveBeenCalled();
        });
    });

    test('should call history on props change', async () => {
        const props = {
            ...baseProps,
            noAccounts: false,
            history: {
                push: jest.fn(),
            } as unknown as RouteComponentProps['history'],
        };

        const {rerender} = renderWithContext(<Root {...props}/>);

        expect(props.history.push).not.toHaveBeenCalled();

        const props2 = {
            ...props,
            noAccounts: true,
        };

        rerender(<Root {...props2}/>);

        await waitFor(() => {
            expect(props.history.push).toHaveBeenLastCalledWith('/signup_user_complete');
        });
    });

    test('should reload on focus after getting signal login event from another tab', async () => {
        renderWithContext(<Root {...baseProps}/>);

        const loginSignal = new StorageEvent('storage', {
            key: StoragePrefixes.LOGIN,
            newValue: String(Math.random()),
            storageArea: localStorage,
        });

        window.dispatchEvent(loginSignal);
        window.dispatchEvent(new Event('focus'));

        await waitFor(() => {
            expect(BrowserUtils.reloadPage).toHaveBeenCalledTimes(1);
        });
    });

    test('should open the Security tab for an action on a logged-in route outside the team routes', async () => {
        const history = createMemoryHistory({initialEntries: ['/plug/custom_route?action=open_security_settings']});
        const props = {...baseProps, isLoggedIn: true, plugins: [{id: 'p1', route: 'custom_route'} as Props['plugins'][number]]};
        const {store: rootStore} = renderWithContext(<Root {...props}/>, {}, {history});

        await waitFor(() => {
            expect(rootStore.getState().views.modals.modalState.user_settings?.open).toBe(true);
        });
        expect(rootStore.getState().views.modals.modalState.user_settings.dialogProps).toMatchObject({activeTab: 'security'});
    });

    test('should leave a URL action alone when nobody is logged in', async () => {
        const history = createMemoryHistory({initialEntries: ['/plug/custom_route?action=open_security_settings']});
        const props = {...baseProps, plugins: [{id: 'p1', route: 'custom_route'} as Props['plugins'][number]]};
        const {store: rootStore} = renderWithContext(<Root {...props}/>, {}, {history});

        await waitFor(() => expect(props.actions.loadConfigAndMe).toHaveBeenCalled());
        await act(async () => {
            await new Promise((r) => setTimeout(r, 50));
        });

        expect(rootStore.getState().views.modals.modalState.user_settings?.open).toBeFalsy();
        expect(history.location.search).toBe('?action=open_security_settings');
    });

    describe('showLandingPageIfNecessary', () => {
        const landingProps = {
            ...baseProps,
            iosDownloadLink: 'http://iosapp.com',
            androidDownloadLink: 'http://androidapp.com',
            appDownloadLink: 'http://desktopapp.com',
            ...{
                location: {
                    pathname: '/',
                    search: '',
                },
            } as RouteComponentProps,
        };

        test('should show for normal cases', async () => {
            renderWithContext(<Root {...landingProps}/>);

            await waitFor(() => {
                expect(landingProps.history.push).toHaveBeenCalledWith('/landing#/');
            });
        });

        test('should not show for Desktop App login flow', async () => {
            const props = {
                ...landingProps,
                ...{
                    location: {
                        pathname: '/login/desktop',
                    },
                } as RouteComponentProps,
            };

            renderWithContext(<Root {...props}/>);

            await waitFor(() => {
                expect(props.history.push).not.toHaveBeenCalled();
            });
        });

        test('should not show for the passkey enrollment page', async () => {
            // An earlier test sets the seen flag, which would end the check before it reaches the path.
            localStorage.removeItem(StoragePrefixes.LANDING_PAGE_SEEN);

            const props = {
                ...landingProps,
                ...{
                    location: {
                        pathname: '/login/passkey/enroll',
                    },
                } as RouteComponentProps,
            };

            renderWithContext(<Root {...props}/>);

            // The landing page check runs right after this call, so waiting on it makes the assertion below meaningful.
            await waitFor(() => {
                expect(props.actions.loadRecentlyUsedCustomEmojis).toHaveBeenCalled();
            });
            expect(props.history.push).not.toHaveBeenCalled();
        });

        test('should not show when disabled', async () => {
            const props = {
                ...landingProps,
                enableDesktopLandingPage: false,
            };

            renderWithContext(<Root {...props}/>);

            await waitFor(() => {
                expect(props.history.push).not.toHaveBeenCalled();
            });
        });
    });
});

describe('doesRouteBelongToTeamControllerRoutes', () => {
    test('should return true for some of team_controller routes', () => {
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/messages/abc')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/messages')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/channels/cde')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/channels')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/threads/efg')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/threads')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/boards')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/drafts')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/integrations/klm')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/emoji/nop')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/integrations')).toBe(true);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_1/emoji')).toBe(true);
    });

    test('should return false for other of team_controller routes', () => {
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_2')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_2/pl/permalink123')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/team_name_example_2/needs_team_component_plugin')).toBe(false);
    });

    test('should return false for other routes of root', () => {
        expect(doesRouteBelongToTeamControllerRoutes('/plug/custom_route_component')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/main_component_product_1')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/product_1/public')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/_redirect/pl/message_1')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/preparing-workspace')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/mfa')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/create_team')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/oauth/authorize')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/select_team')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/landing')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/terms_of_service')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/claim')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/do_verify_email')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/should_verify_email')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/signup_user_complete')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/reset_password_complete')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/reset_password')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/access_problem')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/login')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/error')).toBe(false);
    });

    test('should return false for admin_console routes', () => {
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/about')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/reporting')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/user_management')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/environment')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/site_config')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/plugins/')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/integrations/')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/integrations/bot_accounts')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/compliance')).toBe(false);
        expect(doesRouteBelongToTeamControllerRoutes('/admin_console/experimental')).toBe(false);
    });
});
