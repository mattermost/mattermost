// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useEffect, useState} from 'react';

import * as Menu from 'components/menu';

import {renderWithContext, screen, userEvent, waitFor} from 'tests/react_testing_utils';

import type {CallButtonAction} from 'types/store/plugins';

import {getOtherPluginItems, usePluginCallRows} from './call_menu_items_other_plugins';
import type {PluginCallRow} from './call_menu_items_other_plugins';
import {makeCallButton} from './call_menu_test_helpers';

// Reads the plugins' rows and hosts them in a plain menu, as the call menu does.
function PluginRows({buttons, onSelect}: {buttons: CallButtonAction[]; onSelect: (button: CallButtonAction) => void}) {
    const {portals, rows} = usePluginCallRows(buttons);
    return (
        <>
            {portals}
            <Menu.Container
                menuButton={{id: 'callMenuButton', 'aria-label': 'Open call menu', children: 'Open'}}
                menu={{id: 'callMenu'}}
            >
                {getOtherPluginItems('callMenu', rows, onSelect)}
            </Menu.Container>
        </>
    );
}

// Reports the rows read from the plugins' markup on each render, without a menu.
function RowsProbe({buttons, onRows}: {buttons: CallButtonAction[]; onRows: (rows: PluginCallRow[]) => void}) {
    const {portals, rows} = usePluginCallRows(buttons);
    onRows(rows);
    return <>{portals}</>;
}

// The rows read from the plugins' markup, as a menu would count them.
function readRows(buttons: CallButtonAction[]): PluginCallRow[] {
    const onRows = jest.fn();
    renderWithContext(
        <RowsProbe
            buttons={buttons}
            onRows={onRows}
        />,
    );
    return onRows.mock.lastCall[0];
}

// Hosts the plugins' rows in a plain menu, as the call menu does, and opens it.
async function openPluginRows(buttons: CallButtonAction[], onSelect = jest.fn()) {
    const view = renderWithContext(
        <PluginRows
            buttons={buttons}
            onSelect={onSelect}
        />,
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

// A plugin's dropdown button that draws its label only after it has mounted, as one waiting on its own state does.
const LateLabel = () => {
    const [label, setLabel] = useState('');
    useEffect(() => {
        setTimeout(() => setLabel('Late meeting'), 0);
    }, []);
    return label ? <span>{label}</span> : null;
};

describe('usePluginCallRows and getOtherPluginItems', () => {
    test('draws a plugin\'s row from its markup: the button\'s icon, and the dropdown button\'s label and secondary label', async () => {
        const {container} = await openPluginRows([plugin('meet', {icon: <MeetButton/>, labels: <MeetDropdownButton/>})]);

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
        await openPluginRows([plugin('audio', {icon: undefined, labels: <span>{'Audio meeting'}</span>})]);

        const row = screen.getByRole('menuitem', {name: 'Audio meeting'});
        expect(row.querySelector('svg')).not.toBeNull();
        expect(row.querySelector('.CallMenu__pluginIcon')).toBeNull();
    });

    test('keeps the order the plugins registered in', async () => {
        await openPluginRows([
            plugin('zoom', {labels: <span>{'Zoom meeting'}</span>}),
            plugin('meet', {icon: <MeetButton/>, labels: <MeetDropdownButton/>}),
        ]);

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting', 'Start Google MeetIn this channel']);
    });

    test('runs the plugin\'s start action when its row is chosen', async () => {
        const zoom = plugin('zoom', {labels: <span>{'Zoom meeting'}</span>});
        const {onSelect} = await openPluginRows([zoom]);

        await userEvent.click(screen.getByRole('menuitem', {name: 'Zoom meeting'}));

        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(zoom));
        expect(onSelect).toHaveBeenCalledTimes(1);
    });

    test.each(['{Enter}', ' '])('runs the plugin\'s start action when its row is chosen with %j', async (key) => {
        const zoom = plugin('zoom', {labels: <span>{'Zoom meeting'}</span>});
        const {onSelect} = await openPluginRows([zoom]);

        screen.getByRole('menuitem', {name: 'Zoom meeting'}).focus();
        await userEvent.keyboard(key);

        await waitFor(() => expect(onSelect).toHaveBeenCalledWith(zoom));
        expect(onSelect).toHaveBeenCalledTimes(1);
    });

    test('disables the row when the plugin marks its markup disabled', async () => {
        const zoom = plugin('zoom', {labels: <button disabled={true}>{'Zoom meeting'}</button>});
        const {onSelect} = await openPluginRows([zoom]);

        const row = screen.getByRole('menuitem', {name: 'Zoom meeting'});
        expect(row).toHaveAttribute('aria-disabled', 'true');
        row.focus();
        await userEvent.keyboard('{Enter}');
        expect(onSelect).not.toHaveBeenCalled();
    });

    test('leaves out a plugin with no start action', () => {
        const old = plugin('old', {labels: <span>{'Old meeting'}</span>, startCallAction: undefined});

        expect(readRows([old])).toEqual([]);
    });

    test('leaves out a plugin that drew nothing', () => {
        const empty = plugin('empty', {icon: undefined, labels: undefined});

        expect(readRows([empty])).toEqual([]);
    });

    test('reads no row for a plugin whose markup has only an icon, so a menu doesn\'t count it', () => {
        const zoom = plugin('zoom', {labels: <span>{'Zoom meeting'}</span>});
        const rows = readRows([plugin('silent', {icon: <svg/>, labels: undefined}), zoom]);

        expect(rows.map(({plugin: {id}, row: {label}}) => ({id, label}))).toEqual([{id: 'zoom', label: 'Zoom meeting'}]);
    });

    test('shows the row of a plugin that draws its label after it mounts', async () => {
        await openPluginRows([plugin('late', {labels: <LateLabel/>})]);

        expect(await screen.findByRole('menuitem', {name: 'Late meeting'})).toBeInTheDocument();
    });

    test('shows no row for a plugin whose markup has no label', async () => {
        await openPluginRows([
            plugin('silent', {icon: <button><svg/></button>, labels: undefined}),
            plugin('zoom', {labels: <span>{'Zoom meeting'}</span>}),
        ]);

        expect(screen.getAllByRole('menuitem').map((item) => item.textContent)).toEqual(['Zoom meeting']);
    });
});
