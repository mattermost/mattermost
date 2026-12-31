// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import throttle from 'lodash/throttle';
import React, {useState, useEffect, useRef, useCallback, useMemo} from 'react';
import type {FormEvent} from 'react';
import {useIntl} from 'react-intl';
import {useSelector, useDispatch} from 'react-redux';
import {Link, useLocation, useHistory, Route} from 'react-router-dom';

import {KeyVariantIcon} from '@mattermost/compass-icons/components';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';
import type {PasskeyLoginOptions} from '@mattermost/types/passkeys';
import type {Team} from '@mattermost/types/teams';

import {loadMe} from 'mattermost-redux/actions/users';
import {Client4} from 'mattermost-redux/client';
import {RequestStatus} from 'mattermost-redux/constants';
import {getConfig, getLicense} from 'mattermost-redux/selectors/entities/general';
import {getIsOnboardingFlowEnabled} from 'mattermost-redux/selectors/entities/preferences';
import {getTeamByName, getMyTeamMember} from 'mattermost-redux/selectors/entities/teams';
import {getCurrentUser} from 'mattermost-redux/selectors/entities/users';

import {redirectUserToDefaultTeam} from 'actions/global_actions';
import {addUserToTeamFromInvite} from 'actions/team_actions';
import {login, loginWithPasskey, getUserLoginType} from 'actions/views/login';
import LocalStorageStore from 'stores/local_storage_store';

import AlertBanner from 'components/alert_banner';
import type {ModeType, AlertBannerProps} from 'components/alert_banner';
import type {SubmitOptions} from 'components/claim/components/email_to_ldap';
import DesktopAuthToken from 'components/desktop_auth_token';
import ExternalLink from 'components/external_link';
import ExternalLoginButton from 'components/external_login_button/external_login_button';
import type {ExternalLoginButtonType} from 'components/external_login_button/external_login_button';
import AlternateLinkLayout from 'components/header_footer_route/content_layouts/alternate_link';
import ColumnLayout from 'components/header_footer_route/content_layouts/column';
import type {CustomizeHeaderType} from 'components/header_footer_route/header_footer_route';
import LoadingScreen from 'components/loading_screen';
import Markdown from 'components/markdown';
import SaveButton from 'components/save_button';
import EntraIdIcon from 'components/widgets/icons/entra_id_icon';
import LockIcon from 'components/widgets/icons/lock_icon';
import LoginGitlabIcon from 'components/widgets/icons/login_gitlab_icon';
import LoginGoogleIcon from 'components/widgets/icons/login_google_icon';
import LoginOpenIDIcon from 'components/widgets/icons/login_openid_icon';
import Input, {SIZE} from 'components/widgets/inputs/input/input';
import PasswordInput from 'components/widgets/inputs/password_input/password_input';

import Constants from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {isEmbedded} from 'utils/embed';
import {DesktopNotificationSounds} from 'utils/notification_sounds';
import {showNotification} from 'utils/notifications';
import {assertionToJSON, canRunPasskeyCeremony, requestOptionsFromJSON} from 'utils/passkeys';
import {setCSRFFromCookie} from 'utils/utils';

import type {GlobalState} from 'types/store';

import GuestMagicLinkCard from './guest_magic_link_card';
import LoginMfa from './login_mfa';

import './login.scss';

const MOBILE_SCREEN_WIDTH = 1200;

type LoginProps = {
    onCustomizeHeader?: CustomizeHeaderType;
};

const Login = ({onCustomizeHeader}: LoginProps) => {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();
    const history = useHistory();
    const {pathname, search, hash} = useLocation();

    const searchParam = useMemo(() => new URLSearchParams(search), [search]);
    const extraParam = searchParam.get('extra');
    const emailParam = searchParam.get('email');
    const redirectTo = searchParam.get('redirect_to');

    const {
        EnableLdap,
        EnableSaml,
        EnableGuestAccounts,
        EnableGuestMagicLink,
        EnableSignInWithEmail,
        EnableSignInWithUsername,
        EnableSignUpWithEmail,
        EnableSignUpWithGitLab,
        EnableSignUpWithOffice365,
        EnableSignUpWithGoogle,
        EnableSignUpWithOpenId,
        EnableOpenServer,
        EnableUserCreation,
        LdapLoginFieldName,
        GitLabButtonText,
        GitLabButtonColor,
        OpenIdButtonText,
        OpenIdButtonColor,
        SamlLoginButtonText,
        EnableCustomBrand,
        CustomBrandText,
        CustomDescriptionText,
        SiteName,
        ExperimentalPrimaryTeam,
        ForgotPasswordLink,
        PasswordEnableForgotLink,
        PasskeyLoginEnabled,
    } = useSelector(getConfig);
    const {IsLicensed, GuestAccounts} = useSelector(getLicense);
    const initializing = useSelector((state: GlobalState) => state.requests.users.logout.status === RequestStatus.SUCCESS || !state.storage.initialized);
    const currentUser = useSelector(getCurrentUser);
    const experimentalPrimaryTeam = useSelector((state: GlobalState) => (ExperimentalPrimaryTeam ? getTeamByName(state, ExperimentalPrimaryTeam) : undefined));
    const experimentalPrimaryTeamMember = useSelector((state: GlobalState) => (experimentalPrimaryTeam ? getMyTeamMember(state, experimentalPrimaryTeam.id) : undefined));
    const onboardingFlowEnabled = useSelector(getIsOnboardingFlowEnabled);

    const loginIdInput = useRef<HTMLInputElement>(null);
    const passwordInput = useRef<HTMLInputElement>(null);
    const closeSessionExpiredNotification = useRef<() => void>(undefined);
    const autofillAbort = useRef<AbortController>(undefined);

    const [loginId, setLoginId] = useState(extraParam === Constants.SIGNIN_VERIFIED && emailParam ? emailParam : '');
    const [password, setPassword] = useState('');
    const [showMfa, setShowMfa] = useState(false);
    const [isWaiting, setIsWaiting] = useState(false);

    // Bumped to arm passkey autofill afresh once the previous ceremony is spent.
    const [autofillRound, setAutofillRound] = useState(0);
    const [sessionExpired, setSessionExpired] = useState(false);
    const [brandImageError, setBrandImageError] = useState(false);
    const [alertBanner, setAlertBanner] = useState<AlertBannerProps | null>(null);
    const [hasError, setHasError] = useState(false);
    const [isMobileView, setIsMobileView] = useState(false);
    const [magicLinkSuccessful, setMagicLinkSuccessful] = useState(false);
    const [requiresPassword, setRequiresPassword] = useState(false);

    const enableCustomBrand = EnableCustomBrand === 'true';

    // The server only answers the login type pre-check while guest accounts are licensed and enabled
    const enableGuestMagicLink = GuestAccounts === 'true' && EnableGuestAccounts === 'true' && EnableGuestMagicLink === 'true';
    const enableLdap = EnableLdap === 'true';
    const enableOpenServer = EnableOpenServer === 'true';
    const enableUserCreation = EnableUserCreation === 'true';
    const enableSaml = EnableSaml === 'true';
    const enableSignInWithEmail = EnableSignInWithEmail === 'true';
    const enableSignInWithUsername = EnableSignInWithUsername === 'true';
    const enableSignUpWithEmail = enableUserCreation && EnableSignUpWithEmail === 'true';
    const enableSignUpWithGitLab = EnableSignUpWithGitLab === 'true';
    const enableSignUpWithGoogle = EnableSignUpWithGoogle === 'true';
    const enableSignUpWithOffice365 = EnableSignUpWithOffice365 === 'true';
    const enableSignUpWithOpenId = EnableSignUpWithOpenId === 'true';
    const isLicensed = IsLicensed === 'true';
    const ldapEnabled = isLicensed && enableLdap;
    const enableSignUpWithSaml = isLicensed && enableSaml;
    const siteName = SiteName ?? '';

    const enableBaseLogin = enableSignInWithEmail || enableSignInWithUsername || ldapEnabled;
    const enableExternalSignup = enableSignUpWithGitLab || enableSignUpWithOffice365 || enableSignUpWithGoogle || enableSignUpWithOpenId || enableSignUpWithSaml;

    const showPasskey = PasskeyLoginEnabled === 'true' && canRunPasskeyCeremony();
    const hasExternalOptions = enableExternalSignup || showPasskey;
    const showSignup = enableOpenServer && (enableExternalSignup || enableSignUpWithEmail || enableLdap);
    const onlyLdapEnabled = enableLdap && !(enableSaml || enableSignInWithEmail || enableSignInWithUsername || enableSignUpWithEmail || enableSignUpWithGitLab || enableSignUpWithGoogle || enableSignUpWithOffice365 || enableSignUpWithOpenId);

    const [desktopLoginLink, setDesktopLoginLink] = useState('');

    const getExternalLoginOptions = () => {
        const externalLoginOptions: ExternalLoginButtonType[] = [];

        if (enableSignUpWithGitLab) {
            const url = `${Client4.getOAuthRoute()}/gitlab/login${search}`;
            externalLoginOptions.push({
                id: 'gitlab',
                url,
                icon: <LoginGitlabIcon/>,
                label: GitLabButtonText || formatMessage({id: 'login.gitlab', defaultMessage: 'GitLab'}),
                style: {color: GitLabButtonColor, borderColor: GitLabButtonColor},
                onClick: handleExternalAuth(url, 'gitlab'),
            });
        }

        if (enableSignUpWithGoogle) {
            const url = `${Client4.getOAuthRoute()}/google/login${search}`;
            externalLoginOptions.push({
                id: 'google',
                url,
                icon: <LoginGoogleIcon/>,
                label: formatMessage({id: 'login.google', defaultMessage: 'Google'}),
                onClick: handleExternalAuth(url, 'google'),
            });
        }

        if (enableSignUpWithOffice365) {
            const url = `${Client4.getOAuthRoute()}/office365/login${search}`;
            externalLoginOptions.push({
                id: 'office365',
                url,
                icon: <EntraIdIcon/>,
                label: formatMessage({id: 'login.office365', defaultMessage: 'Entra ID'}),
                onClick: handleExternalAuth(url, 'office365'),
            });
        }

        if (enableSignUpWithOpenId) {
            const url = `${Client4.getOAuthRoute()}/openid/login${search}`;
            externalLoginOptions.push({
                id: 'openid',
                url,
                icon: <LoginOpenIDIcon/>,
                label: OpenIdButtonText || formatMessage({id: 'login.openid', defaultMessage: 'Open ID'}),
                style: {color: OpenIdButtonColor, borderColor: OpenIdButtonColor},
                onClick: handleExternalAuth(url, 'openid'),
            });
        }

        if (enableSignUpWithSaml) {
            const url = `${Client4.getUrl()}/login/sso/saml${search}`;
            externalLoginOptions.push({
                id: 'saml',
                url,
                icon: <LockIcon/>,
                label: SamlLoginButtonText || formatMessage({id: 'login.saml', defaultMessage: 'SAML'}),
                onClick: handleExternalAuth(url, 'saml'),
            });
        }

        if (showPasskey) {
            externalLoginOptions.push({
                id: 'passkey',
                url: '#',
                icon: <KeyVariantIcon size={18}/>,
                label: formatMessage({id: 'login.passkey', defaultMessage: 'Passkey', description: 'Label of the login page button that signs in with a passkey.'}),
                disabled: isWaiting,
                onClick: (event: React.MouseEvent) => {
                    event.preventDefault();
                    if (!isWaiting) {
                        signInWithPasskey();
                    }
                },
            });
        }

        return externalLoginOptions;
    };

    const handleExternalAuth = (href: string, provider: string) => {
        return (event: React.MouseEvent) => {
            // If the user is running the desktop app, we need to redirect them to the desktop login page
            if (isDesktopApp()) {
                event.preventDefault();

                setDesktopLoginLink(href);
                history.push(`/login/desktop${search}`);
            }

            // If the user is running the app in an embedded view, we need send the parent window a message
            // to continue the login process if the parent frame answers a message to confirm that is going to
            // take care for the authentication process.
            if (isEmbedded()) {
                event.preventDefault();

                // Create a promise that will resolve if the parent window responds
                const messagePromise = new Promise<boolean>((resolve) => {
                    // Set up a one-time event listener for the response
                    const messageHandler = (event: MessageEvent) => {
                        // Right now we are embedding from a plugin so let's just check the origin is the same as this server origin.
                        if (event.origin !== window.location.origin) {
                            return;
                        }

                        if (event.data && event.data.type === 'mattermost_external_auth_login' && event.data.ack === true) {
                            window.removeEventListener('message', messageHandler);
                            resolve(true);
                        }
                    };

                    window.addEventListener('message', messageHandler);

                    // Wait for at least one second for a response from the parent.
                    setTimeout(() => {
                        window.removeEventListener('message', messageHandler);
                        resolve(false);
                    }, 1000);
                });

                // Notify the parent
                window.parent.postMessage({
                    type: 'mattermost_external_auth_login',
                    provider,
                    href,
                }, window.location.origin);

                // Wait for response or timeout, following with the usual authentication flow
                messagePromise.then((received) => {
                    if (!received) {
                        // If the parent didn't respond, navigate to the href directly
                        history.push(href);
                    }
                });
            }
        };
    };

    const dismissAlert = () => {
        setAlertBanner(null);
        setHasError(false);
    };

    const onDismissSessionExpired = useCallback(() => {
        LocalStorageStore.setWasLoggedIn(false);
        setSessionExpired(false);
        DesktopApp.setSessionExpired(false);
        dismissAlert();
    }, []);

    const configureTitle = useCallback(() => {
        document.title = sessionExpired ? (
            formatMessage(
                {
                    id: 'login.session_expired.title',
                    defaultMessage: '* Session Expired - {siteName}',
                },
                {siteName},
            )
        ) : formatMessage(
            {
                id: 'login.pageTitle',
                defaultMessage: 'Log in - {siteName}',
            },
            {siteName},
        );
    }, [formatMessage, sessionExpired, siteName]);

    const showSessionExpiredNotificationIfNeeded = useCallback(() => {
        if (sessionExpired && !closeSessionExpiredNotification!.current) {
            if (isDesktopApp()) {
                DesktopApp.dispatchNotification(
                    formatMessage({
                        id: 'login.session_expired.notification.title',
                        defaultMessage: 'Session Expired',
                    }),
                    formatMessage({
                        id: 'login.session_expired.notification.body',
                        defaultMessage: 'Please sign in to continue receiving notifications.',
                    }),
                    '',
                    '',
                    false, // silent
                    DesktopNotificationSounds.BING,
                    `${Client4.getUrl()}/login`,
                );
            } else {
                dispatch(showNotification({
                    title: siteName,
                    body: formatMessage({
                        id: 'login.session_expired.notification',
                        defaultMessage: 'Session Expired: Please sign in to continue receiving notifications.',
                    }),
                    requireInteraction: true,
                    silent: false,
                    onClick: () => {
                        window.focus();
                        if (closeSessionExpiredNotification.current) {
                            closeSessionExpiredNotification.current();
                            closeSessionExpiredNotification.current = undefined;
                        }
                    },
                })).then(({callback: closeNotification}) => {
                    closeSessionExpiredNotification.current = closeNotification;
                }).catch(() => {
                    // Ignore the failure to display the notification.
                });
            }
        } else if (!sessionExpired && closeSessionExpiredNotification!.current) {
            closeSessionExpiredNotification.current();
            closeSessionExpiredNotification.current = undefined;
        }
    }, [dispatch, formatMessage, sessionExpired, siteName]);

    const getAlertData = useCallback(() => {
        let mode;
        let title;
        let onDismiss;

        if (sessionExpired) {
            mode = 'warning';
            title = formatMessage({
                id: 'login.session_expired',
                defaultMessage: 'Your session has expired. Please log in again.',
            });
            onDismiss = onDismissSessionExpired;
        } else {
            switch (extraParam) {
            case Constants.GET_TERMS_ERROR:
                mode = 'danger';
                title = formatMessage({
                    id: 'login.get_terms_error',
                    defaultMessage: 'Unable to load terms of use. If this issue persists, contact your System Administrator.',
                });
                break;

            case Constants.TERMS_REJECTED:
                mode = 'warning';
                title = formatMessage(
                    {
                        id: 'login.terms_rejected',
                        defaultMessage: 'You must agree to the terms of use before accessing {siteName}. Please contact your System Administrator for more details.',
                    },
                    {siteName},
                );
                break;

            case Constants.SIGNIN_CHANGE:
                mode = 'success';
                title = formatMessage({
                    id: 'login.changed',
                    defaultMessage: 'Sign-in method changed successfully',
                });
                break;

            case Constants.SIGNIN_VERIFIED:
                mode = 'success';
                title = formatMessage({
                    id: 'login.verified',
                    defaultMessage: 'Email Verified',
                });
                break;

            case Constants.PASSWORD_CHANGE:
                mode = 'success';
                title = formatMessage({
                    id: 'login.passwordChanged',
                    defaultMessage: 'Password updated successfully',
                });
                break;

            case Constants.CREATE_LDAP:
                mode = 'success';
                title = formatMessage({
                    id: 'login.ldapCreate',
                    defaultMessage: 'Enter your AD/LDAP username and password to create an account.',
                });
                break;

            case 'login_error': {
                mode = 'danger';
                const messageParam = searchParam.get('message');
                title = messageParam || formatMessage({
                    id: 'login.defaultError',
                    defaultMessage: 'We were unable to log you in. Please enter your details and try again.',
                });
                break;
            }

            default:
                break;
            }
        }

        return setAlertBanner(mode ? {mode: mode as ModeType, title, onDismiss} : null);
    }, [sessionExpired, formatMessage, onDismissSessionExpired, extraParam, siteName, searchParam]);

    const getAlternateLink = useCallback(() => {
        if (!showSignup) {
            return undefined;
        }

        const linkLabel = formatMessage({
            id: 'login.noAccount',
            defaultMessage: 'Don\'t have an account?',
        });
        return (
            <AlternateLinkLayout
                className='login-body-alternate-link'
                alternateLinkPath={'/signup_user_complete'}
                alternateLinkLabel={linkLabel}
            />
        );
    }, [formatMessage, showSignup]);

    const onWindowResize = throttle(() => {
        setIsMobileView(window.innerWidth < MOBILE_SCREEN_WIDTH);
    }, 100);

    const onWindowFocus = useCallback(() => {
        if (extraParam === Constants.SIGNIN_VERIFIED && emailParam) {
            passwordInput.current?.focus();
        }
    }, [emailParam, extraParam]);

    useEffect(() => {
        if (onCustomizeHeader) {
            onCustomizeHeader({
                onBackButtonClick: (showMfa || desktopLoginLink) ? handleHeaderBackButtonOnClick : undefined,
                alternateLink: isMobileView ? getAlternateLink() : undefined,
            });
        }
    }, [onCustomizeHeader, search, showMfa, desktopLoginLink, isMobileView, getAlternateLink]);

    useEffect(() => {
        // We don't want to redirect outside of this route if we're doing Desktop App auth
        if (searchParam.get('server_token')) {
            return;
        }

        if (currentUser) {
            if (redirectTo && redirectTo.match(/^\/([^/]|$)/)) {
                history.push(redirectTo);
                return;
            }
            redirectUserToDefaultTeam();
            return;
        }

        onWindowResize();
        onWindowFocus();

        window.addEventListener('resize', onWindowResize);
        window.addEventListener('focus', onWindowFocus);

        // Determine if the user was unexpectedly logged out.
        if (LocalStorageStore.getWasLoggedIn()) {
            if (extraParam === Constants.SIGNIN_CHANGE) {
                // Assume that if the user triggered a sign in change, it was intended to logout.
                // We can't preflight this, since in some flows it's the server that invalidates
                // our session after we use it to complete the sign in change.
                LocalStorageStore.setWasLoggedIn(false);
            } else {
                setSessionExpired(true);
                DesktopApp.setSessionExpired(true);

                // Although the authority remains the local sessionExpired bit on the state, set this
                // extra field in the querystring to signal the desktop app.
                // This is legacy support for older Desktop Apps and can be removed eventually
                const newSearchParam = new URLSearchParams(search);
                newSearchParam.set('extra', Constants.SESSION_EXPIRED);
                history.replace(`${pathname}?${newSearchParam}`);
            }
        }
    }, []);

    useEffect(() => {
        configureTitle();
        showSessionExpiredNotificationIfNeeded();
        getAlertData();
    }, [configureTitle, showSessionExpiredNotificationIfNeeded, getAlertData]);

    useEffect(() => {
        return () => {
            if (closeSessionExpiredNotification!.current) {
                closeSessionExpiredNotification.current();
                closeSessionExpiredNotification.current = undefined;
            }

            window.removeEventListener('resize', onWindowResize);
            window.removeEventListener('focus', onWindowFocus);

            DesktopApp.setSessionExpired(false);
        };
    }, []);

    useEffect(() => {
        if (hasError) {
            loginIdInput.current?.focus();
        }
    }, [hasError]);

    useEffect(() => {
        if (!showPasskey || !enableBaseLogin || initializing) {
            return undefined;
        }

        const controller = new AbortController();
        autofillAbort.current = controller;
        armPasskeyAutofill(controller.signal);
        return () => controller.abort();
    }, [showPasskey, enableBaseLogin, initializing, autofillRound]);

    if (initializing) {
        return (<LoadingScreen/>);
    }

    const getInputPlaceholder = () => {
        const loginPlaceholders = [];

        if (enableSignInWithEmail) {
            loginPlaceholders.push(formatMessage({id: 'login.email', defaultMessage: 'Email'}));
        }

        if (enableSignInWithUsername) {
            loginPlaceholders.push(formatMessage({id: 'login.username', defaultMessage: 'Username'}));
        }

        if (ldapEnabled) {
            loginPlaceholders.push(LdapLoginFieldName || formatMessage({id: 'login.ldapUsername', defaultMessage: 'AD/LDAP Username'}));
        }

        if (loginPlaceholders.length > 1) {
            const lastIndex = loginPlaceholders.length - 1;
            return `${loginPlaceholders.slice(0, lastIndex).join(', ')}${formatMessage({id: 'login.placeholderOr', defaultMessage: ' or '})}${loginPlaceholders[lastIndex]}`;
        }

        return loginPlaceholders[0] ?? '';
    };

    const preSubmit = (e: React.MouseEvent | React.KeyboardEvent) => {
        e.preventDefault();
        setIsWaiting(true);

        // Discard any session expiry notice once the user interacts with the login page.
        onDismissSessionExpired();

        const newQuery = search.replace(/(extra=password_change)&?/i, '');
        if (newQuery !== search) {
            history.replace(`${pathname}${newQuery}${hash}`);
        }

        // password managers don't always call onInput handlers for form fields so it's possible
        // for the state to get out of sync with what the user sees in the browser
        let currentLoginId = loginId;
        if (loginIdInput.current) {
            currentLoginId = loginIdInput.current.value;

            if (currentLoginId !== loginId) {
                setLoginId(currentLoginId);
            }
        }

        let currentPassword = password;
        if (passwordInput.current) {
            currentPassword = passwordInput.current.value;

            if (currentPassword !== password) {
                setPassword(currentPassword);
            }
        }

        // don't trim the password since we support spaces in passwords
        currentLoginId = currentLoginId.trim().toLowerCase();

        if (!currentLoginId) {
            const ldapUsername = LdapLoginFieldName || formatMessage({id: 'login.ldapUsernameLower', defaultMessage: 'AD/LDAP username'});

            let title;

            // 3 methods, 2 methods, 1 method - Keep in mind order of cases.
            switch (true) {
            // three login methods enabled
            case enableSignInWithEmail && enableSignInWithUsername && ldapEnabled:
                title = formatMessage({id: 'login.noEmailUsernameLdapUsername', defaultMessage: 'Please enter your email, username or {ldapUsername}'}, {ldapUsername});
                break;

            // two login methods enabled
            case enableSignInWithEmail && enableSignInWithUsername:
                title = formatMessage({id: 'login.noEmailUsername', defaultMessage: 'Please enter your email or username'});
                break;
            case enableSignInWithEmail && ldapEnabled:
                title = formatMessage({id: 'login.noEmailLdapUsername', defaultMessage: 'Please enter your email or {ldapUsername}'}, {ldapUsername});
                break;
            case enableSignInWithUsername && ldapEnabled:
                title = formatMessage({id: 'login.noUsernameLdapUsername', defaultMessage: 'Please enter your username or {ldapUsername}'}, {ldapUsername});
                break;

            // one login method enabled
            case enableSignInWithEmail:
                title = formatMessage({id: 'login.noEmail', defaultMessage: 'Please enter your email'});
                break;
            case ldapEnabled:
                title = formatMessage({id: 'login.noLdapUsername', defaultMessage: 'Please enter your {ldapUsername}'}, {ldapUsername});
                break;
            case enableSignInWithUsername:
            default:
                title = formatMessage({id: 'login.noUsername', defaultMessage: 'Please enter your username'});
                break;
            }

            setAlertBanner({mode: 'danger', title});
            setHasError(true);
            setIsWaiting(false);

            return;
        }

        // Handle passwordless login - check user login type first
        if (enableGuestMagicLink && !requiresPassword) {
            checkUserLoginType(currentLoginId);
            return;
        }

        if (!password) {
            setAlertBanner({
                mode: 'danger',
                title: formatMessage({id: 'login.noPassword', defaultMessage: 'Please enter your password'}),
            });
            setHasError(true);
            setIsWaiting(false);

            return;
        }

        submit({loginId: currentLoginId, password});
    };

    const submit = async ({loginId, password, token}: SubmitOptions) => {
        setIsWaiting(true);

        const {error: loginError} = await dispatch(login(loginId, password, token));

        if (loginError && loginError.server_error_id && loginError.server_error_id.length !== 0) {
            if (loginError.server_error_id === 'api.user.login.not_verified.app_error') {
                history.push('/should_verify_email?&email=' + encodeURIComponent(loginId));
            } else if (loginError.server_error_id === 'store.sql_user.get_for_login.app_error' ||
                loginError.server_error_id === 'ent.ldap.do_login.user_not_registered.app_error') {
                setShowMfa(false);
                setIsWaiting(false);
                setAlertBanner({
                    mode: 'danger',
                    title: formatMessage({
                        id: 'login.userNotFound',
                        defaultMessage: "We couldn't find an account matching your login credentials.",
                    }),
                });
                setHasError(true);
            } else if (loginError.server_error_id === 'api.user.check_user_password.invalid.app_error' ||
                loginError.server_error_id === 'ent.ldap.do_login.invalid_password.app_error') {
                setShowMfa(false);
                setIsWaiting(false);
                setAlertBanner({
                    mode: 'danger',
                    title: formatMessage({
                        id: 'login.invalidPassword',
                        defaultMessage: 'Your password is incorrect.',
                    }),
                });
                setHasError(true);
            } else if (!showMfa && loginError.server_error_id === 'mfa.validate_token.authenticate.app_error') {
                setShowMfa(true);
            } else if (loginError.server_error_id === 'api.user.login.invalid_credentials_email_username') {
                setShowMfa(false);
                setIsWaiting(false);
                setAlertBanner({
                    mode: 'danger',
                    title: formatMessage({
                        id: 'login.invalidCredentials',
                        defaultMessage: 'The email/username or password is invalid.',
                    }),
                });
                setHasError(true);
            } else {
                setShowMfa(false);
                setIsWaiting(false);
                setAlertBanner({
                    mode: 'danger',
                    title: loginError.message,
                });
                setHasError(true);
            }
            return;
        }

        await postSubmit();
    };

    // A non-JSON error body, such as the rate limiter's 429, leaves the message empty.
    const showPasskeyError = (title: string) => {
        setAlertBanner({
            mode: 'danger',
            title: title || formatMessage({
                id: 'login.passkeyFailed',
                defaultMessage: 'Couldn’t log in with your passkey. Try again.',
                description: 'Login page error when passkey login fails and the server sent no message.',
            }),
        });
        setHasError(true);
        setIsWaiting(false);
    };

    // Shared by the button and autofill; returns whether the user is signed in.
    const finishPasskeySignIn = async (ceremonyId: string, credential: PublicKeyCredential) => {
        setIsWaiting(true);
        dismissAlert();

        const {data: userId, error} = await dispatch(loginWithPasskey(ceremonyId, assertionToJSON(credential)));
        if (error) {
            if (error.server_error_id === 'app.passkey.unknown_credential.app_error') {
                // No signalUnknownCredential here: the relying-party ID is only the Site URL host, so servers on the
                // same host (other subpath or port) share it, and this passkey may still be valid on another of them.
                showPasskeyError(formatMessage({
                    id: 'login.passkeyUnknown',
                    defaultMessage: 'This passkey isn’t registered on this server. Choose another passkey or log in another way.',
                    description: 'Login page error when the chosen passkey is not registered on this server.',
                }));
            } else if (error.server_error_id === 'app.passkey.ceremony_invalid.app_error') {
                showPasskeyError(formatMessage({
                    id: 'login.passkeyTimedOut',
                    defaultMessage: 'Your passkey sign-in timed out. Choose your passkey again.',
                    description: 'Login page error when the passkey sign-in ceremony expired before the user chose a passkey.',
                }));
            } else {
                showPasskeyError(error.message);
            }
            return false;
        }

        LocalStorageStore.setPasskeyEnrolled(userId!);
        await postSubmit();
        return true;
    };

    // Autofill is a convenience: failing to arm it shows nothing, and the passkey option reports errors itself.
    const armPasskeyAutofill = async (signal: AbortSignal) => {
        let ceremonyId: string;
        let options: PasskeyLoginOptions['options'];
        let credential: PublicKeyCredential | null;
        try {
            if (typeof PublicKeyCredential.isConditionalMediationAvailable !== 'function' || !await PublicKeyCredential.isConditionalMediationAvailable()) {
                return;
            }
            ({ceremony_id: ceremonyId, options} = await Client4.beginPasskeyLogin());
            if (signal.aborted) {
                return;
            }
            credential = await navigator.credentials.get({mediation: 'conditional', publicKey: requestOptionsFromJSON(options.publicKey), signal}) as PublicKeyCredential | null;
        } catch {
            return;
        }

        if (credential && !await finishPasskeySignIn(ceremonyId, credential)) {
            setAutofillRound((round) => round + 1);
        }
    };

    const noPasskeyUsed = () => formatMessage({
        id: 'login.passkeyNotUsed',
        defaultMessage: 'No passkey was used. Use a device that has a passkey for this server, or log in another way.',
        description: 'Login page error after the Passkey button\'s browser prompt was closed, or the device had no passkey for this server; browsers report both the same way.',
    });

    const signInWithPasskey = async () => {
        // Browsers allow one pending WebAuthn request per page.
        autofillAbort.current?.abort();
        setIsWaiting(true);
        dismissAlert();

        let signedIn = false;
        try {
            const {ceremony_id: ceremonyId, options} = await Client4.beginPasskeyLogin();
            const credential = await navigator.credentials.get({publicKey: requestOptionsFromJSON(options.publicKey)}) as PublicKeyCredential | null;
            if (credential) {
                signedIn = await finishPasskeySignIn(ceremonyId, credential);
            } else {
                showPasskeyError(noPasskeyUsed());
            }
        } catch (e) {
            const err = e as Error;

            // Browsers report a dismissed prompt and a device with no passkey for this server alike, as NotAllowedError.
            // The unused ceremony expires on the server.
            if (err.name === 'NotAllowedError') {
                showPasskeyError(noPasskeyUsed());
            } else if (err.name === 'AbortError') {
                setIsWaiting(false);
            } else {
                showPasskeyError(err.message);
            }
        }

        if (!signedIn) {
            setAutofillRound((round) => round + 1);
        }
    };

    const checkUserLoginType = async (loginId: string) => {
        setIsWaiting(true);
        const result = await dispatch(getUserLoginType(loginId));
        setIsWaiting(false);

        if (result.error) {
            setAlertBanner({
                mode: 'danger',
                title: result.error.message || 'Failed to check login type',
            });
            setHasError(true);
            return;
        }

        if (result.data?.auth_service === Constants.MAGIC_LINK_SERVICE) {
            setMagicLinkSuccessful(true);
        } else if (result.data?.is_deactivated) {
            setAlertBanner({
                mode: 'danger',
                title: formatMessage({
                    id: 'login.deactivatedUser',
                    defaultMessage: 'Your account has been deactivated.',
                }),
            });
            setHasError(true);
        } else {
            setRequiresPassword(true);

            setTimeout(() => {
                passwordInput.current?.focus();
            }, 100);
        }
    };

    const postSubmit = async () => {
        await dispatch(loadMe());

        // check for query params brought over from signup_user_complete
        const inviteToken = searchParam.get('t') || '';
        const inviteId = searchParam.get('id') || '';

        if (inviteId || inviteToken) {
            const {data: team} = await dispatch(addUserToTeamFromInvite(inviteToken, inviteId));

            if (team) {
                finishSignin(team);
            } else {
                // there's not really a good way to deal with this, so just let the user log in like normal
                finishSignin();
            }
        } else {
            finishSignin();
        }
    };

    const finishSignin = (team?: Team) => {
        setCSRFFromCookie();

        // Record a successful login to local storage. If an unintentional logout occurs, e.g.
        // via session expiration, this bit won't get reset and we can notify the user as such.
        LocalStorageStore.setWasLoggedIn(true);

        // After a user has just logged in, we set the following flag to "false" so that after
        // a user is notified of successful login, we can set it back to "true"
        LocalStorageStore.setWasNotifiedOfLogIn(false);

        if (redirectTo && redirectTo.match(/^\/([^/]|$)/)) {
            history.push(redirectTo);
        } else if (team) {
            history.push(`/${team.name}`);
        } else if (experimentalPrimaryTeamMember?.team_id) {
            // Only set experimental team if user is on that team
            history.push(`/${ExperimentalPrimaryTeam}`);
        } else if (onboardingFlowEnabled) {
            // need info about whether admin or not,
            // and whether admin has already completed
            // first time onboarding. Instead of fetching and orchestrating that here,
            // let the default root component handle it.
            history.push('/');
        } else {
            redirectUserToDefaultTeam();
        }
    };

    const handleHeaderBackButtonOnClick = () => {
        setShowMfa(false);
    };

    const handleInputOnChange = ({target: {value: loginId}}: React.ChangeEvent<HTMLInputElement>) => {
        setLoginId(loginId);

        if (hasError) {
            setHasError(false);
            dismissAlert();
        }

        if (enableGuestMagicLink && requiresPassword) {
            setRequiresPassword(false);
            setPassword('');
        }
    };

    const handlePasswordInputOnChange = ({target: {value: password}}: React.ChangeEvent<HTMLInputElement>) => {
        setPassword(password);

        if (hasError) {
            setHasError(false);
            dismissAlert();
        }
    };

    const handleBrandImageError = () => {
        setBrandImageError(true);
    };

    const getCardTitle = () => {
        if (CustomDescriptionText) {
            return CustomDescriptionText;
        }

        if (!enableBaseLogin && hasExternalOptions) {
            return formatMessage({id: 'login.cardtitle.external', defaultMessage: 'Log in with one of the following:'});
        }

        return formatMessage({id: 'login.cardtitle', defaultMessage: 'Log in'});
    };

    const getMessageSubtitle = () => {
        if (enableCustomBrand) {
            return CustomBrandText ? (
                <div className='login-body-custom-branding-markdown'>
                    <Markdown
                        message={CustomBrandText}
                        options={{mentionHighlight: false}}
                    />
                </div>
            ) : null;
        }

        return (
            <p className='login-body-message-subtitle'>
                {formatMessage({id: 'login.subtitle', defaultMessage: 'Collaborate with your team in real-time'})}
            </p>
        );
    };

    const getResetPasswordLink = () => {
        if (!PasswordEnableForgotLink || PasswordEnableForgotLink === 'false' || onlyLdapEnabled) {
            return null;
        }

        if (ForgotPasswordLink) {
            return (
                <div className='login-body-card-form-link'>
                    <ExternalLink
                        location='login_page'
                        href={ForgotPasswordLink}
                    >
                        {formatMessage({id: 'login.forgot', defaultMessage: 'Forgot your password?'})}
                    </ExternalLink>
                </div>
            );
        }

        if (enableSignInWithUsername || enableSignInWithEmail) {
            return (
                <div className='login-body-card-form-link'>
                    <Link to='/reset_password'>
                        {formatMessage({id: 'login.forgot', defaultMessage: 'Forgot your password?'})}
                    </Link>
                </div>
            );
        }

        return null;
    };

    const getContent = () => {
        if (showMfa) {
            return (
                <LoginMfa
                    loginId={loginId}
                    password={password}
                    onSubmit={submit}
                />
            );
        }

        // Handle redirect before checking configs. This is to support the Pre-Authentication header flow.
        if (desktopLoginLink || searchParam.get('server_token')) {
            return (
                <Route
                    path={'/login/desktop'}
                    render={() => (
                        <DesktopAuthToken
                            href={desktopLoginLink}
                            onLogin={postSubmit}
                        />
                    )}
                />
            );
        }

        if (!enableBaseLogin && !hasExternalOptions) {
            return (
                <ColumnLayout
                    title={formatMessage({id: 'login.noMethods.title', defaultMessage: 'This server doesn’t have any sign-in methods enabled'})}
                    message={formatMessage({id: 'login.noMethods.subtitle', defaultMessage: 'Please contact your System Administrator to resolve this.'})}
                />
            );
        }

        return (
            <>
                <div
                    className={classNames(
                        'login-body-message',
                        {
                            'custom-branding': enableCustomBrand,
                            'with-brand-image': enableCustomBrand && !brandImageError,
                            'with-alternate-link': showSignup && !isMobileView,
                        },
                    )}
                >
                    {enableCustomBrand && !brandImageError ? (
                        <img
                            className={classNames('login-body-custom-branding-image')}
                            alt='brand'
                            src={Client4.getBrandImageUrl('0')}
                            onError={handleBrandImageError}
                        />
                    ) : (
                        <h1 className='login-body-message-title'>
                            {formatMessage({id: 'login.title', defaultMessage: 'Log in to your account'})}
                        </h1>
                    )}
                    {getMessageSubtitle()}
                </div>
                <div className='login-body-action'>
                    {!isMobileView && getAlternateLink()}
                    <div className={classNames('login-body-card', {'custom-branding': enableCustomBrand, 'with-error': hasError})}>
                        <div
                            data-testid='login-body-card'
                            className='login-body-card-content'
                        >
                            {magicLinkSuccessful ? (
                                <GuestMagicLinkCard/>
                            ) : (
                                <>
                                    <p className='login-body-card-title'>
                                        {getCardTitle()}
                                    </p>
                                    {enableCustomBrand && getMessageSubtitle()}
                                    {alertBanner && (
                                        <AlertBanner
                                            id='login-body-card-banner'
                                            className='login-body-card-banner'
                                            mode={alertBanner.mode}
                                            title={alertBanner.title}
                                            onDismiss={alertBanner.onDismiss ?? dismissAlert}
                                        />
                                    )}
                                    {enableBaseLogin && (
                                        <form
                                            onSubmit={(event: FormEvent<HTMLFormElement>) => {
                                                preSubmit(event as unknown as React.MouseEvent);
                                            }}
                                        >
                                            <div className='login-body-card-form'>
                                                <Input
                                                    data-testid='login-id-input'
                                                    ref={loginIdInput}
                                                    name='loginId'
                                                    containerClassName='login-body-card-form-input'
                                                    type='text'
                                                    inputSize={SIZE.LARGE}
                                                    value={loginId}
                                                    onChange={handleInputOnChange}
                                                    hasError={hasError}
                                                    autoComplete={showPasskey ? 'username webauthn' : undefined}
                                                    placeholder={getInputPlaceholder()}
                                                    disabled={isWaiting}
                                                    autoFocus={true}
                                                    aria-describedby={alertBanner ? 'login-body-card-banner' : undefined}
                                                />
                                                {(!enableGuestMagicLink || requiresPassword) && (
                                                    <>
                                                        <PasswordInput
                                                            ref={passwordInput}
                                                            className='login-body-card-form-password-input'
                                                            value={password}
                                                            inputSize={SIZE.LARGE}
                                                            onChange={handlePasswordInputOnChange}
                                                            hasError={hasError}
                                                            disabled={isWaiting}
                                                        />
                                                        {getResetPasswordLink()}
                                                    </>
                                                )}
                                                <SaveButton
                                                    extraClasses='login-body-card-form-button-submit large'
                                                    saving={isWaiting}
                                                    onClick={preSubmit}
                                                    defaultMessage={formatMessage({id: 'login.logIn', defaultMessage: 'Log in'})}
                                                    savingMessage={formatMessage({id: 'login.logingIn', defaultMessage: 'Logging in…'})}
                                                />
                                            </div>
                                        </form>
                                    )}
                                    {enableBaseLogin && hasExternalOptions && (
                                        <div className='login-body-card-form-divider'>
                                            <span className='login-body-card-form-divider-label'>
                                                {formatMessage({id: 'login.or', defaultMessage: 'or log in with'})}
                                            </span>
                                        </div>
                                    )}
                                    {hasExternalOptions && (
                                        <div className={classNames('login-body-card-form-login-options', {column: !enableBaseLogin})}>
                                            {getExternalLoginOptions().map((option) => (
                                                <ExternalLoginButton
                                                    key={option.id}
                                                    direction={enableBaseLogin ? undefined : 'column'}
                                                    {...option}
                                                />
                                            ))}
                                        </div>
                                    )}
                                </>
                            )}
                        </div>
                    </div>
                </div>
            </>
        );
    };

    return (
        <div className='login-body'>
            <div className='login-body-content'>
                {getContent()}
            </div>
        </div>
    );
};

export default Login;
