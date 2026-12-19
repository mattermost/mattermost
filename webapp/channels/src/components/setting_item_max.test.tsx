// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';
import ReactSelect from 'react-select';
import CreatableReactSelect from 'react-select/creatable';

import {Combobox} from '@mattermost/compass-ui/components/combobox';

import SettingItemMax from 'components/setting_item_max';

import {installA11yFocusShim} from 'tests/helpers/a11y_focus_shim';
import {act, renderWithContext, screen, userEvent} from 'tests/react_testing_utils';
import {A11yCustomEventTypes} from 'utils/constants';
import type {A11yFocusEventDetail} from 'utils/constants';

describe('components/SettingItemMax', () => {
    const baseProps = {
        inputs: ['input_1'],
        clientError: '',
        serverError: '',
        infoPosition: 'bottom',
        section: 'section',
        updateSection: jest.fn(),
        setting: 'setting',
        submit: jest.fn(),
        saving: false,
        title: 'title',
        width: 'full',
    };

    test('should have called updateSection on handleUpdateSection with section after clicking cancel button', async () => {
        const {getByTestId} = renderWithContext(<SettingItemMax {...baseProps}/>);

        await userEvent.click(getByTestId('cancelButton'));

        expect(baseProps.updateSection).toHaveBeenCalled();
        expect(baseProps.updateSection).toHaveBeenCalledWith(baseProps.section);
    });

    test('should have called submit on handleSubmit with setting after clicking save button', async () => {
        const {getByTestId} = renderWithContext(<SettingItemMax {...baseProps}/>);

        await userEvent.click(getByTestId('saveSetting'));

        expect(baseProps.submit).toHaveBeenCalled();
        expect(baseProps.submit).toHaveBeenCalledWith(baseProps.setting);
    });

    test('should have called submit on handleSubmit onKeyDown ENTER', async () => {
        const props = {
            ...baseProps,
            inputs: [
                <select
                    key={0}
                    data-testid='select'
                />,
                <input
                    key={1}
                    type='radio'
                />,
            ],
        };

        const {getByRole, getByTestId} = renderWithContext(<SettingItemMax {...props}/>);

        await userEvent.click(getByTestId('select'));

        await userEvent.keyboard('{enter}');
        expect(baseProps.submit).toHaveBeenCalledTimes(0);

        await userEvent.click(getByRole('radio'));

        await userEvent.keyboard('{enter}');
        expect(baseProps.submit).toHaveBeenCalledTimes(1);
    });

    test('should not submit on ENTER pressed on a multiple Combobox chip', async () => {
        const submit = jest.fn();
        const props = {
            ...baseProps,
            submit,
            inputs: [
                <Combobox
                    key={0}
                    aria-label='Skills'
                    multiple={true}
                    options={[{value: 'a', label: 'Alpha'}]}
                    value={['a']}
                    selectedOptions={[{value: 'a', label: 'Alpha'}]}
                    onChange={jest.fn()}
                />,
            ],
        };

        renderWithContext(<SettingItemMax {...props}/>);

        const chip = screen.getByRole('button', {name: /Alpha/});
        chip.focus();
        await userEvent.keyboard('{Enter}');

        expect(submit).not.toHaveBeenCalled();
    });

    describe('with a react-select dropdown', () => {
        const options = [{value: 'a', label: 'Alpha'}, {value: 'b', label: 'Beta'}];

        function renderWithSelect(submit: jest.Mock, onChange: jest.Mock) {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    submit={submit}
                    inputs={
                        <ReactSelect
                            aria-label='Letter'
                            options={options}
                            defaultValue={options[0]}
                            onChange={onChange}

                            // jsdom reports touch support, which makes react-select blur after a pick unlike desktop browsers
                            blurInputOnSelect={false}
                        />
                    }
                />,
            );

            const combobox = screen.getByRole('combobox', {name: 'Letter'});
            act(() => combobox.focus());
            return combobox;
        }

        test('should pick an option on ENTER without submitting, then submit on ENTER once the menu is closed', async () => {
            const submit = jest.fn();
            const onChange = jest.fn();
            const combobox = renderWithSelect(submit, onChange);

            await userEvent.keyboard('{ArrowDown}');
            expect(combobox).toHaveAttribute('aria-expanded', 'true');

            await userEvent.keyboard('{ArrowDown}{Enter}');
            expect(onChange).toHaveBeenCalledWith(options[1], expect.anything());
            expect(combobox).toHaveAttribute('aria-expanded', 'false');
            expect(submit).not.toHaveBeenCalled();

            await userEvent.keyboard('{Enter}');
            expect(submit).toHaveBeenCalledWith(baseProps.setting);
        });

        test('should keep ESCAPE that closes the menu from reaching document listeners such as the hosting modal', async () => {
            const documentKeys: string[] = [];
            const onDocumentKeyDown = (e: KeyboardEvent) => documentKeys.push(e.key);
            document.addEventListener('keydown', onDocumentKeyDown);

            try {
                const combobox = renderWithSelect(jest.fn(), jest.fn());

                await userEvent.keyboard('{ArrowDown}');
                expect(combobox).toHaveAttribute('aria-expanded', 'true');

                await userEvent.keyboard('{Escape}');
                expect(combobox).toHaveAttribute('aria-expanded', 'false');
                expect(documentKeys).not.toContain('Escape');

                await userEvent.keyboard('{Escape}');
                expect(documentKeys).toContain('Escape');
            } finally {
                document.removeEventListener('keydown', onDocumentKeyDown);
            }
        });

        test('should submit on ENTER when the select reports expanded but renders no menu', async () => {
            const submit = jest.fn();
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    submit={submit}
                    inputs={
                        <CreatableReactSelect
                            aria-label='Keywords'
                            isMulti={true}
                            components={{Menu: () => null}}
                        />
                    }
                />,
            );

            const combobox = screen.getByRole('combobox', {name: 'Keywords'});
            act(() => combobox.focus());

            await userEvent.keyboard('keyword');
            expect(combobox).toHaveAttribute('aria-expanded', 'true');

            await userEvent.keyboard('{Enter}');
            expect(submit).toHaveBeenCalledWith(baseProps.setting);
        });
    });

    test('should focus react-select-like tabindex control on mount, not Save/Cancel', () => {
        const focusListener = jest.fn();
        document.addEventListener(A11yCustomEventTypes.FOCUS, focusListener);

        const props = {
            ...baseProps,
            inputs: (
                <div
                    data-testid='react-select-control'
                    role='combobox'
                    tabIndex={0}
                />
            ),
        };

        renderWithContext(<SettingItemMax {...props}/>);

        expect(focusListener).toHaveBeenCalled();
        const focusEvent = focusListener.mock.calls[0][0] as CustomEvent<A11yFocusEventDetail>;
        expect(focusEvent.detail.target).toHaveAttribute('data-testid', 'react-select-control');

        document.removeEventListener(A11yCustomEventTypes.FOCUS, focusListener);
    });

    test('should prefer checked radio over tabindex control on mount', () => {
        const focusListener = jest.fn();
        document.addEventListener(A11yCustomEventTypes.FOCUS, focusListener);

        const props = {
            ...baseProps,
            inputs: (
                <>
                    <input
                        data-testid='checked-radio'
                        type='radio'
                        defaultChecked={true}
                    />
                    <div
                        data-testid='tabindex-control'
                        tabIndex={0}
                    />
                </>
            ),
        };

        renderWithContext(<SettingItemMax {...props}/>);

        expect(focusListener).toHaveBeenCalled();
        const focusEvent = focusListener.mock.calls[0][0] as CustomEvent<A11yFocusEventDetail>;
        expect(focusEvent.detail.target).toHaveAttribute('data-testid', 'checked-radio');

        document.removeEventListener(A11yCustomEventTypes.FOCUS, focusListener);
    });

    describe('initial focus', () => {
        installA11yFocusShim();

        const options = [
            {value: 'a', label: 'Alpha'},
            {value: 'b', label: 'Bravo'},
            {value: 'c', label: 'Charlie'},
        ];

        test('should focus an empty single Combobox input with menu closed', () => {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    inputs={[
                        <Combobox
                            key='combobox'
                            aria-label='Attr'
                            options={options}
                            value=''
                            onChange={jest.fn()}
                        />,
                    ]}
                />,
            );

            const input = screen.getByRole('combobox', {name: 'Attr'});
            expect(input).toHaveFocus();
            expect(input).toHaveAttribute('aria-expanded', 'false');
        });

        test('should focus a single Combobox input with a value and a clear button, not the clear button', () => {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    inputs={[
                        <Combobox
                            key='combobox'
                            aria-label='Attr'
                            options={options}
                            value='b'
                            clearable={true}
                            clearButtonProps={{'data-testid': 'attr-clear'}}
                            onChange={jest.fn()}
                        />,
                    ]}
                />,
            );

            expect(screen.getByRole('combobox', {name: 'Attr'})).toHaveFocus();
            expect(screen.getByTestId('attr-clear')).not.toHaveFocus();
        });

        test('should focus a multiple Combobox input rather than its first chip', () => {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    inputs={[
                        <Combobox
                            key='combobox'
                            aria-label='Attr'
                            options={options}
                            multiple={true}
                            value={['a', 'b']}
                            onChange={jest.fn()}
                        />,
                    ]}
                />,
            );

            const chips = document.querySelectorAll('[data-chip]');
            expect(chips).toHaveLength(2);
            expect(chips[0]).toHaveAttribute('tabindex', '0');

            expect(screen.getByRole('combobox', {name: 'Attr'})).toHaveFocus();
            expect(document.activeElement?.closest('[data-chip]')).toBeNull();
        });

        test('should keep DOM order, focusing a form-control input placed before a Combobox', () => {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    inputs={[
                        <input
                            key='text'
                            className='form-control'
                            aria-label='Text'
                        />,
                        <Combobox
                            key='combobox'
                            aria-label='Attr'
                            options={options}
                            value=''
                            onChange={jest.fn()}
                        />,
                    ]}
                />,
            );

            expect(screen.getByRole('textbox', {name: 'Text'})).toHaveFocus();
            expect(screen.getByRole('combobox', {name: 'Attr'})).toHaveAttribute('aria-expanded', 'false');
        });

        test('should prefer a Combobox input over a button placed before it', () => {
            renderWithContext(
                <SettingItemMax
                    {...baseProps}
                    inputs={[
                        <button key='button'>
                            {'Pick'}
                        </button>,
                        <Combobox
                            key='combobox'
                            aria-label='Attr'
                            options={options}
                            multiple={true}
                            value={['a']}
                            onChange={jest.fn()}
                        />,
                    ]}
                />,
            );

            expect(screen.getByRole('combobox', {name: 'Attr'})).toHaveFocus();
            expect(screen.getByRole('button', {name: 'Pick'})).not.toHaveFocus();
        });
    });
});
