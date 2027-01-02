// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {Redirect} from 'react-router-dom';

import {isAndroid, isIos} from '@mattermost/shared/utils/user_agent';
import type {UserProfile} from '@mattermost/types/users';

import {Client4} from 'mattermost-redux/client';

import * as GlobalActions from 'actions/global_actions';
import * as WebSocketActions from 'actions/websocket_actions';
import BrowserStore from 'stores/browser_store';

import LoadingScreen from 'components/loading_screen';

import WebSocketClient from 'client/web_websocket_client';
import {ensureAuthenticatedPluginsLoaded} from 'plugins';
import Constants from 'utils/constants';
import DesktopApp from 'utils/desktop_api';
import {isKeyPressed} from 'utils/keyboard';
import {isPasskeyEnrollmentDue, isPasskeyEnrollmentHandled, setPasskeyEnrollmentHandled} from 'utils/passkeys';
import {getBrowserTimezone} from 'utils/timezone';
import {doesCookieContainsMMUserId} from 'utils/utils';

declare global {
    interface Window {
        desktop: {
            version?: string | null;
        };
    }
}

export type Props = {
    currentUser?: UserProfile;
    currentChannelId?: string;
    isCurrentChannelManuallyUnread: boolean;
    children?: React.ReactNode;
    mfaRequired: boolean;
    customProfileAttributesEnabled: boolean;
    actions: {
        autoUpdateTimezone: (deviceTimezone: string) => void;
        getChannelURLAction: (channelId: string, teamId: string, url: string) => void;
        updateApproximateViewTime: (channelId: string) => void;
        flushPendingChannelViewOnServer: (keepalive: boolean) => void;
        getCustomProfileAttributeFields: () => void;
    };
    showTermsOfService: boolean;
    passkeyEnrollmentPromptEnabled: boolean;
    location: {
        pathname: string;
        search: string;
    };
};

// The MFA and terms pages are steps of the login itself, and a popout is a window of an app already past the page.
function isPasskeyEnrollmentExempt(pathname: string) {
    return pathname.startsWith('/mfa') || pathname === '/terms_of_service' || pathname.startsWith('/_popout');
}

export default class LoggedIn extends React.PureComponent<Props> {
    private cleanupDesktopListeners?: () => void;

    constructor(props: Props) {
        super(props);

        const root = document.getElementById('root');
        if (root) {
            root.className += ' channel-view';
        }
    }

    private isValidState(): boolean {
        return this.props.currentUser != null;
    }

    public componentDidMount(): void {
        // Initialize websocket
        WebSocketActions.initialize();

        ensureAuthenticatedPluginsLoaded();

        this.updateTimeZone();

        // Fetch custom profile attributes for authenticated user
        if (this.props.customProfileAttributesEnabled) {
            this.props.actions.getCustomProfileAttributeFields();
        }

        // Make sure the websockets close and reset version
        window.addEventListener('beforeunload', this.handleBeforeUnload);

        // Listen for focused tab/window state
        window.addEventListener('focus', this.onFocusListener);
        window.addEventListener('blur', this.onBlurListener);
        if (!document.hasFocus()) {
            GlobalActions.emitBrowserFocus(false);
        }

        // Listen for user activity and notifications from the Desktop App (if applicable)
        const offUserActivity = DesktopApp.onUserActivityUpdate(this.updateActiveStatus);
        const offNotificationClicked = DesktopApp.onNotificationClicked(this.clickNotification);
        this.cleanupDesktopListeners = () => {
            offUserActivity();
            offNotificationClicked();
        };

        // Device tracking setup
        if (isIos()) {
            document.body.classList.add('ios');
        } else if (isAndroid()) {
            document.body.classList.add('android');
        }

        if (!this.props.currentUser) {
            const rootEl = document.getElementById('root');
            if (rootEl) {
                rootEl.setAttribute('class', '');
            }
            GlobalActions.emitUserLoggedOutEvent('/login?redirect_to=' + encodeURIComponent(`${this.props.location.pathname}${this.props.location.search}`), true, false);
        }

        // Prevent backspace from navigating back a page
        window.addEventListener('keydown', this.handleBackSpace);

        if (this.isValidState() && !this.props.mfaRequired) {
            BrowserStore.signalLogin();
            DesktopApp.signalLogin();
        }
    }

    public componentWillUnmount(): void {
        WebSocketActions.close();

        window.removeEventListener('beforeunload', this.handleBeforeUnload);
        window.removeEventListener('keydown', this.handleBackSpace);
        window.removeEventListener('focus', this.onFocusListener);
        window.removeEventListener('blur', this.onBlurListener);

        this.cleanupDesktopListeners?.();
    }

    public render(): React.ReactNode {
        if (!this.isValidState()) {
            return <LoadingScreen/>;
        }

        if (this.props.mfaRequired) {
            if (this.props.location.pathname !== '/mfa/setup') {
                return <Redirect to={'/mfa/setup'}/>;
            }
        } else if (this.props.location.pathname === '/mfa/confirm') {
            // Nothing to do. Wait for MFA flow to complete before prompting TOS.
        } else if (this.props.showTermsOfService) {
            if (this.props.location.pathname !== '/terms_of_service') {
                return <Redirect to={'/terms_of_service?redirect_to=' + encodeURIComponent(this.props.location.pathname)}/>;
            }
        } else if (!isPasskeyEnrollmentExempt(this.props.location.pathname)) {
            // Decided once per login per page load, by the first render to get here: enrollment turned on mid-session
            // must not pull the user out of what they are doing, and a failed localStorage write must not loop.
            const loginKey = Client4.getCSRFFromCookie();
            if (!isPasskeyEnrollmentHandled(loginKey)) {
                setPasskeyEnrollmentHandled(loginKey);
                if (this.props.passkeyEnrollmentPromptEnabled && isPasskeyEnrollmentDue(this.props.currentUser!.id)) {
                    // A page, after MFA and the terms, so it finishes before the channel view opens its own dialogs.
                    // The query string goes along: deep links and URL actions (?action=…) must still work once the
                    // user continues.
                    return <Redirect to={'/login/passkey/enroll?redirect_to=' + encodeURIComponent(this.props.location.pathname + this.props.location.search)}/>;
                }
            }
        }

        return this.props.children;
    }

    private updateTimeZone(): void {
        this.props.actions.autoUpdateTimezone(getBrowserTimezone());
    }

    private onFocusListener = (): void => {
        this.updateTimeZone();
        GlobalActions.emitBrowserFocus(true);
    };

    private onBlurListener = (): void => {
        GlobalActions.emitBrowserFocus(false);
    };

    private updateActiveStatus = (userIsActive: boolean, idleTime: number, manual: boolean) => {
        if (!this.props.currentUser) {
            return;
        }

        // update the server with the users current away status
        if (userIsActive === true || userIsActive === false) {
            WebSocketClient.userUpdateActiveStatus(userIsActive, manual);
        }
    };

    private clickNotification = (channelId: string, teamId: string, url: string) => {
        window.focus();

        // navigate to the appropriate channel
        this.props.actions.getChannelURLAction(channelId, teamId, url);
    };

    private handleBackSpace = (e: KeyboardEvent): void => {
        const excludedElements = ['input', 'textarea'];
        const targetElement = e.target as HTMLElement;

        if (!targetElement) {
            return;
        }

        const targetsTagName = targetElement.tagName.toLowerCase();
        const isTargetNotContentEditable = targetElement.getAttribute?.('contenteditable') !== 'true';

        if (
            isKeyPressed(e, Constants.KeyCodes.BACKSPACE) &&
            !(excludedElements.includes(targetsTagName)) &&
            isTargetNotContentEditable
        ) {
            e.preventDefault();
        }
    };

    private handleBeforeUnload = (): void => {
        // remove the event listener to prevent getting stuck in a loop
        window.removeEventListener('beforeunload', this.handleBeforeUnload);
        if (doesCookieContainsMMUserId() && this.props.currentChannelId && !this.props.isCurrentChannelManuallyUnread) {
            this.props.actions.updateApproximateViewTime(this.props.currentChannelId);
        }
        this.props.actions.flushPendingChannelViewOnServer(true);
        WebSocketActions.close();
    };
}
