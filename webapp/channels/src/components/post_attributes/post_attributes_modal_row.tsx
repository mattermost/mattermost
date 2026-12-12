// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {ChevronDownIcon, LockOutlineIcon, TrashCanOutlineIcon} from '@mattermost/compass-icons/components';
import {Icon} from '@mattermost/compass-ui/components/icon';
import {IconButton} from '@mattermost/compass-ui/components/icon-button';
import {WithTooltip} from '@mattermost/shared/components/tooltip';
import type {PropertyField, PropertyValue} from '@mattermost/types/properties';

import {getPropertyFieldLabel, isPropertyValueSet} from 'mattermost-redux/utils/property_utils';

import PostAttributeText from './post_attribute_text';
import PostAttributeValueControl, {hasValueControl} from './post_attribute_value_control';

type Props = {
    field: PropertyField;
    value?: PropertyValue<unknown>;
    canEdit: boolean;
    writing: boolean;
    onChange: (fieldId: string, next: unknown) => void;

    // Set on the row the picker just added, so its control opens right away.
    autoOpen?: boolean;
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
 * | Writable, unset | plain text | control with a placeholder | no — nothing to clear |
 * | Locked | plain text + padlock | read-only text | no |
 * | Writing | plain text | control, disabled | disabled |
 *
 * Omitted rather than disabled in the locked and unset cases: a disabled button
 * on half the rows is a control the user has to learn to ignore.
 */
export default function PostAttributesModalRow({field, value, canEdit, writing, onChange, autoOpen}: Props) {
    const {formatMessage} = useIntl();

    // `autoOpen` is one-shot: once focus leaves the row, a remount of the text
    // input (its key follows the stored value) must not take focus back.
    const [opened, setOpened] = useState(false);
    const handleBlur = useCallback(() => setOpened(true), []);

    const label = getPropertyFieldLabel(field);
    const editable = canEdit && hasValueControl(field);
    const showClear = editable && isPropertyValueSet(value?.value);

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

    const lockedTitle = formatMessage({
        id: 'post_attributes.modal.locked',
        defaultMessage: "You don't have permission to modify this attribute.",
        description: 'Tooltip on an attribute row in the post attributes modal that is read-only for the current user, explaining that they cannot change it.',
    });

    // Drawn by the option menu while the field has no value; the text and user
    // controls ignore it.
    const placeholder = (
        <span className='PostAttributesModalRow__placeholder'>
            <FormattedMessage
                id='post_attributes.modal.select_value'
                defaultMessage='Select a value'
                description='Placeholder in the post attributes modal on an attribute row that has no value yet. Selecting it opens the list of values to choose from.'
            />
            <ChevronDownIcon size={12}/>
        </span>
    );

    return (
        <div
            className='PostAttributesModalRow'
            data-testid={`post-attribute-row-${field.name}`}
        >
            <span className='PostAttributesModalRow__label'>
                <span className='PostAttributesModalRow__labelText'>{label}</span>
                {!canEdit && (
                    <span
                        className='PostAttributesModalRow__lock'
                        role='img'
                        aria-label={lockedTitle}
                        title={lockedTitle}
                    >
                        <LockOutlineIcon size={12}/>
                    </span>
                )}
            </span>
            <div
                className='PostAttributesModalRow__value'
                aria-busy={writing || undefined}
                onBlur={handleBlur}
            >
                {editable ? (
                    <PostAttributeValueControl
                        field={field}
                        value={value}
                        disabled={writing}
                        onChange={onChange}
                        autoOpen={autoOpen && !opened}
                        pendingLabel={placeholder}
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
