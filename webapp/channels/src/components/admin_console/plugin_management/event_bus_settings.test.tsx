// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import {renderWithContext, screen, userEvent} from 'tests/react_testing_utils';

import EventBusSettings, {areEventBusNumbersValid} from './event_bus_settings';

describe('components/admin_console/plugin_management/EventBusSettings', () => {
    const numbers = {
        eventBusMaxQueueSize: '1000',
        eventBusMaxWorkers: '8',
        eventBusRootRate: '10',
        eventBusRootBurst: '50',
    };

    const renderSettings = (props: Partial<React.ComponentProps<typeof EventBusSettings>> = {}) => {
        const onChange = jest.fn();
        renderWithContext(
            <EventBusSettings
                actOnBehalfPluginIds={[]}
                numbers={numbers}
                plugins={[{id: 'com.mattermost.weave', name: 'Weave'}]}
                disabled={false}
                isSetByEnv={() => false}
                onChange={onChange}
                {...props}
            />,
        );
        return {onChange};
    };

    test('labels each field and links its help text', () => {
        renderSettings();

        const queueSize = screen.getByRole('spinbutton', {name: 'Max queue size'});
        expect(queueSize).toHaveAccessibleDescription(expect.stringContaining('waiting to be delivered'));
        expect(screen.getByRole('combobox', {name: 'Act on behalf of users'})).toHaveAccessibleDescription(expect.stringContaining('on behalf of a user'));
    });

    test('links an invalid value\'s error to its field', () => {
        renderSettings({numbers: {...numbers, eventBusMaxWorkers: '25'}});

        const workers = screen.getByRole('spinbutton', {name: 'Max workers'});
        expect(workers).toBeInvalid();
        expect(workers).toHaveAccessibleDescription(expect.stringContaining('Enter a whole number from 1 to 24.'));
        expect(workers).toHaveAccessibleDescription(expect.stringContaining('handle at the same time'));
    });

    test('shows a chip for an allowed plugin that is not installed', () => {
        renderSettings({actOnBehalfPluginIds: ['com.example.missing']});

        expect(screen.getByRole('toolbar', {name: 'Act on behalf of users'})).toHaveTextContent('com.example.missing');
    });

    test('picks an installed plugin by name', async () => {
        const {onChange} = renderSettings();

        await userEvent.click(screen.getByRole('combobox', {name: 'Act on behalf of users'}));
        await userEvent.click(screen.getByRole('option', {name: /Weave/}));

        expect(onChange).toHaveBeenCalledWith('eventBusActOnBehalfPluginIds', ['com.mattermost.weave']);
    });

    test('offers all plugins as an option', async () => {
        const {onChange} = renderSettings();

        await userEvent.click(screen.getByRole('combobox', {name: 'Act on behalf of users'}));
        await userEvent.click(screen.getByRole('option', {name: /All plugins/}));

        expect(onChange).toHaveBeenCalledWith('eventBusActOnBehalfPluginIds', ['*']);
    });

    test('warns when all plugins may act on behalf of users', () => {
        renderSettings({actOnBehalfPluginIds: ['*']});

        const combobox = screen.getByRole('combobox', {name: 'Act on behalf of users'});
        expect(combobox).toHaveAccessibleDescription(expect.stringContaining('plugins installed in the future'));
        expect(screen.getByText('Every plugin can act on behalf of users')).toBeInTheDocument();
    });

    test('does not warn for specific plugins', () => {
        renderSettings({actOnBehalfPluginIds: ['com.mattermost.weave']});

        expect(screen.queryByText('Every plugin can act on behalf of users')).not.toBeInTheDocument();
    });

    test('reports number edits', async () => {
        const {onChange} = renderSettings();

        await userEvent.type(screen.getByRole('spinbutton', {name: 'Root rate'}), '0');

        expect(onChange).toHaveBeenLastCalledWith('eventBusRootRate', '100');
    });

    test('disables a field set by an environment variable and says why', () => {
        renderSettings({isSetByEnv: (key) => key === 'EventBusRootBurst'});

        expect(screen.getByRole('spinbutton', {name: 'Root burst'})).toBeDisabled();
        expect(screen.getByRole('spinbutton', {name: 'Root rate'})).toBeEnabled();
        expect(screen.getByText(/set through an environment variable/)).toBeInTheDocument();
    });

    test.each([
        ['queue size above the maximum', {eventBusMaxQueueSize: '10001'}, false],
        ['zero workers', {eventBusMaxWorkers: '0'}, false],
        ['workers above the maximum', {eventBusMaxWorkers: '25'}, false],
        ['a fractional rate', {eventBusRootRate: '1.5'}, false],
        ['an empty burst', {eventBusRootBurst: ''}, false],
        ['the largest allowed values', {eventBusMaxQueueSize: '10000', eventBusMaxWorkers: '24'}, true],
    ])('validates %s', (_, overrides, valid) => {
        expect(areEventBusNumbersValid({...numbers, ...overrides})).toBe(valid);
    });

    test('stays expanded when a number field has a validation error', async () => {
        renderSettings({numbers: {...numbers, eventBusMaxWorkers: '25'}});

        const toggle = screen.getByRole('button', {name: 'Collapse section'});
        await userEvent.click(toggle);

        expect(toggle).toHaveAttribute('aria-expanded', 'true');
        expect(screen.getByText('Enter a whole number from 1 to 24.')).toBeVisible();
    });
});
