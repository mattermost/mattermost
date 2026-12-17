// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {defineMessage, FormattedMessage, useIntl} from 'react-intl';
import {useSelector, useStore} from 'react-redux';

import {SectionNotice} from '@mattermost/compass-ui/components/section-notice';
import type {AdminConfig} from '@mattermost/types/config';

import {Client4} from 'mattermost-redux/client';
import {Permissions} from 'mattermost-redux/constants';
import {getConfig} from 'mattermost-redux/selectors/entities/admin';
import {haveISystemPermission} from 'mattermost-redux/selectors/entities/roles';

import ConfirmModal from 'components/confirm_modal';

import type {GlobalState} from 'types/store';

import BooleanSetting from './boolean_setting';

type SaveAction = () => Promise<{error?: {message?: string}}>;

const logOutFailedNoReason = defineMessage({
    id: 'admin.passkeys.logOutFailedNoReason',
    defaultMessage: 'Logging out passkey sessions failed. Try again, or use mmctl user revoke-passkey-sessions.',
    description: "Shown in the System Console after saving 'Enable passkey login' as false with the log-out option ticked, when ending the passkey sessions failed; it says nothing about whether the setting itself was saved. The server gave no reason.",
});

type Props = {
    id: string;
    label: React.ReactNode;
    helpText: React.ReactNode;
    value: boolean;
    config: AdminConfig;
    onChange: (id: string, value: boolean, confirm?: boolean, doSubmit?: boolean) => void;
    cancelSubmit: () => void;
    registerSaveAction: (saveAction: SaveAction) => void;
    unRegisterSaveAction: (saveAction: SaveAction) => void;
    disabled?: boolean;
    setByEnv: boolean;
    showConfirm: boolean;
};

// onChange's third argument tells SchemaAdminSettings to open a confirm modal at Save instead of
// saving, so a save that turns it on or off asks first and Cancel leaves the page unsaved. Logging
// out passkey sessions, offered when turning it off, is a save action because those run after
// patchConfig, once passkey login is off and those users can't log straight back in with a passkey.
const CustomEnablePasskeyLoginSetting = ({
    id,
    label,
    helpText,
    value,
    config,
    onChange,
    cancelSubmit,
    registerSaveAction,
    unRegisterSaveAction,
    disabled,
    setByEnv,
    showConfirm,
}: Props) => {
    const {formatMessage} = useIntl();
    const store = useStore<GlobalState>();
    const savedValue = Boolean(config.ServiceSettings?.EnablePasskeyLogin);
    const revokeOnSave = useRef(false);

    // Write access to this page can be granted to other system roles, but the revoke endpoint
    // requires manage_system.
    const canLogOutPasskeySessions = useSelector((state: GlobalState) => haveISystemPermission(state, {permission: Permissions.MANAGE_SYSTEM}));

    // ConfirmModal keeps its checkbox state while mounted, so the turn-off modal is remounted after
    // it closes; otherwise a later turn-off would open with logging everyone out already ticked.
    const [offConfirmKey, setOffConfirmKey] = useState(0);

    // SchemaAdminSettings doesn't show a save action's error message, so this component does.
    const [revokeError, setRevokeError] = useState<string | null>(null);

    useEffect(() => {
        const saveAction: SaveAction = async () => {
            setRevokeError(null);
            if (!revokeOnSave.current) {
                return {};
            }

            revokeOnSave.current = false;

            // Save actions run even when patchConfig fails. A successful patchConfig has already put the
            // saved config in the store, so login still on there means the save failed: drop the log-out,
            // since SchemaAdminSettings closes the confirmation and the next save wouldn't ask again.
            if (getConfig(store.getState()).ServiceSettings?.EnablePasskeyLogin) {
                return {};
            }

            try {
                await Client4.revokePasskeySessions();
                return {};
            } catch (err) {
                const message = err.message ?? '';
                setRevokeError(message.replace(/\.$/, ''));

                // SchemaAdminSettings treats an error with an empty message as a successful save.
                return {error: {message: message || formatMessage(logOutFailedNoReason)}};
            }
        };
        registerSaveAction(saveAction);
        return () => unRegisterSaveAction(saveAction);
    }, [registerSaveAction, unRegisterSaveAction, formatMessage, store]);

    const handleChange = useCallback((targetId: string, newValue: boolean) => {
        onChange(targetId, newValue, newValue !== savedValue);
    }, [onChange, savedValue]);

    const handleConfirm = useCallback(() => {
        onChange(id, value, false, true);
    }, [onChange, id, value]);

    const handleOffConfirm = useCallback((logOutPasskeySessions: boolean) => {
        revokeOnSave.current = logOutPasskeySessions;
        onChange(id, value, false, true);
    }, [onChange, id, value]);

    const handleOffExited = useCallback(() => setOffConfirmKey((key) => key + 1), []);

    const handleLogOutTicked = useCallback((checked: boolean) => {
        if (checked) {
            setRevokeError(null);
        }
    }, []);

    const revokeErrorNotice = revokeError !== null && (
        <SectionNotice
            type='danger'
            title={revokeError ? (
                <FormattedMessage
                    id='admin.passkeys.logOutFailed'
                    defaultMessage='Logging out passkey sessions failed: {error}. Try again, or use mmctl user revoke-passkey-sessions.'
                    description="Shown in the System Console after saving 'Enable passkey login' as false with the log-out option ticked, when ending the passkey sessions failed; it says nothing about whether the setting itself was saved. {error} is the server's error message, without a final period."
                    values={{error: revokeError}}
                />
            ) : (
                <FormattedMessage {...logOutFailedNoReason}/>
            )}
        />
    );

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
            {revokeErrorNotice}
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
            <ConfirmModal
                key={offConfirmKey}
                show={showConfirm && !value}
                title={
                    <FormattedMessage
                        id='admin.passkeys.loginOffConfirmTitle'
                        defaultMessage='Save and turn off passkey login?'
                        description="Title of the confirmation shown when an admin saves 'Enable passkey login' as false in the System Console while it is saved as true."
                    />
                }
                message={
                    <>
                        <FormattedMessage
                            id='admin.passkeys.loginOffConfirmMessage'
                            defaultMessage='New passkey logins stop. Users already logged in with a passkey stay logged in until their session ends.'
                            description="Body of the confirmation shown before saving 'Enable passkey login' as false: saving it only stops new passkey logins; sessions already started with a passkey keep running unless the admin ticks the option below the message."
                        />
                        {revokeErrorNotice}
                    </>
                }
                showCheckbox={canLogOutPasskeySessions}
                checkboxText={
                    <FormattedMessage
                        id='admin.passkeys.loginOffConfirmLogOut'
                        defaultMessage='Also log out everyone who logged in with a passkey, including you if you did'
                        description="Checkbox in the confirmation shown before saving 'Enable passkey login' as false. When ticked, saving also ends every session that was started with a passkey, including the admin's own if they logged in with a passkey, so those users need their usual login (password or SSO) to get back in."
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='admin.passkeys.loginOffConfirmButton'
                        defaultMessage='Turn off passkey login'
                        description="Confirm button of the dialog shown before saving 'Enable passkey login' as false."
                    />
                }
                onConfirm={handleOffConfirm}
                onCancel={cancelSubmit}
                onCheckboxChange={handleLogOutTicked}
                onExited={handleOffExited}
            />
        </>
    );
};

export default CustomEnablePasskeyLoginSetting;
