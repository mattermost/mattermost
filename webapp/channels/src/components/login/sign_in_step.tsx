// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import type {ReactNode} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {TextInput} from '@mattermost/compass-ui/components/text-input';

import ShieldWithCheckmarkSVG from 'components/common/svg_images_components/shield_with_checkmark_svg';
import ColumnLayout from 'components/header_footer_route/content_layouts/column';

import './sign_in_step.scss';

type Props = {
    title: ReactNode;
    message: ReactNode;
    error?: string;
    submitLabel?: ReactNode;
    submitDisabled?: boolean;
    onSubmit?: () => void;
    children?: ReactNode;
};

export default function SignInStep({title, message, error, submitLabel, submitDisabled, onSubmit, children}: Props) {
    return (
        <ColumnLayout
            title={title}
            message={message}
            SVGElement={<ShieldWithCheckmarkSVG/>}
            extraContent={(
                <form
                    className='SignInStep'
                    onSubmit={(e) => {
                        e.preventDefault();
                        onSubmit?.();
                    }}
                >
                    {error && (
                        <div
                            role='alert'
                            className='alert alert-danger'
                        >
                            {error}
                        </div>
                    )}
                    {children}
                    {onSubmit && (
                        <Button
                            type='submit'
                            size='large'
                            disabled={submitDisabled}
                        >
                            {submitLabel}
                        </Button>
                    )}
                </form>
            )}
        />
    );
}

export function CodeInput({value, autoFocus, onChange}: {value: string; autoFocus?: boolean; onChange: (value: string) => void}) {
    return (
        <TextInput
            label={
                <FormattedMessage
                    id='login.step.code'
                    defaultMessage='Authenticator code'
                />
            }
            size='large'
            inputMode='numeric'
            autoComplete='one-time-code'
            autoFocus={autoFocus}
            value={value}
            onChange={(e) => onChange(e.target.value.replace(/\s/g, ''))}
        />
    );
}

export function AuthenticatorSecret({qrCode, secret}: {qrCode: string; secret: string}) {
    const {formatMessage} = useIntl();
    return (
        <div className='SignInStep__secret'>
            <img
                alt={formatMessage({id: 'login.step.qr_code', defaultMessage: 'QR code for your authenticator app'})}
                src={`data:image/png;base64,${qrCode}`}
            />
            <p>
                <FormattedMessage
                    id='login.step.secret'
                    defaultMessage='Or enter this key: {secret}'
                    values={{secret: <code>{secret}</code>}}
                />
            </p>
        </div>
    );
}
