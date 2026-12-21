// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as Menu from 'components/menu';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import {getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuRows} from './call_menu_items';
import {dsnPhone, makeRows} from './call_menu_test_helpers';

// Hosts the rows in a plain menu, as the call button's chevron does, and opens it.
async function openRows(rows: CallMenuRows) {
    renderWithContext(
        <Menu.Container
            menuButton={{id: 'callMenuButton', 'aria-label': 'Open call menu', children: 'Open'}}
            menu={getCallMenuListProps('callMenu', 'Call options')}
        >
            {getCallMenuItems('callMenu', rows)}
        </Menu.Container>,
    );
    await userEvent.click(screen.getByRole('button', {name: 'Open call menu'}));
}

const menuItemNames = () => screen.getAllByRole('menuitem').map((item) => item.textContent);

const pluginRow = (name: string, onClick = jest.fn()) => (
    <Menu.Item
        key={name}
        id={`callMenu-plugin-${name}`}
        labels={<span>{name}</span>}
        onClick={onClick}
    />
);

describe('getCallMenuItems', () => {
    test('with only Mattermost rows, lists Copy call link and call settings without a heading', async () => {
        await openRows(makeRows({onCopyCallLink: jest.fn(), onOpenCallSettings: jest.fn()}));

        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings']);
        expect(screen.queryByText('Mattermost Calls')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: 'Copy call link'})).not.toHaveAttribute('aria-describedby');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Copy call link'})).toHaveFocus());
    });

    test('with phone numbers, puts them between separators and titles each section', async () => {
        await openRows(makeRows({onCopyCallLink: jest.fn(), phones: [dsnPhone], onOpenCallSettings: jest.fn()}));

        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings', 'Call DSN312-555-0174']);
        expect(screen.getAllByRole('separator')).toHaveLength(1);
        expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveAccessibleDescription('Mattermost Calls');
        expect(screen.getByRole('menuitem', {name: /Call DSN/})).toHaveAccessibleDescription('Phone call');
    });

    test('leaves out call settings when the plugin has none', async () => {
        await openRows(makeRows({onCopyCallLink: jest.fn()}));

        expect(menuItemNames()).toEqual(['Copy call link']);
        expect(screen.queryByText('Mattermost Calls')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
    });

    test('with only call settings, lists it without a heading', async () => {
        await openRows(makeRows({onOpenCallSettings: jest.fn()}));

        expect(menuItemNames()).toEqual(['Call settings']);
        expect(screen.queryByText('Mattermost Calls')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });

    test('offers no row to start, join or show the call, which the call button does', () => {
        const names = getCallMenuItems('callMenu', makeRows({onCopyCallLink: jest.fn(), onOpenCallSettings: jest.fn()})).map((item) => item.key);

        expect(names).toEqual(['copyCallLink', 'callSettings']);
    });

    test.each([
        ['Copy call link', 'onCopyCallLink'],
        ['Call settings', 'onOpenCallSettings'],
    ] as const)('runs %s through its handler', async (name, handler) => {
        const rows = makeRows({onCopyCallLink: jest.fn(), onOpenCallSettings: jest.fn()});
        await openRows(rows);

        await userEvent.click(screen.getByRole('menuitem', {name}));

        await waitFor(() => expect(rows[handler]).toHaveBeenCalledTimes(1));
    });

    test('phones the number on the row', async () => {
        const rows = makeRows({phones: [dsnPhone]});
        await openRows(rows);

        await userEvent.click(screen.getByRole('menuitem', {name: /Call DSN/}));

        await waitFor(() => expect(rows.onPhoneCall).toHaveBeenCalledWith(dsnPhone));
    });

    test('with only phone numbers, lists them without a heading or separator', async () => {
        await openRows(makeRows({phones: [dsnPhone]}));

        expect(menuItemNames()).toEqual(['Call DSN312-555-0174']);
        expect(screen.queryByText('Phone call')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: /Call DSN/})).not.toHaveAttribute('aria-describedby');
        await waitFor(() => expect(screen.getByRole('menuitem', {name: /Call DSN/})).toHaveFocus());
    });

    test('puts other plugins under an Others heading after the Mattermost rows', async () => {
        await openRows(makeRows({onCopyCallLink: jest.fn(), onOpenCallSettings: jest.fn(), pluginItems: [pluginRow('Zoom meeting')]}));

        expect(menuItemNames()).toEqual(['Copy call link', 'Call settings', 'Zoom meeting']);
        expect(screen.getAllByRole('separator')).toHaveLength(1);
        expect(screen.getByRole('menuitem', {name: 'Zoom meeting'})).toHaveAccessibleDescription('Others');
    });

    test('with only other plugins, lists them without a heading or separator', async () => {
        await openRows(makeRows({pluginItems: [pluginRow('First service'), pluginRow('Second service')]}));

        expect(menuItemNames()).toEqual(['First service', 'Second service']);
        expect(screen.queryByText('Others')).not.toBeInTheDocument();
        expect(screen.queryByText('Mattermost Calls')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'First service'})).toHaveFocus());
    });

    test('is empty when there is nothing to offer', () => {
        expect(getCallMenuItems('callMenu', makeRows())).toEqual([]);
    });
});

describe('getCallMenuListProps', () => {
    test('labels the list for the chevron that opens it', () => {
        expect(getCallMenuListProps('callMenu', 'Call options')).toEqual({
            id: 'callMenu',
            'aria-label': 'Call options',
            minWidth: '240px',
        });
    });
});
