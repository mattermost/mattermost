// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useRef, useState} from 'react';
import {defineMessages, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';
import {matchPath, useHistory, useLocation} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import {Client4} from 'mattermost-redux/client';
import {getCurrentUserId} from 'mattermost-redux/selectors/entities/users';

import {emitUserLoggedOutEvent} from 'actions/global_actions';
import {openModal} from 'actions/views/modals';
import LocalStorageStore from 'stores/local_storage_store';

import AlertBanner from 'components/alert_banner';
import ColumnLayout from 'components/header_footer_route/content_layouts/column';
import InfoToast from 'components/info_toast/info_toast';
import InitialLoadingScreen from 'components/initial_loading_screen';
import LoadingScreen from 'components/loading_screen';

import {ModalIdentifiers} from 'utils/constants';
import {createPasskey, currentSessionCanAddPasskey, setPasskeyEnrollmentHandled, verifyPasskey} from 'utils/passkeys';

import {sharedMessages, verifyErrors} from './messages';

import './passkey_enrollment_page.scss';

const messages = defineMessages({
    confirmedTitle: {
        id: 'passkey_enrollment_page.confirmedTitle',
        defaultMessage: 'Passkey confirmed',
        description: 'Title shown after the user\'s existing passkey was checked on the page opened from the Mattermost app.',
    },
    addedTitle: {
        id: 'passkey_enrollment_page.addedTitle',
        defaultMessage: 'Passkey added',
        description: 'Title shown after a passkey was added on the page opened from the Mattermost app.',
    },
    returnToApp: {
        id: 'passkey_enrollment_page.returnToApp',
        defaultMessage: 'You can close this page and return to the app.',
        description: 'Shown after a passkey was added or confirmed on the page opened from the Mattermost app.',
    },
    cantAdd: {
        id: 'passkey_enrollment_page.cantAdd',
        defaultMessage: 'Can\'t add a passkey here',
        description: 'Title of the page, opened from the Mattermost app, when a passkey cannot be added: in the desktop app, in a browser without passkey support, from an incomplete link, or after an error that cannot be retried.',
    },
    incomplete: {
        id: 'passkey_enrollment_page.incomplete',
        defaultMessage: 'This link is incomplete. Return to the app and try again.',
        description: 'Shown when the page opened from the Mattermost app has no enrollment ticket in its link.',
    },
    unsupported: {
        id: 'passkey_enrollment_page.unsupported',
        defaultMessage: 'This browser can\'t create passkeys. Open this page in a different browser.',
        description: 'Shown when the browser opening the passkey enrollment page has no WebAuthn support.',
    },
    desktop: {
        id: 'passkey_enrollment_page.desktop',
        defaultMessage: 'Open this page in your web browser.',
        description: 'Shown when the passkey enrollment page is opened inside the Mattermost desktop app, which cannot create passkeys.',
    },
    expired: {
        id: 'passkey_enrollment_page.expired',
        defaultMessage: 'This link has expired or was already used. Return to the app, log in again and retry.',
        description: 'Error shown when the enrollment ticket in the page\'s link was already used or has expired.',
    },
    appLogInAgainToAdd: {
        id: 'passkey_enrollment_page.appLogInAgainToAdd',
        defaultMessage: 'To add a passkey, return to the app and log in again. You can still use a passkey you already have.',
        description: 'Shown under the page text when the page, opened from the Mattermost app, belongs to a session that logged in too long ago to add a passkey, found when the page loads or when Add is pressed. The user can still confirm a passkey they already have.',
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
    account: {
        id: 'passkey_enrollment_page.account',
        defaultMessage: 'This adds a passkey to the account <b>{username}</b>. If that isn\'t your account, close this page.',
        description: 'Shown on the passkey enrollment page, opened from the Mattermost app, naming the account the passkey will be added to so the user can notice a link meant for someone else. {username} is that account\'s username.',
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
        defaultMessage: 'Skip for now',
        description: 'Button on the page offered after login that continues to where the user was going without adding a passkey. The page is offered again at their next login.',
    },
    addLater: {
        id: 'passkey_enrollment_page.addLater',
        defaultMessage: 'You can add a passkey later in Profile > Security.',
        description: 'Brief notice shown where the user lands after choosing "Skip for now" on the page offered after login.',
    },
    alreadyOnDevice: {
        id: 'passkey_enrollment_page.alreadyOnDevice',
        defaultMessage: 'This device already has a passkey for your account. Choose "I already have a passkey".',
        description: 'Error shown when the device refuses to create a passkey because it already holds one for the account.',
    },
});

// Root mounts ModalController, which shows the skip notice, only in its main layout, which these routes sit outside of.
// Opened for one of them, the notice would stay open in the store and appear later, out of context.
const routesOutsideMainLayout = ['/admin_console', '/select_team', '/create_team', '/oauth/authorize', '/preparing-workspace'];

const terminalErrors: Record<string, typeof messages.expired> = {
    'app.passkey.ticket_invalid.app_error': messages.expired,
};

const SESSION_LOOKUP_DEADLINE_MS = 5000;

const isRecentLoginRequired = (e: unknown) => (e as {server_error_id?: string}).server_error_id === 'app.passkey.recent_login_required.app_error';

const retryableErrors: Record<string, typeof messages.expired> = {
    'app.passkey.ceremony_invalid.app_error': messages.tooLong,
};

// Opened in one of two ways. With a ticket in the fragment, an app sent the user here and the ticket decides the
// account, whatever session this browser holds. Without one, the web app sent a signed-in user here after login,
// with where they were going in redirect_to.
export default function PasskeyEnrollmentPage() {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    // The fragment is never sent to the server, so the ticket stays out of access logs. It is read once and then
    // dropped from the address bar, so it doesn't linger in the tab's history or get copied from the URL.
    const history = useHistory();
    const location = useLocation();

    // On a fresh load of a channel URL, LoggedIn redirects here in the same render, so Root judges the load by the
    // channel URL and leaves the splash to the team controller, which never mounts.
    useEffect(() => {
        InitialLoadingScreen.stop('passkey_enrollment');
    }, []);
    const [ticket] = useState(() => new URLSearchParams(location.hash.slice(1)).get('ticket'));
    useEffect(() => {
        // replace, not push, so Back doesn't bring the ticket back
        if (history.location.hash) {
            history.replace({...history.location, hash: ''});
        }
    }, [history]);
    const [busy, setBusy] = useState<'add' | 'verify' | null>(null);
    const [done, setDone] = useState<'added' | 'confirmed' | null>(null);

    const [userId] = useState(useSelector(getCurrentUserId));
    const afterLogin = !ticket && Boolean(userId);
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

    // The account the ticket belongs to, learned from the server; the buttons wait until that has settled.
    const [username, setUsername] = useState<string | null>(null);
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
    } else if (typeof window.PublicKeyCredential === 'undefined') {
        title = messages.cantAdd;
        message = formatMessage(messages.unsupported);
    } else if (!ticket && !afterLogin) {
        title = messages.cantAdd;
        message = formatMessage(messages.incomplete);
    } else if (done) {
        title = done === 'added' ? messages.addedTitle : messages.confirmedTitle;

        // The status element persists from the can-act branch, because a live region inserted with its text is often not announced.
        message = (
            <span role='status'>
                <span className='sr-only'>{formatMessage(title)}{'. '}</span>
                <span>{formatMessage(messages.returnToApp)}</span>
            </span>
        );
    } else if (error?.final) {
        title = messages.cantAdd;

        // Final errors get no banner (which carries the alert role), so the subtitle announces the refusal itself.
        message = <span role='alert'>{error.text}</span>;
    } else {
        message = (
            <span role='status'>
                {formatMessage(sharedMessages.body)}
                {addBlocked && ' '}
                {addBlocked && formatMessage(ticket ? messages.appLogInAgainToAdd : messages.logInAgainToAdd)}
                {!addBlocked && username && ' '}
                {!addBlocked && username && formatMessage(messages.account, {username, b: (chunks) => <b>{chunks}</b>})}
            </span>
        );
        canAct = loaded;
    }

    const showError = (e: unknown, extraErrors: typeof verifyErrors = {}) => {
        const err = e as Error & {server_error_id?: string; status_code?: number};
        const id = err.server_error_id ?? '';
        if (terminalErrors[id]) {
            setError({text: formatMessage(terminalErrors[id]), final: true});
        } else if (err.status_code === 501) {
            setError({text: formatMessage(messages.unavailable), final: true});
        } else if (retryableErrors[id] ?? extraErrors[id]) {
            setError({text: formatMessage(retryableErrors[id] ?? extraErrors[id]), final: false});
        } else if (err.name === 'InvalidStateError') {
            setError({text: formatMessage(messages.alreadyOnDevice), final: false});
        } else {
            setError({text: err.message, final: false});
        }
    };

    const canStart = (Boolean(ticket) || afterLogin) && !isDesktopApp() && typeof window.PublicKeyCredential !== 'undefined';
    useEffect(() => {
        if (!canStart) {
            return undefined;
        }

        // After login, a session too old to add a passkey is not offered the page: it continues at once, and the
        // skip keeps LoggedIn from sending it back. A failed lookup shows the page; Add's begin still checks.
        // So does one that hangs, since a reload would come straight back here; its late answer is ignored so it
        // can't move the user off a page they are using.
        if (afterLogin) {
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
        }

        // Begin does not spend the ticket. It runs here to learn the username and to find out early that the session is too old to add.
        // Add begins its own ceremony, because the browser's timer starts at create() while the server's starts at begin,
        // so a reused one could expire mid-biometric.
        let cancelled = false;
        Client4.beginPasskeyEnrollmentRegistration(ticket!).then(
            (begin) => !cancelled && setUsername(begin.options.publicKey.user.name),
            (e) => {
                if (cancelled) {
                    return;
                }
                if (isRecentLoginRequired(e)) {
                    setAddBlocked(true);
                } else {
                    showError(e);
                }
            },
        ).finally(() => !cancelled && setLoaded(true));
        return () => {
            cancelled = true;
        };

        // Once per page load: the ticket never changes and showError and leave only read render-time values.
        // eslint-disable-next-line react-hooks/exhaustive-deps
    }, []);

    const run = async (kind: 'add' | 'verify', action: () => Promise<string | null>, result: 'added' | 'confirmed', extraErrors: typeof verifyErrors = {}) => {
        setBusy(kind);
        setError(null);
        try {
            const enrolledUserId = await action();
            if (enrolledUserId !== null) {
                LocalStorageStore.setPasskeyEnrolled(enrolledUserId);
                if (ticket) {
                    setDone(result);
                } else {
                    leave();
                }
            }
        } catch (e) {
            // Begin refuses before the device's dialog opens, so nobody confirms only to be refused.
            if (isRecentLoginRequired(e)) {
                setAddBlocked(true);
            } else if (afterLogin && (e as Error).name === 'InvalidStateError') {
                // The device already holds one of this account's passkeys, e.g. after browser storage was cleared.
                LocalStorageStore.setPasskeyEnrolled(userId);
                leave();
            } else {
                showError(e, extraErrors);
            }
        }
        setBusy(null);
    };

    const add = () => run('add', async () => (await createPasskey(
        () => (ticket ? Client4.beginPasskeyEnrollmentRegistration(ticket) : Client4.beginPasskeyRegistration('me')),
        (ceremonyId, credential) => (ticket ? Client4.finishPasskeyEnrollmentRegistration(ceremonyId, credential) : Client4.finishPasskeyRegistration('me', ceremonyId, credential)),
    ))?.user_id ?? null, 'added');

    const verifyExisting = () => run('verify', async () => {
        // After login, one ticket per attempt: a successful check spends it.
        const verifyTicket = ticket ?? (await Client4.createPasskeyEnrollmentTicket('me')).ticket;
        return (await verifyPasskey(
            () => Client4.beginPasskeyEnrollmentVerification(verifyTicket),
            (ceremonyId, credential) => Client4.finishPasskeyEnrollmentVerification(ceremonyId, credential),
        ))?.user_id ?? null;
    }, 'confirmed', verifyErrors);

    const skip = () => {
        LocalStorageStore.setPasskeyPromptSkipped(loginKey);
        if (!matchPath(destination.split(/[?#]/)[0], {path: routesOutsideMainLayout})) {
            dispatch(openModal({
                modalId: ModalIdentifiers.INFO_TOAST,
                dialogType: InfoToast,
                dialogProps: {content: {message: formatMessage(messages.addLater)}},
            }));
        }
        leave();
    };

    // Back to this page after the login, with the same destination. The SAML handler HTML-escapes redirect_to; the inner
    // value is percent-encoded, so it carries no character that escaping would change.
    const logInAgain = () => emitUserLoggedOutEvent('/login?redirect_to=' + encodeURIComponent(`${location.pathname}?redirect_to=${encodeURIComponent(destination)}`));

    // Until the session check settles or times out, nothing shows: a session too old to add never sees the page when the check answers in time.
    if (afterLogin && canStart && !loaded) {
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
                            {canAct && (
                                <>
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
                                    {addBlocked && afterLogin && (
                                        <Button
                                            emphasis='primary'
                                            size='large'
                                            disabled={busy !== null}
                                            onClick={logInAgain}
                                        >
                                            {formatMessage(messages.logInAgain)}
                                        </Button>
                                    )}
                                    <Button
                                        emphasis='tertiary'
                                        size='large'
                                        loading={busy === 'verify'}
                                        disabled={busy !== null}
                                        onClick={verifyExisting}
                                    >
                                        {formatMessage(sharedMessages.useExisting)}
                                    </Button>
                                </>
                            )}

                            {/* Never disabled: it is the way out of a ceremony that hangs, and of an error that ends the page. */}
                            {afterLogin && loaded && (
                                <Button
                                    emphasis='tertiary'
                                    size='large'
                                    onClick={skip}
                                >
                                    {formatMessage(messages.skip)}
                                </Button>
                            )}
                        </div>
                    )}
                />
            </div>
        </div>
    );
}
