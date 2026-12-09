// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useState} from 'react';
import {FormattedDate, FormattedMessage, defineMessages, useIntl} from 'react-intl';

import {Button} from '@mattermost/compass-ui/components/button';
import {GenericModal} from '@mattermost/components';
import type {Passkey} from '@mattermost/types/passkeys';

import {Client4} from 'mattermost-redux/client';

import FormError from 'components/form_error';
import AdminPanel from 'components/widgets/admin_console/admin_panel';

const messages = defineMessages({
    title: {
        id: 'admin.userManagement.userDetail.passkeysTitle',
        defaultMessage: 'Passkeys',
        description: 'Title of the panel on a user\'s System Console page that lists the passkeys on their account.',
    },
    subtitle: {
        id: 'admin.userManagement.userDetail.passkeysSubtitle',
        defaultMessage: 'Passkeys this user can log in with',
        description: 'Subtitle of the Passkeys panel on a user\'s System Console page.',
    },
    deleteLabel: {
        id: 'admin.userManagement.userDetail.passkeysDeleteLabel',
        defaultMessage: 'Delete passkey {name}',
        description: 'Accessible name of the Delete button on one row of the Passkeys panel on a user\'s System Console page; {name} is the passkey\'s name.',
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
    userId: string;
    username: string;
};

export default function UserPasskeysPanel({userId, username}: Props) {
    const {formatMessage} = useIntl();
    const [passkeys, setPasskeys] = useState<Passkey[]>();
    const [error, setError] = useState<string | null>(null);
    const [toDelete, setToDelete] = useState<Passkey | null>(null);

    // Separate from toDelete so the dialog keeps the passkey's name while it fades out.
    const [showDelete, setShowDelete] = useState(false);

    const load = useCallback(async () => {
        try {
            setPasskeys(await Client4.getPasskeys(userId));
        } catch (e) {
            setError((e as Error).message);
        }
    }, [userId]);

    useEffect(() => {
        load();
    }, [load]);

    const confirmDelete = async () => {
        const passkey = toDelete;
        setShowDelete(false);
        if (!passkey) {
            return;
        }
        setError(null);
        try {
            await Client4.deletePasskey(userId, passkey.id);
        } catch (e) {
            setError((e as Error).message);
        }

        // Reloaded even after an error: a failure to end the passkey's sessions still deleted it.
        await load();
    };

    return (
        <AdminPanel
            id='passkeysPanel'
            title={messages.title}
            subtitle={messages.subtitle}
        >
            {error && <FormError error={error}/>}
            {passkeys?.length === 0 && (
                <FormattedMessage
                    id='admin.userManagement.userDetail.passkeysNone'
                    defaultMessage='This user has no passkeys.'
                    description={'Shown in the Passkeys panel on a user\'s System Console page when the user has no passkeys.'}
                />
            )}
            {Boolean(passkeys?.length) && (
                <ul className='list-unstyled m-0'>
                    {passkeys?.map((passkey) => (
                        <li
                            key={passkey.id}
                            className='d-flex align-items-center mb-3'
                        >
                            <div className='flex-1 pr-3'>
                                <strong className='word-break--all'>{passkey.name}</strong>
                                <div className='light'>
                                    <FormattedMessage
                                        id='user.settings.passkeys.created'
                                        defaultMessage='Created {date}'
                                        values={{date: <Day value={passkey.create_at}/>}}
                                    />
                                    {' '}
                                    <span aria-hidden='true'>{'·'}</span>
                                    {' '}
                                    {passkey.last_used_at === 0 ? (
                                        <FormattedMessage
                                            id='user.settings.passkeys.neverUsed'
                                            defaultMessage='Never used'
                                        />
                                    ) : (
                                        <FormattedMessage
                                            id='user.settings.passkeys.lastUsed'
                                            defaultMessage='Last used {date}'
                                            values={{date: <Day value={passkey.last_used_at}/>}}
                                        />
                                    )}
                                </div>
                            </div>
                            <Button
                                emphasis='secondary'
                                size='small'
                                destructive={true}
                                aria-label={formatMessage(messages.deleteLabel, {name: passkey.name})}
                                onClick={() => {
                                    setToDelete(passkey);
                                    setShowDelete(true);
                                }}
                            >
                                <FormattedMessage
                                    id='admin.userManagement.userDetail.passkeysDelete'
                                    defaultMessage='Delete'
                                    description={'Button on a row of the Passkeys panel on a user\'s System Console page that starts deleting that passkey.'}
                                />
                            </Button>
                        </li>
                    ))}
                </ul>
            )}
            <GenericModal
                id='adminDeletePasskeyModal'
                compassDesign={true}
                show={showDelete}
                isConfirmDisabled={!showDelete}
                modalHeaderText={
                    <FormattedMessage
                        id='user.settings.passkeys.deleteTitle'
                        defaultMessage='Delete passkey?'
                    />
                }
                confirmButtonText={
                    <FormattedMessage
                        id='user.settings.passkeys.deleteConfirm'
                        defaultMessage='Delete'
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
                        id='admin.userManagement.userDetail.passkeysDeleteMessage'
                        defaultMessage={'{username} will no longer be able to log in with "{name}". Any session started with it will be logged out, and {username} will be emailed that it was removed.'}
                        description={'Body of the dialog confirming that a system admin wants to delete one of a user\'s passkeys; {username} is the user, {name} is the passkey name.'}
                        values={{username, name: toDelete?.name}}
                    />
                </p>
            </GenericModal>
        </AdminPanel>
    );
}
