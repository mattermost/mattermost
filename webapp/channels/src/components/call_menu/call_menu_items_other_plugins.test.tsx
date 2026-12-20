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
    const view = renderWithContext(
        <Menu.Container
            menuButton={{id: 'callMenuButton', 'aria-label': 'Open call menu', children: 'Open'}}
            menu={{id: 'callMenu'}}
        >
            {getOtherPluginItems('callMenu', buttons, onSelect)}
        </Menu.Container>,
    );
    await userEvent.click(screen.getByRole('button', {name: 'Open call menu'}));
    return {onSelect, ...view};
}

const plugin = (id: string, extra: Partial<CallButtonAction>) => makeCallButton(false, {id, pluginId: `provider.${id}`, ...extra});

// Google Meet's registration: an icon-only header button and a dropdown row with a label and a sublabel.
const MeetButton = () => (
    <button
        className='channel-header__icon'
        aria-label='Start Google Meet'
    >
        <span className='icon'>
            <svg
                data-testid='meetIcon'
                style={{width: '22px', height: '22px'}}
            >
                <path d='M17 10.5'/>
            </svg>
        </span>
    </button>
);
const MeetDropdownButton = () => (
    <button className='style--none call-button-dropdown'>
        <span className='icon'>
            <svg
                width='18'
                height='18'
            >
                <path d='M17 10.5'/>
            </svg>
        </span>
        <div>
            <span className='call-button-label'>{'Start Google Meet'}</span>
            <span className='call-button-dropdown-sublabel'>{'In this channel'}</span>
        </div>
    </button>
);

describe('getOtherPluginItems', () => {
    test('draws a plugin\'s row from its markup: the button\'s icon, and the dropdown button\'s label and secondary label', async () => {
        const {container} = await openPluginRows([plugin('meet', {button: <MeetButton/>, dropdownButton: <MeetDropdownButton/>})]);

        const row = screen.getByRole('menuitem', {name: /Start Google Meet/});
        expect(row).toHaveTextContent('Start Google MeetIn this channel');

        // A copy of the icon, sized by the menu: the plugin's own markup is never on the page.
        const icon = row.querySelector('.CallMenu__pluginIcon > svg')!;
        expect(icon).toHaveAttribute('aria-hidden', 'true');
        expect(icon).not.toHaveAttribute('data-testid');
        expect(icon.getAttribute('style') ?? '').not.toContain('22px');
        expect(screen.queryByTestId('meetIcon')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: 'Start Google Meet'})).not.toBeInTheDocument();
        expect(container.ownerDocument.querySelector('.call-button-dropdown')).toBeNull();
    });

    test('shows a phone icon when the plugin drew none', async () => {
        await openPluginRows([plugin('audio', {button: undefined, dropdownButton: <span>{'Audio meeting'}</span>})]);

        const row = screen.getByRole('menuitem', {name: 'Audio meeting'});
        expect(row.querySelector('svg')).not.toBeNull();
        expect(row.querySelector('.CallMenu__pluginIcon')).toBeNull();
    });

    test('keeps the order the plugins registered in', async () => {
        await openPluginRows([
            plugin('zoom', {dropdownButton: <span>{'Zoom meeting'}</span>}),
            plugin('meet', {button: <MeetButton/>, dropdownButton: <MeetDropdownButton/>}),
        ]);

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting', 'Start Google MeetIn this channel']);
    });

    test('runs the plugin\'s start action when its row is chosen', async () => {
        const zoom = plugin('zoom', {dropdownButton: <span>{'Zoom meeting'}</span>});
        const {onSelect} = await openPluginRows([zoom]);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));

        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(zoom));
        expect(onSelect).toHaveBeenCalledTimes(1);
    });

    test.each(['{Enter}', ' '])('runs the plugin\'s start action when its row is chosen with %j', async (key) => {
        const zoom = plugin('zoom', {dropdownButton: <span>{'Zoom meeting'}</span>});
        const {onSelect} = await openPluginRows([zoom]);

        screen.getByRole('menuitem', {name: 'Zoom meeting'}).focus();
        await userEvent.keyboard(key);

        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(zoom));
        expect(onSelect).toHaveBeenCalledTimes(1);
    });

    test('disables the row when the plugin marks its markup disabled', async () => {
        const zoom = plugin('zoom', {dropdownButton: <button disabled={true}>{'Zoom meeting'}</button>});
        const {onSelect} = await openPluginRows([zoom]);

        const row = screen.getByRole('menuitem', {name: 'Zoom meeting'});
        expect(row).toHaveAttribute('aria-disabled', 'true');
        row.focus();
        await userEvent.keyboard('{Enter}');
        expect(onSelect).not.toHaveBeenCalled();
    });

    test('leaves out a plugin with no start action', () => {
        const old = plugin('old', {dropdownButton: <span>{'Old meeting'}</span>, startCallAction: undefined});

        expect(getOtherPluginItems('callMenu', [old], jest.fn())).toEqual([]);
    });

    test('leaves out a plugin that drew nothing', () => {
        const empty = plugin('empty', {button: undefined, dropdownButton: undefined});

        expect(getOtherPluginItems('callMenu', [empty], jest.fn())).toEqual([]);
    });

    test('shows no row for a plugin whose markup has no label', async () => {
        await openPluginRows([
            plugin('silent', {button: <button><svg/></button>, dropdownButton: undefined}),
            plugin('zoom', {dropdownButton: <span>{'Zoom meeting'}</span>}),
        ]);

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting']);
    });
});
