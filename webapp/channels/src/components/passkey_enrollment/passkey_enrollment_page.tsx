// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import {defineMessages, useIntl} from 'react-intl';
import {useSelector} from 'react-redux';
import {Redirect, useHistory, useLocation} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import {Client4} from 'mattermost-redux/client';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {emitUserLoggedOutEvent} from 'actions/global_actions';
import LocalStorageStore from 'stores/local_storage_store';

import AlertBanner from 'components/alert_banner';
import ColumnLayout from 'components/header_footer_route/content_layouts/column';
import InitialLoadingScreen from 'components/initial_loading_screen';
import LoadingScreen from 'components/loading_screen';

import {isEmbedded} from 'utils/embed';
import {canRunPasskeyCeremony, createPasskey, currentSessionCanAddPasskey, setPasskeyEnrollmentHandled, verifyPasskey} from 'utils/passkeys';

import {sharedMessages, verifyErrors} from './messages';

import './passkey_enrollment_page.scss';

const messages = defineMessages({
    cantAdd: {
        id: 'passkey_enrollment_page.cantAdd',
        defaultMessage: 'Can\'t add a passkey here',
        description: 'Title of the page offered after login when a passkey cannot be added: in the desktop app, in a browser without passkey support, or after an error that cannot be retried.',
    },
    unsupported: {
        id: 'passkey_enrollment_page.unsupported',
        defaultMessage: 'This browser can\'t create passkeys. Open this page in a different browser.',
        description: 'Shown when the browser opening the passkey enrollment page has no WebAuthn support, or opens it inside another site\'s frame, where passkeys are refused.',
    },
    desktop: {
        id: 'passkey_enrollment_page.desktop',
        defaultMessage: 'Open this page in your web browser.',
        description: 'Shown when the passkey enrollment page is opened inside the Mattermost desktop app, which cannot create passkeys.',
    },
    unavailable: {
        id: 'passkey_enrollment_page.unavailable',
        defaultMessage: 'Passkeys aren\'t available on this server.',
        description: 'Error shown when the server has passkeys or passkey enrollment turned off.',
    },
    tooLong: {
        id: 'passkey_enrollment_page.tooLong',
        defaultMessage: 'That took too long. Try again.',
        description: 'Error shown when the passkey setup started on the page timed out on the server.',
    },
    logInAgainToAdd: {
        id: 'passkey_enrollment_page.logInAgainToAdd',
        defaultMessage: 'For your security, you can add a passkey only soon after logging in. Log in again and you\'ll come back here.',
        description: 'Shown under the page text on the page offered after login, when adding a passkey was refused because the user logged in too long ago. The "Log in again" button logs them out and brings them back to this page after they log in.',
    },
    logInAgain: {
        id: 'passkey_enrollment_page.logInAgain',
        defaultMessage: 'Log in again',
        description: 'Button on the page offered after login that logs the user out and, once they have logged in again, returns them to the page so they can add a passkey.',
    },
    skip: {
        id: 'passkey_enrollment_page.skip',
        defaultMessage: 'Skip',
        description: 'Button on the page offered after login that continues to where the user was going without adding a passkey. Skipping is only for this login: the page is offered again at their next login. Keep it short, since it shares one row with two other buttons.',
    },
});

const SESSION_LOOKUP_DEADLINE_MS = 5000;

const isRecentLoginRequired = (e: unknown) => (e as {server_error_id?: string}).server_error_id === 'app.passkey.recent_login_required.app_error';

const retryableErrors: Record<string, typeof messages.tooLong> = {
    'app.passkey.ceremony_invalid.app_error': messages.tooLong,
};

// The web app sends a signed-in user here after login, with where they were going in redirect_to.
export default function PasskeyEnrollmentPage() {
    const {formatMessage} = useIntl();

    const history = useHistory();
    const location = useLocation();

    // On a fresh load of a channel URL, LoggedIn redirects here in the same render, so Root judges the load by the
    // channel URL and leaves the splash to the team controller, which never mounts.
    useEffect(() => {
        InitialLoadingScreen.stop('passkey_enrollment');
    }, []);
    const [busy, setBusy] = useState<'add' | 'verify' | null>(null);

    const [userId] = useState(useSelector(getCurrentUserId));
    const [loginKey] = useState(() => Client4.getCSRFFromCookie());

    // Same rule as the login page: only a path on this site.
    const [destination] = useState(() => {
        const redirectTo = new URLSearchParams(location.search).get('redirect_to');
        return redirectTo?.match(/^\/([^/]|$)/) ? redirectTo : '/';
    });

    // Once the user has moved on (skipped, or left the page), a ceremony that finishes late records its result
    // but must not navigate again.
    const left = useRef(false);
    useEffect(() => () => {
        left.current = true;
    }, []);
    const leave = () => {
        // LoggedIn checks this before localStorage, so the user is not sent back here even if recording the skip or
        // the passkey failed, nor after "Log in again" came straight here without passing LoggedIn.
        setPasskeyEnrollmentHandled(loginKey);
        if (!left.current) {
            left.current = true;
            history.replace(destination);
        }
    };

    // The buttons wait until the session check has settled.
    const [loaded, setLoaded] = useState(false);

    // Only Add needs a recent sign-in; confirming an existing passkey doesn't, so it stays available.
    const [addBlocked, setAddBlocked] = useState(false);

    // A refusal that retrying cannot fix removes the button; any other error leaves it for another try.
    const [error, setError] = useState<{text: string; final: boolean} | null>(null);

    let title = sharedMessages.title;
    let message: React.ReactNode;
    let canAct = false;
    if (isDesktopApp()) {
        title = messages.cantAdd;
        message = formatMessage(messages.desktop);
    } else if (typeof window.PublicKeyCredential === 'undefined' || isEmbedded()) {
        // Inside another site's frame the browser refuses the ceremony, so it gets the same answer as no WebAuthn.
        title = messages.cantAdd;
        message = formatMessage(messages.unsupported);
    } else if (error?.final) {
        title = messages.cantAdd;

        // Final errors get no banner (which carries the alert role), so the subtitle announces the refusal itself.
        message = <span role='alert'>{error.text}</span>;
    } else {
        message = (
            <span role='status'>
                {formatMessage(sharedMessages.body)}
                {addBlocked && ' '}
                {addBlocked && formatMessage(messages.logInAgainToAdd)}
            </span>
        );
        canAct = loaded;
    }

    const showError = (e: unknown, extraErrors: typeof verifyErrors = {}) => {
        const err = e as Error & {server_error_id?: string; status_code?: number};
        const id = err.server_error_id ?? '';
        if (err.status_code === 501) {
            setError({text: formatMessage(messages.unavailable), final: true});
        } else if (retryableErrors[id] ?? extraErrors[id]) {
            setError({text: formatMessage(retryableErrors[id] ?? extraErrors[id]), final: false});
        } else {
            setError({text: err.message, final: false});
        }
    };

    const canStart = Boolean(userId) && canRunPasskeyCeremony();
    useEffect(() => {
        if (!canStart) {
            return undefined;
        }

        // A session too old to add a passkey is not offered the page: it continues at once, and the skip keeps
        // LoggedIn from sending it back. A failed lookup shows the page; Add's begin still checks. So does one
        // that hangs, since a reload would come straight back here; its late answer is ignored so it can't move
        // the user off a page they are using.
        let timedOut = false;
        const deadline = setTimeout(() => {
            timedOut = true;
            setLoaded(true);
        }, SESSION_LOOKUP_DEADLINE_MS);
        currentSessionCanAddPasskey(loginKey).then((canAdd) => {
            if (timedOut) {
                return;
            }
            if (canAdd) {
                setLoaded(true);
            } else {
                LocalStorageStore.setPasskeyPromptSkipped(loginKey);
                leave();
            }
        }, () => setLoaded(true));
        return () => clearTimeout(deadline);

        // Once per page load: leave only reads render-time values.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const run = async (kind: 'add' | 'verify', action: () => Promise<unknown>, extraErrors: typeof verifyErrors = {}) => {
        setBusy(kind);
        setError(null);
        try {
            // null: the user backed out of the browser prompt
            if (await action() !== null) {
                LocalStorageStore.setPasskeyEnrolled(userId);
                leave();
            }
        } catch (e) {
            // Begin refuses before the device's dialog opens, so nobody confirms only to be refused.
            if (isRecentLoginRequired(e)) {
                setAddBlocked(true);
            } else if ((e as Error).name === 'InvalidStateError') {
                // The device already holds one of this account's passkeys, e.g. after browser storage was cleared.
                LocalStorageStore.setPasskeyEnrolled(userId);
                leave();
            } else {
                showError(e, extraErrors);
            }
        }
        setBusy(null);
    };

    const add = () => run('add', () => createPasskey(
        () => Client4.beginPasskeyRegistration('me'),
        (ceremonyId, credential) => Client4.finishPasskeyRegistration('me', ceremonyId, credential),
    ));

    const verifyExisting = () => run('verify', () => verifyPasskey(
        () => Client4.beginPasskeyVerification('me'),
        (ceremonyId, credential) => Client4.finishPasskeyVerification('me', ceremonyId, credential),
    ), verifyErrors);

    const skip = () => {
        LocalStorageStore.setPasskeyPromptSkipped(loginKey);
        leave();
    };

    // Back to this page after the login, with the same destination. The SAML handler HTML-escapes redirect_to; the inner
    // value is percent-encoded, so it carries no character that escaping would change.
    const logInAgain = () => emitUserLoggedOutEvent('/login?redirect_to=' + encodeURIComponent(`${location.pathname}?redirect_to=${encodeURIComponent(destination)}`));

    // Signed out, there is no account to add a passkey to.
    if (!userId) {
        return <Redirect to={destination}/>;
    }

    // Until the session check settles or times out, nothing shows: a session too old to add never sees the page when the check answers in time.
    if (canStart && !loaded) {
        return <LoadingScreen/>;
    }

    return (
        <div className='PasskeyEnrollmentPage'>
            <div className='PasskeyEnrollmentPage__content'>
                <ColumnLayout
                    title={formatMessage(title)}
                    message={message}
                    extraContent={(
                        <div className='PasskeyEnrollmentPage__actions'>
                            {error && !error.final && (
                                <div
                                    role='alert'
                                    className='PasskeyEnrollmentPage__error'
                                >
                                    <AlertBanner
                                        mode='danger'
                                        title={error.text}
                                    />
                                </div>
                            )}
                            {/* Never disabled: it is the way out of a ceremony that hangs, and of an error that ends the page. */}
                            {loaded && (
                                <Button
                                    className='PasskeyEnrollmentPage__skip'
                                    emphasis='tertiary'
                                    size='large'
                                    onClick={skip}
                                >
                                    {formatMessage(messages.skip)}
                                </Button>
                            )}
                            {canAct && (
                                <>
                                    <Button
                                        emphasis='tertiary'
                                        size='large'
                                        loading={busy === 'verify'}
                                        disabled={busy !== null}
                                        onClick={verifyExisting}
                                    >
                                        {formatMessage(sharedMessages.useExisting)}
                                    </Button>
                                    {!addBlocked && (
                                        <Button
                                            emphasis='primary'
                                            size='large'
                                            loading={busy === 'add'}
                                            disabled={busy !== null}
                                            onClick={add}
                                        >
                                            {formatMessage(sharedMessages.add)}
                                        </Button>
                                    )}
                                    {addBlocked && (
                                        <Button
                                            emphasis='primary'
                                            size='large'
                                            disabled={busy !== null}
                                            onClick={logInAgain}
                                        >
                                            {formatMessage(messages.logInAgain)}
                                        </Button>
                                    )}
                                </>
                            )}
                        </div>
                    )}
                />
            </div>
        </div>
    );
}
