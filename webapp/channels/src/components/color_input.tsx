// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useEffect, useRef, useState} from 'react';
import {ChromePicker} from 'react-color';
import type {ColorResult} from 'react-color';
import {useIntl} from 'react-intl';
import tinycolor from 'tinycolor2';

export interface ColorInputProps {
    id: string;
    onChange: (color: string) => void;
    value: string;
    isDisabled?: boolean;
    label?: string;
}

const ColorInput = ({
    id,
    onChange: onChangeFromProps,
    value: valueFromProps,
    isDisabled,
    label,
}: ColorInputProps) => {
    const {formatMessage} = useIntl();
    const container = useRef<HTMLDivElement>(null);
    const colorInput = useRef<HTMLInputElement>(null);
    const toggleButton = useRef<HTMLButtonElement>(null);
    const popover = useRef<HTMLDivElement>(null);

    const [isFocused, setIsFocused] = useState(false);
    const [isOpened, setIsOpened] = useState(false);
    const [valueFromState, setValueFromState] = useState(valueFromProps);

    if (!isFocused && valueFromProps !== valueFromState) {
        setValueFromState(valueFromProps);
    }

    useEffect(() => {
        if (!isOpened) {
            return () => {};
        }

        const checkClick = (e: MouseEvent): void => {
            if (!container.current || !container.current.contains(e.target as Element)) {
                setIsOpened(false);
            }
        };

        document.addEventListener('mousedown', checkClick);

        return () => {
            document.removeEventListener('mousedown', checkClick);
        };
    }, [isOpened]);

    const openPicker = () => {
        colorInput.current?.focus();
        setIsOpened(true);
    };

    const togglePicker = () => {
        setIsOpened((opened) => !opened);
    };

    const onContainerKeyDown = (event: React.KeyboardEvent<HTMLDivElement>) => {
        if (!isOpened || event.key !== 'Escape') {
            return;
        }

        // Keep the Escape from also closing a surrounding modal
        event.stopPropagation();
        setIsOpened(false);
        if (popover.current?.contains(document.activeElement)) {
            toggleButton.current?.focus();
        }
    };

    const handleColorChange = useCallback((newColorData: ColorResult) => {
        setIsFocused(false);
        onChangeFromProps(newColorData.hex);
    }, [onChangeFromProps]);

    const onChange = (event: React.ChangeEvent<HTMLInputElement>) => {
        const value = event.target.value;

        const color = tinycolor(value);
        const normalizedColor = '#' + color.toHex();

        if (color.isValid()) {
            onChangeFromProps(normalizedColor);
        }

        setValueFromState(value);
    };

    const onFocus = (event: React.FocusEvent<HTMLInputElement>): void => {
        setIsFocused(true);

        if (event.target) {
            event.target.setSelectionRange(1, event.target.value.length);
        }
    };

    const onBlur = () => {
        const value = valueFromState;

        const color = tinycolor(value);
        const normalizedColor = '#' + color.toHex();

        if (color.isValid()) {
            onChangeFromProps(normalizedColor);

            setValueFromState(normalizedColor);
        } else {
            setValueFromState(valueFromProps);
        }

        setIsFocused(false);
    };

    const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
        // open picker on enter or space
        if (event.key === 'Enter' || event.key === ' ') {
            openPicker();
        }
    };

    const toggleLabel = label ? formatMessage({
        id: 'color_input.toggle.labelled',
        defaultMessage: 'Choose {label} color, current {color}',
        description: 'Accessible name of the swatch button that opens a color picker. {label} is the setting name, such as Sidebar BG; {color} is the current hex value.',
    }, {label, color: valueFromState}) : formatMessage({
        id: 'color_input.toggle',
        defaultMessage: 'Choose color, current {color}',
        description: 'Accessible name of the swatch button that opens a color picker when the setting has no name. {color} is the current hex value.',
    }, {color: valueFromState});

    return (
        <div
            className='color-input input-group'
            ref={container}
            onKeyDown={onContainerKeyDown}
        >
            <input
                id={`${id}-inputColorValue`}
                ref={colorInput}
                className='form-control'
                type='text'
                value={valueFromState}
                onChange={onChange}
                onBlur={onBlur}
                onFocus={onFocus}
                onKeyDown={onKeyDown}
                maxLength={7}
                disabled={isDisabled}
                data-testid='color-inputColorValue'
            />
            <button
                ref={toggleButton}
                type='button'
                id={`${id}-squareColorIcon`}
                className={`input-group-addon color-pad${isDisabled ? ' color-pad--disabled' : ''}`}
                onClick={togglePicker}
                disabled={isDisabled}
                aria-label={toggleLabel}
                aria-expanded={isOpened}
                data-testid='color-togglerButton'
            >
                <i
                    id={`${id}-squareColorIconValue`}
                    className='color-icon'
                    data-testid='color-icon'
                    style={{
                        backgroundColor: valueFromState,
                    }}
                />
            </button>
            {isOpened && (
                <div
                    ref={popover}
                    className='color-popover'
                    id={`${id}-ChromePickerModal`}
                    data-testid='color-popover'
                >
                    <ChromePicker
                        color={valueFromState}
                        onChange={handleColorChange}
                        disableAlpha={true}
                    />
                </div>
            )}
        </div>
    );
};

export default React.memo(ColorInput);
