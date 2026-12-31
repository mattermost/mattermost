// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import type {PendingSignInStatus} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import {navigateTo} from 'utils/browser_utils';

import SignInStep, {AuthenticatorSecret, CodeInput} from './sign_in_step';
import {useUrlSecret} from './use_url_secret';

// Finishes a single sign-on sign-in that still owes a second step.
export default function SecondStep() {
    const {formatMessage} = useIntl();
    const clientToken = useUrlSecret('client_token');
    const [status, setStatus] = useState<PendingSignInStatus | null>(null);
    const [setup, setSetup] = useState<{secret: string; qr_code: string} | null>(null);
    const [code, setCode] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');

    useEffect(() => {
        const load = async () => {
            try {
                const pending = await Client4.getPendingSignIn();
                if (pending.purpose === 'setup') {
                    setSetup(await Client4.generatePendingSignInMfaSecret(clientToken));
                }
                setStatus(pending);
            } catch (err: any) {
                setError(err?.message || formatMessage({id: 'login.second_step.expired', defaultMessage: 'This sign-in has expired. Sign in again.'}));
            }
        };
        load();
    }, [clientToken, formatMessage]);

    const handleSubmit = async () => {
        setSaving(true);
        setError('');
        try {
            const {redirect_url: redirectUrl} = await Client4.completePendingSignIn(code, clientToken);
            navigateTo(redirectUrl);
        } catch (err: any) {
            setError(err?.message || formatMessage({id: 'login.second_step.failed', defaultMessage: 'The code could not be checked. Try again.'}));
            setSaving(false);
        }
    };

    return (
        <SignInStep
            title={setup ? (
                <FormattedMessage
                    id='login.second_step.setup_title'
                    defaultMessage='Set up an authenticator app'
                />
            ) : (
                <FormattedMessage
                    id='login.second_step.title'
                    defaultMessage='Enter your authenticator code'
                />
            )}
            message={setup ? (
                <FormattedMessage
                    id='login.second_step.setup_message'
                    defaultMessage='Your sign-in needs a second step. Scan the QR code with an authenticator app, then enter the code it shows.'
                />
            ) : (
                <FormattedMessage
                    id='login.second_step.message'
                    defaultMessage='To finish signing in, enter the code from your authenticator app.'
                />
            )}
            error={error}
            submitLabel={
                <FormattedMessage
                    id='login.second_step.submit'
                    defaultMessage='Continue'
                />
            }
            submitDisabled={!code || saving}
            onSubmit={status ? handleSubmit : undefined}
        >
            {setup && (
                <AuthenticatorSecret
                    qrCode={setup.qr_code}
                    secret={setup.secret}
                />
            )}
            {status && (
                <CodeInput
                    value={code}
                    autoFocus={true}
                    onChange={setCode}
                />
            )}
            {error && (
                <Link to='/login'>
                    <FormattedMessage
                        id='login.second_step.start_over'
                        defaultMessage='Back to sign-in'
                    />
                </Link>
            )}
        </SignInStep>
    );
}
