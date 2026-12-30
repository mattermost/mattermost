// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useMemo, useState} from 'react';
import {FormattedMessage} from 'react-intl';

import type {ChannelPropertyValuePatchItems} from '@mattermost/types/channels';
import type {PropertyField} from '@mattermost/types/properties';

import {getPropertyFieldLabel, optionListWithheld} from 'mattermost-redux/utils/property_utils';

import type {ChannelAttributeSelection} from 'components/channel_attributes/channel_attributes_form';
import ChannelAttributesForm from 'components/channel_attributes/channel_attributes_form';
import useRequiredChannelAttributesToAsk from 'components/common/hooks/useRequiredChannelAttributesToAsk';

import './convert_required_attributes.scss';

const NONE: PropertyField[] = [];

export type PendingChannelAttributeValues = Record<string, string | string[] | null>;

function hasValue(value: string | string[] | null | undefined): boolean {
    return Array.isArray(value) ? value.length > 0 : Boolean(value);
}

type Props = {
    channelId: string;

    /** The dialog is open for a conversion to private; nothing is fetched otherwise. */
    active: boolean;
    pendingValues?: PendingChannelAttributeValues;
    children: (state: {
        content: React.ReactNode;
        confirmDisabled: boolean;
        values: ChannelPropertyValuePatchItems | undefined;
    }) => React.ReactElement;
};

/**
 * Asks for the required attributes a public channel is still missing before it
 * becomes private, while active. Attributes the caller already has pending edits
 * for count as filled and are not asked again.
 */
const ConvertRequiredAttributes = ({channelId, active, pendingValues, children}: Props) => {
    const toAsk = useRequiredChannelAttributesToAsk({teamId: '', channelId}, {requiredOnly: true, skip: !active});
    const [selection, setSelection] = useState<ChannelAttributeSelection>({});

    // Each opening starts empty.
    useEffect(() => {
        if (!active) {
            setSelection({});
        }
    }, [active]);

    const fields = useMemo(() => (active ? toAsk.fields.filter((field) => !hasValue(pendingValues?.[field.id])) : []), [active, toAsk.fields, pendingValues]);

    // Making a channel private can't give these a value here, so they're named rather than asked for.
    // A pending one is a restore filling it, which the caller saves before the privacy change.
    const createOnly = active ? toAsk.createOnly.filter((field) => !hasValue(pendingValues?.[field.id])) : NONE;

    const handleChange = useCallback((fieldId: string, value: string | string[] | undefined) => {
        setSelection((current) => {
            const next = {...current};
            if (value === undefined) {
                Reflect.deleteProperty(next, fieldId);
            } else {
                next[fieldId] = value;
            }
            return next;
        });
    }, []);

    const filled = fields.every((field) => hasValue(selection[field.id]));
    const values = fields.length > 0 ? fields.map((field) => ({field_id: field.id, value: selection[field.id]})) : undefined;

    const content = fields.length > 0 || createOnly.length > 0 ? (
        <div className='ConvertRequiredAttributes'>
            <p className='ConvertRequiredAttributes__intro'>
                <FormattedMessage
                    id='admin.team_channel_settings.convertConfirmModal.missingRequiredAttributes'
                    defaultMessage='This channel has no value for these required attributes:'
                />
            </p>
            <ChannelAttributesForm
                fields={fields}
                values={selection}
                onChange={handleChange}
                writeKind='standard'
            />
            {createOnly.map((field) => (
                <p
                    key={field.id}
                    data-testid={`convertRequiredAttributesCreateOnly-${field.name}`}
                >
                    {optionListWithheld(field) ? (
                        <FormattedMessage
                            id='channel_attributes.required.options_omitted'
                            defaultMessage='{name} has too many options to be set here.'
                            values={{name: getPropertyFieldLabel(field)}}
                        />
                    ) : (
                        <FormattedMessage
                            id='admin.team_channel_settings.convertConfirmModal.setOnCreate'
                            defaultMessage='{name} can only be set when a channel is created.'
                            values={{name: getPropertyFieldLabel(field)}}
                        />
                    )}
                </p>
            ))}
        </div>
    ) : null;

    // The server counts a createOnly field as missing, and this dialog can't give it a value, so Confirm could only fail.
    return children({
        content,
        confirmDisabled: (active && toAsk.enabled && (toAsk.loading || !filled)) || createOnly.length > 0,
        values,
    });
};

export default ConvertRequiredAttributes;
