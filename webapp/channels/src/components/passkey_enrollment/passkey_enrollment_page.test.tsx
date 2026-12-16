// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import {createMemoryHistory} from 'history';
import React from 'react';

import {isDesktopApp} from '@mattermost/shared/utils/user_agent';

import {Client4} from 'mattermost-redux/client';

import * as GlobalActions from 'actions/global_actions';
import LocalStorageStore from 'stores/local_storage_store';

import InitialLoadingScreen from 'components/initial_loading_screen';

import {act, renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';
import {isEmbedded} from 'utils/embed';
import {isPasskeyEnrollmentHandled, setPasskeyEnrollmentHandled} from 'utils/passkeys';

import PasskeyEnrollmentPage from './passkey_enrollment_page';

// The global setup mocks useHistory; these tests assert on the real history.
jest.mock('react-router-dom', () => jest.requireActual('react-router-dom'));

jest.mock('@mattermost/shared/utils/user_agent', () => ({
    isDesktopApp: jest.fn(() => false),
}));

jest.mock('utils/embed', () => ({
    isEmbedded: jest.fn(() => false),
}));

jest.mock('components/initial_loading_screen', () => ({stop: jest.fn()}));

const isDesktopAppMock = jest.mocked(isDesktopApp);
const isEmbeddedMock = jest.mocked(isEmbedded);

const beginResult = {
    ceremony_id: 'cer1',
    options: {
        publicKey: {
            challenge: 'AQID',
            rp: {name: 'Mattermost', id: 'example.com'},
            user: {id: 'BAUG', name: 'alice', displayName: 'alice'},
            pubKeyCredParams: [{type: 'public-key', alg: -7}],
        },
    },
} as never;

const rawCredential = {
    id: 'cred1',
    rawId: new Uint8Array([1, 2]).buffer,
    type: 'public-key',
    authenticatorAttachment: 'platform',
    getClientExtensionResults: () => ({}),
    response: {
        clientDataJSON: new Uint8Array([3]).buffer,
        attestationObject: new Uint8Array([4]).buffer,
        getTransports: () => ['internal'],
    },
};

const verifyBegin = {
    ceremony_id: 'ver1',
    options: {publicKey: {challenge: 'AQID', rpId: 'example.com', userVerification: 'required' as const}},
};

const assertionCredential = {
    id: 'cred2',
    rawId: new Uint8Array([1, 2]).buffer,
    type: 'public-key',
    authenticatorAttachment: 'platform',
    getClientExtensionResults: () => ({}),
    response: {
        clientDataJSON: new Uint8Array([3]).buffer,
        authenticatorData: new Uint8Array([4]).buffer,
        signature: new Uint8Array([5]).buffer,
        userHandle: new Uint8Array([6]).buffer,
    },
};

const serverError = (id: string, status: number, message = 'server text') => ({server_error_id: id, status_code: status, message});

const UNAVAILABLE = 'Passkeys aren\'t available on this server.';
const TOO_LONG = 'That took too long. Try again.';
const NONE_REGISTERED = 'You don\'t have a passkey for this account yet. Add one instead.';
const INVALID_CREDENTIAL = 'That passkey doesn\'t belong to your account on this server. Choose another, or add a new one.';
const COUNTER_REGRESSED = 'This passkey couldn\'t be confirmed. Its security key or device may have been copied. Remove it from your account and add a new one.';
const NO_WEBAUTHN = 'This browser can\'t create passkeys. Open this page in a different browser.';
const OPEN_IN_BROWSER = 'Open this page in your web browser.';
const LOG_IN_AGAIN_TEXT = 'For your security, you can add a passkey only soon after logging in. Log in again and you\'ll come back here.';

const DEST = '/team/pl/abc?action=open_security_settings';
const PAGE = `/login/passkey/enroll?redirect_to=${encodeURIComponent(DEST)}`;
const signedIn = {entities: {users: {currentUserId: 'me1'}}};

describe('PasskeyEnrollmentPage', () => {
    let sessions: jest.SpyInstance;
    let beginOwn: jest.SpyInstance;
    let finishOwn: jest.SpyInstance;
    let beginVerification: jest.SpyInstance;
    let finishVerification: jest.SpyInstance;
    let create: jest.Mock;
    let get: jest.Mock;

    const session = (props: Record<string, string>, ageMs = 0) => ({data: [{props: {csrf: 'tok1', ...props}, create_at: Date.now() - ageMs}], headers: new Map(), response: {}}) as never;
    const renderPage = (url = PAGE, state: object = signedIn) => {
        const history = createMemoryHistory({initialEntries: [url]});
        const {store} = renderWithContext(<PasskeyEnrollmentPage/>, state, {history});
        return {history, store};
    };
    const at = (history: ReturnType<typeof createMemoryHistory>) => history.location.pathname + history.location.search;
    const isEnrolled = () => !LocalStorageStore.isPasskeyPromptDue('me1', 'next-login');
    const addButton = () => screen.queryByRole('button', {name: 'Add passkey'});
    const existingButton = () => screen.queryByRole('button', {name: 'I already have a passkey'});
    const skipButton = () => screen.queryByRole('button', {name: 'Skip'});
    const buttonNames = () => screen.getAllByRole('button').map((button) => button.textContent);

    // compass Button renders its spinner in an aria-hidden slot; it sets no aria-busy outside asChild.
    const hasSpinner = (button: HTMLElement | null) => Boolean(button?.querySelector('[aria-hidden="true"]'));
    const cantAddHeading = () => screen.findByRole('heading', {name: 'Can\'t add a passkey here'});
    const clickAdd = async () => userEvent.click(await screen.findByRole('button', {name: 'Add passkey'}));
    const clickExisting = async () => userEvent.click(await screen.findByRole('button', {name: 'I already have a passkey'}));

    beforeEach(() => {
        localStorage.clear();
        document.cookie = 'MMCSRF=tok1';
        setPasskeyEnrollmentHandled('');
        isDesktopAppMock.mockReturnValue(false);
        isEmbeddedMock.mockReturnValue(false);

        sessions = jest.spyOn(Client4, 'getSessionsWithResponse').mockResolvedValue(session({login_method: 'standard'}));
        beginOwn = jest.spyOn(Client4, 'beginPasskeyRegistration').mockResolvedValue(beginResult);
        finishOwn = jest.spyOn(Client4, 'finishPasskeyRegistration').mockResolvedValue({user_id: 'me1'} as never);
        beginVerification = jest.spyOn(Client4, 'beginPasskeyVerification').mockResolvedValue(verifyBegin);
        finishVerification = jest.spyOn(Client4, 'finishPasskeyVerification').mockResolvedValue({status: 'OK'});
        create = jest.fn().mockResolvedValue(rawCredential);
        get = jest.fn().mockResolvedValue(assertionCredential);
        Object.defineProperty(navigator, 'credentials', {value: {create, get}, configurable: true});
        Object.defineProperty(window, 'PublicKeyCredential', {value: Object.assign(function PublicKeyCredential() {}, {signalUnknownCredential: jest.fn().mockResolvedValue(undefined)}), configurable: true});
    });

    afterEach(() => {
        jest.restoreAllMocks();
        Reflect.deleteProperty(window, 'PublicKeyCredential');
        document.cookie = 'MMCSRF=; expires=Thu, 01 Jan 1970 00:00:00 GMT';
    });

    test('lifts the initial loading screen, which nothing else does when LoggedIn redirects here on a fresh load', async () => {
        renderPage();

        await screen.findByRole('button', {name: 'Add passkey'});
        expect(InitialLoadingScreen.stop).toHaveBeenCalledWith('passkey_enrollment');
    });

    test('a recent login sees add, existing and skip', async () => {
        renderPage();

        expect(await screen.findByRole('button', {name: 'Add passkey'})).toBeEnabled();
        expect(existingButton()).toBeEnabled();
        expect(skipButton()).toBeEnabled();
        expect(screen.getByRole('heading', {name: 'Add a passkey'})).toBeInTheDocument();
        expect(screen.getByRole('status')).toHaveTextContent('Log in with your fingerprint');
    });

    test('skip comes first and the primary button last', async () => {
        renderPage();
        await screen.findByRole('button', {name: 'Add passkey'});

        expect(buttonNames()).toEqual(['Skip', 'I already have a passkey', 'Add passkey']);
    });

    test('the error and the buttons share one container, and the error is a danger banner', async () => {
        finishOwn.mockRejectedValue(serverError('app.passkey.ceremony_invalid.app_error', 400));
        renderPage();
        await clickAdd();

        const alert = await screen.findByRole('alert');
        const actions = alert.closest('.PasskeyEnrollmentPage__actions');
        expect(actions).not.toBeNull();
        expect(actions).toContainElement(screen.getByRole('button', {name: 'Add passkey'}));
        expect(actions).toContainElement(screen.getByRole('button', {name: 'I already have a passkey'}));
        expect(alert.querySelector('.AlertBanner.danger')).not.toBeNull();
    });

    test('a signed-out visitor goes on to the destination without the page or a session lookup', async () => {
        const {history} = renderPage(PAGE, {entities: {users: {currentUserId: ''}}});

        await waitFor(() => expect(at(history)).toBe(DEST));
        expect(addButton()).not.toBeInTheDocument();
        expect(sessions).not.toHaveBeenCalled();
    });

    test.each([
        ['a browser without WebAuthn gets the cannot-create text', () => Reflect.deleteProperty(window, 'PublicKeyCredential'), NO_WEBAUTHN],
        ['the desktop app is told to open the page in a browser', () => isDesktopAppMock.mockReturnValue(true), OPEN_IN_BROWSER],
        ['inside another site\'s frame gets the cannot-create text', () => isEmbeddedMock.mockReturnValue(true), NO_WEBAUTHN],
    ])('%s and no button', async (_name, setup, text) => {
        setup();
        renderPage();

        expect(await screen.findByText(text)).toBeInTheDocument();
        expect(await cantAddHeading()).toBeInTheDocument();
        expect(addButton()).not.toBeInTheDocument();
        expect(existingButton()).not.toBeInTheDocument();
        expect(beginOwn).not.toHaveBeenCalled();
    });

    test.each([
        ['older than 10 minutes', session({login_method: 'standard'}, 11 * 60 * 1000)],
        ['started by a passkey', session({login_method: 'passkey'})],
    ])('a session %s goes straight on to the destination and is not sent back this login', async (_name, result) => {
        sessions.mockResolvedValue(result);
        const {history} = renderPage();

        await waitFor(() => expect(at(history)).toBe(DEST));
        expect(screen.queryByRole('heading', {name: 'Add a passkey'})).not.toBeInTheDocument();
        expect(LocalStorageStore.isPasskeyPromptDue('me1', 'tok1')).toBe(false);
        expect(LocalStorageStore.isPasskeyPromptDue('me1', 'next-login')).toBe(true);
        expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
    });

    test('a failed session lookup still shows the page', async () => {
        sessions.mockRejectedValue(new Error('offline'));
        const {history} = renderPage();

        expect(await screen.findByRole('button', {name: 'Add passkey'})).toBeInTheDocument();
        expect(history.location.pathname).toBe('/login/passkey/enroll');
    });

    describe('a session lookup that has not answered after 5 seconds', () => {
        let answer: (v: unknown) => void;

        beforeEach(() => {
            jest.useFakeTimers();
            sessions.mockReturnValue(new Promise((resolve) => {
                answer = resolve;
            }));
        });

        afterEach(() => {
            jest.useRealTimers();
        });

        test('shows the page', async () => {
            renderPage();
            expect(screen.queryByRole('button', {name: 'Add passkey'})).not.toBeInTheDocument();

            act(() => {
                jest.advanceTimersByTime(5000);
            });

            expect(screen.getByRole('button', {name: 'Add passkey'})).toBeEnabled();
            expect(skipButton()).toBeEnabled();
        });

        test('ignores a "too old" answer that arrives later', async () => {
            const {history} = renderPage();
            act(() => {
                jest.advanceTimersByTime(5000);
            });

            await act(async () => {
                answer(session({login_method: 'standard'}, 11 * 60 * 1000));
            });

            expect(history.location.pathname).toBe('/login/passkey/enroll');
            expect(LocalStorageStore.isPasskeyPromptDue('me1', 'tok1')).toBe(true);
            expect(screen.getByRole('button', {name: 'Add passkey'})).toBeEnabled();
        });
    });

    describe('Add passkey', () => {
        test('records the passkey for this user and continues to the destination, query included', async () => {
            const {history} = renderPage();
            await clickAdd();

            await waitFor(() => expect(at(history)).toBe(DEST));
            expect(beginOwn).toHaveBeenCalledWith('me');
            expect(finishOwn).toHaveBeenCalledWith('me', 'cer1', expect.objectContaining({id: 'cred1'}));
            expect(isEnrolled()).toBe(true);
            expect(LocalStorageStore.isPasskeyPromptDue('u2', 'any-login')).toBe(true);
            expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
            expect(beginVerification).not.toHaveBeenCalled();
        });

        test('a device that already holds the account\'s passkey counts as enrolled and continues', async () => {
            create.mockRejectedValue(new DOMException('x', 'InvalidStateError'));
            const {history} = renderPage();
            await clickAdd();

            await waitFor(() => expect(at(history)).toBe(DEST));
            expect(isEnrolled()).toBe(true);
            expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
        });

        test('an expired ceremony says so and keeps the button', async () => {
            finishOwn.mockRejectedValue(serverError('app.passkey.ceremony_invalid.app_error', 400));
            renderPage();
            await clickAdd();

            expect(await screen.findByRole('alert')).toHaveTextContent(TOO_LONG);
            expect(addButton()).toBeInTheDocument();
        });

        test('any other error shows the server message and keeps the button', async () => {
            finishOwn.mockRejectedValue(serverError('app.passkey.limit_reached.app_error', 400, 'limit hit'));
            renderPage();
            await clickAdd();

            expect(await screen.findByRole('alert')).toHaveTextContent('limit hit');
            expect(addButton()).toBeInTheDocument();
        });

        test.each([
            'app.passkey.invalid_credential.app_error',
            'app.passkey.none_registered.app_error',
        ])('refused with %s shows the server message, not the verify wording', async (id) => {
            finishOwn.mockRejectedValue(serverError(id, 400, 'bad attestation'));
            renderPage();
            await clickAdd();

            expect(await screen.findByRole('alert')).toHaveTextContent('bad attestation');
            expect(addButton()).toBeEnabled();
            expect(existingButton()).toBeEnabled();
        });

        test('dismissing the browser prompt shows no error, keeps the button and allows another try', async () => {
            create.mockRejectedValueOnce(new DOMException('x', 'NotAllowedError'));
            const {history} = renderPage();
            await clickAdd();

            await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(addButton()).toBeEnabled());
            expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            expect(isEnrolled()).toBe(false);

            await userEvent.click(screen.getByRole('button', {name: 'Add passkey'}));
            await waitFor(() => expect(at(history)).toBe(DEST));
            expect(beginOwn).toHaveBeenCalledTimes(2);
        });

        test('disables the verify button while it runs', async () => {
            let release: (v: unknown) => void = () => {};
            create.mockReturnValueOnce(new Promise((resolve) => {
                release = resolve;
            }));
            const {history} = renderPage();
            await clickAdd();

            await waitFor(() => expect(existingButton()).toBeDisabled());
            expect(addButton()).toBeDisabled();
            expect(hasSpinner(addButton())).toBe(true);
            expect(hasSpinner(existingButton())).toBe(false);
            release(rawCredential);
            await waitFor(() => expect(at(history)).toBe(DEST));
        });

        test('refused for an old login offers "Log in again", which returns here with the destination', async () => {
            beginOwn.mockRejectedValue(serverError('app.passkey.recent_login_required.app_error', 403));
            const logout = jest.spyOn(GlobalActions, 'emitUserLoggedOutEvent').mockImplementation(() => {});
            renderPage();
            await clickAdd();

            expect(await screen.findByRole('status')).toHaveTextContent(LOG_IN_AGAIN_TEXT);
            expect(create).not.toHaveBeenCalled();
            expect(addButton()).not.toBeInTheDocument();
            expect(existingButton()).toBeEnabled();
            expect(skipButton()).toBeEnabled();
            expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            expect(buttonNames()).toEqual(['Skip', 'I already have a passkey', 'Log in again']);

            await userEvent.click(screen.getByRole('button', {name: 'Log in again'}));
            expect(logout).toHaveBeenCalledWith('/login?redirect_to=' + encodeURIComponent(`/login/passkey/enroll?redirect_to=${encodeURIComponent(DEST)}`));
        });

        test('an error that ends the page still leaves skip as the way on', async () => {
            beginOwn.mockRejectedValue(serverError('app.passkey.not_enabled.app_error', 501));
            const {history} = renderPage();
            await clickAdd();

            expect(await screen.findByRole('alert')).toHaveTextContent(UNAVAILABLE);
            expect(document.querySelector('.AlertBanner')).toBeNull();
            expect(await cantAddHeading()).toBeInTheDocument();
            expect(existingButton()).not.toBeInTheDocument();
            await userEvent.click(skipButton()!);
            expect(at(history)).toBe(DEST);
        });
    });

    describe('I already have a passkey', () => {
        test('verifies the logged-in user\'s passkey through the session endpoints, records it and continues', async () => {
            const {history} = renderPage();
            await clickExisting();

            await waitFor(() => expect(at(history)).toBe(DEST));
            expect(beginVerification).toHaveBeenCalledWith('me');
            expect(finishVerification).toHaveBeenCalledWith('me', 'ver1', expect.objectContaining({id: 'cred2'}));
            expect(isEnrolled()).toBe(true);
            expect(LocalStorageStore.isPasskeyPromptDue('u2', 'any-login')).toBe(true);
            expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
            expect(beginOwn).not.toHaveBeenCalled();
        });

        test('dismissing the browser prompt shows no error and keeps both buttons', async () => {
            get.mockRejectedValueOnce(new DOMException('x', 'NotAllowedError'));
            const {history} = renderPage();
            await clickExisting();

            await waitFor(() => expect(get).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(existingButton()).toBeEnabled());
            expect(screen.queryByRole('alert')).not.toBeInTheDocument();
            expect(addButton()).toBeEnabled();
            expect(isEnrolled()).toBe(false);
            expect(history.location.pathname).toBe('/login/passkey/enroll');
        });

        test.each([
            ['begin refuses an account with no passkey', 'begin', 'app.passkey.none_registered.app_error', 400, NONE_REGISTERED],
            ['finish refuses a passkey of another account', 'finish', 'app.passkey.invalid_credential.app_error', 401, INVALID_CREDENTIAL],
            ['the ceremony expired', 'finish', 'app.passkey.ceremony_invalid.app_error', 400, TOO_LONG],
            ['any other error', 'finish', 'app.passkey.rate_limited.app_error', 429, 'server text'],
        ])('%s: shows the message and keeps both buttons', async (_name, stage, id, status, text) => {
            (stage === 'begin' ? beginVerification : finishVerification).mockRejectedValue(serverError(id, status));
            renderPage();
            await clickExisting();

            expect(await screen.findByRole('alert')).toHaveTextContent(text);
            expect(addButton()).toBeEnabled();
            expect(existingButton()).toBeEnabled();
            expect(isEnrolled()).toBe(false);
        });

        test('says the passkey may have been copied when finish refuses it for a counter that went backwards', async () => {
            finishVerification.mockRejectedValue(serverError('app.passkey.counter_regressed.app_error', 401));
            renderPage();
            await clickExisting();

            expect(await screen.findByRole('alert')).toHaveTextContent(COUNTER_REGRESSED);
            expect(screen.queryByText('server text')).not.toBeInTheDocument();
            expect(existingButton()).toBeEnabled();
            expect(isEnrolled()).toBe(false);
        });

        test('a disabled feature ends the page with the unavailable text, leaving only skip', async () => {
            beginVerification.mockRejectedValue(serverError('app.passkey.not_enabled.app_error', 501));
            renderPage();
            await clickExisting();

            expect(await screen.findByRole('alert')).toHaveTextContent(UNAVAILABLE);
            expect(await cantAddHeading()).toBeInTheDocument();
            expect(addButton()).not.toBeInTheDocument();
            expect(existingButton()).not.toBeInTheDocument();
            expect(skipButton()).toBeEnabled();
        });

        test('works after a cancelled add', async () => {
            create.mockRejectedValueOnce(new DOMException('x', 'NotAllowedError'));
            const {history} = renderPage();
            await clickAdd();
            await waitFor(() => expect(create).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(existingButton()).toBeEnabled());

            await clickExisting();

            await waitFor(() => expect(at(history)).toBe(DEST));
            expect(beginVerification).toHaveBeenCalledWith('me');
        });

        test('both buttons are disabled while a verification runs', async () => {
            let release: (v: unknown) => void = () => {};
            get.mockReturnValueOnce(new Promise((resolve) => {
                release = resolve;
            }));
            const {history} = renderPage();
            await clickExisting();

            await waitFor(() => expect(addButton()).toBeDisabled());
            expect(existingButton()).toBeDisabled();
            expect(hasSpinner(existingButton())).toBe(true);
            expect(hasSpinner(addButton())).toBe(false);
            release(assertionCredential);
            await waitFor(() => expect(at(history)).toBe(DEST));
        });

        test('the log-in-again guidance stays beside a verify error and after a dismissed prompt', async () => {
            beginOwn.mockRejectedValue(serverError('app.passkey.recent_login_required.app_error', 403));
            beginVerification.mockRejectedValueOnce(serverError('app.passkey.none_registered.app_error', 400));
            get.mockRejectedValueOnce(new DOMException('x', 'NotAllowedError'));
            renderPage();
            await clickAdd();
            expect(await screen.findByRole('status')).toHaveTextContent(LOG_IN_AGAIN_TEXT);

            await clickExisting();
            expect(await screen.findByRole('alert')).toHaveTextContent(NONE_REGISTERED);
            expect(screen.getByRole('status')).toHaveTextContent(LOG_IN_AGAIN_TEXT);

            await clickExisting();
            await waitFor(() => expect(get).toHaveBeenCalledTimes(1));
            await waitFor(() => expect(existingButton()).toBeEnabled());
            expect(screen.getByRole('status')).toHaveTextContent(LOG_IN_AGAIN_TEXT);
            expect(addButton()).not.toBeInTheDocument();
        });
    });

    describe('Skip', () => {
        test('records the skip for this login and continues without a notice', async () => {
            const {history, store} = renderPage();
            await userEvent.click(await screen.findByRole('button', {name: 'Skip'}));

            expect(at(history)).toBe(DEST);
            expect(LocalStorageStore.isPasskeyPromptDue('me1', 'tok1')).toBe(false);
            expect(LocalStorageStore.isPasskeyPromptDue('me1', 'next-login')).toBe(true);
            expect(store.getState().views.modals.modalState.info_toast).toBeUndefined();
            expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
        });

        test('marks this login handled for the page load even when localStorage cannot record the skip', async () => {
            jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
                throw new Error('QuotaExceededError');
            });
            jest.spyOn(console, 'warn').mockImplementation(() => {});
            const {history} = renderPage();
            await userEvent.click(await screen.findByRole('button', {name: 'Skip'}));

            expect(at(history)).toBe(DEST);
            expect(LocalStorageStore.isPasskeyPromptDue('me1', 'tok1')).toBe(true);
            expect(isPasskeyEnrollmentHandled('tok1')).toBe(true);
        });

        test('stays enabled during a ceremony, and a late success records the passkey without navigating again', async () => {
            let release: (v: unknown) => void = () => {};
            create.mockReturnValueOnce(new Promise((resolve) => {
                release = resolve;
            }));
            const {history} = renderPage();
            await clickAdd();
            await waitFor(() => expect(addButton()).toBeDisabled());

            await userEvent.click(skipButton()!);
            expect(at(history)).toBe(DEST);
            history.push('/team/channels/elsewhere');

            release(rawCredential);
            await waitFor(() => expect(isEnrolled()).toBe(true));
            expect(at(history)).toBe('/team/channels/elsewhere');
        });

        test.each([
            ['absent', '/login/passkey/enroll'],
            ['another site', '/login/passkey/enroll?redirect_to=https%3A%2F%2Fevil.example'],
            ['a protocol-relative URL', '/login/passkey/enroll?redirect_to=%2F%2Fevil.example'],
        ])('a destination that is %s continues to the root', async (_name, url) => {
            const {history} = renderPage(url);
            await userEvent.click(await screen.findByRole('button', {name: 'Skip'}));

            expect(at(history)).toBe('/');
        });
    });
});
