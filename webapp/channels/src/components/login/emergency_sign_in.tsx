// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {PasswordInput} from '@mattermost/compass-ui/components/password-input';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import {Client4} from 'mattermost-redux/client';

import {navigateTo} from 'utils/browser_utils';

import SignInStep, {CodeInput} from './sign_in_step';

export default function EmergencySignIn() {
    const {formatMessage} = useIntl();
    const [loginId, setLoginId] = useState('');
    const [password, setPassword] = useState('');
    const [code, setCode] = useState('');
    const [saving, setSaving] = useState(false);
    const [error, setError] = useState('');

    const handleSubmit = async () => {
        setSaving(true);
        setError('');
        try {
            await Client4.loginEmergency(loginId.trim(), password, code);
            navigateTo(`${window.basename || ''}/`);
        } catch (err: any) {
            setError(err?.message || formatMessage({id: 'login.emergency.failed', defaultMessage: 'The sign-in was refused.'}));
            setCode('');
            setSaving(false);
        }
    };

    return (
        <SignInStep
            title={
                <FormattedMessage
                    id='login.emergency.title'
                    defaultMessage='Emergency access sign-in'
                />
            }
            message={
                <FormattedMessage
                    id='login.emergency.message'
                    defaultMessage='Only for accounts named for emergency access. Every use is recorded and reported to system admins.'
                />
            }
            error={error}
            submitLabel={
                <FormattedMessage
                    id='login.emergency.submit'
                    defaultMessage='Sign in'
                />
            }
            submitDisabled={!loginId.trim() || !password || !code || saving}
            onSubmit={handleSubmit}
        >
            <TextInput
                label={
                    <FormattedMessage
                        id='login.emergency.login_id'
                        defaultMessage='Username or email'
                    />
                }
                size='large'
                autoComplete='username'
                autoFocus={true}
                value={loginId}
                onChange={(e) => setLoginId(e.target.value)}
            />
            <PasswordInput
                label={
                    <FormattedMessage
                        id='login.emergency.password'
                        defaultMessage='Password'
                    />
                }
                size='large'
                autoComplete='current-password'
                showPasswordLabel={formatMessage({id: 'login.emergency.show_password', defaultMessage: 'Show password'})}
                hidePasswordLabel={formatMessage({id: 'login.emergency.hide_password', defaultMessage: 'Hide password'})}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
            />
            <CodeInput
                value={code}
                onChange={setCode}
            />
        </SignInStep>
    );
}
