// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

import React, {useLayoutEffect, useMemo, useRef, useState} from 'react';
import type {ReactNode} from 'react';
import {createPortal} from 'react-dom';

import PhoneIcon from '@mattermost/compass-icons/components/phone';

import * as Menu from 'components/menu';

import type {CallButtonAction} from 'types/store/plugins';

import {getCallsMenuItemOtherPlugins} from './call_menu_item_other_plugins';
import type {PluginRow} from './call_menu_item_other_plugins';

// A calling plugin with the row read from its markup.
export type PluginCallRow = {
    plugin: CallButtonAction;
    row: PluginRow;
};

type Hosts = {icon: HTMLElement; labels: HTMLElement};

/**
 * usePluginCallRows reads the rows of calling plugins from their own markup. It renders each plugin's icon and labels
 * elements into elements that are never put on the page, so they aren't seen, focused or read aloud, then reads the
 * rows from them before the page paints. Place the returned portals in the tree on every render, even when nothing else
 * is drawn: the rows are read from them. Rows has only the plugins that can start a call and whose markup has a label,
 * in the order they registered, so a menu can count them before deciding whether to show itself, a heading or a
 * separator. The markup is read when the plugins change, not when a plugin's markup changes later.
 */
export function usePluginCallRows(plugins: CallButtonAction[]): {portals: ReactNode; rows: PluginCallRow[]} {
    const candidates = useMemo(() => plugins.filter((plugin) => plugin.startCallAction && (plugin.icon || plugin.labels)), [plugins]);

    // Each plugin keeps its hosts while it stays registered, so a re-render doesn't move its markup.
    const hostsById = useRef(new Map<string, Hosts>());
    const getHosts = (id: string) => {
        let hosts = hostsById.current.get(id);
        if (!hosts) {
            hosts = {icon: document.createElement('div'), labels: document.createElement('div')};
            hostsById.current.set(id, hosts);
        }
        return hosts;
    };

    const [rows, setRows] = useState<PluginCallRow[]>([]);
    useLayoutEffect(() => {
        const read: PluginCallRow[] = [];
        for (const plugin of candidates) {
            const hosts = getHosts(plugin.id);
            const row = getCallsMenuItemOtherPlugins(hosts.icon, hosts.labels);
            if (row) {
                read.push({plugin, row});
            }
        }

        const ids = new Set(candidates.map((plugin) => plugin.id));
        for (const id of hostsById.current.keys()) {
            if (!ids.has(id)) {
                hostsById.current.delete(id);
            }
        }

        // Keeps the rows it has when they read the same, so a menu isn't drawn twice for nothing.
        setRows((previous) => (sameRows(previous, read) ? previous : read));
    }, [candidates]);

    const portals = candidates.map((plugin) => {
        const hosts = getHosts(plugin.id);
        return (
            <React.Fragment key={plugin.id}>
                {createPortal(plugin.icon, hosts.icon)}
                {createPortal(plugin.labels, hosts.labels)}
            </React.Fragment>
        );
    });

    return {portals, rows};
}

function sameRows(a: PluginCallRow[], b: PluginCallRow[]) {
    return a.length === b.length && a.every((x, i) => {
        const y = b[i];
        return x.plugin === y.plugin &&
            x.row.icon === y.row.icon &&
            x.row.label === y.row.label &&
            x.row.secondaryLabel === y.row.secondaryLabel &&
            x.row.disabled === y.row.disabled;
    });
}

// getOtherPluginItems builds the rows under "Others": one for each calling plugin other than Mattermost Calls whose row
// was read.
export function getOtherPluginItems(menuId: string, rows: PluginCallRow[], onSelect: (button: CallButtonAction) => void) {
    return rows.map(({plugin, row}) => (
        <PluginCallMenuItem
            key={plugin.id}
            id={`${menuId}-plugin-${plugin.id}`}
            plugin={plugin}
            row={row}
            onSelect={onSelect}
        />
    ));
}

type Props = Omit<React.ComponentProps<typeof Menu.Item>, 'labels' | 'leadingElement' | 'onClick' | 'onSelect'> & PluginCallRow & {
    onSelect: (button: CallButtonAction) => void;
};

/**
 * PluginCallMenuItem is a calling plugin's row, drawn by Mattermost from the row usePluginCallRows read from the
 * plugin's own markup. The menu passes it the props of its rows, such as autoFocus and aria-describedby, which go on
 * to the row.
 */
export function PluginCallMenuItem({plugin, row, onSelect, ...menuItemProps}: Props) {
    return (
        <Menu.Item
            {...menuItemProps}
            leadingElement={row.icon ? <PluginIcon icon={row.icon}/> : (
                <PhoneIcon
                    size={18}
                    aria-hidden='true'
                />
            )}
            labels={row.secondaryLabel ? (
                <>
                    <span>{row.label}</span>
                    <span>{row.secondaryLabel}</span>
                </>
            ) : <span>{row.label}</span>}
            disabled={row.disabled}
            onClick={() => onSelect(plugin)}
        />
    );
}

// PluginIcon shows a copy of the plugin's icon, which stays in the plugin's markup. The copy is decorative, since the
// row's label names it, so it loses anything that would make it a target: ids, tab stops and test ids.
function PluginIcon({icon}: {icon: Element}) {
    const ref = useRef<HTMLSpanElement>(null);

    useLayoutEffect(() => {
        const copy = icon.cloneNode(true) as Element;
        for (const element of [copy, ...copy.querySelectorAll('*')]) {
            element.removeAttribute('id');
            element.removeAttribute('tabindex');
            element.removeAttribute('data-testid');
        }

        // The menu sets the icon's size, which the plugin's own would override.
        if (copy instanceof HTMLElement || copy instanceof SVGElement) {
            copy.removeAttribute('width');
            copy.removeAttribute('height');
            copy.style.removeProperty('width');
            copy.style.removeProperty('height');
        }
        copy.setAttribute('aria-hidden', 'true');
        copy.setAttribute('focusable', 'false');
        ref.current?.replaceChildren(copy);
    }, [icon]);

    return (
        <span
            ref={ref}
            className='CallMenu__pluginIcon'
        />
    );
}
