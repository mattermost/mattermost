// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {Link} from 'react-router-dom';

import type {EmergencySetupStart} from '@mattermost/types/authentication_policies';

import {Client4} from 'mattermost-redux/client';

import SignInStep, {AuthenticatorSecret, CodeInput} from './sign_in_step';
import {useUrlSecret} from './use_url_secret';

// Sets up an authenticator app from a one-time link. The link is used only
// when the person asks for it, so opening the page alone does not spend it.
export default function EmergencySetup() {
    const {formatMessage} = useIntl();
    const token = useUrlSecret('token');
    const [setup, setSetup] = useState<EmergencySetupStart | null>(null);
    const [done, setDone] = useState(false);
    const [code, setCode] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');

    const run = async (step: () => Promise<void>, fallback: string) => {
        setSaving(true);
        setError('');
        try {
            await step();
        } catch (err: any) {
            setError(err?.message || fallback);
        } finally {
            setSaving(false);
        }
    };

    const start = () => run(
        async () => setSetup(await Client4.redeemEmergencySetupLink(token)),
        formatMessage({id: 'login.emergency_setup.invalid', defaultMessage: 'This setup link is not valid or has expired.'}),
    );

    const confirm = () => run(
        async () => {
            await Client4.confirmEmergencySetup(setup!.confirm_token, code);
            setDone(true);
        },
        formatMessage({id: 'login.emergency_setup.failed', defaultMessage: 'The code could not be checked. Try again.'}),
    );

    if (done) {
        return (
            <SignInStep
                title={
                    <FormattedMessage
                        id='login.emergency_setup.done_title'
                        defaultMessage='Authenticator app set up'
                    />
                }
                message={
                    <FormattedMessage
                        id='login.emergency_setup.done_message'
                        defaultMessage='This account can now use emergency access with its password and a code from the app.'
                    />
                }
            >
                <Link to='/login/emergency'>
                    <FormattedMessage
                        id='login.emergency_setup.sign_in'
                        defaultMessage='Go to emergency access sign-in'
                    />
                </Link>
            </SignInStep>
        );
    }

    return (
        <SignInStep
            title={
                <FormattedMessage
                    id='login.emergency_setup.title'
                    defaultMessage='Set up emergency access'
                />
            }
            message={setup ? (
                <FormattedMessage
                    id='login.emergency_setup.message'
                    defaultMessage='Scan the QR code with an authenticator app, then enter the code it shows.'
                />
            ) : (
                <FormattedMessage
                    id='login.emergency_setup.start_message'
                    defaultMessage='This link sets up the authenticator app of an emergency access account. It works once, so have the app ready.'
                />
            )}
            error={error}
            submitLabel={setup ? (
                <FormattedMessage
                    id='login.emergency_setup.confirm'
                    defaultMessage='Confirm'
                />
            ) : (
                <FormattedMessage
                    id='login.emergency_setup.start'
                    defaultMessage='Start setup'
                />
            )}
            submitDisabled={saving || (setup ? !code : !token)}
            onSubmit={setup ? confirm : start}
        >
            {setup && (
                <>
                    <AuthenticatorSecret
                        qrCode={setup.qr_code}
                        secret={setup.secret}
                    />
                    <CodeInput
                        value={code}
                        autoFocus={true}
                        onChange={setCode}
                    />
                </>
            )}
        </SignInStep>
    );
}
