// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import type {GroupBase, StylesConfig} from 'react-select';

// getThemedSelectStyles gives a react-select the theme's colours in place of react-select's own light ones, which
// nothing overrides in the System Console. It only sets colours, so it can be combined with layout styles.
export function getThemedSelectStyles<Option, IsMulti extends boolean = false, Group extends GroupBase<Option> = GroupBase<Option>>(): StylesConfig<Option, IsMulti, Group> {
    return {
        control: (provided, state) => ({
            ...provided,
            backgroundColor: state.isDisabled ? 'rgba(var(--center-channel-color-rgb), 0.04)' : 'var(--center-channel-bg)',
            borderColor: state.isFocused ? 'var(--button-bg)' : 'rgba(var(--center-channel-color-rgb), 0.16)',
            boxShadow: state.isFocused ? '0 0 0 1px var(--button-bg)' : 'none',
            ':hover': {
                borderColor: state.isFocused ? 'var(--button-bg)' : 'rgba(var(--center-channel-color-rgb), 0.48)',
            },
        }),
        menu: (provided) => ({
            ...provided,
            backgroundColor: 'var(--center-channel-bg)',
            border: '1px solid rgba(var(--center-channel-color-rgb), 0.16)',
        }),
        option: (provided, state) => {
            let backgroundColor = 'transparent';
            if (state.isSelected) {
                backgroundColor = 'rgba(var(--button-bg-rgb), 0.16)';
            } else if (state.isFocused) {
                backgroundColor = 'rgba(var(--center-channel-color-rgb), 0.08)';
            }
            return {
                ...provided,
                backgroundColor,
                color: 'var(--center-channel-color)',
                ':active': {
                    backgroundColor: 'rgba(var(--button-bg-rgb), 0.16)',
                },
            };
        },
        singleValue: (provided) => ({
            ...provided,
            color: 'var(--center-channel-color)',
        }),
        input: (provided) => ({
            ...provided,
            color: 'var(--center-channel-color)',
        }),
        placeholder: (provided) => ({
            ...provided,
            color: 'rgba(var(--center-channel-color-rgb), 0.64)',
        }),
        multiValue: (provided) => ({
            ...provided,
            backgroundColor: 'rgba(var(--center-channel-color-rgb), 0.08)',
        }),
        multiValueLabel: (provided) => ({
            ...provided,
            color: 'var(--center-channel-color)',
        }),
        multiValueRemove: (provided) => ({
            ...provided,
            color: 'rgba(var(--center-channel-color-rgb), 0.56)',
            ':hover': {
                backgroundColor: 'rgba(var(--center-channel-color-rgb), 0.16)',
                color: 'var(--center-channel-color)',
            },
        }),
        indicatorSeparator: (provided) => ({
            ...provided,
            backgroundColor: 'rgba(var(--center-channel-color-rgb), 0.16)',
        }),
        dropdownIndicator: (provided) => ({
            ...provided,
            color: 'rgba(var(--center-channel-color-rgb), 0.56)',
        }),
        clearIndicator: (provided) => ({
            ...provided,
            color: 'rgba(var(--center-channel-color-rgb), 0.56)',
        }),
        noOptionsMessage: (provided) => ({
            ...provided,
            color: 'rgba(var(--center-channel-color-rgb), 0.64)',
        }),
    };
}
