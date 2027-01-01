// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import PublicPrivateSelector from './public-private-selector';

describe('components/widgets/public-private-selector', () => {
    test('renders Public and Private buttons with no pluginOptions', () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='O'
                onChange={onChange}
            />,
        );

        expect(screen.getByText('Public')).toBeInTheDocument();
        expect(screen.getByText('Private')).toBeInTheDocument();
        expect(screen.queryAllByRole('radio')).toHaveLength(2);
    });

    test('renders three buttons when one pluginOption is provided', () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='O'
                onChange={onChange}
                pluginOptions={[
                    {
                        id: 'plug',
                        label: 'Plugin Option',
                        description: 'plugin sub',
                        icon: <i data-testid='plugin-icon'/>,
                    },
                ]}
            />,
        );

        expect(screen.getByText('Public')).toBeInTheDocument();
        expect(screen.getByText('Private')).toBeInTheDocument();
        expect(screen.getByText('Plugin Option')).toBeInTheDocument();
        expect(screen.queryAllByRole('radio')).toHaveLength(3);
    });

    test('clicking plugin button fires onChange with plugin id', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='O'
                onChange={onChange}
                pluginOptions={[
                    {
                        id: 'plug',
                        label: 'Plugin Option',
                        description: 'plugin sub',
                        icon: <i data-testid='plugin-icon'/>,
                    },
                ]}
            />,
        );

        const pluginButton = screen.getByText('Plugin Option');
        await userEvent.click(pluginButton);

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('plug');
    });

    test('clicking already-selected plugin button does not fire onChange', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='plug'
                onChange={onChange}
                pluginOptions={[
                    {
                        id: 'plug',
                        label: 'Plugin Option',
                        description: 'plugin sub',
                        icon: <i/>,
                    },
                ]}
            />,
        );

        const pluginButton = screen.getByText('Plugin Option');
        await userEvent.click(pluginButton);

        expect(onChange).not.toHaveBeenCalled();
    });

    test('plugin option button shows as selected when selected matches its id', () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='plug'
                onChange={onChange}
                pluginOptions={[
                    {
                        id: 'plug',
                        label: 'Plugin Option',
                        description: 'plugin sub',
                        icon: <i/>,
                    },
                ]}
            />,
        );

        const pluginButton = screen.getByText('Plugin Option').closest('button');
        expect(pluginButton).toHaveClass('selected');
    });

    test('clicking Public button fires onChange with OPEN_CHANNEL value', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='P'
                onChange={onChange}
            />,
        );

        const publicButton = screen.getByText('Public');
        await userEvent.click(publicButton);

        expect(onChange).toHaveBeenCalledWith('O');
    });

    test('exposes the options as a labelled radio group with the selected option checked', () => {
        renderWithContext(
            <PublicPrivateSelector
                selected='P'
                onChange={jest.fn()}
            />,
        );

        expect(screen.getByRole('radiogroup', {name: 'Channel type'})).toBeInTheDocument();
        expect(screen.getByRole('radio', {name: /Public/})).not.toBeChecked();
        expect(screen.getByRole('radio', {name: /Private/})).toBeChecked();
    });

    test('uses the given label for the radio group', () => {
        renderWithContext(
            <PublicPrivateSelector
                ariaLabel='Discoverability'
                selected='O'
                onChange={jest.fn()}
            />,
        );

        expect(screen.getByRole('radiogroup', {name: 'Discoverability'})).toBeInTheDocument();
    });

    test('tabs to the selected option only and moves the selection with arrow keys', async () => {
        const Wrapper = () => {
            const [selected, setSelected] = React.useState('O');
            return (
                <>
                    <button>{'Before'}</button>
                    <PublicPrivateSelector
                        selected={selected}
                        onChange={setSelected}
                        pluginOptions={[{id: 'plug', label: 'Plugin Option', description: 'plugin sub', icon: <i/>}]}
                    />
                    <button>{'After'}</button>
                </>
            );
        };
        renderWithContext(<Wrapper/>);

        await userEvent.click(screen.getByRole('button', {name: 'Before'}));
        await userEvent.tab();
        expect(screen.getByRole('radio', {name: /Public/})).toHaveFocus();
        await userEvent.tab();
        expect(screen.getByRole('button', {name: 'After'})).toHaveFocus();

        await userEvent.tab({shift: true});
        await userEvent.keyboard('{ArrowRight}');
        const privateOption = screen.getByRole('radio', {name: /Private/});
        expect(privateOption).toHaveFocus();
        expect(privateOption).toBeChecked();

        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('radio', {name: /Plugin Option/})).toBeChecked();

        await userEvent.keyboard('{ArrowRight}');
        expect(screen.getByRole('radio', {name: /Public/})).toBeChecked();

        await userEvent.keyboard('{ArrowLeft}');
        expect(screen.getByRole('radio', {name: /Plugin Option/})).toBeChecked();
    });

    test('arrow keys skip a disabled option', async () => {
        const onChange = jest.fn();
        renderWithContext(
            <PublicPrivateSelector
                selected='O'
                onChange={onChange}
                privateButtonProps={{disabled: true}}
                pluginOptions={[{id: 'plug', label: 'Plugin Option', description: 'plugin sub', icon: <i/>}]}
            />,
        );

        expect(screen.getByRole('radio', {name: /Private/})).toHaveAttribute('aria-disabled', 'true');

        screen.getByRole('radio', {name: /Public/}).focus();
        await userEvent.keyboard('{ArrowRight}');

        expect(onChange).toHaveBeenCalledTimes(1);
        expect(onChange).toHaveBeenCalledWith('plug');
        expect(screen.getByRole('radio', {name: /Plugin Option/})).toHaveFocus();
    });
});
