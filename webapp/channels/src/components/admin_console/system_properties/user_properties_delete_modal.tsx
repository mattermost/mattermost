// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';
import type {MessageValue} from 'react-intl';
import {useDispatch} from 'react-redux';

import {GenericModal} from '@mattermost/components';
import type {UserPropertyField} from '@mattermost/types/properties_user';

import {openModal} from 'actions/views/modals';

import {ModalIdentifiers} from 'utils/constants';
import {getUserPropertyFieldLabel} from 'utils/properties';

type Props = {
    name: string;
    onConfirm: () => void;
    onCancel?: () => void;
    onExited: () => void;
    isOrphaned?: boolean;
    sourcePluginId?: string;
};

const noop = () => {};

export const useUserPropertyFieldDelete = () => {
    const dispatch = useDispatch();
    const promptDelete = (field: UserPropertyField, isOrphaned = false) => {
        return new Promise<boolean>((resolve) => {
            dispatch(openModal({
                modalId: ModalIdentifiers.USER_PROPERTY_FIELD_DELETE,
                dialogType: RemoveUserPropertyFieldModal,
                dialogProps: {
                    name: getUserPropertyFieldLabel(field),
                    onConfirm: () => resolve(true),
                    isOrphaned,
                    sourcePluginId: field.attrs?.source_plugin_id as string | undefined,
                },
            }));
        });
    };

    return {promptDelete} as const;
};

function RemoveUserPropertyFieldModal({
    name,
    onExited,
    onCancel,
    onConfirm,
    isOrphaned = false,
    sourcePluginId,
}: Props) {
    const {formatMessage} = useIntl();

    const title = formatMessage<{readonly name: MessageValue}>({
        id: 'admin.system_properties.confirm.delete.title',
        defaultMessage: 'Delete {name} attribute',
    }, {name});

    const confirmButtonText = formatMessage({
        id: 'admin.system_properties.confirm.delete.button',
        defaultMessage: 'Delete',
    });

    const message = isOrphaned ? (
        <>
            <p>
                <FormattedMessage
                    id='admin.system_properties.confirm.delete.orphaned_body'
                    defaultMessage='This attribute was created by the plugin "{pluginId}" which has been uninstalled.'
                    values={{pluginId: sourcePluginId || 'unknown'}}
                />
            </p>
            <p>
                <FormattedMessage
                    id='admin.system_properties.confirm.delete.orphaned_warning'
                    defaultMessage='Deleting this attribute will remove all user-defined values associated with it. This action cannot be undone.'
                />
            </p>
        </>
    ) : (
        <FormattedMessage
            id='admin.system_properties.confirm.delete.text'
            defaultMessage='Deleting this attribute will remove all user-defined values associated with it.'
        />
    );

    return (
        <GenericModal
            confirmButtonText={confirmButtonText}
            destructive={true}
            handleCancel={onCancel ?? noop}
            handleConfirm={onConfirm}
            modalHeaderText={title}
            onExited={onExited}
            compassDesign={true}
        >
            {message}
        </GenericModal>
    );
}

export default RemoveUserPropertyFieldModal;
