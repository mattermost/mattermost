// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import type {StatusOK} from '@mattermost/types/client4';
import type {MobileQRLoginToken} from '@mattermost/types/users';

import {Client4} from 'mattermost-redux/client';

import {mobileQRLoginRedeemed} from 'actions/views/mobile_qr_login';

import {act, fireEvent, renderWithContext, screen} from 'tests/react_testing_utils';
import {ModalIdentifiers} from 'utils/constants';

import MobileQRLoginModal from './mobile_qr_login_modal';

describe('MobileQRLoginModal', () => {
    const NOW = 1_700_000_000_000;
    const SOURCE_SESSION_ID = 'source_session';

    const makeToken = (qrCode: string, ttlSeconds: number): MobileQRLoginToken => ({
        link: `mattermost://example.com/login/mobile_qr?t=${qrCode}`,
        qr_code: qrCode,
        expires_at: Date.now() + (ttlSeconds * 1000),
        session_id: SOURCE_SESSION_ID,
    });

    beforeEach(() => {
        jest.useFakeTimers();
        jest.setSystemTime(NOW);
    });

    afterEach(() => {
        jest.useRealTimers();
        jest.restoreAllMocks();
    });

    const flush = () => act(async () => {
        await jest.advanceTimersByTimeAsync(0);
    });

    test('shows a loading state, then the QR code, instructions and countdown', async () => {
        let resolve: (token: MobileQRLoginToken) => void = () => {};
        jest.spyOn(Client4, 'createMobileQRLoginToken').mockReturnValue(new Promise((r) => {
            resolve = r;
        }));

        renderWithContext(<MobileQRLoginModal/>);

        expect(screen.getByText('Generating code…')).toBeInTheDocument();
        expect(screen.queryByRole('img')).not.toBeInTheDocument();

        await act(async () => {
            resolve(makeToken('QRDATA', 90));
        });

        const image = screen.getByRole('img', {name: 'QR code to sign in to the Mattermost mobile app'});
        expect(image).toHaveAttribute('src', 'data:image/png;base64,QRDATA');
        expect(screen.getByText(/The code works once and expires in 90 seconds/)).toBeInTheDocument();
        expect(screen.getByText('Expires in 1:30')).toBeInTheDocument();
        expect(Client4.createMobileQRLoginToken).toHaveBeenCalledTimes(1);
    });

    test('counts down each second without using a live region', async () => {
        jest.spyOn(Client4, 'createMobileQRLoginToken').mockResolvedValue(makeToken('QRDATA', 90));

        renderWithContext(<MobileQRLoginModal/>);
        await flush();

        const countdown = screen.getByText('Expires in 1:30');
        expect(countdown.closest('[aria-live]')).toBeNull();
        expect(countdown.closest('[role="status"]')).toBeNull();

        await act(async () => {
            jest.advanceTimersByTime(5000);
        });

        expect(screen.getByText('Expires in 1:25')).toBeInTheDocument();
    });

    test('hides the QR code when expired and generates a new one on request', async () => {
        const createToken = jest.spyOn(Client4, 'createMobileQRLoginToken').
            mockImplementationOnce(async () => makeToken('FIRST', 60)).
            mockImplementationOnce(async () => makeToken('SECOND', 60));

        renderWithContext(<MobileQRLoginModal/>);
        await flush();

        expect(screen.getByRole('img')).toHaveAttribute('src', 'data:image/png;base64,FIRST');

        await act(async () => {
            jest.advanceTimersByTime(60_000);
        });

        expect(screen.queryByRole('img')).not.toBeInTheDocument();
        expect(screen.getByRole('status')).toHaveTextContent('This code has expired.');
        expect(screen.queryByText(/Expires in/)).not.toBeInTheDocument();

        fireEvent.click(screen.getByRole('button', {name: 'Generate new code'}));
        await flush();

        expect(createToken).toHaveBeenCalledTimes(2);
        expect(screen.getByRole('img')).toHaveAttribute('src', 'data:image/png;base64,SECOND');
        expect(screen.queryByText('This code has expired.')).not.toBeInTheDocument();
    });

    test('shows a session error without a retry button on 403', async () => {
        jest.spyOn(Client4, 'createMobileQRLoginToken').mockRejectedValue({
            status_code: 403,
            server_error_id: 'api.user.mobile_qr_login.session_not_allowed.app_error',
            message: 'forbidden',
        });

        renderWithContext(<MobileQRLoginModal/>);
        await flush();

        expect(screen.getByRole('alert')).toHaveTextContent("You can't create a sign-in code from this session.");
        expect(screen.queryByRole('button', {name: 'Try again'})).not.toBeInTheDocument();
        expect(screen.queryByRole('img')).not.toBeInTheDocument();
    });

    test('shows a generic error with a retry button for other failures', async () => {
        const createToken = jest.spyOn(Client4, 'createMobileQRLoginToken').
            mockRejectedValueOnce({status_code: 500, message: 'boom'}).
            mockResolvedValueOnce(makeToken('RETRY', 90));

        renderWithContext(<MobileQRLoginModal/>);
        await flush();

        expect(screen.getByRole('alert')).toHaveTextContent("We couldn't generate a sign-in code. Try again.");

        fireEvent.click(screen.getByRole('button', {name: 'Try again'}));
        await flush();

        expect(createToken).toHaveBeenCalledTimes(2);
        expect(screen.getByRole('img')).toHaveAttribute('src', 'data:image/png;base64,RETRY');
    });

    test('clears its timer on unmount', async () => {
        jest.spyOn(Client4, 'createMobileQRLoginToken').mockResolvedValue(makeToken('QRDATA', 90));

        const setIntervalSpy = jest.spyOn(global, 'setInterval');
        const clearIntervalSpy = jest.spyOn(global, 'clearInterval');

        const {unmount} = renderWithContext(<MobileQRLoginModal/>);
        await flush();

        expect(setIntervalSpy).toHaveBeenCalled();
        const intervalId = setIntervalSpy.mock.results[setIntervalSpy.mock.results.length - 1].value;
        expect(clearIntervalSpy).not.toHaveBeenCalledWith(intervalId);

        unmount();

        expect(clearIntervalSpy).toHaveBeenCalledWith(intervalId);
    });

    describe('after the code is redeemed', () => {
        const redeemed = {sourceSessionId: SOURCE_SESSION_ID, sessionId: 'new_session', platform: 'iPhone', os: 'iOS 18'};

        const renderRedeemed = async (event: Partial<typeof redeemed> = {}) => {
            jest.spyOn(Client4, 'createMobileQRLoginToken').mockResolvedValue(makeToken('QRDATA', 90));

            const result = renderWithContext(<MobileQRLoginModal/>, {
                entities: {users: {currentUserId: 'user1'}},
                views: {modals: {modalState: {[ModalIdentifiers.MOBILE_QR_LOGIN]: {open: true}}}},
            });
            await flush();

            await act(async () => {
                result.store.dispatch(mobileQRLoginRedeemed({...redeemed, ...event}));
            });
            return result;
        };

        test('replaces the QR code with a success message instead of closing', async () => {
            await renderRedeemed();

            expect(screen.getByRole('status')).toHaveTextContent('Signed in on iPhone (iOS 18) just now.');
            expect(screen.queryByRole('img')).not.toBeInTheDocument();
            expect(screen.queryByText(/Expires in/)).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Not you? Sign out that device'})).toBeEnabled();
            expect(screen.getByRole('button', {name: 'Done'})).toBeInTheDocument();
        });

        test('ignores an event for a different source session', async () => {
            const {store} = await renderRedeemed({sourceSessionId: 'another_session'});

            expect(store.getState().views.mobileQRLogin.redeemed?.sourceSessionId).toBe('another_session');
            expect(screen.getByRole('img')).toBeInTheDocument();
            expect(screen.queryByText(/Signed in on/)).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Not you? Sign out that device'})).not.toBeInTheDocument();
            expect(screen.queryByRole('button', {name: 'Done'})).not.toBeInTheDocument();
        });

        test('keeps the source session after generating a new code', async () => {
            const createToken = jest.spyOn(Client4, 'createMobileQRLoginToken').
                mockResolvedValueOnce(makeToken('FIRST', 60)).
                mockResolvedValueOnce(makeToken('SECOND', 60));
            const result = renderWithContext(<MobileQRLoginModal/>, {entities: {users: {currentUserId: 'user1'}}});
            await flush();
            await act(async () => {
                jest.advanceTimersByTime(60_000);
            });
            fireEvent.click(screen.getByRole('button', {name: 'Generate new code'}));
            await flush();
            expect(createToken).toHaveBeenCalledTimes(2);

            await act(async () => {
                result.store.dispatch(mobileQRLoginRedeemed({...redeemed, sessionId: 'new_session'}));
            });

            expect(screen.getByRole('status')).toHaveTextContent('Signed in on iPhone (iOS 18) just now.');
        });

        test.each([
            ['only the platform', {platform: 'iPhone', os: ''}, 'Signed in on iPhone just now.'],
            ['only the OS', {platform: '', os: 'iOS 18'}, 'Signed in on iOS 18 just now.'],
            ['the same platform and OS', {platform: 'Android', os: 'Android'}, 'Signed in on Android just now.'],
            ['neither', {platform: '', os: ''}, 'Signed in on a mobile device just now.'],
        ])('handles an event with %s', async (_name, event, message) => {
            await renderRedeemed(event);

            expect(screen.getByRole('status')).toHaveTextContent(message);
        });

        test('Done closes the modal', async () => {
            const {store} = await renderRedeemed();

            fireEvent.click(screen.getByRole('button', {name: 'Done'}));

            expect(store.getState().views.modals.modalState[ModalIdentifiers.MOBILE_QR_LOGIN]).toBeUndefined();
            expect(store.getState().views.mobileQRLogin.redeemed).toBeNull();
        });

        test('signs out the new device and confirms it', async () => {
            let resolve: (value: StatusOK) => void = () => {};
            const revoke = jest.spyOn(Client4, 'revokeSession').mockReturnValue(new Promise<StatusOK>((r) => {
                resolve = r;
            }));
            await renderRedeemed();

            fireEvent.click(screen.getByRole('button', {name: 'Not you? Sign out that device'}));
            await flush();

            expect(revoke).toHaveBeenCalledTimes(1);
            expect(revoke).toHaveBeenCalledWith('user1', 'new_session');
            expect(screen.getByRole('button', {name: /Not you\? Sign out that device/})).toBeDisabled();

            await act(async () => {
                resolve({status: 'OK'});
            });

            expect(screen.getByText('Device signed out.')).toBeInTheDocument();
            expect(screen.queryByRole('button', {name: /Sign out that device/})).not.toBeInTheDocument();
        });

        test('shows an error and allows retrying when signing out fails', async () => {
            const revoke = jest.spyOn(Client4, 'revokeSession').
                mockRejectedValueOnce({status_code: 500, message: 'boom'}).
                mockResolvedValueOnce({status: 'OK'});
            await renderRedeemed();

            fireEvent.click(screen.getByRole('button', {name: 'Not you? Sign out that device'}));
            await flush();

            expect(screen.getByRole('alert')).toHaveTextContent("Couldn't sign out that device. Try again from Profile > Security > View and Log Out of Active Sessions.");
            expect(screen.queryByText('Device signed out.')).not.toBeInTheDocument();
            expect(screen.getByRole('button', {name: 'Not you? Sign out that device'})).toBeEnabled();

            fireEvent.click(screen.getByRole('button', {name: 'Not you? Sign out that device'}));
            await flush();

            expect(revoke).toHaveBeenCalledTimes(2);
            expect(screen.getByText('Device signed out.')).toBeInTheDocument();
            expect(screen.queryByRole('alert')).not.toBeInTheDocument();
        });
    });
});
