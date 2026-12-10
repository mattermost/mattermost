// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {PendingSignInStatus} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

export const UNMASKED_SIGN_IN_REFUSALS = new Set([
    'api.user.login.provider_not_allowed.app_error',
    'api.user.login.policy_refused.app_error',
    'api.user.login.mfa_method_missing.app_error',
    'api.user.login.client_not_allowed.app_error',
    'api.user.login.session_limit_reached.app_error',
    'api.user.login.emergency.not_allowed.app_error',
    'api.channel.access.mfa_required.app_error',
]);

export function SignInRefusalBanner({errorId, message}: {errorId?: string; message?: string}) {
    if (!errorId && !message) {
        return null;
    }
    const display = (errorId && UNMASKED_SIGN_IN_REFUSALS.has(errorId) && message) ?
        message :
        (message || 'Unable to sign in. Please try again.');
    return (
        <div
            role='alert'
            className='alert alert-danger'
            data-testid='sign-in-refusal-banner'
        >
            {display}
        </div>
    );
}

export function PendingSsoSecondStep({clientToken = '', onComplete}: {clientToken?: string; onComplete: () => void}) {
    const [status, setStatus] = useState<PendingSignInStatus | null>(null);
    const [qrCode, setQrCode] = useState<string | null>(null);
    const [code, setCode] = useState('');
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        Client4.getPendingSignIn().then((st) => {
            setStatus(st);
            if (st.purpose === 'setup') {
                return Client4.generatePendingSignInMfaSecret(clientToken).then((res) => setQrCode(res.qr_code));
            }
            return undefined;
        }).catch((err: any) => setError(err?.message || 'Pending sign-in expired'));
    }, [clientToken]);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        try {
            await Client4.completePendingSignIn(code, clientToken);
            onComplete();
        } catch (err: any) {
            setError(err?.message || 'Invalid verification code');
        }
    };

    return (
        <form onSubmit={handleSubmit}>
            <h1>
                {status?.purpose === 'setup' ? (
                    <FormattedMessage
                        id='login.pending.setup_title'
                        defaultMessage='Set up authenticator app'
                    />
                ) : (
                    <FormattedMessage
                        id='login.pending.verify_title'
                        defaultMessage='Enter verification code'
                    />
                )}
            </h1>
            {qrCode && (
                <img
                    alt='Authenticator QR code'
                    src={`data:image/png;base64,${qrCode}`}
                />
            )}
            {error && <SignInRefusalBanner message={error}/>}
            <input
                aria-label='Verification code'
                type='text'
                value={code}
                onChange={(e) => setCode(e.target.value)}
            />
            <button type='submit'>{'Continue'}</button>
        </form>
    );
}

export function EmergencyLoginForm({onSuccess}: {onSuccess: () => void}) {
    const [loginId, setLoginId] = useState('');
    const [password, setPassword] = useState('');
    const [token, setToken] = useState('');
    const [error, setError] = useState<string | null>(null);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        try {
            await Client4.loginEmergency(loginId, password, token);
            onSuccess();
        } catch (err: any) {
            setError(err?.message || 'Emergency sign-in refused');
        }
    };

    return (
        <form onSubmit={handleSubmit}>
            <h1>
                <FormattedMessage
                    id='login.emergency.title'
                    defaultMessage='Emergency access sign-in'
                />
            </h1>
            {error && <SignInRefusalBanner message={error}/>}
            <input
                aria-label='Username or email'
                type='text'
                value={loginId}
                onChange={(e) => setLoginId(e.target.value)}
            />
            <input
                aria-label='Password'
                type='password'
                value={password}
                onChange={(e) => setPassword(e.target.value)}
            />
            <input
                aria-label='Authenticator code'
                type='text'
                value={token}
                onChange={(e) => setToken(e.target.value)}
            />
            <button type='submit'>{'Sign in'}</button>
        </form>
    );
}

export function EmergencySetupPage({token, onComplete}: {token: string; onComplete: () => void}) {
    const [qrCode, setQrCode] = useState<string | null>(null);
    const [confirmToken, setConfirmToken] = useState('');
    const [code, setCode] = useState('');
    const [error, setError] = useState<string | null>(null);

    useEffect(() => {
        Client4.redeemEmergencySetupLink(token).then((res) => {
            setQrCode(res.qr_code);
            setConfirmToken(res.confirm_token);
        }).catch((err: any) => setError(err?.message || 'Setup link is invalid or expired'));
    }, [token]);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        try {
            await Client4.confirmEmergencySetup(confirmToken, code);
            onComplete();
        } catch (err: any) {
            setError(err?.message || 'Could not confirm authenticator setup');
        }
    };

    return (
        <form onSubmit={handleSubmit}>
            <h1>
                <FormattedMessage
                    id='login.emergency.setup_title'
                    defaultMessage='Set up emergency authenticator app'
                />
            </h1>
            {qrCode && (
                <img
                    alt='Emergency authenticator QR code'
                    src={`data:image/png;base64,${qrCode}`}
                />
            )}
            {error && <SignInRefusalBanner message={error}/>}
            <input
                aria-label='Authenticator code'
                type='text'
                value={code}
                onChange={(e) => setCode(e.target.value)}
            />
            <button type='submit'>{'Confirm setup'}</button>
        </form>
    );
}
