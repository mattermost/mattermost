// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {FormattedMessage} from 'react-intl';

import ConfirmModal from 'components/confirm_modal';

import BooleanSetting from './boolean_setting';

type Props = {
    id: string;
    label: React.ReactNode;
    helpText: React.ReactNode;
    value: boolean;
    onChange: (id: string, value: boolean, confirm?: boolean, doSubmit?: boolean) => void;
    cancelSubmit: () => void;
    disabled?: boolean;
    setByEnv: boolean;
    showConfirm: boolean;
};

// onChange's third argument tells SchemaAdminSettings to open this modal at Save instead of saving,
// so choosing true asks first and Cancel leaves the page unsaved.
const CustomEnablePasskeyLoginSetting = ({
    id,
    label,
    helpText,
    value,
    onChange,
    cancelSubmit,
    disabled,
    setByEnv,
    showConfirm,
}: Props) => {
    const handleChange = useCallback((targetId: string, newValue: boolean) => {
        onChange(targetId, newValue, newValue);
    }, [onChange]);

    const handleConfirm = useCallback(() => {
        onChange(id, true, false, true);
    }, [onChange, id]);

    return (
        <>
            <BooleanSetting
                id={id}
                value={value}
                label={label}
                helpText={helpText}
                setByEnv={setByEnv}
                onChange={handleChange}
                disabled={disabled}
            />
            <ConfirmModal
                show={showConfirm && value}
                title={
                    <FormattedMessage
                        id='admin.passkeys.loginConfirmTitle'
                        defaultMessage='Save and turn on passkey login?'
                        description="Title of the confirmation shown when an admin saves 'Enable passkey login' as true in the System Console."
                    />
                }
                message={
                    <FormattedMessage
                        id='admin.passkeys.loginConfirmMessage'
                        defaultMessage="While it's on, your identity provider's checks and policies are skipped for passkey logins. Users disabled in the identity provider but still active in Mattermost can log in with a passkey."
                        description="Body of the confirmation shown before saving 'Enable passkey login' as true: what turning on passkey login bypasses. 'Identity provider' is the SSO service (for example Microsoft Entra) users normally log in with."
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='admin.passkeys.loginConfirmButton'
                        defaultMessage='Turn on passkey login'
                        description="Confirm button of the dialog shown before saving 'Enable passkey login' as true."
                    />
                }
                onConfirm={handleConfirm}
                onCancel={cancelSubmit}
            />
        </>
    );
};

export default CustomEnablePasskeyLoginSetting;
