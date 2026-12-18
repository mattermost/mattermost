// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {FormattedDate, FormattedMessage, defineMessages, useIntl} from 'react-intl';
import {useLocation} from 'react-router-dom';

import {Button} from '@mattermost/compass-ui/components/button';
import {GenericModal} from '@mattermost/components';
import {isDesktopApp} from '@mattermost/shared/utils/user_agent';
import type {Passkey} from '@mattermost/types/passkeys';

import {Client4} from 'mattermost-redux/client';

import {emitUserLoggedOutEvent} from 'actions/global_actions';
import LocalStorageStore from 'stores/local_storage_store';

import SettingItemMax from 'components/setting_item_max';
import SettingItemMin from 'components/setting_item_min';
import type SettingItemMinComponent from 'components/setting_item_min';

import {isEmbedded} from 'utils/embed';
import {createPasskey, currentSessionCanAddPasskey, signalAcceptedPasskeys, signalUnknownPasskey} from 'utils/passkeys';
import {isPasskeySession} from 'utils/route';

const SECTION_PASSKEYS = 'passkeys';
const MAX_PASSKEYS = 10;
const MAX_NAME_LENGTH = 64;

// The server derives the RP ID from the Site URL host and refuses ceremonies from any other origin, so it equals the
// hostname wherever passkeys work.
const rpId = () => window.location.hostname;

const messages = defineMessages({
    count: {
        id: 'user.settings.passkeys.count',
        defaultMessage: '{count, plural, =0 {No passkeys} one {# passkey} other {# passkeys}}',
        description: 'Summary under the Passkeys heading in Profile > Security when the section is collapsed; {count} is how many passkeys the user has.',
    },
    logInAgainHint: {
        id: 'user.settings.passkeys.logInAgainHint',
        defaultMessage: 'To add a passkey, log in again first.',
        description: 'Shown in place of the add-passkey controls when the current session is too old, or the server refused an add for that reason, to say the user must log in again before adding a passkey.',
    },
    passkeySessionHint: {
        id: 'user.settings.passkeys.passkeySessionHint',
        defaultMessage: 'You logged in with a passkey. To add a passkey, log out and log in with your password or single sign-on.',
        description: 'Shown in place of the add-passkey controls when the current session started with a passkey, which cannot be used to add another one.',
    },
    alreadyOnDevice: {
        id: 'user.settings.passkeys.alreadyOnDevice',
        defaultMessage: 'This device already has a passkey for your account.',
        description: 'Error shown when the browser reports that the chosen authenticator already holds a passkey for this account.',
    },
    nameLabel: {
        id: 'user.settings.passkeys.nameLabel',
        defaultMessage: 'Passkey name',
        description: 'Accessible name of the text field that renames a passkey on its row in the passkey list.',
    },
    nameRequired: {
        id: 'user.settings.passkeys.nameRequired',
        defaultMessage: 'Enter a name.',
        description: 'Error under the passkey name field when the user tries to save an empty name.',
    },
    renameLabel: {
        id: 'user.settings.passkeys.renameLabel',
        defaultMessage: 'Rename passkey {name}',
        description: 'Accessible name of the Rename button on one row of the passkey list; {name} is the passkey\'s current name.',
    },
    deleteLabel: {
        id: 'user.settings.passkeys.deleteLabel',
        defaultMessage: 'Delete passkey {name}',
        description: 'Accessible name of the Delete button on one row of the passkey list; {name} is the passkey name the user gave it.',
    },
});

const Day = ({value}: {value: number}) => (
    <FormattedDate
        value={value}
        year='numeric'
        month='short'
        day='numeric'
    />
);

type Props = {
    visible: boolean;
    canAddPasskey: boolean;
    active: boolean;
    areAllSectionsInactive: boolean;
    updateSection: (section: string) => void;
};

export default function PasskeySection({visible, canAddPasskey, active, areAllSectionsInactive, updateSection}: Props) {
    const {formatMessage} = useIntl();
    const {pathname} = useLocation();
    const minRef = useRef<SettingItemMinComponent>(null);
    const wasActive = useRef(active);
    const [passkeys, setPasskeys] = useState<Passkey[]>([]);
    const [loadFailed, setLoadFailed] = useState(false);
    const [serverError, setServerError] = useState<string | null>(null);
    const [toDelete, setToDelete] = useState<Passkey | null>(null);

    // Separate from toDelete so the dialog keeps the passkey's name while it fades out.
    const [showDelete, setShowDelete] = useState(false);

    // Fixed when the dialog opens, so the reload after the delete cannot change the text as it fades out.
    const [deletingLast, setDeletingLast] = useState(false);
    const [adding, setAdding] = useState(false);
    const [renamingId, setRenamingId] = useState<string | null>(null);
    const [newName, setNewName] = useState('');
    const [nameMissing, setNameMissing] = useState(false);
    const [savingName, setSavingName] = useState(false);
    const nameInput = useRef<HTMLInputElement>(null);
    const renameButtons = useRef(new Map<string, HTMLButtonElement>());

    // The passkey whose Rename button gets focus back once its edit closes.
    const returnFocusTo = useRef<string | null>(null);
    const [loginKey] = useState(() => Client4.getCSRFFromCookie());

    // A passkey session cannot add a passkey, and "Log in again" would only lead back to a passkey sign-in.
    const passkeySession = isPasskeySession();

    // The server refuses an add from a session that did not sign in recently; true once known, from the lookup or a refusal.
    const [logInAgainNeeded, setLogInAgainNeeded] = useState(false);

    const load = useCallback(async (signOutOnUnauthorized = false) => {
        try {
            const list = await Client4.getPasskeys('me');
            setPasskeys(list);
            setLoadFailed(false);
            setServerError(null);
            signalAcceptedPasskeys(rpId(), list);
        } catch (e) {
            // Deleting the passkey this session started with ends the session server-side, so the reload is refused.
            if (signOutOnUnauthorized && (e as {status_code?: number}).status_code === 401) {
                emitUserLoggedOutEvent('/login');
                return;
            }
            setLoadFailed(true);
            setServerError((e as Error).message);
        }
    }, []);

    useEffect(() => {
        if (visible) {
            load();
        }
    }, [visible, load]);

    useEffect(() => {
        if (!visible || !canAddPasskey || passkeySession) {
            return undefined;
        }
        let cancelled = false;
        currentSessionCanAddPasskey(loginKey).then((canAdd) => {
            if (!cancelled && !canAdd) {
                setLogInAgainNeeded(true);
            }
        }, () => {
            // The server still enforces the rule; a failed lookup must not lock the user out of adding.
        });
        return () => {
            cancelled = true;
        };
    }, [visible, canAddPasskey, loginKey, passkeySession]);

    useEffect(() => {
        if (renamingId) {
            nameInput.current?.focus();
            nameInput.current?.select();
        } else if (returnFocusTo.current) {
            renameButtons.current.get(returnFocusTo.current)?.focus();
            returnFocusTo.current = null;
        }
    }, [renamingId]);

    useEffect(() => {
        if (!active) {
            setServerError(null);
            setRenamingId(null);
        } else if (!wasActive.current) {
            // Collapsing clears serverError, so re-fetch on expand: a still-failing fetch shows its error again instead of an empty list.
            load();
        }
        if (wasActive.current && !active && areAllSectionsInactive) {
            minRef.current?.focus();
        }
        wasActive.current = active;
    }, [active, areAllSectionsInactive, load]);

    const confirmDelete = async () => {
        const passkey = toDelete;
        setShowDelete(false);
        if (!passkey) {
            return;
        }
        let sessionsRemainError: string | null = null;
        try {
            await Client4.deletePasskey('me', passkey.id);
        } catch (e) {
            const err = e as Error & {server_error_id?: string};

            // The server deletes the passkey before ending its sessions, so this refusal still means it is gone.
            if (err.server_error_id !== 'app.passkey.revoke_sessions.app_error') {
                setServerError(err.message);
                return;
            }
            sessionsRemainError = err.message;
        }

        // signalAcceptedPasskeys never signals an empty list, so this is what removes a last or sole-handle passkey.
        signalUnknownPasskey(rpId(), passkey.credential_id);
        await load(true);

        // load clears serverError on success, so the refusal is shown after it.
        if (sessionsRemainError) {
            setServerError(sessionsRemainError);
        }
    };

    const startRename = (passkey: Passkey) => {
        setRenamingId(passkey.id);
        setNewName(passkey.name);
        setNameMissing(false);
        setServerError(null);
    };

    const endRename = () => {
        returnFocusTo.current = renamingId;
        setRenamingId(null);
        setServerError(null);
    };

    const saveName = async (passkey: Passkey) => {
        const trimmed = newName.trim();
        if (savingName) {
            return;
        }
        if (!trimmed) {
            setNameMissing(true);
            nameInput.current?.focus();
            return;
        }
        setSavingName(true);
        setServerError(null);
        try {
            const renamed = await Client4.renamePasskey('me', passkey.id, trimmed);
            setPasskeys((list) => list.map((p) => (p.id === renamed.id ? renamed : p)));
            endRename();
        } catch (e) {
            setServerError((e as Error).message);
        } finally {
            setSavingName(false);
        }
    };

    const addPasskey = async () => {
        setAdding(true);
        setServerError(null);
        try {
            const passkey = await createPasskey(
                () => Client4.beginPasskeyRegistration('me'),
                (ceremonyId, credential) => Client4.finishPasskeyRegistration('me', ceremonyId, credential),
            );
            if (!passkey) {
                return;
            }
            LocalStorageStore.setPasskeyEnrolled(passkey.user_id);
            await load();
        } catch (e) {
            const err = e as Error & {server_error_id?: string};
            if (err.name === 'InvalidStateError') {
                setServerError(formatMessage(messages.alreadyOnDevice));
            } else if (err.server_error_id === 'app.passkey.recent_login_required.app_error') {
                setLogInAgainNeeded(true);
            } else {
                setServerError(err.message);
            }
        } finally {
            setAdding(false);
        }
    };

    if (!visible) {
        return null;
    }

    const title = (
        <FormattedMessage
            id='user.settings.passkeys.title'
            defaultMessage='Passkeys'
            description='Heading of the Passkeys section in Profile > Security.'
        />
    );

    if (!active) {
        return (
            <SettingItemMin
                title={title}
                describe={loadFailed ? undefined : formatMessage(messages.count, {count: passkeys.length})}
                section={SECTION_PASSKEYS}
                updateSection={updateSection}
                ref={minRef}
            />
        );
    }

    const renameForm = (passkey: Passkey) => (
        <form
            className='d-flex align-items-start'
            onSubmit={(e) => {
                e.preventDefault();
                saveName(passkey);
            }}
        >
            <div className='flex-1 pr-3'>
                <input
                    ref={nameInput}
                    className='form-control'
                    type='text'
                    aria-label={formatMessage(messages.nameLabel)}
                    aria-invalid={nameMissing}
                    aria-describedby={nameMissing ? 'passkeyNameError' : undefined}
                    maxLength={MAX_NAME_LENGTH}
                    value={newName}
                    onChange={(e) => {
                        setNewName(e.target.value);
                        setNameMissing(false);
                    }}
                    onKeyDown={(e) => {
                        if (e.key === 'Escape') {
                            // Escape would otherwise also close the settings modal.
                            e.stopPropagation();

                            // A running rename is already sent and can't be cancelled, so its outcome decides: success
                            // closes the form, a refusal leaves it open with the error. Cancel is disabled until then for the same reason.
                            if (!savingName) {
                                endRename();
                            }
                        }
                    }}
                />
                {nameMissing && (
                    <div
                        id='passkeyNameError'
                        className='has-error mt-2'
                    >
                        {formatMessage(messages.nameRequired)}
                    </div>
                )}
            </div>
            <Button
                type='submit'
                emphasis='primary'
                size='small'
                loading={savingName}
            >
                <FormattedMessage
                    id='generic_btn.save'
                    defaultMessage='Save'
                />
            </Button>
            <Button
                type='button'
                emphasis='tertiary'
                size='small'
                className='ml-2'
                disabled={savingName}
                onClick={endRename}
            >
                <FormattedMessage
                    id='generic_btn.cancel'
                    defaultMessage='Cancel'
                />
            </Button>
        </form>
    );

    const rows = passkeys.length === 0 ? (
        !loadFailed && (
            <FormattedMessage
                id='user.settings.passkeys.none'
                defaultMessage='You have no passkeys.'
                description='Shown in the expanded Passkeys section when the user has not added any passkey.'
            />
        )
    ) : (
        <ul className='list-unstyled m-0'>
            {passkeys.map((passkey) => (
                <li
                    key={passkey.id}
                    className='setting-box__item'
                >
                    {renamingId === passkey.id ? renameForm(passkey) : (
                        <div className='d-flex align-items-center'>
                            <div className='flex-1 pr-3'>
                                <strong className='word-break--all'>{passkey.name}</strong>
                                <div className='light'>
                                    <FormattedMessage
                                        id='user.settings.passkeys.created'
                                        defaultMessage='Created {date}'
                                        description='Date a passkey was added, shown on its row in the passkey list; {date} is a formatted date.'
                                        values={{date: <Day value={passkey.create_at}/>}}
                                    />
                                    {' '}
                                    <span aria-hidden='true'>{'·'}</span>
                                    {' '}
                                    {passkey.last_used_at === 0 ? (
                                        <FormattedMessage
                                            id='user.settings.passkeys.neverUsed'
                                            defaultMessage='Never used'
                                            description='Shown on a passkey row when the passkey has never been used to log in.'
                                        />
                                    ) : (
                                        <FormattedMessage
                                            id='user.settings.passkeys.lastUsed'
                                            defaultMessage='Last used {date}'
                                            description='Date a passkey was last used to log in, shown on its row in the passkey list; {date} is a formatted date.'
                                            values={{date: <Day value={passkey.last_used_at}/>}}
                                        />
                                    )}
                                </div>
                            </div>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                ref={(el: HTMLButtonElement | null) => {
                                    if (el) {
                                        renameButtons.current.set(passkey.id, el);
                                    } else {
                                        renameButtons.current.delete(passkey.id);
                                    }
                                }}
                                aria-label={formatMessage(messages.renameLabel, {name: passkey.name})}

                                // Opening another row's form mid-save would let that save close it.
                                disabled={savingName}
                                onClick={() => startRename(passkey)}
                            >
                                <FormattedMessage
                                    id='user.settings.passkeys.rename'
                                    defaultMessage='Rename'
                                    description='Button on a passkey row that turns its name into an editable field.'
                                />
                            </Button>
                            <Button
                                emphasis='tertiary'
                                size='small'
                                className='ml-2'
                                aria-label={formatMessage(messages.deleteLabel, {name: passkey.name})}
                                onClick={() => {
                                    setToDelete(passkey);
                                    setDeletingLast(passkeys.length === 1);
                                    setShowDelete(true);
                                }}
                            >
                                <FormattedMessage
                                    id='user.settings.passkeys.delete'
                                    defaultMessage='Delete'
                                    description='Button on a passkey row that starts deleting that passkey.'
                                />
                            </Button>
                        </div>
                    )}
                    <hr className='mb-3 mt-3'/>
                </li>
            ))}
        </ul>
    );

    // Nothing to put in the box when the fetch failed and there are no passkeys to show.
    const list = rows && (
        <div className='alert alert-transparent'>
            {rows}
        </div>
    );

    let addControl = null;
    if (canAddPasskey) {
        if (passkeys.length >= MAX_PASSKEYS) {
            addControl = (
                <div className='setting-list__hint pb-3'>
                    <FormattedMessage
                        id='user.settings.passkeys.limit'
                        defaultMessage='You have reached the limit of {max} passkeys. Delete one to add another.'
                        description='Shown instead of the add-passkey control when the user already has the maximum number of passkeys; {max} is that maximum.'
                        values={{max: MAX_PASSKEYS}}
                    />
                </div>
            );
        } else if (passkeySession) {
            addControl = (
                <div className='setting-list__hint pb-3'>
                    {formatMessage(messages.passkeySessionHint)}
                </div>
            );
        } else if (logInAgainNeeded) {
            addControl = (
                <div>
                    <div className='setting-list__hint pb-3'>
                        {formatMessage(messages.logInAgainHint)}
                    </div>
                    <Button
                        emphasis='primary'

                        // Only the pathname: the SAML handler HTML-escapes redirect_to, which would corrupt a second parameter.
                        onClick={() => emitUserLoggedOutEvent('/login?redirect_to=' + encodeURIComponent(pathname + '?action=open_security_settings'))}
                    >
                        <FormattedMessage
                            id='user.settings.passkeys.logInAgain'
                            defaultMessage='Log in again'
                            description='Button in Profile > Security that logs the user out so they can log back in and then add a passkey.'
                        />
                    </Button>
                </div>
            );
        } else {
            addControl = (
                <div className='mt-5'>
                    <Button
                        emphasis='primary'
                        disabled={adding}
                        loading={adding}
                        onClick={addPasskey}
                    >
                        <FormattedMessage
                            id='user.settings.passkeys.add'
                            defaultMessage='Add passkey'
                            description='Button that starts adding a new passkey to the account.'
                        />
                    </Button>
                </div>
            );
        }
    }

    return (
        <>
            <SettingItemMax
                title={title}
                inputs={
                    <div className='pt-2'>
                        {list}
                        {addControl}
                    </div>
                }
                extraInfo={
                    <FormattedMessage
                        id='user.settings.passkeys.description'
                        defaultMessage='Passkeys let you log in with your fingerprint, face, screen lock or a security key instead of your password.'
                        description='Introduction at the top of the expanded Passkeys section in Profile > Security.'
                    />
                }
                infoPosition='top'
                isFullWidth={true}
                serverError={serverError}
                updateSection={updateSection}
                cancelButtonText={
                    <FormattedMessage
                        id='user.settings.security.close'
                        defaultMessage='Close'
                    />
                }
            />
            <GenericModal
                id='deletePasskeyModal'
                compassDesign={true}
                show={showDelete}
                isConfirmDisabled={!showDelete}
                modalHeaderText={
                    <FormattedMessage
                        id='user.settings.passkeys.deleteTitle'
                        defaultMessage='Delete passkey?'
                        description='Title of the confirmation dialog for deleting a passkey.'
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='user.settings.passkeys.deleteConfirm'
                        defaultMessage='Delete'
                        description='Confirm button of the dialog for deleting a passkey.'
                    />
                }
                destructive={true}
                autoCloseOnConfirmButton={false}
                handleConfirm={confirmDelete}
                handleCancel={() => setShowDelete(false)}
                onHide={() => setShowDelete(false)}
                onExited={() => setToDelete(null)}
            >
                <p>
                    <FormattedMessage
                        id='user.settings.passkeys.deleteMessage'
                        defaultMessage={'You will no longer be able to log in with "{name}". Any session started with it will be logged out, including this one if you logged in with it.'}
                        description='Body of the confirmation dialog for deleting a passkey; {name} is the passkey name. Every session the passkey started is ended; the dialog does not know whether the current one is among them, so the text covers both cases.'
                        values={{name: toDelete?.name}}
                    />
                </p>
                {deletingLast && (
                    <p>
                        <FormattedMessage
                            id='user.settings.passkeys.deleteLast'
                            defaultMessage={'This is your only passkey. Without it, you can\'t log in with a passkey.'}
                            description='Added to the passkey delete dialog when it is the only passkey the user has: once it is deleted, passkey login no longer works for them.'
                        />
                    </p>
                )}
                {!isDesktopApp() && !isEmbedded() && typeof window.PublicKeyCredential?.signalUnknownCredential === 'function' && (
                    <p>
                        <FormattedMessage
                            id='user.settings.passkeys.deleteForgetOnDevice'
                            defaultMessage={'If it\'s saved on this device, we\'ll ask your browser to remove it too.'}
                            description='Second sentence of the passkey delete dialog, shown only in browsers that can be asked to remove a passkey; the browser may ignore the request.'
                        />
                    </p>
                )}
            </GenericModal>
        </>
    );
}
