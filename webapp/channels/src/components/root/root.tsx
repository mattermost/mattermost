// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {Route, Switch, Redirect} from 'react-router-dom';
import type {RouteComponentProps} from 'react-router-dom';

import {isAndroid, isChromebook, isDesktopApp, isIos} from '@mattermost/shared/utils/user_agent';

import {setSystemEmojis} from 'mattermost-redux/actions/emojis';
import {setUrl} from 'mattermost-redux/actions/general';
import {Client4} from 'mattermost-redux/client';

import {temporarilySetPageLoadContext} from 'actions/telemetry_actions';
import BrowserStore from 'stores/browser_store';

import {makeAsyncComponent, makeAsyncPluggableComponent} from 'components/async_load';
import ChunkLoadErrorBoundary from 'components/chunk_load_error_boundary';
import ChunkLoadErrorScreen from 'components/chunk_load_error_boundary/chunk_load_error_screen';
import GlobalClassificationBanner from 'components/global_classification_banner';
import GlobalHeader from 'components/global_header';
import {HFRoute} from 'components/header_footer_route/header_footer_route';
import {HFTRoute, LoggedInHFTRoute} from 'components/header_footer_template_route';
import InitialLoadingScreen from 'components/initial_loading_screen';
import LoggedIn from 'components/logged_in';
import LoggedInRoute from 'components/logged_in_route';
import {LAUNCHING_WORKSPACE_FULLSCREEN_Z_INDEX} from 'components/preparing_workspace/launching_workspace';
import {Animations} from 'components/preparing_workspace/steps';
import ProductPluggable from 'components/product_pluggable';
import Readout from 'components/readout/readout';
import {WithUserTheme} from 'components/theme_provider';

import {initializePlugins} from 'plugins';
import 'utils/a11y_controller_instance';
import {expirationScheduler} from 'utils/burn_on_read_expiration_scheduler';
import {PageLoadContext, SCHEDULED_POST_URL_SUFFIX} from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {EmojiIndicesByAlias} from 'utils/emoji';
import {TEAM_NAME_PATH_PATTERN} from 'utils/path';
import {isTeamScopedProduct} from 'utils/products';
import {getSiteURL} from 'utils/url';
import {isTextDroppableEvent} from 'utils/utils';

import LuxonController from './luxon_controller';
import PerformanceReporterController from './performance_reporter_controller';
import RootProvider from './root_provider';
import RootRedirect from './root_redirect';

import type {PropsFromRedux} from './index';

import 'plugins/export';

const MobileViewWatcher = makeAsyncComponent('MobileViewWatcher', () => import('components/mobile_view_watcher'));
const WindowSizeObserver = makeAsyncComponent('WindowSizeObserver', () => import('components/window_size_observer/WindowSizeObserver'));
const ErrorPage = makeAsyncComponent('ErrorPage', () => import('components/error_page'));
const SecondStep = makeAsyncComponent('SecondStep', () => import('components/login/second_step'));
const EmergencySetup = makeAsyncComponent('EmergencySetup', () => import('components/login/emergency_setup'));
const EmergencySignIn = makeAsyncComponent('EmergencySignIn', () => import('components/login/emergency_sign_in'));
const Login = makeAsyncComponent('LoginController', () => import('components/login/login'));
const PasskeyEnrollmentPage = makeAsyncComponent('PasskeyEnrollmentPage', () => import('components/passkey_enrollment/passkey_enrollment_page'));
const PasswordResetSendLink = makeAsyncComponent('PasswordResedSendLink', () => import('components/password_reset_send_link'));
const PasswordResetForm = makeAsyncComponent('PasswordResetForm', () => import('components/password_reset_form'));
const Signup = makeAsyncComponent('SignupController', () => import('components/signup/signup'));
const ShouldVerifyEmail = makeAsyncComponent('ShouldVerifyEmail', () => import('components/should_verify_email/should_verify_email'));
const DoVerifyEmail = makeAsyncComponent('DoVerifyEmail', () => import('components/do_verify_email/do_verify_email'));
const ClaimController = makeAsyncComponent('ClaimController', () => import('components/claim'));
const TermsOfService = makeAsyncComponent('TermsOfService', () => import('components/terms_of_service'));
const LinkingLandingPage = makeAsyncComponent('LinkingLandingPage', () => import('components/linking_landing_page'));
const AdminConsole = makeAsyncComponent('AdminConsole', () => import('components/admin_console'));
const SelectTeam = makeAsyncComponent('SelectTeam', () => import('components/select_team'));
const Authorize = makeAsyncComponent('Authorize', () => import('components/authorize'));
const CreateTeam = makeAsyncComponent('CreateTeam', () => import('components/create_team'));
const Mfa = makeAsyncComponent('Mfa', () => import('components/mfa/mfa_controller'));
const PreparingWorkspace = makeAsyncComponent('PreparingWorkspace', () => import('components/preparing_workspace'));
const LaunchingWorkspace = makeAsyncComponent('LaunchingWorkspace', () => import('components/preparing_workspace/launching_workspace'));
const TeamController = makeAsyncComponent('TeamController', () => import('components/team_controller'));
const AnnouncementBarController = makeAsyncComponent('AnnouncementBarController', () => import('components/announcement_bar'));
const SystemNotice = makeAsyncComponent('SystemNotice', () => import('components/system_notice'));
const TeamSidebar = makeAsyncComponent('TeamSidebar', () => import('components/team_sidebar'));
const ProductRail = makeAsyncComponent('ProductRail', () => import('components/product_rail/product_rail'));
const SidebarRight = makeAsyncComponent('SidebarRight', () => import('components/sidebar_right'));
const ModalController = makeAsyncComponent('ModalController', () => import('components/modal_controller'));
const QueryParamActionController = makeAsyncComponent('QueryParamActionController', () => import('components/query_param_actions/query_param_action_controller'));
const AppBar = makeAsyncComponent('AppBar', () => import('components/app_bar/app_bar'));
const ComponentLibrary = makeAsyncComponent('ComponentLibrary', () => import('components/component_library'));
const PopoutController = makeAsyncComponent('PopoutController', () => import('components/popout_controller'));
const Help = makeAsyncComponent('Help', () => import('components/help'));

const Pluggable = makeAsyncPluggableComponent();

export type Props = PropsFromRedux & RouteComponentProps;

interface State {
    shouldMountAppRoutes?: boolean;
}

export default class Root extends React.PureComponent<Props, State> {
    // The constructor adds a bunch of event listeners,
    // so we do need this.
    constructor(props: Props) {
        super(props);

        setUrl(getSiteURL());

        // Disable auth header to enable CSRF check
        Client4.setAuthHeader = false;

        setSystemEmojis(new Set(EmojiIndicesByAlias.keys()));

        this.state = {
            shouldMountAppRoutes: false,
        };
    }

    onConfigLoaded = () => {
        Promise.all([
            this.props.actions.initializeProducts(),
            initializePlugins(),
        ]).then(() => {
            this.setState({shouldMountAppRoutes: true});
        });

        this.props.actions.migrateRecentEmojis();
        this.props.actions.loadRecentlyUsedCustomEmojis();
        this.showLandingPageIfNecessary();
    };

    private showLandingPageIfNecessary = () => {
        // Only show Landing Page if enabled
        if (!this.props.enableDesktopLandingPage) {
            return;
        }

        // We have nothing to redirect to if we're already on Desktop App
        // Chromebook has no Desktop App to switch to
        if (isDesktopApp() || isChromebook()) {
            return;
        }

        // Nothing to link to if we've removed the Android App download link
        if (isAndroid() && !this.props.androidDownloadLink) {
            return;
        }

        // Nothing to link to if we've removed the iOS App download link
        if (isIos() && !this.props.iosDownloadLink) {
            return;
        }

        // Nothing to link to if we've removed the Desktop App download link
        if (!this.props.appDownloadLink) {
            return;
        }

        // Only show the landing page once
        if (BrowserStore.hasSeenLandingPage()) {
            return;
        }

        // We don't want to show when resetting the password
        if (this.props.location.pathname === '/reset_password_complete') {
            return;
        }

        // We don't want to show when we're doing Desktop App external login
        if (this.props.location.pathname === '/login/desktop') {
            return;
        }

        // These pages finish a sign-in in this browser
        if (this.props.location.pathname === '/login/second_step' || this.props.location.pathname.startsWith('/login/emergency')) {
            return;
        }

        // LoggedIn sends a user here straight after login; the landing page must not take them away from it
        if (this.props.location.pathname === '/login/passkey/enroll') {
            return;
        }

        // Stop this infinitely redirecting
        if (this.props.location.pathname.includes('/landing')) {
            return;
        }

        // Disabled to avoid breaking the CWS flow
        if (this.props.isCloud) {
            return;
        }

        // Disable for Rainforest tests
        if (window.location.hostname?.endsWith('.test.mattermost.com')) {
            return;
        }

        this.props.history.push('/landing#' + this.props.location.pathname + this.props.location.search);
        BrowserStore.setLandingPageSeen(true);
    };

    componentDidUpdate(prevProps: Props, prevState: State) {
        if (this.props.location.pathname === '/') {
            if (this.props.noAccounts) {
                prevProps.history.push('/signup_user_complete');
            } else if (this.props.showTermsOfService) {
                prevProps.history.push('/terms_of_service');
            }
        }

        if (
            this.props.shouldShowAppBar !== prevProps.shouldShowAppBar ||
            this.props.rhsIsOpen !== prevProps.rhsIsOpen ||
            this.props.rhsIsExpanded !== prevProps.rhsIsExpanded
        ) {
            this.setRootMeta();
        }

        if (prevState.shouldMountAppRoutes === false && this.state.shouldMountAppRoutes === true) {
            if (!doesRouteBelongToTeamControllerRoutes(this.props.location.pathname)) {
                DesktopApp.reactAppInitialized();
                InitialLoadingScreen.stop('root');
            }
        }
    }

    captureUTMParams() {
        const qs = new URLSearchParams(window.location.search);

        // list of key that we want to track
        const keys = ['utm_source', 'utm_medium', 'utm_campaign'];

        const campaign = keys.reduce((acc, key) => {
            if (qs.has(key)) {
                const value = qs.get(key);
                if (value) {
                    acc[key] = value;
                }
                qs.delete(key);
            }
            return acc;
        }, {} as Record<string, string>);

        if (Object.keys(campaign).length > 0) {
            this.props.history.replace({search: qs.toString()});
            return campaign;
        }
        return null;
    }

    initiateMeRequests = async () => {
        const {isLoaded, isMeRequested} = await this.props.actions.loadConfigAndMe();

        if (isLoaded) {
            const isUserAtRootRoute = this.props.location.pathname === '/';

            if (isUserAtRootRoute) {
                if (isMeRequested) {
                    this.props.actions.redirectToOnboardingOrDefaultTeam(this.props.history, new URLSearchParams(this.props.location.search));
                } else if (this.props.noAccounts) {
                    this.props.history.push('/signup_user_complete');
                }
            }

            this.onConfigLoaded();
        }
    };

    handleDropEvent = (e: DragEvent) => {
        if (e.dataTransfer && e.dataTransfer.items.length > 0 && e.dataTransfer.items[0].kind === 'file') {
            e.preventDefault();
            e.stopPropagation();
        }
    };

    handleDragOverEvent = (e: DragEvent) => {
        if (!isTextDroppableEvent(e) && !document.body.classList.contains('focalboard-body')) {
            e.preventDefault();
            e.stopPropagation();
        }
    };

    componentDidMount() {
        temporarilySetPageLoadContext(PageLoadContext.PAGE_LOAD);

        this.initiateMeRequests();

        // Initialize burn-on-read expiration scheduler
        expirationScheduler.initialize(this.props.dispatch);

        // Force logout of all tabs if one tab is logged out
        window.addEventListener('storage', this.handleLogoutLoginSignal);

        // Prevent drag and drop files from navigating away from the app
        document.addEventListener('drop', this.handleDropEvent);

        document.addEventListener('dragover', this.handleDragOverEvent);
    }

    componentWillUnmount() {
        // Cleanup burn-on-read expiration scheduler
        expirationScheduler.cleanup();

        window.removeEventListener('storage', this.handleLogoutLoginSignal);
        document.removeEventListener('drop', this.handleDropEvent);
        document.removeEventListener('dragover', this.handleDragOverEvent);
    }

    handleLogoutLoginSignal = (e: StorageEvent) => {
        this.props.actions.handleLoginLogoutSignal(e);
    };

    setRootMeta = () => {
        const root = document.getElementById('root')!;

        for (const [className, enabled] of Object.entries({
            'app-bar-enabled': this.props.shouldShowAppBar,
            'rhs-open': this.props.rhsIsOpen,
            'rhs-open-expanded': this.props.rhsIsExpanded,
        })) {
            root.classList.toggle(className, enabled);
        }
    };

    render() {
        if (!this.state.shouldMountAppRoutes) {
            return <div/>;
        }

        return (
            <RootProvider>
                <ChunkLoadErrorBoundary fallback={<ChunkLoadErrorScreen/>}>
                    <MobileViewWatcher/>
                    <LuxonController/>
                    <PerformanceReporterController/>
                    <Switch>
                        <Route
                            path={'/error'}
                            component={ErrorPage}
                        />
                        <HFRoute
                            path={'/login/passkey/enroll'}
                            component={PasskeyEnrollmentPage}
                        />
                        {this.props.multiAuthPolicyEnabled && (
                            <HFRoute
                                path={'/login/second_step'}
                                component={SecondStep}
                            />
                        )}
                        {this.props.multiAuthPolicyEnabled && (
                            <HFRoute
                                path={'/login/emergency/setup'}
                                component={EmergencySetup}
                            />
                        )}
                        {this.props.multiAuthPolicyEnabled && (
                            <HFRoute
                                path={'/login/emergency'}
                                component={EmergencySignIn}
                            />
                        )}
                        <HFRoute
                            path={'/login'}
                            component={Login}
                        />
                        <HFTRoute
                            path={'/reset_password'}
                            component={PasswordResetSendLink}
                        />
                        <HFTRoute
                            path={'/reset_password_complete'}
                            component={PasswordResetForm}
                        />
                        <HFRoute
                            path={'/signup_user_complete'}
                            component={Signup}
                        />
                        <HFRoute
                            path={'/should_verify_email'}
                            component={ShouldVerifyEmail}
                        />
                        <HFRoute
                            path={'/do_verify_email'}
                            component={DoVerifyEmail}
                        />
                        <HFTRoute
                            path={'/claim'}
                            component={ClaimController}
                        />
                        <LoggedInRoute
                            path={'/terms_of_service'}
                            component={TermsOfService}
                        />
                        <Route
                            path={'/help/:page?'}
                            component={Help}
                        />
                        <Route
                            path={'/landing'}
                            component={LinkingLandingPage}
                        />
                        {this.props.isDevModeEnabled && (
                            <Route
                                path={'/component_library'}
                                component={ComponentLibrary}
                            />
                        )}
                        <Route
                            path={'/admin_console'}
                        >
                            <Switch>
                                <LoggedInRoute
                                    path={'/admin_console'}
                                    component={AdminConsole}
                                />
                                <RootRedirect/>
                            </Switch>
                        </Route>
                        <LoggedInHFTRoute
                            path={'/select_team'}
                            component={SelectTeam}
                        />
                        <LoggedInHFTRoute
                            path={'/oauth/authorize'}
                            component={Authorize}
                        />
                        <LoggedInHFTRoute
                            path={'/create_team'}
                            component={CreateTeam}
                        />
                        <LoggedInRoute
                            path={'/mfa'}
                            component={Mfa}
                        />
                        <LoggedInRoute
                            path={'/preparing-workspace'}
                            component={PreparingWorkspace}
                        />
                        <Redirect
                            from={'/_redirect/integrations/:subpath*'}
                            to={`/${this.props.permalinkRedirectTeamName}/integrations/:subpath*`}
                        />
                        <Redirect
                            from={'/_redirect/pl/:postid'}
                            to={`/${this.props.permalinkRedirectTeamName}/pl/:postid`}
                        />
                        <Route
                            path={'/_popout'}
                            component={PopoutController}
                        />
                        <WithUserTheme>
                            {(this.props.showLaunchingWorkspace && !this.props.location.pathname.includes('/preparing-workspace') &&
                                <LaunchingWorkspace
                                    fullscreen={true}
                                    zIndex={LAUNCHING_WORKSPACE_FULLSCREEN_Z_INDEX}
                                    show={true}
                                    transitionDirection={Animations.Reasons.EnterFromBefore}
                                />
                            )}

                            <WindowSizeObserver/>
                            <ModalController/>
                            {/* Logged out, LoggedIn builds redirect_to from this URL, so the action must survive until after sign-in */}
                            {this.props.isLoggedIn && <QueryParamActionController/>}
                            <GlobalClassificationBanner position='top'/>
                            <AnnouncementBarController/>
                            <SystemNotice/>
                            <GlobalHeader/>
                            <TeamSidebar/>
                            <ProductRail/>
                            <div className='main-wrapper'>
                                <Switch>
                                    {this.props.products?.filter((product) => Boolean(product.publicComponent)).map((product) => (
                                        <Route
                                            key={`${product.id}-public`}
                                            path={`${product.baseURL}/public`}
                                            render={(props) => {
                                                return (
                                                    <Pluggable
                                                        pluggableName={'Product'}
                                                        subComponentName={'publicComponent'}
                                                        pluggableId={product.id}
                                                        css={{gridArea: 'center'}}
                                                        {...props}
                                                    />
                                                );
                                            }}
                                        />
                                    ))}
                                    {this.props.products?.filter((product) => !isTeamScopedProduct(product)).map((product) => (
                                        <Route
                                            key={product.id}
                                            path={product.baseURL}
                                            render={(props) => (
                                                <LoggedIn {...props}>
                                                    <ProductPluggable product={product}/>
                                                </LoggedIn>
                                            )}
                                        />
                                    ))}
                                    {this.props.plugins?.map((plugin) => (
                                        <Route
                                            key={plugin.id}
                                            path={'/plug/' + plugin.route}
                                            render={() => (
                                                <Pluggable
                                                    pluggableName={'CustomRouteComponent'}
                                                    pluggableId={plugin.id}
                                                    css={{gridArea: 'center'}}
                                                />
                                            )}
                                        />
                                    ))}
                                    <LoggedInRoute
                                        path={`/:team(${TEAM_NAME_PATH_PATTERN})`}
                                        component={TeamController}
                                    />
                                    <RootRedirect/>
                                </Switch>
                                <SidebarRight/>
                            </div>
                            <GlobalClassificationBanner position='bottom'/>
                            <Pluggable pluggableName='Global'/>
                            <AppBar/>
                            <Readout/>
                        </WithUserTheme>
                    </Switch>
                </ChunkLoadErrorBoundary>
            </RootProvider>
        );
    }
}

export function doesRouteBelongToTeamControllerRoutes(pathname: RouteComponentProps['location']['pathname']): boolean {
    // Note: we have specifically added admin_console to the negative lookahead as admin_console can have integrations as subpaths (admin_console/integrations/bot_accounts)
    // and we don't want to treat those as team controller routes.
    const TEAM_CONTROLLER_PATH_PATTERN = new RegExp(`^/(?!admin_console)([a-z0-9\\-_]+)/(channels|messages|threads|boards|recaps|drafts|integrations|emoji|${SCHEDULED_POST_URL_SUFFIX})(/.*)?$`);

    return TEAM_CONTROLLER_PATH_PATTERN.test(pathname);
}
