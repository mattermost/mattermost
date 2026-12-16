// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as Menu from 'components/menu';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallButtonAction} from 'types/store/plugins';

import {getOtherPluginItems} from './call_menu_items_other_plugins';
import {makeCallButton} from './call_menu_test_helpers';

// Hosts the plugins' rows in a plain menu, as the call menu does, and opens it.
async function openPluginRows(buttons: CallButtonAction[], onSelect = jest.fn()) {
    const {unmount} = renderWithContext(
        <Menu.Container
            menuButton={{id: 'callMenuButton', 'aria-label': 'Open call menu', children: 'Open'}}
            menu={{id: 'callMenu'}}
        >
            {getOtherPluginItems('callMenu', buttons, onSelect)}
        </Menu.Container>,
    );
    await userEvent.click(screen.getByRole('button', {name: 'Open call menu'}));
    return {onSelect, unmount};
}

const plugin = (id: string, extra: Partial<CallButtonAction>) => makeCallButton(false, {id, pluginId: `provider.${id}`, ...extra});

describe('getOtherPluginItems', () => {
    test('prefers the registered label and icon, then the phone icon, then the custom row without an extra icon', async () => {
        const branded = plugin('branded', {dropdownText: <strong>{'Video meeting'}</strong>, icon: <svg data-testid='brandIcon'/>});
        const plain = plugin('plain', {dropdownText: 'Audio meeting'});
        const custom = plugin('custom', {
            icon: <svg data-testid='unusedIcon'/>,
            dropdownButton: (
                <button className='style--none call-button-dropdown'>
                    <svg data-testid='customIcon'/>
                    <span>{'Custom meeting'}</span>
                </button>
            ),
        });
        await openPluginRows([branded, plain, custom]);

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Video meeting', 'Audio meeting', 'Custom meeting']);
        expect(screen.getByRole('menuitem', {name: 'Video meeting'})).toContainElement(screen.getByTestId('brandIcon'));
        expect(screen.getByRole('menuitem', {name: 'Audio meeting'}).querySelector('svg')).not.toBeNull();
        const customRow = screen.getByRole('menuitem', {name: 'Custom meeting'});
        expect(customRow).toContainElement(screen.getByTestId('customIcon'));
        expect(customRow.querySelectorAll('svg')).toHaveLength(1);
        expect(screen.queryByTestId('unusedIcon')).not.toBeInTheDocument();
    });

    test('uses the button of a plugin that registered only a button as its row', async () => {
        const old = plugin('old', {button: <span>{'Old meeting'}</span>, dropdownButton: undefined});
        const {onSelect} = await openPluginRows([old]);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Old meeting'}));

        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(old));
    });

    test('leaves out a plugin with nothing to show', () => {
        const empty = plugin('empty', {button: undefined, dropdownButton: undefined});

        expect(getOtherPluginItems('callMenu', [empty], jest.fn())).toEqual([]);
    });

    test('selects the plugin whose row is clicked, including through its own custom control', async () => {
        const first = plugin('first', {dropdownText: 'First service'});
        const custom = plugin('custom', {dropdownButton: <button>{'Custom meeting'}</button>});
        const {onSelect} = await openPluginRows([first, custom]);

        await userEvent.click(screen.getByRole('menuitem', {name: 'First service'}));
        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(first));

        await userEvent.click(screen.getByRole('button', {name: 'Open call menu'}));
        await userEvent.click(screen.getByRole('button', {name: 'Custom meeting'}));
        await waitFor(() => expect(onSelect).toHaveBeenLastCalledWith(custom));
        expect(onSelect).toHaveBeenCalledTimes(2);
    });

    test.each([
        ['a text row', {dropdownText: 'Zoom meeting'}, 'Zoom meeting'],
        ['a button-only row with a start action', {button: <span>{'Old meeting'}</span>, dropdownButton: undefined}, 'Old meeting'],
    ])('selects the plugin from %s with Enter or Space', async (_label, overrides, rowName) => {
        for (const key of ['{Enter}', ' ']) {
            // eslint-disable-next-line no-await-in-loop
            const {onSelect, unmount} = await openPluginRows([plugin('zoom', overrides)]);

            screen.getByRole('menuitem', {name: rowName}).focus();
            // eslint-disable-next-line no-await-in-loop
            await userEvent.keyboard(key);

            // eslint-disable-next-line no-await-in-loop
            await waitFor(() => expect(onSelect).toHaveBeenCalledTimes(1));
            unmount();
        }
    });

    test.each(['{Enter}', ' '])('runs a button-only plugin\'s own handler, and selects its row once, when the row is activated with %j', async (key) => {
        const onClick = jest.fn();
        const old = plugin('old', {
            button: <button onClick={onClick}>{'Old meeting'}</button>,
            dropdownButton: undefined,
            startCallAction: undefined,
        });
        const {onSelect} = await openPluginRows([old]);

        screen.getByRole('menuitem', {name: 'Old meeting'}).focus();
        await userEvent.keyboard(key);

        expect(onClick).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());

        // The menu runs every selection it deferred in one go once it has closed, so the first call shows them all.
        await waitFor(() => expect(onSelect).toHaveBeenCalled());
        expect(onSelect).toHaveBeenCalledTimes(1);
        expect(onSelect).toHaveBeenCalledWith(old);
    });

    test('runs a button-only plugin\'s own handler, and selects its row once, when the row is clicked beside the control', async () => {
        const onClick = jest.fn();
        const old = plugin('old', {
            button: <button onClick={onClick}>{'Old meeting'}</button>,
            dropdownButton: undefined,
            startCallAction: undefined,
        });
        const {onSelect} = await openPluginRows([old]);

        // The row's padding, outside the plugin's control.
        await userEvent.click(screen.getByRole('menuitem', {name: 'Old meeting'}));

        expect(onClick).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(screen.queryByRole('menu')).not.toBeInTheDocument());
        await waitFor(() => expect(onSelect).toHaveBeenCalled());
        expect(onSelect).toHaveBeenCalledTimes(1);
        expect(onSelect).toHaveBeenCalledWith(old);
    });

    test('runs a button-only plugin\'s own handler once when its control itself is clicked', async () => {
        const onClick = jest.fn();
        const old = plugin('old', {
            button: <button onClick={onClick}>{'Old meeting'}</button>,
            dropdownButton: undefined,
            startCallAction: undefined,
        });
        const {onSelect} = await openPluginRows([old]);

        await userEvent.click(screen.getByRole('button', {name: 'Old meeting'}));

        expect(onClick).toHaveBeenCalledTimes(1);
        await waitFor(() => expect(onSelect).toHaveBeenCalled());
        expect(onSelect).toHaveBeenCalledTimes(1);
    });
});
