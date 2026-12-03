// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import classNames from 'classnames';
import React from 'react';
import {FormattedMessage, useIntl} from 'react-intl';

import {CheckIcon, ChevronDownIcon, CloseCircleIcon} from '@mattermost/compass-icons/components';
import type {PropertyField, PropertyFieldOption} from '@mattermost/types/properties';

import * as Menu from 'components/menu';
import {asGraphFieldRef} from 'components/property_fields/graph';
import AssignmentGraphPicker from 'components/property_fields/hierarchical_value_menu/assignment_picker';

import './channel_attributes_settings.scss';

export type AttributeControlValue = string | string[] | null;

type Props = {
    id: string;
    field: Pick<PropertyField, 'id' | 'name' | 'type' | 'object_type' | 'attrs'>;
    value: unknown;
    onChange: (value: AttributeControlValue) => void;
    label: string;
    disabled?: boolean;
    invalid?: boolean;
    describedBy?: string;

    // The options a pick may move to. Defaults to all of the field's options.
    options?: PropertyFieldOption[];

    // Whether a selected option may be removed.
    clearable?: boolean;
};

export function fieldOptions(field: Pick<PropertyField, 'attrs'>): PropertyFieldOption[] {
    return (field.attrs?.options as PropertyFieldOption[] | undefined) ?? [];
}

function selectedOptionIds(rawValue: unknown): string[] {
    if (Array.isArray(rawValue)) {
        return rawValue.filter((id): id is string => typeof id === 'string');
    }
    if (typeof rawValue === 'string' && rawValue) {
        return [rawValue];
    }
    return [];
}

/**
 * One attribute value as a System Console form control, saved with the rest of
 * its page: a text input, a bordered dropdown with wrapping value chips for
 * select/multiselect/rank, or the hierarchical picker for graph. Types with no
 * editor anywhere in the product (date, user, multiuser) show their value read-only.
 */
const AttributeValueControl = ({id, field, value, onChange, label, disabled = false, invalid = false, describedBy, options, clearable = true}: Props) => {
    const {formatMessage} = useIntl();
    const allOptions = fieldOptions(field);
    const offered = options ?? allOptions;

    if (field.type === 'text') {
        const text = typeof value === 'string' ? value : '';
        return (
            <input
                id={id}
                type='text'
                className={classNames('ChannelAttributesSettings__input', {'ChannelAttributesSettings__input--error': invalid})}
                aria-invalid={invalid ? true : undefined}
                aria-describedby={describedBy}
                value={text}
                disabled={disabled}
                onChange={(e) => onChange(e.target.value || null)}
                data-testid={id}
            />
        );
    }

    if (field.type === 'graph') {
        // Same hierarchical picker Global Attributes and the Channel Info
        // RHS use for graph fields.
        return (
            <AssignmentGraphPicker
                field={asGraphFieldRef(field)}
                ids={selectedOptionIds(value)}
                onIdsChange={(next) => onChange(next.length ? next : null)}
                menuId={`${id}-menu`}
                buttonId={id}
                buttonDataTestId={id}
                placeholder={formatMessage({id: 'admin.channel_settings.channel_detail.attributes.not_set', defaultMessage: 'Not set'})}
                ariaLabel={label}
                invalid={invalid}
                ariaDescribedBy={describedBy}
                buttonClassName={invalid ? 'ChannelAttributesSettings__graph--error' : undefined}
                disabled={disabled}
            />
        );
    }

    if (field.type === 'select' || field.type === 'multiselect' || field.type === 'rank') {
        // TODO: this duplicates ChannelAttributeRowEditor's Menu-based
        // select/multiselect logic with a differently-styled trigger.
        // Extract a shared OptionsMenuControl (selection logic + a
        // pluggable trigger renderer) so both consumers stay in sync.
        const isMulti = field.type === 'multiselect';
        const selectedIds = selectedOptionIds(value);
        const selectedOptions = selectedIds.map((optionId) => allOptions.find((option) => option.id === optionId)).filter((option): option is PropertyFieldOption => Boolean(option));

        const handlePick = (optionId: string) => {
            if (isMulti) {
                const next = selectedIds.includes(optionId) ? selectedIds.filter((selected) => selected !== optionId) : [...selectedIds, optionId];
                onChange(next.length ? next : null);
            } else {
                onChange(optionId);
            }
        };
        const handleRemove = (optionId: string) => {
            if (isMulti) {
                handlePick(optionId);
            } else {
                onChange(null);
            }
        };

        return (
            <Menu.Container
                menuButton={{
                    id,
                    dataTestId: id,
                    as: 'button',
                    class: classNames('ChannelAttributesSettings__select', {'ChannelAttributesSettings__select--error': invalid}),
                    disabled,
                    'aria-label': label,
                    'aria-invalid': invalid ? true : undefined,
                    'aria-describedby': describedBy,
                    children: (
                        <span className='ChannelAttributesSettings__selectInner'>
                            {selectedOptions.length > 0 ? (
                                <span className='ChannelAttributesSettings__chips'>
                                    {selectedOptions.map((option) => (
                                        <span
                                            key={option.id}
                                            className='ChannelAttributesSettings__chip'
                                        >
                                            <span className='ChannelAttributesSettings__chipLabel'>{option.name}</span>
                                            {clearable && !disabled && (
                                                <span
                                                    className='ChannelAttributesSettings__chipRemove'
                                                    role='button'
                                                    tabIndex={0}
                                                    aria-label={formatMessage({id: 'admin.channel_settings.channel_detail.attributes.remove_value', defaultMessage: 'Remove {value}'}, {value: option.name})}

                                                    // Inside the trigger button: pointerdown must be canceled
                                                    // or the button activates and reopens the menu the removal
                                                    // just closed.
                                                    onPointerDown={(e) => {
                                                        if (e.button !== 0) {
                                                            return;
                                                        }
                                                        e.stopPropagation();
                                                        e.preventDefault();
                                                        handleRemove(option.id);
                                                    }}
                                                    onClick={(e) => {
                                                        e.stopPropagation();
                                                        e.preventDefault();
                                                    }}
                                                    onKeyDown={(e) => {
                                                        if (e.key === 'Enter' || e.key === ' ') {
                                                            e.stopPropagation();
                                                            e.preventDefault();
                                                            handleRemove(option.id);
                                                        }
                                                    }}
                                                >
                                                    <CloseCircleIcon size={14}/>
                                                </span>
                                            )}
                                        </span>
                                    ))}
                                </span>
                            ) : (
                                <span className='ChannelAttributesSettings__placeholder'>
                                    <FormattedMessage
                                        id='admin.channel_settings.channel_detail.attributes.not_set'
                                        defaultMessage='Not set'
                                    />
                                </span>
                            )}
                            <ChevronDownIcon size={16}/>
                        </span>
                    ),
                }}
                menu={{
                    id: `${id}-menu`,
                    'aria-label': label,
                }}
            >
                {offered.map((option) => (
                    <Menu.Item
                        key={option.id}
                        id={`${id}-${option.id}`}
                        data-testid={option === offered[0] ? id : undefined}
                        labels={<span>{option.name}</span>}
                        trailingElements={selectedIds.includes(option.id) ? (
                            <CheckIcon
                                size={16}
                                aria-hidden={true}
                            />
                        ) : undefined}
                        onClick={() => handlePick(option.id)}
                    />
                ))}
            </Menu.Container>
        );
    }

    // date/user/multiuser have no editor anywhere in the product yet.
    const text = typeof value === 'string' ? value : '';
    return (
        <span
            className='ChannelAttributesSettings__readOnly'
            data-testid={id}
        >
            {text || formatMessage({id: 'admin.channel_settings.channel_detail.attributes.not_set', defaultMessage: 'Not set'})}
        </span>
    );
};

export default AttributeValueControl;
