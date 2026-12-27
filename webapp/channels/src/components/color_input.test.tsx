// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useCallback, useState} from 'react';

import {renderWithContext, userEvent, screen, act, fireEvent} from 'tests/react_testing_utils';

import ColorInput, {type ColorInputProps} from './color_input';

function ColorInputWrapper({onChange, value: initialValue, ...otherProps}: ColorInputProps) {
    const [value, setValue] = useState(initialValue);

    const handleChange = useCallback((value: string) => {
        setValue(value);
        onChange(value);
    }, [onChange]);

    return (
        <ColorInput
            value={value}
            onChange={handleChange}
            {...otherProps}
        />
    );
}

describe('components/ColorInput', () => {
    const baseProps = {
        id: 'sidebarBg',
        onChange: jest.fn(),
        value: '#ffffff',
    };

    beforeEach(() => {
        baseProps.onChange.mockClear();
    });

    afterEach(() => {
        jest.restoreAllMocks();
    });

    test('should hide color picker when first rendered', () => {
        const {getByTestId} = renderWithContext(<ColorInputWrapper {...baseProps}/>);

        const inputElement = getByTestId('color-inputColorValue');

        expect(inputElement).toBeInTheDocument();
        expect(inputElement).toBeVisible();
        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
    });

    test('should toggle the color picker from its button and close it on an outside click', async () => {
        renderWithContext(<ColorInputWrapper {...baseProps}/>);

        const toggle = screen.getByRole('button', {name: 'Choose color, current #ffffff'});
        expect(toggle).toHaveAttribute('aria-expanded', 'false');

        await userEvent.click(toggle);

        expect(screen.getByTestId('color-popover')).toBeVisible();
        expect(toggle).toHaveAttribute('aria-expanded', 'true');
        expect(toggle).toHaveFocus();

        await userEvent.click(toggle);

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
        expect(toggle).toHaveAttribute('aria-expanded', 'false');

        await userEvent.click(toggle);
        await userEvent.click(document.body);

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
    });

    test('should name the toggle after the setting and its current color', () => {
        renderWithContext(
            <ColorInputWrapper
                {...baseProps}
                label='Sidebar BG'
                value='#1e325c'
            />,
        );

        expect(screen.getByRole('button', {name: 'Choose Sidebar BG color, current #1e325c'})).toBeVisible();
    });

    test('should disable the toggle when the input is disabled', async () => {
        renderWithContext(
            <ColorInputWrapper
                {...baseProps}
                isDisabled={true}
            />,
        );

        const toggle = screen.getByRole('button', {name: 'Choose color, current #ffffff'});
        expect(toggle).toBeDisabled();

        await userEvent.click(toggle);

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
    });

    test('should open the picker from the keyboard and close it with Escape without closing the surrounding dialog', async () => {
        const onParentKeyDown = jest.fn();
        const onDocumentKeyDown = jest.fn();
        document.addEventListener('keydown', onDocumentKeyDown);

        renderWithContext(
            <div onKeyDown={onParentKeyDown}>
                <ColorInputWrapper {...baseProps}/>
            </div>,
        );

        await userEvent.click(screen.getByRole('textbox'));
        await userEvent.tab();

        const toggle = screen.getByRole('button', {name: 'Choose color, current #ffffff'});
        expect(toggle).toHaveFocus();

        await userEvent.keyboard('{Enter}');

        expect(screen.getByTestId('color-popover')).toBeVisible();
        onParentKeyDown.mockClear();
        onDocumentKeyDown.mockClear();

        await userEvent.keyboard('{Escape}');

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
        expect(toggle).toHaveAttribute('aria-expanded', 'false');
        expect(toggle).toHaveFocus();
        expect(onParentKeyDown).not.toHaveBeenCalled();
        expect(onDocumentKeyDown).not.toHaveBeenCalled();

        await userEvent.keyboard('{Escape}');

        expect(onParentKeyDown).toHaveBeenCalledTimes(1);
        expect(onDocumentKeyDown).toHaveBeenCalledTimes(1);

        document.removeEventListener('keydown', onDocumentKeyDown);
    });

    test('should return focus to the toggle when Escape is pressed inside the picker', async () => {
        renderWithContext(<ColorInputWrapper {...baseProps}/>);

        const toggle = screen.getByRole('button', {name: 'Choose color, current #ffffff'});
        await userEvent.click(toggle);

        const pickerField = screen.getByTestId('color-popover').querySelector('input');
        act(() => pickerField!.focus());

        await userEvent.keyboard('{Escape}');

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
        expect(toggle).toHaveFocus();
    });

    test('should keep focus in the text box when the picker is opened from it and closed with Escape', async () => {
        renderWithContext(<ColorInputWrapper {...baseProps}/>);

        const inputElement = screen.getByRole('textbox');
        await userEvent.click(inputElement);
        await userEvent.keyboard('{Enter}');

        expect(screen.getByTestId('color-popover')).toBeVisible();

        await userEvent.keyboard('{Escape}');

        expect(screen.queryByTestId('color-popover')).not.toBeInTheDocument();
        expect(inputElement).toHaveFocus();
    });

    test('should change color when the color picker is clicked', async () => {
        jest.spyOn(Element.prototype, 'getBoundingClientRect').mockReturnValue({
            left: 0, top: 0, right: 100, bottom: 100, width: 100, height: 100, x: 0, y: 0, toJSON: () => ({}),
        });

        renderWithContext(<ColorInputWrapper {...baseProps}/>);

        await userEvent.click(screen.getByRole('button', {name: 'Choose color, current #ffffff'}));

        // The top-right corner of the saturation area is full saturation and brightness of the current hue
        fireEvent.mouseDown(screen.getByTestId('color-popover').querySelector('.saturation-white')!, {clientX: 100, clientY: 0});

        expect(baseProps.onChange).toHaveBeenCalledWith('#ff0000');
        expect(screen.getByTestId('color-inputColorValue')).toHaveValue('#ff0000');
    });

    test('should keep what the user types in the textbox until blur', async () => {
        const {getByTestId} = renderWithContext(<ColorInputWrapper{...baseProps}/>);

        const inputElement = getByTestId('color-inputColorValue');

        await userEvent.clear(inputElement);
        await userEvent.type(inputElement, '#abc');

        expect(inputElement).toHaveValue('#abc');

        // The RGB here is the equivalent of '#abc'.
        expect(getByTestId('color-icon').style.backgroundColor).toBe('rgb(170, 187, 204)');

        await act(() => {
            inputElement.blur();
        });

        expect(document.activeElement).not.toBe(inputElement);
        expect(inputElement).toHaveValue('#aabbcc');

        // The RGB value passed in the assertion is the equivalent of '#aabbcc'.
        expect(getByTestId('color-icon').style.backgroundColor).toBe('rgb(170, 187, 204)');
    });
});
