// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useId} from 'react';
import {defineMessages, useIntl} from 'react-intl';

import type {PropertyField} from '@mattermost/types/properties';

import type {AllowedOptions} from 'mattermost-redux/utils/property_utils';
import {getPropertyFieldOptions, isPropertyValueSet} from 'mattermost-redux/utils/property_utils';

import ConfirmModal from 'components/confirm_modal';

export const lockReasons = defineMessages({
    write_once: {
        id: 'channel_attributes.info.locked',
        defaultMessage: 'This attribute cannot be changed after it is set',
    },
    raise_only: {
        id: 'channel_attributes.info.locked_raise_only',
        defaultMessage: 'This attribute can only be raised, never lowered',
    },
    lower_only: {
        id: 'channel_attributes.info.locked_lower_only',
        defaultMessage: 'This attribute can only be lowered, never raised',
    },
    set_on_create: {
        id: 'channel_attributes.info.locked_set_on_create',
        defaultMessage: 'This attribute can only be set when a channel is created',
    },
    source_managed: {
        id: 'channel_attributes.info.locked_source_managed',
        defaultMessage: 'This attribute is managed by an integration and cannot be changed here',
    },
    options_omitted: {
        id: 'channel_attributes.info.locked_options_omitted',
        defaultMessage: 'This attribute has too many options to be edited here',
    },
});

export function optionName(field: PropertyField, optionId: unknown): string {
    return getPropertyFieldOptions(field).find((option) => option.id === optionId)?.name ?? '';
}

// A raise under "Can only be raised" can't be undone, so it asks first.
export function needsRaiseConfirm(allowed: AllowedOptions, stored: unknown, next: unknown): boolean {
    return allowed.change === 'raise_only' && isPropertyValueSet(stored) && typeof next === 'string' && next !== stored;
}

type Props = {
    show: boolean;

    // Names what is being raised, which only the host knows.
    title: string;
    label: string;
    from: string;
    to: string;
    onConfirm: () => void;
    onCancel: () => void;

    // Set when the host is itself a modal.
    isStacked?: boolean;
};

export function RaiseConfirmModal({show, title, label, from, to, onConfirm, onCancel, isStacked}: Props) {
    const {formatMessage} = useIntl();
    const headerId = useId();

    return (
        <ConfirmModal
            show={show}
            title={title}
            modalHeaderTextId={headerId}
            message={formatMessage(messages.raiseMessage, {label, from, to})}
            confirmButtonText={formatMessage(messages.raiseConfirm)}
            onConfirm={onConfirm}
            onCancel={onCancel}
            isStacked={isStacked}
        />
    );
}

const messages = defineMessages({
    raiseMessage: {
        id: 'channel_attributes.info.raise.message',
        defaultMessage: '{label} changes from {from} to {to}. It can\'t be lowered again after this.',
    },
    raiseConfirm: {
        id: 'channel_attributes.info.raise.confirm',
        defaultMessage: 'Raise',
    },
});
