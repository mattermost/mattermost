// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import {defineMessages, FormattedMessage, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';
import {useDispatch} from 'react-redux';

import {GenericModal} from '@mattermost/components';

import {openModal} from 'actions/views/modals';

import {ModalIdentifiers} from 'utils/constants';

type ResourceRemoveMessages = {
    title: MessageDescriptor;
    body: MessageDescriptor;
    confirm: MessageDescriptor;
};

type Props = {
    messages: ResourceRemoveMessages;
    dataTestId: string;
    onConfirm: () => void;
    onCancel?: () => void;
    onExited: () => void;
};

const noop = () => {};

const usePromptResourceRemove = (modalId: string, messages: ResourceRemoveMessages, dataTestId: string) => {
    const dispatch = useDispatch();

    const promptRemove = () => {
        return new Promise<boolean>((resolve) => {
            dispatch(openModal({
                modalId,
                dialogType: RemoveResourceModal,
                dialogProps: {
                    messages,
                    dataTestId,
                    onConfirm: () => resolve(true),
                    onCancel: () => resolve(false),

                    // Escape and a backdrop click call neither of the above, only
                    // this -- without it the promise never settles and the caller
                    // hangs waiting on a dismissal that already happened.
                    onExited: () => resolve(false),
                },
            }));
        });
    };

    return {promptRemove} as const;
};

/**
 * Removing the Channels resource deletes the linked channel field, and the server
 * deletes that field's values with it — every channel's marking, in one statement.
 * Adding the resource back creates a new field, so the old values are unreachable:
 * there is no undo through the product.
 */
export const useChannelResourceRemove = () => {
    return usePromptResourceRemove(ModalIdentifiers.CHANNEL_RESOURCE_REMOVE, channelMessages, 'removeChannelResourceModal');
};

// Same for Posts: the post field's values go with it, one per classified post.
export const usePostResourceRemove = () => {
    return usePromptResourceRemove(ModalIdentifiers.POST_RESOURCE_REMOVE, postMessages, 'removePostResourceModal');
};

function RemoveResourceModal({messages, dataTestId, onConfirm, onCancel, onExited}: Props) {
    const {formatMessage} = useIntl();

    return (
        <GenericModal
            confirmButtonText={formatMessage(messages.confirm)}
            destructive={true}
            handleCancel={onCancel ?? noop}
            handleConfirm={onConfirm}
            modalHeaderText={formatMessage(messages.title)}
            onExited={onExited}
            compassDesign={true}
            dataTestId={dataTestId}
        >
            <FormattedMessage {...messages.body}/>
        </GenericModal>
    );
}

const channelMessages = defineMessages({
    title: {
        id: 'admin.global_attributes.classification.remove_channels.title',
        defaultMessage: 'Stop applying Classification to channels?',
    },
    body: {
        id: 'admin.global_attributes.classification.remove_channels.body',
        defaultMessage: 'This deletes the classification value on every channel that has one. It cannot be undone from Mattermost.',
    },
    confirm: {
        id: 'admin.global_attributes.classification.remove_channels.confirm',
        defaultMessage: 'Remove and delete values',
    },
});

const postMessages = defineMessages({
    title: {
        id: 'admin.global_attributes.classification.remove_posts.title',
        defaultMessage: 'Stop applying Classification to posts?',
    },
    body: {
        id: 'admin.global_attributes.classification.remove_posts.body',
        defaultMessage: 'This deletes the classification value on every post that has one. It cannot be undone from Mattermost.',
    },
    confirm: {
        id: 'admin.global_attributes.classification.remove_posts.confirm',
        defaultMessage: 'Remove and delete values',
    },
});

export default RemoveResourceModal;
