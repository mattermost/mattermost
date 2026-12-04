// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React, {lazy, useCallback, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import {useDispatch, useSelector} from 'react-redux';

import {GenericModal} from '@mattermost/components';
import type {Channel, ChannelType} from '@mattermost/types/channels';
import type {ServerError} from '@mattermost/types/errors';

import {createSpace} from 'mattermost-redux/actions/spaces';
import Permissions from 'mattermost-redux/constants/permissions';
import {haveICurrentChannelPermission} from 'mattermost-redux/selectors/entities/roles';
import {getCurrentTeam} from 'mattermost-redux/selectors/entities/teams';

import {switchToChannel} from 'actions/views/channel';
import {closeModal, openModal} from 'actions/views/modals';

import {makeAsyncComponent} from 'components/async_load';
import ChannelNameFormField from 'components/channel_name_form_field/channel_name_form_field';
import {getChannelTypeFromPermissions} from 'components/new_channel_modal/new_channel_modal';
import Input from 'components/widgets/inputs/input/input';
import PublicPrivateSelector from 'components/widgets/public-private-selector/public-private-selector';

import Constants, {ModalIdentifiers} from 'utils/constants';

import type {GlobalState} from 'types/store';

import '../new_channel_modal/new_channel_modal.scss';

const AddToSpaceModal = makeAsyncComponent('AddToSpaceModal', lazy(() => import('components/add_to_space_modal')));

const enum ServerErrorId {
    URL_SIZE = 'model.channel.is_valid.1_or_more.app_error',
    UPDATE_EXISTS = 'store.sql_channel.update.exists.app_error',
    CREATE_EXISTS = 'store.sql_channel.save_channel.exists.app_error',
    PURPOSE_SIZE = 'model.channel.is_valid.purpose.app_error',
}

export default function NewSpaceModal() {
    const {formatMessage} = useIntl();
    const dispatch = useDispatch();

    const currentTeamId = useSelector(getCurrentTeam)?.id;
    const canCreatePublic = useSelector((state: GlobalState) => (currentTeamId ? haveICurrentChannelPermission(state, Permissions.CREATE_PUBLIC_CHANNEL) : false));
    const canCreatePrivate = useSelector((state: GlobalState) => (currentTeamId ? haveICurrentChannelPermission(state, Permissions.CREATE_PRIVATE_CHANNEL) : false));

    const [type, setType] = useState<ChannelType>(() => getChannelTypeFromPermissions(canCreatePublic, canCreatePrivate));
    const [displayName, setDisplayName] = useState('');
    const [url, setURL] = useState('');
    const [purpose, setPurpose] = useState('');
    const [urlError, setURLError] = useState('');
    const [purposeError, setPurposeError] = useState('');
    const [serverError, setServerError] = useState('');
    const [nameInputError, setNameInputError] = useState(false);
    const [isSubmitting, setIsSubmitting] = useState(false);

    const handleURLChange = useCallback((newURL: string) => {
        setURL(newURL);
        setURLError('');
        setServerError('');
    }, []);

    const handleDisplayNameChange = useCallback((newName: string) => {
        setDisplayName(newName);
        setServerError('');
    }, []);

    const handleCancel = useCallback(() => {
        dispatch(closeModal(ModalIdentifiers.NEW_SPACE_MODAL));
    }, [dispatch]);

    const handleCreateError = ({server_error_id: serverErrorId, message}: ServerError) => {
        switch (serverErrorId) {
        case ServerErrorId.URL_SIZE:
            setURLError(formatMessage({id: 'space_modal.handleTooShort', defaultMessage: 'Space URL must be 1 or more lowercase alphanumeric characters'}));
            break;
        case ServerErrorId.UPDATE_EXISTS:
        case ServerErrorId.CREATE_EXISTS:
            setURLError(formatMessage({id: 'space_modal.alreadyExist', defaultMessage: 'A space with that URL already exists'}));
            break;
        case ServerErrorId.PURPOSE_SIZE:
            setPurposeError(formatMessage({id: 'space_modal.purposeTooLong', defaultMessage: 'The description exceeds the maximum of 250 characters'}));
            break;
        default:
            setServerError(message || formatMessage({id: 'space_modal.error.generic', defaultMessage: 'Something went wrong. Please try again.'}));
            break;
        }
    };

    // A request that failed (network, server) says nothing about the fields, so it does not stop another try.
    const hasNoErrors = !urlError && !purposeError && !nameInputError;
    const canCreate = Boolean(displayName.trim()) && Boolean(currentTeamId) && hasNoErrors && !isSubmitting;

    const handleConfirm = async () => {
        if (!canCreate || !currentTeamId) {
            return;
        }

        const space: Partial<Channel> & Pick<Channel, 'name' | 'display_name' | 'type'> = {
            team_id: currentTeamId,
            name: url,
            display_name: displayName,
            purpose,
            type,
        };

        setIsSubmitting(true);
        setServerError('');
        const {data: created, error} = await dispatch(createSpace(currentTeamId, space));
        setIsSubmitting(false);

        if (error || !created) {
            handleCreateError(error as ServerError);
            return;
        }

        handleCancel();
        dispatch(switchToChannel(created));
        dispatch(openModal({
            modalId: ModalIdentifiers.ADD_TO_SPACE,
            dialogType: AddToSpaceModal,
            dialogProps: {spaceId: created.id},
        }));
    };

    const handlePurposeChange = (e: React.ChangeEvent<HTMLTextAreaElement>) => {
        setPurpose(e.target.value);
        setPurposeError('');
        setServerError('');
    };

    const handlePurposeKeyDown = (e: React.KeyboardEvent<HTMLTextAreaElement>) => {
        // Keeps Enter in the description from submitting the form through GenericModal.
        e.stopPropagation();
    };

    const handleTypeChange = useCallback((newType: string) => {
        if (isSubmitting) {
            return;
        }
        setType(newType as ChannelType);
        setServerError('');
    }, [isSubmitting]);

    return (
        <GenericModal
            id='new-space-modal'
            className='new-channel-modal new-space-modal'
            modalHeaderText={formatMessage({id: 'space_modal.modalTitle', defaultMessage: 'Create a new space'})}
            confirmButtonText={isSubmitting ? formatMessage({id: 'space_modal.creating', defaultMessage: 'Creating...'}) : formatMessage({id: 'space_modal.createNew', defaultMessage: 'Create space'})}
            isConfirmLoading={isSubmitting}
            cancelButtonText={formatMessage({id: 'space_modal.cancel', defaultMessage: 'Cancel'})}
            errorText={serverError}
            isConfirmDisabled={!canCreate}
            autoCloseOnConfirmButton={false}
            compassDesign={true}
            handleConfirm={handleConfirm}
            handleEnterKeyPress={handleConfirm}
            handleCancel={handleCancel}
            onExited={handleCancel}
        >
            <div className='new-channel-modal-body'>
                <ChannelNameFormField
                    value={displayName}
                    name='new-space-modal-name'
                    placeholder={formatMessage({id: 'space_modal.name.placeholder', defaultMessage: 'Enter a name for your new space'})}
                    onDisplayNameChange={handleDisplayNameChange}
                    onURLChange={handleURLChange}
                    onErrorStateChange={setNameInputError}
                    urlError={urlError}
                    isSpace={true}
                />
                <PublicPrivateSelector
                    className='new-channel-modal-type-selector'
                    selected={type}
                    publicButtonProps={{
                        title: formatMessage({id: 'space_modal.type.public.title', defaultMessage: 'Public space'}),
                        description: formatMessage({id: 'space_modal.type.public.description', defaultMessage: 'Anyone on the team can find and join'}),
                        disabled: !canCreatePublic,
                    }}
                    privateButtonProps={{
                        title: formatMessage({id: 'space_modal.type.private.title', defaultMessage: 'Private space'}),
                        description: formatMessage({id: 'space_modal.type.private.description', defaultMessage: 'Only invited members'}),
                        disabled: !canCreatePrivate,
                    }}
                    onChange={handleTypeChange}
                />
                <div className='new-channel-modal-purpose-container'>
                    <Input
                        id='new-space-modal-purpose'
                        type='textarea'
                        value={purpose}
                        onChange={handlePurposeChange}
                        onKeyDown={handlePurposeKeyDown}
                        label={formatMessage({id: 'space_modal.purpose.label', defaultMessage: 'Description'})}
                        placeholder={formatMessage({id: 'space_modal.purpose.placeholder', defaultMessage: 'Enter a description for this space (optional)'})}
                        maxLength={Constants.MAX_CHANNELPURPOSE_LENGTH}
                        autoComplete='off'
                        className={classNames('new-channel-modal-purpose-textarea', {'with-error': purposeError})}
                        rows={4}
                    />
                    {purposeError ? (
                        <div className='new-channel-modal-purpose-error'>
                            <i className='icon icon-alert-outline'/>
                            <span>{purposeError}</span>
                        </div>
                    ) : (
                        <div className='new-channel-modal-purpose-info'>
                            <span>
                                <FormattedMessage
                                    id='space_modal.purpose.info'
                                    defaultMessage='Shown at the top of the space.'
                                />
                            </span>
                        </div>
                    )}
                </div>
            </div>
        </GenericModal>
    );
}
