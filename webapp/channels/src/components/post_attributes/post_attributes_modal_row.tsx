// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback} from 'react';
import {defineMessages, useIntl} from 'react-intl';
import type {MessageDescriptor} from 'react-intl';

import {LockOutlineIcon, TrashCanOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';

import type {AllowedOptions} from 'mattermost-redux/utils/property_utils';
import {getPropertyFieldLabel, isPropertyValueSet, optionListWithheld} from 'mattermost-redux/utils/property_utils';

import {lockReasons} from 'components/channel_attributes/value_change';

import PostAttributeText from './post_attribute_text';
import PostAttributeValueControl, {hasValueControl} from './post_attribute_value_control';

type Props = {
    field: PropertyField;
    value?: PropertyValue<unknown>;
    canEdit: boolean;

    // What a write to the post would accept under the field's rules
    // (`allowedOptions`). Absent: no rule narrows the field.
    allowed?: AllowedOptions;
    writing: boolean;
    onChange: (fieldId: string, next: unknown) => void;
};

/**
 * One attribute in the edit modal: a plain-text label, a value, and a trailing
 * slot for the trash button.
 *
 * Four cases, and the trailing slot is reserved in all of them — a slot that
 * only exists when the button is drawn reflows the row on hover.
 *
 * | Case | Label | Value | Trash |
 * |---|---|---|---|
 * | Writable, set | plain text | control | yes, revealed on row hover or its own focus |
 * | Writable, unset (`always`) | plain text | empty control | no — nothing to clear |
 * | Locked (no permission, or a rule) | plain text + padlock | read-only text | no |
 * | Writing | plain text | control, disabled | disabled |
 *
 * Omitted rather than disabled in the locked and unset cases: a disabled button
 * on half the rows is a control the user has to learn to ignore.
 */
export default function PostAttributesModalRow({field, value, canEdit, allowed, writing, onChange}: Props) {
    const {formatMessage} = useIntl();

    const label = getPropertyFieldLabel(field);
    const ruleLocked = Boolean(allowed?.locked);
    const editable = canEdit && hasValueControl(field) && !ruleLocked;
    const showClear = editable && isPropertyValueSet(value?.value) && (allowed?.clearable ?? true);

    // Clearing writes an empty value rather than deleting the row.
    const handleClear = useCallback(() => onChange(field.id, ''), [field.id, onChange]);

    const clearLabel = formatMessage(
        {
            id: 'post_attributes.modal.clear',
            defaultMessage: 'Clear {attribute}',
            description: 'Tooltip and accessible label of the trash button that clears the value of one attribute in the post attributes modal. {attribute} is the display name of that attribute.',
        },
        {attribute: label},
    );

    const lockedTitle = canEdit && allowed ? formatMessage(lockReasonFor(field, allowed)) : formatMessage({
        id: 'post_attributes.modal.locked',
        defaultMessage: "You don't have permission to modify this attribute.",
        description: 'Tooltip on an attribute row in the post attributes modal that is read-only for the current user, explaining that they cannot change it.',
    });

    return (
        <div
            className='PostAttributesModalRow'
            data-testid={`post-attribute-row-${field.name}`}
        >
            <span className='PostAttributesModalRow__label'>
                <span className='PostAttributesModalRow__labelText'>{label}</span>
                {(!canEdit || ruleLocked) && (
                    <WithTooltip title={lockedTitle}>
                        <span
                            className='PostAttributesModalRow__lock'
                            role='img'
                            tabIndex={0}
                            aria-label={lockedTitle}
                        >
                            <LockOutlineIcon size={12}/>
                        </span>
                    </WithTooltip>
                )}
            </span>
            <div
                className='PostAttributesModalRow__value'
                aria-busy={writing || undefined}
            >
                {editable ? (
                    <PostAttributeValueControl
                        field={field}
                        value={value}
                        disabled={writing}
                        onChange={onChange}
                        allowedOptionIds={allowed?.optionIds}
                    />
                ) : value && (
                    <span className='PostAttributesModalRow__readOnly'>
                        <PostAttributeText
                            field={field}
                            value={value}
                        />
                    </span>
                )}
            </div>

            <div className='PostAttributesModalRow__trailing'>
                {showClear && (
                    <WithTooltip title={clearLabel}>
                        <IconButton
                            size='x-small'
                            destructive={true}
                            className='PostAttributesModalRow__clear'
                            data-testid={`post-attribute-clear-${field.name}`}
                            disabled={writing}
                            icon={<Icon glyph={<TrashCanOutlineIcon/>}/>}

                            // Named after the attribute, so a modal with five rows does
                            // not hand a screen reader five buttons called "Clear".
                            aria-label={clearLabel}
                            onClick={handleClear}
                        />
                    </WithTooltip>
                )}
            </div>
        </div>
    );
}

// Channel Info's wording, except set_on_create, which there names a channel.
function lockReasonFor(field: PropertyField, allowed: AllowedOptions): MessageDescriptor {
    if (optionListWithheld(field)) {
        return lockReasons.options_omitted;
    }
    if (allowed.change === 'set_on_create') {
        return messages.lockedSetOnCreate;
    }
    return lockReasons[allowed.change as keyof typeof lockReasons] ?? lockReasons.write_once;
}

const messages = defineMessages({
    lockedSetOnCreate: {
        id: 'post_attributes.modal.locked_set_on_create',
        defaultMessage: 'This attribute can only be set when posting',
        description: 'Tooltip on the padlock of an attribute row in the post attributes modal, for an attribute whose value can only be given when the message is posted, so it can no longer be set or changed.',
    },
});
