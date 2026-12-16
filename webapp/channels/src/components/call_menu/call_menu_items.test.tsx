// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React from 'react';

import * as Menu from 'components/menu';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import {CallButtonReason, getCallButtonReasonId, getCallMenuItems, getCallMenuListProps} from './call_menu_items';
import type {CallMenuRows} from './call_menu_items';
import {dsnPhone, makeRows} from './call_menu_test_helpers';

// Hosts the rows in a plain menu, as both button menus do, and opens it.
async function openRows(rows: CallMenuRows) {
    renderWithContext(
        <Menu.Container
            menuButton={{id: 'callMenuButton', 'aria-label': 'Open call menu', children: 'Open'}}
            menu={getCallMenuListProps('callMenu', 'Call options', rows)}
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
    test('without phone numbers, offers a call and call settings, split by a separator', async () => {
        await openRows(makeRows({onStartCall: jest.fn(), showCallSettings: true}));

        expect(menuItemNames()).toEqual(['Start call', 'Call settings']);
        expect(screen.getAllByRole('separator')).toHaveLength(1);
        expect(screen.getByRole('menuitem', {name: 'Start call'})).toHaveAccessibleDescription('Mattermost call');
    });

    test('with phone numbers, puts them between separators and titles each section', async () => {
        await openRows(makeRows({onStartCall: jest.fn(), phones: [dsnPhone], showCallSettings: true}));

        expect(menuItemNames()).toEqual(['Start call', 'Call DSN312-555-0174', 'Call settings']);
        expect(screen.getAllByRole('separator')).toHaveLength(2);
        expect(screen.getByText('Mattermost call')).toBeInTheDocument();
        expect(screen.getByRole('menuitem', {name: /Call DSN/})).toHaveAccessibleDescription('Phone call');
    });

    test('leaves out call settings and its separator when the plugin has none', async () => {
        await openRows(makeRows({onStartCall: jest.fn()}));

        expect(menuItemNames()).toEqual(['Start call']);
        expect(screen.getByText('Mattermost call')).toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
    });

    test('without Start call or a call, drops the Mattermost call heading', async () => {
        await openRows(makeRows({showCallSettings: true}));

        expect(menuItemNames()).toEqual(['Call settings']);
        expect(screen.queryByText('Mattermost call')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'Call settings'})).toHaveFocus());
    });

    test.each([
        ['Start call', 'onStartCall'],
        ['Copy call link', 'onCopyCallLink'],
        ['Call settings', 'onOpenCallSettings'],
    ] as const)('runs %s through its handler', async (name, handler) => {
        const rows = makeRows({onStartCall: jest.fn(), showCopyCallLink: true, showCallSettings: true});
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

    test('in a call, shows a disabled In call row that takes focus, so it is read first', async () => {
        await openRows(makeRows({inCall: true, showCopyCallLink: true, showCallSettings: true}));

        expect(menuItemNames()).toEqual(['In call', 'Copy call link', 'Call settings']);
        const inCallRow = screen.getByRole('menuitem', {name: 'In call'});
        expect(inCallRow).toHaveAttribute('aria-disabled', 'true');
        await waitFor(() => expect(inCallRow).toHaveFocus());
        await userEvent.keyboard('{ArrowDown}');
        expect(screen.getByRole('menuitem', {name: 'Copy call link'})).toHaveFocus();
    });

    test('focuses In call when it is the only row', async () => {
        await openRows(makeRows({inCall: true}));

        expect(menuItemNames()).toEqual(['In call']);
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'In call'})).toHaveFocus());
    });

    test('offers Join call in place of Start call, and runs its handler', async () => {
        const onJoinCall = jest.fn();
        await openRows(makeRows({canJoin: true, onJoinCall}));

        expect(menuItemNames()).toEqual(['Join call']);
        await userEvent.click(screen.getByRole('menuitem', {name: 'Join call'}));
        await waitFor(() => expect(onJoinCall).toHaveBeenCalledTimes(1));
    });

    test('disables Join call without a handler', async () => {
        await openRows(makeRows({canJoin: true}));

        expect(screen.getByRole('menuitem', {name: 'Join call'})).toHaveAttribute('aria-disabled', 'true');
    });

    test('puts other plugins under an Others heading after the Mattermost rows', async () => {
        await openRows(makeRows({onStartCall: jest.fn(), showCallSettings: true, pluginItems: [pluginRow('Zoom meeting')]}));

        expect(menuItemNames()).toEqual(['Start call', 'Call settings', 'Zoom meeting']);
        expect(screen.getAllByRole('separator')).toHaveLength(2);
        expect(screen.getByRole('menuitem', {name: 'Zoom meeting'})).toHaveAccessibleDescription('Others');
    });

    test('with only other plugins, lists them without a heading or separator', async () => {
        await openRows(makeRows({pluginItems: [pluginRow('First service'), pluginRow('Second service')]}));

        expect(menuItemNames()).toEqual(['First service', 'Second service']);
        expect(screen.queryByText('Others')).not.toBeInTheDocument();
        expect(screen.queryByText('Mattermost call')).not.toBeInTheDocument();
        expect(screen.queryByRole('separator')).not.toBeInTheDocument();
        await waitFor(() => expect(screen.getByRole('menuitem', {name: 'First service'})).toHaveFocus());
    });

    test('is empty when there is nothing to offer', () => {
        expect(getCallMenuItems('callMenu', makeRows())).toEqual([]);
    });
});

describe('getCallMenuListProps', () => {
    test('labels the list and focuses its first row, unless the first row is In call', () => {
        expect(getCallMenuListProps('callMenu', 'Call options', makeRows())).toEqual(expect.objectContaining({
            id: 'callMenu',
            'aria-label': 'Call options',
            disabledItemsFocusable: true,
            autoFocusItem: true,
        }));
        expect(getCallMenuListProps('callMenu', 'Call options', makeRows({inCall: true})).autoFocusItem).toBe(false);
    });
});

describe('CallButtonReason', () => {
    test('keeps the reason as a hidden copy for the button to point at', () => {
        renderWithContext(
            <CallButtonReason
                buttonId='callButton'
                reason='Calls are not available in archived channels.'
            />,
        );

        const reason = screen.getByText('Calls are not available in archived channels.');
        expect(reason).toHaveAttribute('id', getCallButtonReasonId('callButton'));
        expect(reason).toHaveClass('sr-only');
    });

    test('renders nothing without a reason', () => {
        const {container} = renderWithContext(<CallButtonReason buttonId='callButton'/>);

        expect(container).toBeEmptyDOMElement();
    });
});
